#!/usr/bin/env python3
"""Per-Design "before the change" numbers of past Designs, from the tracker and Claude transcripts.

Run: python3 -I past.py OUT.json
Reads ~/.local/share/gx/tickets (map and -impl epics), ~/.local/share/gx/conversations and
~/.claude/projects. Read-only. OUT.json holds numbers, project and epic names and dates: no
session ids, prompt text, file contents or tool output. Keep OUT.json local.

Reuses ../optimize-ticket-writing-01/extract.py (transcript loading, one usage per message id,
agent classes) and ../optimize-ticket-writing-13/reprice.py (current list prices).
"""
import collections, glob, json, os, re, subprocess, sys
from datetime import datetime, timezone

sys.dont_write_bytecode = True
HERE = os.path.dirname(os.path.abspath(__file__))
sys.path += [os.path.join(HERE, "..", "optimize-ticket-writing-01"), os.path.join(HERE, "..", "optimize-ticket-writing-13")]
import extract as E  # noqa: E402
import reprice as R  # noqa: E402

HOME = os.path.expanduser("~")
TICKETS = f"{HOME}/.local/share/gx/tickets"
CONVS = f"{HOME}/.local/share/gx/conversations"
PROJECTS = f"{HOME}/.claude/projects"
# events.Kind values that wait for an answer (events/events.go, kindAwaitsAnswer).
QUESTION = {"zero-commit", "blocked-pane", "self-reported", "ambiguous-base", "stranded-commits", "background-task-gate", "model-mismatch"}
# Commit 9bbeaab42: gx started to count each API response once. Stamps before it are too high.
STAMP_FIX = datetime(2026, 11, 28, tzinfo=timezone.utc)
STEPS = ("spec", "review", "writing")
KIND_STEP = {"spec": "spec", "review": "review", "re-review": "review", "amend": "review", "writer": "writing", "draft": "writing"}
TOKENS = ("input", "output", "cache_read", "cache_write_5m", "cache_write_1h")


def when(s):
    if not s:
        return None
    t = E.ts(str(s).strip().strip("\"'"))
    return t if t.tzinfo else t.replace(tzinfo=timezone.utc)


# ---- tracker ----------------------------------------------------------------------------
def read_md(path):
    text = open(path, errors="replace").read()
    parts = text.split("\n---", 1)
    if not text.startswith("---") or len(parts) < 2:
        return "", text
    return parts[0][3:], parts[1]


def field(fm, name):
    m = re.search(r"^%s: *(.*)$" % name, fm, re.M)
    return m.group(1).strip().strip("\"'") if m else None


FALLBACK_PREFIX = 48_000  # ticketspec.FallbackPrefixTokens


def block_keys(fm, name):
    """Key to count of a nested mapping such as friction.pauses_by_reason."""
    m = re.search(r"^( +)%s:\n((?:\1 +\S.*\n?)+)" % name, fm + "\n", re.M)
    return {k: int(v) for k, v in re.findall(r"^\s+([\w\-]+): *(\d+)", m.group(2), re.M)} if m else {}


def section(body, name):
    m = re.search(r"^## %s *\n(.*?)(?=^## |\Z)" % re.escape(name), body, re.M | re.S)
    return m.group(1) if m else None


def issues(epic_dir):
    out = []
    for path in sorted(glob.glob(epic_dir + "/issues/*.md")):
        fm, body = read_md(path)
        out.append(dict(id=field(fm, "id"), path=path, fm=fm,body=body, type=field(fm, "type"), parent=field(fm, "parent"), slug=os.path.basename(path)))
    return out


def maps():
    for path in sorted(glob.glob(f"{TICKETS}/*/*/ticket.md") + glob.glob(f"{TICKETS}/*/.archive/*/ticket.md")):
        fm, body = read_md(path)
        if field(fm, "kind") != "map":
            continue
        rel = os.path.relpath(path, TICKETS).split(os.sep)
        project, name = rel[0], rel[-2]
        impl = next((p for p in (f"{TICKETS}/{project}/{name}-impl", f"{TICKETS}/{project}/.archive/{name}-impl") if os.path.isdir(p)), None)
        step = field(fm, "design_step")
        if step not in ("branch", "done") and not impl:
            continue
        yield dict(project=project, name=name, dir=os.path.dirname(path), fm=fm, body=body, impl=impl, step=step)


