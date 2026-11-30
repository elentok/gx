"""PROTOTYPE, throwaway. Re-run gx's publish checks on every Write attempt at the benchmark revision.

    python3 -B rescore.py

The run itself checked tickets against a newer checkout (see the report). This costs no tokens.
"""
import argparse
import json
import re

import mcp
import prepare

BENCH = prepare.BENCH


def misses(output):
    return sorted({line[:200] for line in output.splitlines() if re.match(r"(miss|Error|f\d+-\d+:)", line)})


def main():
    args = argparse.Namespace(check_home=str(BENCH / "check/home"), check_gx=str(BENCH / "bin/gx"),
                              check_repo=str(BENCH / "checkrepo"), epic="rescore")
    out = {}
    for path in sorted(BENCH.glob("mcp/*-w*/attempts/*/check.json")):
        job, number = path.parts[-4], path.parts[-2]
        seen = json.loads(path.read_text())
        folder = BENCH / f"rescore/{job}/{number}"
        folder.mkdir(parents=True, exist_ok=True)
        passed, output = mcp.check(args, folder, dict(tickets=seen["tickets"]))
        out.setdefault(job, {})[number] = dict(passed=passed, run_passed=seen["passed"], misses=misses(output),
                                               run_misses=misses(seen["output"]))
    (BENCH / "rescore/summary.json").write_text(json.dumps(out, indent=1))
    for arm in ("c-w1", "c-w2", "c-w4", "x-w1", "x-w4"):
        jobs = {j: v for j, v in out.items() if j.startswith(arm + "-")}
        count = lambda number, key: sum(v[number][key] for v in jobs.values() if number in v)
        saved = {j: v[max(v)] for j, v in jobs.items() if (BENCH / "mcp" / j / "saved").exists()}
        print(arm, "workers", len(jobs), "first pass run/correct", count("1", "run_passed"), count("1", "passed"),
              "saved workers", len(saved), "final pass run/correct",
              sum(v["run_passed"] for v in saved.values()), sum(v["passed"] for v in saved.values()))
        for job, v in jobs.items():
            for number, a in v.items():
                if not a["passed"]:
                    print("  ", job, number, a["misses"])


if __name__ == "__main__":
    main()
