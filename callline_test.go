package main

import (
	"testing"
	"time"
)

// What the owner's PC showed at 20:10 on 2026-12-28: LAN 80 ms, jitter 37; Wi-Fi 99 ms, jitter 23. Calls belong on
// the wired line; before 3.23.37 they stayed on Wi-Fi because it had looked a little better once.
func TestCallsPreferTheWiredLineWhenTheyAreClose(t *testing.T) {
	lan := callScore(80, Quality{Jitter: 37}, 0, "ethernet", false)
	wifi := callScore(99, Quality{Jitter: 23}, 0, "wifi", false)
	if lan >= wifi {
		t.Fatalf("LAN %.0f should beat Wi-Fi %.0f", lan, wifi)
	}
	// a clearly better Wi-Fi still wins
	if callScore(150, Quality{Jitter: 60}, 0, "ethernet", false) <= callScore(40, Quality{Jitter: 5}, 0, "wifi", false) {
		t.Fatal("a much steadier Wi-Fi should win")
	}
	// two stalls in the last 90 s outweigh a lower response time
	if callScore(70, Quality{Jitter: 20}, 2, "ethernet", false) <= callScore(110, Quality{Jitter: 30}, 0, "wifi", false) {
		t.Fatal("a line that just stalled twice must not be chosen for calls")
	}
}

func TestBetweenCallsTheCallLineFollowsTheBestLine(t *testing.T) {
	scores := []float64{117, 152} // 0 = LAN, 1 = Wi-Fi
	if pick, move := pickCallLine(scores, 1, 0, false, false); pick != 0 || move {
		t.Fatalf("no call running, LAN clearly better: move CALL to LAN (got %d %v)", pick, move)
	}
	if pick, _ := pickCallLine([]float64{140, 152}, 1, 0, false, false); pick != -1 {
		t.Fatal("better by less than the margin: stay (no flip-flopping)")
	}
	if pick, _ := pickCallLine(scores, -1, 0, false, false); pick != 0 {
		t.Fatal("nothing chosen yet: take the best")
	}
}

func TestARunningCallMovesOnlyOffALineThatKeepsStalling(t *testing.T) {
	scores := []float64{117, 152}
	if pick, _ := pickCallLine(scores, 1, 0, true, false); pick != -1 {
		t.Fatal("a running call on a steady enough line stays: moving makes it reconnect")
	}
	if pick, move := pickCallLine(scores, 1, 0, true, true); pick != 0 || !move {
		t.Fatal("a call on a stalling line moves to the steady one, and is reconnected")
	}

	resetCalls()
	lastCallMove = time.Time{}
	now := time.Now()
	checks("Wi-Fi", now, 101, 1631, 95, 134, 118, 1121)
	checks("Ethernet", now, 79, 81, 80, 75, 85, 79)
	if !callMoveDue("Wi-Fi", "Ethernet", now) {
		t.Fatal("Wi-Fi stalled twice, LAN steady: due")
	}
	lastCallMove = now.Add(-time.Minute)
	if callMoveDue("Wi-Fi", "Ethernet", now) {
		t.Fatal("a call was moved a minute ago: not again so soon")
	}
	lastCallMove = time.Time{}
	checks("Ethernet", now, 577)
	if callMoveDue("Wi-Fi", "Ethernet", now) {
		t.Fatal("the other line stalled too: moving would not help")
	}
}

func TestTheCallLineDoesNotFlipOnOneCheck(t *testing.T) {
	callCand = ""
	now := time.Now()
	if callSettled("LINK1", now) {
		t.Fatal("better just now: not yet")
	}
	if callSettled("LINK1", now.Add(20*time.Second)) {
		t.Fatal("20 s: not yet")
	}
	if callSettled("LINK2", now.Add(25*time.Second)) {
		t.Fatal("the other line is better now: the wait starts again")
	}
	if callSettled("LINK2", now.Add(25*time.Second+steadyWindow)) {
		t.Fatal("better only while the other line's one stall counted against it: stay")
	}
	if !callSettled("LINK2", now.Add(26*time.Second+callSettle)) {
		t.Fatal("better for longer than one stall counts: calls go there")
	}
	// a single check's swing no longer moves the score: the average of the last checks is used
	if callScore(80, Quality{Avg: 80, Jitter: 37}, 0, "ethernet", false) >= callScore(95, Quality{Avg: 95, Jitter: 23}, 0, "wifi", false) {
		t.Fatal("LAN should stay ahead")
	}
}

