package main

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func withShareFirewall(t *testing.T, fn func(on bool, port, ssPort int) error) {
	t.Helper()
	settings = defaultSettings()
	updateSettings(func(s *Settings) { s.Share = &ShareSettings{Enabled: true, Pass: "pw", Port: 7890, SSPort: 8388} })
	shareFwMu.Lock()
	shareFwKey, shareFwFails, setShareFirewallFn = "", 0, fn
	shareFwMu.Unlock()
	t.Cleanup(func() {
		shareFwMu.Lock()
		shareFwKey, shareFwFails, setShareFirewallFn = "", 0, setShareFirewall
		shareFwMu.Unlock()
	})
}

// Starting merging and a reload sync the rule at the same moment; the netsh runs must not overlap (they deleted
// each other's rule and Windows Firewall refused both) and the rule is written once.
func TestShareFirewallSyncsOneAtATime(t *testing.T) {
	rootDir = t.TempDir()
	var running, overlaps, calls int32
	withShareFirewall(t, func(on bool, port, ssPort int) error {
		if atomic.AddInt32(&running, 1) > 1 {
			atomic.AddInt32(&overlaps, 1)
		}
		atomic.AddInt32(&calls, 1)
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&running, -1)
		return nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); syncShareFirewall() }()
	}
	wg.Wait()
	if overlaps != 0 || calls != 1 {
		t.Fatalf("overlapping runs %d, runs %d; want 0 and 1", overlaps, calls)
	}
}

// A rule Windows refused is tried again at the next syncs, a few times, instead of staying missing all run.
func TestShareFirewallRetriesAfterFailure(t *testing.T) {
	rootDir = t.TempDir()
	var calls int
	fail := true
	withShareFirewall(t, func(on bool, port, ssPort int) error {
		calls++
		if fail {
			return errors.New("refused")
		}
		return nil
	})
	syncShareFirewall()
	fail = false
	syncShareFirewall()
	syncShareFirewall()
	if calls != 2 {
		t.Fatalf("runs %d, want 2 (one failed, one retry, then nothing to do)", calls)
	}

	// a firewall that always refuses is given up on after a few tries
	shareFwMu.Lock()
	shareFwKey = ""
	shareFwMu.Unlock()
	calls, fail = 0, true
	for i := 0; i < 10; i++ {
		syncShareFirewall()
	}
	if calls != shareFwTries {
		t.Fatalf("runs %d, want %d", calls, shareFwTries)
	}
}
