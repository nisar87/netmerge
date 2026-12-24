package main

import (
	"sync/atomic"
	"testing"
	"time"
)

// Each adapter's driver is looked up once a run, in the background, and kept for the reports.
func TestAdapterDriverLookedUpOnce(t *testing.T) {
	var asked int32
	old := readDriverFn
	readDriverFn = func(index int) string {
		atomic.AddInt32(&asked, 1)
		return "Intel Corporation|23.40.0.4|2024-05-03\r\n"
	}
	driverMu.Lock()
	driverByKey = map[string]string{}
	driverMu.Unlock()
	defer func() { readDriverFn = old }()

	ad := []Adapter{{Name: "Wi-Fi", Kind: "wifi", Desc: "Intel(R) Wi-Fi 6 AX201 160MHz", Index: 7}, {Name: "x", Desc: ""}}
	noteAdapterHardware(ad)
	noteAdapterHardware(ad)
	deadline := time.Now().Add(2 * time.Second)
	for driverOf(ad[0].Desc) == "" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if d := driverOf(ad[0].Desc); d != "Intel Corporation 23.40.0.4 (2024-05-03)" {
		t.Fatalf("driver %q", d)
	}
	if n := atomic.LoadInt32(&asked); n != 1 {
		t.Fatalf("asked %d times, want 1", n)
	}
}

func TestCleanDriver(t *testing.T) {
	for in, want := range map[string]string{
		"Realtek|10.68.815.2023|2023-08-15": "Realtek 10.68.815.2023 (2023-08-15)",
		"||":                                "",
		"something went wrong":              "",
		"Microsoft|10.0.26100.1||":          "",
		"Microsoft|10.0.26100.1|":           "Microsoft 10.0.26100.1",
	} {
		if got := cleanDriver(in); got != want {
			t.Errorf("cleanDriver(%q) = %q, want %q", in, got, want)
		}
	}
}
