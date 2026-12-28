package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Calls held on an unsteady line by your own rule.
//
// NetMerge keeps call apps (Teams, Zoom...) on the steadiest line by itself (config.go callRules, dispatch.go). A
// rule of yours for such an app ("Teams: only Wi-Fi") comes first, so NetMerge then obeys it even while that line's
// response time jumps about and the call breaks up, although another line is steady. Only you can change your
// rule, so NetMerge tells you: once per call, only when the difference is clear, and never again for a rule you
// chose to keep.

// CallAdvice is what the window and the tray pop-up show.
type CallAdvice struct {
	Process   string `json:"process"`   // ms-teams.exe
	App       string `json:"app"`       // Microsoft Teams
	Target    string `json:"target"`    // the rule's target: link:Wi-Fi
	From      string `json:"from"`      // Wi-Fi (adapter name)
	FromLabel string `json:"fromLabel"` // the line's name in NetMerge
	To        string `json:"to"`        // the steadier line
	ToLabel   string `json:"toLabel"`
	Jumps     int    `json:"jumps"` // checks of From that were slow or failed in the last minute and a half
	Worst     int    `json:"worst"` // its slowest answer in that time, ms (0: a check failed)
}

const (
	steadyWindow = 90 * time.Second // how far back a line's checks are looked at
	jumpMs       = 400              // an answer this slow (or none) is a jump: a call stutters
	minJumps     = 2                // jumps in the window that make a line unsteady
	minChecks    = 4                // checks needed in the window to judge a line at all
	callQuiet    = 60 * time.Second // a call app this long without traffic: the call is over
	callMinRate  = 6e3              // bytes/s in and out that show a call is running: an audio-only Teams call is about 10 kB/s
)

type tsample struct {
	at time.Time
	ok bool
	ms int
}

var (
	steadyMu  sync.Mutex
	steadyLog = map[string][]tsample{} // line -> its recent checks, with their time

	callMu     sync.Mutex
	callSeen   = map[string]time.Time{} // call app -> last time it carried call traffic
	callTold   = map[string]bool{}      // call app -> already told during this call
	callAdvice *CallAdvice              // shown until the call ends or you answer
)

// noteSteadiness keeps the time and result of each check of a line (quality.go calls it for every check).
func noteSteadiness(name string, ok bool, ms int, at time.Time) {
	steadyMu.Lock()
	defer steadyMu.Unlock()
	l := append(steadyLog[name], tsample{at, ok, ms})
	cut := 0
	for cut < len(l) && at.Sub(l[cut].at) > steadyWindow {
		cut++
	}
	steadyLog[name] = l[cut:]
}

// steadiness counts a line's checks in the window and how many of them jumped; worst is its slowest answer (0 when
// a check failed).
func steadiness(name string, now time.Time) (checks, jumps, worst int) {
	steadyMu.Lock()
	defer steadyMu.Unlock()
	failed := false
	for _, s := range steadyLog[name] {
		if now.Sub(s.at) > steadyWindow {
			continue
		}
		checks++
		if !s.ok || s.ms >= jumpMs {
			jumps++
		}
		if !s.ok {
			failed = true
		} else if s.ms > worst {
			worst = s.ms
		}
	}
	if failed {
		worst = 0
	}
	return
}

// watchCalls runs every second with the new snapshot: it notes which call apps are in a call and decides whether
// one of them is held by your rule on a line that is clearly worse than another right now.
func watchCalls(now time.Time, s Settings, links []LinkStat, apps []AppStat) *CallAdvice {
	callMu.Lock()
	defer callMu.Unlock()
	if s.NoCallProtect {
		callAdvice = nil
		return nil
	}
	for _, a := range apps {
		if isCallApp(a.Process) && a.Down+a.Up > callMinRate {
			callSeen[strings.ToLower(a.Process)] = now
		}
	}
	for p, t := range callSeen {
		if now.Sub(t) > callQuiet {
			delete(callSeen, p)
			delete(callTold, p)
			if callAdvice != nil && strings.EqualFold(callAdvice.Process, p) {
				callAdvice = nil // the call is over
			}
		}
	}
	if callAdvice != nil {
		if r := ruleFor(s, callAdvice.Process); r == nil || r.Target != callAdvice.Target {
			callAdvice = nil // the rule was changed or removed meanwhile
		}
		return callAdvice
	}
	for p := range callSeen {
		if callTold[p] {
			continue
		}
		r := ruleFor(s, p)
		if r == nil || !strings.HasPrefix(r.Target, "link:") || kept(s, r) {
			continue // NetMerge chooses the line itself, or you chose to keep this rule
		}
		if adv := judgeCall(now, *r, links); adv != nil {
			adv.App = appName(r.Process, "")
			if adv.App == "" {
				adv.App = r.Process
			}
			callTold[p] = true
			callAdvice = adv
			logf("call: %s is held on %s by your rule while it is unsteady (%d slow answers in %s, worst %s); %s is steady",
				adv.Process, adv.FromLabel, adv.Jumps, steadyWindow, worstText(adv.Worst), adv.ToLabel)
			go trayBalloon(fmt.Sprintf("%s is on an unsteady line", adv.App),
				fmt.Sprintf("Your rule keeps %s on %s, which keeps stalling right now. %s is steady. Click to choose.", adv.App, adv.FromLabel, adv.ToLabel))
			return adv
		}
	}
	return nil
}

