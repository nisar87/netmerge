package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

type Adapter struct {
	Name     string `json:"name"`
	Index    int    `json:"index"`
	Desc     string `json:"desc"`
	IP       string `json:"ip"`
	Gateway  string `json:"gateway"`
	Kind     string `json:"kind"` // ethernet | wifi | mobile
	LinkRate string `json:"linkRate"`
	Up       bool   `json:"up"`
	GUID     string `json:"-"`    // Windows adapter id ("{…}"), to match Wi-Fi interfaces
	SSID     string `json:"ssid"` // Wi-Fi network name, when Windows tells us
	IfType   int    `json:"-"`    // Windows interface type (71 Wi-Fi, 243/244 mobile broadband), 0 when unknown
}

var (
	adaptersMu   sync.Mutex
	adapterCache []Adapter
	adapterAt    time.Time
)

// virtualHints mark adapters that are not a line of their own: virtual machines, VPNs and proxy apps' tunnel
// adapters (Happ, v2rayN, Hiddify, Clash and others name theirs "… Tunnel" and send everything over a real line anyway).
var virtualHints = []string{"virtual", "hyper-v", "vmware", "virtualbox", "vpn", "sonicwall", "tap-", "wintun",
	"wireguard", "meta", "netmerge", "loopback", "pseudo", "fortinet", "cisco anyconnect", "zerotier", "tailscale", "npcap", "teredo",
	"tunnel", "xray", "v2ray", "sing-box", "sing-tun", "clash", "mihomo"}

func isVirtual(name, desc string) bool {
	s := strings.ToLower(name + " " + desc)
	if strings.HasPrefix(strings.ToLower(name), "vethernet") {
		return true
	}
	for _, h := range virtualHints {
		if strings.Contains(s, h) {
			return true
		}
	}
	return false
}

// kindOf tells a connection's type from Windows' interface type and, where that does not say, from its name and
// description. The name is in the language of Windows ("Беспроводная сеть 2" is a Wi-Fi) and descriptions vary
// ("AIC8800D80 USB WiFi"), so Windows' interface type is believed first. A phone shared over USB still reports
// itself as Ethernet, so the words decide for those.
func kindOf(name, desc string, ifType int) string {
	s := strings.ToLower(name + " " + desc)
	switch {
	case ifType == 243 || ifType == 244: // IF_TYPE_WWANPP, IF_TYPE_WWANPP2: mobile broadband
		return "mobile"
	case strings.Contains(s, "remote ndis") || strings.Contains(s, "mobile") || strings.Contains(s, "cellular") || strings.Contains(s, "android") || strings.Contains(s, "iphone"):
		return "mobile"
	case ifType == 71: // IF_TYPE_IEEE80211
		return "wifi"
	case strings.Contains(s, "wi-fi") || strings.Contains(s, "wifi") || strings.Contains(s, "wireless") || strings.Contains(s, "wlan") || strings.Contains(s, "802.11"):
		return "wifi"
	}
	return "ethernet"
}

// allowVirtual: NM_ALLOW_VIRTUAL=1 or the flag -allow-virtual (the flag also survives the restart as administrator) to treat virtual adapters as real connections. Meant for testing inside a
// virtual machine such as Windows Sandbox, whose only adapter is a Hyper-V one; it is off for everyone else.
var allowVirtual = os.Getenv("NM_ALLOW_VIRTUAL") != ""

var adapterRefreshing bool

// getAdapters returns physical adapters that have an internet gateway. The scan takes seconds on Windows,
// so unless force is set it never blocks: stale data is returned and refreshed in the background.
func getAdapters(force bool) []Adapter {
	adaptersMu.Lock()
	cache, fresh := adapterCache, time.Since(adapterAt) < 3*time.Second // the scan takes about a millisecond
	if !force && cache != nil {
		if !fresh && !adapterRefreshing {
			adapterRefreshing = true
			go refreshAdapters()
		}
		adaptersMu.Unlock()
		return cache
	}
	adaptersMu.Unlock()
	return refreshAdapters()
}

func refreshAdapters() []Adapter {
	list, err := listAdapters()
	adaptersMu.Lock()
	defer adaptersMu.Unlock()
	adapterRefreshing = false
	if err != nil {
		logf("adapter scan failed: %v", err)
		return adapterCache
	}
	var out []Adapter
	for _, a := range list {
		if (isVirtual(a.Name, a.Desc) && !allowVirtual) || a.IP == "" {
			continue
		}
		a.Kind = kindOf(a.Name, a.Desc, a.IfType)
		out = append(out, a)
	}
	if hasWifi(out) {
		names := wifiNames()
		for i := range out {
			if out[i].Kind == "wifi" {
				out[i].SSID = names[strings.ToLower(out[i].GUID)]
			}
		}
	}
	logAdapterChanges(adapterCache, out, adapterAt.IsZero())
	if moved := changedNetworks(adapterCache, out); len(moved) > 0 && !adapterAt.IsZero() {
		go recheckProviders(moved)
		var switched []string
		for _, n := range moved {
			for _, a := range adapterCache {
				if a.Name == n { // was there before: it changed network (a new line has nothing open yet)
					switched = append(switched, n)
				}
			}
		}
		if len(switched) > 0 {
			go safely("move off changed lines", func() { moveOffSwitched(switched) })
		}
	}
	adapterCache, adapterAt = out, time.Now()
	return out
}

// logAdapterChanges writes when a connection appears, goes away, or moves to another network (gateway).
func logAdapterChanges(before, now []Adapter, first bool) {
	desc := func(a Adapter) string {
		return fmt.Sprintf("%s (%s, %s, gateway %s, %s)", a.Name, a.Kind, a.Desc, maskIP(a.Gateway), a.LinkRate)
	}
	noteAdapterHardware(now)
	old := map[string]Adapter{}
	for _, a := range before {
		old[a.Name] = a
	}
	if first {
		var all []string
		for _, a := range now {
			all = append(all, desc(a))
		}
		logf("connections found: %d: %s", len(now), strings.Join(all, "; "))
		return
	}
	for _, a := range now {
		o, ok := old[a.Name]
		switch {
		case !ok:
			logf("connection appeared: %s", desc(a))
		case o.Gateway != a.Gateway:
			logf("connection changed network: %s (was gateway %s)", desc(a), maskIP(o.Gateway))
		case o.SSID != a.SSID || o.IP != a.IP:
			logf("connection changed network: %s (Wi-Fi network or address changed)", desc(a))
		}
		delete(old, a.Name)
	}
	for _, a := range old {
		logf("connection went away: %s", a.Name)
		applyNow("connection " + a.Name + " went away")
	}
}

func adapterByName(name string) (Adapter, bool) {
	for _, a := range getAdapters(false) {
		if a.Name == name {
			return a, true
		}
	}
	return Adapter{}, false
}

func hasWifi(list []Adapter) bool {
	for _, a := range list {
		if a.Kind == "wifi" {
			return true
		}
	}
	return false
}

// changedNetworks lists the connections that are new or now reach the internet another way (other gateway, other
// address or other Wi-Fi network). Their public address must be looked up again.
func changedNetworks(before, now []Adapter) []string {
	old := map[string]Adapter{}
	for _, a := range before {
		old[a.Name] = a
	}
	var out []string
	for _, a := range now {
		if o, ok := old[a.Name]; !ok || o.Gateway != a.Gateway || o.IP != a.IP || o.SSID != a.SSID {
			out = append(out, a.Name)
		}
	}
	return out
}
