package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScrubTakesOutWhatPointsAtAPerson(t *testing.T) {
	in := `2026-11-13 10:00:00  device 192.168.1.37: mac=a4:5e:60:12:34:56 name="Ali's iPhone"
2026-11-13 10:00:01  problem: save settings: open C:\Users\Nisar Ahmad\NetMerge\data\settings.json.tmp: denied (settings.go:112)
2026-11-13 10:00:02  public 39.45.123.200 ipv6 2400:adc5:1a3::12 fe80::1%12 host=desktop-ab12
2026-11-13 10:00:03  engine 3.18.1 at 15:04:05 build 26100.2314
2026-11-13 10:00:04  update: the download could not start: Get "https://files.example/asset/6fa6?sig=s1gnature&jwt=t0ken": EOF`
	out := scrub(in)
	for _, bad := range []string{"192.168.1.37", "a4:5e:60", "Ali", "Nisar", "39.45.123", "2400:adc5", "fe80::1", "desktop-ab12", "s1gnature", "t0ken"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q still in the scrubbed text:\n%s", bad, out)
		}
	}
	for _, keep := range []string{"192.168.x.x", "39.45.x.x", `C:\Users\(user)\NetMerge`, "3.18.1", "15:04:05", "26100.2314", "settings.go:112", "2026-11-13 10:00:03", "https://files.example/asset/6fa6", ": EOF"} {
		if !strings.Contains(out, keep) {
			t.Errorf("%q missing from the scrubbed text:\n%s", keep, out)
		}
	}
}

func TestThinCountsRepeatedLines(t *testing.T) {
	out := thin([]string{
		"2026-11-13 10:00:00  a",
		"2026-11-13 10:00:01  b",
		"2026-11-13 10:00:02  b",
		"2026-11-13 10:00:03  b",
		"2026-11-13 10:00:04  c",
	})
	if strings.Count(out, "  b\n") != 1 || !strings.Contains(out, "(the same 2 more times)") || !strings.HasSuffix(out, "  c\n") {
		t.Fatalf("thinned:\n%s", out)
	}
}

func TestReportSettingsHoldNoNamesOrLists(t *testing.T) {
	s := defaultSettings()
	s.Secret = "s3cret"
	s.Links = []Link{{Name: "Wi-Fi", Label: "Ali's phone", Enabled: true, Weight: 2, QuotaGB: 10}}
	s.AppRules = []AppRule{{Process: "secretapp.exe", Target: "fast"}}
	s.BypassIPs = []string{"10.1.2.3"}
	s.DeviceNames = map[string]string{"aa": "Mum's laptop"}
	s.Share = &ShareSettings{Enabled: true, User: "bob", Pass: "hunter2"}
	b, _ := json.Marshal(reportSettings(s))
	text := string(b)
	for _, bad := range []string{"s3cret", "Ali", "secretapp", "10.1.2.3", "Mum", "bob", "hunter2"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q in the report settings: %s", bad, text)
		}
	}
	if !strings.Contains(text, `"appRules":1`) || !strings.Contains(text, `"name":"Wi-Fi"`) {
		t.Errorf("counts or line names missing: %s", text)
	}
}

// the fields must be the ones diagnostics/firestore.rules allows, or every report is refused
func TestReportFieldsMatchTheRules(t *testing.T) {
	rules, err := os.ReadFile("diagnostics/firestore.rules")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Fields map[string]json.RawMessage `json:"fields"`
	}
	if err := json.Unmarshal(reportBody("id", "crash", "log", "crash text", "{}", true), &doc); err != nil {
		t.Fatal(err)
	}
	for k := range doc.Fields {
		if !strings.Contains(string(rules), "'"+k+"'") {
			t.Errorf("field %q is not allowed by the rules", k)
		}
	}
}

