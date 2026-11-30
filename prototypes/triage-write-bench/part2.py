"""PROTOTYPE, throwaway. Part 2 of the Write worker benchmark (gx:optimize-triage/10).

    python3 -B part2.py setup          clean source copy, check store, check gx
    python3 -B part2.py verify         write the Verify jobs and run them in waves
    python3 -B part2.py write [--only w4,w1,w2]
                                       write the Write jobs from the facts replies and run them
    python3 -B part2.py spend          spend so far

Each wave is gated against the stop lines (totals with Part 1). A job with a result file never
starts again. Worker inputs travel in the prompt, so no worker can read another row's inputs.
"""
import argparse
import datetime as dt
import glob
import json
import os
import statistics
import subprocess as sp
import sys
from pathlib import Path

import analyze
import prepare

BENCH, REPO, REVISION = prepare.BENCH, prepare.REPO, prepare.REVISION
HERE = prepare.HERE
SRC = BENCH / "src"
GROUPS = ((750, 751, 706, 752), (711, 723, 725, 726), (756, 757, 772, 774))
CLAUDE_STOP, JUDGE_RESERVE = 35.0, 11.0
CODEX_BASE, CODEX_STOP = 46.0, 11.0
PRIOR_USD_PER_ROW = {"vf": 0.25, "vc": 0.25, "w1": 0.35, "w2": 0.30, "w4": 0.28}
PRIOR_POINTS_PER_ROW = 0.15


def verify_prompt(rows, facts):
    rubric = prepare.rubric() + "Under 300 words per row."
    inputs = "".join(f"\n\n===== Row {r}: the filed follow-up =====\n\n{prepare.followup(r)[0]}" for r in rows)
    extra = " Also give the files, functions and tests you found." if facts else ""
    return (rubric + f"\nInputs, {len(rows)} row(s), all below. Verify every row and judge each on its own. "
            "Use only files under the current working directory and the gx git_history tool. Report uncertainty if "
            "relevant evidence is unavailable. Change no files. Always give an estimate, and use [] for no "
            "questions." + extra + "\nSave each row with the gx submit_verdict tool, one call per row. If gx refuses, "
            "fix the reason and call again. When every row is saved, reply with the words VERIFY COMPLETE and stop."
            + inputs)


def facts_of(harness, row):
    found = []
    for number in range(1, 4):
        path = BENCH / "mcp" / f"{harness}-vf-g{number}" / "saved" / f"{row}.json"
        if path.exists():
            found.append(json.loads(path.read_text()))
    assert len(found) == 1, (harness, row, len(found))
    return found[0]


def write_prompt(harness, rows):
    rules = (HERE / "writer-rules.md").read_text()
    parts = []
    for row in rows:
        body, decisions = prepare.followup(row)
        fact = facts_of(harness, row)
        facts = "\n".join(f"- {k}: {json.dumps(fact[k]) if not isinstance(fact[k], str) else fact[k]}"
                          for k in ("verdict", "evidence", "estimate", "files", "functions", "tests", "dependsOn")
                          if k in fact)
        answers = decisions or "## Decisions\n\n(no questions were asked)\n"
        parts.append(f"\n\n===== Row {row}: the filed follow-up =====\n\n{body}\n===== Row {row}: verify facts "
                     f"=====\n\n{facts}\n\n===== Row {row}: the person's answers =====\n\n{answers}")
    return (rules + f"\n\n# Your assignment\n\nThe person approved {len(rows)} row(s) for the ready epic. Write the "
            "ticket of each row, or several chained tickets for a row that is too big for one. The inputs are all "
            "below. Use only files under the current working directory (the code the tickets will change) and the gx "
            "git_history tool. Change no files.\nSave the tickets of all your rows in one gx submit_tickets call, each "
            "with its estimate in tokens. `blockedBy` is a list of 1-based positions in that call. If gx refuses, fix "
            "every reason and call again. When they are saved, reply with the words WRITE COMPLETE and stop."
            + "".join(parts))


def job(ident, harness, rows, tools, prompt, minutes, **extra):
    out = dict(id=ident, harness="claude" if harness == "c" else "codex", rows=list(rows), tools=tools,
               prompt=prompt, minutes=minutes, refuse=0, cwd=str(SRC), **extra)
    if harness == "c":
        out["disallow"] = ["mcp__easel__chart"]
    return out


def verify_jobs():
    tools = ["submit_verdict", "git_history"]
    return [job(f"{h}-{kind}-g{n}", h, rows, tools, verify_prompt(rows, kind == "vf"), 18, compact=kind == "vc")
            for h in "cx" for kind in ("vf", "vc") for n, rows in enumerate(GROUPS, 1)]


def write_jobs():
    tools = ["submit_tickets", "git_history"]
    out = []
    for h, sizes in (("c", (4, 1, 2)), ("x", (4, 1))):
        for size in sizes:
            for group in GROUPS:
                for at in range(0, 4, size):
                    rows = group[at:at + size]
                    ident = f"{h}-w{size}-{'-'.join(map(str, rows))}"
                    out.append(job(ident, h, rows, tools, write_prompt(h, rows), 10 + 3 * size, check=True))
    return out


def arm(ident):
    return ident.split("-")[1]


def results():
    out = []
    for path in sorted((BENCH / "results").glob("*.json")):
        text = path.read_text()
        if text.strip():
            out.append(json.loads(text))
    return out


def judge_usd():
    return sum(json.loads(Path(p).read_text()).get("total_cost_usd", 0)
               for p in glob.glob(str(BENCH / "judge/*.result.json")))


