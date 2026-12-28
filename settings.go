package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Link struct {
	Name    string  `json:"name"`    // Windows adapter alias, e.g. "Ethernet"
	Label   string  `json:"label"`   // display name
	Enabled bool    `json:"enabled"` // part of the merge
	Weight  int     `json:"weight"`  // 1..5, share of new connections (classic balancing)
	QuotaGB float64 `json:"quotaGB"` // monthly data allowance in GB (0 = no limit)
	Role    string  `json:"role"`    // "" (always used) | "busy" (only when the other lines are busy) | "backup" (only when the others are down)
}

type AppRule struct {
	Process string `json:"process"` // e.g. steam.exe
	Target  string `json:"target"`  // "fast" | "stable" | "link:<adapter name>" | "bypass" | "link:<adapter name>"
}

type Settings struct {
	Links          []Link            `json:"links"`
	Mode           string            `json:"mode"` // "fast" | "stable" | "link:<adapter name>"
	AppRules       []AppRule         `json:"appRules"`
	BypassIPs      []string          `json:"bypassIPs"`
	StableDomains  []string          `json:"stableDomains"`
	VPNLink        string            `json:"vpnLink"` // adapter that carries VPN tunnels ("" = first enabled)
	AutoStart      bool              `json:"autoStart"`
	MergeOnLaunch  bool              `json:"mergeOnLaunch"`
	BuiltinDNS     bool              `json:"builtinDNS"`
	SeenApps       []string          `json:"seenApps"`
	Secret         string            `json:"secret"`
	DebugLog       bool              `json:"debugLog"`
	TunMTU         int               `json:"tunMTU"`
	Block          *BlockSettings    `json:"block"`
	Share          *ShareSettings    `json:"share"`
	DeviceNames    map[string]string `json:"deviceNames,omitempty"` // names you gave to phones, keyed by hardware address
	QuotaReset     int               `json:"quotaReset"`            // day of the month the allowance renews (1-28)
	QuotaAction    string            `json:"quotaAction"`           // "warn" | "leave" (leave the connection out of the merge)
	SetupDone      bool              `json:"setupDone"`             // the first-run guide was finished or skipped
	NoCallProtect  bool              `json:"noCallProtect"`         // true = do not keep call apps (Teams, Zoom...) on one steady line
	CallKeep       []string          `json:"callKeep,omitempty"`    // "process>target" rules you chose to keep when a call was unsteady (callwatch.go)
	NoUpdateCheck  bool              `json:"noUpdateCheck"`         // true = do not look for new versions by itself
	NoAutoInstall  bool              `json:"noAutoInstall"`         // true = a new version installs only when Update is clicked
	Preset         string            `json:"preset"`                // active preset id ("" = your own settings)
	PresetBackup   *PresetBackup     `json:"presetBackup,omitempty"`
	CustomPresets  []Preset          `json:"customPresets,omitempty"`
	PresetSchedule *PresetSchedule   `json:"presetSchedule,omitempty"`
	SchedActive    bool              `json:"schedActive"`
	SchedPrev      string            `json:"schedPrev"`
	DNSProvider    string            `json:"dnsProvider"` // "" | provider id | "custom" (used when BuiltinDNS is on)
	DNSSecure      bool              `json:"dnsSecure"`   // encrypted lookups (DNS-over-HTTPS)
	DNSCustom      []string          `json:"dnsCustom,omitempty"`
	DNSDomains     []string          `json:"dnsDomains,omitempty"` // names that keep using the Windows DNS
	DNSFallback    bool              `json:"dnsFallback"`          // NetMerge went back to Windows DNS by itself
	ClassicBalance bool              `json:"classicBalance"`       // true = old fixed round-robin instead of the smart dispatcher
	NoDiagnostics  bool              `json:"noDiagnostics"`        // true = do not send diagnostics reports (report.go)
}

var (
	settingsMu     sync.Mutex
	settings       Settings
	settingsLocked time.Time // when settingsMu was last taken; guarded by settingsMu
)

