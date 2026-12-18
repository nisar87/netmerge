package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// Task Scheduler starts NetMerge below normal for the processor, the disk and memory; all three must be normal again,
// and a program it starts afterwards (the engine) must not inherit the low priority.
func TestRaisePriority(t *testing.T) {
	h, _ := syscall.GetCurrentProcess()
	p := uintptr(h)
	if os.Getenv("NM_PRIORITY_CHILD") == "1" {
		c, _, _ := pGetPriorityClass.Call(p)
		io, _ := ioPriority(p)
		if c != priorityNormal || io != ioPriorityNormal {
			t.Fatalf("the child runs at class %#x, disk %d", c, io)
		}
		return
	}
	if ok, _, err := pSetPriorityClass.Call(p, priorityBelowNormal); ok == 0 {
		t.Fatal(err)
	}
	low := uint32(1)
	if st, _, _ := pNtSetInformationProc.Call(p, processIoPriority, uintptr(unsafe.Pointer(&low)), 4); st != 0 {
		t.Fatalf("lowering the disk priority: %#x", st)
	}
	if ok, _, err := pSetProcessInformation.Call(p, processMemoryPriority, uintptr(unsafe.Pointer(&low)), 4); ok == 0 {
		t.Fatal(err)
	}
	if got := raisePriority(); got != "processor below normal, disk 1, memory 1" {
		t.Fatalf("raisePriority = %q", got)
	}
	c, _, _ := pGetPriorityClass.Call(p)
	io, _ := ioPriority(p)
	m, _ := memoryPriority(p)
	if c != priorityNormal || io != ioPriorityNormal || m != memoryPriorityNormal {
		t.Fatalf("after raising: class %#x, disk %d, memory %d", c, io, m)
	}
	if got := raisePriority(); got != "" {
		t.Fatalf("nothing was low, yet %q", got)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRaisePriority$")
	cmd.Env = append(os.Environ(), "NM_PRIORITY_CHILD=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v %s", err, strings.TrimSpace(string(out)))
	}
	if ws, faults := memoryUse(); ws == 0 || faults == 0 {
		t.Fatalf("memory use not read: %d, %d", ws, faults)
	}
}
