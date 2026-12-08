//go:build windows

package main

import (
	"strings"
	"testing"
)

// the diagnostics report names Windows and the PC; on a real Windows machine both must be read
func TestSysFacts(t *testing.T) {
	f := readSysFacts()
	if !strings.Contains(f["os"], "Windows") || f["build"] == "" || f["memory"] == "" {
		t.Fatalf("facts: %v", f)
	}
	t.Logf("%v", f)
	if b := bootTime(); b.IsZero() {
		t.Fatal("no boot time")
	}
}

// PowerShell's answers must come back as UTF-8 whatever the PC's console code page is (names were garbled on a
// Russian Windows)
func TestPowerShellOutputUTF8(t *testing.T) {
	out, err := powershell(`Write-Output ([string][char]0x0411 + [char]0x00e9 + [char]0x4e2d)`)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "Бé中" {
		t.Fatalf("got %q (% x)", got, out)
	}
}
