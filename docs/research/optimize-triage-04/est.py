"""Read-only scan: estimate vs actual work for tickets promoted from follow-ups."""
import re
import statistics as st
from pathlib import Path

ROOT = Path("/Users/david/.local/share/gx/tickets/gx")


def front(path):
    text = path.read_text(errors="replace")
    if not text.startswith("---\n"):
        return {}, text
    head, _, body = text[4:].partition("\n---")
    data, key = {}, None
    for line in head.splitlines():
        m = re.match(r"^(\w+):\s*(.*)$", line)
        if m:
            key = m.group(1)
            data[key] = m.group(2).strip()
        elif key and line.strip().startswith("- "):
            data[key] += " " + line.strip()[2:]
    return data, body


rows = []
for path in ROOT.rglob("issues/*.md"):
    d, body = front(path)
    if d.get("type") != "implement" or d.get("status") != "done":
        continue
    exp = int(d.get("expected_context_window") or 0)
    act = int(d.get("actual_context_window") or 0)
    if exp < 1000 or act <= 0 or d.get("commitless") == "true":
        continue
    prefix = int(d.get("prefix_context_window") or d.get("prefix_tokens") or 0)
    work = max(act - (prefix or 48000), 0)
    if not work:
        continue
    origin = d.get("original_address", "")
    epic = path.parent.parent.name
    rows.append(dict(
        epic=epic, id=path.name.split("-")[0], exp=exp, act=act, work=work,
        approx=not prefix, origin=origin, ratio=work / exp,
        sources=len(re.findall(r"follow-ups/\d+", origin)),
        created=d.get("created_at", ""),
        archived=".archive" in str(path),
        harness="codex" if "had_codex: true" in "\n".join(f"{k}: {v}" for k, v in d.items()) else "claude",
        keys=sorted(d),
    ))


def show(name, sel):
    if not sel:
        print(name, "n=0")
        return
    r = sorted(x["ratio"] for x in sel)
    q = lambda p: r[min(len(r) - 1, int(p * len(r)))]
    print(f"{name}: n={len(r)} ratio p25={q(.25):.2f} median={st.median(r):.2f} p75={q(.75):.2f} p90={q(.9):.2f} "
          f"| est med={st.median(x['exp'] for x in sel)/1000:.0f}K work med={st.median(x['work'] for x in sel)/1000:.0f}K "
          f"| work>60K {sum(x['work']>60000 for x in sel)/len(sel):.0%} work>2x {sum(x['ratio']>2 for x in sel)/len(sel):.0%} "
          f"approx {sum(x['approx'] for x in sel)}")


print(sorted({k for x in rows for k in x["keys"]}))
show("all done implement", rows)
fu = [x for x in rows if x["sources"]]
show("from follow-ups", fu)
show(" single source", [x for x in fu if x["sources"] == 1])
show(" grouped", [x for x in fu if x["sources"] > 1])
ready = [x for x in rows if re.match(r"follow-ups-20", x["epic"])]
show("triage ready epics", ready)
show(" with source", [x for x in ready if x["sources"]])
for since in ("2026-11-01", "2026-11-15"):
    show(f"from follow-ups since {since}", [x for x in fu if x["created"] >= since])
    show(f"all since {since}", [x for x in rows if x["created"] >= since])
for lo, hi in ((0, 20), (20, 30), (30, 40), (40, 50), (50, 999)):
    show(f"fu est [{lo},{hi})K", [x for x in fu if lo * 1000 <= x["exp"] < hi * 1000])
by = {}
for x in ready:
    by.setdefault(x["epic"], []).append(x)
for e in sorted(by):
    show("  " + e, by[e])
