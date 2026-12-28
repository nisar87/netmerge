package engine

import (
	"net"
	"net/netip"
	"testing"
	"time"
)

// Closing a UDP flow through the API (what NetMerge does after an app's rule changes) forgets it, so the next
// packet goes through the rules again; the open-connection list no longer shows it.
func TestClosingAUDPFlowForgetsIt(t *testing.T) {
	e := &Engine{tracker: newTracker(), stopped: make(chan struct{})}
	defer close(e.stopped)
	u := newUDPTable(e)
	remote := netip.MustParseAddrPort("198.51.100.7:3478")
	sess := &udpSession{key: "s", flows: map[netip.AddrPort]*udpFlow{}}
	f := &udpFlow{key: "10.0.0.2:5000>198.51.100.7:3478", sess: sess, remote: remote}
	u.mu.Lock()
	u.flows[f.key] = f
	u.mu.Unlock()
	sess.flows[remote] = f
	m := &Metadata{Network: "udp", Process: "ms-teams.exe", Host: "teams.example"}
	f.tr = e.tracker.add(m, []string{"LINK2"}, nil, udpForget{u, f})
	if n := len(e.tracker.snapshot()["connections"].([]map[string]any)); n != 1 {
		t.Fatalf("listed before closing: %d", n)
	}
	if !e.tracker.closeID(f.tr.id) {
		t.Fatal("closeID did not find the flow")
	}
	u.mu.Lock()
	_, still := u.flows[f.key]
	u.mu.Unlock()
	if still || sess.flows[remote] != nil {
		t.Fatal("the flow is still remembered after closing")
	}
	if n := len(e.tracker.snapshot()["connections"].([]map[string]any)); n != 0 {
		t.Fatalf("still listed after closing: %d", n)
	}
}

// A flow whose line can no longer send (its adapter went away or lost its network) is forgotten after a few failed
// sends, so an app that keeps retrying (a VPN that is "connecting") is routed again instead of failing forever.
func TestAFlowThatCannotSendIsForgotten(t *testing.T) {
	e := &Engine{tracker: newTracker(), stopped: make(chan struct{})}
	defer close(e.stopped)
	u := newUDPTable(e)
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	conn.Close() // every send now fails, as on a line that is gone
	remote := netip.MustParseAddrPort("198.51.100.7:4500")
	sess := &udpSession{key: "s", conn: conn, flows: map[netip.AddrPort]*udpFlow{}}
	u.mu.Lock()
	u.sessions[sess.key] = sess
	u.mu.Unlock()
	f := &udpFlow{key: "10.0.0.2:4500>198.51.100.7:4500", sess: sess, remote: remote}
	u.mu.Lock()
	u.flows[f.key] = f
	u.mu.Unlock()
	sess.flows[remote] = f
	f.tr = e.tracker.add(&Metadata{Network: "udp", Process: "vpnclient.exe"}, []string{"LINK2"}, nil, udpForget{u, f})
	for i := 0; i < 2; i++ {
		u.write(f, []byte("hello"))
	}
	u.mu.Lock()
	_, kept := u.flows[f.key]
	u.mu.Unlock()
	if !kept {
		t.Fatal("two failures should not be enough to give up on the line")
	}
	u.write(f, []byte("hello"))
	u.mu.Lock()
	_, still := u.flows[f.key]
	u.mu.Unlock()
	if still || sess.flows[remote] != nil {
		t.Fatal("the flow is still remembered after its line stopped sending")
	}
	u.mu.Lock()
	_, sessKept := u.sessions[sess.key]
	u.mu.Unlock()
	if sessKept {
		t.Fatal("the socket that cannot send is still used for new flows")
	}
	if n := len(e.tracker.snapshot()["connections"].([]map[string]any)); n != 0 {
		t.Fatalf("still listed: %d", n)
	}
}

// A call whose line lost its internet keeps sending (that does not fail) but gets no replies: after 10 s without
// any the flow is forgotten, so the call's next packet is routed again to a line that works.
func TestAFlowWhoseRepliesStoppedIsForgotten(t *testing.T) {
	e := &Engine{tracker: newTracker(), stopped: make(chan struct{})}
	defer close(e.stopped)
	u := newUDPTable(e)
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	sink, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer sink.Close()
	remote := netip.MustParseAddrPort(sink.LocalAddr().String())
	sess := &udpSession{key: "s", conn: conn, flows: map[netip.AddrPort]*udpFlow{}}
	f := &udpFlow{key: "10.0.0.2:5000>call", sess: sess, remote: remote}
	u.mu.Lock()
	u.flows[f.key] = f
	u.mu.Unlock()
	sess.flows[remote] = f
	keep := func() bool { u.mu.Lock(); defer u.mu.Unlock(); return u.flows[f.key] == f }

	u.write(f, []byte("hello")) // no reply ever yet: a flow that never answered is not judged
	if !keep() {
		t.Fatal("a new flow was forgotten")
	}
	f.lastIn.Store(time.Now().Add(-3 * time.Second).UnixNano()) // replies 3 s ago: fine
	u.write(f, []byte("x"))
	if !keep() {
		t.Fatal("forgotten after 3 s of quiet")
	}
	// 11 s without a reply on a line that works: a relay's keep-alive answers come every 20 s or so, a muted person
	// sends almost nothing; the flow stays (in 3.23.32-3.23.38 it was routed again every 20 s for a whole call)
	sess.line = &Line{name: "LINK1", iface: "Ethernet"}
	e.cfg = &Config{}
	f.lastIn.Store(time.Now().Add(-11 * time.Second).UnixNano())
	u.write(f, []byte("x"))
	if !keep() {
		t.Fatal("a quiet reply side on a working line is normal")
	}
	// the same on a line NetMerge found without internet: routed again
	e.cfg = &Config{Tun: TunConfig{DeadInterfaces: []string{"Ethernet"}}}
	u.write(f, []byte("x"))
	if keep() {
		t.Fatal("a flow with no replies for 11 s on a dead line must be routed again")
	}
	// on a line not (yet) found dead, after a minute without any reply
	e.cfg = &Config{}
	u.mu.Lock()
	u.flows[f.key] = f
	u.mu.Unlock()
	f.lastIn.Store(time.Now().Add(-61 * time.Second).UnixNano())
	u.write(f, []byte("x"))
	if keep() {
		t.Fatal("a minute without any reply: routed again")
	}
}
