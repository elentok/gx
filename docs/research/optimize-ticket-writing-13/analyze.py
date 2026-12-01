#!/usr/bin/env python3
# pyright: reportConstantRedefinition=false
"""Aggregate the extract.py output into the tables of the token-profile findings.

Run: python3 -I analyze.py DATA.json   (prints Markdown tables; numbers only)

Copy of ../optimize-ticket-writing-01/analyze.py. Prices now come from the data file
(reprice.py writes them). A file from extract.py has none and gets the old prices. The other edits
only satisfy the type checkers.
"""
import json, sys, re, statistics, collections
from datetime import datetime
from typing import Any

D = json.load(open(sys.argv[1]))
CPT = D["chars_per_token"]
PR = D.get("prices") or {"opus": (15, 75, 1.5, 18.75, 30), "sonnet": (3, 15, 0.3, 3.75, 6)}
S_OUT, S_CR, S_CW = PR["sonnet"][1], PR["sonnet"][2], PR["sonnet"][3]  # writers are all Sonnet


def ts(s):
    return datetime.fromisoformat(s.replace("Z", "+00:00"))


def med(v):
    return statistics.median(v) if v else 0


def mean(v):
    return sum(v) / len(v) if v else 0


def pc(v, q):
    v = sorted(v)
    return v[min(len(v) - 1, int(q * len(v)))] if v else 0


runs = [r for r in D["runs"] if r["epic"] != "main"]
M = 1e6


def tot(resp):
    return dict(n=len(resp), inp=sum(r["in_"] for r in resp), cw=sum(r["cw"] for r in resp), cr=sum(r["cr"] for r in resp), out=sum(r["out"] for r in resp), cost=sum(r["cost"] for r in resp))


def phase_split(run):
    """Split main-session responses of one run into phases by timestamp."""
    mains = [a for a in run["agents"] if a["kind"] == "main"]
    ev = {k: None for k in ("spec", "review", "ct", "branch")}
    for a in mains:
        for k in ev:
            v = a["ev"].get(k)
            if v and (ev[k] is None or v < ev[k]):
                ev[k] = v
    out = collections.defaultdict(list)
    for a in mains:
        for r in a["resp"]:
            t = r["ts"]
            if ev["ct"] and t >= ev["ct"] and (not ev["branch"] or t <= ev["branch"]):
                ph = "create-tickets"
            elif ev["ct"] and ev["branch"] and t > ev["branch"]:
                ph = "post"
            elif ev["review"] and t >= ev["review"] and (not ev["ct"] or t < ev["ct"]):
                ph = "review+grilling"
            elif ev["spec"] and t >= ev["spec"] and (not ev["review"] or t < ev["review"]):
                ph = "spec"
            else:
                ph = "pre-spec"
            out[ph].append(r)
    return out, ev, mains


def person_wait(mains, lo, hi):
    """Seconds between an assistant turn and the next real person message inside [lo, hi]."""
    w = 0
    for a in mains:
        rts = sorted(a["resp_ts"])
        import bisect
        for (t, n, angle) in a["users"]:
            if angle or n < 3 or t < lo or t > hi:
                continue
            i = bisect.bisect_left(rts, t) - 1
            if i >= 0:
                g = (ts(t) - ts(rts[i])).total_seconds()
                if g > 20:
                    w += g
    return w


rows = collections.defaultdict(list)  # step -> list of dict per agent or per run phase
per_run = []
for run in runs:
    ph, ev, mains = phase_split(run)
    rec = dict(epic=run["epic"], tickets=(run["tickets"] or [None])[0], nwriters=0, agents=run["agents"])
    for a in run["agents"]:
        if a["kind"] in ("main", "other"):
            continue
        rows[a["kind"]].append(a)
    for k, resp in ph.items():
        t = tot(resp)
        t["epic"] = run["epic"]
        rows["main:" + k].append(t)
    # wall of main phases: first to last response, minus person waits
    for k in ("spec", "review+grilling", "create-tickets"):
        rs = ph.get(k, [])
        if rs:
            lo, hi = min(r["ts"] for r in rs), max(r["ts"] for r in rs)
            span = (ts(hi) - ts(lo)).total_seconds()
            pw = person_wait(mains, lo, hi)
            rows["wall:" + k].append(dict(span=span, person=pw, active=max(0, span - pw)))
    per_run.append((run, ph, ev, mains))


