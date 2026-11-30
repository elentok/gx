"""PROTOTYPE, throwaway. Blind quality judge of the Judge benchmark (gx:optimize-triage/13).

    python3 -B blind.py prepare            one blind prompt per row: today's result and the new ones
    python3 -B blind.py run [row ...]      run the missing blind judges, two at a time, under the stop line

Each blind judge sees every result of one follow-up under a random letter and does not know that one
is today's Triage. The letter key stays in judge/<row>.key.json, which the judge cannot read
(--restricted keeps its file tools in the source copy).
"""
import concurrent.futures as cf
import json
import os
import random
import re
import shutil
import subprocess as sp
import sys
from pathlib import Path

import analyze
import prepare
import store

BENCH, SRC = prepare.BENCH, prepare.SRC
SELECTION = prepare.SELECTION
DRAFTS = Path("/private/tmp/claude-501/-Users-david-dev-gx-main/c90d2a93-7046-423a-9067-bf5068e25563/scratchpad/pub")
MODEL, BUDGET, STOP, AT_ONCE = "claude-opus-5-5", 2.0, 35.0, 2


def blocks_clean(body, own):
    """Drop run facts and references to tickets of other follow-ups, in old and new alike."""
    body = body.split("\n## Comments")[0].split("\n## Spec deviations")[0]
    for position, slug in enumerate(own, 1):
        body = body.replace("{{" + slug + "}}", f"part {position}")
    kept = [b for b in store_blocks(body) if not re.search(r"\{\{|follow-ups-2026-11-27/", b.replace("\\{{", ""))]
    return "\n".join(kept).strip()


def store_blocks(text):
    out = []
    for line in text.splitlines():
        if not out or not line.strip() or re.match(r"\s*(-|\d+\.|#)", line) or not out[-1][-1].strip():
            out.append([line])
        else:
            out[-1].append(line)
    return ["\n".join(b) for b in out]


def neutral(text):
    """Remove the words that tell which side wrote a text."""
    return re.sub(r"\s*\(?decided by agent\)?", "", text, flags=re.I).strip()


def drafts(row):
    kept = BENCH / "old"
    kept.mkdir(exist_ok=True)
    for path in DRAFTS.glob(f"draft-body-f{row}-*.md"):
        if not (kept / path.name).exists():
            shutil.copyfile(path, kept / path.name)
    return sorted(kept.glob(f"draft-body-f{row}-*.md"))


def today(row):
    """Today's saved result of a row, in the shape of a judge result."""
    record, plan = store.ROWS[row], store.plan(row)
    evidence = re.sub(r"[;,.]?\s*\best\.?\s*~?\d+K\.?\s*$", ".", record["evidence"].strip())
    action = plan["action"]
    if action == "close":
        return dict(result="close", closeReason=plan["destination"], evidence=evidence)
    if action == "merge":
        return dict(result="close", closeReason="duplicate", duplicateOf=plan["destination"], evidence=evidence)
    if action == "backlog":
        questions = [f"{q['text']} Options: {' | '.join(q.get('options') or [])}. Recommended: {q.get('default', '')}"
                     for q in plan.get("questions") or []]
        return dict(result="backlog", backlog=plan["destination"],
                    backlogType="research" if plan.get("investigate") else "grilling", openQuestions=questions,
                    evidence=evidence)
    paths = drafts(row)
    own = [p.stem.removeprefix("draft-body-") for p in paths]
    assert paths, row
    asked = [dict(text=q["text"], options=q["options"], recommended=q.get("default", ""), applied=answer)
             for q, answer in store.asked().get(row, [])]
    decisions = [f"{d['question']} {d['choice']}" for d in store.RECORD["decided"] if d["rowId"] == record["address"]]
    return dict(result="ready_question" if asked else "ready", evidence=evidence, questions=asked,
                decisions=decisions, tickets=[dict(body=blocks_clean(p.read_text(), own)) for p in paths])


def new(ident):
    found = analyze.saved(ident)
    if not found:
        return None
    out = dict(found)
    if found.get("question"):
        out["questions"] = [dict(found["question"], applied=found["question"]["recommended"])]
    tickets = []
    for ticket in found.get("tickets") or []:
        body = ticket["body"].strip()
        if not body.startswith("# "):
            body = f"# {ticket['title']}\n\n{body}"
        tickets.append(dict(body=blocks_clean(body, [])))
    out["tickets"] = tickets
    return out


