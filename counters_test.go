package main

import "testing"

func TestLow32(t *testing.T) {
	got := low32(map[int][2]uint64{7: {1<<32 + 5, 3}, 11: {1<<40 - 1, 1 << 33}})
	if got[7] != [2]uint32{5, 3} || got[11] != [2]uint32{1<<32 - 1, 0} || len(got) != 2 {
		t.Fatalf("low32: %v", got)
	}
	// a wrapped 32-bit difference read from cut counters is still the true difference
	before, after := low32(map[int][2]uint64{1: {1<<32 - 10, 0}}), low32(map[int][2]uint64{1: {1<<32 + 30, 0}})
	if d := after[1][0] - before[1][0]; d != 40 {
		t.Fatalf("difference across the wrap: %d", d)
	}
}

// byteCounters reads the adapter table once and gives the same counters in both widths.
func TestByteCountersAgree(t *testing.T) {
	c32, c64 := byteCounters()
	if len(c64) == 0 || len(c32) != len(c64) {
		t.Fatalf("counters: %v / %v", c32, c64)
	}
	for idx, w := range c64 {
		if v := c32[idx]; v[0] != uint32(w[0]) || v[1] != uint32(w[1]) {
			t.Fatalf("adapter %d: 32-bit %v, 64-bit %v", idx, v, w)
		}
	}
	// the counters move between readings (the development build makes up traffic; on Windows, real traffic)
	if a, _ := byteCounters(); len(a) == 0 {
		t.Fatal("second reading empty")
	}
}
