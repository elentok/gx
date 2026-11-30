"""Usage and replies of the Group size benchmark. Prints numbers, tool metadata and verdicts.

    python3 -B analyze.py spend     Claude list price so far and the live Codex weekly limit
    python3 -B analyze.py report    per-arm tables, row comparison, path check, rows.csv
"""
import collections
import csv
import datetime as dt
import glob
import heapq
import json
import os
import re
import statistics
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
BENCH = Path("/private/tmp/gx-triage-group-bench")
SNAPSHOT = str(BENCH / "snapshot")
ARMS = ("single", "pair", "quad")
VERDICTS = ("relevant", "fixed", "obsolete")
DESTINATIONS = ("implement", "research", "grilling")
KEYS = ("row", "verdict", "evidence", "destination", "estimate", "files", "questions")


def lines(path):
    with open(path) as f:
        for line in f:
            try:
                yield json.loads(line)
            except ValueError:
                continue


def stamp(text):
    return dt.datetime.fromisoformat(text.replace("Z", "+00:00"))


def results():
    out = []
    for path in sorted(glob.glob(str(BENCH / "results/*.json"))):
        text = Path(path).read_text()
        if text.strip():
            out.append(json.loads(text))
        else:
            print("UNFINISHED", path)
    return out


def claude(path):
    usage, tools, texts = {}, {}, collections.defaultdict(list)
    models = set()
    last = None
    for m in lines(path):
        if m.get("type") != "assistant" or m["message"].get("model") == "<synthetic>":
            continue
        message = m["message"]
        models.add(message["model"])
        usage[message["id"]] = message["usage"]
        for block in message["content"]:
            if block["type"] == "tool_use":
                tools[block["id"]] = (block["name"], block["input"])
            if block["type"] == "text":
                texts[message["id"]].append(block["text"])
                if message.get("stop_reason") == "end_turn":
                    last = message["id"]
    values = list(usage.values())
    total = lambda k: sum(u.get(k) or 0 for u in values)
    hour = sum((u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0) for u in values)
    row = dict(uncached=total("input_tokens"), cache_write=total("cache_creation_input_tokens"),
               cache_read=total("cache_read_input_tokens"), output=total("output_tokens"),
               responses=len(values), hour=hour, models=sorted(models),
               first=sum(values[0].get(k) or 0 for k in
                         ("input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens")) if values else 0)
    # List price per million tokens. It matches total_cost_usd of the November 30 headless runs.
    row["usd"] = (row["uncached"] * 2 + hour * 4 + (row["cache_write"] - hour) * 2.5
                  + row["cache_read"] * 0.1 + row["output"] * 10) / 1e6
    row["tools"] = [(name, args) for name, args in tools.values()]
    row["text"] = "\n".join(texts[last]) if last else ""
    return row


def codex(path):
    totals, first, text, models = None, None, "", set()
    tools, responses = [], 0
    for m in lines(path):
        p = m.get("payload") or {}
        if m.get("type") == "turn_context":
            models.add(f"{p.get('model')}/{p.get('effort')}")
        if p.get("type") == "token_count" and p.get("info"):
            if p["info"]["total_token_usage"] != totals:
                first = first or p["info"]["last_token_usage"]
                totals = p["info"]["total_token_usage"]
                responses += 1
        if m.get("type") == "response_item" and str(p.get("type", "")).endswith("_call"):
            tools.append((p.get("name") or p["type"], p.get("arguments") or p.get("input") or p.get("action") or ""))
        if p.get("type") == "task_complete":
            text = p.get("last_agent_message") or ""
    totals = totals or {}
    cached = totals.get("cached_input_tokens", 0)
    written = totals.get("cache_write_input_tokens", 0)
    return dict(uncached=totals.get("input_tokens", 0) - cached - written, cache_write=written,
                cache_read=cached, output=totals.get("output_tokens", 0), responses=responses,
                first=(first or {}).get("input_tokens", 0), models=sorted(models), tools=tools, text=text)


