package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Engine struct {
	mu            sync.Mutex
	applyMu       sync.Mutex // serialises config reloads
	startMu       sync.Mutex // one start at a time; never held by Status, so the window never waits for a start
	cmd           *exec.Cmd
	running       bool
	startedAt     time.Time
	lastError     string
	version       string
	restarts      int
	restartWindow time.Time
	appliedKey    string
	working       map[string]bool // lines that worked when the engine last loaded its settings
	reloads       int             // config reloads; a reload resets the engine's selectors, so the dispatcher sets them again
	apiFails      int
	stops         int // how often merging was stopped, so a restart that is still waiting notices a later stop
}

var engine = &Engine{}

// oldCoreDir is where versions before 3.18 kept a separately downloaded engine program. It is removed at start.
func oldCoreDir() string { return filepath.Join(rootDir, "core") }

var apiClient = &http.Client{Timeout: 4 * time.Second}

// reloadClient asks the engine to load new settings. On a very busy PC that can take longer than 4 s; giving up then
// restarted an engine that was only slow, which cut every connection and left merging off until the new one was up
// (minutes, on such a PC). An engine that really hangs is found by Check meanwhile.
var (
	reloadClient = &http.Client{Timeout: 20 * time.Second}
	reloadAddr   = apiAddr // swapped by tests
)

func apiReq(method, path string, body any) ([]byte, int, error) {
	return apiReqTo(apiClient, apiAddr, method, path, body)
}

// apiReqTo asks the engine's controller at addr. A reply cut short (the engine stopped or was closed by Windows
// while answering) is an error, not a short body: callers used to get half a JSON document with status 200 and
// logged it as "unexpected end of JSON input".
func apiReqTo(client *http.Client, addr, method, path string, body any) ([]byte, int, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, "http://"+addr+path, rd)
	req.Header.Set("Authorization", "Bearer "+getSettings().Secret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return b, resp.StatusCode, nil
}

func engineAlive() (string, bool) {
	b, code, err := apiReq("GET", "/version", nil)
	if err != nil || code != 200 {
		return "", false
	}
	var v struct {
		Version string `json:"version"`
	}
	_ = json.Unmarshal(b, &v)
	return v.Version, true
}

// activeKey identifies the set of connections (and shares) the engine should currently be using.
func activeKey() string {
	var parts []string
	for _, l := range activeLinks(getSettings()) {
		parts = append(parts, fmt.Sprintf("%s:%d:%v", l.Name, l.Weight, l.Dead))
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

func (e *Engine) Status() (bool, string, time.Time, string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running, e.lastError, e.startedAt, e.version
}

type procOf struct{ pid int }

func (p procOf) Pid() int { return p.pid }

func (e *Engine) AppliedKey() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.appliedKey
}

// LoadID changes whenever the engine loaded its settings again (start or reload).
func (e *Engine) LoadID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return fmt.Sprintf("%s|%d|%d", e.appliedKey, e.startedAt.Unix(), e.reloads)
}

// Adopt an engine left running by a previous NetMerge session.
func (e *Engine) Adopt() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if v, ok := engineAlive(); ok {
		if !strings.HasPrefix(v, "nmengine") {
			// an engine program of an older NetMerge version is still running: replace it with the built-in one
			logf("engine %s from an older version is still running - starting the built-in engine instead", v)
			e.mu.Unlock()
			stopOwnEngines()
			err := e.Start()
			e.mu.Lock()
			if err != nil {
				logf("start after replacing the old engine: %v", err)
			}
			return
		}
		e.running, e.version, e.startedAt = true, v, time.Now()
		logf("re-attached to running engine %s", v)
		return
	}
	// an engine of ours we cannot talk to (left over from an old session) - remove it; other programs' are left alone
	stopOwnEngines()
}

// engineCommand: the engine is built into NetMerge.exe and runs as a second process of it (-engine).
func engineCommand() (string, []string) {
	exe, _ := os.Executable()
	return exe, []string{"-engine", "-d", configDir()}
}

func (e *Engine) setError(msg string) {
	e.mu.Lock()
	e.lastError = msg
	e.mu.Unlock()
}

