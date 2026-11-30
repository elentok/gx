"""Run the planned workers in waves of six, with a spend gate before each wave.

    python3 -B waves.py

Waves alternate between the harnesses, so at most six workers run at a time. A job with a
result file never starts again. The script stops before a wave that would cross a stop line,
and after a wave with a worker error.
"""
import json
import statistics
import subprocess as sp
import sys

import analyze

BENCH = analyze.BENCH
CLAUDE_STOP_USD = 22.0
CODEX_START, CODEX_STOP_POINTS = 37.0, 15.0
PRIOR_USD = {"single": 0.35, "pair": 0.60, "quad": 1.10}
PRIOR_POINTS_PER_ROW = 0.2


def gate(kind, wave):
    done = analyze.collect()
    if kind == "claude":
        spent = sum(x["usd"] for x in done if x["kind"] == "claude")
        projected = 0.0
        for job in wave:
            seen = [x["usd"] for x in done if x["kind"] == "claude" and x["arm"] == job["arm"]]
            projected += 1.25 * (statistics.mean(seen) if seen else PRIOR_USD[job["arm"]])
        print(f"gate claude spent ${spent:.2f} projected wave ${projected:.2f} stop ${CLAUDE_STOP_USD}")
        return spent + projected <= CLAUDE_STOP_USD
    used = analyze.codex_limit()[1] - CODEX_START
    rows = sum(len(x["rows"] or []) for x in done if x["kind"] == "codex")
    per_row = max(PRIOR_POINTS_PER_ROW, used / rows if rows else 0)
    projected = 1.25 * per_row * sum(len(j["rows"]) for j in wave) + 1
    print(f"gate codex used {used:.0f} points projected wave {projected:.1f} stop {CODEX_STOP_POINTS}")
    return used + projected <= CODEX_STOP_POINTS


def main():
    jobs = json.loads((BENCH / "jobs.json").read_text())
    stopped = set()
    for at in range(0, len(jobs), 6):
        for kind in ("claude", "codex"):
            wave = [j for j in jobs[at:at + 6]
                    if not (BENCH / "results" / f"{kind}-{j['id']}.json").exists()]
            if not wave or kind in stopped:
                continue
            if not gate(kind, wave):
                print(f"STOP LINE {kind}: wave {at // 6 + 1} not started")
                stopped.add(kind)
                continue
            ids = ",".join(j["id"] for j in wave)
            print(f"wave {at // 6 + 1} {kind} {ids}", flush=True)
            sp.run([str(BENCH / "run.sh"), "-harness", kind, "-jobs", ids], cwd=BENCH, check=True, timeout=1500)
            errors = [r for r in analyze.results() if r["kind"] == kind and r["job"] in ids.split(",") and r.get("error")]
            if errors:
                print("WAVE ERRORS", [(r["job"], r["error"]) for r in errors])
                return 1
    analyze.spend()
    return 0


if __name__ == "__main__":
    sys.exit(main())
