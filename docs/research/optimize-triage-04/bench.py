"""Rubric calibration benchmark (gx:optimize-triage/04).

    python3 -B bench.py prepare              select rows and build frozen inputs
    python3 -B bench.py run <claude|codex|codex_medium> <row,row,...|rest> [--retry]

A worker starts only from an explicit `run`. Each (harness, row) pair is claimed
by creating its output file exclusively, so a second call never starts it again.

The check that a base lacks the fix only looks for the ticket's own commits. It
missed follow-ups 677 and 850, whose bases were already fixed by other commits.
analyze.py excludes them. Check the code of each base before a next run.
"""
import concurrent.futures as cf
import contextlib
import io
import json
import os
import re
import subprocess as sp
import sys
import tarfile
import threading
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
with contextlib.redirect_stdout(io.StringIO()):
    import join

REPO = HERE.parents[2]
STORE = join.est.ROOT
BENCH = Path("/private/tmp/gx-rubric-calib")
RECORD = STORE / ".triage/20261126T075537-6e5fd7.json"
TRIAGE_DAY = "2026-11-26"
BANDS = ((0, 20), (20, 30), (30, 40), (40, 999))
PER_BAND = 6
CLAUDE = ("claude-sonnet-5-5", "medium")
CODEX = ("gpt-6.2-sol", "low")
# Second approved run: the Codex arm again, at medium effort, on the valid rows only.
CODEX_EFFORT = {"codex": CODEX[1], "codex_medium": "medium"}
BASE_ALREADY_FIXED = (677, 850)
CLAUDE_STOP_USD = 12.0

# The compact prompt of the paired benchmark. Two changes: every ticket gets an
# estimate, and the default 1.4 calibration is replaced by "no multiplier".
PROMPT = """Read the frozen ticket below. Read cited source and available local evidence, including the frozen git history. Do not reproduce it and do not run tests. When a quick fix and a clean, correct fix both
exist, suggest the correct one. Report: (1) verdict `relevant`, `fixed` or `obsolete`, with evidence
(a commit, a file and line, a log line); (2) the files a fix would touch; (3) 0–N blocking
questions. Tag each question with one of `decide` (you pick), `ask` (the person picks from options) or
`design` (an open trade-off). Every question has 2–4 concrete options and a recommended answer. A
question is `ask` when its answer changes scope, a user-visible behaviour or contract (UI, CLI, a
config key, a skill rule), routing (ready epic or backlog), or is expensive to reverse; otherwise it is
`decide`. (4) a suggested destination: the ready epic as `implement`, or a backlog as `grilling` or
`research`; (5) for every ticket, whatever its verdict and destination, estimate tokens as a number such as 35K. Size implementation, repeated reads of large files, tests and review, state variants, and dependencies. Separate prerequisite work from consumers. Give your plain estimate: apply no multiplier or calibration. Flag work above 60K or unclear boundaries for splitting. If you cannot decide, say `relevant`. Under 300 words."""
SUFFIX = ("\nFrozen inputs: ticket-sample/{0}.md and ticket-history/{0}.txt."
          "\nUse only files under the current working directory. "
          "Report uncertainty if relevant evidence is unavailable. "
          "Always give an estimate, and use [] for no questions.")

S = {"type": "string"}
QUESTION = {"type": "object", "properties": {
    "text": S, "kind": {"type": "string", "enum": ["decide", "ask", "design"]},
    "options": {"type": "array", "items": S}, "default": S},
    "required": ["text", "kind", "options", "default"], "additionalProperties": False}
FIELDS = {"verdict": {"type": "string", "enum": ["relevant", "fixed", "obsolete"]},
          "evidence": S,
          "destination": {"type": "string", "enum": ["implement", "research", "grilling"]},
          "estimate": S, "files": {"type": "array", "items": S},
          "questions": {"type": "array", "items": QUESTION}}
SCHEMA = {"type": "object", "properties": FIELDS, "required": list(FIELDS),
          "additionalProperties": False}


def git(*args, check=True):
    return sp.run(("git",) + args, cwd=REPO, capture_output=True, text=True, check=check)


def ancestor(commit, base):
    return git("merge-base", "--is-ancestor", commit, base, check=False).returncode == 0


def front(path):
    return join.est.front(path)[0]


def finished_tickets(group):
    out = []
    for t in group:
        sub = ".archive/" if t["archived"] else ""
        path, = (STORE / f"{sub}{t['epic']}/issues").glob(f"{t['id']}-*.md")
        out.append((t, path, front(path)))
    return sorted(out, key=lambda x: x[2].get("claimed_at", ""))


