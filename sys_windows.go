//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const createNoWindow = 0x08000000

var (
	iphlpapi    = syscall.NewLazyDLL("iphlpapi.dll")
	pGetIfTable = iphlpapi.NewProc("GetIfTable")
	shell32     = syscall.NewLazyDLL("shell32.dll")
	pShellExec  = shell32.NewProc("ShellExecuteW")
	user32      = syscall.NewLazyDLL("user32.dll")
	pMessageBox = user32.NewProc("MessageBoxW")
)

func hiddenCmd(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return c
}

// powershell runs a script and returns what it printed, always as UTF-8. Left alone, PowerShell writes in the PC's
// old console code page (866 on a Russian Windows), so names such as "Беспроводная сеть" or "Майкрософт Windows"
// arrived garbled.
func powershell(script string) ([]byte, error) {
	script = "[Console]::OutputEncoding=New-Object System.Text.UTF8Encoding $false\n" + script
	c := hiddenCmd("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	out, err := c.Output()
	return bytes.TrimPrefix(out, []byte("\xef\xbb\xbf")), err
}

func listAdapters() ([]Adapter, error) {
	if list, err := listAdaptersAPI(); err == nil {
		return list, nil
	}
	return listAdaptersPowerShell()
}

func listAdaptersPowerShell() ([]Adapter, error) {
	script := `$ErrorActionPreference='SilentlyContinue'
$r = @(Get-NetIPConfiguration | Where-Object { $_.IPv4DefaultGateway -ne $null -and $_.NetAdapter.Status -eq 'Up' } | ForEach-Object {
 [pscustomobject]@{ name=$_.InterfaceAlias; index=[int]$_.InterfaceIndex; desc=[string]$_.InterfaceDescription;
  ip=[string](@($_.IPv4Address)[0].IPAddress); gateway=[string](@($_.IPv4DefaultGateway)[0].NextHop);
  linkRate=[string]$_.NetAdapter.LinkSpeed; up=$true } })
ConvertTo-Json -InputObject $r -Compress`
	out, err := powershell(script)
	if err != nil {
		return nil, err
	}
	out = []byte(strings.TrimSpace(string(out)))
	var list []Adapter
	if len(out) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("parse adapters: %v: %s", err, string(out))
	}
	return list, nil
}

// ifCounters returns total received/sent bytes per interface index (32-bit counters, wrap handled by caller).
func ifCounters() map[int][2]uint32 {
	res := map[int][2]uint32{}
	var size uint32
	pGetIfTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if size == 0 {
		return res
	}
	buf := make([]byte, size+1024)
	size = uint32(len(buf))
	r, _, _ := pGetIfTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	if r != 0 {
		return res
	}
	n := *(*uint32)(unsafe.Pointer(&buf[0]))
	const rowSize = 860
	for i := 0; i < int(n); i++ {
		off := 4 + i*rowSize
		if off+rowSize > len(buf) {
			break
		}
		row := buf[off : off+rowSize]
		idx := *(*uint32)(unsafe.Pointer(&row[512]))
		in := *(*uint32)(unsafe.Pointer(&row[552]))
		outb := *(*uint32)(unsafe.Pointer(&row[576]))
		res[int(idx)] = [2]uint32{in, outb}
	}
	return res
}

// bindControl forces a socket out of a specific interface (bypasses the merge tunnel), as the engine does.
func bindControl(ifIndex int) func(network, address string, c syscall.RawConn) error {
	return func(network, address string, c syscall.RawConn) error {
		var serr error
		err := c.Control(func(fd uintptr) {
			// IP_UNICAST_IF = 31, value must be in network byte order
			v := int(uint32(ifIndex)>>24 | (uint32(ifIndex)>>8)&0xff00 | (uint32(ifIndex)<<8)&0xff0000 | uint32(ifIndex)<<24)
			serr = syscall.SetsockoptInt(syscall.Handle(fd), syscall.IPPROTO_IP, 31, v)
		})
		if err != nil {
			return err
		}
		return serr
	}
}

func isAdmin() bool {
	var tok syscall.Token
	p, _ := syscall.GetCurrentProcess()
	if err := syscall.OpenProcessToken(p, syscall.TOKEN_QUERY, &tok); err != nil {
		return false
	}
	defer tok.Close()
	var elevated uint32
	var ret uint32
	err := syscall.GetTokenInformation(tok, 20 /*TokenElevation*/, (*byte)(unsafe.Pointer(&elevated)), 4, &ret)
	return err == nil && elevated != 0
}

