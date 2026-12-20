package main

import (
	"fmt"
	"strconv"
	"strings"
)

// A network adapter's byte counter can restart from zero when the adapter is unplugged and plugged in again (a USB
// phone, a Wi-Fi stick). Read as an ordinary 32-bit counter that looks like billions of bytes in one second.
// Such a reading was once taken for the line's real speed, learned as its capacity and saved, which left every
// other line looking "too slow to help". A reading far above what the adapter can carry is therefore ignored.

// linkRateBytes turns the adapter's reported link speed ("426.0 Mbps", "1 Gbps") into bytes per second; 0 if unknown.
func linkRateBytes(rate string) float64 {
	f := strings.Fields(strings.TrimSpace(rate))
	if len(f) < 2 {
		return 0
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil || v <= 0 {
		return 0
	}
	switch strings.ToLower(f[1]) {
	case "kbps":
		return v * 1e3 / 8
	case "mbps":
		return v * 1e6 / 8
	case "gbps":
		return v * 1e9 / 8
	}
	return 0
}

// rateCeiling is the most bytes per second a line may plausibly carry: three times what the adapter reports, and
// never less than 1 Gbit/s (adapters often report a link speed lower than what they really do).
func rateCeiling(linkRate string) float64 {
	c := 3 * linkRateBytes(linkRate)
	if c < 125e6 {
		c = 125e6
	}
	return c
}

// counterGap: a 32-bit byte-counter reading taken this long after the previous one is not counted (countedBytes).
const counterGap = 6.0 // seconds

// plausibleDelta: can this many bytes (in / out) have crossed the adapter in dt seconds?
func plausibleDelta(dr, dtx uint64, dt float64, linkRate string) bool {
	if dt <= 0 {
		return true
	}
	c := rateCeiling(linkRate)
	return float64(dr)/dt <= c && float64(dtx)/dt <= c
}

// countedBytes gives the bytes (in, out) that crossed an adapter between two counter readings dt seconds apart, and
// a log line when the reading was unusual. wide says both readings come from the 64-bit counters.
//
// The 64-bit counters never wrap, so one that went down has restarted (adapter unplugged, or reset by sleep), and
// any other difference is real traffic, however long ago the last reading was: PCs with modern standby download
// gigabytes while they "sleep", and a stalled PC keeps its connections going. Those bytes used to be left out, so
// the usage and the data limits read too low. (If a restarted counter has already passed its old value, the
// difference is less than what really crossed, never more.)
//
// Only the 32-bit counters, read when Windows gives no 64-bit ones, cannot tell a restart from a wrap: there a
// restart reads as billions of bytes, which over a long gap still looks like a believable speed, so a reading across
// a gap is not counted.
func countedBytes(last, now [2]uint64, wide bool, dt float64, linkRate string) (dr, dtx uint64, what string) {
	if wide {
		if now[0] < last[0] || now[1] < last[1] {
			return 0, 0, "its byte counter started again from zero"
		}
		dr, dtx = now[0]-last[0], now[1]-last[1]
	} else {
		dr, dtx = uint64(uint32(now[0])-uint32(last[0])), uint64(uint32(now[1])-uint32(last[1]))
	}
	if !plausibleDelta(dr, dtx, dt, linkRate) {
		return 0, 0, fmt.Sprintf("ignored an impossible counter reading (%d bytes in, %d out in %.1f s)", dr, dtx, dt)
	}
	if dt > counterGap && dr+dtx > 0 {
		if !wide {
			return 0, 0, fmt.Sprintf("not counting %d bytes in, %d out read across a %.0f s gap", dr, dtx, dt)
		}
		return dr, dtx, fmt.Sprintf("counted %d bytes in, %d out read across a %.0f s gap", dr, dtx, dt)
	}
	return dr, dtx, ""
}
