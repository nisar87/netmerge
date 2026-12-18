package main

import (
	"fmt"
	"runtime"
	"runtime/metrics"
	"strings"
	"time"
)

// loadReading is a snapshot of how much processor time NetMerge, its engine and the whole PC had used so far, and
// how much memory the PC had free. Two readings taken around a stall ("sampler was held up for 25 s") tell whether
// NetMerge itself was busy (its own processor time, garbage collection), the engine was, or the whole PC was busy
// or short of memory. Only numbers: no names of programs, websites or files.
type loadReading struct {
	at                time.Time
	own               time.Duration // NetMerge's processor time (0 when not known)
	gcCPU             time.Duration // the Go runtime's estimate of the part spent collecting garbage
	gcCycles          uint64
	heap              uint64        // bytes of Go heap in use
	enginePID         int           // 0 when no engine runs
	engine            time.Duration // the engine's processor time (0 when not known)
	sysBusy, sysTotal time.Duration // all processors together, busy and in total (0 when not known)
	memFree, memTotal uint64        // the PC's memory, bytes (0 when not known)
	workingSet        uint64        // NetMerge's memory kept in RAM (0 when not known)
	pageFaults        uint32        // how often NetMerge touched memory Windows had taken out of its working set
}

// stallExplain: a sampler held up this long gets a line saying how busy NetMerge, the engine and the PC were.
var stallExplain = 5 * time.Second

var loadMetrics = []metrics.Sample{
	{Name: "/cpu/classes/gc/total:cpu-seconds"},
	{Name: "/gc/cycles/total:gc-cycles"},
	{Name: "/memory/classes/heap/objects:bytes"},
}

func readLoad(enginePID int) loadReading {
	r := loadReading{at: time.Now(), enginePID: enginePID}
	metrics.Read(loadMetrics)
	if v := loadMetrics[0].Value; v.Kind() == metrics.KindFloat64 {
		r.gcCPU = time.Duration(v.Float64() * float64(time.Second))
	}
	if v := loadMetrics[1].Value; v.Kind() == metrics.KindUint64 {
		r.gcCycles = v.Uint64()
	}
	if v := loadMetrics[2].Value; v.Kind() == metrics.KindUint64 {
		r.heap = v.Uint64()
	}
	platformLoad(&r)
	return r
}

// enginePID is the running engine's process id, or 0.
func (e *Engine) enginePID() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cmd == nil || e.cmd.Process == nil {
		return 0
	}
	return e.cmd.Process.Pid
}

// describeLoad says how busy things were between a and b, for example "NetMerge used 3% of one processor (garbage
// collection 1%, 2 collections), the engine 140%, the whole PC 97% busy (12 processors); memory free 0.8 of 15.9 GB;
// NetMerge's heap 41 MB". Parts that are not known are left out.
func describeLoad(a, b loadReading, cpus int) string {
	wall := b.at.Sub(a.at)
	if wall <= 0 || a.at.IsZero() {
		return ""
	}
	pct := func(d time.Duration, of time.Duration) string {
		if d < 0 {
			d = 0
		}
		return fmt.Sprintf("%.0f%%", 100*float64(d)/float64(of))
	}
	var parts []string
	if a.own > 0 && b.own >= a.own {
		p := "NetMerge used " + pct(b.own-a.own, wall) + " of one processor"
		var gc []string
		if b.gcCPU > a.gcCPU {
			// the runtime's estimate counts every processor as collecting while the program is paused, so on a PC
			// with many processors it can exceed what NetMerge used at all; it is never more than that
			g := b.gcCPU - a.gcCPU
			if own := b.own - a.own; g > own {
				g = own
			}
			gc = append(gc, "garbage collection "+pct(g, wall))
		}
		if n := b.gcCycles - a.gcCycles; b.gcCycles >= a.gcCycles && n > 0 {
			gc = append(gc, fmt.Sprintf("%d collection(s)", n))
		}
		if len(gc) > 0 {
			p += " (" + strings.Join(gc, ", ") + ")"
		}
		parts = append(parts, p)
	}
	switch {
	case a.enginePID == 0 || b.enginePID == 0:
		parts = append(parts, "the engine was not running")
	case a.enginePID != b.enginePID:
		parts = append(parts, "the engine restarted")
	case a.engine > 0 && b.engine >= a.engine:
		parts = append(parts, "the engine "+pct(b.engine-a.engine, wall))
	}
	if dt := b.sysTotal - a.sysTotal; a.sysTotal > 0 && dt > 0 && b.sysBusy >= a.sysBusy {
		parts = append(parts, fmt.Sprintf("the whole PC %s busy (%d processors)", pct(b.sysBusy-a.sysBusy, dt), cpus))
	}
	s := strings.Join(parts, ", ")
	const gb = 1 << 30
	if b.memTotal > 0 {
		s += fmt.Sprintf("; memory free %.1f of %.1f GB", float64(b.memFree)/gb, float64(b.memTotal)/gb)
	}
	if b.heap > 0 {
		s += fmt.Sprintf("; NetMerge's heap %d MB", b.heap>>20)
	}
	if b.workingSet > 0 {
		// many page faults with little processor time: NetMerge was waiting for its own memory to come back
		s += fmt.Sprintf(", %d MB in memory, %d page faults", b.workingSet>>20, b.pageFaults-a.pageFaults)
	}
	return strings.TrimPrefix(s, "; ")
}

// lastLoad is the reading taken with the last byte counters; used only by the stats loop.
var lastLoad loadReading

// stallLoad takes a new reading and, when the gap since the last one is a stall, says how busy things were in it.
func stallLoad(gap time.Duration) string {
	now := readLoad(engine.enginePID())
	prev := lastLoad
	lastLoad = now
	if gap < stallExplain {
		return ""
	}
	if d := describeLoad(prev, now, runtime.NumCPU()); d != "" {
		return "; during it " + d
	}
	return ""
}
