package main

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 23, 22, 0, 0, 0, time.Local)

func atMin(n int) time.Time { return t0.Add(time.Duration(n) * time.Minute) }

// A long run of failures (a line timing out every minute for an hour) gives its first minutes in full and then one
// line per half hour with the totals and the worst minute, instead of a line every minute.
func TestCountsLongRunIsSummedUp(t *testing.T) {
	var c countSummary
	var lines []string
	for i := 1; i <= 40; i++ {
		lines = append(lines, c.minute(atMin(i), map[string]int{"tcp.LINK2.timeout": 5 + i%7}, false)...)
	}
	lines = append(lines, c.minute(atMin(41), nil, false)...)
	lines = append(lines, c.minute(atMin(42), nil, false)...)
	full, summed := 0, []string{}
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "counts in the last minute"):
			full++
		case strings.HasPrefix(l, "counts from"):
			summed = append(summed, l)
		}
	}
	if full != stretchFull || len(summed) != 2 {
		t.Fatalf("full %d, summed %d; want %d and 2:\n%s", full, len(summed), stretchFull, strings.Join(lines, "\n"))
	}
	// minutes 4..33 in the first summary (30 minutes), 34..40 in the second, which ends when the failures stop
	if !strings.Contains(summed[0], "22:03 to 22:33 (30 minute(s)") || !strings.Contains(summed[0], "worst minute 11") {
		t.Fatalf("first summary: %s", summed[0])
	}
	if !strings.Contains(summed[1], "22:33 to 22:40 (7 minute(s)") {
		t.Fatalf("second summary: %s", summed[1])
	}
	total := 0
	for i := 4; i <= 33; i++ {
		total += 5 + i%7
	}
	if !strings.Contains(summed[0], "tcp.LINK2.timeout="+strconv.Itoa(total)+" ") {
		t.Fatalf("first summary total, want %d: %s", total, summed[0])
	}
}

// A single timeout now and then is added to an hourly total; failed checks and bursts are always written at once.
func TestCountsQuietMinutesAndBursts(t *testing.T) {
	var c countSummary
	var lines []string
	for i := 0; i < 60; i += 10 {
		lines = append(lines, c.minute(atMin(i), map[string]int{"tcp.LINK1.timeout": 1}, false)...)
	}
	if len(lines) != 0 {
		t.Fatalf("quiet minutes written before the hour was over: %q", lines)
	}
	lines = c.minute(atMin(61), map[string]int{"tcp.LINK1.timeout": 1}, false)
	if len(lines) != 1 || !strings.Contains(lines[0], "tcp.LINK1.timeout=7") {
		t.Fatalf("hourly quiet total: %q", lines)
	}
	if l := c.minute(atMin(62), map[string]int{"check.Ethernet.signin-page": 1}, false); len(l) != 1 || !strings.HasPrefix(l[0], "counts in the last minute") {
		t.Fatalf("a failed check must be written at once: %q", l)
	}
	// a burst deep in a run is still written in full
	for i := 63; i < 70; i++ {
		c.minute(atMin(i), map[string]int{"tcp.LINK1.timeout": 9}, false)
	}
	if l := c.minute(atMin(70), map[string]int{"tcp.LINK1.timeout": 150}, true); len(l) != 1 || !strings.Contains(l[0], "=150") {
		t.Fatalf("burst minute: %q", l)
	}
	// closing writes what is summed up
	c.minute(atMin(71), map[string]int{"tcp.LINK1.timeout": 1}, false)
	l := c.flush(atMin(72))
	if len(l) != 2 {
		t.Fatalf("flush on closing: %q", l)
	}
}

// The first stall of an hour and any long stall are written in full; the rest are summed up with the range and
// the slowest step, written when the hour is over or NetMerge closes.
func TestStallsSummedUpPerHour(t *testing.T) {
	var s stallSummary
	if !s.note(atMin(0), 4*time.Second, "reading the byte counters") {
		t.Fatal("the first stall must be written in full")
	}
	for i := 1; i <= 20; i++ {
		if s.note(atMin(i), time.Duration(2+i%3)*time.Second, "reading the byte counters") {
			t.Fatalf("short stall %d written in full", i)
		}
	}
	s.note(atMin(21), 3*time.Second, "asking the engine's state")
	if !s.note(atMin(22), 25*time.Second, "waiting for the next tick") {
		t.Fatal("a long stall must be written in full")
	}
	if s.n != 21 || s.longest != 4*time.Second || s.shortest != 2*time.Second || s.causes["reading the byte counters"] != 20 {
		t.Fatalf("summary n %d longest %v shortest %v causes %v", s.n, s.longest, s.shortest, s.causes)
	}
	s.flush(atMin(30), false) // hour not over: nothing yet
	if s.n != 21 {
		t.Fatal("flushed before the hour was over")
	}
	if !s.note(atMin(61), 3*time.Second, "x") || s.n != 0 {
		t.Fatal("a new hour starts with a stall in full and an empty summary")
	}
	s.flush(atMin(62), true)
	if !s.since.IsZero() {
		t.Fatal("closing ends the window")
	}
}
