#!/usr/bin/env python3
"""Old and new prices side by side. Prints Markdown tables, numbers only.

Run: python3 -I compare.py DATA.json DATA-repriced.json
"""
import collections, json, statistics, sys
from datetime import datetime

med = statistics.median
old, new = (json.load(open(p)) for p in sys.argv[1:3])
PR = new["prices"]
STEPS = ("writer", "spec", "main:spec", "review", "re-review", "main:review+grilling", "main:create-tickets", "amend")
FROZEN = ("back-fwd-nav", "deliver-primitive")


def phase(t, ev):
    """Same rule as phase_split in analyze.py."""
    ct, br, rv, sp = (ev.get(k) for k in ("ct", "branch", "review", "spec"))
    if ct and t >= ct and (not br or t <= br):
        return "create-tickets"
    if ct and br and t > br:
        return "post"
    if rv and t >= rv and (not ct or t < ct):
        return "review+grilling"
    if sp and t >= sp and (not rv or t < rv):
        return "spec"
    return "pre-spec"


def load(data):
    """One dict per run: epic, tickets, writers and the (step, response) pairs in scope."""
    out = []
    for r in data["runs"]:
        if r["epic"] == "main":
            continue
        ev = {}
        for a in r["agents"]:
            for k, v in (a.get("ev") or {}).items():
                if v and (ev.get(k) is None or v < ev[k]):
                    ev[k] = v
        rows = []
        for a in r["agents"]:
            for x in a["resp"]:
                if a["kind"] == "main":
                    s = "main:" + phase(x["ts"], ev)
                else:
                    s = a["kind"]
                if s in STEPS:
                    rows.append((s, x))
        out.append(dict(epic=r["epic"], tickets=(r["tickets"] or [None])[0], writers=[a for a in r["agents"] if a["kind"] == "writer"], agents=r["agents"], rows=rows))
    return out


O, N = load(old), load(new)
total = lambda runs, step=None: sum(x["cost"] for r in runs for s, x in r["rows"] if step in (None, s))
to, tn = total(O), total(N)
print("## Totals per step (39 runs)")
print("| Step | old $ | old share | new $ | new share | new/old | old median per run | new median per run |")
print("|---|---|---|---|---|---|---|---|")
for s in STEPS:
    per = [[sum(x["cost"] for k, x in r["rows"] if k == s) for r in R if any(k == s for k, _ in r["rows"])] for R in (O, N)]
    a, b = total(O, s), total(N, s)
    print("| %s | %.0f | %.1f%% | %.0f | %.1f%% | %.2f | %.2f | %.2f |" % (s, a, 100 * a / to, b, 100 * b / tn, b / a, med(per[0]), med(per[1])))
per = [[sum(x["cost"] for _, x in r["rows"]) for r in R] for R in (O, N)]
print("| all | %.0f | 100%% | %.0f | 100%% | %.2f | %.2f | %.2f |" % (to, tn, tn / to, med(per[0]), med(per[1])))

print()
print("## Totals per step and model")
print("| Step | model | resp | uncached in M | CW 5m M | CW 1h M | CR M | out M | old $ | new $ |")
print("|---|---|---|---|---|---|---|---|---|---|")
pairs = [(s, xo, xn) for ro, rn in zip(O, N) for (s, xo), (_, xn) in zip(ro["rows"], rn["rows"])]
g = collections.defaultdict(collections.Counter)
for s, xo, xn in pairs:
    for key in ((s, xn["model"]), ("all", xn["model"])):
        c = g[key]
        c["n"] += 1
        c["in"] += xn["in_"]; c["w1"] += xn["cw1h"]; c["w5"] += xn["cw"] - xn["cw1h"]; c["cr"] += xn["cr"]; c["out"] += xn["out"]
        c["old"] += xo["cost"]; c["new"] += xn["cost"]
for s in STEPS + ("all",):
    for (k, m), c in sorted(g.items()):
        if k == s and m != "none":
            print("| %s | %s | %d | %.3f | %.2f | %.2f | %.1f | %.2f | %.2f | %.2f |" % (s, m, c["n"], c["in"] / 1e6, c["w5"] / 1e6, c["w1"] / 1e6, c["cr"] / 1e6, c["out"] / 1e6, c["old"], c["new"]))