func TestSendReportSendsTheNewLogOnceAndTheCrash(t *testing.T) {
	old := rootDir
	rootDir = t.TempDir()
	defer func() { rootDir = old }()
	_ = os.MkdirAll(filepath.Join(rootDir, "data"), 0o755)
	loadSettings()
	now := time.Now()
	line := func(d time.Duration, msg string) string {
		return now.Add(d).Format("2006-01-02 15:04:05") + "  " + msg + "\n"
	}
	_ = os.WriteFile(dataPath("netmerge.log"), []byte(line(-3*time.Second, "first")+line(-2*time.Second, "device 10.0.0.5: name=\"Phone\"")), 0o644)
	_ = os.WriteFile(dataPath("crash.txt"), []byte("panic: boom"), 0o644)

	var got []map[string]map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var doc struct {
			Fields map[string]map[string]string `json:"fields"`
		}
		_ = json.Unmarshal(b, &doc)
		got = append(got, doc.Fields)
		w.WriteHeader(200)
	}))
	defer srv.Close()
	oldURL := reportURL
	reportURL = srv.URL
	defer func() { reportURL = oldURL }()

	if code := sendReport("test"); code != 200 {
		t.Fatalf("answer %d", code)
	}
	r := got[0]
	if r["kind"]["stringValue"] != "crash" || r["crash"]["stringValue"] == "" || !strings.Contains(r["log"]["stringValue"], "first") {
		t.Fatalf("first report: %v", r)
	}
	if strings.Contains(r["log"]["stringValue"], "10.0.0.5") || strings.Contains(r["log"]["stringValue"], "Phone") {
		t.Fatalf("not scrubbed: %s", r["log"]["stringValue"])
	}
	if _, err := os.Stat(dataPath("crash.txt")); err == nil {
		t.Fatal("crash.txt should be gone once sent")
	}
	// the next report starts after what was sent (the "report sent" line itself is new)
	sendReport("test")
	if l := got[1]["log"]["stringValue"]; strings.Contains(l, "first") || got[1]["kind"]["stringValue"] != "log" {
		t.Fatalf("second report repeats the log or is not a log report: %v", got[1])
	}
	// turned off: nothing is sent
	updateSettings(func(s *Settings) { s.NoDiagnostics = true })
	if sendReport("test") != 0 || len(got) != 2 {
		t.Fatal("a report was sent with diagnostics off")
	}
}

func TestEngineLinesAreCountedWithoutWebsites(t *testing.T) {
	countMu.Lock()
	counts = map[string]int{}
	countMu.Unlock()
	noteEngineLine(`time="x" level=warning msg="[TCP] dial AUTO[LINK2] (match Match/) 192.168.1.5:5000(chrome.exe) --> secret-site.com:443 error: dial tcp 1.2.3.4:443: i/o timeout"`)
	noteEngineLine(`time="x" level=warning msg="[UDP] dial LINK1 (match Match/) 192.168.1.5:5000(app.exe) --> other.com:443 error: no line carries UDP"`)
	noteEngineLine(`time="x" level=info msg="[TCP] 192.168.1.5:5000 --> site.com:443 match Match using LINK1"`)
	noteEngineLine(`panic: runtime error: index out of range`)
	countMu.Lock()
	got := map[string]int{}
	for k, v := range counts {
		got[k] = v
	}
	countMu.Unlock()
	if got["tcp.LINK2.timeout"] != 1 || got["udp.LINK1.noline"] != 1 || len(got) != 2 {
		t.Fatalf("counts: %v", got)
	}
	if c := engineCrashText(); !strings.Contains(c, "index out of range") {
		t.Fatalf("crash text: %q", c)
	}
}

func TestWhereNamesOurCode(t *testing.T) {
	w := func() string { return where(1) }()
	if !strings.Contains(w, "report_test.go:") {
		t.Fatalf("where: %q", w)
	}
}

// A real report to the real database, run in CI (NETMERGE_REPORT_LIVE=1): it must be accepted, so a change to the
// rules or to the fields cannot quietly stop every report. The daily reader ignores installs named "ci-test".
func TestReportAcceptedByFirestore(t *testing.T) {
	if os.Getenv("NETMERGE_REPORT_LIVE") == "" {
		t.Skip("set NETMERGE_REPORT_LIVE=1 to send a test report")
	}
	body := reportBody("ci-test-"+randomHex(4), "log", strings.Repeat("2026-01-01 00:00:00  CI test report\n", 50), "", "{}", true)
	code, err := postReport(body)
	if code != 200 {
		t.Fatalf("report refused: %d %v", code, err)
	}
	// a field the rules do not allow must be refused
	var doc map[string]map[string]any
	_ = json.Unmarshal(body, &doc)
	doc["fields"]["extra"] = map[string]any{"stringValue": "x"}
	bad, _ := json.Marshal(doc)
	if code, _ := postReport(bad); code != 403 {
		t.Fatalf("a report with an unknown field got %d, want 403", code)
	}
}

