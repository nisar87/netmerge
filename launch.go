package main

import "time"

// launchTries is how many times merging on launch is tried while a connection is there but starting fails
// (at Windows start-up the adapters may not be ready yet).
const launchTries = 30

// startOnLaunch starts merging when NetMerge opens with "merge on launch" on. While no connection is there at
// all, it waits for one without counting tries, so a connection made minutes later (Wi-Fi joined after signing
// in, a phone plugged in) still starts merging; it stops waiting once the user uses the power switch.
func startOnLaunch(running, haveLink, stopped func() bool, start func() error, wait func(time.Duration)) {
	keepStarting("start on launch", launchTries, running, haveLink, stopped, start, wait)
}

// keepStarting tries to start merging until it runs, stopped says so, or it failed maxTries times with a
// connection there. what names the reason in the log.
func keepStarting(what string, maxTries int, running, haveLink, stopped func() bool, start func() error, wait func(time.Duration)) {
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
			logf("%s: a connection appeared, starting merging", what)
			waiting = false
		}
		err := start()
		if err == nil {
			return
		}
		if !haveLink() {
			logf("%s: no internet connection yet; merging starts when one appears", what)
			waiting = true
			wait(5 * time.Second)
			continue
		}
		tries++
		logf("%s failed (try %d): %v", what, tries, err)
		if tries >= maxTries {
			return
		}
		wait(5 * time.Second)
	}
}

// restartTries is how many more times merging is tried after NetMerge restarted the engine on its own and that failed
// although a connection is there.
const restartTries = 3

// startAgain is startWhenBack; a variable so tests can swap it.
var startAgain func(e *Engine, stops int)

func init() { startAgain = (*Engine).startWhenBack }

// startWhenBack finishes a restart of the engine that NetMerge did on its own (it did not take new settings, or it
// died) and that failed. The user never turned merging off, so it must come back by itself: most often the restart
// failed only because the last connection had just gone away for a moment (a Wi-Fi reconnecting). stops is the count
// of stops when the restart began; any later stop (the power switch, quitting) ends the wait.
func (e *Engine) startWhenBack(stops int) {
	note("info", "Merging was interrupted. NetMerge starts it again as soon as a connection is there.")
	go safely("start again", func() {
		time.Sleep(5 * time.Second)
		keepStarting("starting again", restartTries,
			func() bool { r, _, _, _ := e.Status(); return r },
			func() bool { return len(activeLinks(getSettings())) > 0 },
			func() bool { return e.stopCount() != stops },
			e.Start,
			time.Sleep,
		)
	})
}
