package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// swapStartAgain records the restarts that are handed over to wait for a connection.
func swapStartAgain(t *testing.T) *[]int {
	var got []int
	old := startAgain
	startAgain = func(e *Engine, stops int) { got = append(got, stops) }
	t.Cleanup(func() { startAgain = old })
	return &got
}

func noConnections(t *testing.T) {
	oldRoot, oldSettings := rootDir, getSettings()
	rootDir = t.TempDir()
	updateSettings(func(s *Settings) { *s = defaultSettings(); s.Links = nil })
	t.Cleanup(func() { updateSettings(func(s *Settings) { *s = oldSettings }); rootDir = oldRoot })
}

// The Wi-Fi drops for a moment while the PC is too busy for the engine to take the new settings: NetMerge restarts
// the engine, which fails as no connection is there. Merging used to stay off from then on, although the user never
// turned it off; now the restart waits for a connection.
func TestRestartWithoutAConnectionWaitsForOne(t *testing.T) {
	noConnections(t)
	got := swapStartAgain(t)
	e := &Engine{running: true} // its controller does not answer, so the reload fails
	if err := e.Apply(); err == nil {
		t.Fatal("the engine started without a connection")
	}
	if len(*got) != 1 || (*got)[0] != e.stopCount() {
		t.Fatalf("waiting restarts %v at stop %d; want one that only a later stop ends", *got, e.stopCount())
	}
	e = &Engine{}
	e.restartAfter("engine exited unexpectedly")
	if len(*got) != 2 || (*got)[1] != e.stopCount() {
		t.Fatalf("after a crash: waiting restarts %v at stop %d", *got, e.stopCount())
	}
}

// Turning merging off (or quitting) while the engine is being restarted wins over the restart.
func TestStopDuringARestartWins(t *testing.T) {
	noConnections(t)
	got := swapStartAgain(t)
	e := &Engine{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(300 * time.Millisecond)
		e.Stop()
	}()
	e.restartAfter("engine exited unexpectedly")
	<-done
	if _, msg, _, _ := e.Status(); msg != "" || len(*got) != 0 {
		t.Fatalf("started again after merging was turned off: %q, %v", msg, *got)
	}
}

// With a connection there but the engine failing, only a few more tries are made.
func TestStartingAgainGivesUp(t *testing.T) {
	starts := 0
	keepStarting("starting again", restartTries,
		func() bool { return false },
		func() bool { return true },
		func() bool { return false },
		func() error { starts++; return errors.New("The engine did not respond.") },
		func(time.Duration) {},
	)
	if starts != restartTries {
		t.Fatalf("tried %d times, want %d", starts, restartTries)
	}
}

// slowReload stands in for an engine that calls during while it loads the settings, then answers.
func slowReload(t *testing.T, during func()) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		during()
		w.WriteHeader(204)
	}))
	oldAddr, oldTimeout := reloadAddr, apiClient.Timeout
	reloadAddr, apiClient.Timeout = strings.TrimPrefix(srv.URL, "http://"), 50*time.Millisecond
	t.Cleanup(func() { reloadAddr, apiClient.Timeout = oldAddr, oldTimeout; srv.Close() })
}

// On a busy PC the engine takes longer to load the settings than an ordinary question may take: it is not restarted.
func TestSlowReloadIsNotARestart(t *testing.T) {
	noConnections(t)
	got := swapStartAgain(t)
	slowReload(t, func() { time.Sleep(200 * time.Millisecond) })
	e := &Engine{running: true}
	if err := e.Apply(); err != nil {
		t.Fatal(err)
	}
	if e.stopCount() != 0 || len(*got) != 0 || e.reloads != 1 {
		t.Fatalf("stops %d, restarts %v, reloads %d; want only one reload", e.stopCount(), *got, e.reloads)
	}
}

// Merging turned off while the engine is still loading the settings stays off.
func TestStopDuringAReloadWins(t *testing.T) {
	noConnections(t)
	got := swapStartAgain(t)
	e := &Engine{running: true}
	slowReload(t, func() {
		e.Stop()
		panic(http.ErrAbortHandler) // the engine closes without an answer
	})
	if err := e.Apply(); err != nil {
		t.Fatal(err)
	}
	if running, _, _, _ := e.Status(); running || e.stopCount() != 1 || len(*got) != 0 {
		t.Fatalf("running %v, stops %d, restarts %v after merging was turned off", running, e.stopCount(), *got)
	}
}