# ---- transcripts ------------------------------------------------------------------------
def scan_sessions(all_maps):
    """Main transcripts of each map: recorded conversations, the design worktree, --design-step calls."""
    keys = {(m["project"], m["name"]) for m in all_maps}
    paths = {os.path.basename(p)[:-6]: p for p in glob.glob(f"{PROJECTS}/*/*.jsonl")}
    found = collections.defaultdict(set)
    records = collections.defaultdict(list)
    for f in glob.glob(f"{CONVS}/*.json"):
        r = json.load(open(f))
        m = re.match(r"^([\w.\-]+):([\w.\-]+)$", r.get("ticket", ""))
        if m and (m.group(1), m.group(2)) in keys:
            records[(m.group(1), m.group(2))].append(r)
            if r["id"] in paths:
                found[(m.group(1), m.group(2))].add(paths[r["id"]])
    names = collections.defaultdict(list)
    for p, n in keys:
        names[n].append(p)
    horizon = None
    for path in paths.values():
        text = open(path, errors="replace").read()
        m = re.search(r'"timestamp":"([^"]+)"', text)
        if m and (horizon is None or m.group(1) < horizon):
            horizon = m.group(1)
        c = re.search(r'"cwd":"([^"]+)"', text)
        cwd = c.group(1) if c else ""
        if re.search(r"^(/private)?/tmp/|gx-bench", cwd):
            continue
        base = os.path.basename(cwd)
        if base.endswith("-design"):
            for p in names.get(base[:-7], []):
                if f"/{p}/" in cwd:
                    found[(p, base[:-7])].add(path)
        if "--design-step" in text:
            for p, n in set(re.findall(r"gx tickets set (?:([\w.\-]+):)?([\w.\-]+) [^\"]*?--design-step", text)):
                for proj in ([p] if p else names.get(n, [])):
                    if (proj, n) in keys and (p or f"/{proj}/" in cwd):
                        found[(proj, n)].add(path)
    return found, records, paths, when(horizon)


def new_inputs_and_lines(path):
    """(time, is_new_input, is_question_result) of every user and assistant line."""
    out, asks, notes = [], set(), []
    for line in open(path, errors="replace"):
        try:
            d = json.loads(line)
        except ValueError:
            continue
        if "<task-notification>" in line:
            notes += re.findall(r"<tool-use-id>([\w\-]+)</tool-use-id>.{0,600}?<status>(\w+)</status>", line)
        t, stamp = d.get("type"), d.get("timestamp")
        if t not in ("user", "assistant") or not stamp:
            continue
        content = (d.get("message") or {}).get("content")
        blocks = content if isinstance(content, list) else []
        waits = False
        if t == "assistant":
            asks |= {b["id"] for b in blocks if b.get("type") == "tool_use" and b["name"] in ("AskUserQuestion", "ExitPlanMode")}
        else:
            results = [b for b in blocks if b.get("type") == "tool_result"]
            waits = not results or any(b.get("tool_use_id") in asks for b in results)
        out.append((when(stamp), waits))
    out.sort(key=lambda x: x[0])
    return out, notes


def busy(lines, lo, hi):
    """Intervals in which an agent worked: every gap except one that ends in a new input."""
    out = []
    for (a, _), (b, waits) in zip(lines, lines[1:]):
        if not waits:
            s, e = max(a, lo), min(b, hi)
            if e > s:
                out.append((s, e))
    return out


def union_s(intervals):
    total, end = 0.0, None
    for s, e in sorted(intervals):
        if end is None or s > end:
            total += (e - s).total_seconds()
            end = e
        elif e > end:
            total += (e - end).total_seconds()
            end = e
    return round(total)


