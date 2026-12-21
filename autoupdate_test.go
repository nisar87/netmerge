package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestQuietNow(t *testing.T) {
	if ok, _ := quietNow(Snapshot{TotalDown: 1000, TotalUp: 500}); !ok {
		t.Fatal("a nearly idle PC is quiet")
	}
	if ok, why := quietNow(Snapshot{TotalDown: 2 << 20}); ok || why != "traffic" {
		t.Fatalf("a download is not quiet (%v %q)", ok, why)
	}
	// an audio call moves little, but it is a call
	call := Snapshot{TotalDown: 8 << 10, Apps: []AppStat{{Process: "Zoom.exe", Down: 6 << 10, Up: 6 << 10}}}
	if ok, why := quietNow(call); ok || why != "a call" {
		t.Fatalf("a call is not quiet (%v %q)", ok, why)
	}
	// a call app open but idle is fine
	idle := Snapshot{Apps: []AppStat{{Process: "ms-teams.exe", Down: 200, Up: 100}}}
	if ok, _ := quietNow(idle); !ok {
		t.Fatal("an idle call app is quiet")
	}
	if ok, _ := quietNow(Snapshot{Devices: []DeviceStat{{Down: 1 << 20}}}); ok {
		t.Fatal("a phone using proxy sharing is not quiet")
	}
}

func TestAutoInstallerWaitsForQuietSpell(t *testing.T) {
	t0 := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	s := defaultSettings()
	u := UpdateState{Available: true, Status: "idle", Latest: "9.9.9"}
	busy, quiet := Snapshot{TotalDown: 1 << 20}, Snapshot{}
	a := newAutoInstaller(t0)

	// not in the first minutes after start, even when quiet
	if v := a.due(t0.Add(time.Minute), s, u, quiet); v != "" {
		t.Fatalf("installed %q one minute after start", v)
	}
	// quiet since minute 1: due at minute 11, but traffic at minute 8 starts the count again
	if v := a.due(t0.Add(8*time.Minute), s, u, busy); v != "" {
		t.Fatal("installed during traffic")
	}
	if v := a.due(t0.Add(9*time.Minute), s, u, quiet); v != "" {
		t.Fatal("installed at the start of a quiet spell")
	}
	if v := a.due(t0.Add(18*time.Minute), s, u, quiet); v != "" {
		t.Fatal("installed after 9 quiet minutes")
	}
	if v := a.due(t0.Add(19*time.Minute), s, u, quiet); v != "9.9.9" {
		t.Fatalf("not installed after 10 quiet minutes (%q)", v)
	}
	// a failed install is tried again a few times, then left for the next version
	for i := 2; i <= autoMaxTries; i++ {
		if v := a.due(t0.Add(time.Duration(19+i)*time.Minute), s, u, quiet); v != "9.9.9" {
			t.Fatalf("try %d not made", i)
		}
	}
	if v := a.due(t0.Add(40*time.Minute), s, u, quiet); v != "" {
		t.Fatal("tried more than the limit")
	}
	u.Latest = "9.9.10"
	if v := a.due(t0.Add(41*time.Minute), s, u, quiet); v != "9.9.10" {
		t.Fatal("a newer version was not tried")
	}
}

func TestAutoInstallerRespectsSettingsAndState(t *testing.T) {
	t0 := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	later := t0.Add(time.Hour)
	u := UpdateState{Available: true, Status: "idle", Latest: "9.9.9"}
	for name, c := range map[string]struct {
		s Settings
		u UpdateState
	}{
		"install by itself off": {Settings{NoAutoInstall: true}, u},
		"update checks off":     {Settings{NoUpdateCheck: true}, u},
		"no update":             {Settings{}, UpdateState{Status: "idle"}},
		"already downloading":   {Settings{}, UpdateState{Available: true, Status: "downloading", Latest: "9.9.9"}},
	} {
		a := newAutoInstaller(t0)
		a.due(t0.Add(30*time.Minute), c.s, c.u, Snapshot{})
		if v := a.due(later, c.s, c.u, Snapshot{}); v != "" {
			t.Errorf("%s: installed %q", name, v)
		}
	}
}

func TestResumeStateAfterUpdate(t *testing.T) {
	rootDir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(rootDir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, ok := takeResumeState(now); ok {
		t.Fatal("a note without an update")
	}
	write := func(r resumeState) {
		b, _ := json.Marshal(r)
		if err := os.WriteFile(dataPath(resumeFile), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(resumeState{Merging: false, Auto: true, From: "3.23.14", At: now.Add(-time.Minute).Unix()})
	r, ok := takeResumeState(now)
	if !ok || r.Merging || !r.Auto || r.From != "3.23.14" {
		t.Fatalf("got %+v %v", r, ok)
	}
	if _, err := os.Stat(dataPath(resumeFile)); !os.IsNotExist(err) {
		t.Fatal("the note is used once only")
	}
	// merging stays off after the update even with "merge on launch" on, and comes back on with it off
	if mergeAtStart(true, r, true) {
		t.Fatal("merging was off before the update but started after it")
	}
	if !mergeAtStart(false, resumeState{Merging: true}, true) {
		t.Fatal("merging was on before the update but not after it")
	}
	if !mergeAtStart(true, resumeState{}, false) || mergeAtStart(false, resumeState{}, false) {
		t.Fatal("without an update, merge on launch decides")
	}
	// a note left from an update that never happened is ignored
	write(resumeState{Merging: true, At: now.Add(-time.Hour).Unix()})
	if _, ok := takeResumeState(now); ok {
		t.Fatal("a stale note was used")
	}
}
