package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"time"

	nmengine "netmerge/engine"
)

const uiPort = 9196

func main() {
	raised := raisePriority() // before the engine branch: the engine carries all the traffic
	// "NetMerge.exe -engine -d <folder>": run as NetMerge's own network engine (started by NetMerge itself)
	if len(os.Args) > 1 && os.Args[1] == "-engine" {
		nmengine.Version = appVersion
		os.Exit(nmengine.Run(os.Args[2:], os.Stdout))
	}
	background := flag.Bool("background", false, "start without opening the window")
	autotest := flag.Bool("autotest", false, "run the speed test automatically after start")
	dev := flag.String("root", "", "root folder (development)")
	virt := flag.Bool("allow-virtual", false, "treat virtual adapters (Hyper-V, VMware) as real connections; for testing in a virtual machine")
	flag.Parse()
	if *virt {
		allowVirtual = true
	}

	exe, _ := os.Executable()
	rootDir = filepath.Dir(exe)
	if *dev != "" {
		rootDir = *dev
	}
	// a hard crash of the Go runtime writes its report here (the window has no console to show it)
	os.MkdirAll(filepath.Join(rootDir, "data"), 0o755)
	crashLog := filepath.Join(rootDir, "data", "go-crash.log")
	if st, err := os.Stat(crashLog); err == nil && st.Size() > 1<<20 { // one line per start adds up over the years
		_ = os.Rename(crashLog, crashLog+".old")
	}
	if cf, err := os.OpenFile(crashLog, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(cf, "--- start %s ---\n", time.Now().Format("2006-01-02 15:04:05"))
		debug.SetCrashOutput(cf, debug.CrashOptions{})
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/", uiPort)

	// Second launch: just show the window of the running instance.
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", uiPort))
	if err != nil {
		// a short timeout: a program that holds the port but never answers must not leave this launch hanging
		if c, err := (&http.Client{Timeout: 3 * time.Second}).Get(url + "api/ping"); err == nil {
			c.Body.Close()
			if !*background {
				openWindow(url)
			}
			return
		}
		messageBox("NetMerge", fmt.Sprintf("Port %d is used by another program.", uiPort))
		return
	}

	if !isAdmin() {
		ln.Close()
		if relaunchAsAdmin() {
			return
		}
		messageBox("NetMerge", "NetMerge needs administrator rights to merge connections.\nPlease click Yes on the prompt.")
		return
	}

	initLog()
	logf("NetMerge starting (folder %s)", rootDir)
	logStartFacts(*background)
	if raised != "" {
		logf("started with low priority (%s); raised to normal", raised)
	}
	checkLastRun()
	go countsLoop()
	loadSettings()
	reportIntro()
	syncLinks(getAdapters(true))
	if _, err := os.Stat(filepath.Join(rootDir, "data", ".shortcut")); err != nil {
		createShortcut()
		_ = os.WriteFile(filepath.Join(rootDir, "data", ".shortcut"), []byte("1"), 0o644)
	}

	engine.Adopt()
	// the Windows VPN test (3.23.0–3.23.5) was removed: take its helper, VPN entry and certificate off this PC,
	// before merging starts (its VPN would clash with NetMerge's own adapter)
	removeVPNTestLeftovers()
	resume, afterUpdate := takeResumeState(time.Now())
	if afterUpdate {
		how := "after an update"
		if resume.Auto {
			how = "after an update it installed by itself"
			note("info", "NetMerge updated itself to %s", appVersion)
		}
		logf("started %s from %s; merging was %s before it", how, resume.From, map[bool]string{true: "on", false: "off"}[resume.Merging])
	}
	if running, _, _, _ := engine.Status(); !running && mergeAtStart(getSettings().MergeOnLaunch, resume, afterUpdate) {
		// at Windows start-up the adapters may not be ready yet, or no connection may be made for a while
		go safely("auto start", func() {
			startOnLaunch(
				func() bool { r, _, _, _ := engine.Status(); return r },
				func() bool { return len(activeLinks(getSettings())) > 0 },
				manualPower.Load,
				engine.Start,
				time.Sleep,
			)
		})
	} else if running {
		go engine.Apply()
	}
	go keepRunning("stats", statsLoop)
	go keepRunning("filters", blockUpdater)
	go keepRunning("health", healthLoop)
	go keepRunning("dispatch", dispatchLoop)
	go keepRunning("usage", usageSaver)
	if *autotest {
		go func() {
			for i := 0; i < 40; i++ {
				if r, _, _, _ := engine.Status(); r {
					break
				}
				time.Sleep(time.Second)
			}
			time.Sleep(4 * time.Second)
			logf("auto speed test started")
			runSpeedTest()
		}()
	}

	go safely("tray", func() { runTray(url) })
	if v := os.Getenv("NETMERGE_UPDATE_API"); v != "" {
		updateAPI = v
	}
	if v := os.Getenv("NETMERGE_UPDATE_WEB"); v != "" {
		updateWeb = v
	}
	go keepRunning("updates", updateLoop)
	go keepRunning("auto-update", autoInstallLoop)
	go keepRunning("providers", providerLoop)
	go keepRunning("history", historyLoop)
	go keepRunning("events", eventsLoop)
	go keepRunning("dns guard", dnsGuardLoop)
	go keepRunning("preset schedule", presetScheduleLoop)
	go keepRunning("diagnostics reports", reportLoop)
	go safely("old engine cleanup", removeOldEngine)

	srv := &http.Server{Handler: routes(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			logErr("serve the window", err)
		}
	}()
	if !*background {
		openWindow(url)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	select {
	case <-quitCh:
	case <-sig:
	}
	logf("NetMerge quitting")
	trayRemove()
	saveAndStop()
	removeRunMarker()
	_ = srv.Close()
}
