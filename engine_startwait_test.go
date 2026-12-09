package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStartDeadlineWaitsWhileEngineReportsProgress(t *testing.T) {
	began := time.Date(2026, 12, 8, 16, 13, 53, 0, time.UTC)
	first := began.Add(startWait)

	// no news from the engine: the deadline stays at 15 s
	if got := startDeadline(began, first, began.Add(14*time.Second), false); !got.Equal(first) {
		t.Fatalf("without progress the deadline moved to %v", got.Sub(began))
	}
	// a slow-step report at 15 s (Windows still creating the network adapter) gives it more time
	got := startDeadline(began, first, began.Add(15*time.Second), true)
	if want := began.Add(15*time.Second + startGrace); !got.Equal(want) {
		t.Fatalf("after a progress report the deadline is %v, want %v", got.Sub(began), want.Sub(began))
	}
	// an early report never shortens the deadline
	if got := startDeadline(began, first, began.Add(5*time.Second), true); !got.Equal(first) {
		t.Fatalf("an early report shortened the deadline to %v", got.Sub(began))
	}
	// and the wait never goes past the limit
	if got := startDeadline(began, began.Add(58*time.Second), began.Add(57*time.Second), true); !got.Equal(began.Add(startWaitMax)) {
		t.Fatalf("deadline went past the limit: %v", got.Sub(began))
	}
}

func TestCountSinceOnlyCountsThisStart(t *testing.T) {
	p := filepath.Join(t.TempDir(), "engine.log")
	old := "level=warning msg=\"start-up is slow: 5s so far\"\n"
	if err := os.WriteFile(p, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := countSince(p, int64(len(old)), "start-up is slow"); n != 0 {
		t.Fatalf("counted %d lines of the previous start", n)
	}
	f, _ := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString(old + "other\n" + old)
	f.Close()
	if n := countSince(p, int64(len(old)), "start-up is slow"); n != 2 {
		t.Fatalf("counted %d, want 2", n)
	}
	if n := countSince(filepath.Join(t.TempDir(), "missing"), 0, "x"); n != 0 {
		t.Fatalf("missing file counted %d", n)
	}
}
