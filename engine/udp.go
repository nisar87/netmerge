package engine

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

// UDP: each sender (an app's socket, a phone) gets one outgoing socket per line, so replies from any server find
// their way back ("full cone", which calls and games need). The line is decided once per destination.

type replyFunc func(p []byte, src netip.AddrPort, host string) error

type udpTable struct {
	e        *Engine
	mu       sync.Mutex
	sessions map[string]*udpSession // client + line
	flows    map[string]*udpFlow    // client + destination
}

type udpSession struct {
	key   string
	conn  *net.UDPConn
	line  *Line
	reply replyFunc
	last  atomic.Int64
	mu    sync.Mutex
	flows map[netip.AddrPort]*udpFlow // by the real remote address
}

type udpFlow struct {
	pending bool     // being opened: packets wait in queue
	queue   [][]byte // at most a few packets while the line is chosen
	key     string
	sess    *udpSession
	remote  netip.AddrPort // where packets go
	orig    netip.AddrPort // the address the sender used (a built-in DNS address, say): replies come "from" it
	host    string         // the name it was asked for, if any (for replies)
	reject  bool
	tr      *tracked
	last    atomic.Int64
	errs    atomic.Int32 // sends that failed in a row (the line's adapter went away or lost its network)
	lastIn  atomic.Int64 // when the last reply arrived (0: none yet)
}

// udpSilent: a flow that had replies and then gets none for this long while the app keeps sending, on a line that
// NetMerge found without internet, has lost its line. udpSilentLong: the same on a line not (yet) found dead.
// line (the line's internet went down: sending still "works", nothing comes back).
const (
	udpSilent     = 10 * time.Second
	udpSilentLong = 60 * time.Second
)

func newUDPTable(e *Engine) *udpTable {
	t := &udpTable{e: e, sessions: map[string]*udpSession{}, flows: map[string]*udpFlow{}}
	go t.janitor()
	return t
}

const udpIdle = 2 * time.Minute

func (t *udpTable) janitor() {
	tk := time.NewTicker(20 * time.Second)
	defer tk.Stop()
	for {
		select {
		case <-t.e.stopped:
			return
		case <-tk.C:
		}
		now := time.Now().UnixNano()
		t.mu.Lock()
		for k, f := range t.flows {
			idle := udpIdle
			if f.remote.Port() == 53 {
				idle = 20 * time.Second
			}
			if now-f.last.Load() > int64(idle) {
				delete(t.flows, k)
				if f.tr != nil {
					t.e.tracker.remove(f.tr)
				}
				if f.sess != nil {
					f.sess.mu.Lock()
					delete(f.sess.flows, f.remote)
					f.sess.mu.Unlock()
				}
			}
		}
		for k, s := range t.sessions {
			if now-s.last.Load() > int64(udpIdle) {
				delete(t.sessions, k)
				s.conn.Close()
			}
		}
		t.mu.Unlock()
	}
}

func (t *udpTable) closeAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range t.sessions {
		s.conn.Close()
	}
	t.sessions = map[string]*udpSession{}
	t.flows = map[string]*udpFlow{}
}

// send passes one packet from client towards m's destination. It never waits: the first packet of a new
// destination starts the decision in the background, and the next few packets wait in a short queue.
func (t *udpTable) send(m *Metadata, payload []byte, client string, reply replyFunc) {
	m.Network = "udp"
	fkey := client + ">" + m.RemoteAddress()
	t.mu.Lock()
	f := t.flows[fkey]
	if f == nil {
		f = &udpFlow{key: fkey, pending: true, queue: [][]byte{append([]byte(nil), payload...)}}
		f.last.Store(time.Now().UnixNano())
		t.flows[fkey] = f
		t.mu.Unlock()
		mc := *m
		go t.openFlow(f, &mc, client, reply)
		return
	}
	if f.pending {
		if len(f.queue) < 32 {
			f.queue = append(f.queue, append([]byte(nil), payload...))
		}
		t.mu.Unlock()
		return
	}
	t.mu.Unlock()
	t.write(f, payload)
}

