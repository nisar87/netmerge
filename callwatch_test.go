package main

import (
	"testing"
	"time"
)

func resetCalls() {
	callMu.Lock()
	callSeen, callTold, callAdvice = map[string]time.Time{}, map[string]bool{}, nil
	callMu.Unlock()
	steadyMu.Lock()
	steadyLog = map[string][]tsample{}
	steadyMu.Unlock()
}

func callLinks() []LinkStat {
	yes := true
	return []LinkStat{
		{Name: "Ethernet", Label: "LAN", Present: true, Enabled: true, Healthy: &yes},
		{Name: "Wi-Fi", Label: "Wi-Fi", Present: true, Enabled: true, Healthy: &yes},
	}
}

// checks feeds a line's check results (ms, 0 = failed) every 10 s ending at now
func checks(name string, now time.Time, ms ...int) {
	for i, m := range ms {
		at := now.Add(-time.Duration(len(ms)-1-i) * 10 * time.Second)
		noteSteadiness(name, m > 0, m, at)
	}
}

var inCall = []AppStat{{Process: "ms-teams.exe", Down: 60e3, Up: 40e3}}

func teamsOnWiFi() Settings {
	s := defaultSettings()
	s.AppRules = []AppRule{{Process: "mstsc.exe", Target: "stable"}, {Process: "ms-teams.exe", Target: "link:Wi-Fi"}}
	return s
}

// What happened on a real PC: Teams held on Wi-Fi by the user's rule while Wi-Fi jumped to over a second and LAN
// stayed at about 80 ms.
func TestCallHeldOnAnUnsteadyLineByYourRuleIsReported(t *testing.T) {
	resetCalls()
	now := time.Now()
	checks("Wi-Fi", now, 101, 1631, 95, 134, 118, 1121, 105, 99, 128)
	checks("Ethernet", now, 79, 81, 80, 75, 85, 79, 78, 76, 75)
	adv := watchCalls(now, teamsOnWiFi(), callLinks(), inCall)
	if adv == nil {
		t.Fatal("the call should be reported")
	}
	if adv.From != "Wi-Fi" || adv.To != "Ethernet" || adv.ToLabel != "LAN" || adv.Jumps != 2 || adv.Worst != 1631 {
		t.Fatalf("%+v", adv)
	}
	// it stays shown, and is not told again in the same call
	if again := watchCalls(now.Add(time.Second), teamsOnWiFi(), callLinks(), inCall); again != adv {
		t.Fatal("the advice must stay until answered or the call ends")
	}
	// the call ends: the advice goes; a new call may be told again
	if watchCalls(now.Add(2*time.Minute), teamsOnWiFi(), callLinks(), nil) != nil {
		t.Fatal("the call is over")
	}
	callMu.Lock()
	told := callTold["ms-teams.exe"]
	callMu.Unlock()
	if told {
		t.Fatal("a new call may be told again")
	}
}

