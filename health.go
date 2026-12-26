package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// NetMerge checks each connection itself (a small request out of that adapter every few seconds) instead of
// leaving it to the engine. The engine's own health check used to mark a connection "dead" when it was busy
// downloading, and then sent every new download to the other link only.
type probeState struct {
	ok     bool
	delay  int
	fails  int
	dead   bool
	portal bool
	since  time.Time // first failed check of the current run of failures
	goods  int       // good checks in a row while still left out (a line must prove itself before it rejoins)
}

const (
	rejoinGoods = 3 // good checks in a row a line that was down needs before it rejoins
)

var (
	probeMu sync.Mutex
	probes  = map[string]probeState{}
)

var probeURLs = []string{
	"http://www.gstatic.com/generate_204",
	"http://connectivitycheck.gstatic.com/generate_204",
	"http://www.msftconnecttest.com/connecttest.txt",
}

// isDead reports a connection that has had no working internet for a while (and no traffic) - it is left out
// of the engine's groups until it answers again.
func isDead(name string) bool {
	probeMu.Lock()
	defer probeMu.Unlock()
	return probes[name].dead
}

// isPortal: the line reaches a page that wants a sign-in first (captive portal), so it has no real internet yet.
func isPortal(name string) bool {
	probeMu.Lock()
	defer probeMu.Unlock()
	return probes[name].portal
}

func healthLoop() {
	time.Sleep(8 * time.Second)
	t := time.NewTicker(10 * time.Second)
	for {
		safely("probe", probeAll)
		<-t.C
	}
}

func probeAll() {
	s := getSettings()
	present := map[string]Adapter{}
	for _, a := range getAdapters(false) {
		present[a.Name] = a
	}
	var wg sync.WaitGroup
	for _, l := range s.Links {
		a, ok := present[l.Name]
		if !ok || !l.Enabled {
			probeMu.Lock()
			delete(probes, l.Name)
			probeMu.Unlock()
			continue
		}
		wg.Add(1)
		go func(name string, a Adapter) {
			defer wg.Done()
			safely("probe "+name, func() { probeOne(name, a) })
		}(l.Name, a)
	}
	wg.Wait()
}

// probing: lines with a check under way, so a quick re-check and the regular one never run together.
var probing = map[string]bool{}

// reprobe checks one line again now (after a failed check), if it is still there and not being checked.
func reprobe(name string) {
	a, ok := adapterByName(name)
	if !ok {
		return
	}
	probeOne(name, a)
}