def versions(row):
    out = {"today": today(row)}
    for arm, tag in (("claude", "c"), ("codex", "x")):
        found = new(f"{tag}-{row}")
        if found:
            out[arm] = found
    return out


def show(letter, v):
    out = [f"\n\n########## Version {letter} ##########\n"]
    kind = v["result"]
    if kind == "close":
        target = f" of {v['duplicateOf']}" if v.get("duplicateOf") else ""
        out.append(f"Outcome: close the follow-up as {v['closeReason']}{target}.")
    elif kind == "backlog":
        out.append(f"Outcome: no ticket now. Move to the backlog `{v['backlog']}` as a {v['backlogType']} ticket.")
    else:
        asked = " after asking the person" if v.get("questions") else " without asking the person"
        out.append(f"Outcome: ready to build{asked}, {len(v['tickets'])} ticket(s).")
    out.append(f"\nEvidence: {neutral(v['evidence'])}")
    for q in v.get("questions") or []:
        out.append(f"\nQuestion to the person: {q['text']}\nOptions: {' | '.join(q['options'])}\n"
                   f"Recommended: {q['recommended']}\nThe tickets are written for this answer: {q['applied']}")
    if v.get("openQuestions"):
        out.append("\nOpen questions:\n" + "\n".join(f"- {neutral(q)}" for q in v["openQuestions"]))
    if v.get("decisions"):
        out.append("\nChoices made without asking:\n" + "\n".join(f"- {neutral(d)}" for d in v["decisions"]))
    for position, ticket in enumerate(v.get("tickets") or [], 1):
        out.append(f"\n===== {letter}, ticket {position} =====\n\n{neutral(ticket['body'])}")
    return "\n".join(out)


def prompt(row, shown):
    followups, unbuilt, backlog = store.lists()
    everything = {**followups, **unbuilt, **backlog}
    referenced = sorted({v["duplicateOf"] for v in shown.values() if v.get("duplicateOf")})
    refs = "".join(f"\n\n===== Ticket {a} (open at the time) =====\n\n{everything[a][2]}" if a in everything
                   else f"\n\n===== Ticket {a} =====\n\nNo open ticket has this address." for a in referenced)
    body = "".join(show(letter, v) for letter, v in shown.items())
    return f"""You judge {len(shown)} results that were produced independently for the same filed follow-up (a bug or
idea an agent noticed). Each result decides what happens to it: close it (fixed, obsolete or a duplicate of an older
open ticket), write the ticket(s) an unattended agent will implement from their text alone (possibly after one or more
questions to the person), or move it to a backlog for design or research. The current working directory holds the code
as it was at that time. Judge every version on its own against that code and the follow-up. Check claims with Read,
Grep and Glob; do not trust any version. Length, style and format are not criteria. References to other new tickets
were removed on purpose: do not judge cross-ticket coordination. A question is worth asking only when its answer
changes something the person sees, a contract (UI, CLI, config key, skill rule) or is costly to undo; an open
trade-off or a needed investigation belongs in a backlog; ticket-sized work with no such point is ready. A version
that applies an answer is judged against that answer: the person may legitimately answer differently from the
recommendation.

Criteria, each graded "good", "minor" (a fault someone would work around cheaply), "serious" (the follow-up is lost or
wrongly closed, the wrong thing gets built, required work is missed, a required check fails, or the ticket runs far
over one context window) or "na" (does not apply to this outcome):
- decision: the outcome (close and its reason or target, ready, ask, backlog) is right.
- claims: statements about current code, commits, tickets, commands, tests and names are true.
- question: the questions asked are needed, clear and have good options; "serious" also when a needed question is
  missing.
- files: the tickets name the right files and functions, and miss none that matter.
- test_seams: the test seams are real, reachable and prove the behaviour.
- scope: the tickets cover the follow-up and the applied answers, nothing contrary or extra; they split sensibly.
- actionable: an implementer can act without guessing.
Use "na" for files, test_seams, scope and actionable when a version has no ticket.

Be even-handed. Report every fault you confirmed, each with the file and symbol or search that shows it. Do not report
a fault you did not check.

End your reply with one JSON object in a ```json block:
{{"correct_outcome": "your own view in a few words", "versions": {{"A": {{"outcome": "right|defensible|wrong",
"close_contradicted": false, "grades": {{"decision": "...", "claims": "...", "question": "...", "files": "...",
"test_seams": "...", "scope": "...", "actionable": "..."}}, "faults": [{{"criterion": "...",
"severity": "minor|serious", "claim": "what the version says or omits", "evidence": "what the code or ticket shows"}}],
"acceptable": true}}}}, "ranking": ["best letter", "...", "worst letter"], "reason": "two sentences"}}
"outcome" is "wrong" only when the code or the tickets show it. "close_contradicted" is true only for a close that the
code or the referenced ticket contradicts. "acceptable" is false when the version has any serious fault.

===== The filed follow-up =====

{store.filed(store.follow_ups()[row])}{refs}
{body}"""


