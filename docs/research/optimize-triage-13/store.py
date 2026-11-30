"""PROTOTYPE, throwaway. The ticket store as of Triage 20261126T075537-6e5fd7, for the Judge
benchmark (gx:optimize-triage/13).

The ticket store is a git repository. `export()` unpacks its last commit before the Triage started
into the disposable work folder. Reading the history is the only touch of the live store, besides
reading the two Triage records.
"""
import datetime as dt
import json
import re
import subprocess as sp
from pathlib import Path

LIVE = Path.home() / ".local/share/gx/tickets"
RECORD = json.loads((LIVE / "gx/.triage/20261126T075537-6e5fd7.json").read_text())
BENCH = Path("/private/tmp/gx-triage-judge-bench")
STORE = BENCH / "asof/gx"
REVISION = "a14715b07"
SNAPSHOT = "c6527edd6"  # the newest store commit before the Triage started


def export():
    if STORE.exists():
        return
    STORE.parent.mkdir(parents=True, exist_ok=True)
    archive = BENCH / "asof.tar"
    sp.run(["git", "-C", str(LIVE), "--no-optional-locks", "archive", "--format=tar", "-o", str(archive),
            SNAPSHOT, "gx"], check=True)
    sp.run(["tar", "-xf", str(archive), "-C", str(STORE.parent)], check=True)
    archive.unlink()


def number(address):
    return address.rsplit("/", 1)[1]


ROWS = {int(number(r["address"])): r for r in RECORD["rows"]}


def plan(row):
    value = ROWS[row].get("plan") or {}
    return json.loads(value) if isinstance(value, str) else value


def asked():
    """Rows Triage asked the person about: {row: [(question, answer)]}."""
    out = {}
    for rnd in RECORD["rounds"]:
        for q in rnd["questions"]:
            out.setdefault(int(number(q["rowId"])), []).append((q, rnd["answers"].get(q["id"], "")))
    return out


def meta_of(text):
    front = re.match(r"\A---\n(.*?)\n---\n", text, re.S)
    if not front:
        return {}, text
    meta = {k: v.strip().strip('"') for k, v in re.findall(r"^([a-z_]+): *(.*)$", front.group(1), re.M)}
    return meta, text[front.end():]


def tickets():
    """Every ticket file of the snapshot, with its frontmatter."""
    export()
    out = []
    for path in sorted(STORE.glob("*/issues/*.md")):
        meta, body = meta_of(path.read_text(errors="replace"))
        if not meta:
            continue
        title = re.search(r"^# (.*)$", body, re.M)
        out.append(dict(epic=path.parent.parent.name, id=meta.get("id", ""), meta=meta,
                        body=body.strip() + "\n", title=title.group(1).strip() if title else path.stem))
    return out


def epics():
    export()
    return {p.parent.name: meta_of(p.read_text())[0] for p in STORE.glob("*/ticket.md")}


def is_open(t):
    return t["meta"].get("status") not in ("done", "cancelled")


def follow_ups():
    """{number: ticket} of every follow-up open at the Triage."""
    return {int(t["id"]): t for t in tickets() if t["epic"] == "follow-ups" and is_open(t)}


def filed(t):
    return t["body"]


def made():
    return {b["name"] for b in RECORD["backlogs"]}


def backlogs():
    """The backlogs today's Triage could use: those in the snapshot and the ones its Write step made."""
    return sorted({name for name, m in epics().items() if m.get("kind") == "backlog"} | made())


def lists():
    """(follow-ups, unbuilt tickets, backlog tickets) open at the Triage: {address: (created, title, body)}."""
    followups, unbuilt, backlog = {}, {}, {}
    for n, t in sorted(follow_ups().items()):
        followups[f"gx:follow-ups/{n}"] = (t["meta"]["created_at"], ROWS[n]["title"], filed(t))
    kinds = {name: m.get("kind", "") for name, m in epics().items()}
    # Today's Write step moved the open tickets of these old epics into backlogs.
    old = {m["oldEpic"] for m in RECORD["moves"]}
    for t in tickets():
        if not is_open(t) or t["epic"].startswith(("follow-ups", "one-offs")):
            continue
        address = f"gx:{t['epic']}/{t['id']}"
        entry = (t["meta"].get("created_at", ""), t["title"], t["body"])
        if kinds.get(t["epic"]) == "backlog" or t["epic"] in old:
            backlog[address] = entry
        elif t["meta"].get("type") == "implement":
            unbuilt[address] = entry
    return followups, unbuilt, backlog
