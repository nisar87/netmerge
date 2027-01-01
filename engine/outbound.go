package engine

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Outbound is where a connection can be sent: a line (one network adapter), DIRECT, REJECT, or a group of them.
type Outbound interface {
	Name() string
	Type() string // as /proxies reports it: Direct, Reject, Selector, LoadBalance
}

// Line sends traffic out through one network adapter. Several Line values can share an adapter (weights: "LINK1#2").
type Line struct {
	name  string
	iface string // adapter name; "" = the system's normal route (DIRECT)
	udp   bool
	// failUntil: the whole line is passed over until then (several websites failed on it at once)
	failUntil atomic.Int64
	fmu       sync.Mutex
	hostFail  map[string]int64 // website -> passed over for it until then (only this website)
	recent    []lineFail       // recent failures, to tell a bad line from one slow website
}

type lineFail struct {
	key string
	at  int64
}

// lineFailWindow: how long a failure counts; lineFailSites: how many different websites must fail on a line within
// that time before the whole line is passed over.
const (
	lineFailWindow = 10 * time.Second
	lineFailSites  = 3
)

func (l *Line) Name() string { return l.name }
func (l *Line) Type() string { return "Direct" }

// Base is the adapter-level identity: "LINK1#2" and "LINK1" are the same line.
func (l *Line) Base() string {
	if i := strings.IndexByte(l.name, '#'); i > 0 {
		return l.name[:i]
	}
	return l.name
}

func (l *Line) healthy() bool { return time.Now().UnixNano() >= l.failUntil.Load() }

// healthyFor: the line is not passed over for this website (key "" asks about the whole line only).
func (l *Line) healthyFor(key string) bool {
	now := time.Now().UnixNano()
	if now < l.failUntil.Load() {
		return false
	}
	if key == "" {
		return true
	}
	l.fmu.Lock()
	until, ok := l.hostFail[key]
	l.fmu.Unlock()
	return !ok || now >= until
}

// markFailed is called when another line made a connection while this one failed or was still trying (when every
// line fails, it is the website's fault and nothing is marked). The line is then put last for that website for 10
// seconds. Only when lineFailSites different websites fail on it within that time is the whole line put last: one
// slow website is not a bad line. (Seen on a real PC: Chrome's error-report server, slow on LAN, put LAN last for
// everything, and a download that opened its 8 parts in those seconds ran on Wi-Fi alone while LAN was idle.
// Before that, nvidia's server timing out on one line pushed a whole speed test onto the other.)
func (l *Line) markFailed(key string) {
	now := time.Now()
	until := now.Add(lineFailWindow).UnixNano()
	if key == "" {
		l.failUntil.Store(until)
		return
	}
	l.fmu.Lock()
	defer l.fmu.Unlock()
	if l.hostFail == nil {
		l.hostFail = map[string]int64{}
	}
	for k, t := range l.hostFail {
		if t <= now.UnixNano() {
			delete(l.hostFail, k)
		}
	}
	l.hostFail[key] = until
	keep := l.recent[:0]
	for _, f := range l.recent {
		if now.UnixNano()-f.at < int64(lineFailWindow) {
			keep = append(keep, f)
		}
	}
	l.recent = append(keep, lineFail{key, now.UnixNano()})
	sites := map[string]bool{}
	for _, f := range l.recent {
		sites[f.key] = true
	}
	if len(sites) >= lineFailSites {
		l.failUntil.Store(until)
	}
}

// markOK: the line just made a connection, so it works: nothing is held against it any more for that website, and
// the whole line is no longer passed over.
func (l *Line) markOK(key string) {
	l.failUntil.Store(0)
	if key == "" {
		return
	}
	l.fmu.Lock()
	delete(l.hostFail, key)
	keep := l.recent[:0]
	for _, f := range l.recent {
		if f.key != key {
			keep = append(keep, f)
		}
	}
	l.recent = keep
	l.fmu.Unlock()
}

// failKey names the website a connection goes to, for markFailed/healthyFor: its name, or else its address.
func failKey(m *Metadata) string {
	if m == nil {
		return ""
	}
	if h := m.ruleHost(); h != "" {
		return strings.ToLower(h)
	}
	if m.DstIP.IsValid() {
		return m.DstIP.String()
	}
	return ""
}

type Reject struct{}

func (Reject) Name() string { return "REJECT" }
func (Reject) Type() string { return "Reject" }

