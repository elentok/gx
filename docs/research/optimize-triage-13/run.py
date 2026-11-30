"""PROTOTYPE, throwaway. Judge runs of the Judge benchmark (gx:optimize-triage/13).

    python3 -B run.py probe claude|codex     2 follow-ups and the 2 title list probes of a harness
    python3 -B run.py judges claude|codex    every other follow-up of a harness
    python3 -B run.py check                  safety checks and spend so far

The driver enforces the stop lines ($35 Claude list price, blind judges and probes included, and
9 Codex weekly points) and never starts a claimed job again. After any fault it writes a STOP file
and starts nothing new until that file is removed by hand.
"""
import datetime as dt
import glob
import hashlib
import json
import os
import subprocess as sp
import sys
from pathlib import Path

import analyze
import prepare

HERE, BENCH, REPO = prepare.HERE, prepare.BENCH, prepare.REPO
SELECTION = prepare.SELECTION
CLAUDE_STOP, CODEX_STOP = 35.0, 9.0
BLIND_RESERVE = 11.0
PROBE_LIMIT = 0.80
STATE = BENCH / "state.json"


def codex_limit():
    """The newest weekly reading of any Codex session of the last days: (time, percent, resets_at)."""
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
                    best = (m["timestamp"], weekly["used_percent"], weekly.get("resets_at"))
    return best


def state():
    return json.loads(STATE.read_text()) if STATE.exists() else {}


def codex_config_hash():
    path = Path.home() / ".codex/config.toml"
    return hashlib.sha256(path.read_bytes()).hexdigest()


def blind_usd():
    return sum(json.loads(Path(p).read_text()).get("total_cost_usd", 0)
               for p in glob.glob(str(BENCH / "judge/*.result.json")) if Path(p).stat().st_size)


def strays():
    """Processes that still name the work folder. Only counted and listed by pid and program."""
    done = sp.run(["ps", "-axo", "pid=,command="], capture_output=True, text=True, errors="replace")
    out = []
    for line in done.stdout.splitlines():
        if str(BENCH) in line and "ps -axo" not in line:
            pid, command = line.split(None, 1)
            out.append((int(pid), os.path.basename(command.split()[0])))
    return out


def check():
    workers = 0.0
    problems = []
    for ident, r in analyze.results().items():
        if not r:
            problems.append((ident, "unfinished"))
            continue
        data = analyze.usage(r)
        workers += data.get("usd", 0)
        if r.get("error"):
            problems.append((ident, r["error"]))
        if data.get("escapes"):
            problems.append((ident, "paths outside the source copy", data["escapes"]))
        if "list" not in ident and not analyze.saved(ident):
            problems.append((ident, "no saved result"))
        if r["harness"] == "claude" and data.get("first_tools") is not None:
            extra = set(data["first_tools"]) ^ analyze.CLAUDE_TOOLS
            if extra:
                problems.append((ident, "tool list differs", sorted(extra)))
        if data.get("error_results", {}) and any("permission" in k for k in data["error_results"]):
            problems.append((ident, "permission error", data["error_results"]))
    unchanged = prepare.tree_hash(prepare.SRC) == (BENCH / "src.sha256").read_text()
    dirty = sp.run(["git", "-C", str(BENCH / "checkrepo"), "status", "--porcelain"], capture_output=True, text=True)
    before = state()
    print("problems", problems or "none")
    print("source copy unchanged", unchanged, "| check checkout clean", not dirty.stdout.strip(),
          "| codex config unchanged", before.get("codex_config") in (None, codex_config_hash()))
    print("stray processes", strays() or "none", "| STOP", (BENCH / "STOP").exists())
    meter = codex_limit()
    print(f"claude workers ${workers:.3f} blind ${blind_usd():.3f} total ${workers + blind_usd():.3f} of {CLAUDE_STOP}"
          f" | codex weekly now {meter[1]} start {before.get('codex_start')}")


def run(ids):
    (BENCH / "bin/mcp.py").write_text((HERE / "mcp.py").read_text())
    jobs = {j["id"] for j in json.loads((BENCH / "jobs.json").read_text())}
    todo = [i for i in ids if i in jobs and not (BENCH / "results" / f"{i}.json").exists()]
    if not todo:
        return print("nothing to run")
    saved = state()
    if todo[0].startswith("x-") and "codex_start" not in saved:
        meter = codex_limit()
        saved.update(codex_start=meter[1], codex_read=meter[0], codex_resets=meter[2],
                     codex_config=codex_config_hash())
        STATE.write_text(json.dumps(saved, indent=1))
        print("codex weekly meter before the first run", meter)
    reserve = 0.0 if glob.glob(str(BENCH / "judge/done")) else BLIND_RESERVE
    command = [str(REPO / "scripts/proc-cap"), str(BENCH / "run.sh"), "-claude-stop", str(CLAUDE_STOP), "-reserve",
               str(reserve), "-codex-start", str(saved.get("codex_start", 0)), "-codex-stop", str(CODEX_STOP),
               "-jobs", ",".join(todo)]
    began = dt.datetime.now()
    sp.run(command, cwd=BENCH, check=True, timeout=7200)
    print("took", dt.datetime.now() - began)
    check()


def main():
    if sys.argv[1] == "check":
        return check()
    stage, harness = sys.argv[1], sys.argv[2]
    tag = harness[0].replace("c", "c") if harness == "claude" else "x"
    rows = [r for r, v in SELECTION["rows"].items() if harness == "claude" or v["codex"]]
    probes = [str(r) for r in SELECTION["probes"]]
    if stage == "probe":
        run([f"{tag}-{r}" for r in probes] + [f"{tag}-liston", f"{tag}-listoff"])
        for r in probes:
            data = analyze.usage(analyze.results().get(f"{tag}-{r}"))
            if harness == "claude":
                usd = data.get("usd")
                print("probe", r, "usd", usd, "OK" if usd and usd <= PROBE_LIMIT else "OVER THE PROBE LIMIT")
    else:
        run([f"{tag}-{r}" for r in rows if r not in probes])


if __name__ == "__main__":
    main()