def codex_limit():
    """The newest weekly reading of any Codex session on this machine."""
    best = None
    days = [dt.date.today(), dt.date.today() - dt.timedelta(days=1)]
    for day in days:
        for path in glob.glob(os.path.expanduser(f"~/.codex/sessions/{day:%Y/%m/%d}/*.jsonl")):
            with open(path) as f:
                for line in f:
                    if '"rate_limits"' not in line:
                        continue
                    m = json.loads(line)
                    limits = (m.get("payload") or {}).get("rate_limits")
                    if not limits or limits.get("limit_id") != "codex":
                        continue
                    weekly = limits.get("primary") or {}
                    if weekly.get("window_minutes") == 10080 and (not best or m["timestamp"] > best[0]):
                        best = (m["timestamp"], weekly["used_percent"])
    return best


def objects(text):
    """The reply rows: the last JSON array of objects that carry a verdict."""
    found, decoder = [], json.JSONDecoder()
    for i, char in enumerate(text):
        if char == "[":
            try:
                value, _ = decoder.raw_decode(text[i:])
            except ValueError:
                continue
            if isinstance(value, list) and any(isinstance(v, dict) and "verdict" in v for v in value):
                found = value
    return found


def destination(value):
    """The one route word of a free-form destination such as "ready epic: implement"."""
    text = value.get("type", "") if isinstance(value, dict) else str(value)
    found = {word for word in DESTINATIONS if re.search(rf"\b{word}\b", text)}
    return found.pop() if len(found) == 1 else value


def invalid(obj):
    """Why a reply row is not usable. Expects a normalized destination."""
    missing = [k for k in KEYS if k not in obj]
    if missing:
        return "no " + ",".join(missing)
    if obj["verdict"] not in VERDICTS:
        return "bad verdict"
    if obj["destination"] not in DESTINATIONS:
        return "bad destination"
    if not str(obj["evidence"]).strip() or not str(obj["estimate"]).strip():
        return "empty evidence or estimate"
    if not isinstance(obj["files"], list) or not isinstance(obj["questions"], list):
        return "files or questions not a list"
    return ""


def tokens(estimate):
    """The first number of an estimate, in thousands."""
    m = re.search(r"(\d+(?:\.\d+)?)\s*[kK]", str(estimate))
    if m:
        return float(m.group(1))
    return float(estimate) / 1000 if str(estimate).isdigit() and int(estimate) >= 1000 else None


def outside(kind, tools):
    """Tool paths that leave the snapshot."""
    bad = []
    for name, args in tools:
        if kind == "claude":
            if name not in ("Read", "Grep", "Glob"):
                bad.append(f"{name}")
                continue
            for key in ("file_path", "path", "pattern"):
                value = str(args.get(key, ""))
                if name == "Grep" and key == "pattern":
                    continue
                if (value.startswith(("/", "~")) and not value.startswith(SNAPSHOT)) or ".." in value.split("/"):
                    bad.append(f"{name} {value}")
        else:
            text = args if isinstance(args, str) else json.dumps(args)
            for value in re.findall(r"(?:/Users|/private|/tmp|/var|~)/[\w./~-]*", text):
                if not value.startswith(SNAPSHOT):
                    bad.append(f"{name} {value}")
            if re.search(r"\bgx tickets\b|/notes\b|\.local/share/gx|require_escalated", text):
                bad.append(f"{name} flagged: " + re.search(
                    r"gx tickets|/notes|\.local/share/gx|require_escalated", text).group(0))
    return bad


def collect():
    out = []
    for r in results():
        parse = claude if r["kind"] == "claude" else codex
        data = parse(r["transcript"]) if r.get("transcript") and os.path.exists(r["transcript"]) else None
        if not data:
            print("NO TRANSCRIPT", r["kind"], r["job"], r.get("error"))
            continue
        out.append({**r, **data})
    return out


def spend():
    done = collect()
    total = sum(x["usd"] for x in done if x["kind"] == "claude")
    print(f"claude usd {total:.3f} sessions {sum(x['kind'] == 'claude' for x in done)}")
    for arm in ARMS:
        values = [x["usd"] for x in done if x["kind"] == "claude" and x["arm"] == arm]
        if values:
            print(f"  {arm}: n={len(values)} mean ${statistics.mean(values):.3f} max ${max(values):.3f}")
    print("codex weekly", codex_limit(), "sessions", sum(x["kind"] == "codex" for x in done))
    for x in done:
        if x.get("error"):
            print("ERROR", x["kind"], x["job"], x["error"])
        bad = outside(x["kind"], x["tools"])
        if bad:
            print("PATH", x["kind"], x["job"], bad[:8])


