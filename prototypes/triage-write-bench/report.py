"""PROTOTYPE, throwaway. Tables and rows.csv of the Write worker benchmark (gx:optimize-triage/10).

    python3 -B report.py [--csv PATH]

Prints numbers, tool metadata, check misses and judge grades. Never transcript text.
"""
import argparse
import collections
import csv
import glob
import json
import re
from pathlib import Path

import analyze
import judge
import part2
import prepare

BENCH = prepare.BENCH
SRC = str(part2.SRC)
OLD_RUNS = Path.home() / ".claude/projects/-Users-david-dev-gx-main/c90d2a93-7046-423a-9067-bf5068e25563/subagents"
OLD_TICKETS = 127
KEYS = ("responses", "uncached", "cache_write", "cache_read", "output", "usd", "seconds")


def outside(result):
    """Tool paths of one worker that leave the source copy."""
    bad = []
    for m in analyze.lines(result["transcript"]):
        if result["harness"] == "claude" and m.get("type") == "assistant":
            for b in m["message"]["content"]:
                if b["type"] != "tool_use" or b["name"] not in ("Read", "Grep", "Glob"):
                    continue
                for key in ("file_path", "path"):
                    value = str(b["input"].get(key, ""))
                    if (value.startswith(("/", "~")) and not value.startswith(SRC)) or ".." in value.split("/"):
                        bad.append(value)
        p = m.get("payload") or {}
        if result["harness"] == "codex" and p.get("type") == "custom_tool_call":
            for value in re.findall(r"(?<![\w.])(?:/Users|/private|/tmp|/var|~)/[\w./~-]*", str(p.get("input"))):
                if not value.startswith(SRC):
                    bad.append(value)
    return bad


def workers():
    out = []
    for r in part2.results():
        parts = r["id"].split("-")
        if parts[1][:2] not in ("vf", "vc", "w1", "w2", "w4"):
            continue
        parse = analyze.claude if r["harness"] == "claude" else analyze.codex
        data = parse(r["transcript"])
        if r["harness"] == "codex":
            data["uncached"] = data["input"] - data["cache_read"] - data["cache_write"]
        calls = list(analyze.lines(BENCH / "mcp" / r["id"] / "calls.jsonl"))
        saved = list((BENCH / "mcp" / r["id"] / "saved").glob("*.json"))
        out.append(dict(data, id=r["id"], harness=r["harness"], arm=parts[1], rows=r["rows"], error=r.get("error"),
                        seconds=r["seconds"], outside=outside(r), saved=[json.loads(p.read_text()) for p in saved],
                        refusals=sum(c.get("event") == "call" and c["tool"].startswith("submit") and c["error"]
                                     for c in calls),
                        history_errors=sum(c.get("event") == "call" and c["tool"] == "git_history" and c["error"]
                                           for c in calls)))
    return out


def first_attempt(job):
    path = BENCH / "mcp" / job / "attempts/1/check.json"
    return json.loads(path.read_text())["passed"] if path.exists() else None


def accepted(x):
    """No serious fault and no serious grade. One judge reply marked such a version acceptable."""
    return not any(f["severity"] == "serious" for f in x["faults"]) and "serious" not in x["grades"].values()


