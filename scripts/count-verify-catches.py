#!/usr/bin/env python3
"""Count what gx verify tickets catch, per epic and per week, from tracker data.

Usage (stdlib only, read-only):
  python3 -I count-verify-catches.py [--store DIR] [--from 2026-11-10] [--to 2026-12-07]
                                     [--tz +02:00] [--json OUT.json] [--detail]

An epic is in scope when one of its `type: verify` tickets was claimed in the window.
It counts three kinds of catch, all dated by their own creation or commit time:
  fix       a non-verify ticket whose `parent` is a verify ticket (opened by a collect or lone ticket)
  inline    a commit whose Ralph-Loop-Ticket trailer (or subject prefix) names a verify ticket
  followup  a follow-up created in the window whose `## Source` names the verify skill or a
            verify ticket of an in-scope epic (gx-evolve retros and code reviews are skipped)
The follow-up match is text-based, so it is the least reliable of the three.
"""
import argparse, collections, datetime as dt, json, math, pathlib, re, subprocess, sys
from typing import Any, Optional, cast

FM = re.compile(r"\A---\n(.*?)\n---\n(.*)\Z", re.S)


def field(fm, k):
    m = re.search(r"^%s: *\"?([^\"\n]*)\"?[ \t]*$" % re.escape(k), fm, re.M)
    return m.group(1).strip() if m else ""


def parse_ts(s):
    s = re.sub(r"(\.\d{6})\d*", r"\1", s.replace("Z", "+00:00"))
    return dt.datetime.fromisoformat(s)


def read_ticket(p) -> Optional[dict[str, Any]]:
    m = FM.match(p.read_text())
    if not m:
        return None
    fm, body = m.groups()
    title = re.search(r"^# (.+)$", body, re.M)
    role = re.search(r"^Role: *(\w+)", body, re.M)
    return {
        "id": field(fm, "id"), "parent": field(fm, "parent"), "type": field(fm, "type"), "category": field(fm, "category"),
        "status": field(fm, "status"), "created": field(fm, "created_at"),
        "claimed": field(fm, "claimed_at"), "done": field(fm, "done_at"),
        "cost": float(field(fm, "actual_cost") or 0), "orig": field(fm, "original_address"),
        "title": title.group(1) if title else p.stem, "file": p.name, "body": body,
        "role": (role.group(1) if role else "lone") if field(fm, "type") == "verify" else "",
    }


def blurb(t, n=330):
    b = re.sub(r"^# .*\n", "", t["body"], count=1, flags=re.M)
    b = b.split("## Iteration summaries")[0]
    return " ".join(b.split())[:n]


