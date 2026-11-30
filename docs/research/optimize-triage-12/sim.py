"""Model batch cost from saved single-ticket usage. Reads usage numbers only.

Upper-cost model: ticket k of a batch repeats its own requests, but every request
also re-reads what tickets 1..k-1 added to the context, and only ticket 1 writes
the shared prefix. No shared exploration is assumed.
"""
import glob, json, os, random, re, statistics as st

base = os.path.expanduser("~/.local/share/gx/tickets/gx/.archive/follow-ups-2026-11-27/issues")
projects = os.path.expanduser("~/.claude/projects")
index = {os.path.basename(p)[:-6]: p for p in glob.glob(projects + "/*/*.jsonl")}


def usage(path):
    seen = {}
    for line in open(path):
        try:
            e = json.loads(line)
        except ValueError:
            continue
        m = e.get("message") or {}
        u = m.get("usage")
        if e.get("type") == "assistant" and u and m.get("id") and m.get("model") != "<synthetic>":
            seen[m["id"]] = (m["model"], u)
    out = []
    for model, u in seen.values():
        cc = u.get("cache_creation") or {}
        w1 = cc.get("ephemeral_1h_input_tokens", 0)
        out.append(dict(model=model, i=u.get("input_tokens", 0),
                        w5=u.get("cache_creation_input_tokens", 0) - w1, w1=w1,
                        r=u.get("cache_read_input_tokens", 0), o=u.get("output_tokens", 0)))
    return out


PRICE = dict(i=2.0, w5=2.5, w1=4.0, r=0.10, o=10.0)


def price(reqs, p=PRICE):
    return sum(x[k] * p[k] for x in reqs for k in p) / 1e6


def ctx(x):
    return x["i"] + x["w5"] + x["w1"] + x["r"]


tickets = []
for path in sorted(glob.glob(base + "/*.md")):
    head = open(path).read().split("\n---\n")[0]
    if "type: implement" not in head or "status: done" not in head or "actual_cost" not in head:
        continue
    ids = re.findall(r"session_ids:\n((?:\s+- .*\n?)+)", head)
    ids = re.findall(r"- (\S+)", ids[0]) if ids else []
    if len(ids) != 1 or ids[0] not in index:
        continue
    reqs = usage(index[ids[0]])
    if len(reqs) < 3:
        continue
    cost = float(re.search(r"actual_cost: (\S+)", head).group(1))
    tickets.append(dict(reqs=reqs, cost=cost, n=len(reqs), first=ctx(reqs[0]),
                        grow=max(map(ctx, reqs)) - ctx(reqs[0])))

models = {}
for t in tickets:
    for x in t["reqs"]:
        models[x["model"]] = models.get(x["model"], 0) + 1
print("tickets", len(tickets), "requests by model", models)
tot = {k: sum(x[k] for t in tickets for x in t["reqs"]) for k in PRICE}
print("tokens (M)", {k: round(v / 1e6, 2) for k, v in tot.items()})
print("list price", round(sum(price(t["reqs"]) for t in tickets), 1),
      "stored actual_cost", round(sum(t["cost"] for t in tickets), 1))
med = lambda k: st.median(t[k] for t in tickets)
print("median requests", med("n"), "first ctx", med("first"), "growth", med("grow"))


def batch(group):
    carried, peak, out = 0, 0, []
    for k, t in enumerate(group):
        for j, x in enumerate(t["reqs"]):
            y = dict(x)
            if k and j == 0:  # the shared prefix is already cached
                keep = y["r"]
                moved = min(y["w5"] + y["w1"], max(0, t["first"] - keep))
                for w in ("w5", "w1"):
                    take = min(y[w], moved)
                    y[w] -= take
                    moved -= take
                    y["r"] += take
            y["r"] += carried
            peak = max(peak, ctx(y))
            out.append(y)
        carried += t["grow"]
    return out, peak


random.seed(1)
for label, pool in (("all", tickets), ("small half", sorted(tickets, key=lambda t: t["grow"])[: len(tickets) // 2])):
    for size in (2, 3, 4):
        for rr in (0.10, 0.20):
            p = dict(PRICE, r=rr)
            ratios, peaks, reqs = [], [], []
            for _ in range(2000):
                g = random.sample(pool, size)
                b, peak = batch(g)
                ratios.append(price(b, p) / sum(price(t["reqs"], p) for t in g))
                peaks.append(peak)
            print(f"{label:10s} size {size} read ${rr}: batch/single cost {st.median(ratios):.2f}  "
                  f"median peak ctx {st.median(peaks)/1000:.0f}K  over 130K {sum(x > 130000 for x in peaks)/20:.0f}%  "
                  f"over 90K {sum(x > 90000 for x in peaks)/20:.0f}%")
