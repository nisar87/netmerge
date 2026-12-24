package main

import "testing"

func share(n int, mbps float64) *dstShare { return &dstShare{n: n, down: mbps * 1e6 / 8} }

func TestSlowLineInASplitDownloadIsDragging(t *testing.T) {
	// seen on a real PC: 5 connections on LAN at 4-6 Mbps each, 3 on Wi-Fi at 0.2 each, same server
	noteDragging(map[string]map[string]*dstShare{"software.download.prss.microsoft.com": {
		"Ethernet": share(5, 23), "Wi-Fi": share(3, 0.6)}})
	if !isDragging("Wi-Fi") || isDragging("Ethernet") {
		t.Fatal("Wi-Fi should drag, LAN should not")
	}
}

func TestBrowsingOnOneLineIsNotDragging(t *testing.T) {
	// a big download on LAN and only web pages on Wi-Fi: different servers, nothing to compare
	noteDragging(map[string]map[string]*dstShare{
		"cdn.example.com": {"Ethernet": share(1, 50)},
		"www.example.org": {"Wi-Fi": share(4, 0.3)}})
	if isDragging("Wi-Fi") {
		t.Fatal("Wi-Fi only carried web pages")
	}
	// a slow server split over both lines: both are slow, so neither drags
	noteDragging(map[string]map[string]*dstShare{"slow.example.net": {"Ethernet": share(4, 2), "Wi-Fi": share(4, 1.5)}})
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
