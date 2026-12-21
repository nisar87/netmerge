package main

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func resetOutages(t *testing.T) {
	rootDir = t.TempDir()
	os.MkdirAll(rootDir+"/data", 0o755)
	outMu.Lock()
	outList, outLoaded, outSeen, outDirty, outSavedAt = nil, false, map[string]bool{}, false, time.Time{}
	outMu.Unlock()
}

func at(sec int) time.Time { return time.Unix(1_800_000_000+int64(sec), 0) }

func TestOutageStartsAtFirstFailedCheckAndEnds(t *testing.T) {
	resetOutages(t)
	lan := lineNow{name: "Ethernet", label: "LAN", present: true}
	wifi := lineNow{name: "Wi-Fi", label: "Wi-Fi", present: true}
	outageTick(at(0), []lineNow{lan, wifi})
	down := lan
	down.dead, down.deadSince = true, at(5)
	outageTick(at(20), []lineNow{down, wifi})
	b := outageBrief("Ethernet", at(30))
	if b.DownSince != at(5).Unix() {
		t.Fatalf("down since %d, want the first failed check %d", b.DownSince, at(5).Unix())
	}
	outageTick(at(4000), []lineNow{lan, wifi})
	b = outageBrief("Ethernet", at(4000))
	if b.DownSince != 0 || b.LastStart != at(5).Unix() || b.LastEnd != at(4000).Unix() {
		t.Fatalf("brief %+v", b)
	}
	if b.Up7 > 99.4 || b.Up7 < 99.3 { // 3995 s of 7 days
		t.Fatalf("up %.3f%%", b.Up7)
	}
	if bw := outageBrief("Wi-Fi", at(4000)); bw.LastEnd != 0 || bw.Up7 != 100 {
		t.Fatalf("Wi-Fi had no outage: %+v", bw)
	}
}

func TestFlappingIsOneOutageAndOldAdaptersAreNotDown(t *testing.T) {
	resetOutages(t)
	lan := lineNow{name: "Ethernet", label: "LAN", present: true}
	gone := lan
	gone.present = false
	old := lineNow{name: "Ethernet 6", label: "Ethernet 6", present: false} // never plugged in during this run
	wifi := lineNow{name: "Wi-Fi", label: "Wi-Fi", present: true}
	outageTick(at(0), []lineNow{lan, wifi, old})
	outageTick(at(10), []lineNow{gone, wifi, old})
	outageTick(at(14), []lineNow{lan, wifi, old})
	outageTick(at(40), []lineNow{gone, wifi, old}) // back for 26 s only
	outageTick(at(45), []lineNow{lan, wifi, old})
	outMu.Lock()
	list := append([]Outage(nil), outList...)
	outMu.Unlock()
	if len(list) != 1 || list[0].Line != "Ethernet" || list[0].Start != at(10).Unix() || list[0].End != at(45).Unix() {
		t.Fatalf("want one LAN outage 10..45, got %+v", list)
	}
	if list[0].Kinds[0] != "unplugged" {
		t.Fatalf("kind %v", list[0].Kinds)
	}
	outageTick(at(200), []lineNow{gone, wifi, old}) // 155 s later: a new outage
	outMu.Lock()
	n := len(outList)
	outMu.Unlock()
	if n != 2 {
		t.Fatalf("a drop minutes later is a new outage: %d", n)
	}
}

func TestWholeInternetDownIsRecorded(t *testing.T) {
	resetOutages(t)
	lan := lineNow{name: "Ethernet", label: "LAN", present: true}
	wifi := lineNow{name: "Wi-Fi", label: "Wi-Fi", present: true}
	outageTick(at(0), []lineNow{lan, wifi})
	dl, dw := lan, wifi
	dl.dead, dw.dead = true, true
	outageTick(at(10), []lineNow{dl, wifi})
	if outageBrief(allLines, at(10)).DownSince != 0 {
		t.Fatal("Wi-Fi still works: the internet is not down")
	}
	outageTick(at(20), []lineNow{dl, dw})
	if outageBrief(allLines, at(25)).DownSince != at(20).Unix() {
		t.Fatal("every line down: the whole internet is down")
	}
	outageTick(at(90), []lineNow{dl, wifi})
	if b := outageBrief(allLines, at(90)); b.DownSince != 0 || b.LastEnd != at(90).Unix() {
		t.Fatalf("internet back with Wi-Fi: %+v", b)
	}
}

// NetMerge closed while a line was down: the outage ends when NetMerge was last running, marked as such.
func TestOutageOpenAtCloseIsClosedOnNextStart(t *testing.T) {
	resetOutages(t)
	lan := lineNow{name: "Ethernet", label: "LAN", present: true, dead: true, deadSince: at(5)}
	outageTick(at(0), []lineNow{{name: "Ethernet", label: "LAN", present: true}})
	outageTick(at(10), []lineNow{lan})
	outageTick(at(130), []lineNow{lan}) // saved with lastSeen 130
	outMu.Lock()
	outList, outLoaded = nil, false
	outMu.Unlock()
	b, _ := os.ReadFile(outagePath())
	var f outageFile
	json.Unmarshal(b, &f)
	if f.LastSeen != at(130).Unix() || len(f.Outages) != 2 || f.Outages[0].End != 0 { // LAN, and the whole internet (its only line)
		t.Fatalf("file %+v", f)
	}
	br := outageBrief("Ethernet", at(5000))
	if br.DownSince != 0 || br.LastEnd != at(130).Unix() {
		t.Fatalf("after restart: %+v", br)
	}
	outMu.Lock()
	unknown := outList[0].EndUnknown
	outMu.Unlock()
	if !unknown {
		t.Fatal("the end must be marked as unknown")
	}
}

func TestOutagesOlderThan30DaysAreDropped(t *testing.T) {
	resetOutages(t)
	outMu.Lock()
	loadOutagesLocked()
	outList = []Outage{{Line: "Ethernet", Label: "LAN", Start: at(0).Unix(), End: at(60).Unix(), Kinds: []string{"internet"}}}
	saveOutagesLocked(at(31 * 86400))
	n := len(outList)
	outMu.Unlock()
	if n != 0 {
		t.Fatal("kept for 30 days only")
	}
}
