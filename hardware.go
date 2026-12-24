package main

import (
	"strings"
	"sync"
)

// Which network hardware a problem comes with: the adapter's model is in the log already, but its driver (maker,
// version, date) decides most Wi-Fi and USB-modem trouble, so it is looked up once per adapter and run, written to the
// log and added to each report's connection summary. Only the driver's maker, version and date: nothing that names a
// person or a network.

var (
	driverMu    sync.Mutex
	driverByKey = map[string]string{} // adapter description -> "Intel 23.40.0.4 (2024-05-03)" ("" while unknown)
	// readDriverFn is swapped by tests
	readDriverFn = readDriver
)

// noteAdapterHardware looks up, in the background, the driver of each adapter not looked up yet this run.
func noteAdapterHardware(adapters []Adapter) {
	for _, a := range adapters {
		if a.Desc == "" {
			continue
		}
		driverMu.Lock()
		_, asked := driverByKey[a.Desc]
		if !asked {
			driverByKey[a.Desc] = ""
		}
		driverMu.Unlock()
		if asked {
			continue
		}
		go func(a Adapter) {
			d := cleanDriver(readDriverFn(a.Index))
			if d == "" {
				return
			}
			driverMu.Lock()
			driverByKey[a.Desc] = d
			driverMu.Unlock()
			logf("connection hardware: %s (%s, %s): driver %s", a.Name, a.Kind, a.Desc, d)
		}(a)
	}
}

// driverOf is the driver noted for an adapter description, or "".
func driverOf(desc string) string {
	driverMu.Lock()
	defer driverMu.Unlock()
	return driverByKey[desc]
}

// cleanDriver turns "provider|version|date" into "provider version (date)", one short line.
func cleanDriver(raw string) string {
	parts := strings.Split(firstLine(raw), "|")
	if len(parts) != 3 {
		return ""
	}
	prov, ver, date := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
	if ver == "" {
		return ""
	}
	out := strings.TrimSpace(prov + " " + ver)
	if date != "" {
		out += " (" + date + ")"
	}
	if len(out) > 120 {
		out = out[:120]
	}
	return out
}
