"""PROTOTYPE, throwaway. Inputs of the Judge benchmark (gx:optimize-triage/13).

    python3 -B prepare.py setup    work folder, source copy, check checkout and store, ticket snapshot
    python3 -B prepare.py jobs     per-row ticket lists and jobs.json from selection.json

Everything is written under /private/tmp/gx-triage-judge-bench.
"""
import hashlib
import json
import os
import shutil
import subprocess as sp
import sys
from pathlib import Path

import store

HERE = Path(__file__).resolve().parent
REPO = next(p for p in HERE.parents if (p / "go.mod").exists())
BENCH, REVISION = store.BENCH, store.REVISION
SRC = BENCH / "src"
SELECTION = json.loads((HERE / "selection.json").read_text()) if (HERE / "selection.json").exists() else None
TOOLS = ["submit_result", "open_ticket", "git_history"]
OLD_EPICS = REPO / "skills/gx-triage-follow-ups/old-epic-backlogs.txt"


def tree_hash(root):
    digest = hashlib.sha256()
    for path in sorted(p for p in root.rglob("*")):
        digest.update(str(path.relative_to(root)).encode())
        if path.is_symlink():
            digest.update(os.readlink(path).encode())
        elif path.is_file():
            digest.update(path.read_bytes())
    return digest.hexdigest()


def setup():
    for path in ("results", "a", "mcp", "bin", "judge", "inputs", "check/home/.config/gx", "check/store/gx"):
        (BENCH / path).mkdir(parents=True, exist_ok=True)
    store.export()
    if not SRC.exists():
        SRC.mkdir()
        archive = BENCH / "src.tar"
        sp.run(["git", "-C", str(REPO), "archive", "--format=tar", "-o", str(archive), REVISION], check=True)
        sp.run(["tar", "-xf", str(archive), "-C", str(SRC)], check=True)
        archive.unlink()
        (BENCH / "src.sha256").write_text(tree_hash(SRC))
    checkout = BENCH / "checkrepo"
    if not checkout.exists():
        sp.run(["git", "clone", "--quiet", "--shared", "--no-checkout", str(REPO), str(checkout)], check=True)
        sp.run(["git", "-C", str(checkout), "checkout", "--quiet", "--detach", REVISION], check=True)
    # gx reads its config under HOME.
    tickets = BENCH / "check/store"
    (tickets / "gx/project.json").write_text(json.dumps({"name": "gx", "repo": str(checkout)}))
    (BENCH / "check/home/.config/gx/config.json").write_text(json.dumps({"ticket-store": {"path": str(tickets)}}))
    python = os.path.realpath(sys.executable)
    (BENCH / "run.sh").write_text(f"""#!/bin/sh
B={BENCH}
exec env -i HOME="$HOME" USER="$USER" SHELL=/bin/zsh TERM=xterm-256color LANG=en_US.UTF-8 PATH="$PATH" TMPDIR="$TMPDIR" XDG_CONFIG_HOME=$B/xdg/config XDG_DATA_HOME=$B/xdg/data XDG_STATE_HOME=$B/xdg/state XDG_CACHE_HOME=$B/xdg/cache $B/driver -python {python} -repo $B/checkrepo -revision {REVISION} "$@"
""")
    os.chmod(BENCH / "run.sh", 0o700)
    shutil.copyfile(HERE / "mcp.py", BENCH / "bin/mcp.py")
    head = sp.run(["git", "-C", str(checkout), "rev-parse", "--short=9", "HEAD"], capture_output=True, text=True)
    print("prepared", BENCH, "check checkout", head.stdout.strip())


def covers():
    out = {}
    for line in OLD_EPICS.read_text().splitlines():
        parts = line.split()
        if len(parts) == 3 and parts[0] == "gx":
            out.setdefault(parts[2], []).append(parts[1])
    return out


def row_lists(row):
    """The three title lists of one follow-up: only older follow-ups, every open ticket of the other two."""
    followups, unbuilt, backlog = store.lists()
    mine = followups[f"gx:follow-ups/{row}"][0]
    older = {a: v for a, v in followups.items() if v[0] <= mine and a != f"gx:follow-ups/{row}"
             and (v[0] < mine or int(store.number(a)) < row)}
    return older, unbuilt, backlog


def title_section(older, unbuilt, backlog):
    def lines(entries):
        return "".join(f"- {a}: {v[1]}\n" for a, v in entries.items()) or "(none)\n"

    return ("# Open tickets\n\nThese are the only tickets that can be duplicates. Open one with the gx open_ticket "
            f"tool.\n\n## Unbuilt tickets\n\n{lines(unbuilt)}\n## Open backlog tickets\n\n{lines(backlog)}\n"
            f"## Older open follow-ups\n\n{lines(older)}\n")


def prompt(row, ident, lists=True):
    followup = store.follow_ups()[row]
    mapping = covers()
    backlogs = "".join(f"- {name}" + (f" (subjects: {', '.join(mapping[name])})" if name in mapping else "") + "\n"
                       for name in store.backlogs())
    titles = title_section(*row_lists(row)) if lists else ""
    return ((HERE / "judge-rules.md").read_text() + "\nThe current working directory holds the code of the current "
            "trunk. Use only files under it, the gx open_ticket tool and the gx git_history tool. Report uncertainty "
            "if relevant evidence is unavailable. Change no files.\n\n# The backlogs\n\n" + backlogs + "\n" + titles
            + f"# The follow-up\n\nThis is judge run {ident}. Address: gx:follow-ups/{row}. Category: "
            f"{store.ROWS[row].get('category', 'unknown')}. Title: {store.ROWS[row]['title']}\n\n"
            + store.filed(followup))


def jobs():
    out = []
    shutil.copyfile(HERE / "mcp.py", BENCH / "bin/mcp.py")
    for key, info in SELECTION["rows"].items():
        row = int(key)
        older, unbuilt, backlog = row_lists(row)
        folder = BENCH / f"inputs/{row}"
        folder.mkdir(parents=True, exist_ok=True)
        opened = {a: {"body": v[2]} for entries in (older, unbuilt, backlog) for a, v in entries.items()}
        (folder / "open.json").write_text(json.dumps({"backlogs": store.backlogs(), "tickets": opened}))
        for harness, tag in (("claude", "c"), ("codex", "x")):
            if harness == "codex" and not info["codex"]:
                continue
            ident = f"{tag}-{row}"
            j = dict(id=ident, harness=harness, row=row, tools=TOOLS, prompt=prompt(row, ident), minutes=12,
                     check=True, cwd=str(SRC))
            if harness == "claude":
                j["disallow"] = ["mcp__easel__chart"]
            out.append(j)
    # The cost of the title list: the same first request with and without it, answered with one word.
    row = SELECTION["probes"][0]
    for tag, harness in (("c", "claude"), ("x", "codex")):
        for name, lists in (("liston", True), ("listoff", False)):
            ident = f"{tag}-{name}"
            text = prompt(row, ident, lists) + "\n\nDo not judge now. Use no tool. Reply with the single word ok."
            j = dict(id=ident, harness=harness, row=row, tools=TOOLS, prompt=text, minutes=4, check=True,
                     cwd=str(SRC))
            if harness == "claude":
                j["disallow"] = ["mcp__easel__chart"]
            out.append(j)
    (BENCH / "jobs.json").write_text(json.dumps(out, indent=1))
    sizes = [len(j["prompt"]) for j in out if "list" not in j["id"]]
    print(len(out), "jobs; prompt chars", min(sizes), "to", max(sizes))


if __name__ == "__main__":
    {"setup": setup, "jobs": jobs}[sys.argv[1]]()