func probeOne(name string, a Adapter) {
	probeMu.Lock()
	if probing[name] {
		probeMu.Unlock()
		return
	}
	probing[name] = true
	failing := probes[name].fails > 0
	probeMu.Unlock()
	defer func() {
		probeMu.Lock()
		delete(probing, name)
		probeMu.Unlock()
	}()
	c := clientFor(&a)
	c.Timeout = 7 * time.Second
	if failing {
		c.Timeout = 4 * time.Second // a line that just failed: answer quicker either way
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	ok, delay, portal := false, 0, false
	lastErr, portalWhy, lastStep := "", "", ""
	began := time.Now()
	for _, u := range probeURLs {
		if failing && time.Since(began) > 4*time.Second {
			break // re-checking a failing line: one slow round is answer enough
		}
		start := time.Now()
		steps := &checkSteps{}
		req, _ := http.NewRequestWithContext(steps.with(context.Background()), "GET", u, nil)
		resp, err := c.Do(req)
		if err != nil {
			lastErr, lastStep = err.Error(), steps.name()
			continue
		}
		bl := 0
		if resp.StatusCode == 200 {
			b := make([]byte, 16)
			bl, _ = resp.Body.Read(b)
		}
		resp.Body.Close()
		if portalResponse(u, resp.StatusCode, bl) {
			portal = true // answered, but by a sign-in page instead of the real server
			portalWhy = portalDetail(resp.StatusCode, bl, resp.Header.Get("Location"))
			break
		}
		if resp.StatusCode == 204 || resp.StatusCode == 200 {
			ok, delay = true, int(time.Since(start).Milliseconds())
			break
		}
	}
	// Only internet traffic the engine really received on the line shows it works: the adapter's own counters
	// also count the home network, broadcast noise and the unanswered retries apps send to a dead line.
	rx := engineRx(name)

	probeMu.Lock()
	st := probes[name]
	was, wasPortal := st.dead, st.portal
	st.portal = portal
	st = nextProbe(st, ok, delay, rx, portal, time.Now())
	if ok {
		qualityAdd(name, true, delay)
	} else if !st.ok {
		if portal {
			count("check." + name + ".signin-page")
		} else {
			count("check." + name + "." + failClass(lastErr))
		}
		qualityAdd(name, false, 0)
	}
	probes[name] = st
	probeMu.Unlock()
	if (!st.dead || (!ok && !portal)) && lineDiagDue(name, st.dead, st.dead && !was, time.Now()) {
		since := st.since
		go safely("line detail "+name, func() { lineDownDetail(name, a, lastStep, lastErr, since) })
	}
	if st.dead && st.goods > 0 {
		// answering again: check again soon, so it rejoins in about 10 seconds rather than half a minute
		time.AfterFunc(5*time.Second, func() { safely("probe "+name, func() { reprobe(name) }) })
	}
	if !st.ok && !st.dead {
		// one failed check: look again in a moment instead of in 10 seconds, so a line that really went down is
		// left out (and what was on it moved) within seconds rather than within a minute
		time.AfterFunc(2*time.Second, func() { safely("probe "+name, func() { reprobe(name) }) })
	}
	if st.portal && !wasPortal {
		logf("connection %s answers with a sign-in page (hotel or café Wi-Fi): %s", name, portalWhy)
		note("warn", "%s needs a sign-in page first (hotel or café Wi-Fi). Open a browser on that network and sign in.", labelFor(getSettings(), name))
		lineBalloon(name, "Sign-in needed", labelFor(getSettings(), name)+" needs you to sign in on its web page before it has internet.")
	}
	if st.dead != was {
		if st.dead {
			note("bad", "%s left out: it is not reaching the internet", labelFor(getSettings(), name))
		} else {
			note("good", "%s is back and joins the merge again", labelFor(getSettings(), name))
		}
		if st.dead {
			lineBalloon(name, "Connection down", labelFor(getSettings(), name)+" is not reaching the internet. It is left out until it recovers.")
		} else {
			lineBalloon(name, "Connection back", labelFor(getSettings(), name)+" is working again.")
		}
		logf("connection %s is %s", name, map[bool]string{true: "not reaching the internet - left out until it recovers", false: "back online"}[st.dead])
		applyNow("connection " + name + " " + map[bool]string{true: "stopped working", false: "works again"}[st.dead])
	}
	statsMu.Lock()
	health[name] = linkHealth{ok: st.ok, delay: st.delay, fails: st.fails}
	statsMu.Unlock()
}

// nextProbe is what one check does to a line's state: ok says whether the check got through, rx is the internet
// traffic the engine received on the line in the last second (bytes/s).
func nextProbe(st probeState, ok bool, delay int, rx float64, portal bool, now time.Time) probeState {
	st.portal = portal
	switch {
	case ok && st.dead && st.goods+1 < rejoinGoods:
		// back, but a line that flickers would rejoin and drop again every half minute (each time cutting what
		// runs on it): it stays out until it has answered several checks in a row
		st.goods++
	case ok:
		st = probeState{ok: true, delay: delay, portal: portal}
	case rx >= 12500 && !portal && !st.dead:
		// a link receiving internet traffic obviously works: a probe that fails while the line is full only
		// waited in the queue, so it does not count against the link
		st = probeState{ok: true, delay: st.delay}
	default:
		st.ok = false
		st.goods = 0
		st.fails++
		if st.fails == 1 {
			st.since = now
		}
		if st.fails >= 4 {
			st.dead = true
		}
	}
	return st
}

// lineBalloonGap: a line that keeps dropping out and coming back (a home router showing its own "no internet"
// page, a weak Wi-Fi) shows at most one pop-up in this time; the window still shows every change.
const lineBalloonGap = 10 * time.Minute

var (
	balloonMu   sync.Mutex
	lastBalloon = map[string]time.Time{} // per line: when its last pop-up was shown
	heldBalloon = map[string]bool{}      // per line: a pop-up was held back since then (said once in the log)
)

// balloonDue tells whether a pop-up about this line may be shown now, and notes it as shown when it may.
func balloonDue(name string, now time.Time) bool {
	balloonMu.Lock()
	defer balloonMu.Unlock()
	if last, ok := lastBalloon[name]; ok && now.Sub(last) < lineBalloonGap {
		if !heldBalloon[name] {
			heldBalloon[name] = true
			logf("connection %s keeps changing; its pop-ups are held back for up to %s", name, lineBalloonGap)
		}
		return false
	}
	lastBalloon[name] = now
	delete(heldBalloon, name)
	return true
}

func lineBalloon(name, title, text string) {
	if balloonDue(name, time.Now()) {
		trayBalloon(title, text)
	}
}

// portalDetail says what answered in place of the connectivity check, for the log: the status and, for a redirect,
// what kind of address it points to (never the address itself), so a router that answers for a minute while its
// own connection comes back can be told from a real hotel sign-in page.
func portalDetail(code, bodyLen int, location string) string {
	d := fmt.Sprintf("answered %d", code)
	if code >= 300 && code < 400 {
		host := ""
		if u, err := url.Parse(location); err == nil {
			host = u.Hostname()
		}
		switch ip := net.ParseIP(host); {
		case location == "":
			d += " with no redirect address"
		case host == "":
			d += " redirecting to a page of the same address"
		case ip == nil:
			d += " redirecting to a named address"
		case ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLoopback():
			d += " redirecting to a local address (a router or the network's own page)"
		default:
			d += " redirecting to an internet address"
		}
	} else if code == 200 {
		d += " with a page"
		if bodyLen == 0 {
			d += " (empty)"
		}
	}
	return d
}

// portalResponse: the connectivity-check address answers 204 when the internet is really there. A redirect or a
// normal 200 page instead means something in between (a sign-in page) is answering.
func portalResponse(url string, code, bodyLen int) bool {
	if code >= 300 && code < 400 {
		return true
	}
	if url == "http://www.msftconnecttest.com/connecttest.txt" {
		return false
	}
	return code == 200 && bodyLen > 0 // a real 204 has no body
}

// deadSince: when a line that is down now first failed its checks (zero when it is not down).
func deadSince(name string) time.Time {
	probeMu.Lock()
	defer probeMu.Unlock()
	if st := probes[name]; st.dead {
		return st.since
	}
	return time.Time{}
}
