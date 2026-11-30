"""Sensitivity: shared work saves a fraction s of each later ticket's requests and context."""
import os, random, statistics as st

here = os.path.dirname(os.path.abspath(__file__))
exec(open(here + "/sim.py").read().split("random.seed")[0].split("models = {}")[0])

GX = dict(i=3.0, w5=3.75, w1=3.75, r=0.30, o=15.0)
for name, p in (("report", PRICE), ("gx table", GX)):
    c = [price(t["reqs"], p) for t in tickets]
    print(f"{name}: sum ${sum(c):.0f} median ${st.median(c):.2f} mean ${st.mean(c):.2f}")
print("stored: sum", round(sum(t["cost"] for t in tickets)), "median", round(st.median(t["cost"] for t in tickets), 2))


def batch(group, s):
    carried, peak, cost = 0, 0, 0.0
    for k, t in enumerate(group):
        keep = 1 - s if k else 1
        for j, x in enumerate(t["reqs"]):
            y = dict(x)
            if k and j == 0:
                moved = max(0, t["first"] - y["r"])
                for w in ("w5", "w1"):
                    take = min(y[w], moved)
                    y[w] -= take
                    moved -= take
                    y["r"] += take
            own = max(0, ctx(y) - t["first"]) * keep
            peak = max(peak, t["first"] + carried + own)
            y["r"] += carried
            cost += keep * price([y], PRICE)
        carried += t["grow"] * keep
    return cost, peak


random.seed(1)
small = sorted(tickets, key=lambda t: t["grow"])[: len(tickets) // 2]
for label, pool in (("all", tickets), ("small half", small)):
    for size in (2, 4):
        for s in (0, 0.2, 0.4):
            ratios, peaks = [], []
            for _ in range(3000):
                g = random.sample(pool, size)
                cost, peak = batch(g, s)
                ratios.append(cost / sum(price(t["reqs"]) for t in g))
                peaks.append(peak)
            print(f"{label:10s} size {size} saving {s:.0%}: cost ratio {st.median(ratios):.2f} "
                  f"peak {st.median(peaks)/1000:.0f}K over 130K {sum(x > 130000 for x in peaks)/30:.0f}%")
