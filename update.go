package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Updates. NetMerge looks at the newest release on GitHub, tells you when there is one, and installs it on
// request, or by itself at a quiet moment (autoupdate.go): it downloads NetMerge.exe, checks it against the SHA-256 fingerprint published with the release,
// and then swaps it in and restarts (the old file is kept as NetMerge-previous.exe, which ROLLBACK.bat restores).

// Set at build time:  -ldflags "-X main.appVersion=2.2.0 -X main.updateRepo=owner/netmerge"
var (
	appVersion = "3.23.29"
	updateRepo = "nisar87/netmerge" // "owner/repo" of the GitHub project (the release build sets it too)
)

var updateAPI = "https://api.github.com" // overridden in tests by NETMERGE_UPDATE_API
var updateWeb = "https://github.com"     // used when GitHub's API refuses (it allows 60 checks an hour per address)

// updateInfoFresh is how long the result of a check is trusted for installing; older, it is checked again first
const updateInfoFresh = 30 * time.Minute

// What the window shows when the update cannot be downloaded because the internet is not reachable; the
// technical reason (which contains the download address) goes only to the log.
var (
	errDownloadUnreachable = errors.New("Could not reach GitHub to download the update. Check the internet connection, then try again.")
	errDownloadInterrupted = errors.New("The download of the update was interrupted. Check the internet connection, then try again.")
)

type UpdateState struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Notes     string `json:"notes"`
	Page      string `json:"page"`      // release page
	Available bool   `json:"available"` // a newer version exists
	Checked   int64  `json:"checked"`   // unix seconds of the last successful check
	Error     string `json:"error"`
	Status    string `json:"status"`   // "idle" | "checking" | "downloading" | "installing"
	Progress  int    `json:"progress"` // percent while downloading
	Repo      string `json:"repo"`
	Auto      bool   `json:"auto"`

	asset, sha string
}

var (
	updMu  sync.Mutex
	upd    = UpdateState{Status: "idle"}
	notifd string
)

func updateSnapshot() UpdateState {
	updMu.Lock()
	defer updMu.Unlock()
	u := upd
	u.Current, u.Repo, u.Auto = appVersion, updateRepo, !getSettings().NoUpdateCheck
	return u
}

// versionParts turns "v2.10.1" into [2 10 1].
func versionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			n = 0
		}
		out = append(out, n)
	}
	return out
}

// newerVersion reports whether a is newer than b.
func newerVersion(a, b string) bool {
	x, y := versionParts(a), versionParts(b)
	for i := 0; i < len(x) || i < len(y); i++ {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			return p > q
		}
	}
	return false
}