// 3.23.39 on the owner's PC: each lone slow check on the LAN (150 points for 90 s) sent calls to Wi-Fi and back
// again 90 s later, about 3 times an hour. One stall must not outlast the wait before calls move.
func TestOneStallDoesNotMoveTheCallLine(t *testing.T) {
	if callSettle <= steadyWindow {
		t.Fatalf("callSettle %v must be longer than the %v a stall counts against its line", callSettle, steadyWindow)
	}
	lan := callScore(80, Quality{Avg: 80, Jitter: 20}, 1, "ethernet", false)
	wifi := callScore(95, Quality{Avg: 95, Jitter: 20}, 0, "wifi", false)
	if pick, _ := pickCallLine([]float64{lan, wifi}, 0, 1, false, false); pick != 1 {
		t.Fatal("with the stall counted Wi-Fi looks better: it becomes the candidate (and must wait callSettle)")
	}
}

// 3.23.40 on the owner's PC: calls still went to Wi-Fi and back about 5 minutes later, a few times an hour. One slow
// check stays in the last 30 checks for 5 minutes, and there it raised the LAN's jitter and average enough to put
// Wi-Fi ahead by more than the margin. As calls see it, a lone stall counts only while it is recent (jumps).
func TestOneStallInTheLastFiveMinutesDoesNotMoveTheCallLine(t *testing.T) {
	lanChecks := func(stallAt ...int) []qSample {
		var l []qSample
		for i := 0; i < qWindow; i++ {
			l = append(l, qSample{true, 78 + i%5})
		}
		for _, i := range stallAt {
			l[i] = qSample{true, 1100}
		}
		return l
	}
	var wifiChecks []qSample
	for i := 0; i < qWindow; i++ {
		wifiChecks = append(wifiChecks, qSample{true, 90 + (i%3)*5})
	}
	score := func(l []qSample, quality func([]qSample) Quality, kind string) float64 {
		q := quality(l)
		return callScore(q.Avg, q, 0, kind, false)
	}
	stalled := lanChecks(10)
	if pick, _ := pickCallLine([]float64{score(stalled, qualityOf, "ethernet"), score(wifiChecks, qualityOf, "wifi")}, 0, 1, false, false); pick != 1 {
		t.Fatal("the shown quality is meant to count the stall; this test no longer matches the problem it guards against")
	}
	lan, wifi := score(stalled, callQuality, "ethernet"), score(wifiChecks, callQuality, "wifi")
	if lan >= wifi {
		t.Fatalf("one stall a few minutes ago: LAN %.0f should still beat Wi-Fi %.0f", lan, wifi)
	}
	failed := lanChecks()
	failed[12] = qSample{false, 0}
	if l := score(failed, callQuality, "ethernet"); l >= wifi {
		t.Fatalf("one lost check a few minutes ago: LAN %.0f should still beat Wi-Fi %.0f", l, wifi)
	}
	// a line that keeps stalling still loses calls
	lan = score(lanChecks(3, 12, 21), callQuality, "ethernet")
	if pick, _ := pickCallLine([]float64{lan, wifi}, 0, 1, false, false); pick != 1 {
		t.Fatalf("3 stalls in 5 minutes: calls should go to Wi-Fi (LAN %.0f, Wi-Fi %.0f)", lan, wifi)
	}
	if q := callQuality(make([]qSample, 3)); q != (Quality{}) {
		t.Fatal("too few checks: no judgement")
	}
}
