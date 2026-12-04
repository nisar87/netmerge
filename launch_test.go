package main

import (
	"errors"
	"testing"
	"time"
)

// A PC that starts with no connection at all must still start merging when one is made minutes later,
// instead of giving up after a couple of minutes.
func TestStartOnLaunchWaitsForAConnection(t *testing.T) {
	waits, starts, on := 0, 0, false
	link := false
	startOnLaunch(
		func() bool { return on },
		func() bool { return link },
		func() bool { return false },
		func() error {
			starts++
			if !link {
				return errors.New("No internet connection found.")
			}
			on = true
			return nil
		},
		func(time.Duration) {
			waits++
			if waits == 200 { // about 17 minutes in
				link = true
			}
		},
	)
	if !on {
		t.Fatal("merging did not start when the connection appeared")
	}
	if starts != 2 {
		t.Fatalf("tried to start %d times; want once without a connection and once when it appeared", starts)
	}
}

// With a connection there but the engine failing, it still gives up after launchTries.
func TestStartOnLaunchGivesUp(t *testing.T) {
	starts := 0
	startOnLaunch(
		func() bool { return false },
		func() bool { return true },
		func() bool { return false },
		func() error { starts++; return errors.New("The engine did not respond.") },
		func(time.Duration) {},
	)
	if starts != launchTries {
		t.Fatalf("tried %d times, want %d", starts, launchTries)
	}
}

// Using the power switch ends the wait for good.
func TestStartOnLaunchStopsOnManualPower(t *testing.T) {
	stopped, starts := false, 0
	startOnLaunch(
		func() bool { return false },
		func() bool { return false },
		func() bool { return stopped },
		func() error { starts++; return errors.New("No internet connection found.") },
		func(time.Duration) { stopped = true },
	)
	if starts != 1 {
		t.Fatalf("tried %d times after the user took over, want 1", starts)
	}
}