def filed_ticket(address):
    """The follow-up behind a record address; archiving renumbers it."""
    found = []
    for path in STORE.glob("**/issues/*.md"):
        if not any(p.startswith("follow-ups") for p in path.parts[-3:-2]):
            continue
        head = front(path)
        if head.get("original_address") == address and head.get("created_at", "") < TRIAGE_DAY + "T07:55":
            found.append((path, head))
    assert len(found) == 1, (address, [str(f[0]) for f in found])
    return found[0]


def strip(body):
    """Drop resolutions, decisions, answers and entries added at or after triage."""
    kept, dropped, skip, entry = [], [], 0, False
    for line in body.splitlines():
        m = re.match(r"^(#{2,6})\s+(.*)$", line)
        # A dated "seen again" line, with its continuation lines.
        if entry and (m or not line.strip() or line.startswith("- ")):
            entry = False
        dated = re.search(r"2026-\d\d-\d\d", line[:60])
        if not m and not skip and dated and dated.group(0) >= TRIAGE_DAY:
            entry = True
            dropped.append("entry " + dated.group(0))
        if entry:
            continue
        if m:
            level, title = len(m.group(1)), m.group(2)
            if skip and level <= skip:
                skip = 0
            date = re.search(r"\d{4}-\d{2}-\d{2}", title)
            late = date and date.group(0) >= TRIAGE_DAY
            if not skip and (late or re.match(r"(Resolution|Decisions?|Answers?|Questions?)\b", title)):
                skip = level
                dropped.append(title)
        if not skip:
            kept.append(line)
    return "\n".join(kept).strip() + "\n", dropped


def candidates():
    by = {}
    for x in join.joined:
        if x["rid"] == RECORD.stem and x["verdict"]:
            by.setdefault(x["origin"], []).append(x)
    return by


def contains_fix(tickets, base):
    for t, _, _ in tickets:
        if git("log", base, "--format=%h", "-E", f"--grep=^{t['epic']}/{t['id']}[a-z]?:").stdout.strip():
            return True
    return False


def build(fid, tickets, base, row_dir):
    row_dir.mkdir(parents=True)
    archive = BENCH / f"{fid}.tar"
    git("archive", "--format=tar", "-o", str(archive), base)
    with tarfile.open(archive) as tar:
        tar.extractall(row_dir, filter="tar")
    archive.unlink()
    path, head = filed_ticket(f"gx:follow-ups/{fid}")
    body, dropped = strip(join.est.front(path)[1])
    text = (f"---\nid: \"{fid}\"\ncategory: {head.get('category', '')}\n"
            f"created_at: {head.get('created_at', '')}\n---\n\n{body}")
    (row_dir / "ticket-sample").mkdir()
    (row_dir / "ticket-sample" / f"{fid}.md").write_text(text)
    paths = re.findall(r'[`"]([\w./-]+\.(?:go|md|ts|tsx|json|yaml))(?::\d+)?[`"]', text)
    paths = sorted({p for p in paths if not p.startswith("/") and (row_dir / p).is_file()})
    info = git("log", "-25", "--oneline", base, "--", *paths).stdout if paths else ""
    for commit in dict.fromkeys(re.findall(r"\b[0-9a-f]{7,40}\b", text)):
        if ancestor(commit, base):
            info += git("show", "--stat", "--oneline", "--no-renames", commit, check=False).stdout
    (row_dir / "ticket-history").mkdir()
    (row_dir / "ticket-history" / f"{fid}.txt").write_text(info)
    return dropped


def prepare():
    BENCH.mkdir(mode=0o700, exist_ok=True)
    record = {r["address"]: r for r in json.loads(RECORD.read_text())["rows"]}
    rows, skipped = [], []
    pool = candidates()
    for lo, hi in BANDS:
        band = sorted((v[0]["verdict"], int(k.rsplit("/", 1)[1]), k) for k, v in pool.items()
                      if lo * 1000 <= v[0]["verdict"] < hi * 1000)
        used = set()
        for i in range(PER_BAND):
            at = int((i + 0.5) * len(band) / PER_BAND)
            while True:
                estimate, fid, origin = band[at]
                tickets = finished_tickets(pool[origin])
                base = tickets[0][2]["resolved_base"].split("@")[1]
                if at not in used and not contains_fix(tickets, base):
                    break
                if at not in used:
                    skipped.append((fid, "base contains the fix"))
                used.add(at)
                at += 1
            used.add(at)
            dropped = build(fid, tickets, base, BENCH / "rows" / str(fid))
            landed = all(git("log", "main", "--format=%h", "-E",
                             f"--grep=^{t['epic']}/{t['id']}[a-z]?:").stdout.strip()
                         for t, _, _ in tickets)
            rows.append(dict(
                followup=fid, band=f"{lo}-{hi}K", old=estimate, base=base,
                work=sum(t["work"] for t, _, _ in tickets),
                tickets=[f"{t['epic']}/{t['id']}" for t, _, _ in tickets],
                fix_commit_on_main=landed, dropped=dropped,
                title=record[origin]["title"]))
    (BENCH / "rows.json").write_text(json.dumps(rows, indent=1))
    for r in rows:
        print(r["followup"], r["band"], r["old"], r["base"][:9], r["tickets"],
              r["fix_commit_on_main"], r["dropped"])
    print("population", len(pool), "selected", len(rows), "skipped", skipped)