def agg_agents(lst):
    ag: dict[str, Any] = {"n": len(lst)}
    ag["resp"] = [a["responses"] for a in lst]
    ag["calls"] = [a["tool_calls"] for a in lst]
    ag["wall"] = [a["wall"] for a in lst]
    t = [tot(a["resp"]) for a in lst]
    for k in ("inp", "cw", "cr", "out", "cost"):
        ag[k] = [x[k] for x in t]
    return ag


def line(name, ag):
    return "| %s | %d | %.0f | %.0f | %.0f | %.0f | %.2f | %.2f | %.3f | %.3f | %.2f |" % (
        name, ag["n"], med(ag["wall"]), med(ag["resp"]), med(ag["calls"]), med(ag["inp"]),
        med(ag["cw"]) / M, med(ag["cr"]) / M, med(ag["out"]) / M, med(ag["cost"]), sum(ag["cost"]))


print("## Per-step table (median per agent; last column is the total over all runs)")
print("| Step / agent | n | wall s | resp | calls | uncached in | CW M | CR M | out M | cost $ | total $ |")
print("|---|---|---|---|---|---|---|---|---|---|---|")
for k in ("spec", "review", "re-review", "amend", "draft", "writer"):
    if rows[k]:
        print(line(k, agg_agents(rows[k])))
print()
print("## Main session by phase (per run, median; wall = span minus person waits)")
print("| Phase | runs | resp | uncached in | CW M | CR M | out M | cost $ | total $ | span s | person s | active s |")
print("|---|---|---|---|---|---|---|---|---|---|---|---|")
for k in ("pre-spec", "spec", "review+grilling", "create-tickets", "post"):
    L = rows["main:" + k]
    if not L:
        continue
    w = rows.get("wall:" + k, [])
    print("| %s | %d | %.0f | %.0f | %.2f | %.2f | %.3f | %.2f | %.2f | %.0f | %.0f | %.0f |" % (
        k, len(L), med([x["n"] for x in L]), med([x["inp"] for x in L]), med([x["cw"] for x in L]) / M, med([x["cr"] for x in L]) / M,
        med([x["out"] for x in L]) / M, med([x["cost"] for x in L]), sum(x["cost"] for x in L),
        med([x["span"] for x in w]), med([x["person"] for x in w]), med([x["active"] for x in w])))

# ---- main tool calls by kind in create-tickets
print()
print("## Tool commands by kind (sum over runs; Bash segments, not calls)")
for label, sel in (("spec agents", rows["spec"]), ("review agents", rows["review"] + rows["re-review"]), ("amend agents", rows["amend"]), ("draft agents", rows["draft"]), ("writers", rows["writer"])):
    ck = collections.Counter()
    tc = collections.Counter()
    for a in sel:
        ck.update(a["cmd_kinds"])
        tc.update(a["tools"])
    print("- %s (%d agents): tools %s; commands %s" % (label, len(sel), dict(tc.most_common()), dict(ck.most_common())))
# main create-tickets calls
ck = collections.Counter(); tc = collections.Counter()
for run, ph, ev, mains in per_run:
    if not ev["ct"]:
        continue
    for a in mains:
        for c in a["cm"]:
            if c["ts"] >= ev["ct"] and (not ev["branch"] or c["ts"] <= ev["branch"]):
                tc[c["name"]] += 1
                ck.update(c["kinds"])
print("- main create-tickets: tools %s; commands %s" % (dict(tc.most_common()), dict(ck.most_common())))

# ---- writers deep dive
W = rows["writer"]
print()
print("## Writers (%d)" % len(W))
firsts = [a["resp"][0]["ctx"] for a in W if a["resp"]]
lasts = [a["resp"][-1]["ctx"] for a in W if a["resp"]]
growth = [(a["resp"][-1]["ctx"] - a["resp"][0]["ctx"]) / max(1, len(a["resp"]) - 1) for a in W if len(a["resp"]) > 1]
print("first ctx: median %.0f (p10 %.0f, p90 %.0f); last ctx: median %.0f (p90 %.0f); growth per call: median %.0f" % (med(firsts), pc(firsts, .1), pc(firsts, .9), med(lasts), pc(lasts, .9), med(growth)))
buckets = [(0, 30e3), (30e3, 60e3), (60e3, 100e3), (100e3, 150e3), (150e3, 1e9)]
bc = collections.Counter(); bn = collections.Counter(); bcr = collections.Counter(); bcw = collections.Counter(); bo = collections.Counter()
half_cost = 0; allc = 0; third = 0; last_calls = 0
for a in W:
    n = len(a["resp"])
    for i, r in enumerate(a["resp"]):
        for j, (lo, hi) in enumerate(buckets):
            if lo <= r["ctx"] < hi:
                bc[j] += r["cost"]; bn[j] += 1; bcr[j] += r["cr"]; bcw[j] += r["cw"]; bo[j] += r["out"]
        allc += r["cost"]
        if i >= n / 2:
            half_cost += r["cost"]
        if i >= 2 * n / 3:
            third += r["cost"]