func TestNothingIsSaidWhenItWouldNotHelp(t *testing.T) {
	cases := map[string]func(now time.Time) (Settings, []AppStat){
		"no call running": func(now time.Time) (Settings, []AppStat) {
			checks("Wi-Fi", now, 900, 1200, 100, 100)
			checks("Ethernet", now, 80, 80, 80, 80)
			return teamsOnWiFi(), []AppStat{{Process: "ms-teams.exe", Down: 2e3}}
		},
		"one slow answer only": func(now time.Time) (Settings, []AppStat) {
			checks("Wi-Fi", now, 100, 1200, 100, 100, 100)
			checks("Ethernet", now, 80, 80, 80, 80)
			return teamsOnWiFi(), inCall
		},
		"the other line jumps too": func(now time.Time) (Settings, []AppStat) {
			checks("Wi-Fi", now, 900, 1200, 100, 100)
			checks("Ethernet", now, 80, 577, 80, 80)
			return teamsOnWiFi(), inCall
		},
		"NetMerge chooses the line (no rule)": func(now time.Time) (Settings, []AppStat) {
			checks("Wi-Fi", now, 900, 1200, 100, 100)
			checks("Ethernet", now, 80, 80, 80, 80)
			return defaultSettings(), inCall
		},
		"you chose to keep the rule": func(now time.Time) (Settings, []AppStat) {
			checks("Wi-Fi", now, 900, 1200, 100, 100)
			checks("Ethernet", now, 80, 80, 80, 80)
			s := teamsOnWiFi()
			s.CallKeep = []string{"ms-teams.exe>link:Wi-Fi"}
			return s, inCall
		},
		"call protection switched off": func(now time.Time) (Settings, []AppStat) {
			checks("Wi-Fi", now, 900, 1200, 100, 100)
			checks("Ethernet", now, 80, 80, 80, 80)
			s := teamsOnWiFi()
			s.NoCallProtect = true
			return s, inCall
		},
		"too few checks to judge": func(now time.Time) (Settings, []AppStat) {
			checks("Wi-Fi", now, 900, 1200)
			checks("Ethernet", now, 80, 80, 80, 80)
			return teamsOnWiFi(), inCall
		},
		"old jumps only (over 90 s ago)": func(now time.Time) (Settings, []AppStat) {
			checks("Wi-Fi", now.Add(-2*time.Minute), 900, 1200)
			checks("Wi-Fi", now, 100, 100, 100, 100)
			checks("Ethernet", now, 80, 80, 80, 80)
			return teamsOnWiFi(), inCall
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			resetCalls()
			now := time.Now()
			s, apps := setup(now)
			if adv := watchCalls(now, s, callLinks(), apps); adv != nil {
				t.Fatalf("nothing should be said: %+v", adv)
			}
		})
	}
}

func TestAFailedCheckCountsAsAJump(t *testing.T) {
	resetCalls()
	now := time.Now()
	checks("Wi-Fi", now, 100, 0, 100, 0, 100)
	checks("Ethernet", now, 80, 80, 80, 80)
	adv := watchCalls(now, teamsOnWiFi(), callLinks(), inCall)
	if adv == nil || adv.Jumps != 2 || adv.Worst != 0 {
		t.Fatalf("%+v", adv)
	}
}

func TestYourAnswerIsCarriedOut(t *testing.T) {
	rootDir = t.TempDir()
	for _, answer := range []string{"auto", "keep"} {
		t.Run(answer, func(t *testing.T) {
			resetCalls()
			settings = teamsOnWiFi()
			now := time.Now()
			checks("Wi-Fi", now, 900, 1200, 100, 100)
			checks("Ethernet", now, 80, 80, 80, 80)
			if watchCalls(now, getSettings(), callLinks(), inCall) == nil {
				t.Fatal("expected advice")
			}
			if _, ns, err := answerCall(answer); err != nil {
				t.Fatal(err)
			} else if answer == "auto" {
				if ruleFor(ns, "ms-teams.exe") != nil || ruleFor(ns, "mstsc.exe") == nil {
					t.Fatalf("only the Teams rule goes: %+v", ns.AppRules)
				}
			} else {
				if ruleFor(ns, "ms-teams.exe") == nil || !kept(ns, ruleFor(ns, "ms-teams.exe")) {
					t.Fatalf("the rule stays and is not asked about again: %+v %v", ns.AppRules, ns.CallKeep)
				}
				// a later call on the same unsteady line: not asked again
				resetCalls()
				checks("Wi-Fi", now, 900, 1200, 100, 100)
				checks("Ethernet", now, 80, 80, 80, 80)
				if watchCalls(now, getSettings(), callLinks(), inCall) != nil {
					t.Fatal("asked again about a kept rule")
				}
			}
			if _, _, err := answerCall(answer); err == nil {
				t.Fatal("a second answer has nothing to answer")
			}
		})
	}
}