def claude_usd():
    return sum(analyze.claude(r["transcript"])["usd"] for r in results()
               if r["harness"] == "claude" and r.get("transcript") and os.path.exists(r["transcript"]))


def codex_limit():
    """The newest weekly reading of any Codex session of the last days: (time, percent)."""
    best = None
    for path in glob.glob(os.path.expanduser("~/.codex/sessions/*/*/*/*.jsonl")):
        if dt.datetime.now().timestamp() - os.path.getmtime(path) > 2 * 86400:
            continue
        with open(path, errors="replace") as f:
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


def gate(wave):
    spent, judges = claude_usd(), judge_usd()
    claude = [j for j in wave if j["harness"] == "claude"]
    codex = [j for j in wave if j["harness"] == "codex"]
    if claude:
        projected = 0.0
        for j in claude:
            seen = [analyze.claude(r["transcript"])["usd"] / len(r["rows"]) for r in results()
                    if r["harness"] == "claude" and r["id"].startswith("c-" + arm(j["id"]) + "-") and r["transcript"]]
            projected += 1.5 * len(j["rows"]) * (statistics.mean(seen) if seen else PRIOR_USD_PER_ROW[arm(j["id"])])
        ceiling = CLAUDE_STOP - JUDGE_RESERVE
        print(f"gate claude spent ${spent + judges:.2f} projected wave ${projected:.2f} worker ceiling ${ceiling}")
        if spent + judges + projected > ceiling:
            return False
    if codex:
        used = codex_limit()[1] - CODEX_BASE
        rows = sum(len(r["rows"]) for r in results() if r["harness"] == "codex")
        per_row = max(PRIOR_POINTS_PER_ROW, used / rows if rows else 0)
        projected = 1.5 * per_row * sum(len(j["rows"]) for j in codex) + 1
        print(f"gate codex used {used:.0f} points projected wave {projected:.1f} stop {CODEX_STOP}")
        if used + projected > CODEX_STOP:
            return False
    return True


def run(waves):
    for wave in waves:
        todo = [j for j in wave if not (BENCH / "results" / f"{j['id']}.json").exists()]
        if not todo:
            continue
        if not gate(todo):
            print("STOP LINE: wave not started", [j["id"] for j in todo])
            return 2
        print("wave", [j["id"] for j in todo], flush=True)
        # The live stops leave headroom under the lines: judges for Claude, one point for Codex.
        sp.run([str(BENCH / "run.sh"), "-codex-start", str(CODEX_BASE), "-codex-stop", str(CODEX_STOP - 1),
                "-claude-stop", str(CLAUDE_STOP - JUDGE_RESERVE + 2 - judge_usd()),
                "-jobs", ",".join(j["id"] for j in todo)], cwd=BENCH, check=True, timeout=1800)
        bad = []
        for j in todo:
            r = json.loads((BENCH / "results" / f"{j['id']}.json").read_text())
            saved = {p.stem for p in (BENCH / "mcp" / j["id"] / "saved").glob("*.json")}
            want = ({str(x) for x in j["rows"]} if "submit_verdict" in j["tools"]
                    else {"-".join(str(x) for x in sorted(j["rows"]))})
            if r.get("error") or not want <= saved:
                bad.append((j["id"], r.get("error"), sorted(want - saved)))
        spend()
        if bad:
            print("WAVE FAULTS", bad)
            return 1
    return 0


def spend():
    print(f"spend claude workers ${claude_usd():.2f} judges ${judge_usd():.2f}; codex weekly {codex_limit()}")


def setup():
    for path in (SRC, BENCH / "check/home/.config/gx", BENCH / "judge"):
        path.mkdir(parents=True, exist_ok=True)
    if not any(SRC.iterdir()):
        archive = BENCH / "src.tar"
        sp.run(["git", "-C", str(REPO), "archive", "--format=tar", "-o", str(archive), REVISION], check=True)
        sp.run(["tar", "-xf", str(archive), "-C", str(SRC)], check=True)
        archive.unlink()
    # gx reads its config under HOME, not XDG_CONFIG_HOME.
    store = BENCH / "check/store"
    (store / "gx").mkdir(parents=True, exist_ok=True)
    (store / "gx/project.json").write_text(json.dumps({"name": "gx", "repo": str(BENCH / "checkrepo")}))
    (BENCH / "check/home/.config/gx/config.json").write_text(json.dumps({"ticket-store": {"path": str(store)}}))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("step", choices=("setup", "verify", "write", "spend"))
    parser.add_argument("--only", default="w4,w1,w2")
    args = parser.parse_args()
    if args.step == "setup":
        return setup()
    if args.step == "spend":
        return spend()
    (BENCH / "bin/mcp.py").write_text((HERE / "mcp.py").read_text())
    if args.step == "verify":
        jobs = verify_jobs()
        (BENCH / "jobs.json").write_text(json.dumps(jobs, indent=1))
        return run([[j for j in jobs if j["harness"] == h] for h in ("claude", "codex")])
    jobs = write_jobs()
    (BENCH / "jobs.json").write_text(json.dumps(jobs, indent=1))
    pick = lambda h, a: [j for j in jobs if j["id"].startswith(f"{h}-{a}-")]
    chunks = lambda xs: [xs[i:i + 6] for i in range(0, len(xs), 6)]
    waves = []
    for a in args.only.split(","):
        waves += [pick("c", a) + pick("x", a)] if a == "w4" else chunks(pick("c", a)) + chunks(pick("x", a))
    return run(waves)


if __name__ == "__main__":
    sys.exit(main())
