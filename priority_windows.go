package main

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	pGetPriorityClass       = kernel32l.NewProc("GetPriorityClass")
	pSetPriorityClass       = kernel32l.NewProc("SetPriorityClass")
	pGetProcessInformation  = kernel32l.NewProc("GetProcessInformation")
	pSetProcessInformation  = kernel32l.NewProc("SetProcessInformation")
	pGetProcessMemoryInfo   = kernel32l.NewProc("K32GetProcessMemoryInfo")
	ntdll                   = syscall.NewLazyDLL("ntdll.dll")
	pNtQueryInformationProc = ntdll.NewProc("NtQueryInformationProcess")
	pNtSetInformationProc   = ntdll.NewProc("NtSetInformationProcess")
)

const (
	priorityNormal      = 0x20
	priorityIdle        = 0x40
	priorityBelowNormal = 0x4000

	processMemoryPriority  = 0 // GetProcessInformation classes
	processPowerThrottling = 4
	memoryPriorityNormal   = 5

	processIoPriority = 33 // NtQueryInformationProcess class
	ioPriorityNormal  = 2

	throttleExecutionSpeed = 1
)

type powerThrottlingState struct {
	Version, ControlMask, StateMask uint32
}

// raisePriority gives this process normal priority for the processor, the disk and memory, and asks Windows not to
// slow it down to save power. Windows' Task Scheduler, which starts NetMerge at sign-in, runs its programs below
// normal in all three, and whatever NetMerge starts (the engine, an update) inherits that; on a busy PC NetMerge and
// the engine that carries all the traffic were then left waiting for seconds at a time. A priority that is already
// normal or higher is left alone. It returns what was changed, for the log ("" when nothing had to be raised).
func raisePriority() string {
	h, err := syscall.GetCurrentProcess()
	if err != nil {
		return ""
	}
	p := uintptr(h)
	var did []string
	report := func(what string, ok bool) {
		if !ok {
			what += " (Windows refused to raise it)"
		}
		did = append(did, what)
	}
	if c, _, _ := pGetPriorityClass.Call(p); c == priorityIdle || c == priorityBelowNormal {
		name := "below normal"
		if c == priorityIdle {
			name = "idle"
		}
		ok, _, _ := pSetPriorityClass.Call(p, priorityNormal)
		report("processor "+name, ok != 0)
	}
	if io, ok := ioPriority(p); ok && io < ioPriorityNormal {
		v := uint32(ioPriorityNormal)
		st, _, _ := pNtSetInformationProc.Call(p, processIoPriority, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
		report(fmt.Sprintf("disk %d", io), st == 0)
	}
	if m, ok := memoryPriority(p); ok && m < memoryPriorityNormal {
		v := uint32(memoryPriorityNormal)
		done, _, _ := pSetProcessInformation.Call(p, processMemoryPriority, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
		report(fmt.Sprintf("memory %d", m), done != 0)
	}
	// not known to older Windows 10, where it fails harmlessly
	t := powerThrottlingState{Version: 1, ControlMask: throttleExecutionSpeed}
	_, _, _ = pSetProcessInformation.Call(p, processPowerThrottling, uintptr(unsafe.Pointer(&t)), unsafe.Sizeof(t))
	return strings.Join(did, ", ")
}

func ioPriority(p uintptr) (uint32, bool) {
	var v, n uint32
	st, _, _ := pNtQueryInformationProc.Call(p, processIoPriority, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v), uintptr(unsafe.Pointer(&n)))
	return v, st == 0
}

func memoryPriority(p uintptr) (uint32, bool) {
	var v uint32
	ok, _, _ := pGetProcessInformation.Call(p, processMemoryPriority, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
	return v, ok != 0
}

type processMemoryCounters struct {
	Size, PageFaults                                uint32
	PeakWorkingSet, WorkingSet                      uintptr
	QuotaPeakPaged, QuotaPaged                      uintptr
	QuotaPeakNonPaged, QuotaNonPaged, Pagefile, Max uintptr
}

// memoryUse is NetMerge's memory in use now and how many times it had to wait for a piece of memory so far.
func memoryUse() (workingSet uint64, faults uint32) {
	h, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, 0
	}
	m := processMemoryCounters{Size: uint32(unsafe.Sizeof(processMemoryCounters{}))}
	if ok, _, _ := pGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.Size)); ok == 0 {
		return 0, 0
	}
	return uint64(m.WorkingSet), m.PageFaults
}
