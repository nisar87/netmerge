package engine

import (
	"net/netip"
	"testing"
)

func TestNewConnectionOnAReusedPortGetsANewEntry(t *testing.T) {
	n := newNATTable()
	app := netip.MustParseAddrPort("198.18.0.1:50000")
	dst := netip.MustParseAddrPort("203.0.113.3:443")
	a := n.lookup(app, dst, true)
	if again := n.lookup(app, dst, true); again != a {
		t.Fatal("a repeated SYN of an open connection must keep its entry")
	}
	n.release(a)
	b := n.lookup(app, dst, true)
	if b == a || b.port == a.port || b.open.Load() != 1 {
		t.Fatalf("new connection reused the finished entry: port %d -> %d open=%d", a.port, b.port, b.open.Load())
	}
	if n.byPort(a.port) != a {
		t.Fatal("the finished connection's last packets must still find their entry")
	}
	if n.lookup(app, dst, false) != b {
		t.Fatal("packets after the SYN belong to the new connection")
	}
}
