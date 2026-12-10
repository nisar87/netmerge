package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A save of the usage on a slow disk must not hold up the sampler, which adds to the usage and reads it every
// second (a report showed the window's numbers stuck for over a minute in that step).
func TestUsageSaveDoesNotBlockSampler(t *testing.T) {
	rootDir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(rootDir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	usageMu.Lock()
	usage, usageLoaded, usageDirty, ctrNow = map[string]map[string][2]uint64{}, true, false, map[string]ctrLink{"Wi-Fi": {Idx: 3, Rx: 1, Tx: 2}}
	usageMu.Unlock()
	t.Cleanup(func() { usageWriteFile = os.WriteFile; ctrNow = nil })

	usageAdd("Wi-Fi", 100, 50)
	release, writing := make(chan struct{}), make(chan struct{}, 4)
	usageWriteFile = func(name string, b []byte, perm os.FileMode) error {
		writing <- struct{}{}
		<-release
		return os.WriteFile(name, b, perm)
	}
	done := make(chan struct{})
	go func() { usageSave(); close(done) }()
	<-writing // the save is now stuck writing

	quick := make(chan struct{})
	go func() {
		usageAdd("Wi-Fi", 10, 5)
		usageSum("Wi-Fi", 1)
		close(quick)
	}()
	select {
	case <-quick:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("adding to the usage waited for the file to be written")
	}
	close(release)
	<-done

	// the first save holds what was there when it started; the later bytes go out with the next save
	b, err := os.ReadFile(usagePath())
	if err != nil {
		t.Fatal(err)
	}
	if want := `[100,50]`; !strings.Contains(string(b), want) {
		t.Fatalf("saved usage %s, want %s in it", b, want)
	}
	if _, err := os.Stat(countersPath()); err != nil {
		t.Fatalf("counters not saved: %v", err)
	}
	usageMu.Lock()
	dirty := usageDirty
	usageMu.Unlock()
	if !dirty {
		t.Fatal("bytes added during the save are not marked for the next save")
	}
	usageWriteFile = os.WriteFile
	usageSave()
	b, _ = os.ReadFile(usagePath())
	if want := `[110,55]`; !strings.Contains(string(b), want) {
		t.Fatalf("saved usage %s, want %s in it", b, want)
	}
}

// A failed write is tried again at the next save.
func TestUsageSaveRetriesAfterFailedWrite(t *testing.T) {
	rootDir = t.TempDir() // no data folder: the write fails
	usageMu.Lock()
	usage, usageLoaded, usageDirty, ctrNow = map[string]map[string][2]uint64{}, true, false, nil
	usageMu.Unlock()
	usageAdd("Ethernet", 1, 1)
	usageSave()
	usageMu.Lock()
	dirty := usageDirty
	usageMu.Unlock()
	if !dirty {
		t.Fatal("a failed save is not tried again")
	}
}
