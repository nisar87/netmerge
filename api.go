package main

import (
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// set once the user has used the power switch, so start-up retries never fight their choice
var manualPower atomic.Bool

//go:embed ui
var uiFS embed.FS

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	if code == 403 || code == 405 {
		count("api.refused") // another website or program tried the API
	} else {
		logf("answered %d: %s (%s)", code, firstLine(msg), where(2))
	}
	w.WriteHeader(code)
	writeJSON(w, map[string]string{"error": msg})
}

// Only our own page may talk to the API: the Host header must be local (blocks DNS-rebinding) and
// changes need the custom header plus a local Origin (blocks other websites from driving the app).
func guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && !strings.HasPrefix(o, "http://127.0.0.1:") && !strings.HasPrefix(o, "http://localhost:") {
			writeErr(w, 403, "forbidden")
			return
		}
		if r.Method != "GET" && r.Header.Get("X-NetMerge") != "1" {
			writeErr(w, 403, "forbidden")
			return
		}
		h(w, r)
	}
}

// action is guard for endpoints that change something: they answer only POST, which needs the X-NetMerge header.
// A GET can be made by any website (an image or a link pointing at 127.0.0.1:9196), so a GET must never turn
// merging off, quit, start a speed test (mobile data) or change settings.
func action(h http.HandlerFunc) http.HandlerFunc {
	return guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, 405, "use POST")
			return
		}
		h(w, r)
	})
}

func hostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := strings.ToLower(r.Host)
		if h != "127.0.0.1:9196" && h != "localhost:9196" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

var quitCh = make(chan struct{})
var quitOnce sync.Once

func requestQuit() {
	quitOnce.Do(func() {
		logf("quit asked by %s", where(3))
		close(quitCh)
	})
}