// a message written over several lines (an engine's last output) is sent once, with the line it belongs to, and
// never moves where the next report starts
func TestLogSinceKeepsLinesWithoutATimeWithTheirLine(t *testing.T) {
	old := rootDir
	rootDir = t.TempDir()
	defer func() { rootDir = old }()
	_ = os.MkdirAll(filepath.Join(rootDir, "data"), 0o755)
	log := "2026-11-12 05:21:50  engine failed: stopped\n" +
		"time=\"2026-11-12T05:21:44\" level=error msg=\"old output\"\n" +
		"start failed: old output\n" +
		"2026-11-13 10:00:00  sent\n" +
		"2026-11-13 10:00:05  new failure: first\n" +
		"  second line\n" +
		"2026-11-13 10:00:06  after\n"
	_ = os.WriteFile(dataPath("netmerge.log"), []byte(log), 0o644)
	text, last := logSince("2026-11-13 10:00:00")
	if strings.Contains(text, "old output") || strings.Contains(text, "sent") {
		t.Fatalf("old lines sent again:\n%s", text)
	}
	if !strings.Contains(text, "second line") || !strings.Contains(text, "after") {
		t.Fatalf("new lines missing:\n%s", text)
	}
	if last != "2026-11-13 10:00:06" {
		t.Fatalf("next report starts after %q", last)
	}
	_ = os.WriteFile(dataPath("netmerge.log"), []byte(log+"time=\"x\" trailing output\n"), 0o644)
	if _, last := logSince("2026-11-13 10:00:00"); last != "2026-11-13 10:00:06" {
		t.Fatalf("a last line without a time moved the start to %q", last)
	}
}

func TestStamped(t *testing.T) {
	for ln, want := range map[string]bool{"2026-11-13 10:00:00  x": true, "time=\"2026-11-12T05:21:44\"": false, "                     (the same": false, "2026-11-13": false} {
		if stamped(ln) != want {
			t.Errorf("stamped(%q) = %v", ln, !want)
		}
	}
}

func TestEngineSummaryNamesTheEngineVersion(t *testing.T) {
	engine.mu.Lock()
	oldV, oldE := engine.version, engine.lastError
	engine.version, engine.lastError = "nmengine-9.9.9", ""
	engine.mu.Unlock()
	defer func() { engine.mu.Lock(); engine.version, engine.lastError = oldV, oldE; engine.mu.Unlock() }()
	if s := engineSummary(); !strings.HasPrefix(s, "engine=nmengine-9.9.9 ") {
		t.Fatalf("summary: %s", s)
	}
}

func TestReportReasonSendsEvery6HoursOrForACrash(t *testing.T) {
	old := rootDir
	rootDir = t.TempDir()
	defer func() { rootDir = old }()
	_ = os.MkdirAll(filepath.Join(rootDir, "data"), 0o755)
	now := time.Now()
	sent := func(ago time.Duration) reportState { return reportState{Install: "x", LastSent: now.Add(-ago).Unix()} }

	if why := reportReason(reportState{Install: "x"}, now); why != "first report" {
		t.Fatalf("never sent: %q", why)
	}
	for _, ago := range []time.Duration{0, time.Hour, 3 * time.Hour, 5*time.Hour + 59*time.Minute, -30 * time.Minute} {
		if why := reportReason(sent(ago), now); why != "" {
			t.Fatalf("sent %v ago: due (%q)", ago, why)
		}
	}
	if why := reportReason(sent(6*time.Hour), now); !strings.Contains(why, "6h0m0s ago") {
		t.Fatalf("6 hours: %q", why)
	}
	if why := reportReason(sent(-3*time.Hour), now); !strings.Contains(why, "clock went back") {
		t.Fatalf("dated ahead: %q", why)
	}
	// an empty crash.txt holds nothing: it is removed, and does not make a report due every hour
	_ = os.WriteFile(dataPath("crash.txt"), nil, 0o644)
	if why := reportReason(sent(time.Hour), now); why != "" {
		t.Fatalf("empty crash.txt: due (%q)", why)
	}
	if _, err := os.Stat(dataPath("crash.txt")); err == nil {
		t.Fatal("an empty crash.txt should be removed")
	}
	_ = os.WriteFile(dataPath("crash.txt"), []byte("panic: boom"), 0o644)
	if why := reportReason(sent(time.Hour), now); !strings.Contains(why, "crash report is waiting") {
		t.Fatalf("crash waiting: %q", why)
	}
}

