"""PROTOTYPE, throwaway. Blind quality judge of the Write worker benchmark (gx:optimize-triage/10).

    python3 -B judge.py prepare            one blind prompt per row from the old and new tickets
    python3 -B judge.py run [row ...]      run the missing judges, three at a time, under the stop line

Each judge sees every version of one row under a random letter. It does not know that one
version is today's ticket. The letter key stays in judge/<row>.key.json, which the judge
cannot read (--restricted keeps its file tools in the clean source copy).
"""
import concurrent.futures as cf
import glob
import json
import os
import random
import re
import subprocess as sp
import sys
from pathlib import Path

import part2
import prepare

BENCH, SRC = prepare.BENCH, part2.SRC
OLD = Path("/private/tmp/claude-501/-Users-david-dev-gx-main/c90d2a93-7046-423a-9067-bf5068e25563/scratchpad/pub")
ARMS = ("old", "c-w1", "c-w2", "c-w4", "x-w1", "x-w4")
ROWS = [r for g in part2.GROUPS for r in g]
MODEL, BUDGET = "claude-opus-5-5", 2.0
CRITERIA = ("files", "claims", "test_seams", "scope", "actionable")


def blocks(text):
    """Lines grouped so a bullet and its continuation lines drop together."""
    out = []
    for line in text.splitlines():
        if not out or not line.strip() or re.match(r"\s*(-|\d+\.|#)", line) or not out[-1][-1].strip():
            out.append([line])
        else:
            out[-1].append(line)
    return ["\n".join(b) for b in out]


def clean(body, own):
    """Drop run facts and references to tickets of other rows, in old and new alike."""
    body = body.split("\n## Comments")[0].split("\n## Spec deviations")[0]
    for number, slug in enumerate(own, 1):
        body = body.replace("{{" + slug + "}}", f"part {number}")
    kept = [b for b in blocks(body) if not re.search(r"\{\{|follow-ups-2026-11-27/", b.replace("\\{{", ""))]
    return "\n".join(kept).strip()


def old_tickets(row):
    paths = sorted(OLD.glob(f"draft-body-f{row}-*.md"))
    own = [p.stem.removeprefix("draft-body-") for p in paths]
    return [clean(p.read_text(), own) for p in paths]


def new_tickets(arm, row):
    harness, size = arm.split("-")
    for path in (BENCH / "mcp").glob(f"{harness}-{size}-*/saved/*.json"):
        if str(row) in path.stem.split("-"):
            tickets = [t for t in json.loads(path.read_text())["tickets"] if t["row"] == row]
            out = []
            for t in tickets:
                body = t["body"].strip()
                if not body.startswith("# "):
                    body = f"# {t['title']}\n\n{body}"
                out.append(clean(body, []))
            return out
    return None


def prompt(row, versions):
    body, decisions = prepare.followup(row)
    shown = ""
    for letter, tickets in versions.items():
        shown += f"\n\n########## Version {letter}: {len(tickets)} ticket(s) ##########\n"
        for number, ticket in enumerate(tickets, 1):
            shown += f"\n===== {letter}, ticket {number} =====\n\n{ticket}\n"
    return f"""You judge tickets that an unattended agent will implement from their text alone. {len(versions)} versions
were written independently for the same filed follow-up. The current working directory holds the code
they will change. Judge every version on its own against that code, the follow-up and the person's
answers. Check the claims in the code with Read, Grep and Glob; do not trust any version. Cross-ticket
coordination with other follow-ups is handled elsewhere: do not judge it, and do not count references
that were removed. Length and style are not criteria.

Criteria, each graded "good", "minor" (a fault an implementer would work around cheaply) or "serious"
(likely to make the implementer build the wrong thing, miss required work, fail a required check, or run
far over one context window):
- files: names the right files and functions to change, and misses none that matter.
- claims: statements about current code, commands, tests and names are true.
- test_seams: the test seams are real, reachable and prove the behaviour.
- scope: covers the follow-up and the person's answers, nothing contrary, nothing extra; splits sensibly.
- actionable: an implementer can act without guessing.

Be even-handed. Report every fault you confirmed, each with the file and symbol or search that shows it.
Do not report a fault you did not check.

End your reply with one JSON object in a ```json block:
{{"versions": {{"A": {{"grades": {{"files": "...", "claims": "...", "test_seams": "...", "scope": "...",
"actionable": "..."}}, "faults": [{{"criterion": "...", "severity": "minor|serious", "claim": "what the ticket
says or omits", "evidence": "what the code shows, with file and symbol"}}], "acceptable": true}}, ...}},
"ranking": ["best letter", "...", "worst letter"], "reason": "two sentences"}}
"acceptable" is false when the version has any serious fault.

===== The filed follow-up =====

{body}
{decisions or "(No questions were asked.)"}
{shown}"""