def table_rows(body):
    m = re.search(r"^## Table\n(.*?)(?=^## |\Z)", body, re.S | re.M)
    rows = []
    if not m:
        return rows
    for line in m.group(1).splitlines():
        if not line.startswith("|") or re.match(r"^\|[\s:|-]+\|$", line):
            continue
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        if len(cells) >= 5 and cells[0].lower() != "story":
            rows.append(cells[:4] + [" | ".join(cells[4:])])
    return rows


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--store", default=None)
    ap.add_argument("--from", dest="start", default="2026-11-10")
    ap.add_argument("--to", dest="end", default="2026-12-07")
    ap.add_argument("--tz", default="+02:00")
    ap.add_argument("--json", default=None)
    ap.add_argument("--detail", action="store_true")
    ap.add_argument("--classes", default=None, help="TSV of key, category, check (default: catch-classes.tsv beside this script)")
    ap.add_argument("--md", action="store_true", help="also print the per-epic table as Markdown")
    ap.add_argument("--escapes",action="store_true", help="also list tickets created after an epic's last verify ticket that name the epic")
    a = ap.parse_args()
    if a.store is None:
        store = pathlib.Path(subprocess.check_output(["gx", "tickets", "root"], text=True).strip()).parent
    else:
        store = pathlib.Path(a.store)
    sign = -1 if a.tz[0] == "-" else 1
    tz = dt.timezone(sign * dt.timedelta(hours=int(a.tz[1:3]), minutes=int(a.tz[4:6])))
    d0 = dt.datetime.fromisoformat(a.start).replace(tzinfo=tz)
    d1 = dt.datetime.fromisoformat(a.end).replace(tzinfo=tz) + dt.timedelta(days=1)
    nweeks = max(1, round((d1 - d0).days / 7))

    def loc(s):
        return parse_ts(s).astimezone(tz) if s else None

    def inwin(t):
        return t is not None and d0 <= t < d1

    def week(t):
        return min(nweeks - 1, (t - d0).days // 7)

    # ---- epics and tickets
    epics: dict[tuple[str, str], dict[str, Any]] = {}
    repo_of = {}
    for proj in sorted(p for p in store.iterdir() if p.is_dir() and (p / "project.json").exists()):
        try:
            repo_of[proj.name] = json.loads((proj / "project.json").read_text()).get("repo", "")
        except Exception:
            repo_of[proj.name] = ""
        for base in (proj, proj / ".archive"):
            if not base.is_dir():
                continue
            for ed in sorted(base.iterdir()):
                if ed.name.startswith(".") or not (ed / "issues").is_dir():
                    continue
                tk = {}
                for f in sorted((ed / "issues").glob("*.md")):
                    t = read_ticket(f)
                    if t:
                        tk[t["id"]] = t
                if any(t["type"] == "verify" for t in tk.values()):
                    epics[(proj.name, ed.name)] = {"tickets": tk, "archived": base.name == ".archive"}

    scope: dict[tuple[str, str], dict[str, Any]] = {}
    for (proj, name), e in epics.items():
        V = {i: t for i, t in e["tickets"].items() if t["type"] == "verify"}
        run = [t for t in V.values() if inwin(loc(t["claimed"]))]
        if not run:
            continue
        rows = []
        for t in V.values():
            if t["role"] in ("collect", "lone"):
                for r in table_rows(t["body"]):
                    rows.append((t["id"],) + tuple(r))
        stories = set()
        for t in V.values():
            if t["role"] in ("collect", "lone"):
                for r in table_rows(t["body"]):
                    sm = re.match(r"^(?:story\s*)?(\d+)\s*$", r[0].strip(), re.I)
                    if sm:
                        stories.add(sm.group(1))
        for t in V.values():
            for sm in re.finditer(r"^- Story (\d+)\b", t["body"], re.M):
                stories.add(sm.group(1))
        scope[(proj, name)] = {
            "V": V, "tickets": e["tickets"], "rows": rows, "archived": e["archived"],
            "verify_tickets": len(run), "parts": sum(t["role"] == "part" for t in V.values()),
            "collects": sum(t["role"] == "collect" for t in V.values()),
            "lones": sum(t["role"] == "lone" for t in V.values()),
            "rounds": max([int(m.group(1)) for t in V.values() for m in [re.search(r"^Round: *(\d+)", t["body"], re.M)] if m] + [1]),
            "stories": len(stories), "verify_cost": math.fsum(t["cost"] for t in run),
            "first_claim": min(cast(dt.datetime, loc(t["claimed"])) for t in run).isoformat(),
            "catches": [],
        }

    def row_for(sc, tokens):
        for r in reversed(sc["rows"]):
            for tok in tokens:
                if re.search(tok, r[5]):
                    return r
        return None

    def check_kind(r, source=""):
        if r is None:
            return "gx check --full" if re.search(r"gx check --full|full check", source) else "unknown"
        label, cover, finding = r[1].lower(), r[3].lower(), r[5].lower()
        if label.startswith("mock"):
            return "mock states"
        if re.search(r"gx check --full|full check|--full", cover + " " + finding):
            return "gx check --full"
        if re.search(r"backstop", cover + " " + finding):
            return "catalog flow backstop"
        return "verification entry"

    # ---- fix tickets
    for (proj, name), sc in scope.items():
        for t in sc["tickets"].values():
            if t["type"] != "verify" and t["parent"] in sc["V"]:
                par = sc["V"][t["parent"]]
                idr = re.escape(t["id"])
                toks = [r"%s/%s(?![\w-])" % (re.escape(name), idr)]
                toks.append(r"(?:ticket|tickets|fix|#)\s*%s(?![\w-])" % idr)
                if not t["id"].isdigit():
                    toks.append(r"(?<![\w/.-])%s(?![\w-])" % idr)
                r = row_for(sc, toks)
                ck = check_kind(r)
                sc["catches"].append({
                    "kind": "fix", "addr": "%s:%s/%s" % (proj, name, t["id"]), "when": parse_ts(t["created"]).astimezone(tz).isoformat(),
                    "title": t["title"], "opened_by": "%s %s" % (par["role"], par["id"]),
                    "fix_type": t["type"], "status": t["status"], "check": ck, "blurb": blurb(t),
                    "story": r[1] if r else "", "row": (r[3] + " || " + r[5])[:200] if r else ""})

    # ---- inline fix commits
    by_repo = collections.defaultdict(list)
    for (proj, name) in scope:
        by_repo[repo_of[proj]].append((proj, name))
    for repo, items in by_repo.items():
        if not repo or not pathlib.Path(repo).exists():
            print("note: no repo for", items[0][0], file=sys.stderr)
            continue
        out = subprocess.run(["git", "-C", repo, "log", "--all", "--format=%H%x1f%aI%x1f%s%x1f%(trailers:key=Ralph-Loop-Ticket,valueonly,separator=%x2c)%x1e"],
                             capture_output=True, text=True, check=True).stdout
        seen = set()
        for rec in out.split("\x1e"):
            rec = rec.strip("\n")
            if not rec:
                continue
            h, when, subj, trl = (rec.split("\x1f") + ["", "", "", ""])[:4]
            if h in seen:
                continue
            seen.add(h)
            for proj, name in items:
                sc = scope[(proj, name)]
                m = re.match(r"%s/(\w+):" % re.escape(name), subj) or re.search(r"[:/]%s/(\w+)\s*$" % re.escape(name), trl.strip())
                if m and m.group(1) in sc["V"]:
                    v = sc["V"][m.group(1)]
                    r = None
                    for rr in reversed(sc["rows"]):
                        if any(len(w) >= 7 and h.startswith(w) for w in re.findall(r"\b[0-9a-f]{7,40}\b", rr[5])):
                            r = rr
                            break
                    sc["catches"].append({
                        "kind": "inline", "addr": "%s:%s/%s" % (proj, name, v["id"]), "when": when,
                        "title": subj, "opened_by": "%s %s" % (v["role"], v["id"]), "commit": h[:9],
                        "check": check_kind(r), "story": r[1] if r else "", "row": (r[3] + " || " + r[5])[:200] if r else ""})

    # ---- follow-ups filed by verify tickets
    seen_fu = set()
    for proj in sorted(p for p in store.iterdir() if p.is_dir() and (p / "project.json").exists()):
        for base in (proj, proj / ".archive"):
            if not base.is_dir():
                continue
            for ed in sorted(base.iterdir()):
                if "follow" not in ed.name or not (ed / "issues").is_dir():
                    continue
                for f in sorted((ed / "issues").glob("*.md")):
                    t = read_ticket(f)
                    if not t or not inwin(loc(t["created"])):
                        continue
                    s = re.search(r"^## Source\n(.*?)(?=^## |\Z)", t["body"], re.S | re.M)
                    src = s.group(1).strip() if s else ""
                    flat = " ".join(src.split())
                    if not flat or re.search(r"gx-evolve|retro|code review|code-review", flat, re.I):
                        continue
                    best = None
                    for (p2, name), sc in scope.items():
                        m = re.search(r"(?<![\w-])%s(?![\w-])" % re.escape(name), flat)
                        if m and (best is None or m.start() < best[0]):
                            best = (m.start(), p2, name, sc)
                    if not best:
                        continue
                    _, p2, name, sc = best
                    idm = any(re.search(r"%s/%s(?![\w-])" % (re.escape(name), re.escape(i)), flat) for i in sc["V"])
                    skill = re.search(r"verify", flat, re.I) is not None
                    if not (idm or skill):
                        continue
                    key = (t["orig"] or t["file"], t["id"])
                    if key in seen_fu:
                        continue
                    seen_fu.add(key)
                    res = re.search(r"^- reason: (.+)$", t["body"], re.M)
                    num = (t["orig"].split("/")[-1] if t["orig"] else t["id"])
                    r = row_for(sc, [r"follow-ups(?:-archived)?/%s(?![\w-])" % re.escape(num), r"(?:follow-up|follow-ups) %s(?![\w-])" % re.escape(num), r"gx:follow-ups/%s(?![\w-])" % re.escape(num)])
                    role = "part" if re.search(r"\bpart\b", flat, re.I) and not re.search(r"collect", flat, re.I) else ("collect" if re.search(r"collect", flat, re.I) else ("lone" if sc["lones"] else "unknown"))
                    sc["catches"].append({
                        "kind": "followup", "addr": t["orig"] or "%s:%s/%s" % (proj.name, ed.name, t["id"]), "when": parse_ts(t["created"]).astimezone(tz).isoformat(),
                        "title": t["title"], "opened_by": role, "status": t["status"], "resolution": res.group(1) if res else "",
                        "match": "verify-ticket-id" if idm else "verify-word", "source": flat[:260], "blurb": ("[%s] " % (res.group(1) if res else t["status"])) + flat[:240],
                        "check": check_kind(r, flat), "story": r[1] if r else "", "row": (r[3] + " || " + r[5])[:200] if r else ""})

    # ---- hand classification overlay (optional): key TAB category TAB check
    classes = {}
    cpath = pathlib.Path(a.classes) if a.classes else pathlib.Path(__file__).with_name("catch-classes.tsv")
    if cpath.exists():
        for line in cpath.read_text().splitlines()[1:]:
            f = line.split("\t")
            if len(f) >= 3:
                classes[f[0]] = (f[1], f[2])
    n_unclassified = 0
    for sc in scope.values():
        keep = []
        sc["excluded"] = []
        for c in sc["catches"]:
            key = c["addr"] + ("#" + c["commit"] if c.get("commit") else "")
            c["key"] = key
            c["cat"], c["chk"] = classes.get(key, ("?", "?"))
            if c["cat"] == "?":
                n_unclassified += 1
            (sc["excluded"] if c["cat"] == "X" else keep).append(c)
        sc["catches"] = keep

    # ---- report
    W = collections.defaultdict(lambda: collections.Counter())
    kinds = ("fix", "inline", "followup")
    for key, sc in scope.items():
        for c in sc["catches"]:
            t = parse_ts(c["when"])
            t = t.astimezone(tz)
            c["week"] = week(t) if inwin(t) else -1
    print("window %s .. %s (%s), weeks start %s" % (a.start, a.end, a.tz, ", ".join((d0 + dt.timedelta(days=7 * i)).strftime("%m-%d") for i in range(nweeks))))
    print("epics in scope: %d, verify tickets claimed in window: %d" % (len(scope), sum(s["verify_tickets"] for s in scope.values())))
    print()
    hdr = "%-44s %5s %5s %5s %4s %4s %4s | %3s %3s %3s %3s | %4s" % ("epic", "stor", "parts", "tix", "rnd", "cost", "wk", "fix", "inl", "fup", "tot", "excl")
    print(hdr)
    tot = collections.Counter()
    for (proj, name), sc in sorted(scope.items(), key=lambda kv: kv[1]["first_claim"]):
        cs = [c for c in sc["catches"] if c["week"] >= 0]
        n = collections.Counter(c["kind"] for c in cs)
        out = len(sc["catches"]) - len(cs)
        wk = week(parse_ts(sc["first_claim"]).astimezone(tz)) + 1 if inwin(parse_ts(sc["first_claim"]).astimezone(tz)) else 0
        label = name if proj == "gx" else "%s:%s" % (proj, name)
        print("%-44s %5d %5d %5d %4d %4.0f %4d | %3d %3d %3d %3d | %4d" % (label[:44], sc["stories"], sc["parts"], sc["verify_tickets"], sc["rounds"], sc["verify_cost"], wk, n["fix"], n["inline"], n["followup"], len(cs), out))
        for c in cs:
            W[c["week"]][c["kind"]] += 1
        for k in kinds:
            tot[k] += n[k]
    print()
    print("%-10s %6s %6s %6s %6s %8s" % ("week", "epics", "fix", "inline", "fup", "total"))
    for w in range(nweeks):
        ep = len({k for k, sc in scope.items() if inwin(parse_ts(sc["first_claim"]).astimezone(tz)) and week(parse_ts(sc["first_claim"]).astimezone(tz)) == w})
        c = W[w]
        print("%-10s %6d %6d %6d %6d %8d" % ((d0 + dt.timedelta(days=7 * w)).strftime("%m-%d"), ep, c["fix"], c["inline"], c["followup"], sum(c.values())))
    print("%-10s %6d %6d %6d %6d %8d" % ("all", len(scope), tot["fix"], tot["inline"], tot["followup"], sum(tot.values())))
    if a.detail:
        print()
        for (proj, name), sc in sorted(scope.items(), key=lambda kv: kv[1]["first_claim"]):
            print("== %s:%s (stories %d, parts %d)" % (proj, name, sc["stories"], sc["parts"]))
            for c in sorted(sc["catches"], key=lambda c: c["when"]):
                print("  [%s] w%d %s %s%s | by %s | check=%s story=%s | %s" % (c["kind"], c["week"] + 1, c["when"][:16], c["addr"], "#" + c["commit"] if c.get("commit") else "", c["opened_by"], c["check"], c["story"], c["title"][:110]))
                if c["kind"] == "inline" and c.get("row"):
                    print("      row> " + c["row"])
                if c.get("blurb"):
                    print("      > " + c["blurb"])
    # ---- classified summary
    import statistics as st
    names = {"B": "real bug", "L": "real look gap vs mock", "T": "real test gap", "G": "real branch guard or stale test",
             "H": "harness or fixture fault", "P": "pre-existing or flaky", "W": "wrong check", "?": "unclassified"}
    order = "BLTGHPW?"
    allc = [(k, sc, c) for k, sc in scope.items() for c in sc["catches"] if c["week"] >= 0]
    print()
    print("excluded as not a catch: %d, unclassified: %d" % (sum(len(sc["excluded"]) for sc in scope.values()), n_unclassified))
    print("\nby category and week (catch dated by its creation or commit time)")
    print("%-34s" % "category" + "".join("%7s" % (d0 + dt.timedelta(days=7 * w)).strftime("%m-%d") for w in range(nweeks)) + "%7s" % "all")
    for ch in order:
        row = [sum(1 for _, _, c in allc if c["cat"] == ch and c["week"] == w) for w in range(nweeks)]
        if sum(row):
            print("%-34s" % ("%s %s" % (ch, names[ch])) + "".join("%7d" % x for x in row) + "%7d" % sum(row))
    real = [x for x in allc if x[2]["cat"] in "BLTG"]
    row = [sum(1 for _, _, c in real if c["week"] == w) for w in range(nweeks)]
    print("%-34s" % "real (B+L+T+G)" + "".join("%7d" % x for x in row) + "%7d" % sum(row))
    row = [sum(1 for _, _, c in allc if c["week"] == w) for w in range(nweeks)]
    print("%-34s" % "all catches" + "".join("%7d" % x for x in row) + "%7d" % sum(row))
    print("\nby check and category (check: VE verification entry, MS mock states line, FC gx check --full, CF catalog backstop, OT other)")
    print("%-6s" % "check" + "".join("%6s" % ch for ch in order) + "%7s" % "all")
    for chk in ("VE", "MS", "FC", "CF", "OT", "?"):
        row = [sum(1 for _, _, c in allc if c["chk"] == chk and c["cat"] == ch) for ch in order]
        if sum(row):
            print("%-6s" % chk + "".join("%6d" % x for x in row) + "%7d" % sum(row))
    print("\nby kind and category")
    print("%-9s" % "kind" + "".join("%6s" % ch for ch in order) + "%7s" % "all")
    for kd in kinds:
        row = [sum(1 for _, _, c in allc if c["kind"] == kd and c["cat"] == ch) for ch in order]
        print("%-9s" % kd + "".join("%6d" % x for x in row) + "%7d" % sum(row))

    def runner(sc, c):
        if c["chk"] in ("VE", "MS"):
            return "part" if sc["parts"] else "lone"
        if c["chk"] == "FC":
            return "collect" if sc["parts"] else "lone"
        return c["opened_by"].split()[0]
    print("\nby role of the ticket that ran the check")
    rc = collections.Counter(runner(sc, c) for _, sc, c in allc)
    print("  " + ", ".join("%s %d" % kv for kv in sorted(rc.items())))
    print("\nper epic (B bug, L look, T test gap, G guard, H harness, P pre-existing, W wrong check)")
    print("%-44s %4s %4s | %2s %2s %2s %2s %2s %2s %2s | %4s %4s" % ("epic", "stor", "tix", *"BLTGHPW", "real", "all"))
    ecount = []
    for (proj, name), sc in sorted(scope.items(), key=lambda kv: kv[1]["first_claim"]):
        cs = [c for c in sc["catches"] if c["week"] >= 0]
        cc = collections.Counter(c["cat"] for c in cs)
        rl = sum(cc[x] for x in "BLTG")
        ecount.append((sc["stories"], sc["verify_tickets"], sc["verify_cost"], rl, len(cs)))
        label = name if proj == "gx" else "%s:%s" % (proj, name)
        print("%-44s %4d %4d | %2d %2d %2d %2d %2d %2d %2d | %4d %4d" % (label[:44], sc["stories"], sc["verify_tickets"], *[cc[x] for x in "BLTGHPW"], rl, len(cs)))
    print("\nepics with zero catches: %d of %d" % (sum(1 for e in ecount if e[4] == 0), len(ecount)))
    print("epics with zero real catches: %d of %d" % (sum(1 for e in ecount if e[3] == 0), len(ecount)))
    if ecount:
        print("catches per epic: mean %.2f, sd %.2f, median %.1f; real: mean %.2f, sd %.2f" % (
            st.mean(e[4] for e in ecount), st.pstdev(e[4] for e in ecount), st.median(e[4] for e in ecount),
            st.mean(e[3] for e in ecount), st.pstdev(e[3] for e in ecount)))
        for label, pred in (("fix tickets", lambda c: c["kind"] == "fix"), ("fix tickets + inline fixes", lambda c: c["kind"] in ("fix", "inline")),
                            ("fix + inline, real only", lambda c: c["kind"] in ("fix", "inline") and c["cat"] in "BLTG")):
            xs = [sum(1 for c in sc["catches"] if c["week"] >= 0 and pred(c)) for sc in scope.values()]
            m, s = st.mean(xs), st.pstdev(xs)
            n2 = len(xs) / 2.0
            difference_sd = s * (2 / n2) ** 0.5
            relative_sd = " = %.0f%% of the mean" % (100 * difference_sd / m) if m else " (percentage of mean: n/a)"
            print("per epic %-28s mean %.2f sd %.2f; two arms of %d epics: sd of the difference %.2f%s" % (label, m, s, n2, difference_sd, relative_sd))
    wk_all = [sum(1 for _, _, c in allc if c["week"] == w) for w in range(nweeks)]
    wk_real = [sum(1 for _, _, c in real if c["week"] == w) for w in range(nweeks)]
    wk_ep = [len([1 for k, sc in scope.items() if inwin(parse_ts(sc["first_claim"]).astimezone(tz)) and week(parse_ts(sc["first_claim"]).astimezone(tz)) == w]) for w in range(nweeks)]
    print("weekly catches %s, real %s, epics first verified %s" % (wk_all, wk_real, wk_ep))
    print("weekly all: mean %.1f sd %.1f; per epic-verified: %s" % (st.mean(wk_all), st.pstdev(wk_all), ", ".join("%.1f" % (x / y) if y else "n/a" for x, y in zip(wk_all, wk_ep))))

    def corr(xs, ys):
        if not xs:
            return float("nan")
        mx, my = st.mean(xs), st.mean(ys)
        sx = sum((x - mx) ** 2 for x in xs) ** 0.5
        sy = sum((y - my) ** 2 for y in ys) ** 0.5
        return sum((x - mx) * (y - my) for x, y in zip(xs, ys)) / (sx * sy) if sx and sy else float("nan")
    print("per-epic correlation of catches with: stories %.2f, verify tickets %.2f, verify cost %.2f" % (
        corr([e[4] for e in ecount], [e[0] for e in ecount]), corr([e[4] for e in ecount], [e[1] for e in ecount]), corr([e[4] for e in ecount], [e[2] for e in ecount])))
    print("per-story: %d catches over %d stories checked = %.2f per story (real %.2f)" % (
        len(allc), sum(e[0] for e in ecount), len(allc) / max(1, sum(e[0] for e in ecount)), len(real) / max(1, sum(e[0] for e in ecount))))

    if a.md:
        print("\n| epic | first verify week | stories | verify tickets | verify $ | fix tickets | inline fixes | follow-ups | total | real | harness | pre-existing | wrong check |")
        print("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
        for (proj, name), sc in sorted(scope.items(), key=lambda kv: kv[1]["first_claim"]):
            cs = [c for c in sc["catches"] if c["week"] >= 0]
            n = collections.Counter(c["kind"] for c in cs)
            cc = collections.Counter(c["cat"] for c in cs)
            t0 = parse_ts(sc["first_claim"]).astimezone(tz)
            print("| %s | %s | %d | %d | %.0f | %d | %d | %d | %d | %d | %d | %d | %d |" % (
                name if proj == "gx" else "%s:%s" % (proj, name), week(t0) + 1 if inwin(t0) else "-", sc["stories"], sc["verify_tickets"], sc["verify_cost"],
                n["fix"], n["inline"], n["followup"], len(cs), sum(cc[x] for x in "BLTG"), cc["H"], cc["P"], cc["W"]))

    # ---- failures that got through (--escapes)
    if a.escapes:
        print("\nescapes: tickets created after an epic's last verify ticket finished")
        index = []
        for proj in sorted(p for p in store.iterdir() if p.is_dir() and (p / "project.json").exists()):
            for base in (proj, proj / ".archive"):
                if not base.is_dir():
                    continue
                for ed in sorted(base.iterdir()):
                    if ed.name.startswith(".") or not (ed / "issues").is_dir():
                        continue
                    for f in sorted((ed / "issues").glob("*.md")):
                        t = read_ticket(f)
                        if t:
                            t["epic"] = (proj.name, ed.name)
                            index.append(t)
        for (proj, name), sc in sorted(scope.items(), key=lambda kv: kv[1]["first_claim"]):
            done = [parse_ts(t["done"]).astimezone(tz) for t in sc["V"].values() if t["done"]]
            if len(done) != len(sc["V"]):
                continue
            last = max(done)
            pat = re.compile(r"(?<![\w-])%s(?![\w-])" % re.escape(name))
            spec = "docs/specs/%s.md" % re.sub(r"-impl(-\d+)?$", "", name)
            for t in index:
                created = loc(t["created"])
                if created is None or not inwin(created) or created <= last or t["type"] in ("verify", "merge"):
                    continue
                same = t["epic"] == (proj, name)
                if same:
                    anc, p = None, t
                    while p and p["parent"]:
                        p = sc["tickets"].get(p["parent"])
                        if p and p["type"] == "code-review":
                            anc = p
                            break
                    if not anc or t["type"] == "code-review":
                        continue
                    kind = "review-fix"
                else:
                    if re.search(r"gx-evolve|retro", t["body"][:600], re.I) or t["epic"][1].startswith("usage-cost-watch-verify"):
                        continue
                    if not (pat.search(t["body"]) or spec in t["body"]):
                        continue
                    kind = "follow-up" if "follow" in t["epic"][1] else ("one-off" if "one-off" in t["epic"][1] else "other")
                src = re.search(r"^## Source\n(.*?)(?=^## |\Z)", t["body"], re.S | re.M)
                print("ESC %s %s %s %s:%s/%s [%s] | %s | %s" % (name, kind, created.strftime("%m-%d %H:%M"), t["epic"][0], t["epic"][1], t["id"], t["category"] or t["type"], t["title"][:100], " ".join(src.group(1).split())[:150] if src else ""))

    if a.json:
        slim ={"%s:%s" % k: {x: v for x, v in sc.items() if x not in ("V", "tickets", "rows")} for k, sc in scope.items()}
        pathlib.Path(a.json).write_text(json.dumps(slim, indent=1, default=str))


main()
