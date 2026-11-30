"""Join saved Triage estimates with the finished tickets published from them (read only)."""
import json
import re
import statistics as st
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import io, contextlib
with contextlib.redirect_stdout(io.StringIO()):
    import est

K = lambda s: int(float(s) * 1000)
records = {}
for f in sorted((est.ROOT / ".triage").glob("2026*.json")):
    r = json.loads(f.read_text())
    ready = (r.get("readyEpic") or "").split(":")[-1]
    for row in r["rows"]:
        ev = re.findall(r"\best\.?\s*~?\s*(\d+(?:\.\d+)?)\s*K", row.get("evidence") or "", re.I)
        plan = (row.get("plan") or {}).get("estimate") or ""
        m = re.match(r"(\d+)K", plan, re.I)
        records[(ready, row["address"])] = (K(ev[-1]) if ev else None, K(m.group(1)) if m else None, r["id"])

joined = []
for x in est.rows:
    srcs = re.findall(r"(?:gx:)?follow-ups/\d+", x["origin"])
    if len(srcs) != 1:
        continue
    key = (x["epic"], "gx:" + srcs[0].removeprefix("gx:"))
    if key in records:
        v, p, rid = records[key]
        joined.append(dict(x, verdict=v, plan=p, rid=rid))

# a follow-up split into several tickets has several rows under one source
by = {}
for x in joined:
    by.setdefault((x["epic"], x["origin"]), []).append(x)
print("joined tickets", len(joined), "sources", len(by), "split sources", sum(len(v) > 1 for v in by.values()))

def stats(name, pairs):
    if not pairs:
        print(name, "n=0"); return
    r = sorted(w / e for e, w in pairs)
    q = lambda p: r[min(len(r) - 1, int(p * len(r)))]
    print(f"{name}: n={len(r)} p25={q(.25):.2f} med={st.median(r):.2f} p75={q(.75):.2f} est med={st.median(e for e,w in pairs)/1000:.0f}K work med={st.median(w for e,w in pairs)/1000:.0f}K")

for rid in sorted({x["rid"] for x in joined}):
    print("--", rid)
    whole = [v for v in by.values() if v[0]["rid"] == rid]
    for field in ("verdict", "plan", "exp"):
        stats(f"  {field} (per source, work summed)", [(v[0][field] if field != "exp" else sum(t["exp"] for t in v), sum(t["work"] for t in v)) for v in whole if field == "exp" or v[0][field]])
    same = [x for x in joined if x["rid"] == rid and x["verdict"]]
    if same:
        print("   published==verdict", sum(x["exp"] == x["verdict"] for x in same), "of", len(same),
              "| med published/verdict", round(st.median(x["exp"] / x["verdict"] for x in same), 2))
print("-- verdict estimate bands, per source")
whole = [v for v in by.values() if v[0]["verdict"]]
for lo, hi in ((0, 20), (20, 30), (30, 40), (40, 999)):
    stats(f"  [{lo},{hi})K", [(v[0]["verdict"], sum(t["work"] for t in v)) for v in whole if lo*1000 <= v[0]["verdict"] < hi*1000])
w = sorted(sum(t["work"] for t in v) for v in whole)
import collections
if whole:
    x = [v[0]["verdict"] for v in whole]; y = [sum(t["work"] for t in v) for v in whole]
    print("pearson", round(st.correlation(x, y), 2), "n", len(x))
