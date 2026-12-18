package main

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDescribeLoadTellsWhoWasBusy(t *testing.T) {
	t0 := time.Date(2026, 12, 11, 4, 6, 0, 0, time.UTC)
	a := loadReading{at: t0, own: time.Second, gcCPU: 100 * time.Millisecond, gcCycles: 10, enginePID: 42,
		engine: 3 * time.Second, sysBusy: 10 * time.Second, sysTotal: 100 * time.Second}
	b := loadReading{at: t0.Add(20 * time.Second), own: 2 * time.Second, gcCPU: 300 * time.Millisecond, gcCycles: 12,
		heap: 41 << 20, enginePID: 42, engine: 31 * time.Second, sysBusy: 10*time.Second + 233*time.Second,
		sysTotal: 100*time.Second + 240*time.Second, memFree: 1 << 30, memTotal: 16 << 30}
	got := describeLoad(a, b, 12)
	want := "NetMerge used 5% of one processor (garbage collection 1%, 2 collection(s)), the engine 140%, " +
		"the whole PC 97% busy (12 processors); memory free 1.0 of 16.0 GB; NetMerge's heap 41 MB"
	if got != want {
		t.Fatalf("describeLoad =\n %q\nwant\n %q", got, want)
	}

	// NetMerge's own memory: how much is kept in RAM, and the page faults during the stall only
	w := b
	w.workingSet, w.pageFaults = 30<<20, 5100
	aw := a
	aw.pageFaults = 100
	if got := describeLoad(aw, w, 12); got != want+", 30 MB in memory, 5000 page faults" {
		t.Fatalf("memory in use: %q", got)
	}

	// an engine that restarted or stopped is said so, not given a nonsense share
	c := b
	c.enginePID = 43
	if got := describeLoad(a, c, 12); !strings.Contains(got, "the engine restarted") {
		t.Fatalf("restarted engine: %q", got)
	}
	c.enginePID = 0
	if got := describeLoad(a, c, 12); !strings.Contains(got, "the engine was not running") {
		t.Fatalf("no engine: %q", got)
	}
	// the runtime's garbage collection estimate can exceed NetMerge's own processor time (every processor counted
	// during a pause); it is capped at what NetMerge used
	g := b
	g.gcCPU = a.gcCPU + 100*time.Second
	if got := describeLoad(a, g, 32); !strings.Contains(got, "NetMerge used 5% of one processor (garbage collection 5%,") {
		t.Fatalf("garbage collection above NetMerge's own share: %q", got)
	}
	// unknown parts are left out; no first reading gives nothing
	if got := describeLoad(loadReading{at: t0, own: time.Second}, loadReading{at: t0.Add(10 * time.Second), own: 3 * time.Second}, 4); got != "NetMerge used 20% of one processor, the engine was not running" {
		t.Fatalf("partial: %q", got)
	}
	if got := describeLoad(loadReading{}, b, 12); got != "" {
		t.Fatalf("no first reading: %q", got)
	}
}

func TestStallLoadOnlyForLongGaps(t *testing.T) {
	lastLoad = loadReading{}
	_ = stallLoad(time.Second) // the first reading
	if got := stallLoad(time.Second); got != "" {
		t.Fatalf("a short gap was explained: %q", got)
	}
	lastLoad.at = lastLoad.at.Add(-10 * time.Second)
	got := stallLoad(10 * time.Second)
	if !strings.HasPrefix(got, "; during it ") || !strings.Contains(got, "NetMerge used") || !strings.Contains(got, "heap") {
		t.Fatalf("long gap: %q", got)
	}
}

func TestLoadReadingIsFilled(t *testing.T) {
	end := time.Now().Add(50 * time.Millisecond)
	for time.Now().Before(end) { // use some processor time
	}
	r := readLoad(os.Getpid()) // this process stands in for the engine
	if r.own <= 0 || r.heap == 0 {
		t.Fatalf("own processor time or heap missing: %+v", r)
	}
	if runtime.GOOS == "windows" && (r.engine <= 0 || r.sysTotal <= 0 || r.sysBusy <= 0 || r.sysBusy > r.sysTotal || r.memTotal == 0 || r.memFree == 0 || r.memFree > r.memTotal) {
		t.Fatalf("the PC's processor time or memory or the engine's time missing on Windows: %+v", r)
	}
}