def per_accepted(done, judged):
    """Tickets and cost per accepted ticket and row, the plan's winner measure."""
    for arm in judge.ARMS:
        rows = [row for row in judge.ROWS if arm in judged.get(row, {})]
        tickets = {row: len(judge.old_tickets(row) if arm == "old" else judge.new_tickets(arm, row)) for row in rows}
        ok = [row for row in rows if accepted(judged[row][arm])]
        good = sum(tickets[row] for row in ok)
        print(arm, "rows", len(rows), "tickets", sum(tickets.values()), "accepted rows", len(ok), "tickets", good,
              "not accepted", [row for row in rows if row not in ok], "tickets by row",
              [tickets.get(row, 0) for row in judge.ROWS])
        if arm == "old":
            continue
        harness, size = {"c": "claude", "x": "codex"}[arm[0]], arm[2:]
        mine = [w for w in done if w["harness"] == harness and w["arm"] == size]
        sums = {k: sum(w[k] for w in mine) for k in ("uncached", "cache_write", "cache_read", "output")}
        usd, total = sum(w.get("usd", 0) for w in mine), sum(sums.values())
        # Input-token equivalents: write 1.25, read 0.1, output 5 (Claude list) or 8 (assumed for Codex).
        weighted = (sums["uncached"] + 1.25 * sums["cache_write"] + 0.1 * sums["cache_read"]
                    + (5 if harness == "claude" else 8) * sums["output"])
        print(f"   per accepted ticket: usd {usd / good:.3f} tokens {total // good} weighted {int(weighted) // good} "
              f"not-cached-read {(total - sums['cache_read']) // good} | per accepted row: usd {usd / len(ok):.3f} "
              f"tokens {total // len(ok)}")


def verdicts():
    out = {}
    for path in glob.glob(str(BENCH / "judge/*.result.json")):
        row = int(Path(path).name.split(".")[0])
        text = Path(path).read_text()
        if not text.strip():
            continue
        data = json.loads(text)
        found = re.findall(r"```json\s*(\{.*?\})\s*```", data.get("result") or "", re.S)
        if not found:
            print("NO JUDGE JSON", row, data.get("subtype"))
            continue
        reply = json.loads(found[-1])
        key = json.loads((BENCH / f"judge/{row}.key.json").read_text())
        out[row] = {key[letter]: dict(v, rank=reply["ranking"].index(letter) + 1)
                    for letter, v in reply["versions"].items()}
        out[row]["_cost"] = data["total_cost_usd"]
    return out


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--csv")
    args = parser.parse_args()
    done, judged = workers(), verdicts()
    old = collections.Counter()
    for path in glob.glob(str(OLD_RUNS / "*.jsonl")):
        data = analyze.claude(path)
        old.update({k: data[k] for k in ("responses", "uncached", "cache_write", "cache_read", "output", "usd")})
    print("old per ticket", {k: round(v / OLD_TICKETS, 4) for k, v in old.items()}, "total", dict(old))
    arms = collections.defaultdict(list)
    for w in done:
        arms[w["harness"], w["arm"]].append(w)
    for (harness, arm), mine in sorted(arms.items()):
        total = {k: round(sum(w.get(k, 0) for w in mine), 4) for k in KEYS}
        rows = sum(len(w["rows"]) for w in mine)
        print(f"\n== {harness} {arm}: workers {len(mine)} rows {rows}")
        print("  total", total)
        print("  per row", {k: round(v / rows, 4) for k, v in total.items()},
              "tokens", round((total["uncached"] + total["cache_write"] + total["cache_read"] + total["output"]) / rows))
        print("  first input", sorted(w["first_input"] for w in mine))
        print("  refusals", sum(w["refusals"] for w in mine), "history errors", sum(w["history_errors"] for w in mine),
              "errors", [(w["id"], w["error"]) for w in mine if w["error"]])
        print("  outside paths", sorted({p for w in mine for p in w["outside"]})[:8],
              "error results", dict(sum((collections.Counter(w.get("error_results") or {}) for w in mine),
                                        collections.Counter())))
        if harness == "claude":
            print("  ephemeral 1h", sum(w["ephemeral_1h"] for w in mine), "max request gap per worker",
                  {w["id"]: w["max_gap_requests_s"] for w in mine}, "max response gap",
                  max(w["max_gap_responses_s"] for w in mine))
        else:
            print("  max response gap per worker", {w["id"]: w["max_gap_responses_s"] for w in mine},
                  "weekly", sorted({x for w in mine for x in w["weekly_percent"] or []}))
        if arm.startswith("w"):
            final = collections.Counter()
            for w in mine:
                tickets = [t for s in w["saved"] for t in s["tickets"]]
                ok = bool(w["saved"]) and w["saved"][0]["passed"]
                final.update(tickets=len(tickets), passed_tickets=len(tickets) if ok else 0,
                             saved_rows=len({t["row"] for t in tickets}),
                             first_pass_workers=bool(first_attempt(w["id"])), passed_workers=ok)
            print("  check", dict(final))
    if judged:
        print("\n== judge", "rows", sorted(judged), "usd", round(sum(v["_cost"] for v in judged.values()), 2))
        for arm in judge.ARMS:
            mine = [(row, v[arm]) for row, v in sorted(judged.items()) if arm in v]
            grades = collections.Counter(f"{c}:{x['grades'][c]}" for _, x in mine for c in judge.CRITERIA)
            serious = [(row, sum(f["severity"] == "serious" for f in x["faults"])) for row, x in mine]
            print(arm, "judged", len(mine), "acceptable", sum(x["acceptable"] for _, x in mine),
                  "serious faults", sum(n for _, n in serious), "rows with serious", [r for r, n in serious if n],
                  "minor", sum(f["severity"] != "serious" for _, x in mine for f in x["faults"]),
                  "mean rank", round(sum(x["rank"] for _, x in mine) / max(1, len(mine)), 2))
            print("   ", dict(sorted(grades.items())))
    if judged:
        per_accepted(done, judged)
    if args.csv:
        write_csv(args.csv, done, judged)