def response(m):
    u = m["u"]
    cc = u.get("cache_creation") or {}
    r = dict(in_=u.get("input_tokens", 0), out=u.get("output_tokens", 0), cr=u.get("cache_read_input_tokens", 0), cw=u.get("cache_creation_input_tokens", 0), cw1h=cc.get("ephemeral_1h_input_tokens", 0))
    r["ctx"] = r["in_"] + r["cr"] + r["cw"]
    family = next((k for k in R.NEW if k in (m["model"] or "")), None)
    if not (r["ctx"] or r["out"]):
        r["cost"] = 0.0
    elif family is None:
        sys.exit("no price for model %r" % m["model"])
    else:
        r["cost"] = R.cost(r, R.HAIKU_LONG if family == "haiku" and r["ctx"] > 100_000 else R.NEW[family])
    r.update(ts=when(m["ts"]), model=m["model"], ntools=len(m["tools"]))
    return r


def zero():
    return dict(cost_usd=0.0, responses=0, tool_calls=0, **{k: 0 for k in TOKENS})


def add(acc, r):
    acc["cost_usd"] += r["cost"]
    acc["responses"] += 1
    acc["tool_calls"] += r["ntools"]
    for k, v in zip(TOKENS, (r["in_"], r["out"], r["cr"], max(r["cw"] - r["cw1h"], 0), r["cw1h"])):
        acc[k] += v


def commands(L):
    """(time, segment, failed, result time) of every Bash command segment."""
    for cid, c in L["calls"].items():
        if c["name"] != "Bash":
            continue
        res = L["results"].get(cid)
        for seg in E.segments(c["input"].get("command", "")):
            yield when(c["ts"]), E.norm(seg), bool(res and res[1]), when(res[2]) if res else None


def load_agents(mains):
    agents = []
    for path in sorted(mains):
        subs = sorted(glob.glob(path[:-6] + "/subagents/*.jsonl"))
        for p in [path] + subs:
            meta = {}
            if p != path and os.path.exists(p[:-6] + ".meta.json"):
                meta = json.load(open(p[:-6] + ".meta.json"))
            lines, notes = new_inputs_and_lines(p)
            if not lines:
                continue
            kind = "main" if p == path else E.classify(meta.get("description", ""))
            agents.append(dict(session=path, path=p, kind=kind, desc=meta.get("description", ""), tool_use=meta.get("toolUseId"), L=E.load(p), lines=lines, notes=notes, start=lines[0][0], end=lines[-1][0]))
    return agents


# ---- one Design -------------------------------------------------------------------------
def boundaries(m, agents):
    marks = collections.defaultdict(list)
    ref = r"(?:%s:)?%s" % (re.escape(m["project"]), re.escape(m["name"]))
    for a in agents:
        if a["kind"] != "main":
            if a["kind"] in ("spec", "review", "writer"):
                marks[a["kind"]].append(a["start"])
            continue
        for t, seg, failed, done in commands(a["L"]):
            if re.match(r"gx agent step spec\b", seg):
                marks["step-spec"].append(t)
            if re.match(r"gx agent step create-tickets\b", seg):
                marks["ct"].append(t)
            if re.match(r"gx tickets draft %s(-impl)?\b" % ref, seg):
                marks["ct"].append(t)
            if re.match(r"gx tickets publish %s-impl\b" % ref, seg) and "--dry-run" not in seg and not failed and done:
                marks["publish"].append(done)
            x = re.match(r"gx tickets set %s .*--design-step[ =](\S+)" % ref, seg)
            if x and not failed:
                marks["ds-" + x.group(1)].append(t)
        for c in a["L"]["calls"].values():
            target = str(c["input"].get("file_path") or c["input"].get("skill") or c["input"].get("command") or "")
            if "gx-to-tickets" in target and (c["name"] in ("Read", "Skill") or "SKILL.md" in target):
                marks["skill-ct"].append(when(c["ts"]))
    first = lambda *ks: next((min(marks[k]) for k in ks if marks[k]), None)
    spec = first("spec", "step-spec")
    spec_from = "subagent" if marks["spec"] else "step command" if spec else None
    after = lambda ks: next((min(x for x in marks[k] if spec is None or x >= spec) for k in ks if any(spec is None or x >= spec for x in marks[k])), None)
    writing = after(("ct", "skill-ct", "writer", "ds-create-tickets"))
    end = next((min(x for x in marks[k] if writing is None or x >= writing) for k in ("publish", "ds-branch") if any(writing is None or x >= writing for x in marks[k])), None)
    review = after(("review", "ds-review"))
    if review and writing and review >= writing:
        review = None
    return dict(spec=spec, spec_from=spec_from, review=review, writing=writing, end=end, end_from="publish" if end and end in marks["publish"] else "design-step branch" if end else None)


