package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// "Update now" on information from a check made days ago (the PC slept with the window open) installs the
// version that is newest now, not the one that was newest back then.
func TestInstallChecksAgainWhenTheInformationIsOld(t *testing.T) {
	rootDir = t.TempDir()
	t.Setenv("NETMERGE_UPDATE_API", "test")
	exe := append([]byte("MZ"), make([]byte, 1<<20)...)
	h := sha256.Sum256(exe)
	sum := hex.EncodeToString(h[:])
	var mu sync.Mutex
	var fetched []string
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/"+updateRepo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"tag_name": "v99.0.0", "assets": []map[string]string{
			{"name": "NetMerge.exe", "browser_download_url": srv.URL + "/new/NetMerge.exe", "digest": "sha256:" + sum},
		}})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		fetched = append(fetched, r.URL.Path)
		mu.Unlock()
		w.Write(exe)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()
	oldAPI := updateAPI
	updateAPI = srv.URL
	updMu.Lock()
	saved := upd
	upd = UpdateState{Status: "idle", Available: true, Latest: "98.0.0", Checked: time.Now().Add(-90 * time.Hour).Unix(),
		asset: srv.URL + "/old/NetMerge.exe", sha: sum}
	updMu.Unlock()
	defer func() { updateAPI = oldAPI; updMu.Lock(); upd = saved; updMu.Unlock() }()

	err := installUpdate() // off Windows the updater cannot start, so it stops right after the download
	if err == nil || !strings.Contains(err.Error(), "only available on Windows") {
		t.Fatalf("install: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(fetched) != 1 || fetched[0] != "/new/NetMerge.exe" {
		t.Fatalf("downloaded %v, want only the version found by checking again", fetched)
	}
	if got := updateSnapshot().Latest; got != "99.0.0" {
		t.Fatalf("latest %q", got)
	}
}

// When the old information cannot be checked again (no internet yet after waking), nothing old is installed.
func TestInstallWithOldInformationAndNoInternetInstallsNothing(t *testing.T) {
	rootDir = t.TempDir()
	t.Setenv("NETMERGE_UPDATE_API", "test")
	var mu sync.Mutex
	downloads := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		downloads++
		mu.Unlock()
	}))
	oldURL := srv.URL
	srv.Close() // nothing answers there any more
	oldAPI := updateAPI
	updateAPI = oldURL
	updMu.Lock()
	saved := upd
	upd = UpdateState{Status: "idle", Available: true, Latest: "98.0.0", Checked: time.Now().Add(-90 * time.Hour).Unix(),
		asset: oldURL + "/old/NetMerge.exe", sha: strings.Repeat("ab", 32)}
	updMu.Unlock()
	defer func() { updateAPI = oldAPI; updMu.Lock(); upd = saved; updMu.Unlock() }()

	err := installUpdate()
	if err == nil || !strings.Contains(err.Error(), "could not check for the newest version first") {
		t.Fatalf("install: %v", err)
	}
	if s := updateSnapshot(); s.Status != "idle" {
		t.Fatalf("status %q after a failed check", s.Status)
	}
	mu.Lock()
	defer mu.Unlock()
	if downloads != 0 {
		t.Fatalf("%d downloads", downloads)
	}
}

// "Update now" while the internet has just gone (a Wi-Fi that dropped a moment ago) tells the user what to do in
// plain words; the technical reason, with the download address, stays out of the window.
func TestInstallWithNoInternetSaysSoPlainly(t *testing.T) {
	rootDir = t.TempDir()
	t.Setenv("NETMERGE_UPDATE_API", "test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	gone := srv.URL
	srv.Close() // nothing answers there any more
	updMu.Lock()
	saved := upd
	upd = UpdateState{Status: "idle", Available: true, Latest: "98.0.0", Checked: time.Now().Unix(),
		asset: gone + "/v98.0.0/NetMerge.exe", sha: strings.Repeat("ab", 32)}
	updMu.Unlock()
	defer func() { updMu.Lock(); upd = saved; updMu.Unlock() }()

	err := installUpdate()
	if err != errDownloadUnreachable {
		t.Fatalf("install: %v, want %v", err, errDownloadUnreachable)
	}
	s := updateSnapshot()
	if s.Status != "idle" || s.Error != errDownloadUnreachable.Error() {
		t.Fatalf("status %q, error %q", s.Status, s.Error)
	}
	if strings.Contains(s.Error, gone) || strings.Contains(s.Error, "dial tcp") {
		t.Fatalf("the window would show the technical reason: %q", s.Error)
	}
}

// A download cut off part-way says so plainly too.
func TestInstallInterruptedDownloadSaysSoPlainly(t *testing.T) {
	rootDir = t.TempDir()
	t.Setenv("NETMERGE_UPDATE_API", "test")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "2000000")
		w.Write(make([]byte, 1000))
		w.(http.Flusher).Flush()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	}))
	defer srv.Close()
	updMu.Lock()
	saved := upd
	upd = UpdateState{Status: "idle", Available: true, Latest: "98.0.0", Checked: time.Now().Unix(),
		asset: srv.URL + "/v98.0.0/NetMerge.exe", sha: strings.Repeat("ab", 32)}
	updMu.Unlock()
	defer func() { updMu.Lock(); upd = saved; updMu.Unlock() }()

	if err := installUpdate(); err != errDownloadInterrupted {
		t.Fatalf("install: %v, want %v", err, errDownloadInterrupted)
	}
	if s := updateSnapshot(); s.Status != "idle" {
		t.Fatalf("status %q", s.Status)
	}
}
