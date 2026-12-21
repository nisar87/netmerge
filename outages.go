package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Outages: when each line could not be used, and for how long. A line is down while it does not reach the internet
// (its health checks fail) or after it went away (unplugged, adapter gone). A line that was never seen during this
// run is not counted as down: an old adapter that is simply not plugged in would otherwise be "down" for ever.
// Short drops close together (a flapping cable) are one outage. When no line works at all, the whole internet was
// down: that is recorded too (line "*"). Kept for 30 days in data/outages.json.

const (
	outageKeep  = 30 * 24 * time.Hour
	outageMerge = 60 * time.Second // back for less than this and down again: the same outage
	allLines    = "*"
)

type Outage struct {
	Line  string   `json:"line"`  // adapter name, or "*" for every line at once
	Label string   `json:"label"` // its name in the window at the time
	Start int64    `json:"start"` // unix seconds
	End   int64    `json:"end"`   // 0 while it is still down
	Kinds []string `json:"kinds"` // "internet" (no internet), "unplugged" (went away)
	// EndUnknown: NetMerge was closed while the line was down, so the end is when NetMerge was last running
	EndUnknown bool `json:"endUnknown,omitempty"`
}

type outageFile struct {
	LastSeen int64    `json:"lastSeen"`
	Outages  []Outage `json:"outages"`
}

var (
	outMu      sync.Mutex
	outList    []Outage
	outLoaded  bool
	outSeen    = map[string]bool{} // lines seen present during this run
	outSavedAt time.Time
	outDirty   bool
)

func outagePath() string { return filepath.Join(rootDir, "data", "outages.json") }

// loadOutages reads the record once. An outage still open from the last run is closed at the moment NetMerge was
// last running: whether and when the line recovered while NetMerge was closed is unknown.
func loadOutagesLocked() {
	if outLoaded {
		return
	}
	outLoaded = true
	b, err := os.ReadFile(outagePath())
	if err != nil {
		return
	}
	var f outageFile
	if json.Unmarshal(b, &f) != nil {
		return
	}
	for i := range f.Outages {
		if f.Outages[i].End == 0 {
			end := f.LastSeen
			if end < f.Outages[i].Start {
				end = f.Outages[i].Start
			}
			f.Outages[i].End, f.Outages[i].EndUnknown = end, true
		}
	}
	outList = f.Outages
	outDirty = true
}

type lineNow struct {
	name, label string
	present     bool
	dead        bool
	deadSince   time.Time
}

// outageTick records starts and ends from the lines' state right now (called once a second by the sampler).
func outageTick(now time.Time, lines []lineNow) {
	outMu.Lock()
	defer outMu.Unlock()
	loadOutagesLocked()
	anySeen, anyUp := false, false
	for _, l := range lines {
		if l.present {
			outSeen[l.name] = true
		}
		if !outSeen[l.name] {
			continue
		}
		anySeen = true
		kind := ""
		switch {
		case !l.present:
			kind = "unplugged"
		case l.dead:
			kind = "internet"
		}
		if kind == "" {
			anyUp = true
			outEndLocked(l.name, now)
			continue
		}
		start := now
		if kind == "internet" && !l.deadSince.IsZero() && l.deadSince.Before(now) {
			start = l.deadSince // the first failed check, not the moment it was judged down
		}
		outStartLocked(l.name, l.label, kind, start, now)
	}
	if anySeen && !anyUp {
		outStartLocked(allLines, "All lines", "internet", now, now)
	} else {
		outEndLocked(allLines, now)
	}
	if outDirty || now.Sub(outSavedAt) >= time.Minute {
		saveOutagesLocked(now)
	}
}

func outOpenLocked(line string) int {
	for i := len(outList) - 1; i >= 0; i-- {
		if outList[i].Line == line {
			if outList[i].End == 0 {
				return i
			}
			return -1
		}
	}
	return -1
}

func outStartLocked(line, label, kind string, start, now time.Time) {
	if i := outOpenLocked(line); i >= 0 {
		addKind(&outList[i], kind)
		return
	}
	// back only briefly: continue the last outage instead of starting another
	for i := len(outList) - 1; i >= 0; i-- {
		if outList[i].Line != line {
			continue
		}
		if !outList[i].EndUnknown && now.Unix()-outList[i].End < int64(outageMerge/time.Second) {
			outList[i].End = 0
			addKind(&outList[i], kind)
			outDirty = true
			logf("outage: %s down again within a minute; counted as the same outage", label)
			return
		}
		break
	}
	outList = append(outList, Outage{Line: line, Label: label, Start: start.Unix(), Kinds: []string{kind}})
	outDirty = true
	logf("outage started: %s (%s) since %s", label, kind, start.Format("15:04:05"))
}

