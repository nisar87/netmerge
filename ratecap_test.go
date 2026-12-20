package main

import "testing"

func TestRateCeiling(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"426.0 Mbps", 159.75e6},
		{"100 Mbps", 125e6},
		{"1 Gbps", 375e6},
		{"10 Gbps", 3.75e9},
		{"", 125e6},
		{"garbage", 125e6},
	}
	for _, c := range cases {
		if got := rateCeiling(c.in); got != c.want {
			t.Errorf("rateCeiling(%q) = %v, want %v", c.in, got, c.want)
		}
	}
	// the counter restart seen on a USB phone: about 2.7 GB "in one second" on a 426 Mbps adapter
	if 2.7e9 <= rateCeiling("426.0 Mbps") {
		t.Error("a counter restart must be above the ceiling")
	}
}

// The restart seen on the 426 Mbps USB phone on 2026-11-10: both counters came back near zero, so the 32-bit
// difference was almost 2^32 in each direction (the day then showed 4.5 GB down and 4.4 GB up for a few hundred MB).
func TestCounterRestartIsNotTraffic(t *testing.T) {
	var last, now uint32 = 212_000_000, 3_000
	if plausibleDelta(uint64(now-last), uint64(now-last), 1.0, "426.0 Mbps") {
		t.Fatal("a counter that restarted must not count as traffic")
	}
	// ordinary traffic and a real wrap of the 32-bit counter stay accepted
	if !plausibleDelta(5_000_000, 400_000, 1.0, "426.0 Mbps") {
		t.Fatal("ordinary traffic was refused")
	}
	last, now = 4_294_000_000, 2_000_000
	if !plausibleDelta(uint64(now-last), 0, 1.0, "426.0 Mbps") {
		t.Fatal("a genuine wrap of the counter was refused")
	}
}

// Seen on a laptop with modern standby in December 2026: 1.4 GB came in during a four-hour "sleep" and was left out of
// the usage, as was everything read across a stall of a few seconds.
func TestTrafficAcrossAGapIsCounted(t *testing.T) {
	last := [2]uint64{3_000_000_000, 40_000_000}
	for _, c := range []struct {
		name    string
		now     [2]uint64
		wide    bool
		dt      float64
		in, out uint64
		logged  bool
	}{
		{"ordinary second", [2]uint64{3_005_000_000, 40_100_000}, true, 1, 5_000_000, 100_000, false},
		{"stall of 8 s", [2]uint64{3_006_944_365, 40_146_405}, true, 8, 6_944_365, 146_405, true},
		{"standby, past 4 GB", [2]uint64{4_390_137_833, 52_620_218}, true, 14627, 1_390_137_833, 12_620_218, true},
		{"nothing used asleep", last, true, 3600, 0, 0, false},
		{"restarted in a second", [2]uint64{3_000, 900}, true, 1, 0, 0, true},
		{"restarted while asleep", [2]uint64{700_000_000, 9_000_000}, true, 30_000, 0, 0, true},
		{"only one direction went down", [2]uint64{3_500_000_000, 9_000_000}, true, 30_000, 0, 0, true},
		{"faster than the adapter", [2]uint64{9_000_000_000, 40_000_000}, true, 1, 0, 0, true},
		{"32-bit, ordinary second", [2]uint64{3_005_000_000, 40_100_000}, false, 1, 5_000_000, 100_000, false},
		{"32-bit, across a gap", [2]uint64{3_006_944_365, 40_146_405}, false, 8, 0, 0, true},
		{"32-bit, restarted while asleep", [2]uint64{700_000_000, 9_000_000}, false, 30_000, 0, 0, true},
	} {
		in, out, what := countedBytes(last, c.now, c.wide, c.dt, "780.0 Mbps")
		if in != c.in || out != c.out || (what != "") != c.logged {
			t.Errorf("%s: counted %d in, %d out (%q); want %d, %d", c.name, in, out, what, c.in, c.out)
		}
	}
	// the 32-bit counters wrap at 4 GB in ordinary use
	if in, _, _ := countedBytes([2]uint64{1<<32 - 10, 0}, [2]uint64{30, 0}, false, 1, ""); in != 40 {
		t.Errorf("across the 32-bit wrap: %d", in)
	}
}