// Start starts the engine. The lock that Status uses is only taken for a moment, so the window keeps answering
// while the engine starts.
func (e *Engine) Start() error {
	e.startMu.Lock()
	defer e.startMu.Unlock()
	e.mu.Lock()
	running := e.running
	e.mu.Unlock()
	if running {
		return nil
	}
	return e.startEngine()
}

func (e *Engine) startEngine() error {
	logf("starting merging (asked by %s)", where(3))
	if msg := detectConflictNow(); msg != "" {
		e.setError(msg)
		logf("not starting: %s", msg)
		return fmt.Errorf("%s", msg)
	}
	links := activeLinks(getSettings())
	if len(links) == 0 {
		msg := "No internet connection found. Plug in or connect at least one, then try again."
		e.setError(msg)
		return fmt.Errorf("%s", msg)
	}
	stopOwnEngines()
	if err := writeConfig(); err != nil {
		e.setError("Could not write config: " + err.Error())
		return err
	}
	syncShareFirewall()
	logPath := filepath.Join(rootDir, "data", "engine.log")
	if st, err := os.Stat(logPath); err == nil && st.Size() > 8<<20 {
		_ = os.Rename(logPath, logPath+".old")
	}
	lf, _ := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	var logStart int64
	if st, err := os.Stat(logPath); err == nil {
		logStart = st.Size() // error messages quote only what this start wrote, not the previous engine's lines
	}
	exe, args := engineCommand()
	cmd := hiddenCmd(exe, args...)
	pr, pw, perr := os.Pipe()
	if perr != nil {
		cmd.Stdout, cmd.Stderr = lf, lf
	} else {
		cmd.Stdout, cmd.Stderr = pw, pw
	}
	if err := cmd.Start(); err != nil {
		if perr == nil {
			pr.Close()
			pw.Close()
		}
		if lf != nil {
			lf.Close()
		}
		e.setError("Could not start engine: " + err.Error())
		return err
	}
	if perr == nil {
		pw.Close() // the engine holds its own copy; we read until it exits
		go pumpEngineLog(pr, lf)
	}
	rememberEngine(cmd.Process.Pid, exe)
	e.mu.Lock()
	e.cmd = cmd
	e.mu.Unlock()
	exited := make(chan error, 1)
	go func() {
		exited <- cmd.Wait()
		if perr != nil && lf != nil {
			lf.Close()
		}
	}()

	began := time.Now()
	deadline, slowSeen := began.Add(startWait), 0
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			msg := "The engine stopped right after starting (" + fmt.Sprint(err) + "). " + tailSince(logPath, logStart, 4)
			e.mu.Lock()
			e.lastError, e.cmd = msg, nil
			e.mu.Unlock()
			forgetEngine()
			dnsStartFailed(msg)
			logf("engine failed: %s", msg)
			return fmt.Errorf("%s", msg)
		default:
		}
		if v, ok := engineAlive(); ok {
			e.mu.Lock()
			e.running, e.version, e.startedAt, e.lastError, e.apiFails = true, v, time.Now(), "", 0
			e.appliedKey = keyOf(links)
			e.working = workingLines()
			e.mu.Unlock()
			logf("engine %s started with %d connection(s)", v, len(links))
			note("good", "Merging started with %d connection(s)", len(links))
			go e.watch(cmd, exited)
			return nil
		}
		slow := countSince(logPath, logStart, "start-up is slow")
		deadline = startDeadline(began, deadline, time.Now(), slow > slowSeen)
		slowSeen = slow
		time.Sleep(300 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
	msg := "The engine did not respond. " + tailSince(logPath, logStart, 4)
	e.mu.Lock()
	e.cmd, e.lastError = nil, msg
	e.mu.Unlock()
	// Windows can hold a process that is creating the network adapter for a while after it is killed; until it
	// is gone it keeps the engine's port, and the next start would fail on it. It stays recorded until then, so
	// the next start stops it first.
	select {
	case <-exited:
		forgetEngine()
	case <-time.After(10 * time.Second):
		logf("the engine that did not respond is still closing after 10 s")
	}
	dnsStartFailed(msg)
	return fmt.Errorf("%s", msg)
}