func (t *udpTable) write(f *udpFlow, payload []byte) {
	now := time.Now().UnixNano()
	f.last.Store(now)
	if f.reject || f.sess == nil {
		return
	}
	f.sess.last.Store(now)
	n, err := f.sess.conn.WriteToUDPAddrPort(payload, f.remote)
	if err != nil {
		// the line cannot send any more: after a few failures forget the flow, so the app's next packet is routed
		// again (to a line that works) instead of failing on this one for as long as the app keeps trying
		if f.errs.Add(1) == 3 {
			udpForget{t, f}.Close()
			t.dropSession(f.sess) // its socket may be tied to an adapter that is gone: the next flow opens a new one
		}
		return
	}
	f.errs.Store(0)
	if f.tr != nil {
		t.e.tracker.addUp(f.tr, int64(n))
	}
	if in := f.lastIn.Load(); in > 0 && now-in > int64(udpSilent) && (now-in > int64(udpSilentLong) || t.lineDead(f.sess)) {
		// A call or game on a line whose internet went down stayed there for as long as the app kept sending:
		// sending to a dead line does not fail. Forget the flow, so the app's next packet is routed again (to a
		// line that works); the call app sees the new address and carries on there.
		f.lastIn.Store(0)
		udpForget{t, f}.Close()
	}
}

// finish ends the "pending" state: on success the queued packets are sent, on failure the flow is forgotten so
// a later packet tries again.
func (t *udpTable) finish(f *udpFlow, ok bool) {
	t.mu.Lock()
	q := f.queue
	f.queue, f.pending = nil, false
	if !ok {
		delete(t.flows, f.key)
	}
	t.mu.Unlock()
	if ok {
		for _, p := range q {
			t.write(f, p)
		}
	}
}

func (t *udpTable) openFlow(f *udpFlow, m *Metadata, client string, reply replyFunc) {
	e := t.e
	var payload []byte
	if len(f.queue) > 0 {
		payload = f.queue[0]
	}
	// learn the name: from the built-in DNS, or from a QUIC packet
	if m.Host == "" {
		if h, ok := e.fakeHost(m.DstIP); ok {
			m.Host = h
		} else {
			e.mu.RLock()
			sp := e.sniff
			e.mu.RUnlock()
			if sp.enable && sp.quic.has(m.DstPort) {
				if h := sniffQUIC(payload); h != "" {
					m.SniffHost = h
				}
			}
		}
	}
	t0 := time.Now()
	rule, p, err := e.decide(m)
	t1 := time.Now()
	f.host = m.Host
	if err != nil {
		e.log.Warnf("[UDP] %s --> %s: %v", srcText(m), m.RemoteAddress(), err)
		t.finish(f, false)
		return
	}
	if p.reject {
		e.log.Infof("[UDP] %s --> %s match %s using REJECT", srcText(m), m.RemoteAddress(), rule.Describe())
		f.reject = true
		t.finish(f, true)
		return
	}
	// the address to send to
	var remote netip.AddrPort
	if m.Host != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		var first *Line
		if len(p.lines) > 0 {
			first = p.lines[0]
		}
		as, err := e.lookup(ctx, m.Host, first)
		cancel()
		if err != nil || len(as) == 0 {
			e.log.Warnf("[UDP] dial %s (match %s/%s) %s --> %s error: cannot find the address", usingText(p, nil), rule.Name(), rule.Payload(), srcText(m), m.RemoteAddress())
			t.finish(f, false)
			return
		}
		remote = netip.AddrPortFrom(as[0], m.DstPort)
	} else {
		remote = netip.AddrPortFrom(m.DstIP.Unmap(), m.DstPort)
	}
	f.remote = remote
	if m.DstIP.IsValid() {
		f.orig = netip.AddrPortFrom(m.DstIP.Unmap(), m.DstPort)
	}
	// one socket per client and line
	var sess *udpSession
	var used *Line
	for _, l := range p.lines {
		if !l.udp {
			continue
		}
		iface := l.iface
		if iface == "" {
			iface = e.outInterface(remote.Addr())
		}
		skey := client + "|" + l.Base() + "|" + iface // DIRECT can change line while the default line is down
		t.mu.Lock()
		sess = t.sessions[skey]
		t.mu.Unlock()
		if sess != nil {
			used = l
			break
		}
		c, err := listenUDPOn(iface)
		if err == nil {
			sizeUDPBuffers(c)
		}
		if err != nil {
			e.log.Warnf("[UDP] %s: %v", l.name, err)
			continue
		}
		sess = &udpSession{key: skey, conn: c, line: l, reply: reply, flows: map[netip.AddrPort]*udpFlow{}}
		sess.last.Store(time.Now().UnixNano())
		t.mu.Lock()
		t.sessions[skey] = sess
		t.mu.Unlock()
		go t.readLoop(sess)
		used = l
		break
	}
	if sess == nil {
		e.log.Warnf("[UDP] dial %s (match %s/%s) %s --> %s error: no line carries UDP", usingText(p, nil), rule.Name(), rule.Payload(), srcText(m), m.RemoteAddress())
		t.finish(f, false)
		return
	}
	f.sess = sess
	e.log.Infof("[UDP] %s --> %s match %s using %s", srcText(m), m.RemoteAddress(), rule.Describe(), usingText(p, used))
	f.tr = e.tracker.add(m, append([]string{used.Base()}, p.chain...), rule, udpForget{t, f})
	sess.mu.Lock()
	sess.flows[remote] = f
	sess.mu.Unlock()
	t.finish(f, true)
	if traceOn {
		e.log.Infof("[TRACE] udp %s decide+program=%dus socket=%dus", m.RemoteAddress(), t1.Sub(t0).Microseconds(), time.Since(t1).Microseconds())
	}
}