print()
print("## Share by token kind (all steps)")
kinds = collections.Counter()
for s, xo, x in pairs:
    if x["model"] in ("opus", "sonnet"):
        p = PR[x["model"]]
        kinds["output"] += x["out"] * p[1]; kinds["cache read"] += x["cr"] * p[2]
        kinds["cache write 5m"] += (x["cw"] - x["cw1h"]) * p[3]; kinds["cache write 1h"] += x["cw1h"] * p[4]; kinds["uncached input"] += x["in_"] * p[0]
for k, v in kinds.most_common():
    print("- %s: $%.0f (%.0f%%)" % (k, v / 1e6, 100 * v / 1e6 / tn))

print()
print("## Frozen specs: their original runs at new prices (in-scope steps)")
print("| epic | tickets | old $ | new $ | new $ per ticket | writers new $ |")
print("|---|---|---|---|---|---|")
for ro, rn in zip(O, N):
    if rn["epic"] in FROZEN:
        a = sum(x["cost"] for _, x in ro["rows"]); b = sum(x["cost"] for _, x in rn["rows"])
        print("| %s | %s | %.2f | %.2f | %.2f | %.2f |" % (rn["epic"], rn["tickets"], a, b, b / rn["tickets"], sum(x["cost"] for s, x in rn["rows"] if s == "writer")))
print("(better-code-review ran no writer subagents, so it is not in the sample)")
priced = [(r, sum(x["cost"] for _, x in r["rows"])) for r in N if r["tickets"]]
for lab, lo, hi in (("small (3-9 tickets)", 3, 9), ("medium (10-14)", 10, 14), ("large (22-28)", 22, 28)):
    v = [c for r, c in priced if lo <= r["tickets"] <= hi]
    print("- runs of size %s: %d, median new $%.2f" % (lab, len(v), med(v)))
rate = med([c / r["tickets"] for r, c in priced])
orate = med([sum(x["cost"] for _, x in r["rows"]) / r["tickets"] for r in O if r["tickets"]])
for n in (41, 42):
    print("- %d tickets at the median cost per ticket: old $%.0f, new $%.0f" % (n, n * orate, n * rate))

print()
print("## Derived figures for the waste list")
for lab, R, data in (("old", O, old), ("new", N, new)):
    P = data.get("prices") or {"sonnet": (3, 15, 0.3, 3.75, 6)}
    cr, w5 = P["sonnet"][2], P["sonnet"][3]
    W = [a for r in R for a in r["writers"]]
    wc = sum(x["cost"] for a in W for x in a["resp"])
    big = sum(x["cost"] for a in W for x in a["resp"] if x["ctx"] >= 150_000)
    base = sum(a["resp"][0]["ctx"] * len(a["resp"]) for a in W) * cr / 1e6
    first = [a["resp"][0]["ctx"] for a in W]
    lean = base * (1 - 10_000 / med(first))
    lean_cw = sum(max(f - 10_000, 0) for f in first) * w5 / 1e6
    t = total(R)
    print("- %s: writers $%.2f; calls above 150K $%.2f (%.1f%% of all); startup re-read $%.2f (%.1f%% of all); lean 10K start saves $%.2f (%.1f%%) of re-reads, up to $%.2f (%.1f%%) if the whole first-call gap were also a saved cache write" % (lab, wc, big, 100 * big / t, base, 100 * base / t, lean, 100 * lean / t, lean + lean_cw, 100 * (lean + lean_cw) / t))

print()
print("## Second review on the worker model (re-review tokens priced at both models)")
def at(x, p):
    return (x["in_"] * p[0] + x["out"] * p[1] + x["cr"] * p[2] + (x["cw"] - x["cw1h"]) * p[3] + x["cw1h"] * p[4]) / 1e6
for step in ("review", "re-review"):
    A = [a for r in N for a in r["agents"] if a["kind"] == step]
    o = [sum(at(x, PR["opus"]) for x in a["resp"]) for a in A]
    s = [sum(at(x, PR["sonnet"]) for x in a["resp"]) for a in A]
    d = [i - j for i, j in zip(o, s)]
    print("- %s: %d agents, median at Opus $%.2f, at Sonnet $%.2f, median saving $%.2f, mean saving $%.2f" % (step, len(A), med(o), med(s), med(d), statistics.mean(d)))