func routes() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(uiFS, "ui")
	mux.Handle("/", http.FileServer(http.FS(sub)))

	mux.HandleFunc("/api/state", guard(func(w http.ResponseWriter, r *http.Request) {
		s := getSettings()
		s.Secret = ""
		writeJSON(w, map[string]any{"snap": getSnapshot(), "settings": s, "test": getTest(), "adapters": getAdapters(false), "block": blockSummary(), "conflict": detectConflict(), "legacyDownloads": legacyDownloadCount()})
	}))

	mux.HandleFunc("/api/power", action(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			On bool `json:"on"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		manualPower.Store(true)
		logf("merging switched %s in the window", map[bool]string{true: "on", false: "off"}[req.On])
		if req.On {
			if err := engine.Start(); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
		} else {
			engine.Stop()
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/settings", action(func(w http.ResponseWriter, r *http.Request) {
		var in Settings
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, 400, "bad settings")
			return
		}
		old := getSettings()
		// Take only what the page is allowed to change, and merge links by name, so a page that is a
		// moment out of date can never wipe newer values (new adapters, shares set by a speed test).
		ns := updateSettings(func(s *Settings) {
			for i := range s.Links {
				for _, il := range in.Links {
					if il.Name == s.Links[i].Name {
						s.Links[i].Label, s.Links[i].Enabled, s.Links[i].Weight = il.Label, il.Enabled, il.Weight
						s.Links[i].QuotaGB = il.QuotaGB
						s.Links[i].Role = il.Role
					}
				}
			}
			s.Mode = "fast"
			if in.Mode == "stable" {
				s.Mode = "stable"
			} else if strings.HasPrefix(in.Mode, "link:") {
				for _, l := range s.Links {
					if in.Mode == "link:"+l.Name {
						s.Mode = in.Mode
					}
				}
			}
			s.AppRules, s.BypassIPs, s.StableDomains = in.AppRules, in.BypassIPs, in.StableDomains
			s.VPNLink, s.AutoStart, s.MergeOnLaunch = in.VPNLink, in.AutoStart, in.MergeOnLaunch
			s.BuiltinDNS, s.DebugLog = in.BuiltinDNS, in.DebugLog
			s.ClassicBalance = in.ClassicBalance
			s.NoUpdateCheck = in.NoUpdateCheck
			s.NoAutoInstall = in.NoAutoInstall
			s.NoCallProtect = in.NoCallProtect
			s.NoDiagnostics = in.NoDiagnostics
			s.SetupDone = s.SetupDone || in.SetupDone
			s.QuotaReset, s.QuotaAction = in.QuotaReset, in.QuotaAction
		})
		logSettingsChange(old, ns)
		if ns.NoDiagnostics && !old.NoDiagnostics {
			_ = os.Remove(dataPath("crash.txt")) // a crash report not sent yet is not sent later either
		}
		go safely("quota check", quotaCheck)
		if ns.AutoStart != old.AutoStart {
			if err := setAutoStart(ns.AutoStart); err != nil {
				logf("autostart: %v", err)
				updateSettings(func(s *Settings) { s.AutoStart = old.AutoStart })
				writeErr(w, 500, "Could not change start-with-Windows: "+err.Error())
				return
			}
		}
		applyStart := time.Now()
		if err := engine.Apply(); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		// an app given another line, or a line switched off: move what is already open (move.go)
		go safely("move connections", func() { moveAfterChange(old, ns, applyStart) })
		writeJSON(w, map[string]bool{"ok": true})
	}))

	// your answer to "your rule keeps a call on an unsteady line" (callwatch.go)
	mux.HandleFunc("/api/calladvice", action(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Answer string `json:"answer"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, 400, "bad answer")
			return
		}
		old, ns, err := answerCall(in.Answer)
		if err != nil {
			writeErr(w, 409, err.Error())
			return
		}
		if in.Answer == "auto" {
			applyStart := time.Now()
			if err := engine.Apply(); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			go safely("move connections", func() { moveAfterChange(old, ns, applyStart) })
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))

	registerBlockRoutes(mux)
	registerUsageRoutes(mux)
	registerOutageRoutes(mux)
	registerShareRoutes(mux)
	registerUpdateRoutes(mux)
	registerDiagnosticsRoutes(mux)
	registerHistoryRoutes(mux)
	registerBackupRoutes(mux)
	registerPresetRoutes(mux)
	registerDNSRoutes(mux)
	registerLegacyDownloadRoutes(mux)
	// errors the window met (script errors), so they show in the log
	mux.HandleFunc("/api/clientlog", action(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Kind string `json:"kind"`
			Msg  string `json:"msg"`
			Src  string `json:"src"`
			Line int    `json:"line"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&in); err == nil {
			kind := "error"
			if in.Kind == "promise" {
				kind = "promise"
			}
			clientError(kind, in.Msg, in.Src, in.Line)
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/events", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"events": allEvents()})
	}))

	mux.HandleFunc("/api/linkforget", action(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name string `json:"name"`
		}
		if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil {
			writeErr(w, 400, "bad request")
			return
		}
		if err := forgetLink(in.Name); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if err := engine.Apply(); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/rescan", action(func(w http.ResponseWriter, r *http.Request) {
		syncLinks(getAdapters(true))
		writeJSON(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/speedtest", action(func(w http.ResponseWriter, r *http.Request) {
		go safely("speed test", runSpeedTest)
		writeJSON(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/applyweights", action(func(w http.ResponseWriter, r *http.Request) {
		t := getTest()
		updateSettings(func(s *Settings) {
			for i := range s.Links {
				if v, ok := t.Suggest[s.Links[i].Name]; ok {
					s.Links[i].Weight = v
				}
			}
		})
		if err := engine.Apply(); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("/api/log", guard(func(w http.ResponseWriter, r *http.Request) {
		name := "netmerge.log"
		switch r.URL.Query().Get("f") {
		case "engine":
			name = "engine.log"
		case "rates":
			name = "rates.log"
		}
		writeJSON(w, map[string]string{"text": tailFile(filepath.Join(rootDir, "data", name), 300)})
	}))

	mux.HandleFunc("/api/quit", action(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"ok": true})
		go func() { time.Sleep(300 * time.Millisecond); requestQuit() }()
	}))

	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]int{"pid": os.Getpid()}) })
	return hostGuard(mux)
}