print("cost by context size of the call:")
print("| ctx | calls | share of calls | cost $ | share of cost | CR M | CW M | out K |")
print("|---|---|---|---|---|---|---|---|")
tn = sum(bn.values())
for j, (lo, hi) in enumerate(buckets):
    print("| %s | %d | %.0f%% | %.2f | %.0f%% | %.1f | %.2f | %.0f |" % ("%dK-%s" % (lo / 1e3, "up" if hi > 1e8 else "%dK" % (hi / 1e3)), bn[j], 100 * bn[j] / tn, bc[j], 100 * bc[j] / allc, bcr[j] / M, bcw[j] / M, bo[j] / 1e3))
print("cost share of the last half of each writer's calls: %.0f%%; last third: %.0f%%" % (100 * half_cost / allc, 100 * third / allc))
print("writer wall: median %.0f s, p90 %.0f s, max %.0f s" % (med([a["wall"] for a in W]), pc([a["wall"] for a in W], .9), max(a["wall"] for a in W)))
print("writer responses: median %.0f, p90 %.0f; tool calls median %.0f; bash calls median %.0f" % (med([a["responses"] for a in W]), pc([a["responses"] for a in W], .9), med([a["tool_calls"] for a in W]), med([a["bash_calls"] for a in W])))
# per-call time
gaps = []
for a in W:
    rt = [ts(r["ts"]) for r in a["resp"]]
    gaps += [(rt[i + 1] - rt[i]).total_seconds() for i in range(len(rt) - 1)]
print("seconds between responses (writers): median %.1f, mean %.1f" % (med(gaps), mean(gaps)))
# writers: tokens per output share
T = tot([r for a in W for r in a["resp"]])
print("writer totals: resp %d, in %d, CW %.1fM, CR %.1fM, out %.2fM, cost $%.0f" % (T["n"], T["inp"], T["cw"] / M, T["cr"] / M, T["out"] / M, T["cost"]))

def comp(sel):
    c = collections.Counter()
    for a in sel:
        p = PR["opus"] if any("opus" in m for m in a["models"]) else PR["sonnet"]
        for r in a["resp"]:
            c["input"] += r["in_"] * p[0] / M
            c["output"] += r["out"] * p[1] / M
            c["cache read"] += r["cr"] * p[2] / M
            w1 = r["cw1h"]; w5 = r["cw"] - w1
            c["cache write"] += (max(w5, 0) * p[3] + w1 * p[4]) / M
    return c
print()
print("## Cost by token kind (list price)")
print("| group | input $ | output $ | cache read $ | cache write $ | total $ | cache read share |")
print("|---|---|---|---|---|---|---|")
for lab, sel in (("writers", W), ("spec agents", rows["spec"]), ("review agents", rows["review"] + rows["re-review"])):
    if sel is None:
        c = collections.Counter()
        for run, ph, ev, mains in per_run:
            p = PR["opus"] if any("opus" in m for a in mains for m in a["models"]) else PR["sonnet"]
            for r in ph.get("create-tickets", []):
                c["input"] += r["in_"] * p[0] / M; c["output"] += r["out"] * p[1] / M; c["cache read"] += r["cr"] * p[2] / M
                w1 = r["cw1h"]; c["cache write"] += (max(r["cw"] - w1, 0) * p[3] + w1 * p[4]) / M
    else:
        c = comp(sel)
    t = sum(c.values())
    print("| %s | %.0f | %.0f | %.0f | %.0f | %.0f | %.0f%% |" % (lab, c["input"], c["output"], c["cache read"], c["cache write"], t, 100 * c["cache read"] / t))
print()
print("## Models and context per agent kind")
print("| kind | agents | models | first ctx median | last ctx median | last ctx p90 | mean ctx per response |")
print("|---|---|---|---|---|---|---|")
for k in ("spec", "review", "re-review", "amend", "writer"):
    L = [a for a in rows[k] if a["resp"]]
    ms = collections.Counter(m for a in L for m in a["models"])
    print("| %s | %d | %s | %.0f | %.0f | %.0f | %.0f |" % (k, len(L), dict(ms), med([a["resp"][0]["ctx"] for a in L]), med([a["resp"][-1]["ctx"] for a in L]), pc([a["resp"][-1]["ctx"] for a in L], .9), mean([mean([r["ctx"] for r in a["resp"]]) for a in L])))
