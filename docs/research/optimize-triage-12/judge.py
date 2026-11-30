"""PROTOTYPE, throwaway. Blind quality judge of the Batch build benchmark (gx:optimize-triage/12).

    python3 -B judge.py prepare          one blind prompt per follow-up: its three diffs (1, 2, 4)
    python3 -B judge.py run <stop usd>   run the missing judges, three at a time
    python3 -B judge.py report           grades and faults per arm, with the letters resolved

The letter key stays in judge/<n>.key.json, outside the judge's working directory.
"""
import concurrent.futures as cf
import json
import os
import random
import re
import subprocess as sp
import sys

import prepare

BENCH = prepare.BENCH
SRC, JUDGE = BENCH / "src", BENCH / "judge"
MODEL, BUDGET = "claude-opus-5-5", 2.0
ROWS = [n for g in prepare.GROUPS.values() for n in g]


def diffs(number):
    """{batch size: this follow-up's commit}. A batch commits its members in order."""
    name, members = next((g, m) for g, m in prepare.GROUPS.items() if number in m)
    at = members.index(number)
    found = {1: (f"s-{number}", 0), 2: (f"p-{name}{'ab'[at // 2]}", at % 2), 4: (f"q-{name}", at)}
    out = {}
    for size, (job, index) in found.items():
        git = lambda *a: sp.run(["git", "-C", str(BENCH / "runs" / job / "repo"), *a],
                                capture_output=True, text=True, check=True).stdout
        commits = git("rev-list", "--reverse", f"{prepare.BASE}..HEAD").split()
        assert len(commits) == len(prepare.jobs()[job]), (job, commits)
        out[size] = git("show", "--format=", commits[index])
    return out


def prompt(number, versions):
    body, _ = prepare.ticket([number])
    ticket = "\n\n".join(body)
    shown = "".join(f"\n\n########## Version {l} ##########\n\n```diff\n{d}```\n" for l, d in versions.items())
    return f"""You review {len(versions)} independent implementations of the same ticket. Each is one commit, shown as a
diff. The current working directory holds the code before the change. A diff may sit on top of commits
for other, unrelated tickets, so some context lines may differ from the files you read. Judge only this
ticket. Check claims against the code with Read, Grep and Glob. You cannot run anything; every version
passed the project's changed-file checks.

Criteria, each graded "good", "minor" (a small fault, safe to merge) or "serious" (must be fixed before
merge: a bug, a missed acceptance criterion, a broken caller, a test that proves nothing):
- correctness: no bug and no behaviour change the ticket did not ask for.
- acceptance: every acceptance criterion and test seam is met.
- tests: new or changed tests prove the behaviour.
- design: fits the code around it; no duplication, dead code or needless complexity.
- scope: nothing missing, nothing extra.

Be even-handed. Report every fault you confirmed with the file and symbol that shows it. Do not report a
fault you did not check. Commit size and style are not criteria.

End your reply with one JSON object in a ```json block:
{{"versions": {{"A": {{"grades": {{"correctness": "...", "acceptance": "...", "tests": "...", "design": "...",
"scope": "..."}}, "faults": [{{"criterion": "...", "severity": "minor|serious", "claim": "...",
"evidence": "..."}}], "acceptable": true}}, ...}},
"ranking": ["best letter", "...", "worst letter"], "reason": "two sentences"}}
"acceptable" is false when the version has any serious fault. Equal versions may be listed in any order;
say so in the reason.

===== The ticket =====

{ticket}
{shown}"""


def prepare_judges():
    JUDGE.mkdir(exist_ok=True)
    if not SRC.exists():
        SRC.mkdir()
        tar = sp.run(["git", "-C", str(BENCH / "runs/s-18/repo"), "archive", prepare.BASE],
                     capture_output=True, check=True).stdout
        sp.run(["tar", "-x", "-C", str(SRC)], input=tar, check=True)
    for n in ROWS:
        found = diffs(n)
        order = list(found)
        random.Random(f"optimize-triage-12-{n}").shuffle(order)
        letters = "ABC"
        (JUDGE / f"{n}.key.json").write_text(json.dumps(dict(zip(letters, order))))
        text = prompt(n, {l: found[a] for l, a in zip(letters, order)})
        (JUDGE / f"{n}.prompt.md").write_text(text)
        print(n, "bytes", len(text))


def spent():
    return sum(json.loads(p.read_text() or "{}").get("total_cost_usd", 0) for p in JUDGE.glob("*.result.json"))


def one(n):
    path = JUDGE / f"{n}.result.json"
    env = {k: v for k, v in os.environ.items() if not k.startswith(("CLAUDE", "ANTHROPIC", "GX_"))}
    env.update(CLAUDE_CODE_PROMPT_CACHE_TTL="5m", CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL="5m")
    command = ["claude", "-p", "--model", MODEL, "--restricted", "--strict-mcp-config", "--disable-slash-commands",
               "--tools", "Read,Grep,Glob", "--disallowedTools", "mcp__easel__chart", "--permission-mode", "dontAsk",
               "--max-budget-usd", str(BUDGET), "--output-format", "json"]
    with open(path, "x") as out:
        done = sp.run(command, input=(JUDGE / f"{n}.prompt.md").read_text(), cwd=SRC, env=env,
                      capture_output=True, text=True, timeout=1500)
        out.write(done.stdout or json.dumps(dict(is_error=True, stderr=done.stderr[-2000:], total_cost_usd=0)))
    data = json.loads(path.read_text())
    return n, f"${data.get('total_cost_usd', 0):.2f} {data.get('subtype')} turns {data.get('num_turns')}"


def run(stop):
    todo = [n for n in ROWS if not (JUDGE / f"{n}.result.json").exists()]
    while todo:
        done = [json.loads(p.read_text()).get("total_cost_usd", 0) for p in JUDGE.glob("*.result.json")]
        # Headroom: a wave may cost its full budget until one judge has shown the real price.
        each = min(BUDGET, 1.4 * max(done)) if done else BUDGET
        size = min(len(todo), 3 if done else 1, int((stop - spent()) // each))
        if size < 1:
            print(f"STOP LINE: judges spent ${spent():.2f}, not run: {todo}")
            return 2
        wave, todo = todo[:size], todo[size:]
        with cf.ThreadPoolExecutor(size) as pool:
            for n, note in pool.map(one, wave):
                print(n, note, flush=True)
    print(f"judges ${spent():.2f}")


def report():
    totals = {}
    for n in ROWS:
        key = json.loads((JUDGE / f"{n}.key.json").read_text())
        text = json.loads((JUDGE / f"{n}.result.json").read_text())["result"]
        verdict = json.loads(re.findall(r"```json\s*(.*?)```", text, re.S)[-1])
        print(f"\n## {n} ranking", [key[l] for l in verdict["ranking"]], "-", verdict["reason"])
        for letter, v in sorted(verdict["versions"].items(), key=lambda kv: key[kv[0]]):
            size = key[letter]
            t = totals.setdefault(size, dict(acceptable=0, serious=0, minor=0, first=0))
            t["acceptable"] += v["acceptable"]
            t["first"] += verdict["ranking"][0] == letter
            for f in v["faults"]:
                t[f["severity"]] += 1
                print(f"size {size} {f['severity']} [{f['criterion']}] {f['claim']}")
    print("\ntotals", json.dumps(totals, sort_keys=True))
    print(f"judges ${spent():.2f}")


if __name__ == "__main__":
    if sys.argv[1] == "prepare":
        prepare_judges()
    elif sys.argv[1] == "run":
        sys.exit(run(float(sys.argv[2])))
    else:
        report()