func relaunchAsAdmin() bool {
	exe, _ := os.Executable()
	rest := append([]string(nil), os.Args[1:]...)
	if allowVirtual { // the environment variable does not reach a process started as administrator, a flag does
		rest = append(rest, "-allow-virtual")
	}
	args := quoteArgs(rest)
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	par, _ := syscall.UTF16PtrFromString(args)
	dir, _ := syscall.UTF16PtrFromString(filepath.Dir(exe))
	r, _, _ := pShellExec.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(par)), uintptr(unsafe.Pointer(dir)), 1)
	return r > 32
}

func messageBox(title, text string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	pMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40)
}

var (
	pEnumWindows    = user32.NewProc("EnumWindows")
	pGetClassName   = user32.NewProc("GetClassNameW")
	pGetWindowText  = user32.NewProc("GetWindowTextW")
	pWindowPid      = user32.NewProc("GetWindowThreadProcessId")
	pIsWindowVis    = user32.NewProc("IsWindowVisible")
	pIsIconic       = user32.NewProc("IsIconic")
	pShowWindow     = user32.NewProc("ShowWindow")
	pBringToTop     = user32.NewProc("BringWindowToTop")
	pSetForeground  = user32.NewProc("SetForegroundWindow")
	enumFocusCb     = syscall.NewCallback(enumFocus)
	focusedExisting bool
)

// enumFocus looks for the NetMerge app window (an Edge/Chrome "app" window titled NetMerge) and brings it up.
func enumFocus(hwnd, _ uintptr) uintptr {
	if v, _, _ := pIsWindowVis.Call(hwnd); v == 0 {
		return 1
	}
	cls := make([]uint16, 64)
	pGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&cls[0])), 64)
	if syscall.UTF16ToString(cls) != "Chrome_WidgetWin_1" {
		return 1
	}
	title := make([]uint16, 128)
	pGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&title[0])), 128)
	var pid uint32
	pWindowPid.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if !isNetMergeWindow(syscall.UTF16ToString(title), processPath(int(pid))) {
		return 1
	}
	if m, _, _ := pIsIconic.Call(hwnd); m != 0 {
		pShowWindow.Call(hwnd, 9) // SW_RESTORE
	}
	pBringToTop.Call(hwnd)
	pSetForeground.Call(hwnd)
	focusedExisting = true
	return 0 // stop
}

// focusExistingWindow brings the already open NetMerge window to the front; false if there is none.
func focusExistingWindow() bool {
	focusedExisting = false
	pEnumWindows.Call(enumFocusCb, 0)
	return focusedExisting
}