mm = collections.Counter(m for run, ph, ev, mains in per_run for a in mains for m in a["models"])
print("main sessions models: %s" % dict(mm))
print()
print("## Writer time split (sum over all writers)")
lat = sum(c["lat"] for a in W for c in a["cm"])
wallsum = sum(a["wall"] for a in W)
print("wall sum %.0f s; tool time %.0f s (%.0f%%); model time %.0f s (%.0f%%)" % (wallsum, lat, 100 * lat / wallsum, wallsum - lat, 100 * (wallsum - lat) / wallsum))
bylat = collections.Counter()
for a in W:
    for c in a["cm"]:
        k = next((x for x in c["kinds"] if x not in ("cd", "shell")), c["name"])
        bylat[k] += c["lat"]
print("tool time by first command kind: %s" % {k: round(v) for k, v in bylat.most_common(8)})
print("draft output (gx tickets draft) chars per run: median %.0f; plan text written to scratch chars: median %.0f" % (med([r["draft_chars"] for r in runs]), med([r["plan_chars"] for r in runs])))

print()
print("## Per-run wall of subagents (sum over a run's agents of that kind; median over runs)")
for k in ("spec", "review", "re-review", "amend"):
    v = [sum(a["wall"] for a in run["agents"] if a["kind"] == k) for run, ph, ev, mains in per_run]
    v = [x for x in v if x]
    print("- %s: %d runs, median %.0f s, p90 %.0f s" % (k, len(v), med(v), pc(v, .9)))
dist = []; rpf = []
for a in W:
    c = collections.Counter(rd["p"] for rd in a["reads"] if rd["bucket"] not in ("skill:gx-to-tickets", "skill:other"))
    if c:
        dist.append(len(c)); rpf.append(sum(c.values()) / len(c))
print("writers: distinct files read per writer median %.0f, reads per distinct file median %.1f (p90 %.1f)" % (med(dist), med(rpf), pc(rpf, .9)))
sedn = sum(a["cmd_kinds"].get("sed-n", 0) for a in W); cats = sum(a["cmd_kinds"].get("cat", 0) for a in W); rgs = sum(a["cmd_kinds"].get("rg", 0) for a in W)
allk = sum(sum(a["cmd_kinds"].values()) for a in W)
print("writer commands: rg %d, sed-n %d, cat %d of %d total (%.0f%% exploration)" % (rgs, sedn, cats, allk, 100 * (rgs + sedn + cats) / allk))
# ---- cost by component, all pipeline
print()
print("## Pipeline cost per run")
tot_by = collections.defaultdict(float)
pr_rows = []
for run, ph, ev, mains in per_run:
    c = collections.defaultdict(float)
    for a in run["agents"]:
        if a["kind"] in ("spec", "review", "re-review", "amend", "draft", "writer"):
            c[a["kind"]] += sum(r["cost"] for r in a["resp"])
    for k, rs in ph.items():
        c["main:" + k] += sum(r["cost"] for r in rs)
    c["total_in_scope"] = sum(v for k, v in c.items() if k not in ("main:pre-spec", "main:post", "total_in_scope"))
    nw = sum(1 for a in run["agents"] if a["kind"] == "writer")
    c["nw"] = nw
    c["tickets"] = (run["tickets"] or [None])[0] or 0
    c["epic"] = run["epic"]
    # create-tickets total
    c["ct_total"] = c["main:create-tickets"] + c["writer"] + c["draft"]
    # time: writer phase span
    ws = [a for a in run["agents"] if a["kind"] == "writer"]
    if ws:
        c["writer_span"] = (ts(max(a["end"] for a in ws)) - ts(min(a["start"] for a in ws))).total_seconds()
        c["writer_max_wall"] = max(a["wall"] for a in ws)
    pr_rows.append(c)
    for k, v in c.items():
        if isinstance(v, float):
            tot_by[k] += v
print("totals over %d runs: " % len(pr_rows) + ", ".join("%s $%.0f" % (k, v) for k, v in sorted(tot_by.items(), key=lambda x: -x[1]) if k not in ("nw", "tickets", "writer_span", "writer_max_wall")))
inscope = tot_by["total_in_scope"]
print("share of in-scope cost (spec..create-tickets):")
for k in ("spec", "main:spec", "review", "re-review", "amend", "main:review+grilling", "main:create-tickets", "draft", "writer"):
    print("  %s: %.1f%%" % (k, 100 * tot_by[k] / inscope))
