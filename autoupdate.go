package main

import (
	"encoding/json"
	"os"
	"time"
)

// Installing updates by itself. Most people start NetMerge with Windows and never open its window, so an update
// that waits for a click on "Update now" never arrives (reports showed PCs a dozen versions behind). When an update
// is there, NetMerge now installs it at a quiet moment: little traffic for a while and no call going on, so the
// few seconds of restart cut nothing anyone notices. It starts again without opening its window, and merging is
// left as it was (on or off). "Install updates by itself" in Settings turns this off.

const (
	autoQuietFor    = 10 * time.Minute // this long quiet in a row before an update installs by itself
	autoQuietBytes  = 32 << 10         // bytes a second, down and up together, still counted as quiet (~260 kbit/s)
	autoCallBytes   = 4 << 10          // a call app moving this much a second is in a call
	autoFirstWait   = 5 * time.Minute  // not in the first minutes after NetMerge started
	autoMaxTries    = 3                // tries for one version before waiting for the next one
	autoLoopEvery   = 30 * time.Second
	resumeFile      = "resume-after-update.json"
	resumeFreshness = 15 * time.Minute // an older note is left over from an update that did not happen
)

// autoInstallOn: updates are looked for by themselves and may install by themselves.
func autoInstallOn(s Settings) bool { return !s.NoUpdateCheck && !s.NoAutoInstall }

// quietNow says whether this is a moment when a restart disturbs nobody, and if not, why.
func quietNow(sn Snapshot) (bool, string) {
	for _, a := range sn.Apps {
		if isCallApp(a.Process) && a.Down+a.Up >= autoCallBytes {
			return false, "a call"
		}
	}
	for _, d := range sn.Devices {
		if d.Down+d.Up >= autoQuietBytes {
			return false, "a shared device is busy"
		}
	}
	if sn.TotalDown+sn.TotalUp >= autoQuietBytes {
		return false, "traffic"
	}
	return true, ""
}

// autoInstaller decides, once per tick, whether to install the waiting update now.
type autoInstaller struct {
	started    time.Time
	quietSince time.Time
	tries      map[string]int
}

func newAutoInstaller(now time.Time) *autoInstaller {
	return &autoInstaller{started: now, tries: map[string]int{}}
}

// due returns the version to install now, or "".
func (a *autoInstaller) due(now time.Time, s Settings, u UpdateState, sn Snapshot) string {
	quiet, _ := quietNow(sn)
	if !quiet {
		a.quietSince = time.Time{}
		return ""
	}
	if a.quietSince.IsZero() {
		a.quietSince = now
	}
	switch {
	case !autoInstallOn(s), !u.Available, u.Status != "idle", u.Latest == "":
		return ""
	case now.Sub(a.started) < autoFirstWait, now.Sub(a.quietSince) < autoQuietFor:
		return ""
	case a.tries[u.Latest] >= autoMaxTries:
		return ""
	}
	a.tries[u.Latest]++
	return u.Latest
}

func autoInstallLoop() {
	a := newAutoInstaller(time.Now())
	for {
		time.Sleep(autoLoopEvery)
		if v := a.due(time.Now(), getSettings(), updateSnapshot(), getSnapshot()); v != "" {
			logf("installing %s by itself: the PC has been quiet for %s (try %d)", v, time.Since(a.quietSince).Round(time.Minute), a.tries[v])
			if err := installUpdateHow(true); err != nil {
				a.quietSince = time.Time{} // wait for another quiet spell before the next try
			}
		}
	}
}

// What was going on before an update, so the new version carries on the same way.
type resumeState struct {
	Merging bool   `json:"merging"`
	Auto    bool   `json:"auto"` // installed by itself
	From    string `json:"from"` // version before the update
	At      int64  `json:"at"`
}

func saveResumeState(auto bool) {
	running, _, _, _ := engine.Status()
	b, _ := json.Marshal(resumeState{Merging: running, Auto: auto, From: appVersion, At: time.Now().Unix()})
	if err := os.WriteFile(dataPath(resumeFile), b, 0o644); err != nil {
		_ = logErr("note whether merging was on before the update", err)
	}
}

// takeResumeState reads and removes the note an update left; ok is false when there is none (or it is stale).
func takeResumeState(now time.Time) (resumeState, bool) {
	p := dataPath(resumeFile)
	b, err := os.ReadFile(p)
	if err != nil {
		return resumeState{}, false
	}
	_ = os.Remove(p)
	var r resumeState
	if json.Unmarshal(b, &r) != nil || now.Sub(time.Unix(r.At, 0)) > resumeFreshness || now.Before(time.Unix(r.At, 0).Add(-time.Minute)) {
		return resumeState{}, false
	}
	return r, true
}

// mergeAtStart: whether to start merging now. Right after an update it is what it was before the update;
// otherwise "merge on launch" decides.
func mergeAtStart(mergeOnLaunch bool, r resumeState, afterUpdate bool) bool {
	if afterUpdate {
		return r.Merging
	}
	return mergeOnLaunch
}
