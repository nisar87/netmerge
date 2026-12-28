# Handover: NetMerge for Windows

Last updated 2026-12-28 (version 3.23.36). Read this first, then `README.md` and the top of `CHANGELOG.md`. Facts
here were true on that date; check the code when in doubt.

## 1. The owner and how to work with him

- The owner (Nisar, Pakistan, UTC+5) wants a very stable product and expects the engineer to decide and act, not to
  ask at every step. Ask only before something hard to undo, or when two good choices really differ.
- Be honest about what is verified: say "tested on your PC", "tested in CI only" or "not tested". He checks.
- Plain words, short answers, no jargon. He is often away from the PC and reads on his phone.
- He likes being told when an idea of his is not a good one, with the reason ("you can always contradict me").
- Never use his real public IP address in examples or docs. Use 203.0.113.x and 198.51.100.x.
- Every change: a branch, a pull request, CI green, squash-merge to main, then a release. Force-push is not allowed.
  He has agreed that releases go out as soon as CI passes.
- Other threads own **Pullwell** (`nisar87/pullwell`) and the **Android app** (`nisar87/netmerge-android`): do not change
  them. Other threads also release NetMerge itself; always branch from the latest `origin/main` and check `VERSION`
  there before choosing the next number.

## 2. What NetMerge is

A single Windows program (Go, standard library only, MIT licence) that merges several internet connections (cable,
Wi-Fi, USB phone tethering) into one for the whole PC. Its own network engine (`engine/`, built into the same
`NetMerge.exe`, started as `NetMerge.exe -engine`) captures the PC's traffic through a Wintun virtual adapter
(198.18.0.1) and sends each **new connection** out on one of the lines. One connection never gets faster than its
line; many connections (download managers, browsers, updates) do. An ordinary browser download is one connection.

## 3. Code map