print("median per run: " + ", ".join("%s $%.2f" % (k, med([c[k] for c in pr_rows if k in c])) for k in ("spec", "main:spec", "review", "re-review", "main:review+grilling", "main:create-tickets", "writer", "total_in_scope", "ct_total")))
print("median ticket count %.0f, median writers %.0f; writer-phase span median %.0f s, p90 %.0f s; slowest writer median %.0f s" % (med([c["tickets"] for c in pr_rows if c["tickets"]]), med([c["nw"] for c in pr_rows]), med([c["writer_span"] for c in pr_rows if "writer_span" in c]), pc([c["writer_span"] for c in pr_rows if "writer_span" in c], .9), med([c["writer_max_wall"] for c in pr_rows if "writer_max_wall" in c])))

# per ticket
print()
print("## Cost per published ticket (content tickets, i.e. without parent, excluding verify and code-review)")
pt = [c for c in pr_rows if c["tickets"]]
print("runs with a ticket count: %d" % len(pt))
for key, lab in (("writer", "writers"), ("ct_total", "create-tickets (main + writers + drafts)"), ("total_in_scope", "whole pipeline spec..create-tickets")):
    v = [c[key] / c["tickets"] for c in pt]
    print("- %s per ticket: median $%.2f, p10 $%.2f, p90 $%.2f" % (lab, med(v), pc(v, .1), pc(v, .9)))
print("| tickets | runs | writers $/ticket | create-tickets $/ticket | writer span s | writer $ per writer |")
print("|---|---|---|---|---|---|")
for lo, hi in ((0, 20), (20, 28), (28, 36), (36, 100)):
    S = [c for c in pt if lo <= c["tickets"] < hi]
    if S:
        print("| %d-%d | %d | %.2f | %.2f | %.0f | %.2f |" % (lo, hi - 1, len(S), med([c["writer"] / c["tickets"] for c in S]), med([c["ct_total"] / c["tickets"] for c in S]), med([c.get("writer_span", 0) for c in S]), med([c["writer"] / c["nw"] for c in S])))
xs = [c["tickets"] for c in pt]; ys = [c["writer"] for c in pt]
mx, my = mean(xs), mean(ys)
b = sum((x - mx) * (y - my) for x, y in zip(xs, ys)) / sum((x - mx) ** 2 for x in xs)
cor = sum((x - mx) * (y - my) for x, y in zip(xs, ys)) / (sum((x - mx) ** 2 for x in xs) * sum((y - my) ** 2 for y in ys)) ** .5
print("writer cost vs ticket count: slope $%.2f per ticket, intercept $%.2f, r=%.2f" % (b, my - b * mx, cor))
ys2 = [c["writer_span"] for c in pt if "writer_span" in c]; xs2 = [c["tickets"] for c in pt if "writer_span" in c]
mx2, my2 = mean(xs2), mean(ys2)
b2 = sum((x - mx2) * (y - my2) for x, y in zip(xs2, ys2)) / sum((x - mx2) ** 2 for x in xs2)
cor2 = sum((x - mx2) * (y - my2) for x, y in zip(xs2, ys2)) / (sum((x - mx2) ** 2 for x in xs2) * sum((y - my2) ** 2 for y in ys2)) ** .5
print("writer-phase span vs ticket count: slope %.0f s per ticket, r=%.2f" % (b2, cor2))
wc = collections.Counter(c["nw"] for c in pr_rows)
print("writer counts per run: %s" % dict(sorted(wc.items())))
for n in sorted(wc):
    S = [c for c in pt if c["nw"] == n]
    if S:
        print("  %d writers: %d runs, writers $/ticket median %.2f, span median %.0f s" % (n, len(S), med([c["writer"] / c["tickets"] for c in S]), med([c.get("writer_span", 0) for c in S])))

# ---- reads and duplicates
print()
print("## Reads by writers")
bk = collections.Counter(); bkt = collections.Counter(); bkcarry = collections.Counter(); bkm = collections.Counter(); bkmt = collections.Counter()
allreads = 0
def est_tokens(ch):
    return ch / CPT
carry_total = 0
for a in W:
    n = a["responses"]
    p = PR["opus"] if any("opus" in m for m in a["models"]) else PR["sonnet"]
    for rd in a["reads"]:
        b = rd["bucket"]
        bk[b] += 1
        tk = est_tokens(rd["chars"])
        bkt[b] += tk
        later = max(0, n - rd["msg"] - 1)
        carry = tk * (p[3] + p[2] * later) / M
        bkcarry[b] += carry
        carry_total += carry
        if rd["mentioned"]:
            bkm[b] += 1; bkmt[b] += tk
        allreads += 1