// settingsSlow: holding the settings this long holds up the sampler (and so the window): it is logged, with the
// place in the code and how long saving the file took, so a report can tell a slow disk from slow code.
var settingsSlow = 2 * time.Second

var settingsSaveTook time.Duration // the last save's time while the lock is held; guarded by settingsMu

func lockSettings() {
	settingsMu.Lock()
	settingsLocked, settingsSaveTook = time.Now(), 0
}

func unlockSettings() {
	held, save := time.Since(settingsLocked), settingsSaveTook
	settingsMu.Unlock()
	if held >= settingsSlow {
		logf("the settings were held for %.1f s (saving the file %.1f s) by %s", held.Seconds(), save.Seconds(), where(2))
	}
}

func defaultSettings() Settings {
	return Settings{
		Mode: "fast",
		AppRules: []AppRule{
			{Process: "mstsc.exe", Target: "stable"},
		},
		StableDomains: []string{
			"accounts.google.com", "login.live.com", "login.microsoftonline.com",
			"paypal.com", "appleid.apple.com", "whatsapp.net", "web.whatsapp.com",
		},
		MergeOnLaunch: true,
		Secret:        randomHex(16),
		Block:         defaultBlock(),
	}
}

func settingsPath() string { return filepath.Join(rootDir, "data", "settings.json") }

func loadSettings() {
	lockSettings()
	defer unlockSettings()
	settings = defaultSettings()
	b, err := os.ReadFile(settingsPath())
	if err == nil {
		if err := json.Unmarshal(b, &settings); err != nil {
			logf("settings.json unreadable (%v) - using defaults", err)
			settings = defaultSettings()
		}
	}
	if settings.Secret == "" {
		settings.Secret = randomHex(16)
	}
	normalizeLocked()
	if settings.Block == nil {
		settings.Block = defaultBlock()
	}
	if settings.Mode != "stable" && !strings.HasPrefix(settings.Mode, "link:") {
		settings.Mode = "fast"
	}
	saveSettingsLocked()
}

func saveSettingsLocked() {
	defer func(t time.Time) { settingsSaveTook += time.Since(t) }(time.Now())
	_ = os.MkdirAll(filepath.Dir(settingsPath()), 0o755)
	b, _ := json.MarshalIndent(settings, "", "  ")
	tmp := settingsPath() + ".tmp"
	if logErr("save settings", os.WriteFile(tmp, b, 0o644)) == nil {
		logErr("save settings", os.Rename(tmp, settingsPath()))
	}
}

func getSettings() Settings {
	lockSettings()
	defer unlockSettings()
	b, _ := json.Marshal(settings)
	var c Settings
	_ = json.Unmarshal(b, &c)
	return c
}

func updateSettings(fn func(s *Settings)) Settings {
	lockSettings()
	fn(&settings)
	normalizeLocked()
	saveSettingsLocked()
	unlockSettings()
	return getSettings()
}

func normalizeLocked() {
	if _, ok := findProv(settings.DNSProvider); !ok && settings.DNSProvider != "custom" {
		settings.DNSProvider = ""
	}
	if settings.DNSProvider == "custom" && len(settings.DNSCustom) == 0 {
		settings.DNSProvider = ""
	}
	for i := range settings.Links {
		if r := settings.Links[i].Role; r != "busy" && r != "backup" {
			settings.Links[i].Role = ""
		}
	}
	for k, v := range settings.DeviceNames {
		v = strings.TrimSpace(v)
		if len([]rune(v)) > 40 {
			v = string([]rune(v)[:40])
		}
		if v == "" {
			delete(settings.DeviceNames, k)
		} else {
			settings.DeviceNames[k] = v
		}
	}
	for i := range settings.Links {
		if settings.Links[i].Weight < 1 {
			settings.Links[i].Weight = 1
		}
		if settings.Links[i].Weight > 5 {
			settings.Links[i].Weight = 5
		}
		if settings.Links[i].QuotaGB < 0 || settings.Links[i].QuotaGB > 100000 {
			settings.Links[i].QuotaGB = 0
		}
		if strings.TrimSpace(settings.Links[i].Label) == "" {
			settings.Links[i].Label = settings.Links[i].Name
		}
	}
	if settings.QuotaReset < 1 || settings.QuotaReset > 28 {
		settings.QuotaReset = 1
	}
	if settings.QuotaAction != "leave" {
		settings.QuotaAction = "warn"
	}
	var rules []AppRule
	seen := map[string]bool{}
	for _, r := range settings.AppRules {
		p := strings.ToLower(strings.TrimSpace(r.Process))
		if p == "" || strings.ContainsAny(p, ",\"\n") || seen[p] {
			continue
		}
		if !strings.HasSuffix(p, ".exe") {
			p += ".exe"
		}
		seen[p] = true
		rules = append(rules, AppRule{Process: p, Target: r.Target})
	}
	settings.AppRules = rules
	settings.BypassIPs = cleanList(settings.BypassIPs, true)
	settings.StableDomains = cleanList(settings.StableDomains, false)
}