// Selector points at one member; NetMerge changes it through the API (SLOTn, CALL, ONLY).
type Selector struct {
	name    string
	members []string
	mu      sync.RWMutex
	now     string
}

func (s *Selector) Name() string { return s.name }
func (s *Selector) Type() string { return "Selector" }
func (s *Selector) Now() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.now
}
func (s *Selector) Set(name string) bool {
	for _, m := range s.members {
		if m == name {
			s.mu.Lock()
			s.now = name
			s.mu.Unlock()
			return true
		}
	}
	return false
}

// LoadBalance spreads connections over its members: in turn (round-robin) or by website (consistent-hashing).
type LoadBalance struct {
	name     string
	strategy string
	members  []string
	next     atomic.Uint64
}

func (b *LoadBalance) Name() string { return b.name }
func (b *LoadBalance) Type() string { return "LoadBalance" }

// Router knows every outbound and turns "a group" into an ordered list of lines to try.
type Router struct {
	outs  map[string]Outbound
	order []string // names in config order, for /proxies
}

func newRouter(c *Config) (*Router, error) {
	r := &Router{outs: map[string]Outbound{}}
	add := func(o Outbound) {
		r.outs[o.Name()] = o
		r.order = append(r.order, o.Name())
	}
	add(&Line{name: "DIRECT", udp: true})
	add(Reject{})
	for _, p := range c.Proxies {
		if p.Type != "direct" {
			return nil, fmt.Errorf("line %s: type %q is not supported", p.Name, p.Type)
		}
		add(&Line{name: p.Name, iface: p.InterfaceName, udp: p.UDP})
	}
	for _, g := range c.Groups {
		switch g.Type {
		case "select":
			s := &Selector{name: g.Name, members: g.Proxies}
			if len(g.Proxies) > 0 {
				s.now = g.Proxies[0]
			}
			add(s)
		case "load-balance":
			st := g.Strategy
			if st == "" {
				st = "consistent-hashing"
			}
			add(&LoadBalance{name: g.Name, strategy: st, members: g.Proxies})
		default:
			return nil, fmt.Errorf("group %s: type %q is not supported", g.Name, g.Type)
		}
	}
	for _, g := range c.Groups {
		for _, m := range g.Proxies {
			if _, ok := r.outs[m]; !ok {
				return nil, fmt.Errorf("group %s lists %s, which does not exist", g.Name, m)
			}
		}
	}
	return r, nil
}

// carry over what NetMerge chose (SLOTn, CALL, ONLY) when the settings are reloaded, as far as it still exists
func (r *Router) keepChoices(old *Router) {
	if old == nil {
		return
	}
	for n, o := range r.outs {
		if s, ok := o.(*Selector); ok {
			if os, ok := old.outs[n].(*Selector); ok {
				s.Set(os.Now())
			}
		}
	}
}

// plan is the order of lines to try for one connection, and the chain of names for the connection list.
type plan struct {
	lines  []*Line
	chain  []string // first entry: the line actually used (filled in after connecting), then the groups
	reject bool
}

// resolvePlan expands target into lines: the chosen one first, then the other members of the groups on the way
// as fallbacks, in case the chosen line cannot connect.
func (r *Router) resolvePlan(target string, m *Metadata) (*plan, error) {
	p := &plan{}
	var groups []string // the groups on the chosen path, outermost first
	var walk func(name string, depth int, primary bool) ([]*Line, error)
	walk = func(name string, depth int, primary bool) ([]*Line, error) {
		if depth > 8 {
			return nil, errors.New("groups refer to each other in a loop")
		}
		o, ok := r.outs[name]
		if !ok {
			return nil, fmt.Errorf("unknown outbound %s", name)
		}
		switch x := o.(type) {
		case Reject:
			if primary {
				p.reject = true
			}
			return nil, nil
		case *Line:
			return []*Line{x}, nil
		case *Selector:
			if primary {
				groups = append(groups, x.name)
			}
			now := x.Now()
			out, err := walk(now, depth+1, primary)
			if err != nil || p.reject {
				return out, err
			}
			for _, mn := range x.members { // NetMerge's explicit choice first; the rest only as a fallback
				if mn != now {
					more, _ := walk(mn, depth+1, false)
					out = append(out, more...)
				}
			}
			return out, nil
		case *LoadBalance:
			if len(x.members) == 0 {
				return nil, fmt.Errorf("group %s is empty", x.name)
			}
			if primary {
				groups = append(groups, x.name)
			}
			order := make([]string, len(x.members))
			if x.strategy == "round-robin" {
				start := 0
				if primary {
					start = int((x.next.Add(1) - 1) % uint64(len(x.members)))
				}
				for i := range order {
					order[i] = x.members[(start+i)%len(x.members)]
				}
			} else {
				order = rendezvous(hashKey(m), x.members)
			}
			var out []*Line
			for i, mn := range order {
				more, err := walk(mn, depth+1, primary && i == 0)
				if err != nil {
					return nil, err
				}
				if p.reject {
					return nil, nil
				}
				out = append(out, more...)
			}
			return out, nil
		}
		return nil, fmt.Errorf("unknown outbound %s", name)
	}
	lines, err := walk(target, 0, true)
	if err != nil {
		return nil, err
	}
	// the same adapter listed twice (weights): keep the first; lines that just failed go to the back
	seen := map[string]bool{}
	var good, later []*Line
	for _, l := range lines {
		k := l.Base() + "|" + l.iface
		if seen[k] {
			continue
		}
		seen[k] = true
		if l.healthyFor(failKey(m)) {
			good = append(good, l)
		} else {
			later = append(later, l)
		}
	}
	p.lines = append(good, later...)
	for i := len(groups) - 1; i >= 0; i-- { // line first, then groups from the innermost out
		p.chain = append(p.chain, groups[i])
	}
	return p, nil
}