wcost = T["cost"]
growth_tot = sum(a_["resp"][-1]["ctx"] - a_["resp"][0]["ctx"] for a_ in W if a_["resp"])
readtok_tot = sum(est_tokens(rd["chars"]) for a_ in W for rd in a_["reads"])
base_cost = sum(a_["resp"][0]["ctx"] * len(a_["resp"]) * S_CR / M for a_ in W if a_["resp"])
print("writer context growth total %.1fM tokens; est tokens of read results %.1fM (%.0f%% of growth, estimate is an upper bound: multi-command results are counted for each file)" % (growth_tot / M, readtok_tot / M, 100 * readtok_tot / growth_tot))
print("startup context (first call, ~%.0fK tokens) re-read on every later call: cache-read cost $%.0f = %.0f%% of writer cost" % (med([a_["resp"][0]["ctx"] for a_ in W]) / 1e3, base_cost, 100 * base_cost / T["cost"]))
print("chars per token (measured median of context growth over result size): %.2f" % CPT)
print("| bucket | reads | est result tokens (K) | est carry cost $ | share of writer cost | mentioned in plan/draft output (reads) |")
print("|---|---|---|---|---|---|")
scale = min(1.0, growth_tot / readtok_tot)
print("(carry cost scaled by %.2f to cap read tokens at the measured growth: $%.0f = %.0f%% of writer cost)" % (scale, carry_total * scale, 100 * carry_total * scale / wcost))
for b, n in bk.most_common():
    print("| %s | %d | %.0f | %.2f | %.1f%% | %d (%.0f%%) |" % (b, n, bkt[b] / 1e3, bkcarry[b], 100 * bkcarry[b] / wcost, bkm[b], 100 * bkm[b] / n))
print("all writer reads: %d, est read-result tokens %.1fM, est carry cost $%.0f = %.0f%% of writer cost" % (allreads, sum(bkt.values()) / M, carry_total, 100 * carry_total / wcost))
code_b = ("code", "test files", "e2e files", "docs", "spec")
cm_reads = sum(bkm[b] for b in code_b); cm_all = sum(bk[b] for b in code_b)
cm_t = sum(bkmt[b] for b in code_b); ca_t = sum(bkt[b] for b in code_b)
print("reads of repo files (code, tests, e2e, docs, spec): %d, mentioned in plan/draft text: %d (%.0f%%); by est tokens %.0f%%" % (cm_all, cm_reads, 100 * cm_reads / cm_all, 100 * cm_t / ca_t))

# duplicates inside a run
print()
print("## Duplicate reads")
dup_total = 0; reads_total = 0; dup_tokens = 0; dup_carry = 0
filecount = collections.Counter(); filewriters = collections.Counter(); fileruns = collections.Counter(); filetok = collections.Counter()
maxdup = []
within = 0
for run, ph, ev, mains in per_run:
    ws = [a for a in run["agents"] if a["kind"] == "writer"]
    seen = collections.defaultdict(list)
    for wi, a in enumerate(ws):
        for rd in a["reads"]:
            if rd["bucket"] in ("skill:gx-to-tickets", "skill:other"):
                continue
            seen[rd["p"]].append((wi, rd["chars"], a, rd))
    for p, lst in seen.items():
        reads_total += len(lst)
        if len(lst) > 1:
            first = lst[0]
            for x in lst[1:]:
                dup_total += 1
                tk = est_tokens(x[1]); dup_tokens += tk
                a = x[2]; n = a["responses"]
                pp = PR["opus"] if any("opus" in m for m in a["models"]) else PR["sonnet"]
                dup_carry += tk * (pp[3] + pp[2] * max(0, n - x[3]["msg"] - 1)) / M
            filecount[p] += len(lst); fileruns[p] += 1
            filewriters[p] += len({x[0] for x in lst})
            filetok[p] += sum(est_tokens(x[1]) for x in lst)
            maxdup.append((len(lst), p, run["epic"]))
            if len({x[0] for x in lst}) < len(lst):
                within += len(lst) - len({x[0] for x in lst})