// How long NetMerge waits for a new engine to answer. On some PCs Windows takes more than 15 s to create the
// network adapter; the engine says every 5 s which start-up step is slow, and while it keeps saying so the wait
// goes on, up to startWaitMax.
const (
	startWait    = 15 * time.Second
	startWaitMax = 60 * time.Second
	startGrace   = 8 * time.Second
)

// startDeadline gives the new deadline for an engine start that began at began: a fresh report that start-up is
// still busy moves it to now+startGrace, never past began+startWaitMax and never earlier than it was.
func startDeadline(began, deadline, now time.Time, progressed bool) time.Time {
	if !progressed {
		return deadline
	}
	d := now.Add(startGrace)
	if limit := began.Add(startWaitMax); d.After(limit) {
		d = limit
	}
	if d.Before(deadline) {
		return deadline
	}
	return d
}

// countSince counts the lines of p after offset that contain sub.
func countSince(p string, offset int64, sub string) int {
	f, err := os.Open(p)
	if err != nil {
		return 0
	}
	defer f.Close()
	if _, err := f.Seek(offset, 0); err != nil {
		return 0
	}
	b, _ := io.ReadAll(io.LimitReader(f, 1<<20))
	return strings.Count(string(b), sub)
}

func keyOf(links []activeLink) string {
	var parts []string
	for _, l := range links {
		parts = append(parts, fmt.Sprintf("%s:%d:%v", l.Name, l.Weight, l.Dead))
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

// watch restarts the engine if it dies while it should be running. It only acts for the process
// it was started for, so a deliberate stop/start never makes an old watcher kill the new engine.
func (e *Engine) watch(cmd *exec.Cmd, exited chan error) {
	err := <-exited
	e.mu.Lock()
	current := e.cmd == cmd && e.running
	if current {
		e.running, e.cmd = false, nil
	}
	e.mu.Unlock()
	if current && endedWithSession(exitCode(err), 5*time.Second) {
		logf("the network engine was closed by Windows as the session ends (%v); not a crash", err)
		return
	}
	if current {
		raw := engineCrashText()
		logf("CRASH: the network engine stopped unexpectedly (%v)", err)
		pendingCrash(fmt.Sprintf("network engine stopped unexpectedly (%v)\n%s", err, raw))
		note("bad", "The network engine stopped unexpectedly. NetMerge is restarting it.")
		e.restartAfter(fmt.Sprintf("engine exited unexpectedly (%v)", err))
	}
}

// dbgTerminateProcess is the exit code Windows gives a console program it closes because the session is ending
// (shut down, restart or signing out).
const dbgTerminateProcess = 0x40010004

func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

func sessionIsEnding() bool {
	runMu.Lock()
	defer runMu.Unlock()
	return runEnding != ""
}

// endedWithSession reports whether the engine stopped because Windows is ending the session, not because it
// crashed. Windows can close the engine a moment before it tells NetMerge the session is ending, so for its
// session-end exit code this waits up to wait for that word.
func endedWithSession(code int, wait time.Duration) bool {
	if sessionIsEnding() {
		return true
	}
	if uint32(code) != dbgTerminateProcess {
		return false
	}
	for deadline := time.Now().Add(wait); time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
		if sessionIsEnding() {
			return true
		}
	}
	return false
}

// restartAfter restarts a dead engine, but gives up (and restores normal internet) if it keeps dying.
func (e *Engine) restartAfter(why string) {
	e.mu.Lock()
	if time.Since(e.restartWindow) > 2*time.Minute {
		e.restartWindow, e.restarts = time.Now(), 0
	}
	e.restarts++
	tooMany := e.restarts > 4
	if tooMany {
		e.lastError = "The engine keeps stopping, so merging was turned off and your normal internet is back. " + tailFile(filepath.Join(rootDir, "data", "engine.log"), 4)
	}
	e.mu.Unlock()
	if tooMany {
		logf("%s - crashed repeatedly, giving up", why)
		stopOwnEngines()
		return
	}
	logf("%s - restarting", why)
	stops := e.stopCount()
	time.Sleep(2 * time.Second)
	if e.stopCount() != stops {
		return // merging was turned off (or NetMerge is quitting) meanwhile
	}
	if err := e.Start(); err != nil {
		logf("auto-restart failed: %v", err)
		startAgain(e, stops)
	}
}

// Check notices an engine that stopped answering (also covers one adopted from an earlier session).
func (e *Engine) Check() {
	e.mu.Lock()
	running := e.running
	e.mu.Unlock()
	if !running {
		return
	}
	if msg := detectConflict(); msg != "" {
		logf("stopping merging: %s", msg)
		e.Stop()
		e.mu.Lock()
		e.lastError = msg
		e.mu.Unlock()
		return
	}
	if _, ok := engineAlive(); ok {
		e.mu.Lock()
		e.apiFails = 0
		e.mu.Unlock()
		return
	}
	e.mu.Lock()
	e.apiFails++
	dead := e.apiFails >= 3
	if dead {
		e.running, e.cmd, e.apiFails = false, nil, 0
	}
	e.mu.Unlock()
	if dead {
		stopOwnEngines()
		e.restartAfter("engine stopped answering")
	}
}

func (e *Engine) Stop() {
	e.mu.Lock()
	cmd := e.cmd
	was := e.running
	e.running, e.cmd = false, nil
	e.stops++
	e.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		stopEngineProcess(procOf{cmd.Process.Pid})
	}
	stopOwnEngines()
	forgetEngine()
	logf("merging stopped (asked by %s)", where(2))
	if was {
		note("info", "Merging stopped")
	}
}

