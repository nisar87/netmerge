//go:build windows

package main

import "fmt"

// readDriver asks Windows for the adapter's driver: "provider|version|date" (empty when it cannot tell).
func readDriver(index int) string {
	out, err := powershell(fmt.Sprintf(`$a = Get-NetAdapter -InterfaceIndex %d -ErrorAction Stop; "$($a.DriverProvider)|$($a.DriverVersionString)|$($a.DriverDate)"`, index))
	if err != nil {
		return ""
	}
	return string(out)
}
