"""PROTOTYPE, throwaway. Setup of the Batch build benchmark (gx:optimize-triage/12).

    python3 -B prepare.py [job ...]    write jobs.json and build one disposable run dir per job

Each run dir holds its own repo (only the base commit's history), ticket store and gx state.
An existing run dir is left alone.
"""
import json
import os
import re
import subprocess as sp
import sys
from pathlib import Path

BENCH = Path.home() / "gx-bbench"
ORIGIN = Path.home() / "dev/gx/.bare"
OLD = Path.home() / ".local/share/gx/tickets/gx/.archive/follow-ups-2026-11-27/issues"
BASE = "79f581dbee34d36a2ab86f8de84c90f5afd94312"
BRANCH = "ralph-loop/bench/01"
PROBE = 19
GROUPS = {"web": (18, 83, 121, 76), "brief": (12, 13, 14, 23), "dup": (40, 42, 43, 94)}
SECTIONS = ("What to build", "Test seams", "Where to look", "Acceptance criteria")


def jobs():
    out = {"probe": [PROBE]}
    for name, members in GROUPS.items():
        for n in members:
            out[f"s-{n}"] = [n]
        out[f"p-{name}a"] = list(members[:2])
        out[f"p-{name}b"] = list(members[2:])
        out[f"q-{name}"] = list(members)
    return out


def old(number):
    """(title, {section: text}, estimate, source address) of a finished ticket, run facts dropped."""
    path = next(p for p in OLD.glob("*.md") if int(re.match(r"\d+", p.name)[0]) == number)
    _, head, body = path.read_text().split("---\n", 2)
    title = re.search(r"^# (.+)$", body, re.M)[1]
    parts = re.split(r"^## (.+)\n", body, flags=re.M)
    sections = {k: v.strip() for k, v in zip(parts[1::2], parts[2::2]) if k in SECTIONS}
    assert set(sections) == set(SECTIONS), (number, list(sections))
    estimate = int(re.search(r"^expected_context_window: (\d+)", head, re.M)[1])
    source = re.search(r"^original_address: (\S+)", head, re.M)[1]
    return title, sections, estimate, source


def ticket(members):
    found = [old(n) for n in members]
    if len(found) == 1:
        title, sections, estimate, _ = found[0]
        body = [f"# {title}"] + [f"## {s}\n\n{sections[s]}" for s in SECTIONS]
        return body, estimate
    body = [f"# Batch of {len(found)} follow-ups"]
    for s in SECTIONS:
        text = [f"## {s}"]
        if s == "What to build":
            text.append("This ticket batches the follow-ups below. Build every one of them. "
                        "Make at least one commit per follow-up.")
        for title, sections, _, source in found:
            lead = f"**{title}**\n\n" if s == "What to build" else ""
            text.append(f"### From {source}\n\n{lead}{sections[s]}")
        body.append("\n\n".join(text))
    return body, sum(f[2] for f in found)


def run(*args, cwd=None, env=None):
    return sp.run(args, cwd=cwd, env=env, check=True, capture_output=True, text=True).stdout


def build(job, members):
    root = BENCH / "runs" / job
    if root.exists():
        return print(job, "exists")
    repo = root / "repo"
    repo.mkdir(parents=True)
    run("git", "init", "-q", "-b", "main", cwd=repo)
    run("git", "fetch", "-q", "--no-tags", str(ORIGIN), BASE, cwd=repo)
    run("git", "update-ref", "refs/heads/main", BASE, cwd=repo)
    run("git", "checkout", "-q", "-b", BRANCH, BASE, cwd=repo)
    (repo / ".git/FETCH_HEAD").unlink()
    store = root / "data/gx/tickets/gx"
    (store / "bench/issues").mkdir(parents=True)
    (root / "state").mkdir()
    (store / "project.json").write_text(json.dumps({"name": "gx", "repo": str(repo)}))
    (store / "bench/ticket.md").write_text(
        "---\nkind: loop\nstatus: open\ncreated_at: 2026-11-27T05:39:07Z\n---\n")
    body, estimate = ticket(members)
    head = ['---', 'id: "01"', "status: claimed", "type: implement",
            f"expected_context_window: {estimate}", "claimed_at: 2026-11-30T09:00:00Z",
            f"resolved_base: main@{BASE[:12]}", "---", ""]
    (store / "bench/issues/01-bench.md").write_text("\n".join(head) + "\n" + "\n\n".join(body) + "\n")
    env = dict(os.environ, XDG_DATA_HOME=str(root / "data"), XDG_STATE_HOME=str(root / "state"))
    got = run("gx", "tickets", "root", cwd=repo, env=env).strip()
    assert got == str(store), got
    print(run("gx", "tickets", "validate", "gx:bench/01", cwd=repo, env=env).strip())
    run("pnpm", "-C", "webui", "install", "--frozen-lockfile", "--prefer-offline", cwd=repo)
    assert not run("git", "status", "--porcelain", cwd=repo), job
    print(job, "built", estimate)


if __name__ == "__main__":
    BENCH.mkdir(exist_ok=True)
    all_jobs = jobs()
    (BENCH / "jobs.json").write_text(json.dumps(all_jobs, indent=1))
    for name in sys.argv[1:] or all_jobs:
        build(name, all_jobs[name])