def design_steps(agents, b):
    lo, hi = b["spec"], b["end"]
    steps = {s: zero() for s in STEPS}
    spans = {s: [] for s in STEPS}
    order = [(s, b[s]) for s in STEPS if b[s]]
    windows = {s: (t, order[i + 1][1] if i + 1 < len(order) else hi) for i, (s, t) in enumerate(order)}
    seen = set()
    other = 0.0
    for a in agents:
        step = KIND_STEP.get(a["kind"])
        if a["kind"] != "main":
            if not (lo <= a["start"] <= hi):
                continue
            if step is None:
                step = next((s for s, (x, y) in windows.items() if x <= a["start"] <= y), "writing")
        for mid in a["L"]["order"]:
            if mid in seen:
                continue
            r = response(a["L"]["msgs"][mid])
            at = step
            if a["kind"] == "main":
                at = next((s for s, (x, y) in windows.items() if x <= r["ts"] < y or (y == hi and x <= r["ts"] <= y)), None)
            if at is None:
                continue
            seen.add(mid)
            # A spec agent that is continued after the review started amends the spec.
            if a["kind"] == "spec" and b["review"] and r["ts"] >= b["review"]:
                at = "review"
            add(steps[at], r)
            if a["kind"] == "other":
                other += r["cost"]
        if a["kind"] == "main":
            for s, (x, y) in windows.items():
                spans[s] += busy(a["lines"], x, y)
        elif a["kind"] == "spec" and b["review"]:
            spans["spec"] += busy(a["lines"], lo, b["review"])
            spans["review"] += busy(a["lines"], b["review"], hi)
        else:
            spans[step] += busy(a["lines"], lo, hi)
    for s in STEPS:
        steps[s]["active_s"] = union_s(spans[s]) if s in windows else None
        if s not in windows and not steps[s]["responses"]:
            steps[s] = None
    return steps, union_s([i for v in spans.values() for i in v]), round(other, 4)


def writer_rows(agents, b):
    rows, seen = [], set()
    for a in sorted((a for a in agents if a["kind"] == "writer" and b["spec"] <= a["start"] <= b["end"]), key=lambda a: a["start"]):
        acc, peak = zero(), 0
        for mid in a["L"]["order"]:
            if mid in seen:
                continue
            seen.add(mid)
            r = response(a["L"]["msgs"][mid])
            add(acc, r)
            peak = max(peak, r["ctx"])
        bodies = {c["input"].get("file_path") for c in a["L"]["calls"].values()
                  if c["name"] in ("Edit", "Write") and re.match(r"(/private)?/tmp/.*\.md$", str(c["input"].get("file_path", "")))}
        n = re.search(r"writer (\d+)", a["desc"], re.I)
        rows.append(dict(writer=int(n.group(1)) if n else None, tickets=len(bodies) or None, wall_s=round((a["end"] - a["start"]).total_seconds()),
                         active_s=union_s(busy(a["lines"], b["spec"], b["end"])), peak_context=peak, **acc, _session=a["session"], _tool=a["tool_use"]))
    return rows


