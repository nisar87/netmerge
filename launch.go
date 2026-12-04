package main

import "time"

// launchTries is how many times merging on launch is tried while a connection is there but starting fails
// (at Windows start-up the adapters may not be ready yet).
const launchTries = 30

// startOnLaunch starts merging when NetMerge opens with "merge on launch" on. While no connection is there at
// all, it waits for one without counting tries, so a connection made minutes later (Wi-Fi joined after signing
// in, a phone plugged in) still starts merging; it stops waiting once the user uses the power switch.
func startOnLaunch(running, haveLink, stopped func() bool, start func() error, wait func(time.Duration)) {
	tries, waiting := 0, false
	for !stopped() {
		if running() {
			return
		}
		if waiting {
			if !haveLink() {
				wait(5 * time.Second)
				continue
			}
			logf("start on launch: a connection appeared, starting merging")
			waiting = false
		}
		err := start()
		if err == nil {
			return
		}
		if !haveLink() {
			logf("start on launch: no internet connection yet; merging starts when one appears")
			waiting = true
			wait(5 * time.Second)
			continue
		}
		tries++
		logf("start on launch failed (try %d): %v", tries, err)
		if tries >= launchTries {
			return
		}
		wait(5 * time.Second)
	}
}