func (t *udpTable) readLoop(s *udpSession) {
	buf := make([]byte, 65535)
	for {
		n, from, err := s.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		from = netip.AddrPortFrom(from.Addr().Unmap(), from.Port())
		s.last.Store(time.Now().UnixNano())
		s.mu.Lock()
		f := s.flows[from]
		s.mu.Unlock()
		host, src := "", from
		if f != nil {
			f.last.Store(time.Now().UnixNano())
			f.lastIn.Store(time.Now().UnixNano())
			host = f.host
			if f.orig.IsValid() {
				src = f.orig
			}
			if f.tr != nil {
				t.e.tracker.addDown(f.tr, int64(n))
			}
		}
		_ = s.reply(buf[:n], src, host)
	}
}

// udpRecvBuf: a line's UDP socket for an app holds this much that has arrived and not yet been passed on. Windows
// gives a socket about 64 KB, a call's video (someone sharing a screen) arrives in bursts of hundreds of packets
// within a few milliseconds, and what does not fit is dropped: the shared screen froze and Teams reported a poor
// network while audio, small and steady, was fine.
const (
	udpRecvBuf = 4 << 20
	udpSendBuf = 1 << 20
)

func sizeUDPBuffers(c *net.UDPConn) {
	_ = c.SetReadBuffer(udpRecvBuf)
	_ = c.SetWriteBuffer(udpSendBuf)
}

// udpForget is a UDP flow's "close": there is no connection to break, so the flow is forgotten instead. The app's
// next packet to that address goes through the rules again and may leave on another line (for example after its
// app rule changed). Replies that still arrive on the old line are passed on as before, so nothing is lost while the
// other side catches up; call clients see their packets come from a new address and re-establish the call there.
type udpForget struct {
	t *udpTable
	f *udpFlow
}

func (u udpForget) Close() error {
	t, f := u.t, u.f
	t.mu.Lock()
	if t.flows[f.key] == f {
		delete(t.flows, f.key)
	}
	t.mu.Unlock()
	if f.sess != nil {
		f.sess.mu.Lock()
		if f.sess.flows[f.remote] == f {
			delete(f.sess.flows, f.remote)
		}
		f.sess.mu.Unlock()
	}
	if f.tr != nil {
		t.e.tracker.remove(f.tr)
	}
	return nil
}

// lineDead: NetMerge found the session's line without internet (tun.dead-interfaces). A quiet reply side alone is
// normal: a call's relay answers its keep-alives every 20 s or so, and a muted person sends almost nothing. In
// 3.23.32-3.23.38 such a flow was forgotten after 10 s and routed again, every 20 s for a whole Teams call.
func (t *udpTable) lineDead(s *udpSession) bool {
	c := t.e.config()
	if s == nil || s.line == nil || c == nil || len(c.Tun.DeadInterfaces) == 0 {
		return false
	}
	iface := s.line.iface
	if iface == "" {
		iface = t.e.defaultInterface()
	}
	for _, d := range c.Tun.DeadInterfaces {
		if d == iface {
			return true
		}
	}
	return false
}

// dropSession closes a line's socket for one client, so the next packet opens a fresh one. Used when sends on it
// keep failing (the adapter was unplugged and plugged in again, which gives it a new interface number).
func (t *udpTable) dropSession(s *udpSession) {
	if s == nil {
		return
	}
	t.mu.Lock()
	if t.sessions[s.key] == s {
		delete(t.sessions, s.key)
	}
	t.mu.Unlock()
	s.conn.Close()
}
