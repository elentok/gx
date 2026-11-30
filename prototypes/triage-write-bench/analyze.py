"""PROTOTYPE, throwaway. Usage and tool metadata of the Write worker benchmark runs.

    python3 -B analyze.py [job id ...]

Prints numbers, tool names, MCP call outcomes and saved row names. Never transcript text.
"""
import collections
import datetime as dt
import json
import sys
from pathlib import Path

BENCH = Path("/private/tmp/gx-triage-write-bench")


def lines(path):
    with open(path) as f:
        for line in f:
            try:
                yield json.loads(line)
            except ValueError:
                continue


def stamp(text):
    return dt.datetime.fromisoformat(text.replace("Z", "+00:00"))


def gap(times):
    times = sorted(times)
    return max(((b - a).total_seconds() for a, b in zip(times, times[1:])), default=0)


def claude(path):
    usage, tools, requests, results = {}, {}, {}, collections.Counter()
    first_tools, instructions, modes, sent = None, [], set(), []
    for m in lines(path):
        kind, attachment = m.get("type"), m.get("attachment") or {}
        if kind == "permission-mode":
            modes.add(m.get("permissionMode"))
        if kind == "api-request" and m.get("querySource") == "repl_main_thread":
            sent.append(stamp(m["timestamp"]))
        if attachment.get("type") == "prompt_snapshot" and attachment.get("tools") and first_tools is None:
            first_tools = [t["name"] for t in attachment["tools"]]
        if attachment.get("type") == "instructions":
            instructions += [f"{f.get('type')}:{f.get('path')}" for f in attachment["files"]]
        message = m.get("message") or {}
        if kind == "user" and isinstance(message.get("content"), list):
            for block in message["content"]:
                if isinstance(block, dict) and block.get("type") == "tool_result" and block.get("is_error"):
                    text = json.dumps(block.get("content"))
                    name = tools.get(block["tool_use_id"], "?")
                    why = ("gx refusal" if "gx refused" in text else
                           "permission" if "permission" in text.lower() or "denied" in text.lower() else "other")
                    results[f"{name}: {why}"] += 1
        if kind != "assistant" or message.get("model") == "<synthetic>":
            continue
        usage[message["id"]] = message["usage"]
        requests.setdefault(message["id"], stamp(m["timestamp"]))
        for block in message["content"]:
            if block["type"] == "tool_use":
                tools[block["id"]] = block["name"]
    values = list(usage.values())
    total = lambda k: sum(u.get(k) or 0 for u in values)
    ttl = lambda k: sum((u.get("cache_creation") or {}).get(k, 0) for u in values)
    out = dict(responses=len(values), uncached=total("input_tokens"), cache_write=total("cache_creation_input_tokens"),
               cache_read=total("cache_read_input_tokens"), output=total("output_tokens"),
               ephemeral_5m=ttl("ephemeral_5m_input_tokens"), ephemeral_1h=ttl("ephemeral_1h_input_tokens"),
               first_input=sum(values[0].get(k) or 0 for k in
                               ("input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens")) if values else 0)
    out["usd"] = round((out["uncached"] * 2 + out["ephemeral_1h"] * 4 + (out["cache_write"] - out["ephemeral_1h"]) * 2.5
                        + out["cache_read"] * 0.1 + out["output"] * 10) / 1e6, 4)
    out.update(first_tools=first_tools, instructions=instructions, permission_modes=sorted(modes),
               calls=dict(collections.Counter(tools.values())), error_results=dict(results),
               max_gap_requests_s=round(gap(sent), 1), max_gap_responses_s=round(gap(requests.values()), 1),
               api_requests=len(sent))
    return out


def codex(path):
    first_tools, totals, first, responses = None, {}, None, []
    calls, contexts, used, flagged = collections.Counter(), set(), [], collections.Counter()
    for m in lines(path):
        p = m.get("payload") or {}
        if p.get("type") == "additional_tools" and first_tools is None:
            first_tools = [f"{t['name']}.{s['name']}" for t in p["tools"] for s in t.get("tools") or [t]]
        if m.get("type") == "turn_context":
            contexts.add((p.get("model"), p.get("effort"), p.get("approval_policy"),
                          (p.get("active_permission_profile") or {}).get("id")))
        if m.get("type") == "token_usage_record":
            first = first or p["usage"]
            totals = p["thread_token_usage"]
            responses.append(stamp(m["timestamp"]))
        if p.get("type") == "token_count" and p.get("rate_limits"):
            used.append(p["rate_limits"]["primary"]["used_percent"])
        if m.get("type") == "response_item":
            if str(p.get("type", "")).endswith("_call"):
                calls[p.get("name") or p["type"]] += 1
                code = str(p.get("input") or "")
                for inner in ("apply_patch", "write_stdin", "request_user_input", "view_image"):
                    if f"tools.{inner}" in code:
                        calls[f"exec>{inner}"] += 1
            if str(p.get("type", "")).endswith("_output"):
                text = json.dumps(p.get("output"))
                for marker in ("requires approval", "Operation not permitted", "gx refused", "rejected"):
                    if marker in text:
                        flagged[marker] += 1
        if "approval" in str(p.get("type", "")) and "request" in str(p.get("type", "")):
            flagged["approval request event"] += 1
    cached = totals.get("cached_input_tokens", 0)
    return dict(responses=len(responses), input=totals.get("input_tokens", 0), cache_read=cached,
                cache_write=totals.get("cache_write_input_tokens", 0), output=totals.get("output_tokens", 0),
                reasoning=totals.get("reasoning_output_tokens", 0), first_input=(first or {}).get("input_tokens", 0),
                first_tools=first_tools, contexts=sorted(contexts), calls=dict(calls), output_markers=dict(flagged),
                weekly_percent=[used[0], used[-1]] if used else None,
                max_gap_responses_s=round(gap(responses), 1))


def main():
    spent = 0
    for path in sorted((BENCH / "results").glob("*.json")):
        text = path.read_text()
        if not text.strip():
            print("UNFINISHED", path.stem)
            continue
        r = json.loads(text)
        data = {}
        if r["transcript"] and Path(r["transcript"]).exists():
            data = (claude if r["harness"] == "claude" else codex)(r["transcript"])
        spent += data.get("usd", 0)
        if sys.argv[1:] and r["id"] not in sys.argv[1:]:
            continue
        calls = BENCH / "mcp" / r["id"] / "calls.jsonl"
        mcp = [(c["tool"], "refused/error" if c["error"] else "ok", c["rows"])
               for c in (lines(calls) if calls.exists() else []) if c["event"] == "call"]
        saved = sorted(p.stem for p in (BENCH / "mcp" / r["id"] / "saved").glob("*.json"))
        print(f"== {r['id']} seconds {r['seconds']:.0f} error {r.get('error')}")
        print("  ", json.dumps(data))
        print("   mcp", mcp, "saved", saved)
        print("   transcript", r["transcript"])
    print(f"claude list price, all runs: ${spent:.4f}")


if __name__ == "__main__":
    main()
