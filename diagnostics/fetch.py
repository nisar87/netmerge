#!/usr/bin/env python3
"""Reads the diagnostics reports of the last DAYS days from Firestore (project netmerge-windows) into reports.jsonl.

Run by .github/workflows/diagnostics.yml with an access token of netmerge-ci (Cloud Datastore Viewer on netmerge-windows).
Prints only counts: the reports themselves leave the workflow encrypted (see the workflow)."""
import base64, datetime, gzip, json, os, sys, urllib.request

token = os.environ["TOKEN"]
days = float(os.environ.get("DAYS") or "2")
since = (datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(days=days)).strftime("%Y-%m-%dT%H:%M:%SZ")
url = "https://firestore.googleapis.com/v1/projects/netmerge-windows/databases/(default)/documents:runQuery"


def value(v):
    for k in ("stringValue", "timestampValue", "integerValue", "booleanValue", "doubleValue"):
        if k in v:
            return v[k]
    return None


def unpack(text):
    """A log or crash sent packed (3.23.29 and later: "gz1:" + base64 of gzip) as plain text."""
    if isinstance(text, str) and text.startswith("gz1:"):
        return gzip.decompress(base64.b64decode(text[4:])).decode("utf-8", "replace")
    return text


def fill_settings(reports):
    """3.23.29 and later send the settings only when they changed (or once a day): a report without them gets those
    of the install's last earlier report, marked so."""
    last = {}
    for r in reports:
        if r.get("settings"):
            last[r.get("install")] = r["settings"]
        elif r.get("install") in last:
            r["settings"], r["settingsFrom"] = last[r["install"]], "an earlier report"


out, after = [], None
while True:
    q = {"from": [{"collectionId": "reports"}],
         "where": {"fieldFilter": {"field": {"fieldPath": "at"}, "op": "GREATER_THAN_OR_EQUAL",
                                   "value": {"timestampValue": since}}},
         "orderBy": [{"field": {"fieldPath": "at"}}], "limit": 300}
    if after:
        q["startAt"] = {"values": [{"timestampValue": after}], "before": False}
    req = urllib.request.Request(url, json.dumps({"structuredQuery": q}).encode(),
                                 {"Authorization": "Bearer " + token, "Content-Type": "application/json"})
    rows = json.load(urllib.request.urlopen(req, timeout=60))
    docs = [r["document"] for r in rows if "document" in r]
    for d in docs:
        r = {k: value(v) for k, v in d.get("fields", {}).items()}
        r["id"] = d["name"].rsplit("/", 1)[1]
        for k in ("log", "crash"):
            if k in r:
                r[k] = unpack(r[k])
        out.append(r)
    if len(docs) < 300:
        break
    after = value(docs[-1]["fields"]["at"])

fill_settings(out)
with open("reports.jsonl", "w") as f:
    for r in out:
        f.write(json.dumps(r) + "\n")
kinds = {}
for r in out:
    kinds[r.get("kind")] = kinds.get(r.get("kind"), 0) + 1
print(f"since {since}: {len(out)} reports {kinds}, {len({r.get('install') for r in out})} installs")
