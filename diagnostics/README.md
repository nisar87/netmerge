# Diagnostics database

Firebase project `netmerge-windows` ("NetMerge Windows", Spark plan, no cost), Cloud Firestore `(default)` in
asia-south1, set up on 13 November 2026 in the Firebase console:

- the rules in `firestore.rules` (published in Firestore > Rules): reports may only be added, with the fields and
  sizes listed there; nothing can be read, changed or deleted from the app;
- the web app "NetMerge Windows diagnostics" gives the API key in `report.go`. A Firebase key is not a secret: it
  only names the project, and the rules decide what it may do.

Checked from a browser on 13 November 2026: adding a report gives 200; reading, an unknown field or another `kind`
gives 403. CI checks the same on every change (`TestReportAcceptedByFirestore`).

## What the app sends

`report.go`: every 6 hours while NetMerge runs, and about a minute after a crash (or at the next start), a document
in the collection `reports`:

| Field | What |
| --- | --- |
| `install` | random id made once per installation (CI's test reports start with `ci-test`) |
| `kind` | `log`, or `crash` when a crash report is waiting |
| `app` | NetMerge version |
| `os`, `device` | Windows version and build; PC make, model, processor, memory, language |
| `settings` | settings as on/off values and numbers, lists as counts (`reportSettings`); from 3.23.29 only when changed since the last report that had them, with a crash, or once a day: `fetch.py` fills a report without them from the install's earlier one (`settingsFrom`) |
| `engine` | engine version and state, each connection's type, health, delay, speed |
| `log` | `netmerge.log` since the last report, repeated lines counted, scrubbed (`scrub`); from 3.23.29 packed (`gz1:` + base64 of gzip, `packText`): up to 400 KB of log in at most ~105 KB, newest kept. `fetch.py` unpacks it |
| `crash` | (packed like `log`) Go runtime crash (`go-crash.log`), a recovered crash with its stack, or the engine's last output when it stopped unexpectedly |
| `at` | time sent |

The log (`eventlog.go`) holds: start-up facts, how the last run ended (Windows shut down, restarted or signed out,
the PC never woke from sleep, or an unexpected end), sleep and wake,
every start and stop of merging and who asked for it, connections appearing, going away or changing network,
settings changes, failures that used to be dropped silently (with the place in the code), errors the window met,
update steps (including the updater script's own log), and once a minute the counts of failed connections per line
and cause (`tcp.LINK2.timeout=3`) and of failed health checks (`logsummary.go`: the first 3 minutes of a run of failures
in full, then one "counts from … to …" line per half hour with totals and the worst minute; minutes with at most 2
failed connections and no failed check only in an hourly total; a minute with 100 or more always in full). The first stall of the sampler in an hour (and any of 10 seconds or more) is written in full, the others of that hour summed up with their range and slowest step. A stall of 5 seconds or more says how busy NetMerge (and its garbage
collection), the engine and the whole PC were during it and how much memory was free, with NetMerge's own page faults. If
Windows started NetMerge with low priority (Task Scheduler does), a line at the start says so and that it was raised. Website names are never written to it.

## Who reads them

Nobody has to open the console: `diagnostics/read.sh [days]`, run by a daily scheduled Claude task, makes a new key
pair, starts the **Diagnostics** workflow (`.github/workflows/diagnostics.yml`) with the public half, and the
workflow reads the reports with the CI service account (`netmerge-ci@netmerge-tests`, Cloud Datastore Viewer on
`netmerge-windows`, signed in through Workload Identity Federation, provider `netmerge-windows`, no key file),
encrypts them with that key and leaves them on the branch `diagnostics-data` (one commit, replaced each run). This
repository is public: the workflow log shows only counts, and no lasting key exists that opens a run (the private
half lives only while read.sh runs).

## Summing them up

`python3 -I diagnostics/summary.py reports.jsonl` prints, for each real install, its version, Windows build, PC model,
each connection's adapter and driver (from 3.23.29: the `connection hardware` log line and `adapter=`/`driver=` in
`engine`) and its problems, then the problems grouped by network adapter, driver, PC model, Windows build and version.
`tcp.LINK2` counts are matched to the connection through the order of `settings.links` (and from 3.23.29 `proxy=` in
`engine`). Its output comes from the reports: read it in the terminal, never paste it anywhere public.
