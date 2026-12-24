#!/usr/bin/env python3
"""Sums up decrypted diagnostics reports by install and by hardware: diagnostics/summary.py [reports.jsonl]

For each real install (CI's "ci-test" ones left out): version, Windows build, PC model, each connection's adapter
and driver, and how many problems of each kind it had. Then the same problems grouped by network adapter, by driver,
by PC model and by Windows build, so a problem that comes with one piece of hardware stands out.
Prints to the terminal only: never paste its output anywhere public (it is made from the reports)."""
import collections, json, re, sys

path = sys.argv[1] if len(sys.argv) > 1 else "reports.jsonl"
reports = [json.loads(l) for l in open(path, encoding="utf-8") if l.strip()]
reports = [r for r in reports if not str(r.get("install", "")).startswith("ci-test")]
reports.sort(key=lambda r: r.get("at", ""))

# problems counted per line: name -> pattern on the log text after the time stamp
SIGNALS = {
    "crash": re.compile(r"CRASH|the last run crashed|ended unexpectedly"),
    "problem": re.compile(r"^problem:"),
    "engine error": re.compile(r"engine error|engine failed|not starting|keeps stopping"),
    "window error": re.compile(r"window error|window promise"),
    "updater failure": re.compile(r"^updater:.*(fail|error|could not)", re.I),
    "stall": re.compile(r"^sampler was held up"),
    "went away": re.compile(r"^connection went away"),
    "no internet": re.compile(r"is not reaching the internet|stopped working"),
    "sign-in page": re.compile(r"answers with a sign-in page"),
}
RE_COUNTS = re.compile(r"^counts (?:in the last minute|from .*?):\s*(.*)$")
RE_COUNT = re.compile(r"([\w.\- ]+?)=(\d+)")
RE_STALLS = re.compile(r"^sampler was held up (\d+) more time")
RE_ADAPTER = re.compile(r"([^;:]+?) \((ethernet|wifi|mobile), ([^,]+),")
RE_ENGINE_LINE = re.compile(r"^(.+?): (?:proxy=(\S*) )?kind=(\S+).*?(?:adapter=\"([^\"]*)\" driver=\"([^\"]*)\")?$")
RE_DRIVER_LOG = re.compile(r"^connection hardware: (.+?) \((\w+), (.+)\): driver (.+)$")


def settings_links(r):
    s = r.get("settings")
    try:
        s = json.loads(s) if isinstance(s, str) else s
        return [l.get("name") for l in (s or {}).get("links") or []]
    except ValueError:
        return []


inst = {}
for r in reports:
    i = inst.setdefault(r["install"], {"app": "", "os": "", "device": "", "reports": 0, "adapters": {},
                                       "problems": collections.Counter(), "by_line": collections.defaultdict(collections.Counter)})
    i["reports"] += 1
    i["app"], i["os"], i["device"] = r.get("app", ""), r.get("os", ""), r.get("device", "")
    links = settings_links(r)
    for ln in (r.get("engine") or "").splitlines():
        m = RE_ENGINE_LINE.match(ln)
        if m and m.group(4):
            i["adapters"][m.group(1)] = {"kind": m.group(3), "adapter": m.group(4), "driver": m.group(5) or i["adapters"].get(m.group(1), {}).get("driver", "")}
    if r.get("kind") == "crash":
        i["problems"]["crash report"] += 1
    for ln in (r.get("log") or "").splitlines():
        msg = ln[21:] if len(ln) > 21 and ln[4:5] == "-" else ln
        m = RE_DRIVER_LOG.match(msg)
        if m:
            a = i["adapters"].setdefault(m.group(1), {"kind": m.group(2), "adapter": m.group(3), "driver": ""})
            a["driver"] = m.group(4)
        if msg.startswith(("connections found", "connection appeared")):
            for name, kind, desc in RE_ADAPTER.findall(msg.split(": ", 1)[-1]):
                name = name.strip().lstrip("0123456789: ")
                i["adapters"].setdefault(name, {"kind": kind, "adapter": desc.strip(), "driver": ""})
        for sig, pat in SIGNALS.items():
            if pat.search(msg):
                i["problems"][sig] += 1
                if sig in ("went away", "no internet", "sign-in page"):
                    m2 = re.search(r"connection (.+?) (?:went away|is not|stopped|answers)", msg) or re.search(r"went away: (.+)$", msg)
                    if m2:
                        i["by_line"][m2.group(1).strip()][sig] += 1
        m = RE_STALLS.match(msg)
        if m:
            i["problems"]["stall"] += int(m.group(1))
        m = RE_COUNTS.match(msg)
        if m:
            for key, n in RE_COUNT.findall(m.group(1)):
                parts = key.strip().split(".")
                if len(parts) < 3:
                    continue
                what, line, cause = parts[0], ".".join(parts[1:-1]), parts[-1]
                if re.fullmatch(r"LINK\d+", line) and int(line[4:]) <= len(links):
                    line = links[int(line[4:]) - 1]
                i["by_line"][line][f"{what}.{cause}"] += int(n)
                i["problems"][f"{what}.{cause}"] += int(n)

print(f"{len(reports)} reports, {len(inst)} installs\n")
for k, i in inst.items():
    print(f"{k[:8]}  {i['app']}  {i['os']}  |  {i['device']}  ({i['reports']} reports)")
    for name, a in i["adapters"].items():
        line = dict(i["by_line"].get(name, {}))
        print(f"    {name}: {a['kind']}, {a['adapter']}, driver {a['driver'] or '?'}  {line or ''}")
    print("    problems:", dict(i["problems"].most_common()) or "none")


def group(title, key):
    g = collections.defaultdict(lambda: {"installs": set(), "problems": collections.Counter()})
    for k, i in inst.items():
        for name, a in i["adapters"].items():
            v = key(i, a)
            if not v:
                continue
            g[v]["installs"].add(k)
            g[v]["problems"].update(i["by_line"].get(name, {}))
    print(f"\nby {title}:")
    for v, x in sorted(g.items(), key=lambda kv: -sum(kv[1]["problems"].values())):
        print(f"    {v}  ({len(x['installs'])} install(s)): {dict(x['problems'].most_common(6)) or 'no problems'}")


group("network adapter", lambda i, a: a["adapter"])
group("driver", lambda i, a: a["driver"] and f"{a['adapter']} / {a['driver']}")
for title, f in (("PC model", "device"), ("Windows", "os"), ("version", "app")):
    g = collections.defaultdict(lambda: {"installs": 0, "problems": collections.Counter()})
    for i in inst.values():
        v = i[f]
        if f == "device":  # "<maker model>, <processor>, <memory>, <language>"
            v = v.rsplit(", ", 3)[0]
        elif f == "os":  # the build, not Windows' name for itself in the PC's language
            m = re.search(r"\(build ([\d.]+)\)", v)
            v = "build " + m.group(1) if m else v
        g[v]["installs"] += 1
        g[v]["problems"].update(i["problems"])
    print(f"\nby {title}:")
    for v, x in sorted(g.items(), key=lambda kv: -sum(kv[1]["problems"].values())):
        print(f"    {v}  ({x['installs']} install(s)): {dict(x['problems'].most_common(6))}")