func outEndLocked(line string, now time.Time) {
	if i := outOpenLocked(line); i >= 0 {
		outList[i].End = now.Unix()
		outDirty = true
		logf("outage ended: %s was down %s", outList[i].Label, fmtDur(time.Duration(outList[i].End-outList[i].Start)*time.Second))
	}
}

func addKind(o *Outage, k string) {
	for _, x := range o.Kinds {
		if x == k {
			return
		}
	}
	o.Kinds = append(o.Kinds, k)
	outDirty = true
}

func saveOutagesLocked(now time.Time) {
	cut := now.Add(-outageKeep).Unix()
	keep := outList[:0]
	for _, o := range outList {
		if o.End == 0 || o.End >= cut {
			keep = append(keep, o)
		}
	}
	outList = keep
	b, err := json.Marshal(outageFile{LastSeen: now.Unix(), Outages: outList})
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(outagePath()), 0o755)
	if atomicWrite(outagePath(), b) == nil {
		outSavedAt, outDirty = now, false
	}
}

func fmtDur(d time.Duration) string {
	if d < time.Minute {
		return d.Round(time.Second).String()
	}
	return d.Round(time.Minute).String()
}

// downIn: seconds a line was down within [from, to].
func downIn(list []Outage, line string, from, to int64) int64 {
	var sum int64
	for _, o := range list {
		if o.Line != line {
			continue
		}
		s, e := o.Start, o.End
		if e == 0 {
			e = to
		}
		if s < from {
			s = from
		}
		if e > to {
			e = to
		}
		if e > s {
			sum += e - s
		}
	}
	return sum
}

// OutageBrief is what a line's card shows: since when it is down now, its last finished outage, and how much of
// the last 7 days it was up.
type OutageBrief struct {
	DownSince int64   `json:"downSince,omitempty"`
	LastStart int64   `json:"lastStart,omitempty"`
	LastEnd   int64   `json:"lastEnd,omitempty"`
	Up7       float64 `json:"up7"` // percent of the last 7 days
}

func outageBrief(line string, now time.Time) OutageBrief {
	outMu.Lock()
	defer outMu.Unlock()
	loadOutagesLocked()
	var b OutageBrief
	for i := len(outList) - 1; i >= 0; i-- {
		o := outList[i]
		if o.Line != line {
			continue
		}
		if o.End == 0 {
			b.DownSince = o.Start
			continue
		}
		if b.LastEnd == 0 {
			b.LastStart, b.LastEnd = o.Start, o.End
		}
		if b.LastEnd != 0 && b.DownSince != 0 {
			break
		}
	}
	week := int64(7 * 24 * 3600)
	b.Up7 = 100 * (1 - float64(downIn(outList, line, now.Unix()-week, now.Unix()))/float64(week))
	return b
}

type outageSummary struct {
	Line  string  `json:"line"`
	Label string  `json:"label"`
	D1    int64   `json:"d1"` // seconds down in the last 24 hours
	D7    int64   `json:"d7"`
	D30   int64   `json:"d30"`
	Up7   float64 `json:"up7"`
	Count int     `json:"count"` // outages in the last 30 days
}

func registerOutageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/outages", guard(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		outMu.Lock()
		loadOutagesLocked()
		list := append([]Outage(nil), outList...)
		outMu.Unlock()
		s := getSettings()
		labels := map[string]string{allLines: "All lines"}
		order := []string{}
		for _, l := range s.Links {
			labels[l.Name] = l.Label
			order = append(order, l.Name)
		}
		seen := map[string]bool{}
		for _, o := range list {
			if _, ok := labels[o.Line]; !ok {
				labels[o.Line] = o.Label
				order = append(order, o.Line)
			}
			seen[o.Line] = true
		}
		order = append(order, allLines)
		var sum []outageSummary
		t := now.Unix()
		for _, line := range order {
			if !seen[line] && line == allLines {
				continue
			}
			n := 0
			for _, o := range list {
				if o.Line == line {
					n++
				}
			}
			sum = append(sum, outageSummary{Line: line, Label: labels[line],
				D1: downIn(list, line, t-86400, t), D7: downIn(list, line, t-7*86400, t), D30: downIn(list, line, t-30*86400, t),
				Up7: 100 * (1 - float64(downIn(list, line, t-7*86400, t))/float64(7*86400)), Count: n})
		}
		for i := range list {
			if l, ok := labels[list[i].Line]; ok && l != "" {
				list[i].Label = l // today's name for the line
			}
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].Start > list[j].Start })
		writeJSON(w, map[string]any{"now": t, "outages": list, "summary": sum})
	}))
}
