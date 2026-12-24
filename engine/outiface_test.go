package engine

import (
	"net/netip"
	"testing"
)

func TestTrafficByTheDefaultLineUsesAWorkingLineWhileItIsDown(t *testing.T) {
	c := &Config{Proxies: []ProxyConfig{{Name: "LINK1", InterfaceName: "Ethernet"}, {Name: "LINK2", InterfaceName: "Wi-Fi"}}}
	if got := workingInterface("Ethernet", c); got != "Ethernet" {
		t.Fatalf("nothing down: %s", got)
	}
	c.Tun.DeadInterfaces = []string{"Ethernet"}
	if got := workingInterface("Ethernet", c); got != "Wi-Fi" {
		t.Fatalf("Ethernet down: %s", got)
	}
	if got := workingInterface("Wi-Fi", c); got != "Wi-Fi" {
		t.Fatalf("default line works: %s", got)
	}
	c.Tun.DeadInterfaces = []string{"Ethernet", "Wi-Fi"}
	if got := workingInterface("Ethernet", c); got != "Ethernet" {
		t.Fatalf("everything down: keep the default, got %s", got)
	}
	for _, a := range []string{"192.168.1.1", "10.0.0.5", "100.100.100.100", "169.254.1.1", "127.0.0.1"} {
		if publicAddr(netip.MustParseAddr(a)) {
			t.Errorf("%s is not on the internet", a)
		}
	}
	if !publicAddr(netip.MustParseAddr("1.1.1.1")) {
		t.Error("1.1.1.1 is on the internet")
	}
}