def write_csv(path, done, judged):
    old = json.loads((BENCH / "oldcheck/summary.json").read_text())
    rescored = json.loads((BENCH / "rescore/summary.json").read_text())
    head = ("harness arm row job job_rows tickets estimate saved check_passed_run "
            "check_passed_at_revision job_submit_refusals job_seconds job_responses job_uncached job_cache_write "
            "job_cache_read job_output job_usd job_max_gap_s judge_acceptable judge_serious judge_minor "
            "judge_rank " + " ".join(judge.CRITERIA)).split()

    def judgement(row, arm):
        x = judged.get(row, {}).get(arm)
        if not x:
            return [""] * (4 + len(judge.CRITERIA))
        serious = sum(f["severity"] == "serious" for f in x["faults"])
        return [int(accepted(x)), serious, len(x["faults"]) - serious, x["rank"],
                *[x["grades"][c] for c in judge.CRITERIA]]

    with open(path, "w", newline="") as f:
        out = csv.writer(f, lineterminator="\n")
        out.writerow(head)
        for row in judge.ROWS:
            o = old[str(row)]
            out.writerow(["claude", "old", row, "", "", o["tickets"], sum(o["estimates"]), 1, "", int(o["passed"])]
                         + [""] * 9 + judgement(row, "old"))
        for w in sorted(done, key=lambda w: w["id"]):
            short = w["harness"][0] if w["harness"] == "claude" else "x"
            for row in w["rows"]:
                if w["arm"].startswith("w"):
                    tickets = [t for s in w["saved"] for t in s["tickets"] if t["row"] == row]
                    count, estimate = len(tickets), sum(t["estimate"] for t in tickets)
                    saved, passed = int(bool(tickets)), int(bool(tickets) and w["saved"][0]["passed"])
                    grades = judgement(row, f"{short}-{w['arm']}")
                    attempts = rescored.get(w["id"], {})
                    fixed = int(saved and attempts[max(attempts)]["passed"])
                else:
                    mine = [s for s in w["saved"] if s["row"] == row]
                    count, saved, passed = 0, int(bool(mine)), ""
                    estimate = mine[0]["estimate"] if mine else ""
                    grades, fixed = [""] * (4 + len(judge.CRITERIA)), ""
                out.writerow([w["harness"], w["arm"], row, w["id"], len(w["rows"]), count, estimate, saved, passed, fixed,
                              w["refusals"], round(w["seconds"], 1), w["responses"], w["uncached"], w["cache_write"],
                              w["cache_read"], w["output"], w.get("usd", ""),
                              w.get("max_gap_requests_s", w["max_gap_responses_s"])] + grades)


if __name__ == "__main__":
    main()