print("writer reads of repo files (skills excluded): %d; repeats of a file already read in the same run: %d (%.0f%%), est %.0fK tokens, est carry cost $%.0f (%.1f%% of writer cost)" % (reads_total, dup_total, 100 * dup_total / reads_total, dup_tokens / 1e3, dup_carry, 100 * dup_carry / wcost))
print("repeats inside one writer (same writer rereads own file): %d; repeats across different writers: %d" % (within, dup_total - within))
ex = 0; exn = 0; exrun = 0
for run, ph, ev, mains in per_run:
    seen = collections.Counter()
    for a in [x for x in run["agents"] if x["kind"] == "writer"]:
        for rd in a["reads"]:
            if rd["bucket"] in ("skill:gx-to-tickets", "skill:other"):
                continue
            seen[(a["label"], rd["p"], rd.get("rng"))] += 1
    ex += sum(v - 1 for v in seen.values() if v > 1)
    exn += sum(1 for v in seen.values())
print("exact same file and same line range read again by the same writer: %d of %d distinct (writer, file, range) reads" % (ex, exn))
maxdup.sort(reverse=True)
print("most-read single file in one run: %s" % ["%d x %s" % (n, p) for n, p, e in maxdup[:6]])
print("files read 5+ times in one run: %d; 9+ times: %d" % (sum(1 for n, p, e in maxdup if n >= 5), sum(1 for n, p, e in maxdup if n >= 9)))
print("top repeated files (reads in runs where >1 read; number of runs):")
for p, n in filecount.most_common(18):
    print("  %4d reads in %2d runs, ~%.0fK tokens  %s" % (n, fileruns[p], filetok[p] / 1e3, p))

# cross-agent overlap: spec / review / main-ct vs writers
print()
print("## Overlap with earlier agents (writer reads of a file that an earlier agent of the same run already read)")
res = collections.Counter(); rest = collections.Counter(); tokres = collections.Counter()
for run, ph, ev, mains in per_run:
    ws = [a for a in run["agents"] if a["kind"] == "writer"]
    sets = {}
    for kind in ("spec", "review", "re-review", "amend"):
        s = set()
        for a in run["agents"]:
            if a["kind"] == kind:
                s |= {rd["p"] for rd in a["reads"]}
        sets[kind] = s
    sets["spec+review"] = sets["spec"] | sets["review"] | sets["re-review"] | sets["amend"]
    s = set()
    for a in mains:
        s |= {rd["p"] for rd in a["reads"]}
    sets["main(all phases)"] = s
    # writers' own distinct files
    wdist = collections.defaultdict(set)
    for wi, a in enumerate(ws):
        for rd in a["reads"]:
            if rd["bucket"] in ("skill:gx-to-tickets", "skill:other", "plan/draft (scratch)"):
                continue
            wdist[wi].add(rd["p"])
            res["writer_distinct"] += 1
            tk = est_tokens(rd["chars"])
            rest["writer_tokens"] += tk
            for k, S in sets.items():
                if rd["p"] in S:
                    res[k] += 1; tokres[k] += tk
print("writer file reads (excl. skills, scratch plan files): %d, est %.0fK tokens" % (res["writer_distinct"], rest["writer_tokens"] / 1e3))
for k in ("spec", "review", "re-review", "amend", "spec+review", "main(all phases)"):
    print("  also read by %s agent(s) or session earlier in the run: %d reads (%.0f%%), est %.0fK tokens (%.0f%%)" % (k, res[k], 100 * res[k] / res["writer_distinct"], tokres[k] / 1e3, 100 * tokres[k] / rest["writer_tokens"]))

# ---- skill file reads
print()
print("## Skill file reads (gx-to-tickets SKILL.md and its linked files)")
tot_skill_tok = 0
sk = []
for run, ph, ev, mains in per_run:
    for a in mains + [x for x in run["agents"] if x["kind"] != "main"]:
        for rd in a["reads"]:
            if rd["bucket"] == "skill:gx-to-tickets":
                sk.append((a["kind"], rd["p"], est_tokens(rd["chars"]), rd["chars"], rd["via"], a["responses"] - rd["msg"] - 1, run["epic"], a["models"]))
by = collections.defaultdict(lambda: [0, 0, 0.0])
for kind, p, tk, ch, via, later, epic, models in sk:
    pp = PR["opus"] if any("opus" in m for m in models) else PR["sonnet"]
    carry = tk * (pp[3] + pp[2] * max(0, later)) / M
    f = re.sub(r".*gx-to-tickets/", "", p)
    k = (kind, f)
    by[k][0] += 1; by[k][1] += tk; by[k][2] += carry
