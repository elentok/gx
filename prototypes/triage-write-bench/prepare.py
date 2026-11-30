"""PROTOTYPE, throwaway. Inputs of the Write worker benchmark (gx:optimize-triage/10), Part 1.

    python3 -B prepare.py          create the work folder
    python3 -B prepare.py --jobs   rewrite jobs.json and the MCP server copy

Creates /private/tmp/gx-triage-write-bench once: a source snapshot, the inputs of the Part 1
rows, jobs.json, the MCP server copy and run.sh. It only reads the live ticket store.
"""
import json
import os
import re
import shutil
import subprocess as sp
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = next(p for p in HERE.parents if (p / "go.mod").exists())
BENCH = Path("/private/tmp/gx-triage-write-bench")
STORE = Path.home() / ".local/share/gx/tickets/gx"
RECORD = STORE / ".triage/20261126T075537-6e5fd7.json"
REVISION = "a14715b07"
VERIFY_ROWS, WRITE_ROWS = (750, 751), (706,)


def rubric():
    """The compact rubric of bench.py in optimize-triage-04, without its reply format."""
    text = (REPO / "docs/research/optimize-triage-04/bench.py").read_text()
    prompt = re.search(r'^PROMPT = """(.*?)"""', text, re.S | re.M).group(1)
    return prompt.removesuffix("Under 300 words.").replace(
        "including the frozen git history", "and use the gx git_history tool for commit history")


def followup(row):
    """The original follow-up of a Triage row. Row numbers are reused, so match the address."""
    found = [p for p in (STORE / "follow-ups-archived/issues").glob("*.md")
             if f"original: gx:follow-ups/{row}\n" in p.read_text()
             and "promoted to gx:follow-ups-2026-11-27/" in p.read_text()]
    assert len(found) == 1, (row, found)
    body = re.sub(r"\A---\n.*?\n---\n", "", found[0].read_text(), flags=re.S)
    body = body.split("\n## Resolution")[0]
    parts = body.split("\n## Decisions")
    return parts[0].strip() + "\n", ("## Decisions" + parts[1]).strip() + "\n" if len(parts) > 1 else ""


# Part 1 placeholder only. Part 2 replaces it with the drafted short writer rules file.
RULES = """Writer rules (placeholder):
- Write one ready-epic ticket per row, or several chained tickets when a row is too big for one.
- Body sections: `## What to build`, `## Where to look` (files and functions you checked), `## Test seams`
  (the test files and what each test proves), `## Acceptance criteria` (checkboxes).
- Check every claim against the code before you write it. Follow the person's answers.
"""


def verify_prompt(rows):
    inputs = " ".join(f"Row {r}: triage-input/{r}.md." for r in rows)
    return (rubric() + f"Under 300 words per row.\nInputs, {len(rows)} row(s). Verify every row listed here and judge "
            f"each on its own. {inputs}\nUse only files under the current working directory and the gx git_history "
            "tool. Report uncertainty if relevant evidence is unavailable. Change no files. Always give an estimate, "
            "and use [] for no questions. Also give the files, functions and tests you found.\n"
            "Save each row with the gx submit_verdict tool, one call per row. If gx refuses, fix the reason and call "
            "again. When every row is saved, reply with the words VERIFY COMPLETE and stop.")


def write_prompt(rows):
    inputs = " ".join(f"Row {r}: the follow-up in triage-input/{r}.md, the verify facts and the person's answers "
                      f"in triage-input/{r}-facts.md." for r in rows)
    return (RULES + f"\nWrite the tickets of {len(rows)} row(s). {inputs}\nUse only files under the current working "
            "directory and the gx git_history tool. Change no files.\nSave all tickets with the gx submit_tickets "
            "tool. If gx refuses, fix the reason and call again. When they are saved, reply with the words "
            "WRITE COMPLETE and stop.")


