#!/usr/bin/env python3
"""Checks on the sample of the saved profile. Prints counts and usage metadata only.

Run: python3 -I check.py DATA.json
1. Message ids that appear in more than one transcript file of the sample (double counting).
2. The values of the usage fields that change the price: service_tier, speed, inference_geo.
Reads the transcripts of the design directories named in DATA.json. Read-only.
"""
import collections, glob, json, os, sys

ROOT = os.path.expanduser("~/.claude/projects")
data = json.load(open(sys.argv[1]))
runs = [r for r in data["runs"] if r["epic"] != "main"]
saved_start = {}
for r in runs:
    for a in r["agents"]:
        saved_start.setdefault(r["dir"], set()).update(x["ts"] for x in a["resp"])

where = collections.defaultdict(set)
usage = {}
fields = collections.Counter()
files = missing = 0
for r in runs:
    base = os.path.join(ROOT, r["dir"])
    paths = glob.glob(base + "/*.jsonl") + glob.glob(base + "/*/subagents/*.jsonl")
    if not paths:
        missing += 1
    for p in paths:
        files += 1
        for line in open(p):
            try:
                d = json.loads(line)
            except Exception:
                continue
            m = d.get("message") or {}
            if d.get("type") != "assistant" or not m.get("id") or d.get("timestamp") not in saved_start[r["dir"]]:
                continue
            where[m["id"]].add(p)
            u = m.get("usage") or {}
            usage[m["id"]] = (m.get("model"), u)
for model, u in usage.values():
    for k in ("service_tier", "speed", "inference_geo"):
        fields[(model, k, str(u.get(k)))] += 1
dup = {k: v for k, v in where.items() if len(v) > 1}
print("runs", len(runs), "runs with no transcript left", missing, "files", files, "message ids", len(where))
print("message ids in more than one file:", len(dup))
for k, n in sorted(fields.items()):
    print("usage field", k, n)