def faults(m, agents, b, writers):
    rev = {}
    for name, key in (("Review findings", "review"), ("Re-review findings", "re_review")):
        text = section(m["body"], name)
        items = None
        if text is not None:
            items = [x for x in re.findall(r"^- \[[ xX]\] (.*(?:\n(?!- \[|\s*$).*)*)", text, re.M)]
        real = None if items is None else [x for x in items if not x.lower().startswith("no findings")]
        rev[key + "_findings"] = None if real is None else len(real)
        rev[key + "_changed_scope"] = None if real is None else sum("(stories/scope changed)" in x for x in real)
    rounds = sum(1 for i in issues(m["dir"]) if "-spec-round-" in i["slug"])
    out = dict(rev, spec_rounds_with_questions=rounds, wrong_claims_caught=None, rejected_hand_ins=None,
               spec_redrafts=None, writers_failed=None, writers_repeated_label=None, failed_draft_calls=None, failed_publish_calls=None)
    if not (b["spec"] and b["end"]):
        return out
    inside = lambda t: t and b["spec"] <= t <= b["end"]
    # Spec drafts: each spec subagent, and each message that continues one before the review.
    drafted = b["review"] or b["writing"]
    spec_ids = {os.path.basename(a["path"])[6:-6] for a in agents if a["kind"] == "spec"}
    specs = sum(1 for a in agents if a["kind"] == "spec" and inside(a["start"]))
    specs += sum(1 for a in agents if a["kind"] == "main" for c in a["L"]["calls"].values()
                 if c["name"] == "SendMessage" and c["input"].get("to") in spec_ids
                 and inside(when(c["ts"])) and when(c["ts"]) < drafted)
    out["spec_redrafts"] = specs - 1 if specs else None
    status = {}
    for a in agents:
        status.update({tool: s for tool, s in a["notes"] if s != "completed"})
    out["writers_failed"] = sum(1 for w in writers if w["_tool"] in status)
    labels = collections.Counter((w["_session"], w["writer"]) for w in writers)
    out["writers_repeated_label"] = sum(n - 1 for n in labels.values())
    for verb in ("draft", "publish"):
        out[f"failed_{verb}_calls"] = sum(1 for a in agents if a["kind"] == "main" for t, seg, failed, _ in commands(a["L"]) if failed and inside(t) and re.match(r"gx tickets %s\b" % verb, seg))
    return out


_costs = {}


def session_cost(sid, paths):
    """Cost at current prices of one ticket session with its subagents, or None if it is gone."""
    if sid not in paths:
        return None
    if sid not in _costs:
        out = {}
        for p in [paths[sid]] + glob.glob(paths[sid][:-6] + "/subagents/*.jsonl"):
            L = E.load(p)
            for mid in L["order"]:
                out[mid] = response(L["msgs"][mid])["cost"]
        _costs[sid] = out
    return _costs[sid]


def asked(issue):
    """True when the ticket ever paused on a question: its log, else its friction stamp.

    An agent's `gx tickets ask` has no pause kind, so friction counts it as "unknown".
    """
    log = issue["path"][:-3] + ".jsonl"
    if os.path.exists(log):
        return '"type":"pause.question"' in open(log, errors="replace").read()
    return bool(QUESTION & block_keys(issue["fm"], "pauses_by_reason").keys())


def quality(m, paths):
    if not m["impl"]:
        return None
    all_ = issues(m["impl"])
    by_id = {i["id"]: i for i in all_}
    impl = [i for i in all_ if i["type"] == "implement"]
    fixes = [i for i in impl if (by_id.get((i["parent"] or "").strip("\"'")) or {}).get("type") == "code-review"]
    base = [i for i in impl if i not in fixes]
    done = [i for i in base if field(i["fm"], "status") == "done"]
    stamped = [i for i in done if field(i["fm"], "friction") is not None or re.search(r"^friction:", i["fm"], re.M)]
    dev = 0
    for i in done:
        text = (section(i["body"], "Spec deviations") or "").strip()
        dev += bool(text) and not re.match(r"[-*\s]*(none|nothing|no deviations?|n/a)\b", text, re.I)
    # gx's own overrun rule (tickets/ticketspec/estimates.go): the estimate covers work only.
    sized, no_prefix = [], 0
    for i in done:
        actual, expected, prefix = (int(field(i["fm"], k) or 0) for k in ("actual_context_window", "expected_context_window", "prefix_tokens"))
        if actual and expected:
            sized.append((max(actual - (prefix or FALLBACK_PREFIX), 0), expected))
            no_prefix += not prefix
    cost = [float(field(i["fm"], "actual_cost")) for i in done if field(i["fm"], "total_tokens") is not None]
    done_at = [when(field(i["fm"], "done_at")) for i in done if field(i["fm"], "done_at")]
    recomputed = []
    for i in done:
        block = re.search(r"^session_ids:(.*(?:\n[ \-].*)*)", i["fm"], re.M)
        sids = re.findall(r"[0-9a-f]{8}-[0-9a-f\-]{27}", block.group(1)) if block else []
        parts = [session_cost(s, paths) for s in sids]
        if sids and all(p is not None for p in parts):
            merged = {}
            for p in parts:
                merged.update(p)
            recomputed.append(sum(merged.values()))
    return dict(impl_tickets=len(base), impl_done=len(done), review_fix_tickets=len(fixes),
                code_review_tickets=sum(i["type"] == "code-review" for i in all_),
                with_friction=len(stamped), paused_with_question=sum(asked(i) for i in done),
                with_ticket_log=sum(os.path.exists(i["path"][:-3] + ".jsonl") for i in done),
                with_spec_deviations=dev, sized=len(sized), sized_without_prefix=no_prefix,
                over_2x_estimate=sum(w > 2 * e for w, e in sized),
                stamped_cost_tickets=len(cost), stamped_cost_usd=round(sum(cost), 4),
                stamped_before_count_fix=sum(t < STAMP_FIX for t in done_at),
                recomputed_cost_tickets=len(recomputed), recomputed_cost_usd=round(sum(recomputed), 4))