def prepare_judges():
    (BENCH / "judge").mkdir(exist_ok=True)
    for row in ROWS:
        found = {"old": old_tickets(row)}
        for arm in ARMS[1:]:
            tickets = new_tickets(arm, row)
            if tickets:
                found[arm] = tickets
        order = list(found)
        random.Random(f"optimize-triage-10-{row}").shuffle(order)
        letters = "ABCDEF"[:len(order)]
        (BENCH / f"judge/{row}.key.json").write_text(json.dumps(dict(zip(letters, order))))
        (BENCH / f"judge/{row}.prompt.md").write_text(prompt(row, {l: found[a] for l, a in zip(letters, order)}))
        print(row, "versions", len(order), "bytes", len((BENCH / f"judge/{row}.prompt.md").read_text()))


def one(row):
    path = BENCH / f"judge/{row}.result.json"
    try:
        out = open(path, "x")
    except FileExistsError:
        return row, "already run"
    env = {k: v for k, v in os.environ.items() if not k.startswith(("CLAUDE", "ANTHROPIC"))}
    env.update(CLAUDE_CODE_PROMPT_CACHE_TTL="5m", CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL="5m")
    command = ["claude", "-p", "--model", MODEL, "--restricted", "--strict-mcp-config", "--disable-slash-commands",
               "--tools", "Read,Grep,Glob", "--disallowedTools", "mcp__easel__chart", "--permission-mode", "dontAsk",
               "--max-budget-usd", str(BUDGET), "--output-format", "json"]
    with out:
        done = sp.run(command, input=(BENCH / f"judge/{row}.prompt.md").read_text(), cwd=SRC, env=env,
                      capture_output=True, text=True, timeout=1500)
        out.write(done.stdout or json.dumps(dict(is_error=True, stderr=done.stderr[-2000:], total_cost_usd=0)))
    data = json.loads(path.read_text())
    return row, f"${data.get('total_cost_usd', 0):.2f} {data.get('subtype')} turns {data.get('num_turns')}"


def main():
    if sys.argv[1] == "prepare":
        return prepare_judges()
    todo = [int(a) for a in sys.argv[2:]] or ROWS
    todo = [r for r in todo if not (BENCH / f"judge/{r}.result.json").exists()]
    while todo:
        spent = part2.claude_usd() + part2.judge_usd()
        done = [json.loads(Path(p).read_text()).get("total_cost_usd", 0)
                for p in glob.glob(str(BENCH / "judge/*.result.json"))]
        # Headroom: a wave may cost its full budget until one judge has shown the real price.
        each = min(BUDGET, 1.4 * max(done)) if done else BUDGET
        room = int((part2.CLAUDE_STOP - spent) // each)
        size = min(len(todo), 3 if done else 1, room)
        if size < 1:
            print(f"STOP LINE: spent ${spent:.2f}, judges not run: {todo}")
            return 2
        wave, todo = todo[:size], todo[size:]
        print(f"judges {wave} spent ${spent:.2f}", flush=True)
        with cf.ThreadPoolExecutor(size) as pool:
            for row, note in pool.map(one, wave):
                print(row, note, flush=True)
    print(f"claude total ${part2.claude_usd() + part2.judge_usd():.2f}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
