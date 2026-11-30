"""Build the frozen inputs of the Group size benchmark (gx:optimize-triage/05).

    python3 -B prepare.py

Creates the work folder once: a source snapshot, ticket-sample/ and ticket-history/ for the
24 rows, a read-only disposable ticket store, one prompt per worker and the env wrapper.
"""
import hashlib
import json
import os
import re
import shutil
import subprocess as sp
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[2]
BENCH = Path("/private/tmp/gx-triage-group-bench")
STORE = Path.home() / ".local/share/gx/tickets/gx"
REVISION = "74a1f376e"
FROZEN = "2026-11-30 08:19"

GROUPS = (
    ("Triage page", "claude-2", (1057, 1058, 1059, 902)),
    ("gx check runs", "claude-2", (978, 983, 1041, 999)),
    ("gx-implement skill", "claude-2", (874, 875, 877, 1006)),
    ("background-task gate", "claude-2", (911, 913, 914, 1005)),
    ("gx-to-tickets skill", "claude-2", (1008, 924, 1089, 1081)),
    ("server push tests", "codex-2", (922, 925, 939, 940)),
)


def rubric():
    """The compact prompt of bench.py in optimize-triage-04, with the word limit per row."""
    text = (HERE.parent / "optimize-triage-04/bench.py").read_text()
    prompt = re.search(r'^PROMPT = """(.*?)"""', text, re.S | re.M).group(1)
    assert prompt.endswith("Under 300 words.")
    return prompt[:-len("Under 300 words.")] + "Under 300 words per row."


def brief(rows):
    inputs = "".join(f"\nRow {r}: ticket-sample/{r}.md and ticket-history/{r}.txt." for r in rows)
    return (rubric() + f"\nFrozen inputs, {len(rows)} row(s). Verify every row listed here and judge each on its own."
            + inputs
            + "\nUse only files under the current working directory. "
            "Report uncertainty if relevant evidence is unavailable. Change no files. "
            "Always give an estimate, and use [] for no questions."
            "\nEnd your reply with one JSON array, one object per row, each with the keys "
            "row, verdict, evidence, destination, estimate, files and questions.")


def jobs():
    out = []
    for number, (_, _, rows) in enumerate(GROUPS, 1):
        splits = [("single", f"s{r}", (r,)) for r in rows]
        splits += [("pair", "p1", rows[:2]), ("pair", "p2", rows[2:]), ("quad", "q", rows)]
        out += [dict(id=f"g{number}-{tag}", group=number, arm=arm, rows=list(r), prompt=brief(r))
                for arm, tag, r in splits]
    return out


def git(*args, check=True):
    return sp.run(("git",) + args, cwd=REPO, capture_output=True, text=True, check=check)


def main():
    BENCH.mkdir(mode=0o700)
    snapshot, store = BENCH / "snapshot", BENCH / "xdg/data/gx/tickets"
    for path in (snapshot, BENCH / "results", BENCH / "a", BENCH / "scratch/bench"):
        path.mkdir(parents=True)
    archive = BENCH / "snapshot.tar"
    git("archive", "--format=tar", "-o", str(archive), REVISION)
    sp.run(["tar", "-xf", str(archive), "-C", str(snapshot)], check=True)
    archive.unlink()
    (snapshot / "ticket-sample").mkdir()
    (snapshot / "ticket-history").mkdir()
    followups = store / "gx/follow-ups"
    (followups / "issues").mkdir(parents=True)
    manifest = {"revision": REVISION, "rows": {}}
    cutoff = sp.run(["date", "-d", FROZEN, "+%s"], capture_output=True, text=True, check=True)
    for row in [r for _, _, rows in GROUPS for r in rows]:
        path, = STORE.glob(f"follow-ups*/issues/{row}-*.md")
        sample = snapshot / "ticket-sample" / f"{row}.md"
        shutil.copyfile(path, sample)
        shutil.copyfile(path, followups / "issues" / path.name)
        text = sample.read_text()
        paths = re.findall(r'[`"]([\w./-]+\.(?:go|md|ts|tsx|json|yaml))(?::\d+)?[`"]', text)
        paths = sorted({p for p in paths if not p.startswith("/") and (snapshot / p).is_file()})
        info = git("log", "-25", "--oneline", REVISION, "--", *paths).stdout if paths else ""
        skipped = []
        for commit in dict.fromkeys(re.findall(r"\b[0-9a-f]{7,40}\b", text)):
            if git("merge-base", "--is-ancestor", commit, REVISION, check=False).returncode == 0:
                info += git("show", "--stat", "--oneline", "--no-renames", commit).stdout
            elif git("cat-file", "-t", commit, check=False).stdout.strip() == "commit":
                skipped.append(commit)
        (snapshot / "ticket-history" / f"{row}.txt").write_text(info)
        manifest["rows"][row] = dict(
            file=str(path), sha256=hashlib.sha256(sample.read_bytes()).hexdigest(),
            edited_after_freeze=path.stat().st_mtime > int(cutoff.stdout),
            history_bytes=len(info), commits_after_revision=skipped)
    shutil.copyfile(STORE / "follow-ups/ticket.md", followups / "ticket.md")
    (store / "gx/project.json").write_text(json.dumps({"repo": str(snapshot)}))
    sp.run(["chmod", "-R", "a-w", str(store)], check=True)
    config = BENCH / "xdg/config/gx"
    config.mkdir(parents=True)
    (config / "config.json").write_text(json.dumps({"ticket-store": {"path": str(store)}}))
    (BENCH / "jobs.json").write_text(json.dumps(jobs(), indent=1))
    (BENCH / "run.sh").write_text(f"""#!/bin/sh
B={BENCH}
exec env -i HOME="$HOME" USER="$USER" SHELL=/bin/zsh TERM=xterm-256color LANG=en_US.UTF-8 PATH="$PATH" TMPDIR="$TMPDIR" XDG_CONFIG_HOME=$B/xdg/config XDG_DATA_HOME=$B/xdg/data XDG_STATE_HOME=$B/xdg/state XDG_CACHE_HOME=$B/xdg/cache $B/driver "$@"
""")
    os.chmod(BENCH / "run.sh", 0o700)
    (BENCH / "manifest.json").write_text(json.dumps(manifest, indent=1))
    for row, data in manifest["rows"].items():
        print(row, data["history_bytes"], data["edited_after_freeze"], data["commits_after_revision"])


if __name__ == "__main__":
    main()