print("| reader | file | reads | est tokens (K) | est carry cost $ |")
print("|---|---|---|---|---|")
for (kind, f), (n, tk, ca) in sorted(by.items(), key=lambda x: -x[1][2])[:14]:
    print("| %s | %s | %d | %.0f | %.2f |" % (kind, f, n, tk / 1e3, ca))
ctc = sum(sum(r["cost"] for r in rs) for run, ph, ev, mains in per_run for k, rs in ph.items() if k == "create-tickets")
skc = sum(v[2] for (kind, f), v in by.items() if kind == "main")
skw = sum(v[2] for (kind, f), v in by.items() if kind == "writer")
print("skill read carry cost: main sessions $%.2f (%.1f%% of main create-tickets cost $%.0f), writers $%.2f (%.1f%% of writer cost)" % (skc, 100 * skc / ctc, ctc, skw, 100 * skw / wcost))
print("runs where a writer read gx-to-tickets files: %d of %d" % (len({e for k, p, t, c, v, l, e, m in sk if k == "writer"}), len(per_run)))
pr_main = collections.defaultdict(float)
for k, p, t, c, v, l, e, m in sk:
    if k == "main":
        pr_main[e] += t
print("main-session gx-to-tickets reads: median est %.1fK tokens per run (all files), reads per run median %.1f" % (med(list(pr_main.values())) / 1e3, med([sum(1 for x in sk if x[0] == "main" and x[6] == e) for e in pr_main])))
sz = collections.Counter()

# ---- rule breaks
print()
print("## Commands that break repo rules")
rb = collections.Counter(); rbruns = collections.defaultdict(set); rbw = collections.Counter()
for run, ph, ev, mains in per_run:
    for a in run["agents"]:
        for k, n in a["breaks"].items():
            rb[(a["kind"], k)] += n; rbruns[(a["kind"], k)].add(run["epic"])
print("| agent kind | rule break | count | runs |")
print("|---|---|---|---|")
for (kind, k), n in sorted(rb.items(), key=lambda x: (x[0][1], -x[1])):
    print("| %s | %s | %d | %d |" % (kind, k, n, len(rbruns[(kind, k)])))
# per ticket distribution of Read vs Bash for writers
print()
print("## Writer tool mix")
tc = collections.Counter(); ck = collections.Counter()
for a in W:
    tc.update(a["tools"]); ck.update(a["cmd_kinds"])
n = len(W)
print("per writer (mean): tools %s" % {k: round(v / n, 1) for k, v in tc.most_common()})
print("per writer (mean): bash commands %s" % {k: round(v / n, 1) for k, v in ck.most_common()})

# ---- illustrative restart simulation and cache gaps
print()
print("## Writer restart simulation (illustrative upper bound, ignores lost knowledge)")
def sim(T):
    total = 0.0; restarts = 0
    for a_ in W:
        prev = 0.0
        sctx = 0.0
        base = a_["resp"][0]["ctx"]
        for i, r in enumerate(a_["resp"]):
            d = max(0, r["ctx"] - (a_["resp"][i - 1]["ctx"] if i else 0))
            if i == 0:
                total += (r["cr"] * S_CR + r["cw"] * S_CW + r["out"] * S_OUT) / M; sctx = r["ctx"]; continue
            if T and sctx > T:
                total += (base * S_CR + 5000 * S_CW) / M; sctx = base + 5000; restarts += 1
            total += (sctx * S_CR + d * S_CW + r["out"] * S_OUT) / M
            sctx += d
    return total, restarts
b0, _ = sim(None)
print("no restart (model of the cost): $%.0f (actual $%.0f)" % (b0, T["cost"]))
for t in (100e3, 150e3, 200e3):
    c, n = sim(t)
    print("restart above %dK: $%.0f (%.0f%% of modelled), %d restarts" % (t / 1e3, c, 100 * c / b0, n))
big = sum(1 for a_ in W for i in range(1, len(a_["resp"])) if (ts(a_["resp"][i]["ts"]) - ts(a_["resp"][i - 1]["ts"])).total_seconds() > 300)
print("writer response gaps above 5 minutes: %d of %d; cache writes at the 1-hour tier: %.0f%% of writer cache-write tokens" % (big, T["n"], 100 * sum(r["cw1h"] for a_ in W for r in a_["resp"]) / max(1, T["cw"])))
for lab, sel in (("spec", rows["spec"]), ("review", rows["review"] + rows["re-review"])):
    print("%s agents: 1-hour tier share of cache writes %.0f%%" % (lab, 100 * sum(r["cw1h"] for a_ in sel for r in a_["resp"]) / max(1, sum(r["cw"] for a_ in sel for r in a_["resp"]))))