| File | What it does |
| --- | --- |
| `main.go`, `launch.go` | Start-up, single instance (port 9196), administrator relaunch, tray, crash log |
| `engine.go`, `engine_procs.go`, `procs_*.go` | Start/stop/restart the engine; only NetMerge's own engine processes are closed |
| `engine/` | The network engine (own Go module, standard library only). `outbound.go` dialing and groups (round-robin, rendezvous hashing for sites kept on one line, `siteOf`), `tun*.go` capture and NAT, `udp.go`, `dns.go`, `sniff.go`, `rules.go`. See `engine/README.md` |
| `config.go` | Writes the engine's settings: a proxy per line bound to its adapter, AUTO = 8 SLOT selectors, CALL selector, STABLE, rules, `tun.dead-interfaces` |
| `dispatch.go` | Decides which line new connections use: learned capacity per line (from the engine's own per-line bytes since 3.23.32), slots by spare capacity, slow/dragging lines, call protection, `pinSlots` when one line works |
| `stats.go` | Samples every second: per-line speed and status, apps, per-connection rates, `noteDragging`, `engineRate`; builds the snapshot the window reads |
| `health.go`, `netdial.go`, `linediag.go` | Checks each line every 10 s (`nextProbe`): down after 4 failures, back after 3 good checks in a row; sign-in page detection; checks use the line's own DNS when Windows answers with a local address |
| `outages.go` | Outage history (`data/outages.json`, 30 days), `/api/outages`, the "down for …" brief per line |
| `callwatch.go` | Tells the owner when his own rule keeps a call app on a line that stalls during a call (`/api/calladvice`) |
| `quality.go` | Excellent/Good/Fair/Poor from the last 30 checks; feeds `callwatch.go` |
| `usage.go`, `usage_offline.go`, `counters*.go`, `ratecap.go` | Data used per line and day, allowances; data used while NetMerge was closed or the PC slept; rejects impossible counter readings |
| `move.go` | Closes an app's open connections after its line changes, so they reopen on the new line |
| `update.go`, `autoupdate.go` | Self-update from GitHub releases (`appVersion` must equal `VERSION`); installs by itself at a quiet moment |
| `sys_windows.go`, `sys_tray_windows.go`, `windowmatch.go` | Window (Edge/Chrome `--app`), tray icon and pop-ups; only NetMerge's own window is brought forward |
| `api.go` | Local web API. **Anything that changes state is POST with header `X-NetMerge: 1`**; GET is read-only |
| `share.go`, `blocking.go`, `dns.go`, `speedtest.go`, `preset.go`, `backup.go`, `history.go` | Sharing to phones, ad blocking, DNS, speed test, presets, backup, 24-hour history |
| `eventlog.go`, `report.go`, `diagnostics/` | Log, counts per minute, crash files, diagnostics reports to Firestore `netmerge-windows` |
| `ui/` | The window (vanilla JS). `app/controller.js` (Overview cards, Connections), `app/navigation.js` (routes and tabs), `features/*.js` (one file per page), `styles/` |
| `frontend/` | Tests for the window: a fixture server imitating the API (`tests/fixtures`) and Playwright tests (`tests/e2e`, 126 tests) |

## 4. Build, test, release

- Go: `go vet ./... && go test ./...`, `GOOS=windows go vet ./...`, the same inside `engine/`. `gofmt -l .` must be
  empty (CI fails otherwise).
- Window: `cd frontend && npm ci`, then `npx playwright test` (browser:
  `NETMERGE_BROWSER_EXECUTABLE=/opt/pw-browsers/chromium-1243/chrome-linux64/chrome` in the cloud sandbox),
  `npm run -s audit` (240 page/theme/size cases), `npm run -s test:unit`, `npm run -s test:fixtures`.
- CI (`.github/workflows/ci.yml`) on every pull request: `test` (Go, gofmt), `engine`, `frontend` (Playwright), and
  `windows` (Windows runner, the engine capturing real traffic through Wintun).
- Release: change `VERSION` **and** `appVersion` in `update.go`, add a `CHANGELOG.md` entry at the top (plain words,
  what the user notices), merge to main. `release.yml` builds `NetMerge.exe` and `NetMerge.exe.sha256` (about 4
  minutes). A push without a `VERSION` change does not release.
- Check a release: download both assets via the API (`Accept: application/octet-stream`) and run
  `sha256sum -c NetMerge.exe.sha256`.
- This sandbox cannot create, edit or delete GitHub releases (403). The owner deletes releases himself.

## 5. Testing on the owner's PC

- Windows 11 Pro 25H2, i7-8700K. Lines: **LAN** (`Ethernet`, Intel I219-V, 100 Mbps link) and **Wi-Fi** (TP-Link USB
  adapter, 130 Mbps link), from different providers; both gateways are 192.168.1.x. Sometimes a phone (`Ethernet 6`).
- NetMerge runs from `E:\NetMerge\test-3.11.14\` and self-updates. Its window and API: `http://127.0.0.1:9196`.
- From a cloud session, reach it with the built-in browser pane (`Claude_Browser__preview_start` on
  `http://127.0.0.1:9196/api/update`, then `javascript_tool` with `fetch`). Useful reads: `/api/state`,
  `/api/log`, `/api/log?f=engine`, `/api/log?f=rates` (dispatcher and per-connection rates), `/api/outages`,
  `/api/events`.
- Install a release on his PC (he agreed): `POST /api/update {"action":"check"}`, then `{"action":"install"}`, wait
  about a minute, then check `snap.app`.
- Close the browser pane tab when done.
- Computer use: the Windows shell can be granted for clicks only; browsers for viewing only. Needed once to click the
  tray icon (the tray is only reachable with full-screen control).

## 6. Verified on the real PC (latest)

- Outage history recorded a real 2-hour LAN outage (3.23.25); Overview counter and Connections reliability shown.
- Tray click opens the window (3.23.31, after the fix in `windowmatch.go`).
- Updates install and restart cleanly through the API (3.23.30–3.23.36).
- A Teams rule pinning Teams to Wi-Fi made calls report a weak network (Wi-Fi jumped to 1.1–1.6 s, LAN ~80 ms); the
  rule was removed with his agreement on 2026-12-28, and 3.23.36 now tells him when that happens.

Not yet seen on the real PC: a real LAN outage with 3.23.30+ (rejoin after 3 checks, DNS through the working line,
`tun.dead-interfaces`), the call-advice pop-up during a real call, and the tray pop-up click.

## 7. Open items

From the network and UI reviews of 2026-12-25 (fixed: items 1–11; see CHANGELOG 3.23.30 and 3.23.32):

1. **"Open sign-in page" button** for a line behind a hotel/café sign-in page. Needs private addresses routed out of
   their own line first (today 10/8, 172.16/12, 192.168/16, 100.64/10 all go to the default line's router,
   `engine/tun_windows.go updateExcludes`).
2. **IPv6 bypasses NetMerge** (`"ipv6": false`). Not the case on the owner's PC. Fix: route ::/1 and 8000::/1 into the
   adapter and refuse IPv6 at once so apps use IPv4, or support it fully.
3. **One site from two public addresses.** AUTO spreads each connection; only the "kept on one line" list, hostnames
   with "bank" and call apps stay on one line. Keeping each site on one line for ~10 minutes would help some sites
   but costs speed. Not planned.
4. **UI review leftovers:** explain "one download uses one line" on Overview/Apps; name the line and reason when one
   is "too slow"; an honest "Can't reach NetMerge" state; tidy the first-run guide; tables as cards on narrow screens;
   per-line settings on the Connections page; group routing settings in one place.
5. **Engine leftovers:** split TLS ClientHello loses the site name (only with a small hidden `tunMTU`); ping is
   answered locally; half-closed connections cut after 30 s; msftconnecttest body not checked; UDP resources per
   flow.
6. Code signing (SignPath pending; SmartScreen warning), a 24-hour run, running as a standard user.
7. Microsoft Store: the full product cannot go into the Store (it needs a driver and administrator rights). An email
   to Microsoft was drafted for the owner; Office/organisation features are deferred until a real customer asks.

## 8. Lessons

- Anything that counts bytes or learns speeds must use the engine's own internet bytes, not adapter counters (they
  include the home network and retries), and must reject impossible readings.
- A value that is only refreshed on success goes stale on failure (old response time on a dead line); clear it.
- Every heuristic that blames a line needs a "never blame every line" rule and a time window, or it punishes the
  wrong line.
- Look at the real PC's logs before calling something fixed; `/api/log?f=rates` explains most speed questions.
- Change `dispatch.go` only with a test that shows the problem first.