def clean_env(**extra):
    env = {k: os.environ[k] for k in ("HOME", "PATH", "USER") if k in os.environ}
    return dict(env, TERM="xterm", **extra)


def claude_command():
    return ["claude", "-p", "--model", CLAUDE[0], "--effort", CLAUDE[1],
            "--output-format", "stream-json", "--verbose",
            "--json-schema", json.dumps(SCHEMA), "--max-turns", "40",
            "--setting-sources", "project,local", "--strict-mcp-config",
            "--disable-slash-commands", "--tools", "Read,Grep,Glob",
            "--permission-mode", "dontAsk", "--no-session-persistence",
            "--max-budget-usd", "1.0"]


def codex_command(row_dir, results, fid, effort):
    profile = ('permissions.bench.filesystem={":minimal"="read","/private/tmp"="none",'
               f'"/tmp"="none","{row_dir}"="read"}}')
    args = ["codex", "exec", "--ignore-user-config", "--ignore-rules", "--skip-git-repo-check",
            "-m", CODEX[0], "-c", f'model_reasoning_effort="{effort}"', "-c", profile,
            "-c", 'default_permissions="bench"', "-c", 'approval_policy="never"',
            "-c", 'web_search="disabled"', "-c", "include_apps_instructions=false",
            "-c", "skills.include_instructions=false"]
    for feature in ("apps", "plugins", "computer_use", "browser_use", "image_generation",
                    "multi_agent", "goals"):
        args += ["--disable", feature]
    return args + ["--json", "--output-schema", str(results / "schema.json"),
                   "-o", str(results / f"{fid}.last.json"), "-C", str(row_dir), "-"]


spent_lock = threading.Lock()


def claude_spent():
    total = 0.0
    for path in (BENCH / "claude").glob("*.jsonl"):
        for line in path.read_text().splitlines():
            with contextlib.suppress(ValueError):
                d = json.loads(line)
                if d.get("type") == "result":
                    total += d.get("total_cost_usd") or 0
    return total


def worker(harness, fid, retry):
    row_dir = BENCH / "rows" / str(fid)
    results = BENCH / harness
    tag = f"{fid}.retry" if retry else str(fid)
    out = results / f"{tag}.jsonl"
    with spent_lock:
        if harness == "claude" and claude_spent() >= CLAUDE_STOP_USD:
            return f"{harness} {fid} not started: spend stop"
        try:
            handle = open(out, "x")
        except FileExistsError:
            return f"{harness} {fid} already started, skipped"
    command = (claude_command() if harness == "claude"
               else codex_command(row_dir, results, tag, CODEX_EFFORT[harness]))
    began = time.monotonic()
    with handle, open(results / f"{tag}.stderr", "w") as err:
        try:
            code = sp.run(command, cwd=row_dir, env=clean_env(CLAUDE_CODE_DISABLE_AUTO_MEMORY="1"),
                          input=PROMPT + SUFFIX.format(fid), text=True, stdout=handle,
                          stderr=err, timeout=600).returncode
        except sp.TimeoutExpired:
            code = "timeout"
    meta = dict(exit=code, seconds=round(time.monotonic() - began, 1))
    (results / f"{tag}.meta.json").write_text(json.dumps(meta))
    return f"{harness} {fid} {meta}"


def run(harness, which, retry):
    assert harness == "claude" or harness in CODEX_EFFORT
    rows = [r["followup"] for r in json.loads((BENCH / "rows.json").read_text())]
    if harness == "codex_medium":
        rows = [f for f in rows if f not in BASE_ALREADY_FIXED]
    if which == "rest":
        todo = [f for f in rows if not (BENCH / harness / f"{f}.jsonl").exists()]
    else:
        todo = [int(x) for x in which.split(",")]
    assert set(todo) <= set(rows)
    (BENCH / harness).mkdir(exist_ok=True)
    (BENCH / harness / "schema.json").write_text(json.dumps(SCHEMA))
    # Two per harness, so both harnesses together stay at four workers.
    with cf.ThreadPoolExecutor(2) as pool:
        for line in pool.map(lambda f: worker(harness, f, retry), todo):
            print(line, flush=True)


if __name__ == "__main__":
    if sys.argv[1:] == ["prepare"]:
        prepare()
    elif len(sys.argv) >= 4 and sys.argv[1] == "run":
        run(sys.argv[2], sys.argv[3], "--retry" in sys.argv[4:])
    else:
        print(__doc__)