// judgeCall: the rule's line is unsteady and another working line is steady. Nil when there is nothing to say.
func judgeCall(now time.Time, r AppRule, links []LinkStat) *CallAdvice {
	from := strings.TrimPrefix(r.Target, "link:")
	var fl *LinkStat
	for i := range links {
		if links[i].Name == from {
			fl = &links[i]
		}
	}
	if fl == nil || !fl.Present {
		return nil // a line that is gone: NetMerge already moves the app's traffic to a working line
	}
	checks, jumps, worst := steadiness(from, now)
	if checks < minChecks || jumps < minJumps {
		return nil
	}
	best, bestWorst := "", 0
	for _, l := range links {
		if l.Name == from || !l.Enabled || !l.Present || l.Healthy == nil || !*l.Healthy || l.Portal {
			continue
		}
		c, j, w := steadiness(l.Name, now)
		if c < minChecks || j > 0 {
			continue
		}
		if best == "" || w < bestWorst {
			best, bestWorst = l.Name, w
		}
	}
	if best == "" {
		return nil // no line is clearly better: changing would not help
	}
	adv := &CallAdvice{Process: r.Process, Target: r.Target, From: from, FromLabel: fl.Label, To: best, Jumps: jumps, Worst: worst}
	for _, l := range links {
		if l.Name == best {
			adv.ToLabel = l.Label
		}
	}
	return adv
}

func ruleFor(s Settings, proc string) *AppRule {
	for i := range s.AppRules {
		if strings.EqualFold(s.AppRules[i].Process, proc) {
			return &s.AppRules[i]
		}
	}
	return nil
}

func keepKey(r *AppRule) string { return strings.ToLower(r.Process) + ">" + r.Target }

func kept(s Settings, r *AppRule) bool {
	for _, k := range s.CallKeep {
		if k == keepKey(r) {
			return true
		}
	}
	return false
}

func worstText(ms int) string {
	if ms == 0 {
		return "no answer"
	}
	return fmt.Sprintf("%d ms", ms)
}

// answerCall carries out your answer: "auto" removes your rule so NetMerge keeps the call on the steadiest line
// itself; "keep" keeps the rule and never asks about it again.
func answerCall(answer string) (Settings, Settings, error) {
	callMu.Lock()
	adv := callAdvice
	callMu.Unlock()
	if adv == nil {
		return Settings{}, Settings{}, fmt.Errorf("there is nothing to answer")
	}
	old := getSettings()
	r := ruleFor(old, adv.Process)
	if r == nil || r.Target != adv.Target {
		return old, old, fmt.Errorf("the rule was changed meanwhile")
	}
	var ns Settings
	switch answer {
	case "auto":
		ns = updateSettings(func(s *Settings) {
			var keep []AppRule
			for _, x := range s.AppRules {
				if !strings.EqualFold(x.Process, adv.Process) {
					keep = append(keep, x)
				}
			}
			s.AppRules = keep
		})
		logf("call: your rule for %s (%s) removed; NetMerge keeps it on the steadiest line", adv.Process, adv.Target)
	case "keep":
		ns = updateSettings(func(s *Settings) { s.CallKeep = append(s.CallKeep, keepKey(r)) })
		logf("call: your rule for %s (%s) kept; NetMerge will not ask about it again", adv.Process, adv.Target)
	default:
		return old, old, fmt.Errorf("unknown answer %q", answer)
	}
	callMu.Lock()
	callAdvice = nil
	callMu.Unlock()
	return old, ns, nil
}
