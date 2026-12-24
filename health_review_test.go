package main

import (
	"context"
	"net"
	"testing"
	"time"
)

// A line whose internet is gone while its adapter still counts traffic (the home network, a shared phone, the
// unanswered retries of apps) is marked down: only internet traffic the engine received counts.
func TestLineWithOnlyAdapterTrafficIsMarkedDown(t *testing.T) {
	skipSyntheticAdapters(t)
	rootDir = t.TempDir()
	settings = defaultSettings()
	name := "GhostLAN"
	probeMu.Lock()
	probes[name] = probeState{ok: true, delay: 93}
	probeMu.Unlock()
	statsMu.Lock()
	tracks[name] = &linkTrack{rx: 2000, tx: 13000}
	statsMu.Unlock()
	a := Adapter{Name: name, IP: "192.0.2.77", Index: 999} // not on this host: every check fails
	for i := 0; i < 6; i++ {
		probeOne(name, a)
	}
	if !isDead(name) {
		t.Fatal("a line with no internet must be marked down")
	}
}

func TestLineThatComesBackRejoinsAfterSeveralGoodChecks(t *testing.T) {
	now := time.Now()
	st := probeState{dead: true, fails: 9}
	for i := 1; i < rejoinGoods; i++ {
		if st = nextProbe(st, true, 40, 0, false, now); !st.dead {
			t.Fatalf("rejoined after %d good checks", i)
		}
	}
	// one failure in between starts the count again
	st = nextProbe(st, false, 0, 0, false, now)
	for i := 1; i < rejoinGoods; i++ {
		st = nextProbe(st, true, 40, 0, false, now)
	}
	if !st.dead {
		t.Fatal("the count of good checks must start again after a failure")
	}
	if st = nextProbe(st, true, 40, 0, false, now); st.dead || !st.ok || st.delay != 40 {
		t.Fatalf("still out after %d good checks in a row: %+v", rejoinGoods, st)
	}
}

func TestBusyLineIsExcusedOnlyByInternetTraffic(t *testing.T) {
	now := time.Now()
	st := probeState{ok: true, delay: 30}
	for i := 0; i < 10; i++ {
		st = nextProbe(st, false, 0, 500e3, false, now) // a full line: the check waited in the queue
	}
	if !st.ok || st.dead {
		t.Fatal("a line receiving 4 Mbit/s of internet traffic is working")
	}
	for i := 0; i < 4; i++ {
		st = nextProbe(st, false, 0, 0, false, now)
	}
	if !st.dead {
		t.Fatal("4 failed checks with no internet traffic: down")
	}
}

func TestOtherLinesLocalDNSAnswerIsNotUsed(t *testing.T) {
	skipSyntheticAdapters(t)
	port, q := fakeDNS(t, "203.0.113.11")
	withLookup(t, func(string) ([]net.IP, error) { return []net.IP{net.ParseIP("192.168.1.1")}, nil })
	dnsPort = port
	a := Adapter{Name: "Wi-Fi", IP: "127.0.0.1", Gateway: "127.0.0.1", Index: 7}
	ips, err := resolveOn(context.Background(), a, "www.gstatic.com")
	if err != nil || len(ips) != 1 || ips[0].String() != "203.0.113.11" || *q == 0 {
		t.Fatalf("got %v %v: the line's own DNS must be asked", ips, err)
	}
}
