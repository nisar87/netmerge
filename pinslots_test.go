package main

import "testing"

func TestOnlyWorkingLineGetsEverySlot(t *testing.T) {
	pubMu.Lock()
	pubSlots = map[string]int{"Ethernet": 6, "Wi-Fi": 2}
	pubMu.Unlock()
	dispSlot[0] = "LINK1"
	pinSlots(activeLink{Link: Link{Name: "Wi-Fi"}, Proxy: "LINK2"})
	if n, ok := dispatchSlotsOf("Wi-Fi"); !ok || n != dispatchSlots {
		t.Fatalf("Wi-Fi slots = %d, %v; want %d", n, ok, dispatchSlots)
	}
	if n, _ := dispatchSlotsOf("Ethernet"); n != 0 {
		t.Fatalf("Ethernet still has %d slots", n)
	}
	if dispSlot[0] != "" {
		t.Fatal("slots must be set again when a second line comes back")
	}
}