type ghRelease struct {
	Tag    string `json:"tag_name"`
	Name   string `json:"name"`
	Body   string `json:"body"`
	Page   string `json:"html_url"`
	Pre    bool   `json:"prerelease"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

func httpGet(ctx context.Context, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "NetMerge/"+appVersion)
	req.Header.Set("Accept", "application/vnd.github+json")
	return (&http.Client{Timeout: 0}).Do(req)
}

// checkUpdate asks GitHub for the newest release. It never changes anything on disk.
func checkUpdate(manual bool) {
	updMu.Lock()
	if upd.Status == "checking" || upd.Status == "downloading" || upd.Status == "installing" {
		updMu.Unlock()
		return
	}
	if updateRepo == "" || strings.Contains(updateRepo, "REPLACE") {
		upd.Error = "Updates are not set up in this build."
		updMu.Unlock()
		return
	}
	upd.Status, upd.Error = "checking", ""
	updMu.Unlock()

	fail := func(msg string) {
		updMu.Lock()
		upd.Status = "idle"
		if manual {
			upd.Error = msg
		}
		updMu.Unlock()
		logf("update check: %s", msg)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	resp, err := httpGet(ctx, updateAPI+"/repos/"+updateRepo+"/releases/latest")
	if err != nil {
		fail("Could not reach GitHub.")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		fail("No release has been published yet.")
		return
	}
	var rel ghRelease
	switch {
	case resp.StatusCode == 403 || resp.StatusCode == 429:
		// GitHub's API limits checks per internet address, and mobile networks share one address between
		// many people: ask the normal release page instead
		r, err := latestFromWeb(ctx)
		if err != nil {
			fail(fmt.Sprintf("GitHub answered HTTP %d and the release page could not be read (%v).", resp.StatusCode, err))
			return
		}
		rel = r
	case resp.StatusCode != 200:
		fail(fmt.Sprintf("GitHub answered HTTP %d.", resp.StatusCode))
		return
	default:
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil || rel.Tag == "" {
			fail("Could not read the release information.")
			return
		}
	}
	var asset, sha, shaURL string
	for _, a := range rel.Assets {
		switch {
		case strings.EqualFold(a.Name, "NetMerge.exe"):
			asset = a.URL
			sha = strings.TrimPrefix(strings.ToLower(a.Digest), "sha256:")
		case strings.EqualFold(a.Name, "NetMerge.exe.sha256"):
			shaURL = a.URL
		}
	}
	if sha == "" && shaURL != "" {
		c2, cc := context.WithTimeout(context.Background(), 20*time.Second)
		if r2, err := httpGet(c2, shaURL); err == nil {
			b, _ := io.ReadAll(io.LimitReader(r2.Body, 4096))
			r2.Body.Close()
			if f := strings.Fields(string(b)); len(f) > 0 {
				sha = strings.ToLower(f[0])
			}
		}
		cc()
	}
	newer := newerVersion(rel.Tag, appVersion) && !rel.Pre
	updMu.Lock()
	upd.Status, upd.Error, upd.Checked = "idle", "", time.Now().Unix()
	upd.Latest, upd.Notes, upd.Page = strings.TrimPrefix(rel.Tag, "v"), rel.Body, rel.Page
	upd.asset, upd.sha = asset, sha
	upd.Available = newer && asset != ""
	notify := upd.Available && notifd != upd.Latest
	if notify {
		notifd = upd.Latest
	}
	ver := upd.Latest
	updMu.Unlock()
	if notify {
		logf("update available: %s (this is %s)", ver, appVersion)
		note("info", "NetMerge %s is available", ver)
		if autoInstallOn(getSettings()) {
			trayBalloon("NetMerge update", "Version "+ver+" is available. It installs by itself when the PC is quiet, or open NetMerge to install it now.")
		} else {
			trayBalloon("NetMerge update", "Version "+ver+" is available. Open NetMerge to install it.")
		}
	}
}

// latestFromWeb finds the newest release from github.com/<repo>/releases/latest, which redirects to the
// release's own page, without using GitHub's API. The program and its checksum have fixed download addresses.
func latestFromWeb(ctx context.Context) (ghRelease, error) {
	var rel ghRelease
	req, err := http.NewRequestWithContext(ctx, "GET", updateWeb+"/"+updateRepo+"/releases/latest", nil)
	if err != nil {
		return rel, err
	}
	req.Header.Set("User-Agent", "NetMerge/"+appVersion)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		return rel, err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	i := strings.LastIndex(loc, "/releases/tag/")
	if resp.StatusCode/100 != 3 || i < 0 {
		return rel, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	tag, err := url.PathUnescape(loc[i+len("/releases/tag/"):])
	if err != nil || tag == "" || strings.ContainsAny(tag, "/?#") {
		return rel, fmt.Errorf("unexpected release address")
	}
	base := updateWeb + "/" + updateRepo + "/releases/download/" + url.PathEscape(tag) + "/"
	rel.Tag, rel.Page = tag, updateWeb+"/"+updateRepo+"/releases/tag/"+url.PathEscape(tag)
	rel.Body = "See the release page for what changed."
	rel.Assets = append(rel.Assets,
		struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		}{Name: "NetMerge.exe", URL: base + "NetMerge.exe"},
		struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		}{Name: "NetMerge.exe.sha256", URL: base + "NetMerge.exe.sha256"})
	return rel, nil
}

func okDownloadHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "github.com" || strings.HasSuffix(h, ".github.com") || strings.HasSuffix(h, ".githubusercontent.com")
}

// installUpdate downloads the new NetMerge.exe, verifies it and hands over to the updater script.
func installUpdate() error { return installUpdateHow(false) }

// installUpdateHow installs the update; auto is true when NetMerge does it by itself at a quiet moment, and then
// starts again without opening its window.
func installUpdateHow(auto bool) error {
	updMu.Lock()
	if upd.Status == "downloading" || upd.Status == "installing" {
		// a second "Update now" (a double click, or a click before the window caught up) is not an error:
		// the update it asks for is already under way
		updMu.Unlock()
		logf("update already under way (%s); a second request to install it was left alone", upd.Status)
		return nil
	}
	// what the window offers comes from the last successful check, which can be days old (a PC that slept with
	// the window open): check again first, so the newest version is installed and not the one offered back then
	if upd.Available && upd.Status == "idle" && time.Since(time.Unix(upd.Checked, 0)) > updateInfoFresh {
		was, age := upd.Latest, time.Since(time.Unix(upd.Checked, 0)).Round(time.Minute)
		updMu.Unlock()
		checkUpdate(true)
		updMu.Lock()
		if upd.Error != "" {
			msg := upd.Error
			updMu.Unlock()
			logf("update: the information about %s was %s old and checking again failed: %s", was, age, msg)
			return fmt.Errorf("could not check for the newest version first: %s", msg)
		}
		logf("update: the information about %s was %s old; checked again, the newest is %s", was, age, upd.Latest)
	}
	if !upd.Available || upd.Status != "idle" {
		updMu.Unlock()
		return fmt.Errorf("there is no update to install")
	}
	asset, sha := upd.asset, upd.sha
	upd.Status, upd.Progress, upd.Error = "downloading", 0, ""
	updMu.Unlock()
	fail := func(err error) error {
		updMu.Lock()
		upd.Status, upd.Error = "idle", err.Error()
		updMu.Unlock()
		logf("update failed: %v", err)
		return err
	}
	if !okDownloadHost(asset) && os.Getenv("NETMERGE_UPDATE_API") == "" {
		return fail(fmt.Errorf("the download address is not a GitHub address"))
	}
	if len(sha) != 64 {
		return fail(fmt.Errorf("the release has no fingerprint to check the download against"))
	}
	dir := filepath.Join(rootDir, "data", "update")
	_ = os.MkdirAll(dir, 0o755)
	dst := filepath.Join(dir, "NetMerge-new.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	resp, err := httpGet(ctx, asset)
	if err != nil {
		// the window shows this to the user: say what to do, and keep the technical reason in the log
		logf("update: the download could not start: %v", err)
		return fail(errDownloadUnreachable)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fail(fmt.Errorf("download failed (HTTP %d)", resp.StatusCode))
	}
	f, err := os.Create(dst)
	if err != nil {
		return fail(err)
	}
	h := sha256.New()
	var got int64
	buf := make([]byte, 64<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return fail(werr)
			}
			h.Write(buf[:n])
			got += int64(n)
			if resp.ContentLength > 0 {
				updMu.Lock()
				upd.Progress = int(got * 100 / resp.ContentLength)
				updMu.Unlock()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			logf("update: the download stopped after %d bytes: %v", got, rerr)
			return fail(errDownloadInterrupted)
		}
	}
	f.Close()
	if hex.EncodeToString(h.Sum(nil)) != sha {
		_ = os.Remove(dst)
		return fail(fmt.Errorf("the download does not match its fingerprint, so it was discarded"))
	}
	if b, err := os.ReadFile(dst); err != nil || len(b) < 1<<20 || b[0] != 'M' || b[1] != 'Z' {
		_ = os.Remove(dst)
		return fail(fmt.Errorf("the downloaded file is not a program"))
	}
	updMu.Lock()
	upd.Status, upd.Progress = "installing", 100
	updMu.Unlock()
	logf("update downloaded and verified (%d bytes); installing", got)
	exe, _ := os.Executable()
	saveResumeState(auto)
	if err := startUpdater(dst, exe, filepath.Join(rootDir, "NetMerge-previous.exe"), auto); err != nil {
		_ = os.Remove(dataPath(resumeFile))
		return fail(err)
	}
	go func() { time.Sleep(800 * time.Millisecond); requestQuit() }()
	return nil
}

func updateLoop() {
	time.Sleep(90 * time.Second)
	for {
		if !getSettings().NoUpdateCheck {
			checkUpdate(false)
		}
		time.Sleep(6 * time.Hour)
	}
}

func registerUpdateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/update", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			var in struct {
				Action string `json:"action"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			switch in.Action {
			case "check":
				checkUpdate(true)
			case "install":
				if err := installUpdate(); err != nil {
					writeErr(w, 500, err.Error())
					return
				}
			}
		}
		writeJSON(w, updateSnapshot())
	}))
}
