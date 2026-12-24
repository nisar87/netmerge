package main

import "testing"

func share(n int, mbps float64) *dstShare { return &dstShare{n: n, down: mbps * 1e6 / 8} }

func resetDrag() {
	dragMu.Lock()
	drag, dragHist = map[string]bool{}, map[string]uint8{}
	dragMu.Unlock()
}

// seconds feeds the same picture for n seconds
func seconds(n int, m map[string]map[string]*dstShare) {
	for i := 0; i < n; i++ {
		noteDragging(m)
	}
}

func TestSlowLineInASplitDownloadIsDragging(t *testing.T) {
	resetDrag()
	// seen on a real PC: 5 connections on LAN at 4-6 Mbps each, 3 on Wi-Fi at 0.2 each, same server
	m := map[string]map[string]*dstShare{"software.download.prss.microsoft.com": {
		"Ethernet": share(5, 23), "Wi-Fi": share(3, 0.6)}}
	seconds(4, m)
	if isDragging("Wi-Fi") {
		t.Fatal("4 seconds are not enough")
	}
	seconds(1, m)
	if !isDragging("Wi-Fi") || isDragging("Ethernet") {
		t.Fatal("Wi-Fi should drag after 5 seconds, LAN never")
	}
	// it stops being slow: within a few seconds it is no longer called slow
	seconds(4, map[string]map[string]*dstShare{})
	if isDragging("Wi-Fi") {
		t.Fatal("Wi-Fi still dragging after it stopped")
	}
}

func TestEachLineFastToItsOwnProviderIsNotDragging(t *testing.T) {
	resetDrag()
	// two downloads, each from a server close to a different provider: neither line is slow
	seconds(8, map[string]map[string]*dstShare{
		"cache.isp-a.example": {"Ethernet": share(3, 24), "Wi-Fi": share(3, 1)},
		"cache.isp-b.example": {"Ethernet": share(3, 1), "Wi-Fi": share(3, 24)}})
	if isDragging("Wi-Fi") || isDragging("Ethernet") {
		t.Fatal("a line that is the fastest for another server is not slow")
	}
}

func TestBrowsingOnOneLineIsNotDragging(t *testing.T) {
	resetDrag()
	// a big download on LAN and only web pages on Wi-Fi: different servers, nothing to compare
	seconds(8, map[string]map[string]*dstShare{
		"cdn.example.com": {"Ethernet": share(1, 50)},
		"www.example.org": {"Wi-Fi": share(4, 0.3)}})
	if isDragging("Wi-Fi") {
		t.Fatal("Wi-Fi only carried web pages")
	}
	// a slow server split over both lines: both are slow, so neither drags
	seconds(8, map[string]map[string]*dstShare{"slow.example.net": {"Ethernet": share(4, 2), "Wi-Fi": share(4, 1.5)}})
	if isDragging("Wi-Fi") || isDragging("Ethernet") {
		t.Fatal("an evenly slow server is not a slow line")
	}
}

func TestDraggingLineForgetsItsOldSpeedButKeepsASlot(t *testing.T) {
	cap, seen := 28e6/8, true
	var ring [3]float64
	for i := 0; i < 60; i++ {
		ring[i%3] = 0.6e6 / 8
		learn(&ring, i+1, &cap, &seen, true)
		cap *= 0.97 // what dispatchTick does while the line drags
	}
	if cap > 6e6/8 {
		t.Fatalf("after a minute of dragging the old 28 Mbps is still %.1f Mbps", cap*8/1e6)
	}
	// it shows it is fast again: the remembered speed follows at once, even below 8 Mbps
	ring = [3]float64{5e6 / 8, 5e6 / 8, 5e6 / 8}
	learn(&ring, 99, &cap, &seen, true)
	if cap < 4.9e6/8 {
		t.Fatalf("cap %.1f Mbps did not follow the line back up", cap*8/1e6)
	}
}
