package main

import (
	"encoding/json"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const histLen = 90

type LinkStat struct {
	Name     string      `json:"name"`
	Label    string      `json:"label"`
	Present  bool        `json:"present"`
	Enabled  bool        `json:"enabled"`
	Weight   int         `json:"weight"`
	Kind     string      `json:"kind"`
	Desc     string      `json:"desc"`
	IP       string      `json:"ip"`
	LinkRate string      `json:"linkRate"`
	Down     float64     `json:"down"` // bytes/s
	Up       float64     `json:"up"`
	Healthy  *bool       `json:"healthy"`
	Delay    int         `json:"delay"`
	Conns    int         `json:"conns"`
	History  []float64   `json:"history"`
	TotalRx  uint64      `json:"totalRx"`
	TotalTx  uint64      `json:"totalTx"`
	PublicIP string      `json:"publicIP"`
	SSID     string      `json:"ssid,omitempty"` // Wi-Fi network name
	Slots    int         `json:"slots"`          // of dispatchSlots: share of new connections the smart dispatcher gives it
	UseDay   uint64      `json:"useDay"`         // bytes today
	UseMonth uint64      `json:"useMonth"`       // bytes in the current allowance period
	QuotaOut bool        `json:"quotaOut"`       // allowance used up and the connection is left out
	Role     string      `json:"role"`
	Standby  bool        `json:"standby"` // role says it is not needed right now
	Slow     bool        `json:"slow"`    // far slower than the best line: kept as standby, no new connections
	Quality  Quality     `json:"quality"`
	Portal   bool        `json:"portal"` // the network wants a sign-in page first (hotel / café Wi-Fi)
	Outage   OutageBrief `json:"outage"` // down since (now), last outage, % up in the last 7 days
}

// DeviceStat is another device (a phone) whose traffic arrives through proxy sharing.
type DeviceStat struct {
	IP    string  `json:"ip"`
	Conns int     `json:"conns"`
	Down  float64 `json:"down"`
	Up    float64 `json:"up"`
}

type AppStat struct {
	Process string         `json:"process"`
	Down    float64        `json:"down"`
	Up      float64        `json:"up"`
	Conns   int            `json:"conns"`
	Links   map[string]int `json:"links"`
	Rule    string         `json:"rule"`
	Name    string         `json:"name,omitempty"` // the app's own name ("Microsoft Teams"), when its program file has one
}

type Snapshot struct {
	Running   bool              `json:"running"`
	Version   string            `json:"version"`
	App       string            `json:"app"` // NetMerge version (the window reloads itself when it changes)
	Error     string            `json:"error"`
	Uptime    int64             `json:"uptime"`
	Links     []LinkStat        `json:"links"`
	Apps      []AppStat         `json:"apps"`
	AppNames  map[string]string `json:"appNames,omitempty"` // process → the app's own name, for apps seen since start
	TotalDown float64           `json:"totalDown"`
	TotalUp   float64           `json:"totalUp"`
	PeakDown  float64           `json:"peakDown"`
	Conns     int               `json:"conns"`
	Total     []float64         `json:"total"`
	Devices   []DeviceStat      `json:"devices"` // other devices using proxy sharing
	Smart     bool              `json:"smart"`   // the smart dispatcher is steering new connections
	Activity  []ActivityEvent   `json:"activity"`
	SameISP   []string          `json:"sameIsp"`              // labels of lines that show the same public address (probably one provider)
	Call      *CallAdvice       `json:"callAdvice,omitempty"` // a call held on an unsteady line by your own rule (callwatch.go)
}

type linkTrack struct {
	lastRx, lastTx uint64
	have, wide     bool // a last reading is there / it came from the 64-bit counters
	rx, tx         float64
	hist           []float64
	totRx, totTx   uint64
	known, was     bool // presence seen before / last presence (for the history)
	idx            int
	desc           string
}

type connTrack struct{ down, up int64 }

var (
	statsMu   sync.Mutex
	tracks    = map[string]*linkTrack{}
	conns     = map[string]connTrack{}
	snap      Snapshot
	totalHist []float64
	peak      float64
	health    = map[string]linkHealth{}
	publicIPs = map[string]string{}
)

// linkHealth is the last engine health-check result for a link; fails counts consecutive bad readings.
type linkHealth struct {
	ok    bool
	delay int
	fails int
}

func push(h []float64, v float64) []float64 {
	h = append(h, v)
	if len(h) > histLen {
		h = h[len(h)-histLen:]
	}
	return h
}

var (
	checkBusy    atomic.Bool
	checkChanged int // touched only by the running engine check
)

func statsLoop() {
	t := time.NewTicker(time.Second)
	n := 0
	var last time.Time
	for range t.C {
		sampleClock.step("waiting for the next tick", time.Now())
		last = sampleTick(last, func() { sample(n%5 == 0) })
		if n%5 == 0 && checkBusy.CompareAndSwap(false, true) {
			// the engine check can wait seconds (an engine that does not answer, a restart): it runs beside the
			// sampler, so the speeds keep updating every second meanwhile
			go func() {
				defer checkBusy.Store(false)
				safely("engine check", func() {
					engine.Check()
					// a connection was plugged in / removed / re-weighted: reload the engine (after it stays that way 10 s)
					if running, _, _, _ := engine.Status(); running && engine.AppliedKey() != activeKey() {
						if checkChanged++; checkChanged >= 2 {
							checkChanged = 0
							logf("connections changed - updating the engine")
							go safely("apply", func() { logErr("update the engine after connections changed", engine.Apply()) })
						}
					} else {
						checkChanged = 0
					}
				})
			}()
		}
		n++
	}
}

// sampleNow and resumeHook are swapped by tests.
var (
	sampleNow  = time.Now
	resumeHook = onResume
)

// sampleTick runs one sample and returns when it ended. last is when the previous sample ended. A wake from sleep
// is found either in the gap before the sample or inside the sample itself: when the PC sleeps in the middle of a
// sample (waiting for a lock or the engine), the whole sleep lands inside it and the gap to the next tick looks
// normal, so without the second check the engine was never reloaded after that sleep.
func sampleTick(last time.Time, run func()) time.Time {
	if now := sampleNow(); wokeFromSleep(last, now) {
		lastWakeAt = now
		resumeHook()
		sampleClock.step("handling the wake from sleep", sampleNow())
	} else if resumeDetected(last, now) {
		logf("the sampler did not run for %.0f s but the PC did not sleep - not reloading the engine", now.Sub(last).Seconds())
	}
	start := sampleNow()
	safely("sampler", run)
	end := sampleNow() // a slow sample is not a sleep on its own (wokeFromSleep asks Windows)
	if wokeFromSleep(start, end) {
		logf("the PC slept during a sample (%.0f s)", end.Sub(start).Seconds())
		lastWakeAt = end
		resumeHook()
	}
	return end
}

type connList struct {
	Connections []mConn `json:"connections"`
}

var (
	lastApps      map[string]*AppStat
	lastDevs      map[string]*DeviceStat
	lastLinkConns map[string]int
	lastConnN     int
)

type connResult struct {
	ok   bool
	at   time.Time
	list connList
}

var connPending chan connResult

type mConn struct {
	ID       string   `json:"id"`
	Download int64    `json:"download"`
	Upload   int64    `json:"upload"`
	Chains   []string `json:"chains"`
	Rule     string   `json:"rule"`
	Payload  string   `json:"rulePayload"`
	Metadata struct {
		Process  string `json:"process"`
		Path     string `json:"processPath"`
		Type     string `json:"type"`
		SrcIP    string `json:"sourceIP"`
		DestIP   string `json:"destinationIP"`
		DestPort string `json:"destinationPort"`
		Host     string `json:"host"`
	} `json:"metadata"`
}

var lastSampleAt, lastCounterAt, lastConnAt time.Time

// lastWakeAt is when the sampler last found a wake from sleep. The sample after a wake measures its interval from
// before the sleep: that gap is the sleep, not NetMerge being held up, and used to be logged as a stall of hours.
var lastWakeAt time.Time

// sleptSince tells whether a wake from sleep was found at or after t.
func sleptSince(t time.Time) bool { return !lastWakeAt.IsZero() && !lastWakeAt.Before(t) }

func sample(slow bool) {
	now := time.Now()
	dtSec := 1.0
	if !lastSampleAt.IsZero() {
		dtSec = now.Sub(lastSampleAt).Seconds()
		if dtSec < 0.5 { // timer backlog after a slow tick: skip, never divide by a tiny interval
			return
		}
	}
	lastSampleAt = now
	defer func() { sampleClock.step("working out the numbers for the window", time.Now()) }()
	s := getSettings()
	sampleClock.step("starting a sample", time.Now())
	adapters := getAdapters(false)
	byName := map[string]Adapter{}
	for _, a := range adapters {
		byName[a.Name] = a
	}
	sampleClock.step("reading the adapter list", time.Now())
	if slow {
		syncLinks(adapters)
		s = getSettings()
		sampleClock.step("matching connections to the settings", time.Now())
	}
	counters, c64 := byteCounters(adapterIndices(adapters))
	sampleClock.step("reading the byte counters", time.Now())
	countOfflineUsage(byName, c64)
	ctrs := map[string]ctrLink{}
	// the byte counters were read just now: their interval is measured between reads, not from the start of the
	// sample (a slow engine reply in between used to stretch one interval and shrink the next: false 200+ Mbps spikes)
	cNow := time.Now()
	sampleClock.step("counting use while NetMerge was off", cNow)
	dtC := 1.0
	if !lastCounterAt.IsZero() {
		dtC = cNow.Sub(lastCounterAt).Seconds()
	}
	loadNote := stallLoad(time.Duration(dtC * float64(time.Second)))
	if dtC > 2.2 && !sleptSince(lastCounterAt) && stalls.note(cNow, time.Duration(dtC*float64(time.Second)), sampleClock.top()) {
		logf("sampler was held up for %.1f s; slow steps: %s%s", dtC, sampleClock.slowest(300*time.Millisecond), loadNote)
	}
	sampleClock.reset(cNow)
	lastCounterAt = cNow
	running, errMsg, started, version := engine.Status()
	sampleClock.step("asking the engine's state", time.Now())

	// --- engine connections (per app / per link) ---
	var mc connList
	// The engine's connection list can take seconds when the engine is under load. It is fetched in the background:
	// if it is not back within a moment, this tick keeps the previous per-app numbers and only the link speeds
	// (read from the adapters, always instant) move, so the window never freezes.
	gotConns := false
	var connAt time.Time
	if running {
		if connPending == nil {
			ch := make(chan connResult, 1)
			connPending = ch
			go func() {
				var r connResult
				if b, code, err := apiReq("GET", "/connections", nil); err == nil && code == 200 {
					if logErr("read the engine's connection list", json.Unmarshal(b, &r.list)) == nil {
						r.ok = true
					}
				}
				r.at = time.Now()
				ch <- r
			}()
		}
		var r connResult
		select {
		case r = <-connPending:
			connPending = nil
		case <-time.After(300 * time.Millisecond):
			r.ok = false
		}
		if r.ok {
			gotConns, connAt = true, r.at
			mc.Connections = r.list.Connections
		}
	} else {
		connPending = nil
	}
	sampleClock.step("waiting for the engine's connection list", time.Now())

	connNow := connAt
	if !gotConns {
		connNow = time.Now()
	}
	dtConn := dtSec
	if !lastConnAt.IsZero() {
		dtConn = connNow.Sub(lastConnAt).Seconds()
	}
	if gotConns {
		lastConnAt = connNow
	}
	if dtConn < 0.2 {
		dtConn = 0.2
	}

	statsMu.Lock()
	defer statsMu.Unlock()
	sampleClock.step("waiting for the window's numbers to be free", time.Now())

	type dbgConn struct {
		link string
		down float64
		dst  string
	}
	var dbgRows []dbgConn
	perDst := map[string]map[string]*dstShare{} // server -> line -> its connections there (for dragLines)
	engNow := map[string]engRate{}              // line -> internet traffic the engine carried on it (health, dispatch)
	devs := map[string]*DeviceStat{}
	apps := map[string]*AppStat{}
	linkConns := map[string]int{}
	newConns := map[string]connTrack{}
	for _, c := range mc.Connections {
		proc := strings.ToLower(c.Metadata.Process)
		if proc == "" {
			proc = "system"
		}
		prev, had := conns[c.ID]
		d, u := float64(0), float64(0)
		if had {
			d, u = float64(c.Download-prev.down)/dtConn, float64(c.Upload-prev.up)/dtConn
			if d < 0 {
				d = 0
			}
			if u < 0 {
				u = 0
			}
		}
		newConns[c.ID] = connTrack{c.Download, c.Upload}
		a := apps[proc]
		if a == nil {
			a = &AppStat{Process: proc, Links: map[string]int{}}
			apps[proc] = a
		}
		if a.Name == "" && c.Metadata.Path != "" {
			a.Name = appName(proc, c.Metadata.Path)
		}
		a.Down += d
		a.Up += u
		a.Conns++
		// connections that arrive from other devices (phones using proxy sharing) rather than from this PC
		if t := c.Metadata.Type; t != "" && t != "Tun" && t != "Inner" && c.Metadata.SrcIP != "" && c.Metadata.SrcIP != "127.0.0.1" {
			dv := devs[c.Metadata.SrcIP]
			if dv == nil {
				dv = &DeviceStat{IP: c.Metadata.SrcIP}
				devs[c.Metadata.SrcIP] = dv
			}
			dv.Conns++
			dv.Down += d
			dv.Up += u
		}
		ln := ""
		if len(c.Chains) > 0 {
			ln = proxyToLink(s, c.Chains[0])
			if ln == "" && c.Chains[0] == "DIRECT" {
				ln = "bypass"
			}
		}
		if ln != "" {
			a.Links[ln]++
			linkConns[ln]++
			if ln != "bypass" && had {
				r := engNow[ln]
				r.rx += d
				r.tx += u
				engNow[ln] = r
			}
			// only connections that are moving data are compared: an idle keep-alive would make a fast line look slow
			if ln != "bypass" && had && d >= 4e3 {
				dst := c.Metadata.Host
				if dst == "" {
					dst = c.Metadata.DestIP
				}
				m := perDst[dst]
				if m == nil {
					m = map[string]*dstShare{}
					perDst[dst] = m
				}
				x := m[ln]
				if x == nil {
					x = &dstShare{}
					m[ln] = x
				}
				x.n++
				x.down += d
			}
		}
		if d > 12500 {
			dst := c.Metadata.Host
			if dst == "" {
				dst = c.Metadata.DestIP
			}
			dbgRows = append(dbgRows, dbgConn{labelFor(s, ln), d, dst + ":" + c.Metadata.DestPort})
		}
	}
	if gotConns {
		noteDragging(perDst)
		engMu.Lock()
		engRx = engNow
		engMu.Unlock()
		conns = newConns
		lastApps, lastDevs, lastLinkConns, lastConnN = apps, devs, linkConns, len(mc.Connections)
	} else if running {
		apps, devs, linkConns = lastApps, lastDevs, lastLinkConns
		if apps == nil {
			apps, devs, linkConns = map[string]*AppStat{}, map[string]*DeviceStat{}, map[string]int{}
		}
		mc.Connections = make([]mConn, lastConnN)
	} else {
		conns = newConns
		lastApps, lastDevs, lastLinkConns, lastConnN = nil, nil, nil, 0
	}

	// remember apps we have seen, for the app picker
	if len(apps) > 0 {
		go rememberApps(apps)
	}

	var links []LinkStat
	var totDown, totUp float64
	var outNow []lineNow
	for _, l := range s.Links {
		tr := tracks[l.Name]
		if tr == nil {
			tr = &linkTrack{}
			tracks[l.Name] = tr
		}
		a, present := byName[l.Name]
		if tr.known && tr.was != present {
			if present {
				note("good", "%s is connected again", labelFor(s, l.Name))
			} else {
				note("warn", "%s was unplugged or lost its connection", labelFor(s, l.Name))
			}
		}
		tr.known, tr.was = true, present
		if present {
			// the same name can end up on another adapter or index (a USB adapter plugged in again, a cable moved):
			// the old byte counter means nothing for the new one, so start counting again instead of adding a
			// huge false difference to the usage
			if tr.have && (tr.idx != a.Index || tr.desc != a.Desc) {
				tr.have = false
			}
			tr.idx, tr.desc = a.Index, a.Desc
			if c, ok := counters[a.Index]; ok {
				now, wide := c64[a.Index]
				if !wide {
					now = [2]uint64{uint64(c[0]), uint64(c[1])}
				}
				if tr.have {
					// A reading that comes right after a stall (no sample for >2.2 s) or right behind another one
					// (<0.5 s) is not trusted for the speed shown: the previous speed is kept for that tick. The
					// bytes still count towards the totals, so usage stays exact.
					dr, dtx, what := countedBytes([2]uint64{tr.lastRx, tr.lastTx}, now, tr.wide && wide, dtC, a.LinkRate)
					switch {
					case what != "":
						logf("%s: %s", l.Name, what)
					case dtC >= 0.5 && dtC <= 2.2:
						tr.rx, tr.tx = float64(dr)/dtC, float64(dtx)/dtC
					}
					tr.totRx += dr
					tr.totTx += dtx
					sampleClock.step("speeds per connection", time.Now())
					usageAdd(l.Name, dr, dtx)
					sampleClock.step("adding to the data usage", time.Now())
				}
				tr.lastRx, tr.lastTx, tr.have, tr.wide = now[0], now[1], true, wide
				if wide {
					ctrs[l.Name] = ctrLink{Idx: a.Index, Desc: a.Desc, Rx: now[0], Tx: now[1]}
				}
			}
		} else {
			tr.have, tr.rx, tr.tx = false, 0, 0
		}
		tr.hist = push(tr.hist, tr.rx)
		sampleClock.step("speeds per connection", time.Now())
		ls := LinkStat{Name: l.Name, Label: l.Label, Present: present, Enabled: l.Enabled, Weight: l.Weight,
			Kind: a.Kind, Desc: a.Desc, IP: a.IP, LinkRate: a.LinkRate, Down: tr.rx, Up: tr.tx,
			Conns: linkConns[l.Name], History: append([]float64(nil), tr.hist...), TotalRx: tr.totRx, TotalTx: tr.totTx,
			PublicIP: publicIPs[l.Name], SSID: a.SSID}
		ls.UseDay, ls.UseMonth = usageSum(l.Name, s.QuotaReset)
		sampleClock.step("adding up the data usage", time.Now())
		ls.QuotaOut = isQuotaOut(l.Name)
		ls.Quality = qualityFor(l.Name)
		ls.Portal = isPortal(l.Name)
		if l.Enabled {
			outNow = append(outNow, lineNow{name: l.Name, label: l.Label, present: present, dead: isDead(l.Name), deadSince: deadSince(l.Name)})
		}
		ls.Outage = outageBrief(l.Name, now)
		sampleClock.step("quality and sign-in page per connection", time.Now())
		ls.Role, ls.Standby = l.Role, running && l.Enabled && present && isStandby(l)
		if n, on := dispatchSlotsOf(l.Name); on && n == 0 && dispatchSlowOf(l.Name) && running && l.Enabled && present && !ls.Standby {
			ls.Slow = true
		}
		if n, ok := dispatchSlotsOf(l.Name); ok {
			ls.Slots = n
		}
		if h, ok := health[l.Name]; ok && running && l.Enabled && present {
			// Only call a link offline after several bad readings in a row AND no traffic on it:
			// a link that is busy downloading obviously works, even if a health probe was slow.
			v := !(h.fails >= 3 && tr.rx < 12500 && tr.tx < 12500)
			ls.Healthy, ls.Delay = &v, h.delay
			if !v {
				// the delay is the last check that got through, from before the line went down: showing it would
				// suggest the line still answers
				ls.Delay = 0
			}
		}
		if present {
			totDown += tr.rx
			totUp += tr.tx
		}
		links = append(links, ls)
	}
	outageTick(now, outNow)
	sampleClock.step("speeds and usage per connection", time.Now())
	usageSetCounters(ctrs)
	sampleClock.step("noting the byte counters for the usage", time.Now())
	totalHist = push(totalHist, totDown)
	if totDown > peak {
		peak = totDown
	}

	ruleOf := map[string]string{}
	for _, r := range s.AppRules {
		ruleOf[r.Process] = r.Target
	}
	var appList []AppStat
	for _, a := range apps {
		a.Rule = ruleOf[a.Process]
		appList = append(appList, *a)
	}
	sort.Slice(appList, func(i, j int) bool {
		if appList[i].Down+appList[i].Up != appList[j].Down+appList[j].Up {
			return appList[i].Down+appList[i].Up > appList[j].Down+appList[j].Up
		}
		return appList[i].Conns > appList[j].Conns
	})
	if len(appList) > 40 {
		appList = appList[:40]
	}

	// the per-second line is always kept for the last few minutes (for diagnostics), and also written to
	// rates.log when the debug log is on
	if totDown > 62500 || totUp > 62500 {
		var sb strings.Builder
		fmt.Fprintf(&sb, "%s total dn=%.1f up=%.1f Mbps", time.Now().Format("15:04:05"), totDown*8/1e6, totUp*8/1e6)
		for _, l := range links {
			fmt.Fprintf(&sb, " | %s dn=%.1f up=%.1f conns=%d", l.Label, l.Down*8/1e6, l.Up*8/1e6, l.Conns)
			if h, ok := health[l.Name]; ok {
				fmt.Fprintf(&sb, " probe=%v/%dms/fails%d", h.ok, h.delay, h.fails)
			}
		}
		sb.WriteString(dispatchInfo())
		if len(appList) > 0 {
			t := appList[0]
			fmt.Fprintf(&sb, " | top %s dn=%.1f links=", t.Process, t.Down*8/1e6)
			for n, c := range t.Links {
				fmt.Fprintf(&sb, "%s:%d ", labelFor(s, n), c)
			}
		}
		keepRate(sb.String(), s.DebugLog)
		if len(dbgRows) > 0 && totDown > 2.5e6 {
			sort.Slice(dbgRows, func(i, j int) bool { return dbgRows[i].down > dbgRows[j].down })
			if len(dbgRows) > 16 {
				dbgRows = dbgRows[:16]
			}
			var cb strings.Builder
			cb.WriteString(time.Now().Format("15:04:05") + " conns:")
			for _, r := range dbgRows {
				fmt.Fprintf(&cb, " %s %.1f %s;", r.link, r.down*8/1e6, r.dst)
			}
			keepRate(cb.String(), s.DebugLog)
		}
	}
	sampleClock.step("keeping the rate lines", time.Now())

	up := int64(0)
	if running {
		up = int64(time.Since(started).Seconds())
	}
	snap = Snapshot{Running: running, Version: version, App: appVersion, Error: errMsg, Uptime: up, Links: links, Apps: appList, AppNames: appNames(),
		TotalDown: totDown, TotalUp: totUp, PeakDown: peak, Conns: len(mc.Connections),
		Total: append([]float64(nil), totalHist...)}
	_, snap.Smart = dispatchSlotsOf("")
	snap.SameISP = sameProviderLines(links)
	snap.Call = watchCalls(now, getSettings(), links, appList)
	noteSameProvider(snap.SameISP)
	snap.Activity = recentActivity(8)
	for _, dv := range devs {
		snap.Devices = append(snap.Devices, *dv)
	}
	sort.Slice(snap.Devices, func(i, j int) bool { return snap.Devices[i].IP < snap.Devices[j].IP })
}

func getSnapshot() Snapshot {
	statsMu.Lock()
	defer statsMu.Unlock()
	return snap
}

func rememberApps(apps map[string]*AppStat) {
	lockSettings()
	defer unlockSettings()
	seen := map[string]bool{}
	for _, a := range settings.SeenApps {
		seen[a] = true
	}
	changed := false
	for p := range apps {
		if p != "system" && strings.HasSuffix(p, ".exe") && !seen[p] {
			settings.SeenApps = append(settings.SeenApps, p)
			seen[p] = true
			changed = true
		}
	}
	if changed {
		sort.Strings(settings.SeenApps)
		if len(settings.SeenApps) > 400 {
			settings.SeenApps = settings.SeenApps[:400]
		}
		saveSettingsLocked()
	}
}

func labelFor(s Settings, name string) string {
	for _, l := range s.Links {
		if l.Name == name {
			return l.Label
		}
	}
	return name
}

var (
	recentMu    sync.Mutex
	recentRates []string // the last 600 rate lines (about 5 to 10 minutes of traffic)
)

func keepRate(line string, toFile bool) {
	recentMu.Lock()
	recentRates = append(recentRates, line)
	if len(recentRates) > 600 {
		recentRates = recentRates[len(recentRates)-600:]
	}
	recentMu.Unlock()
	if toFile {
		rateWriterOnce.Do(func() { go rateWriter() })
		select {
		case rateFileCh <- line:
		default: // the disk is far behind: drop the line rather than hold up the sampler (and the window)
			rateDropped.Add(1)
		}
	}
}

// rates.log is written by its own goroutine: the sampler calls keepRate with the window's numbers locked, and a
// slow disk (or a virus scanner looking at every write) used to hold the sampler up for seconds each tick.
var (
	rateFileCh     = make(chan string, 512)
	rateWriterOnce sync.Once
	rateDropped    atomic.Int64
	rateWrite      = appendRates // replaced in tests
)

func rateWriter() {
	for line := range rateFileCh {
		batch := []string{line}
	more:
		for len(batch) < 512 {
			select {
			case l := <-rateFileCh:
				batch = append(batch, l)
			default:
				break more
			}
		}
		if n := rateDropped.Swap(0); n > 0 {
			logf("rates.log: %d lines dropped because the disk was too slow", n)
		}
		safely("write rates.log", func() { rateWrite(strings.Join(batch, "\n")) })
	}
}

func recentRatesText() []byte {
	recentMu.Lock()
	defer recentMu.Unlock()
	return []byte(strings.Join(recentRates, "\n"))
}

// rates.log: one line per second while traffic flows, so slow links can be diagnosed afterwards.
func appendRates(line string) {
	p := filepath.Join(rootDir, "data", "rates.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 4<<20 {
		_ = os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line + "\n")
	f.Close()
}

type dstShare struct {
	n    int
	down float64
}

var (
	dragMu   sync.Mutex
	drag     = map[string]bool{}
	dragHist = map[string]uint8{} // the last 8 seconds, one bit each: was the line slow then

	engMu sync.Mutex
	engRx = map[string]engRate{}
)

// engRate: bytes per second the engine received from (rx) and sent to (tx) the internet on a line in the last second
type engRate struct{ rx, tx float64 }

// engineRate is the internet traffic on a line. The adapter's own counters also count the home network (a copy to
// another PC, a TV, a shared phone's leg to this PC) and unanswered retries; a 1-minute copy to a NAS was learned as
// an 880 Mbit/s internet line and gave it nearly every new connection for an hour.
func engineRate(name string) engRate {
	engMu.Lock()
	defer engMu.Unlock()
	return engRx[name]
}

// engineRx: internet bytes per second the engine received on a line in the last second. Unlike the adapter's own
// counters it leaves out the home network, broadcast noise, shared phones and an app's unanswered retries.
func engineRx(name string) float64 {
	engMu.Lock()
	defer engMu.Unlock()
	return engRx[name].rx
}

// noteDragging finds lines that hold back a download split over several lines: for one server that sends at least
// 8 Mbit/s in all, this line's moving connections each carry under an eighth of what the best line's carry. That
// compares like with like (same server, same moment). A line is not called slow when it is the best line for some
// other busy server (each line fast to its own provider's servers), every line is never called slow at once, and it
// must be slow in 5 of the last 8 seconds.
func noteDragging(perDst map[string]map[string]*dstShare) {
	slow, best := map[string]bool{}, map[string]bool{}
	for _, lines := range perDst {
		if len(lines) < 2 {
			continue
		}
		total, top, topLine := 0.0, 0.0, ""
		for ln, x := range lines {
			total += x.down
			if per := x.down / float64(x.n); per > top {
				top, topLine = per, ln
			}
		}
		if total < 1e6 || top < 250e3 {
			continue
		}
		best[topLine] = true
		for ln, x := range lines {
			if x.down/float64(x.n) < top/8 {
				slow[ln] = true
			}
		}
	}
	now := map[string]bool{}
	for ln := range slow {
		if !best[ln] {
			now[ln] = true
		}
	}
	dragMu.Lock()
	defer dragMu.Unlock()
	names := map[string]bool{}
	for ln := range dragHist {
		names[ln] = true
	}
	for ln := range now {
		names[ln] = true
	}
	out := map[string]bool{}
	for ln := range names {
		h := dragHist[ln] << 1
		if now[ln] {
			h |= 1
		}
		if h == 0 {
			delete(dragHist, ln)
			continue
		}
		dragHist[ln] = h
		if bits.OnesCount8(h) >= 5 {
			out[ln] = true
		}
	}
	drag = out
}

func isDragging(name string) bool {
	dragMu.Lock()
	defer dragMu.Unlock()
	return drag[name]
}