func openWindow(url string) {
	if focusExistingWindow() {
		return
	}
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("LocalAppData"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Google\Chrome\Application\chrome.exe`),
	}
	profile := filepath.Join(rootDir, "data", "ui-profile")
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			cmd := exec.Command(c, "--app="+url, "--user-data-dir="+profile, "--window-size=1280,860",
				"--no-first-run", "--no-default-browser-check", "--disable-extensions")
			if err := cmd.Start(); err == nil {
				go cmd.Wait()
				return
			}
		}
	}
	_ = hiddenCmd("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func killProcessByName(name string) {
	_ = hiddenCmd("taskkill", "/F", "/IM", name).Run()
}

func setAutoStart(on bool) error {
	exe, _ := os.Executable()
	if on {
		if err := autoStartAllowed(exe, rootDir); err != nil {
			return err
		}
		out, err := hiddenCmd("schtasks", "/Create", "/TN", "NetMerge", "/TR", `"`+exe+`" --background`,
			"/SC", "ONLOGON", "/RL", "HIGHEST", "/F").CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
		}
		// schtasks' defaults would stop NetMerge after 72 hours, never start it on battery power and run it below
		// normal priority (7; 4 is normal)
		if out, err := hiddenCmd("powershell", "-NoProfile", "-Command",
			"$s=New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -StartWhenAvailable -Priority 4;"+
				"Set-ScheduledTask -TaskName NetMerge -Settings $s | Out-Null").CombinedOutput(); err != nil {
			logf("autostart: could not relax the task limits: %v %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	_ = hiddenCmd("schtasks", "/Delete", "/TN", "NetMerge", "/F").Run()
	return nil
}

func createShortcut() {
	exe, _ := os.Executable()
	q := func(v string) string { return strings.ReplaceAll(v, "'", "''") } // a folder like C:\Users\O'Brien
	script := fmt.Sprintf(`$s=(New-Object -ComObject WScript.Shell).CreateShortcut([Environment]::GetFolderPath('Desktop')+'\NetMerge.lnk');$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.IconLocation='%s,0';$s.Save()`,
		q(exe), q(filepath.Dir(exe)), q(exe))
	_, _ = powershell(script)
}

// setShareFirewall opens (or closes) the proxy-sharing ports to the local network only.
func setShareFirewall(on bool, port, ssPort int) error {
	const name = "name=NetMerge proxy sharing"
	_ = hiddenCmd("netsh", "advfirewall", "firewall", "delete", "rule", name).Run()
	if !on {
		return nil
	}
	var failed error
	for _, proto := range []string{"TCP", "UDP"} {
		ports := fmt.Sprintf("%d,%d", port, ssPort)
		if proto == "UDP" {
			ports = fmt.Sprintf("%d", ssPort)
		}
		out, err := hiddenCmd("netsh", "advfirewall", "firewall", "add", "rule", name, "dir=in", "action=allow",
			"protocol="+proto, "localport="+ports, "remoteip=localsubnet", "profile=any").CombinedOutput()
		if err != nil {
			logf("firewall rule for proxy sharing failed: %v %s", err, strings.TrimSpace(string(out)))
			failed = err
		}
	}
	return failed
}

var (
	pnMu   sync.Mutex
	pnAt   time.Time
	pnList []string
)

// publicNetworks lists the connections Windows treats as "Public" (cafés, hotels); cached for a minute.
func publicNetworks() []string {
	pnMu.Lock()
	defer pnMu.Unlock()
	if time.Since(pnAt) < time.Minute {
		return pnList
	}
	pnAt = time.Now()
	pnList = nil
	out, err := powershell(`Get-NetConnectionProfile | Where-Object { $_.NetworkCategory -eq 'Public' } | ForEach-Object { $_.InterfaceAlias }`)
	if err == nil {
		for _, ln := range strings.Split(string(out), "\n") {
			if ln = strings.TrimSpace(ln); ln != "" && !strings.HasPrefix(ln, "Meta") {
				pnList = append(pnList, ln)
			}
		}
	}
	return pnList
}

// startUpdater runs a small script that waits for NetMerge to exit, swaps in the new program (keeping the old
// one as the "previous" copy), and starts it again. If the swap fails it puts the old one back.
func startUpdater(newExe, curExe, prevExe string, background bool) error {
	script := filepath.Join(filepath.Dir(newExe), "apply-update.ps1")
	body := `param([int]$ProcId,[string]$New,[string]$Cur,[string]$Prev,[switch]$Background)
$ErrorActionPreference = 'Stop'
# what happens here is written to data\update.log; NetMerge copies it into its own log at the next start
$log = Join-Path (Split-Path $Cur) 'data\update.log'
function Note($m) { try { Add-Content -Path $log -Value ((Get-Date -Format 'HH:mm:ss') + ' ' + $m) } catch {} }
Note "waiting for NetMerge (process $ProcId) to close"
# Wait-Process also fails when the process has already gone; only a process still there did not close
try { Wait-Process -Id $ProcId -Timeout 40 } catch { if (Get-Process -Id $ProcId -ErrorAction SilentlyContinue) { Note "it did not close in 40 s: $($_.Exception.Message)" } else { Note "it has closed" } }
# an engine still running from this program (NetMerge.exe -engine) or from the old core folder holds the file
$core = Join-Path (Split-Path $Cur) 'core'
try { Get-Process -ErrorAction SilentlyContinue | Where-Object { $_.Path -and ($_.Path -eq $Cur -or $_.Path.StartsWith($core + '\', 'OrdinalIgnoreCase')) } | Stop-Process -Force } catch { Note "could not stop a running copy: $($_.Exception.Message)" }
Start-Sleep 4
# keep the running version as the "previous" one; if that copy fails, the update still goes ahead
try { Copy-Item -Force $Cur $Prev } catch { Note "could not keep the previous version: $($_.Exception.Message)" }
# the old program may need a moment to let go of its file
$done = $false
for ($i = 0; $i -lt 8 -and -not $done; $i++) {
  try { Move-Item -Force $New $Cur; $done = $true } catch { Note "try $($i+1) to replace the program failed: $($_.Exception.Message)"; Start-Sleep 2 }
}
if ($done) { Note "new version in place" } else { Note "the program could not be replaced; the version before stays" }
# only if the program file is gone altogether is the previous version put back
if (-not (Test-Path $Cur) -and (Test-Path $Prev)) { Copy-Item -Force $Prev $Cur; Note "the program was missing; put the previous version back" }
# an update installed by itself starts NetMerge again without opening its window
try { if ($Background) { Start-Process $Cur -ArgumentList '--background' } else { Start-Process $Cur } } catch { Note "could not start NetMerge again: $($_.Exception.Message)" }
`
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
		return err
	}
	args := []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", script,
		"-ProcId", fmt.Sprint(os.Getpid()), "-New", newExe, "-Cur", curExe, "-Prev", prevExe}
	if background {
		args = append(args, "-Background")
	}
	c := exec.Command("powershell.exe", args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | 0x00000200}
	return c.Start()
}
