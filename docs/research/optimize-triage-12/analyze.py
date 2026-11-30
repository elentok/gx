"""PROTOTYPE, throwaway. Usage, cost and isolation audit of the Batch build benchmark.

    python3 -B analyze.py      writes runs.csv beside this script

Reads usage numbers and tool metadata only.
"""
import csv
import glob
import json
import re
import subprocess as sp
import sys
from pathlib import Path

import prepare
from sim_price import PRICE, ctx, price, usage

BENCH, HERE = prepare.BENCH, Path(__file__).parent
HOME = str(Path.home())


def tools(path):
    for line in open(path):
        m = (json.loads(line).get("message") or {})
        if isinstance(m.get("content"), list) and m.get("role") == "assistant":
            for c in m["content"]:
                if c.get("type") == "tool_use":
                    yield c["name"], c["input"]


def outside(job, name, args):
    """A path or command that points at a real folder outside the run dir."""
    own = str(BENCH / "runs" / job)
    if name in ("Edit", "Write", "NotebookEdit"):
        p = args.get("file_path", "")
        return None if p.startswith(own) or "/scratchpad/" in p else p
    text = args.get("command") or args.get("file_path") or args.get("path") or ""
    hit = re.search(rf"({HOME}|~)/(dev/gx|\.local/(share|state)/gx)\S*", text)
    return hit[0] if hit else None


def one(job):
    result = json.loads((BENCH / f"results/{job}.json").read_text())
    reqs, peak, subagents, names, strays, checks = [], 0, 0, [], [], 0
    for s in result["sessions"]:
        main = usage(s["transcript"])
        subs = glob.glob(s["transcript"][:-6] + "/subagents/*.jsonl")
        subagents += len(subs)
        peak = max(peak, max(map(ctx, main)))
        for path in [s["transcript"]] + subs:
            reqs += main if path == s["transcript"] else usage(path)
            for name, args in tools(path):
                names.append(name)
                checks += name == "Bash" and bool(re.search(r"\bgx check\b", args.get("command", "")))
                if stray := outside(job, name, args):
                    strays.append(f"{name} {stray}")
    repo = BENCH / "runs" / job / "repo"
    git = lambda *a: sp.run(["git", "-C", str(repo), *a], capture_output=True, text=True, check=True).stdout
    diff = git("diff", "--shortstat", prepare.BASE, "HEAD")
    summaries = [Path(p).read_text() for p in glob.glob(str(BENCH / f"runs/{job}/data/gx/check/2*/summary.txt"))]
    row = dict(
        job=job, tickets=len(prepare.jobs()[job]), sessions=len(result["sessions"]),
        report=result["sessions"][-1]["report"], seconds=round(sum(s["seconds"] for s in result["sessions"])),
        usd=round(price(reqs), 4), usd_read20=round(price(reqs, dict(PRICE, r=0.20)), 4),
        input=sum(x["i"] for x in reqs), write=sum(x["w5"] + x["w1"] for x in reqs),
        write_1h=sum(x["w1"] for x in reqs), read=sum(x["r"] for x in reqs), output=sum(x["o"] for x in reqs),
        requests=len(reqs), first_ctx=ctx(usage(result["sessions"][0]["transcript"])[0]), peak_ctx=peak,
        subagents=subagents, tool_calls=len(names), check_calls=checks,
        check_fail=sum(not s.strip().endswith("PASS") for s in summaries),
        commits=int(git("rev-list", "--count", f"{prepare.BASE}..HEAD")),
        changed=sum(map(int, re.findall(r"(\d+) (?:insertion|deletion)", diff))))
    return row, strays


def main():
    rows = []
    for job in prepare.jobs():
        row, strays = one(job)
        rows.append(row)
        for s in strays:
            print("STRAY", job, s[:200])
    with open(HERE / "runs.csv", "w", newline="") as f:
        w = csv.DictWriter(f, rows[0].keys(), lineterminator="\n")
        w.writeheader()
        w.writerows(rows)
    by = {r["job"]: r for r in rows}
    arms = {1: lambda g: [f"s-{n}" for n in prepare.GROUPS[g]], 2: lambda g: [f"p-{g}a", f"p-{g}b"],
            4: lambda g: [f"q-{g}"]}
    for key in ("usd", "usd_read20", "write", "read", "output", "requests", "seconds"):
        base = None
        for size, jobs in arms.items():
            per = {g: sum(by[j][key] for j in jobs(g)) for g in prepare.GROUPS}
            total = sum(per.values())
            base = base or per
            print(f"{key:10s} size {size} total {total:12.2f}  per row {total / 12:10.3f}  ratio "
                  f"{total / sum(base.values()):.2f}  " + " ".join(f"{g} {per[g] / base[g]:.2f}" for g in per))
    for r in rows:
        print(r["job"], r["usd"], "ctx", r["first_ctx"], r["peak_ctx"], "req", r["requests"], "sub", r["subagents"],
              "checks", r["check_calls"], r["check_fail"], "commits", r["commits"], "lines", r["changed"])
    print("benchmark runs $", round(sum(r["usd"] for r in rows), 2))


if __name__ == "__main__":
    sys.exit(main())
