package main

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32l             = syscall.NewLazyDLL("kernel32.dll")
	pGetSystemTimes       = kernel32l.NewProc("GetSystemTimes")
	pGlobalMemoryStatusEx = kernel32l.NewProc("GlobalMemoryStatusEx")
)

const processQueryLimitedInf = 0x1000 // PROCESS_QUERY_LIMITED_INFORMATION

// ftDur turns a FILETIME that holds a duration (100 ns units) into a time.Duration.
func ftDur(f syscall.Filetime) time.Duration {
	return time.Duration((uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime)) * 100)
}

func processCPU(h syscall.Handle) time.Duration {
	var c, x, k, u syscall.Filetime
	if syscall.GetProcessTimes(h, &c, &x, &k, &u) != nil {
		return 0
	}
	return ftDur(k) + ftDur(u)
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func platformLoad(r *loadReading) {
	if h, err := syscall.GetCurrentProcess(); err == nil {
		r.own = processCPU(h)
	}
	if r.enginePID != 0 {
		if h, err := syscall.OpenProcess(processQueryLimitedInf, false, uint32(r.enginePID)); err == nil {
			r.engine = processCPU(h)
			_ = syscall.CloseHandle(h)
		}
	}
	var idle, kern, user syscall.Filetime
	if ok, _, _ := pGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user))); ok != 0 {
		// the kernel time includes the idle time
		r.sysTotal = ftDur(kern) + ftDur(user)
		r.sysBusy = r.sysTotal - ftDur(idle)
	}
	m := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	if ok, _, _ := pGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); ok != 0 {
		r.memFree, r.memTotal = m.AvailPhys, m.TotalPhys
	}
	r.workingSet, r.pageFaults = memoryUse()
}