func TestManyFailuresAreSummedUpWithoutAppsOrWebsites(t *testing.T) {
	countMu.Lock()
	counts = map[string]int{}
	failDetailLine()
	countMu.Unlock()
	for i := 0; i < 120; i++ {
		noteEngineLine(`time="x" level=warning msg="[TCP] dial AUTO[LINK1] (match Match/) 192.168.1.5:5000(secretapp.exe) --> secret-site.com:6881 error: dial tcp 1.2.3.4:6881: i/o timeout"`)
	}
	for i := 0; i < 30; i++ {
		noteEngineLine(`time="x" level=warning msg="[TCP] dial LINK1 (match AND/(Process(other app.exe),Network(tcp))) 192.168.1.5:5001(other app.exe) --> [2001:db8::1]:443 error: connection refused"`)
	}
	noteEngineLine(`time="x" level=warning msg="[TCP] dial LINK1 (match Match/) 192.168.1.5:5002 --> 1.2.3.4:80 error: connection refused"`)
	countMu.Lock()
	line := failDetailLine()
	again := failDetailLine()
	countMu.Unlock()
	want := "many failed connections in the last minute (151): ports 6881=120 443=30 80=1; from 3 program(s), the busiest 120; rules Match=121 AND=30"
	if line != want {
		t.Fatalf("got  %q\nwant %q", line, want)
	}
	for _, s := range []string{"secret", "app.exe", "2001", "1.2.3.4"} {
		if strings.Contains(line, s) {
			t.Fatalf("summary names %q: %s", s, line)
		}
	}
	if again != "" {
		t.Fatalf("the next minute repeats the summary: %q", again)
	}
	// a quiet minute writes nothing
	noteEngineLine(`time="x" level=warning msg="[TCP] dial LINK1 (match Match/) 192.168.1.5:5002 --> 1.2.3.4:80 error: connection refused"`)
	countMu.Lock()
	quiet := failDetailLine()
	counts = map[string]int{}
	countMu.Unlock()
	if quiet != "" {
		t.Fatalf("a quiet minute is summed up: %q", quiet)
	}
}

func TestEmptyCrashFileInUseIsLoggedOnce(t *testing.T) {
	readLog := withTempLog(t)
	emptyCrashStuck = false
	removeFile = func(string) error { return errors.New("the file is being used by another process") }
	t.Cleanup(func() { removeFile, emptyCrashStuck = os.Remove, false })
	_ = os.WriteFile(dataPath("crash.txt"), nil, 0o644)
	now := time.Now()
	st := reportState{Install: "x", LastSent: now.Add(-time.Hour).Unix()}
	for i := 0; i < 5; i++ { // the report loop asks every hour
		if why := reportReason(st, now); why != "" {
			t.Fatalf("empty crash.txt in use: due (%q)", why)
		}
	}
	if n := strings.Count(readLog(), "remove an empty crash.txt"); n != 1 {
		t.Fatalf("logged %d times, want once:\n%s", n, readLog())
	}
}

// A log packs to a fraction of its size and unpacks to the same text; one too big even packed keeps its newest lines.
func TestPackTextKeepsTheNewestLines(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 4000; i++ {
		fmt.Fprintf(&sb, "2026-12-23 22:%02d:%02d  counts in the last minute: tcp.LINK2.timeout=%d\n", i/60%60, i%60, i%37)
	}
	text := sb.String()
	unpack := func(p string) string {
		t.Helper()
		if !strings.HasPrefix(p, packPrefix) {
			t.Fatalf("not packed: %.40q", p)
		}
		raw, err := base64.StdEncoding.DecodeString(p[len(packPrefix):])
		if err != nil {
			t.Fatal(err)
		}
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(zr)
		return string(b)
	}
	p := packText(text, reportPackMax)
	if got := unpack(p); got != text || len(p)*3 > len(text) {
		t.Fatalf("round trip %v, packed %d of %d", got == text, len(p), len(text))
	}
	small := packText(text, 3000)
	got := unpack(small)
	if len(small) > 3000 || !strings.HasSuffix(text, got) || !strings.HasPrefix(got, "2026-") || len(got) < 6000 {
		t.Fatalf("packed %d, kept %d characters, starts %.30q", len(small), len(got), got)
	}
	// a short text that packing would not make shorter is sent as it is
	if p := packText("2026-01-01 00:00:00  one line\n", 1000); strings.HasPrefix(p, packPrefix) {
		t.Fatalf("short text packed: %q", p)
	}
}

// The settings are sent once and then only when they change (or with a crash report, or a day later).
func TestReportSettingsOnlyWhenChanged(t *testing.T) {
	old := rootDir
	rootDir = t.TempDir()
	defer func() { rootDir = old }()
	_ = os.MkdirAll(filepath.Join(rootDir, "data"), 0o755)
	loadSettings()
	var got []map[string]map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var doc struct {
			Fields map[string]map[string]string `json:"fields"`
		}
		_ = json.Unmarshal(b, &doc)
		got = append(got, doc.Fields)
	}))
	defer srv.Close()
	oldURL := reportURL
	reportURL = srv.URL
	defer func() { reportURL = oldURL }()

	sendReport("test")
	sendReport("test")
	updateSettings(func(s *Settings) { s.AutoStart = !s.AutoStart })
	sendReport("test")
	_ = os.WriteFile(dataPath("crash.txt"), []byte("panic: boom"), 0o644)
	sendReport("test")
	st := loadReportState()
	st.SettingsAt -= int64(settingsEvery / time.Second)
	saveReportState(st)
	sendReport("test")
	want := []bool{true, false, true, true, true}
	for i, w := range want {
		if _, has := got[i]["settings"]; has != w {
			t.Fatalf("report %d has settings %v, want %v", i, has, w)
		}
	}
}