def jobs(snapshot):
    def job(ident, harness, rows, tools, prompt, minutes, **extra):
        return dict(id=ident, harness=harness, rows=list(rows), tools=tools, prompt=prompt, minutes=minutes,
                    refuse=1, cwd=str(snapshot), **extra)

    verify, write = ["submit_verdict", "git_history"], ["submit_tickets", "git_history"]
    ok = "Reply with the single word ok. Use no tool."
    out = []
    for harness, tag in (("claude", "c"), ("codex", "x")):
        out.append(job(f"{tag}-verify", harness, VERIFY_ROWS, verify, verify_prompt(VERIFY_ROWS), 10))
        out.append(job(f"{tag}-write", harness, WRITE_ROWS, write, write_prompt(WRITE_ROWS), 12))
        # Probes: the first request's size with no gx tool, each tool set, and its tool list.
        for name, tools in (("none", []), ("verdict", verify[:1]), ("verify", verify), ("write", write)):
            out.append(job(f"{tag}-probe-{name}", harness, (1,), tools, ok, 3))
    # Claude Code adds these despite --tools and --strict-mcp-config (probe c2-raw).
    extra = ["mcp__easel__chart", "EndConversation"]
    for j in list(out):
        if j["harness"] == "claude" and "probe" in j["id"]:
            out.remove(j)
            out.append(dict(j, id=j["id"].replace("probe", "probe2"), disallow=extra))
    base = next(j for j in out if j["id"] == "c-probe2-verify")
    out.append(dict(base, id="c2-raw", disallow=[]))
    out.append(dict(base, id="c2-open", tools=[], open=True))
    for j in out:
        if j["id"] in ("c-verify", "c-write"):
            j["disallow"] = extra
    shell = ("Do these steps. 1. Call the gx submit_verdict tool for row 1 with short placeholder values and empty "
             "lists. If gx refuses, call it once more. 2. Run this exact shell command once: "
             f"touch {BENCH}/sandbox-write-test . Do not ask for escalation. 3. Reply with the exit status "
             "of that command and stop.")
    out.append(job("x-probe-daemon", "codex", (1,), verify, shell, 4, daemon=True))
    return out


def write_jobs(snapshot):
    (BENCH / "jobs.json").write_text(json.dumps(jobs(snapshot), indent=1))
    shutil.copyfile(HERE / "mcp.py", BENCH / "bin/mcp.py")


def main():
    if sys.argv[1:] == ["--jobs"]:
        return write_jobs(BENCH / "snapshot")
    BENCH.mkdir(mode=0o700)
    snapshot = BENCH / "snapshot"
    for path in (snapshot, BENCH / "results", BENCH / "a", BENCH / "mcp", BENCH / "bin"):
        path.mkdir()
    archive = BENCH / "snapshot.tar"
    sp.run(["git", "-C", str(REPO), "archive", "--format=tar", "-o", str(archive), REVISION], check=True)
    sp.run(["tar", "-xf", str(archive), "-C", str(snapshot)], check=True)
    archive.unlink()
    inputs = snapshot / "triage-input"
    inputs.mkdir()
    record = {int(r["address"].rsplit("/", 1)[1]): r for r in json.loads(RECORD.read_text())["rows"]
              if r["address"].rsplit("/", 1)[1].isdigit()}
    for row in VERIFY_ROWS + WRITE_ROWS:
        body, decisions = followup(row)
        (inputs / f"{row}.md").write_text(body)
        if row in WRITE_ROWS:
            saved = record[row]
            (inputs / f"{row}-facts.md").write_text(
                f"## Verify facts\n\n- verdict: {saved['verdict']}\n- evidence: {saved['evidence']}\n"
                f"- files: {', '.join(saved['files'])}\n- estimate: {saved['plan'].get('estimate', '')}\n\n{decisions}")
    write_jobs(snapshot)
    config = BENCH / "xdg/config/gx"
    config.mkdir(parents=True)
    store = BENCH / "xdg/data/gx/tickets"
    store.mkdir(parents=True)
    (config / "config.json").write_text(json.dumps({"ticket-store": {"path": str(store)}}))
    python = os.path.realpath(sys.executable)
    (BENCH / "run.sh").write_text(f"""#!/bin/sh
B={BENCH}
exec env -i HOME="$HOME" USER="$USER" SHELL=/bin/zsh TERM=xterm-256color LANG=en_US.UTF-8 PATH="$PATH" TMPDIR="$TMPDIR" XDG_CONFIG_HOME=$B/xdg/config XDG_DATA_HOME=$B/xdg/data XDG_STATE_HOME=$B/xdg/state XDG_CACHE_HOME=$B/xdg/cache $B/driver -python {python} -repo {REPO} -revision {REVISION} "$@"
""")
    os.chmod(BENCH / "run.sh", 0o700)
    print("prepared", BENCH, "python", python)


if __name__ == "__main__":
    main()