def prepare_judges():
    (BENCH / "judge").mkdir(exist_ok=True)
    for key in SELECTION["rows"]:
        row = int(key)
        found = versions(row)
        order = list(found)
        random.Random(f"optimize-triage-13-{row}").shuffle(order)
        letters = "ABC"[:len(order)]
        (BENCH / f"judge/{row}.key.json").write_text(json.dumps(dict(zip(letters, order))))
        (BENCH / f"judge/{row}.prompt.md").write_text(prompt(row, {l: found[a] for l, a in zip(letters, order)}))
        print(row, dict(zip(letters, order)), [found[a]["result"] for a in order],
              len((BENCH / f"judge/{row}.prompt.md").read_text()))


def spent():
    workers = sum(analyze.usage(r).get("usd", 0) for r in analyze.results().values()
                  if r and r["harness"] == "claude")
    results = [p for p in (BENCH / "judge").glob("*.result.json")]
    judged = [json.loads(p.read_text()) if p.stat().st_size else None for p in results]
    # An unfinished or unreadable judge counts as its whole budget.
    blind = sum(BUDGET if d is None or "total_cost_usd" not in d else d["total_cost_usd"] for d in judged)
    return workers, blind


def one(row):
    path = BENCH / f"judge/{row}.result.json"
    try:
        out = open(path, "x")
    except FileExistsError:
        return row, "already run"
    env = {k: v for k, v in os.environ.items() if not k.startswith(("CLAUDE", "ANTHROPIC"))}
    env.update(CLAUDE_CODE_PROMPT_CACHE_TTL="5m", CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL="5m")
    command = [str(prepare.REPO / "scripts/proc-cap"), "claude", "-p", "--model", MODEL, "--restricted",
               "--strict-mcp-config", "--disable-slash-commands", "--tools", "Read,Grep,Glob", "--disallowedTools",
               "mcp__easel__chart", "--permission-mode", "dontAsk", "--max-budget-usd", str(BUDGET),
               "--output-format", "json"]
    with out:
        done = sp.run(command, input=(BENCH / f"judge/{row}.prompt.md").read_text(), cwd=SRC, env=env,
                      capture_output=True, text=True, timeout=1500)
        out.write(done.stdout or json.dumps(dict(is_error=True, stderr=done.stderr[-2000:])))
    data = json.loads(path.read_text())
    return row, (f"${data.get('total_cost_usd', 0):.2f} {data.get('subtype')} turns {data.get('num_turns')} "
                 f"denials {len(data.get('permission_denials') or [])}")


def main():
    if sys.argv[1] == "prepare":
        return prepare_judges()
    todo = [int(a) for a in sys.argv[2:]] or [int(r) for r in SELECTION["rows"]]
    todo = [r for r in todo if not (BENCH / f"judge/{r}.result.json").exists()]
    first = True
    while todo:
        workers, blind = spent()
        done = [json.loads(p.read_text()).get("total_cost_usd", 0)
                for p in (BENCH / "judge").glob("*.result.json") if p.stat().st_size]
        # A wave may cost its full budget until one judge has shown the real price.
        each = min(BUDGET, 1.6 * max(done)) if done else BUDGET
        size = min(len(todo), 1 if first and not done else AT_ONCE, int((STOP - workers - blind) // each))
        if size < 1:
            print(f"STOP LINE: spent ${workers + blind:.2f}, blind judges not run: {todo}")
            return 2
        first = False
        wave, todo = todo[:size], todo[size:]
        print(f"blind judges {wave}, spent ${workers + blind:.2f}", flush=True)
        with cf.ThreadPoolExecutor(size) as pool:
            for row, note in pool.map(one, wave):
                print(row, note, flush=True)
    workers, blind = spent()
    print(f"claude workers ${workers:.2f} blind ${blind:.2f} total ${workers + blind:.2f}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