def published(m, end):
    if not m["impl"]:
        return None
    n = 0
    for i in issues(m["impl"]):
        if i["type"] in ("verify", "code-review", "merge", "investigate", "conflict-resolution") or i["parent"]:
            continue
        made = when(field(i["fm"], "created_at"))
        if end and made and (made - end).total_seconds() > 600:
            continue
        n += 1
    return n


def main(out_path):
    all_maps = list(maps())
    found, records, paths, horizon = scan_sessions(all_maps)
    tags = [l.split() for l in subprocess.check_output(["git", "-C", HERE, "for-each-ref", "--sort=creatordate", "--format=%(refname:short) %(creatordate:iso-strict)", "refs/tags/v*"], text=True).splitlines()]
    designs = []
    for m in all_maps:
        key = (m["project"], m["name"])
        agents = load_agents(found.get(key, []))
        b = boundaries(m, agents)
        recs = records.get(key, [])
        missing = sum(r["harness"] == "claude" and r["id"] not in paths for r in recs)
        timed = bool(b["spec"] and b["writing"] and b["end"] and b["end"] > b["spec"])
        d = dict(project=m["project"], map=m["name"], design_step=m["step"], has_impl=bool(m["impl"]), map_created_at=field(m["fm"], "created_at"),
                 harnesses_recorded=sorted({r["harness"] for r in recs}), sessions_read=len(found.get(key, [])), recorded_sessions_missing=missing,
                 timing_source=None, steps=None, writers=None, pipeline=None)
        writers = []
        if timed:
            steps, active, other = design_steps(agents, b)
            writers = writer_rows(agents, b)
            tickets = published(m, b["end"])
            cost = sum(s["cost_usd"] for s in steps.values() if s)
            wall = round((b["end"] - b["spec"]).total_seconds())
            before = [v for v, t in tags if when(t) <= b["end"]]
            d.update(timing_source=dict(spec_start=b["spec_from"], end=b["end_from"]), steps=steps,
                     pipeline=dict(start=b["spec"].isoformat(), end=b["end"].isoformat(), wall_s=wall, active_s=active, waiting_s=wall - active,
                                   cost_usd=round(cost, 4), other_subagent_cost_usd=other, published_tickets=tickets,
                                   cost_per_ticket_usd=round(cost / tickets, 4) if tickets else None,
                                   active_s_per_ticket=round(active / tickets, 1) if tickets else None,
                                   gx_tag_at_end_estimate=before[-1] if before else None))
        d["faults"] = faults(m, agents, b, writers)
        d["writers"] = [{k: v for k, v in w.items() if not k.startswith("_")} for w in writers] if timed else None
        d["quality"] = quality(m, paths)
        d["complete"] = timed and not missing and b["spec_from"] == "subagent"
        designs.append(d)
    json.dump(dict(generated_at=datetime.now(timezone.utc).isoformat(), transcript_horizon=horizon.isoformat(), prices_per_mtok=R.NEW, haiku_long_prices=R.HAIKU_LONG, designs=designs), open(out_path, "w"), indent=1)
    print("designs", len(designs), "complete", sum(d["complete"] for d in designs), "timed", sum(bool(d["pipeline"]) for d in designs))


if __name__ == "__main__":
    main(sys.argv[1])
