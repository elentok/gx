"""PROTOTYPE, throwaway. Row selection of the Judge benchmark (gx:optimize-triage/13).

    python3 -B pick_rows.py        write selection.json next to this file (run before any paid run)

The 12 ready rows of ticket 10 are fixed. 12 more are picked from the Triage record: 6 closed
(2 fixed, 2 obsolete, 2 merged), 3 backlog and 3 where Triage asked the person. Inside each group
the next pick is the candidate whose filer has the fewest picks so far; a seeded shuffle breaks
ties. Codex takes 12 of the 24 rows the same way.
"""
import collections
import json
import random
import re
from pathlib import Path

import store

SEED = "optimize-triage-13"
OLD = (750, 751, 706, 752, 711, 723, 725, 726, 756, 757, 772, 774)


def filer(body):
    """Who filed a follow-up, read from its Source section."""
    m = re.search(r"## Source\s*\n(.*?)(?=\n## |\Z)", body, re.S)
    text = (m.group(1) if m else body[:600]).lower()
    for name, pattern in (("retro", r"retro|gx-evolve|one-offs/5[34]"),
                          ("code review", r"code.review"),
                          ("merge", r"merge ticket|gx-merge|\bmerge\b.*skill"),
                          ("verify", r"\bverify\b|collect"),
                          ("person or chat", r"plain chat|the person"),
                          ("design", r"design"),
                          ("implement or check", r"gx check|implement|ticket|found|seen|-impl")):
        if re.search(pattern, text):
            return name
    return "other"


def kind(row):
    p = store.plan(row)
    if p["action"] == "close":
        return p["destination"]
    return p["action"]


def take(pool, count, used, rng, filers):
    pool = sorted(pool)
    rng.shuffle(pool)
    out = []
    for _ in range(count):
        best = min((r for r in pool if r not in out), key=lambda r: used[filers[r]])
        out.append(best)
        used[filers[best]] += 1
    return out


def main():
    rng = random.Random(SEED)
    open_followups = store.follow_ups()
    filers = {n: filer(store.filed(t)) for n, t in open_followups.items() if n in store.ROWS}
    asked = store.asked()
    candidates = collections.defaultdict(list)
    for row in sorted(filers):
        if row in OLD:
            continue
        if kind(row) in ("fixed", "obsolete", "merge", "backlog"):
            candidates[kind(row)].append(row)
        elif row in asked:
            candidates["question"].append(row)
    used = collections.Counter(filers[r] for r in OLD)
    picked = {r: "ready" for r in OLD}
    for group, count in (("fixed", 2), ("obsolete", 2), ("merge", 2), ("backlog", 3), ("question", 3)):
        for row in take(candidates[group], count, used, rng, filers):
            picked[row] = group
    codex_used = collections.Counter()
    of = lambda *groups: [r for r, g in picked.items() if g in groups]
    codex = take(of("ready"), 4, codex_used, rng, filers)
    # One close row per reason first, then the fourth from the rest.
    closed = []
    for group in ("fixed", "obsolete", "merge"):
        closed += take(of(group), 1, codex_used, rng, filers)
    closed += take([r for r in of("fixed", "obsolete", "merge") if r not in closed], 1, codex_used, rng, filers)
    codex += closed
    codex += take(of("backlog"), 2, codex_used, rng, filers)
    codex += take(of("question"), 2, codex_used, rng, filers)
    # Probes: one ready and one closed row, both harnesses.
    probes = [codex[0], closed[0]]
    out = dict(seed=SEED, rows={str(r): dict(group=g, filer=filers[r], codex=r in codex,
                                              title=store.ROWS[r]["title"]) for r, g in picked.items()},
               probes=probes, candidates={g: len(v) for g, v in candidates.items()},
               missing=sorted(set(store.ROWS) - set(filers)), snapshot=store.SNAPSHOT)
    (Path(__file__).parent / "selection.json").write_text(json.dumps(out, indent=1))
    for row, v in out["rows"].items():
        print(row, v["group"], "|", v["filer"], "| codex" if v["codex"] else "|", "|", v["title"][:70])
    print("probes", probes, "candidates", out["candidates"], "rows without filed text", out["missing"])


if __name__ == "__main__":
    main()