// hashKey keeps one website on one line: the registrable part of its name (or the address).
func hashKey(m *Metadata) uint64 {
	k := m.ruleHost()
	if k != "" {
		k = siteOf(k)
	} else if m.DstIP.IsValid() {
		k = m.DstIP.Unmap().String()
	}
	h := fnv.New64a()
	h.Write([]byte(k))
	return h.Sum64()
}

// ---- dialing ----

// dialTimeout is per line: a line that cannot connect in this time is skipped for the next one.
const dialTimeout = 5 * time.Second

type dialer struct {
	e *Engine
}

// dialTCP connects to the destination through the plan's lines. The first line starts at once; if it has not
// connected within lineHeadStart, the next one starts too, and so on - the first to connect wins, the rest are
// cancelled. A line that fails is passed over for a short while, so the next connections do not wait for it.
const lineHeadStart = 1200 * time.Millisecond

func (d *dialer) dialTCP(ctx context.Context, p *plan, m *Metadata) (net.Conn, *Line, error) {
	if len(p.lines) == 0 {
		return nil, nil, errors.New("no line to use")
	}
	type result struct {
		c   net.Conn
		l   *Line
		err error
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan result, len(p.lines))
	started, pending := 0, 0
	start := func() {
		l := p.lines[started]
		started++
		pending++
		go func() {
			c, err := d.dialLine(ctx, l, "tcp", m)
			results <- result{c, l, err}
		}()
	}
	start()
	timer := time.NewTimer(lineHeadStart)
	defer timer.Stop()
	var lastErr error
	for pending > 0 {
		select {
		case r := <-results:
			pending--
			if r.err == nil {
				r.l.markOK(failKey(m))
				if r.l != p.lines[0] {
					d.e.log.Infof("[TCP] %s: %s did not connect in time, used %s instead", m.RemoteAddress(), p.lines[0].name, r.l.name)
					// the lines that started earlier failed or are still trying while this one connected
					for _, l := range p.lines {
						if l == r.l {
							break
						}
						l.markFailed(failKey(m))
					}
				}
				cancel()
				// close any later winner
				go func(n int) {
					for i := 0; i < n; i++ {
						if x := <-results; x.c != nil {
							x.c.Close()
						}
					}
				}(pending)
				return r.c, r.l, nil
			}
			lastErr = r.err
			d.e.log.Debugf("[TCP] %s via %s: %v", m.RemoteAddress(), r.l.name, r.err)
			if isDestinationError(r.err) {
				// the website itself said no (the line works): another line would hear the same answer
				r.l.markOK(failKey(m))
				cancel()
				go func(n int) {
					for i := 0; i < n; i++ {
						if x := <-results; x.c != nil {
							x.c.Close()
						}
					}
				}(pending)
				return nil, nil, r.err
			}
			if started < len(p.lines) {
				start()
				timer.Reset(lineHeadStart)
			}
		case <-timer.C:
			if started < len(p.lines) {
				start()
				timer.Reset(lineHeadStart)
			}
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no line could connect")
	}
	return nil, nil, lastErr
}

// isDestinationError: the far end answered "no" (refused / reset), so the line itself works.
func isDestinationError(err error) bool {
	s := err.Error()
	return strings.Contains(s, "refused") || strings.Contains(s, "reset by peer")
}

func (d *dialer) dialLine(ctx context.Context, l *Line, network string, m *Metadata) (net.Conn, error) {
	addrs, err := d.addressesFor(ctx, l, m)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for _, a := range addrs {
		iface := l.iface
		if iface == "" {
			iface = d.e.outInterface(a)
		}
		nd := &net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}
		if err := bindDialer(nd, iface, a); err != nil {
			return nil, err
		}
		c, err := nd.DialContext(ctx, network, netip.AddrPortFrom(a, m.DstPort).String())
		if err == nil {
			return c, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("%s has no address", m.ruleHost())
	}
	return nil, lastErr
}

// addressesFor finds the addresses to connect to. A known address is used as it is; a name is looked up. IPv4
// comes first unless the engine runs with IPv6.
func (d *dialer) addressesFor(ctx context.Context, l *Line, m *Metadata) ([]netip.Addr, error) {
	host := m.Host
	if host == "" {
		if !m.DstIP.IsValid() {
			return nil, errors.New("no destination")
		}
		h, ok := d.e.fakeHost(m.DstIP)
		if !ok {
			return []netip.Addr{m.DstIP.Unmap()}, nil
		}
		host = h
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{a.Unmap()}, nil
	}
	return d.e.lookup(ctx, host, l)
}

// dialUDP opens a UDP socket on the first line of the plan that can send.
func (d *dialer) listenUDP(p *plan) (*net.UDPConn, *Line, error) {
	var lastErr error
	for _, l := range p.lines {
		if !l.udp {
			continue
		}
		iface := l.iface
		if iface == "" {
			iface = d.e.outInterface(netip.Addr{})
		}
		c, err := listenUDPOn(iface)
		if err == nil {
			sizeUDPBuffers(c)
			return c, l, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no line carries UDP")
	}
	return nil, nil, lastErr
}

// secondLevel are the labels that sit under a country's domain as a public suffix: co.uk, com.pk, gov.pk, ac.jp...
var secondLevel = map[string]bool{"com": true, "co": true, "org": true, "net": true, "gov": true, "edu": true,
	"ac": true, "or": true, "ne": true, "go": true, "gob": true, "mil": true, "nic": true, "ltd": true, "plc": true,
	"web": true, "biz": true, "info": true, "nom": true, "sch": true}

// siteOf gives the site a host name belongs to (its registrable domain), so that all of a site's names stay on one
// line: www.hbl.com and secure.hbl.com are both "hbl.com", online.bank.com.pk is "bank.com.pk". A short site name
// (hbl, ubl, x, bbc) under .com is a site of its own, not a suffix like the "co" of co.uk: that mistake split the
// names of such sites over two lines, which signs people out of banks.
func siteOf(host string) string {
	parts := strings.Split(strings.Trim(strings.ToLower(host), "."), ".")
	if len(parts) <= 2 {
		return strings.Join(parts, ".")
	}
	n := 2
	if tld, sld := parts[len(parts)-1], parts[len(parts)-2]; len(tld) == 2 && secondLevel[sld] {
		n = 3
	}
	return strings.Join(parts[len(parts)-n:], ".")
}

// rendezvous orders the members for a key by highest random weight: each member gets a score from the key and its
// own name, best first. When a line leaves or comes back only the sites whose best member it was move; with
// "hash % members" nearly every site moved to another line at once, signing people out of many sites together.
func rendezvous(key uint64, members []string) []string {
	type scored struct {
		name  string
		score uint64
	}
	sc := make([]scored, len(members))
	for i, mn := range members {
		h := fnv.New64a()
		var b [8]byte
		for j := range b {
			b[j] = byte(key >> (8 * j))
		}
		h.Write(b[:])
		h.Write([]byte(mn))
		sc[i] = scored{mn, mix64(h.Sum64())}
	}
	sort.SliceStable(sc, func(a, b int) bool { return sc[a].score > sc[b].score })
	out := make([]string, len(sc))
	for i, x := range sc {
		out[i] = x.name
	}
	return out
}

// mix64 spreads the bits of an FNV hash (whose last bytes decide too little on their own)
func mix64(x uint64) uint64 {
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	x *= 0xc4ceb3f99e10b97f
	x ^= x >> 33
	return x
}