func (e *Engine) stopCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.stops
}

// Apply writes the config and hot-reloads the engine.
func (e *Engine) Apply() error {
	e.applyMu.Lock()
	defer e.applyMu.Unlock()
	// what the settings written now contain: a line that changes while the engine loads them needs another reload
	key, now := activeKey(), workingLines()
	if err := writeConfig(); err != nil {
		return err
	}
	syncShareFirewall()
	running, _, started, _ := e.Status()
	if !running {
		return nil
	}
	began := time.Now()
	_, code, err := apiReqTo(reloadClient, reloadAddr, "PUT", "/configs?force=true", map[string]string{"path": configPath()})
	if err != nil || (code != 204 && code != 200) {
		if running, _, since, _ := e.Status(); !running || !since.Equal(started) {
			logf("the settings were not taken as the engine was stopped or restarted meanwhile")
			return nil // turned off, or restarted by Check: a new engine starts with the new settings
		}
		logf("hot reload failed (code %d, %v) - restarting engine", code, err)
		before := e.stopCount()
		e.Stop()
		time.Sleep(time.Second)
		if e.stopCount() != before+1 {
			return nil // merging was turned off (or NetMerge is quitting) meanwhile
		}
		err := e.Start()
		if err != nil {
			startAgain(e, before+1)
		}
		return err
	}
	if took := time.Since(began); took >= 2*time.Second {
		logf("the engine took %.1f s to load the settings", took.Seconds())
	}
	e.mu.Lock()
	e.appliedKey = key
	e.reloads++
	before := e.working
	e.working = now
	e.mu.Unlock()
	logf("settings applied")
	if lost := lostLines(before, now); len(lost) > 0 {
		go safely("move off lost lines", func() { moveOffLines(lost, time.Now()) })
	}
	return nil
}

// tailSince returns the last n lines written to p after offset.
func tailSince(p string, offset int64, n int) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	if _, err := f.Seek(offset, 0); err != nil {
		return ""
	}
	b, _ := io.ReadAll(io.LimitReader(f, 1<<20))
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.Contains(l, "level=info") {
			lines = append(lines, l)
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func tailFile(p string, n int) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// applyNow reloads the engine at once (a line stopped or started working, a line went away), unless the engine is off
// or already has these connections.
func applyNow(why string) {
	go safely("apply", func() {
		if running, _, _, _ := engine.Status(); !running || engine.AppliedKey() == activeKey() {
			return
		}
		logf("%s - updating the engine", why)
		logErr("update the engine after "+why, engine.Apply())
	})
}