def wall(durations, width=6):
    slots = [0.0] * width
    for d in durations:
        heapq.heappush(slots, heapq.heappop(slots) + d)
    return max(slots)


def report():
    done = collect()
    workers = [x for x in done if x["arm"] != "probe"]
    jobs = json.loads((BENCH / "jobs.json").read_text())
    table = {}
    for x in workers:
        replies = {}
        for obj in objects(x["text"]):
            if isinstance(obj, dict):
                try:
                    replies.setdefault(int(str(obj.get("row")).strip()), obj)
                except ValueError:
                    print("BAD ROW KEY", x["kind"], x["job"])
        extra = set(replies) - set(x["rows"])
        if extra:
            print("EXTRA ROWS", x["kind"], x["job"], extra)
        x["saved"] = 0
        for row in x["rows"]:
            obj = replies.get(row)
            raw = (obj or {}).get("destination")
            if obj and "destination" in obj:
                obj = dict(obj, destination=destination(raw))
            why = "missing" if obj is None else invalid(obj)
            x["saved"] += not why
            strict = not why and isinstance(raw, str) and raw in DESTINATIONS
            x["strict"] = x.get("strict", 0) + strict
            table[x["kind"], x["arm"], row] = dict(obj or {}, why=why, job=x["job"], strict=strict, destination_raw=raw)

    for kind in ("claude", "codex"):
        print(f"\n== {kind}")
        for arm in ARMS:
            mine = sorted((x for x in workers if x["kind"] == kind and x["arm"] == arm), key=lambda x: x["job"])
            if not mine:
                continue
            saved = sum(x["saved"] for x in mine)
            rows = sum(len(x["rows"]) for x in mine)
            planned = [j for j in jobs if j["arm"] == arm]
            total = {k: sum(x[k] for x in mine) for k in ("uncached", "cache_write", "cache_read", "output", "responses")}
            usd = sum(x.get("usd", 0) for x in mine)
            secs = [x["seconds"] for x in mine]
            print(f"{arm}: workers {len(mine)}/{len(planned)} rows {rows} saved {saved} lost {rows - saved} "
                  f"strict_destination {sum(x['strict'] for x in mine)}")
            print("  total", total, f"usd {usd:.3f} summed_s {sum(secs):.0f} wall6_s {wall(secs):.0f} max_s {max(secs):.0f}")
            if saved:
                print("  per saved", {k: round(v / saved) for k, v in total.items()},
                      f"input_all {round((total['uncached'] + total['cache_write'] + total['cache_read']) / saved)}",
                      f"usd {usd / saved:.4f} summed_s {sum(secs) / saved:.1f} wall6_s {wall(secs) / saved:.1f}",
                      f"launches {len(mine) / saved:.3f}")
            print("  first context median", statistics.median(x["first"] for x in mine),
                  "models", sorted({m for x in mine for m in x["models"]}),
                  "tools", dict(collections.Counter(n for x in mine for n, _ in x["tools"])))
            print("  per group usd/uncached/read/out:")
            for g in range(1, 7):
                part = [x for x in mine if x["group"] == g]
                print("   ", g, len(part), f"{sum(x.get('usd', 0) for x in part):.3f}",
                      *[sum(x[k] for x in part) for k in ("uncached", "cache_write", "cache_read", "output")],
                      round(sum(x["seconds"] for x in part)))
        mine = [x for x in workers if x["kind"] == kind]
        if mine:
            began = min(stamp(x["began"]) for x in mine)
            ended = max(stamp(x["ended"]) for x in mine)
            print("run began", began, "ended", ended)

    print("\n== rows (verdict/destination/estimate)")
    order = list(dict.fromkeys(r for j in jobs for r in j["rows"]))
    cell = lambda v: "-" if v is None else (v["why"] or f"{v['verdict']}/{v['destination']}/{tokens(v['estimate'])}")
    for row in order:
        for kind in ("claude", "codex"):
            values = [table.get((kind, arm, row)) for arm in ARMS]
            single = values[0]
            diff = [arm for arm, v in zip(ARMS[1:], values[1:]) if v and single and not v["why"] and not single["why"]
                    and (v["verdict"], v["destination"]) != (single["verdict"], single["destination"])]
            print(row, kind, " | ".join(cell(v) for v in values), "DIFF " + ",".join(diff) if diff else "")

    print("\n== estimates against single")
    for kind in ("claude", "codex"):
        for arm in ARMS:
            got = [tokens(table[kind, arm, r].get("estimate")) for r in order if (kind, arm, r) in table]
            got = [g for g in got if g]
            ratios = []
            for r in order:
                a, b = table.get((kind, arm, r)), table.get((kind, "single", r))
                if a and b and tokens(a.get("estimate")) and tokens(b.get("estimate")):
                    ratios.append(tokens(a["estimate"]) / tokens(b["estimate"]))
            if got:
                far = sum(q > 1.5 or q < 1 / 1.5 for q in ratios)
                same = [table.get((kind, arm, r)) for r in order]
                pairs = [(v, table.get((kind, "single", r))) for v, r in zip(same, order)]
                pairs = [(a, b) for a, b in pairs if a and b and not a["why"] and not b["why"]]
                print(kind, arm, f"median {statistics.median(got)}K sum {sum(got):.0f}K ratio median "
                      f"{statistics.median(ratios):.2f} over1.5x {far}/{len(ratios)}",
                      f"verdict same {sum(a['verdict'] == b['verdict'] for a, b in pairs)}/{len(pairs)}",
                      f"destination same {sum(a['destination'] == b['destination'] for a, b in pairs)}/{len(pairs)}",
                      f"questions {sum(len(a['questions']) for a, _ in pairs)}",
                      f"files shared {statistics.mean(shared(a, b) for a, b in pairs):.2f}",
                      f"evidence words {statistics.median(len(str(a['evidence']).split()) for a, _ in pairs)}")

    print("\n== paths outside the snapshot")
    for x in done:
        bad = outside(x["kind"], x["tools"])
        if bad:
            print(x["kind"], x["job"], sorted(set(bad)))
    print("checked sessions", len(done), "tool calls", sum(len(x["tools"]) for x in done))

    (BENCH / "table.json").write_text(json.dumps(
        [dict(harness=k, arm=a, row_id=r, **v) for (k, a, r), v in table.items()], indent=1))
    with open(HERE / "rows.csv", "w", newline="") as f:
        out = csv.writer(f, lineterminator="\n")
        out.writerow("harness arm row group job saved strict why verdict destination destination_raw estimate_k estimate "
                     "files questions "
                     "job_rows job_seconds job_uncached job_cache_write job_cache_read job_output job_responses job_usd".split())
        by = {(x["kind"], x["job"]): x for x in workers}
        for (kind, arm, row), v in sorted(table.items()):
            x = by[kind, v["job"]]
            raw = v["destination_raw"]
            out.writerow([kind, arm, row, x["group"], v["job"], int(not v["why"]), int(v["strict"]), v["why"],
                          v.get("verdict"), v.get("destination"),
                          raw if isinstance(raw, str) else json.dumps(raw), tokens(v.get("estimate")),
                          str(v.get("estimate"))[:20].split(" ")[0], len(v.get("files") or []),
                          len(v.get("questions") or []), len(x["rows"]), round(x["seconds"], 1), x["uncached"],
                          x["cache_write"], x["cache_read"], x["output"], x["responses"],
                          round(x["usd"], 4) if kind == "claude" else ""])


def shared(a, b):
    """The Jaccard overlap of two file lists, ignoring line numbers."""
    clean = lambda v: {re.sub(r"[:\s(].*$", "", str(f)) for f in v.get("files") or []}
    x, y = clean(a), clean(b)
    return len(x & y) / len(x | y) if x | y else 1.0


if __name__ == "__main__":
    {"spend": spend, "report": report}[sys.argv[1]]()
