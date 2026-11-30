package main

// byteCounters reads every adapter's byte counters once: the 64-bit counters (for the usage kept across runs) and
// their low 32 bits (for the per-second speed, whose arithmetic handles the 32-bit wrap). On some PCs reading the
// adapter table takes seconds, mostly at start-up and after a wake, and the window's numbers wait for it; it used to
// be read three times per sample (the 64-bit table, then the 32-bit table twice: its size, then its rows). The
// 32-bit table holds the same counters cut to 32 bits, so it is now read only when the 64-bit one gives nothing.
func byteCounters() (map[int][2]uint32, map[int][2]uint64) {
	c64 := ifCounters64()
	if len(c64) == 0 {
		return ifCounters(), c64
	}
	return low32(c64), c64
}

// low32 cuts 64-bit byte counters to the 32-bit counters the older adapter table gives.
func low32(c64 map[int][2]uint64) map[int][2]uint32 {
	out := make(map[int][2]uint32, len(c64))
	for idx, v := range c64 {
		out[idx] = [2]uint32{uint32(v[0]), uint32(v[1])}
	}
	return out
}