func cleanList(in []string, cidr bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range in {
		v = strings.ToLower(strings.TrimSpace(v))
		v = strings.TrimPrefix(strings.TrimPrefix(v, "https://"), "http://")
		v = strings.TrimSuffix(v, "/")
		if v == "" || strings.ContainsAny(v, ", \"\n") || seen[v] {
			continue
		}
		if cidr && !strings.Contains(v, "/") {
			v += "/32"
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// syncLinks adds newly found adapters (enabled) and keeps settings for known ones.
func syncLinks(adapters []Adapter) {
	lockSettings()
	defer unlockSettings()
	changed := false
	for _, a := range adapters {
		found := false
		for _, l := range settings.Links {
			if l.Name == a.Name {
				found = true
				break
			}
		}
		if !found {
			label := a.Name
			if a.Kind == "wifi" {
				label = "Wi-Fi"
				if a.Name != "Wi-Fi" {
					label = a.Name
				}
			} else if a.Name == "Ethernet" {
				label = "LAN"
			}
			settings.Links = append(settings.Links, Link{Name: a.Name, Label: label, Enabled: true, Weight: 1})
			changed = true
			logf("new connection found: %s (%s)", a.Name, a.Desc)
			note("info", "New connection found: %s", label)
		}
	}
	if changed {
		normalizeLocked()
		saveSettingsLocked()
	}
}

// forgetLink removes a connection that is not plugged in any more (a LAN cable moved to a second Wi-Fi, an old USB
// adapter) together with every setting that pointed at it. Its usage history stays. A connection that is present
// right now cannot be forgotten.
func forgetLink(name string) error {
	if _, here := adapterByName(name); here {
		return errors.New("this connection is plugged in right now")
	}
	found := false
	updateSettings(func(s *Settings) {
		var keep []Link
		for _, l := range s.Links {
			if l.Name == name {
				found = true
				continue
			}
			keep = append(keep, l)
		}
		if !found {
			return
		}
		s.Links = keep
		if s.Mode == "link:"+name {
			s.Mode = "fast"
		}
		if s.VPNLink == name {
			s.VPNLink = ""
		}
		for i := range s.AppRules {
			if s.AppRules[i].Target == "link:"+name {
				s.AppRules[i].Target = "fast"
			}
		}
		clean := func(rs []AppRule) {
			for i := range rs {
				if rs[i].Target == "link:"+name {
					rs[i].Target = "fast"
				}
			}
		}
		for i := range s.CustomPresets {
			clean(s.CustomPresets[i].Rules)
		}
		if s.PresetBackup != nil {
			clean(s.PresetBackup.AppRules)
			delete(s.PresetBackup.Roles, name)
		}
	})
	if !found {
		return errors.New("unknown connection")
	}
	probeMu.Lock()
	delete(probes, name)
	probeMu.Unlock()
	statsMu.Lock()
	delete(tracks, name)
	delete(health, name)
	statsMu.Unlock()
	note("info", "%s was forgotten", name)
	return nil
}
