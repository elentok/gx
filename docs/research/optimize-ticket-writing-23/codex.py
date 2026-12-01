#!/usr/bin/env python3
"""Check what Codex rollouts on this machine say about Design steps and per-subagent usage.

Run: python3 -I codex.py OUT.json
Reads ~/.codex/{sessions,archived_sessions} (.jsonl and .jsonl.zst). Read-only. Prints and
stores counts only, never transcript contents.
"""
import collections, glob, json, os, re, subprocess, sys

STEPS = {
    "step spec|review|create-tickets": r"gx agent step (spec|review|create-tickets)\b",
    "--design-step spec..branch": r"--design-step[ =](spec|review|grill-findings|create-tickets|branch)\b",
    "gx tickets draft": r"gx tickets draft\b",
    "gx tickets publish": r"gx tickets publish\b",
}


def lines(path):
    if path.endswith(".zst"):
        text = subprocess.run(["zstd", "-dc", path], capture_output=True, text=True, check=True).stdout
    else:
        text = open(path, errors="replace").read()
    for line in text.splitlines():
        try:
            yield json.loads(line)
        except ValueError:
            continue


def main(out):
    home = os.path.expanduser("~/.codex")
    files = [f for d in ("sessions", "archived_sessions") for f in glob.glob(f"{home}/{d}/**/*.jsonl*", recursive=True)]
    c = collections.Counter()
    step_hits, threads, dates = [], {}, []
    for f in files:
        it = lines(f)
        first = next(it, None)
        if not first:
            continue
        meta = first.get("payload", {})
        dates.append(meta.get("timestamp", "")[:10])
        src = meta.get("source")
        child = isinstance(src, dict) and "subagent" in src
        counts = []
        hits = collections.Counter()
        for d in it:
            p = d.get("payload") or {}
            if p.get("type") == "token_count" and p.get("info"):
                counts.append(p["info"])
            elif p.get("type") in ("function_call", "custom_tool_call"):
                args = str(p.get("arguments") or p.get("input") or "")
                for name, rx in STEPS.items():
                    if re.search(rx, args):
                        hits[name] += 1
                if p.get("name") == "spawn_agent":
                    c["spawn_agent calls"] += 1
        c["rollouts"] += 1
        c["child rollouts" if child else "top rollouts"] += 1
        if hits:
            cwd = (meta.get("cwd") or "").rstrip("/")
            step_hits.append(dict(date=meta.get("timestamp", "")[:10], child=child, design_cwd=cwd.endswith("-design"), hits=dict(hits)))
        total = counts[-1]["total_token_usage"]["total_tokens"] if counts else None
        threads[meta.get("id")] = dict(child=child, parent=meta.get("parent_thread_id"), total=total, counts=counts)
        if child:
            c["child with token_count"] += bool(counts)
            for k in ("parent_thread_id", "agent_nickname", "agent_path", "agent_role"):
                c["child has " + k] += bool(meta.get(k))
            # A first total equal to its own request means no parent tokens are in it.
            if counts:
                a = counts[0]
                zero = a["total_token_usage"]["total_tokens"] == a["last_token_usage"]["total_tokens"]
                c["child first total starts from zero" if zero else "child first total carries earlier tokens"] += 1
    # Does a parent's cumulative total hold its children? It does not if every rise of the
    # total equals that request's own last_token_usage.
    parents = {t["parent"] for t in threads.values() if t["child"] and t["parent"]}
    for pid in parents:
        t = threads.get(pid)
        if not t or not t["counts"]:
            c["parent missing or without counts"] += 1
            continue
        prev, extra, drop = None, 0, 0
        for info in t["counts"]:
            now = info["total_token_usage"]["total_tokens"]
            if prev is not None and now != prev:
                rise = now - prev
                if rise != info["last_token_usage"]["total_tokens"]:
                    extra += 1
            prev = now
        c["parents checked"] += 1
        c["parents whose total rose by more than own requests" if extra else "parents whose total is own requests only"] += 1
    res = dict(counts=dict(c), first=min(dates), last=max(dates), step_hits=step_hits)
    json.dump(res, open(out, "w"), indent=1)
    print(json.dumps(res, indent=1))


if __name__ == "__main__":
    main(sys.argv[1])
