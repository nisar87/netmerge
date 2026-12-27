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
	c32, c64 := byteCounters(nil)
	if len(c64) == 0 || len(c32) != len(c64) {
		t.Fatalf("counters: %v / %v", c32, c64)
	}
	for idx, w := range c64 {
		if v := c32[idx]; v[0] != uint32(w[0]) || v[1] != uint32(w[1]) {
			t.Fatalf("adapter %d: 32-bit %v, 64-bit %v", idx, v, w)
		}
	}
	// the counters move between readings (the development build makes up traffic; on Windows, real traffic)
	if a, _ := byteCounters(nil); len(a) == 0 {
		t.Fatal("second reading empty")
	}
}

// With the adapters NetMerge lists, only their counters are read (one row each, not the whole table), in both widths.
func TestByteCountersOnlyListedAdapters(t *testing.T) {
	_, all := byteCounters(nil)
	var idx []int
	for i := range all {
		idx = append(idx, i)
		break
	}
	if len(idx) == 0 {
		t.Fatal("no adapters")
	}
	c32, c64 := byteCounters(append(idx, idx[0]))
	if len(c64) != 1 || len(c32) != 1 {
		t.Fatalf("asked for adapter %d: %v / %v", idx[0], c32, c64)
	}
	if v, w := c32[idx[0]], c64[idx[0]]; v[0] != uint32(w[0]) || v[1] != uint32(w[1]) {
		t.Fatalf("32-bit %v, 64-bit %v", v, w)
	}
	// an adapter that cannot be read (gone a moment ago) gives nothing, and then the whole table is read
	if _, c := byteCounters([]int{1 << 30}); len(c) != len(all) {
		t.Fatalf("unknown adapter: %d counters, the table has %d", len(c), len(all))
	}
}

func TestAdapterIndices(t *testing.T) {
	got := adapterIndices([]Adapter{{Name: "a", Index: 7}, {Name: "b", Index: 0}, {Name: "c", Index: 7}, {Name: "d", Index: 3}})
	if len(got) != 2 || got[0] != 7 || got[1] != 3 {
		t.Fatalf("indices: %v", got)
	}
}
