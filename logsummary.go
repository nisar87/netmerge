package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Repeated lines are summed up instead of written one by one: they filled half of the reports (one PC wrote 91
// near-identical "sampler was held up" lines in a day, another a "counts in the last minute" line every minute for
// hours) and could push the line that explains a problem out of the report's ~100 KB. What finding a bug needs is
// kept: when it started, how often, the worst case and its cause.

// ---- sampler stalls ----

// stallFullEvery is how often a short stall is written in full; the others of that hour are summed up.
const stallFullEvery = time.Hour

// a stall this long is always written in full (with what the PC was doing during it)
var stallAlwaysFull = 10 * time.Second

type stallSummary struct {
	mu       sync.Mutex
	since    time.Time // start of the current hour window (zero: none yet)
	n        int       // stalls summed up in this window (not written in full)
	longest  time.Duration
	shortest time.Duration
	causes   map[string]int
}

var stalls stallSummary

// note decides whether a stall of d, whose slowest step is cause, is written in full now. The stalls not written are
// summed up in the hourly line that flush writes.
func (s *stallSummary) note(now time.Time, d time.Duration, cause string) (full bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.since.IsZero() || now.Sub(s.since) >= stallFullEvery {
		s.flushLocked(now)
		s.since = now
		return true // the first stall of an hour
	}
	if d >= stallAlwaysFull {
		return true
	}
	if s.n == 0 || d > s.longest {
		s.longest = d
	}
	if s.n == 0 || d < s.shortest {
		s.shortest = d
	}
	s.n++
	if s.causes == nil {
		s.causes = map[string]int{}
	}
	s.causes[cause]++
	return false
}

// flush writes the hour's summary once the hour is over (or at once when force, as NetMerge closes).
func (s *stallSummary) flush(now time.Time, force bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.since.IsZero() || !force && now.Sub(s.since) < stallFullEvery {
		return
	}
	s.flushLocked(now)
	s.since = time.Time{}
}

func (s *stallSummary) flushLocked(now time.Time) {
	if s.n > 0 {
		logf("sampler was held up %d more time(s) since %s (%.1f–%.1f s); slowest step: %s",
			s.n, s.since.Format("15:04"), s.shortest.Seconds(), s.longest.Seconds(), topCounts(s.causes, 3))
	}
	s.n, s.longest, s.shortest, s.causes = 0, 0, 0, nil
}

// ---- counts of failed connections and checks ----

// quietMax: a minute with at most this many failed connections (and no failed checks) is only added to an hourly
// total; a single timeout now and then says nothing on its own (one healthy PC wrote one every hour).
const quietMax = 2

// stretchFull is how many minutes of a run of busy minutes are written in full before the rest of the run is summed
// up; stretchGap is how many minutes without failures end the run, stretchMax the longest run summed up in one line.
const (
	stretchFull = 3
	stretchGap  = 2
	stretchMax  = 30
)

type countSummary struct {
	quietSince time.Time
	quiet      map[string]int

	runMinutes int       // busy minutes in the current run
	idle       int       // minutes without failures since the run's last busy minute
	sumFrom    time.Time // first minute summed up (zero: nothing summed yet)
	sumTo      time.Time
	sumMinutes int
	sum        map[string]int
	worst      map[string]int
}

var countSum countSummary // used with countMu held

// minute takes one minute's counts (and whether it had the many-failures detail line) and returns the line to
// write for it now, if any, plus any summary lines that end with it.
func (c *countSummary) minute(now time.Time, m map[string]int, burst bool) (lines []string) {
	total, checks := 0, false
	for k, v := range m {
		total += v
		if strings.HasPrefix(k, "check.") {
			checks = true
		}
	}
	busy := total > quietMax || checks || burst
	if !busy {
		c.idle++
		if c.runMinutes > 0 && c.idle >= stretchGap {
			lines = append(lines, c.endRun()...)
		}
		if total > 0 {
			if c.quiet == nil {
				c.quiet, c.quietSince = map[string]int{}, now
			}
			for k, v := range m {
				c.quiet[k] += v
			}
		}
		if c.quiet != nil && now.Sub(c.quietSince) >= time.Hour {
			lines = append(lines, c.quietLine(now))
		}
		return lines
	}
	c.idle = 0
	c.runMinutes++
	if c.runMinutes <= stretchFull || burst {
		return append(lines, "counts in the last minute: "+joinCounts(m))
	}
	if c.sum == nil {
		c.sum, c.worst, c.sumFrom = map[string]int{}, map[string]int{}, now.Add(-time.Minute)
	}
	for k, v := range m {
		c.sum[k] += v
		if v > c.worst[k] {
			c.worst[k] = v
		}
	}
	c.sumTo = now
	c.sumMinutes++
	if c.sumMinutes >= stretchMax {
		lines = append(lines, c.sumLine())
	}
	return lines
}

// endRun ends a run of busy minutes, writing what was summed up of it.
func (c *countSummary) endRun() []string {
	var lines []string
	if c.sum != nil {
		lines = append(lines, c.sumLine())
	}
	c.runMinutes, c.idle = 0, 0
	return lines
}

func (c *countSummary) sumLine() string {
	keys := sortedKeys(c.sum)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s=%d (worst minute %d)", k, c.sum[k], c.worst[k])
	}
	line := fmt.Sprintf("counts from %s to %s (%d minute(s) with failures, summed up): %s",
		c.sumFrom.Format("15:04"), c.sumTo.Format("15:04"), c.sumMinutes, strings.Join(parts, " "))
	c.sum, c.worst, c.sumMinutes = nil, nil, 0
	return line
}

func (c *countSummary) quietLine(now time.Time) string {
	line := fmt.Sprintf("counts from %s to %s in minutes with at most %d failure(s): %s",
		c.quietSince.Format("15:04"), now.Format("15:04"), quietMax, joinCounts(c.quiet))
	c.quiet = nil
	return line
}

// flush writes whatever is summed up, as NetMerge closes.
func (c *countSummary) flush(now time.Time) []string {
	lines := c.endRun()
	if c.quiet != nil {
		lines = append(lines, c.quietLine(now))
	}
	return lines
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func joinCounts(m map[string]int) string {
	keys := sortedKeys(m)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s=%d", k, m[k])
	}
	return strings.Join(parts, " ")
}
