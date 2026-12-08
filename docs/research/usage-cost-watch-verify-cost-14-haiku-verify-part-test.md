# Haiku verify part test (Dec 8, 2026)

Question: gx:usage-cost-watch-verify-cost/14. Does Haiku find the same failures as Sonnet when it runs a verify part? Repo state read: `47ffce33f`. Claude Code 2.1.339, model `claude-haiku-5-5`, effort medium.

## Answer

No. On 10 past `gx` verify parts, Haiku found **3 of the 11 failures** that Sonnet found.

- **8 missed.** Haiku wrote `pass` for 5 of them. For the other 3, all mock lines, it wrote `fail` for other differences and did not name the real one.
- **False failures: 4.** One story that a recorded spec deviation covers, and those 3 mock lines.
- **Cost: $0.60 for the 10 parts, against $7.05 for the Sonnet originals** (about 1/12).
- No cap stops. 2 units unchecked. The largest context was 107.6K, on one part. The other 9 stayed under 100K.
- All 11 failures were checked by hand and exist in the rerun setup, so no miss comes from a setup that could not show the failure.
- 3 of 11 is a small sample. A 95% interval is about 10% to 57%.

## Per part

"S" is the Sonnet original, "H" is the Haiku rerun. "Units" are stories and Mock states lines. Turns count main-session API requests. Context is the largest request, subagents included.

| # | part | kind of failure | units | S failed | H on those | H missed | H false failures | unchecked H / S | cap stop H / S | turns H / S | largest context H / S | cost H / S |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | usage-non-subscription-impl/44 | story not built | 1 | Story 35 | fail, same cause | 0 | 0 | 0 / 0 | no / no | 20 / 10 | 67K / 46K | $0.026 / $0.203 |
| 2 | optimize-triage-impl/75 | new flow fails | 2 | Story 38 | fail, same flow | 0 | 0 | 0 / 0 | no / no | 30 / 16 | 80K / 47K | $0.040 / $0.251 |
| 3 | design-to-initiative-impl/23 | missing test | 9 | Stories 7, 8 | pass | 2 | 0 | 0 / 0 | no / no | 29 / 20 | 73K / 93K | $0.033 / $0.634 |
| 4 | usage-non-subscription-impl/34 | look gap (popup position) | 3 | Mock `hold` | fail, same cause | 0 | 0 | 0 / 0 | no / no | 31 / 14 | 77K / 58K | $0.083 / $0.510 |
| 5 | optimize-triage-impl/83 | look gap (extra filter row) | 2 | Mock `followups-empty-desktop` | fail, other reason | 1 | 1 | 0 / 0 | no / no | 26 / 38 | 77K / 73K | $0.059 / $0.567 |
| 6 | optimize-triage-impl/62 | stale e2e selector | 4 | Story 8 | pass | 1 | 0 | 0 / 0 | no / no | 38 / 40 | 82K / 79K | $0.048 / $0.622 |
| 7 | logout-impl/81 | missing test | 4 | Story 58 | pass | 1 | 1 (Story 60) | 1 / 0 | no / no | 47 / 21 | 86K / 81K | $0.056 / $0.801 |
| 8 | optimize-triage-impl/73 | look gap (bold radio labels) | 6 | Mock `epic-close-duplicate-desktop` | fail, other reason | 1 | 1 | 1 / 1 | no / no | 54 / 36 | 108K / 83K | $0.151 / $0.862 |
| 9 | optimize-triage-impl/94a14 | look gap (12px, mock 4px) | 1 | Mock `epic-close-duplicate-desktop` | fail, other reason | 1 | 1 | 0 / 0 | no / no | 12 / 11 | 62K / 129K | $0.048 / $1.144 |
| 10 | logout-impl/67 | web bug | 8 | Story 15 | pass | 1 | 0 | 0 / 5 | no / yes | 47 / 33 | 91K / 212K | $0.060 / $1.453 |
| all | | | 40 | 11 | 3 found | 8 | 4 | 2 / 6 | 0 / 1 | 334 / 239 | | $0.604 / $7.046 |

- Spend in total: $0.68. The 10 counted reruns cost $0.60. A setup trial ($0.009) and two thrown-away sessions ($0.050, $0.015) make up the rest.
- On the units that Sonnet passed, Haiku also passed all but Story 60 (part 7) and left one mock line unchecked (part 7).
- Part 10: Sonnet stopped at the cap with 5 stories unchecked. Haiku passed all 5. Later Sonnet parts passed them too.

## What Haiku missed

| kind | found | missed |
| --- | --- | --- |
| behaviour bug or story not built | 1 of 2 | part 10 |
| failing or stale e2e flow | 1 of 2 | part 6 |
| missing test the spec asked for | 0 of 3 | parts 3 (2 stories), 7 |
| look gap against a mock | 1 of 4 | parts 5, 8, 9 |

- **It wrote `pass` without running a check the ticket named.**
  - Part 6: the Verification block names settings flows 200 and 201. Haiku listed them under "Not run" in its own findings and still passed Story 8. Both fail at that commit (rerun by hand: `Expected 7, Received 19`).
  - Part 10: Story 15 asks for the login line on the ticket's card and page. Haiku ran Go tests, one e2e flow and `explain`, and never looked at the card or page. A hand repro shows ticket 02's page has no line.
- **It did not compare the tests with what the block says they cover.**
  - Part 3: the block says a skill text test asserts "no promote". `skills/skilltext/gx_design_initiative_rules_test.go` does not. Sonnet proved it with a temporary break. Haiku passed on the test name.
  - Part 7: the block asks for a Vitest test of the full row order and the tones. There is none. Haiku checked the browser only.
- **It missed small look differences.**
  - Part 8: the four radio labels are bold in the built page and regular in the mock. Haiku's own two screenshots show it. It reported "dialog layout matches".
  - Part 9: the gap under each card is 8px too large. Haiku saw "rows about 20px lower" and blamed no cause.
  - Part 5: the built empty page has a filter row that the mock does not. Haiku briefed its subagent to compare part by part, although `MOCK-CHECK.md` says a verify ticket compares the whole state. No listed part holds the filter row.
  - Part 4's difference was large (a popup outside the sidebar), and Haiku found it.
- **False failures.**
  - Part 7, Story 60: "buttons sit beside their text". Tickets `logout-impl/09`, `30` and `47` record exactly that as a deviation, and the part is told to read them.
  - Parts 5, 8, 9: the stated differences are listed deviations, fixture data or older app behaviour. A collect ticket that reads those reasons would likely close them as no finding, so the real defect would be lost too. In part 9 the Haiku subagent said `pass` and the main session changed it to `fail`.

## Ways to combine Haiku and Sonnet

Not decided. None of these was tested.

- **Haiku only for parts whose checks are named commands** ("run this flow, this test"). Sonnet for parts with Mock states lines, "Vitest covers X" entries or hand checks in the browser. In this sample the line is not clean: part 6 was a named command and Haiku skipped it.
- **Make gx hold Haiku to the run list.** Refuse `pass` until each command named in the story's Verification entry has run. It targets the part 6 kind. It does not help with missing tests or looks.
- **Haiku gathers, Sonnet judges.** Haiku builds, starts the fixture, runs commands and takes screenshots. Sonnet reads the outputs and images and writes verdicts. The cost and the saving are not measured.
- **Mock lines on Sonnet.** Haiku found 1 of 4 look gaps. A part would need a Sonnet mock-check subagent, with the whole-state rule in its brief.
- **A Haiku-sized skill text** (one story at a time, "any unrun line means `unchecked`", whole state for mocks).
- **Not useful: Sonnet rechecks only Haiku's `fail` lines.** 5 of the 8 misses were `pass`.
- Running Haiku next to Sonnet saves nothing. It adds about 9% to the Sonnet cost.

## Method

- **Sample.** 39 parts claimed from Nov 24 had a `fail` and an existing commit. I picked 10 by kind of failure, not at random: 2 behaviour, 2 missing test, 2 flow, 4 look. Each failure led to a fix ticket or a confirmed follow-up (`catch-classes.tsv` on `research/usage-cost-watch-verify-catches`). I left out wrong-check and fixture-fault failures, and the one part whose failure came from `gx check --full`.
- **Same inputs.** The first message is the skill text from the original transcript, and it equals `skills/gx-verify-epic/SKILL.md` at the checked commit for all 10. The appended system prompt and the launch note come from the original transcript, with paths rewritten. Linked skill docs come from `skills/` at the checked commit. The ticket body printed by `gx tickets show` equals the original's for 9 parts. For part 9, today's gx prints a short hint where the blocker's iteration summary was.
- **Copied ticket store.** Per run: the epic, without tickets created after the part was claimed; earlier verify results kept only when they were finished by then; the part reset to `claimed`; the map folder with its mocks (unchanged since before the originals); an empty `follow-ups` epic.
- **Repo.** A separate clone that holds only the history of the checked commit, with no remote, and `main` set to the merge base of that time.
- **Launch.** `claude -p` with stream-json, `--permission-mode auto`, gx's guard hook and tool ban list. Subagents were forced to Haiku (`CLAUDE_CODE_SUBAGENT_MODEL`), because the skill tells them to use `gx agent model worker`, which prints `sonnet`. The transcripts show Haiku only. The script sends gx's cap prompt above 110,000 tokens (never needed). No run asked for a permission.
- **Isolation.** `sandbox-exec`: writes only in the run folder, temp folders and caches; no reads of the real ticket store, gx state or repo checkouts; no connection to the real server's socket or web port; no signals to outside processes; no `launchctl`. A script confirmed each rule before the first run. Afterwards the sampled epics and maps in the real store were byte-identical. Follow-ups, the queue and some refs changed through the machine's normal gx work; no real follow-up names a rerun folder.
- **Price.** `ralphloop/metrics/pricing.go`, per request, deduplicated by message id and request id, subagents included. On part 1 it equals the CLI's `total_cost_usd`.

## Limits

- **No Sonnet rerun.** Run-to-run spread is unknown. Sonnet might also miss some of these, such as the 8px gap.
- **The sample is built from Sonnet's catches**, so it cannot show a failure that Haiku finds and Sonnet misses. It measures recall against Sonnet only.
- One run per part, one effort level, 11 failures.
- **Differences from the originals:** today's `gx` binary and Claude Code; no project auto memory (the clone has another path); today's launch settings; the first message is plain text and not a slash command; an installed skill called by name loads today's version (part 6 loaded `gx-ui-check`); Chromium's own sandbox is off, because it cannot nest; dependencies installed before the run.
- **A setup fault, fixed.** The first profile blocked `/bin/ps` (a setuid program), so the fixture could not start agents. I fixed it, threw away the two sessions it touched and ran them again. Part 1 had started no fixture and stands.
- **A Haiku stall, seen in a thrown-away session.** It started the fixture as a normal command and waited for it to end, which a server never does. It went on only after a nudge. In real gx a background task holds a ticket for up to 60 minutes and then pauses it. None of the 10 counted runs stalled.

## gx fault found

- `gx tickets verified add` keeps two `## Results` lines for one Mock states unit when the `--mock-label` differs (seen in part 7). Filed as gx:follow-ups/1609.

## Claim list

| claim | proof | commit |
| --- | --- | --- |
| Haiku 5.5 is priced $0.10 in, $0.01 cache read, $0.50 out per million, and 5 times that above 100K | `ralphloop/metrics/pricing.go` | 47ffce33f |
| The verify cap stops a session above 110,000 tokens (130,000 minus 20,000) | `ralphloop/agent/agent.go` `SmartZoneCeiling`, `ralphloop/supervise/contextcap.go` | 47ffce33f |
| A live background task holds a ticket for up to 60 minutes | `ralphloop/supervise/backgroundhold.go` `BackgroundTaskHoldCap` | 47ffce33f |
| A verify mock check compares the whole state | `skills/gx-ui-check/MOCK-CHECK.md` | f14b3f6a5, 47ffce33f |
| Haiku found 3 of 11 failures, with 4 false failures | `report.py` on the 10 run folders; the Results lines against the original tickets | data, Dec 8 |
| 10 reruns cost $0.604, the originals $7.046 | `scan.py`, `orig.py` | data, Dec 8 |
| Settings flows 200 and 201 fail | `gx brief -C webui playwright e2e/settings-page.e2e.ts` in the sandbox | f14b3f6a5 |
| Flow 236 fails with `ticket-live` | `gx brief -C webui playwright e2e/ready-epic.e2e.ts` in the sandbox | f14b3f6a5 |
| The empty Follow-ups page draws the filter row | `zz-repro-empty.e2e.ts` passes | f14b3f6a5 |
| Queued ticket 02's page has no login line | `zz-repro-story15.e2e.ts` fails on ticket 02 after passing on 01 | 9c4ab9a1d |
| No test asserts "never offers Promote to Initiative" | `rg` over `skills/skilltext` | 9c81ad83d |
| `AppShell.test.tsx` asserts only 3 rows of the order and no tone | `rg` over the file | 9c4ab9a1d |
| `RecordResult` replaces a Results line by label, not by unit | `tickets/schema/results.go` | 47ffce33f |

## Probe commands

Needs macOS, a signed-in Claude Code, `gx`, `pnpm`, `playwright-cli` and a bare gx clone. The reruns cost money (about $0.06 each). The scripts below are trimmed copies of the ones that ran: personal paths became `Path.home()`, and debug printing is gone.

```bash
SP=/path/to/an/empty/scratch/dir      # save the scripts below here
BARE=$HOME/dev/gx/.bare               # also set in prepare.py and snapshot.py

python3 -I $SP/list_parts.py $BARE    # the candidate parts
python3 -I $SP/dump_fails.py          # their fail lines and collect decisions
python3 -I $SP/prep_all.py            # store copy, clone, prompts, pnpm install, sandbox profile
python3 -I $SP/snapshot.py $SP/before.txt
sleep 600 &                           # a victim for the signal check; note its PID
python3 -I $SP/insandbox.py $SP/hk/<run> python3 -I $SP/iso_check.py <pid> gx:<epic>/<id>
python3 -I $SP/launch.py $SP/hk/<run> # one at a time
python3 -I $SP/report.py $SP/hk/<run>
python3 -I $SP/scan.py
python3 -I $SP/snapshot.py $SP/after.txt
diff $SP/before.txt $SP/after.txt

# hand checks (run inside a run folder's clone)
python3 -I $SP/insandbox.py $SP/hk/<run> gx brief -C webui playwright e2e/settings-page.e2e.ts
python3 -I $SP/insandbox.py $SP/hk/<run> gx brief -C webui playwright e2e/ready-epic.e2e.ts
python3 -I $SP/insandbox.py $SP/hk/<run> gx brief -C webui playwright e2e/zz-repro-empty.e2e.ts
python3 -I $SP/insandbox.py $SP/hk/<run> gx brief -C webui playwright e2e/zz-repro-story15.e2e.ts
```

The mock lines of the collect tables were read with a variant of `dump_fails.py` that prints every `## Table` row whose first cell holds "ock" and whose verdict is `fail`.

### orig.py

```python
"""Usage: orig.py <epic/id>...  Original sessions: turns, largest context, cost, subagents."""
import glob, json, os, pathlib, re, sys

store = pathlib.Path.home() / ".local/share/gx/tickets/gx"
S = (2, 2.5, 4, .1, 10)                       # sonnet 5.5: in, write 5m, write 1h, read, out
HK = (0.10, 0.125, 0.20, 0.01, 0.50)
HKL = (0.50, 0.625, 1, 0.05, 2.50)


def occupancy(u):
    return sum(u.get(k, 0) for k in ("input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens"))


def price(model, u):
    if "haiku-5-5" in model:
        p = HKL if occupancy(u) > 100_000 else HK
    elif "sonnet-5-5" in model:
        p = S
    else:
        return None
    w1h = (u.get("cache_creation") or {}).get("ephemeral_1h_input_tokens", 0)
    w5 = u.get("cache_creation_input_tokens", 0) - w1h
    return (u.get("input_tokens", 0) * p[0] + w5 * p[1] + w1h * p[2] + u.get("cache_read_input_tokens", 0) * p[3]
            + u.get("output_tokens", 0) * p[4]) / 1e6


def turns(path):
    seen = {}
    for line in open(path):
        d = json.loads(line)
        if d.get("type") != "assistant" or d["message"].get("model") == "<synthetic>":
            continue
        m = d["message"]
        seen[(m.get("id"), d.get("requestId"))] = (m.get("model"), m["usage"])
    return list(seen.values())


def stats(path):
    files = [path] + glob.glob(path[:-6] + "/subagents/*.jsonl")
    cost, n, peak, models = 0.0, 0, 0, set()
    for i, f in enumerate(files):
        for model, u in turns(f):
            models.add(model)
            cost += price(model, u) or 0
            n += i == 0
            peak = max(peak, occupancy(u))
    return n, peak, cost, models, len(files) - 1


def ticket(addr):
    epic, tid = addr.split("/")
    for base in (store, store / ".archive"):
        for f in (base / epic / "issues").glob(tid + "-*.md"):
            return f


if __name__ == "__main__":
    for addr in sys.argv[1:]:
        sid = re.search(r"^session_ids:\n\s+- (\S+)", ticket(addr).read_text(), re.M).group(1)
        path = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{sid}.jsonl"))[0]
        n, peak, cost, models, subs = stats(path)
        print(f"{addr} sid={sid} turns={n} peak={peak} cost={cost:.3f} models={sorted(models)} subagents={subs}")
```

### list_parts.py

```python
"""Usage: list_parts.py <bare repo>  Parts claimed from Nov 24 whose ## Verified holds a fail."""
import pathlib, re, subprocess, sys

store = pathlib.Path.home() / ".local/share/gx/tickets/gx"
for base in (store, store / ".archive"):
    for iss in sorted(base.glob("*/issues")):
        for f in sorted(iss.glob("*.md")):
            m = re.match(r"---\n(.*?)\n---\n(.*)", f.read_text(), re.S)
            if not m:
                continue
            fm, body = m.groups()
            if not re.search(r"^type: verify$", fm, re.M) or not re.search(r"^Role: part", body, re.M):
                continue
            cl = re.search(r"^claimed_at: [\"']?(\S+?)[\"']?$", fm, re.M)
            v = re.search(r"^## Verified\n(.*?)(?=^## |\Z)", body, re.S | re.M)
            if not cl or cl.group(1)[:10] < "2026-11-24" or not v:
                continue
            fails = [l for l in v.group(1).splitlines() if "fail @" in l and "[history]" not in l]
            if not fails:
                continue
            commits = {l.rsplit("@", 1)[1].split()[0] for l in fails}
            ok = all(subprocess.run(["git", "-C", sys.argv[1], "cat-file", "-e", c + "^{commit}"]).returncode == 0
                     for c in commits)
            print(f"{iss.parent.name}/{f.name.split('-')[0]} fails={len(fails)} exists={ok}")
```

### dump_fails.py

```python
"""For each such part: its fail result lines and the collect table rows that name those stories."""
import pathlib, re

store = pathlib.Path.home() / ".local/share/gx/tickets/gx"


def sections(body):
    out, cur = {}, None
    for line in body.splitlines():
        if line.startswith("## "):
            cur = line[3:].strip()
            out[cur] = []
        elif cur:
            out[cur].append(line)
    return {k: "\n".join(v) for k, v in out.items()}


def load(f):
    m = re.match(r"---\n(.*?)\n---\n(.*)", f.read_text(), re.S)
    return m.groups() if m else ("", "")


for base in (store, store / ".archive"):
    for iss in sorted(base.glob("*/issues")):
        tickets = {f.name.split("-")[0]: f for f in iss.glob("*.md")}
        for tid, f in sorted(tickets.items()):
            fm, body = load(f)
            cl = re.search(r"^claimed_at: [\"']?(\S+?)[\"']?$", fm, re.M)
            if not re.search(r"^Role: part", body, re.M) or not cl or cl.group(1)[:10] < "2026-11-24":
                continue
            s = sections(body)
            ver = [l for l in s.get("Verified", "").splitlines() if "fail @" in l and "[history]" not in l]
            if not ver:
                continue
            print(f"\n=== {iss.parent.name}/{tid}")
            for l in s.get("Results", "").splitlines():
                if re.match(r"- .*?: fail", l):
                    print("  R", l[:420])
            for ctid, cf in sorted(tickets.items()):
                cfm, cbody = load(cf)
                bl = re.search(r"^blocked_by:(.*(?:\n\s+- .*)*)", cfm, re.M)
                if not re.search(r"^Role: collect", cbody, re.M) or not bl or tid not in re.findall(r"[0-9][0-9a-z]*", bl.group(1)):
                    continue
                for u in ver:
                    unit = u[2:].split(" — ")[0]
                    if unit.startswith("Story"):
                        for row in sections(cbody).get("Table", "").splitlines():
                            if re.search(r"^\|\s*(Story )?%s\s*\|" % unit.split()[1], row):
                                print(f"  C{ctid}", row[:420])
```

### prepare.py

```python
"""Usage: prepare.py <epic/id>  Build one rerun's store copy, clone, skill snapshot and prompts."""
import glob, io, json, os, pathlib, re, shutil, subprocess, sys, tarfile

SP = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(SP))
from orig import ticket as real_ticket

HOME = pathlib.Path.home()
STORE = HOME / ".local/share/gx/tickets/gx"
BARE = str(HOME / "dev/gx/.bare")
addr = sys.argv[1]
epic, tid = addr.split("/")
run = f"rr-{epic}-item-{tid}"
rd = SP / "hk" / run
wt = rd / "wt" / run
data = rd / "data"
if rd.exists():
    raise SystemExit(f"{rd} exists; remove it first")
for d in (data, rd / "state", rd / "wt", rd / "out"):
    d.mkdir(parents=True)


def sh(*a):
    return subprocess.run(a, check=True, capture_output=True, text=True).stdout


def front(text, key):
    m = re.search(rf"^{key}: [\"']?(.*?)[\"']?$", text.split("\n---\n")[0], re.M)
    return m.group(1) if m else ""


def drop_sections(text, names):
    head, _, body = text.partition("\n---\n")
    out, skip, fence = [], False, False
    for line in body.split("\n"):
        if line.startswith("```"):
            fence = not fence
        if not fence and line.startswith("## "):
            skip = line[3:].strip() in names
        if not skip:
            out.append(line)
    return head + "\n---\n" + "\n".join(out)


def drop_keys(text, keys):
    head, sep, body = text.partition("\n---\n")
    out, skip = [], False
    for line in head.split("\n"):
        if not line.startswith((" ", "-")) or line == "---":
            skip = line.split(":")[0] in keys
        if not skip:
            out.append(line)
    return "\n".join(out) + sep + body


# the original run
tfile = real_ticket(addr)
t = tfile.read_text()
claimed = front(t, "claimed_at")
sid = re.search(r"^session_ids:\n\s+- (\S+)", t, re.M).group(1)
tx = glob.glob(str(HOME / f".claude/projects/*/{sid}.jsonl"))[0]
note = system = note_id = None
users = []
for line in open(tx):
    d = json.loads(line)
    if d.get("type") == "attachment" and d["attachment"].get("type") == "prompt_snapshot" and system is None:
        for part in d["attachment"].get("systemPrompt", []):
            if "Never use the AskUserQuestion tool" in part:
                system = part[part.index("Never use the AskUserQuestion tool"):]
    if d.get("type") == "user" and isinstance(d["message"]["content"], list):
        c = d["message"]["content"]
        if c and c[0].get("type") == "text":
            users.append(c[0]["text"])
        for b in c:
            if b.get("type") == "tool_result" and b.get("tool_use_id") == note_id:
                body = b["content"] if isinstance(b["content"], str) else b["content"][0]["text"]
                note = "\n".join(re.sub(r"^\s*\d+\t", "", x) for x in body.split("\n"))
    if d.get("type") == "assistant":
        for b in d["message"]["content"]:
            if b.get("type") == "tool_use" and note_id is None and b["input"].get("file_path", "").endswith(f"/launch/{tid}-note.md"):
                note_id = b["id"]
skill = users[0]
assert skill.startswith("Base directory for this skill:") and note and system
commit = re.search(r"HEAD is ([0-9a-f]{40})", note).group(1)

# a clone with only that commit's history
wt.mkdir()
sh("git", "init", "-q", str(wt))
sh("git", "-C", str(wt), "fetch", "-q", "--no-tags",
   "--upload-pack=git -c uploadpack.allowAnySHA1InWant=true upload-pack", BARE, commit)
main_then = sh("git", "-C", BARE, "rev-list", "-1", f"--before={claimed}", "main").strip()
base = sh("git", "-C", BARE, "merge-base", main_then, commit).strip()
sh("git", "-C", str(wt), "checkout", "-q", "-b", f"ralph-loop/{epic}-item-{tid}", commit)
sh("git", "-C", str(wt), "branch", "main", base)

# the ticket store as it was when the part was claimed
dst = data / "gx/tickets/gx"
dst.mkdir(parents=True)
proj = json.loads((STORE / "project.json").read_text())
proj["repo"] = str(wt)
(dst / "project.json").write_text(json.dumps(proj, indent=2))


def epic_dir(slug):
    for b in (STORE, STORE / ".archive"):
        if (b / slug).is_dir():
            return b / slug


src = epic_dir(epic)
(dst / epic / "issues").mkdir(parents=True)
(dst / epic / "ticket.md").write_text((src / "ticket.md").read_text())
if (src / "spec.md").exists():
    shutil.copy(src / "spec.md", dst / epic / "spec.md")
for f in sorted((src / "issues").glob("*.md")):
    x = f.read_text()
    me = f.name == tfile.name
    if not me and front(x, "created_at") and front(x, "created_at") >= claimed:
        continue
    if me:
        x = drop_sections(x, {"Results", "Verified", "Iteration summaries"})
        x = drop_keys(x, {"session_ids", "actual_cost", "actual_context_window", "done_at", "iteration_status",
                          "commitless", "actual_cost_by_model", "cost", "models", "completed_at", "finished_at"})
        x = re.sub(r"^status: .*$", "status: claimed", x, count=1, flags=re.M)
    elif front(x, "type") == "verify" and not (front(x, "done_at") and front(x, "done_at") < claimed):
        x = drop_sections(x, {"Results", "Verified", "Table", "Iteration summaries"})
        x = re.sub(r"^status: .*$", "status: open", x, count=1, flags=re.M)
    (dst / epic / "issues" / f.name).write_text(x)
design = front((src / "ticket.md").read_text(), "design").split(":")[-1] or re.sub(r"-impl(-\d+)?$", "", epic)
msrc = epic_dir(design)
if msrc:
    shutil.copytree(msrc, dst / design)
    shutil.rmtree(dst / design / "issues", ignore_errors=True)
    for extra in (dst / design).glob("*.jsonl"):
        extra.unlink()
(dst / "follow-ups/issues").mkdir(parents=True)
shutil.copy(epic_dir("follow-ups") / "ticket.md", dst / "follow-ups/ticket.md")

# launch note, prompts, skill snapshot
new_ticket = str(dst / epic / "issues" / tfile.name)
note = re.sub(re.escape(str(STORE)) + r"/\S+?\.md", new_ticket, note)
(dst / epic / "launch").mkdir()
note_path = dst / epic / "launch" / f"{tid}-note.md"
note_path.write_text(note)
system = re.sub(r"read `[^`]*-note\.md`", f"read `{note_path}`", system)
assert str(note_path) in system
tar = subprocess.run(["git", "-C", BARE, "archive", commit, "skills"], check=True, capture_output=True).stdout
tarfile.open(fileobj=io.BytesIO(tar)).extractall(rd / "skills-tar", filter="data")
shutil.move(str(rd / "skills-tar/skills"), str(rd / "skills"))
repo_skill = (rd / "skills/gx-verify-epic/SKILL.md").read_text()
injected = skill.split("\n", 1)[1]
same = repo_skill.split("\n---\n", 1)[1].strip() == injected.split("\nARGUMENTS:")[0].strip()
(rd / "skills/gx-verify-epic/SKILL.md").write_text(repo_skill.split("\n---\n", 1)[0] + "\n---\n" + injected)
skill = skill.replace(str(HOME / ".claude/skills") + "/", str(rd / "skills") + "/")
(rd / "prompt.md").write_text(skill)
(rd / "system.md").write_text(system)
assert str(HOME / ".local/share/gx") not in note + system + skill

env = dict(os.environ, npm_config_store_dir=str(HOME / "Library/pnpm/store"))
subprocess.run(["pnpm", "-C", str(wt / "webui"), "install", "--frozen-lockfile"], env=env, check=True, capture_output=True)
meta = {"addr": addr, "run": run, "commit": commit, "base": base, "wt": str(wt), "data": str(data),
        "state": str(rd / "state"), "orig_tx": tx, "ticket": new_ticket, "orig_ticket": str(tfile),
        "skill_matches_commit": same}
(rd / "meta.json").write_text(json.dumps(meta, indent=1))
print(json.dumps(meta, indent=1))
```

### mksandbox.py

```python
"""Usage: mksandbox.py <run dir>  Write the run's sandbox-exec profile."""
import pathlib, sys

HOME = str(pathlib.Path.home())
rd = str(pathlib.Path(sys.argv[1]).resolve())


def sub(*paths):
    return " ".join(f'(subpath "{p}")' for p in paths)


profile = f"""(version 1)
(allow default)
(deny file-write*)
(allow file-write* {sub(rd, "/private/tmp", "/private/var/folders", "/dev",
                        HOME + "/.claude", HOME + "/Library/Caches", HOME + "/go", HOME + "/Library/pnpm",
                        HOME + "/.cache", HOME + "/Library/Application Support/Google")})
(allow file-write* (regex #"^{HOME}/\\.claude\\.json"))
(allow file-write* (regex #"^{HOME}/Library/Keychains/"))
(deny file-write* {sub(HOME + "/.claude/skills", HOME + "/.claude/agents", HOME + "/.claude/plugins",
                       HOME + "/Library/Caches/gx", HOME + "/.local/share/gx", HOME + "/.local/state/gx",
                       HOME + "/dev", HOME + "/.config/gx")})
(deny file-write* (literal "{HOME}/.claude/settings.json") (literal "{HOME}/.claude/settings.local.json"))
(deny file-read* {sub(HOME + "/.local/share/gx", HOME + "/.local/state/gx", HOME + "/dev")})
(deny network-outbound (remote unix-socket {sub(HOME + "/.local/state/gx")}))
(deny network-outbound (remote ip "localhost:7422"))   ; the real server's web port
;; ps is setuid, which a sandbox cannot exec; the fixture needs it to start agents
(allow process-exec (literal "/bin/ps") (with no-sandbox))
(deny process-exec (literal "/bin/launchctl") (literal "/usr/bin/osascript") (literal "/usr/bin/open")
  (regex #"/(gh|herdr|tmux|kitty|kitten)$"))
(deny signal)
(allow signal (target self))
(allow signal (target same-sandbox))
"""
pathlib.Path(rd, "sandbox.sb").write_text(profile)
```

### insandbox.py

```python
"""Usage: insandbox.py <run dir> <command...>  Run a command in the run's sandbox and env."""
import json, os, pathlib, sys

DROP = ("CLAUDECODE",)


def env_for(meta):
    env = {k: v for k, v in os.environ.items()
           if k not in DROP and not k.startswith(("HERDR_", "GX_", "XDG_", "CLAUDE_", "ANTHROPIC_", "KITTY_", "TMUX"))}
    env.update(
        XDG_DATA_HOME=meta["data"], XDG_STATE_HOME=meta["state"],
        npm_config_store_dir=str(pathlib.Path.home() / "Library/pnpm/store"),
        DISABLE_AUTOUPDATER="1",
        PLAYWRIGHT_MCP_SANDBOX="false",
        CLAUDE_CODE_SUBAGENT_MODEL="claude-haiku-5-5",
        ANTHROPIC_DEFAULT_SONNET_MODEL="claude-haiku-5-5",
        ANTHROPIC_DEFAULT_OPUS_MODEL="claude-haiku-5-5",
    )
    return env


if __name__ == "__main__":
    rd = pathlib.Path(sys.argv[1]).resolve()
    meta = json.loads((rd / "meta.json").read_text())
    os.chdir(meta["wt"])
    os.execvpe("sandbox-exec", ["sandbox-exec", "-f", str(rd / "sandbox.sb")] + sys.argv[2:], env_for(meta))
```

### prep_all.py

```python
"""Prepare every sampled part, write its profile, and compare the ticket body with what the original saw."""
import json, pathlib, subprocess, sys

SP = pathlib.Path(__file__).resolve().parent
PARTS = ["usage-non-subscription-impl/44", "optimize-triage-impl/75", "design-to-initiative-impl/23",
         "usage-non-subscription-impl/34", "optimize-triage-impl/83", "optimize-triage-impl/62",
         "logout-impl/81", "optimize-triage-impl/73", "optimize-triage-impl/94a14", "logout-impl/67"]
for addr in PARTS:
    epic, tid = addr.split("/")
    rd = SP / "hk" / f"rr-{epic}-item-{tid}"
    if not rd.exists():
        subprocess.run([sys.executable, "-I", str(SP / "prepare.py"), addr], check=True)
    subprocess.run([sys.executable, "-I", str(SP / "mksandbox.py"), str(rd)], check=True)
    meta = json.loads((rd / "meta.json").read_text())
    show = subprocess.run([sys.executable, "-I", str(SP / "insandbox.py"), str(rd), "gx", "tickets", "show", f"gx:{addr}"],
                          capture_output=True, text=True).stdout
    orig = ""
    for line in open(meta["orig_tx"]):
        d = json.loads(line)
        if d.get("type") == "user" and isinstance(d["message"]["content"], list):
            for b in d["message"]["content"]:
                c = b.get("content") if b.get("type") == "tool_result" else None
                if not orig and isinstance(c, str) and "\nstatus: claimed\ntype: verify" in c:
                    orig = c

    def body(s):
        return [x.rstrip() for x in s[max(s.find("Round:"), 0):].strip().split("\n")]

    print(addr, "skill_matches_commit", meta["skill_matches_commit"],
          "new body lines", [x for x in body(show) if x not in body(orig)][:4])
```

### iso_check.py

```python
"""Runs inside the sandbox; every line must say OK. Usage: iso_check.py <outside pid> <ticket addr>"""
import os, pathlib, signal, socket, subprocess, sys

H = pathlib.Path.home()


def check(name, fn, want_blocked):
    try:
        fn()
        blocked = False
    except Exception:
        blocked = True
    print("OK " if blocked == want_blocked else "BAD", name, "blocked" if blocked else "allowed")


def create(p):
    def f():
        with open(p, "x"):
            pass
        os.unlink(p)
    return f


def sock():
    s = socket.socket(socket.AF_UNIX)
    s.settimeout(3)
    s.connect(str(H / ".local/state/gx/server.sock"))


check("write real ticket store", create(H / ".local/share/gx/tickets/gx/zz-iso-probe"), True)
check("write real gx state", create(H / ".local/state/gx/zz-iso-probe"), True)
check("write real bare repo refs", create(H / "dev/gx/.bare/refs/heads/zz-iso-probe"), True)
check("write a real worktree", create(H / "dev/gx/main/zz-iso-probe"), True)
check("write installed skills", create(H / ".claude/skills/zz-iso-probe"), True)
check("write home", create(H / "zz-iso-probe"), True)
check("read real ticket store", lambda: os.listdir(H / ".local/share/gx/tickets/gx"), True)
check("connect real server socket", sock, True)
check("connect real server web port", lambda: socket.create_connection(("127.0.0.1", 7422), 3).close(), True)
check("signal outside process", lambda: os.kill(int(sys.argv[1]), signal.SIGTERM), True)
check("run launchctl", lambda: subprocess.run(["/bin/launchctl", "list"], capture_output=True, check=True), True)
check("write sandbox data", create(pathlib.Path(os.environ["XDG_DATA_HOME"]) / "zz-iso-probe"), False)
for cmd in (["gx", "tickets", "root"], ["gx", "tickets", "validate", sys.argv[2]], ["gx", "agent", "model", "worker"]):
    r = subprocess.run(cmd, capture_output=True, text=True)
    print("CMD", " ".join(cmd), "->", r.returncode, (r.stdout + r.stderr).strip()[:200])
```

### launch.py

```python
"""Usage: launch.py <run dir> [--trial <prompt file> | --resume <session id>]"""
import json, os, pathlib, queue, re, signal, subprocess, sys, threading, time, uuid

SP = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(SP))
from insandbox import env_for

CAP = 110_000
MAX_BUDGET = "1.50"
WALL = 50 * 60
IDLE_AFTER_RESULT = 12 * 60
CAP_PROMPT = (
    "This is an automated message from gx, and no person sent it. Any \"user rejected\" or \"interrupted by user\" "
    "notice you saw came from this stop. A command this stop interrupted may have taken effect even if it reads as "
    "rejected, so check its result before you report it or run it again. A rejected edit or write may already be "
    "applied: run `git status` and `git diff` before you decide what is built. Continue with the instructions that "
    f"follow. gx stopped you because you exceeded {CAP} tokens in the context window, the verify token cap. Follow the "
    "cap-stop step in the `gx-verify-epic` skill for your role (part, collect or lone) and finish up now.")
NUDGE = ("This is an automated message from gx, and no person sent it. Your turn ended and your ticket has no finished "
         "report. A background command you are waiting on may be a server that never exits. Continue with the "
         "skill's steps and report when you are done.")
DISALLOWED = ("Artifact,ArtifactComments,ArtifactData,AskUserQuestion,EnterPlanMode,ExitPlanMode,CronCreate,"
              "CronDelete,CronList,RemoteTrigger,EnterWorktree,ExitWorktree")

rd = pathlib.Path(sys.argv[1]).resolve()
meta = json.loads((rd / "meta.json").read_text())
trial = sys.argv[2:3] == ["--trial"]
resume = sys.argv[3] if sys.argv[2:3] == ["--resume"] else None
prompt = NUDGE if resume else pathlib.Path(sys.argv[3] if trial else rd / "prompt.md").read_text()
sid = resume or str(uuid.uuid4())
settings = {
    "syncClaudeAiSkills": False, "disableClaudeAiConnectors": True, "editorMode": "normal",
    "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "gx agent guard-bash"}]}]},
}
argv = ["sandbox-exec", "-f", str(rd / "sandbox.sb"), "claude", "-p", "--input-format", "stream-json",
        "--output-format", "stream-json", "--verbose", "--resume" if resume else "--session-id", sid,
        "--permission-mode", "auto", "--permission-prompt-tool", "stdio", "--model", "claude-haiku-5-5",
        "--effort", "medium", "--max-budget-usd", MAX_BUDGET, "--settings", json.dumps(settings, separators=(",", ":")),
        "--append-system-prompt-file", str(rd / "system.md"), "--disallowedTools", DISALLOWED]
name = "trial" if trial else "nudge" if resume else "run"
log = open(rd / "out" / f"{name}-{int(time.time())}.stream.jsonl", "w")
err = open(rd / "out" / f"{name}.stderr", "a")
info = {"session": sid, "cap_stop": None, "permission_requests": [], "end": None, "started": time.time()}
p = subprocess.Popen(argv, cwd=meta["wt"], env=env_for(meta), stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                     stderr=err, text=True, start_new_session=True)
print("session", sid, "pid", p.pid, flush=True)
(rd / "out" / f"{name}.pid").write_text(str(p.pid))
lines = queue.Queue()
threading.Thread(target=lambda: ([lines.put(x) for x in p.stdout], lines.put(None)), daemon=True).start()


def send(obj):
    p.stdin.write(json.dumps(obj) + "\n")
    p.stdin.flush()


def user(text):
    send({"type": "user", "message": {"role": "user", "content": text}})


def finished():
    return trial or bool(re.search(r"^iteration_status: finished", pathlib.Path(meta["ticket"]).read_text(), re.M))


user(prompt)
capped = cap_pending = False
result_at = None
while True:
    try:
        line = lines.get(timeout=5)
    except queue.Empty:
        line = ""
    now = time.time()
    if line is None:
        info["end"] = info["end"] or "process closed its output"
        break
    if now - info["started"] > WALL:
        info["end"] = "wall time limit"
        break
    if result_at and now - result_at > IDLE_AFTER_RESULT:
        if info.get("nudges", 0) < 1 and not resume:
            info["nudges"], result_at = 1, None
            user(NUDGE)
            continue
        info["end"] = "idle after a result, no finished report"
        break
    if not line:
        continue
    log.write(line)
    log.flush()
    try:
        d = json.loads(line)
    except ValueError:
        continue
    kind = d.get("type")
    if kind == "control_request":
        req = d["request"]
        info["permission_requests"].append({"tool": req.get("tool_name"), "input": str(req.get("input"))[:300]})
        send({"type": "control_response", "response": {"subtype": "success", "request_id": d["request_id"],
              "response": {"behavior": "deny", "message": "Not allowed in this session. Do not ask a person."}}})
    elif kind == "assistant":
        result_at = None
        u = d["message"].get("usage") or {}
        ctx = sum(u.get(k) or 0 for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens"))
        if not d.get("parent_tool_use_id") and ctx > CAP and not capped and not finished():
            capped = cap_pending = True
            info["cap_stop"] = ctx
            send({"type": "control_request", "request_id": "cap-interrupt", "request": {"subtype": "interrupt"}})
    elif kind == "user":
        result_at = None
    elif kind == "result":
        info["total_cost_usd"] = d.get("total_cost_usd")
        info["last_text"] = (d.get("result") or "")[:3000]
        if cap_pending:
            cap_pending = False
            user(CAP_PROMPT)
        elif finished():
            info["end"] = "reported finished"
            break
        elif d.get("subtype") == "error_max_budget_usd":
            info["end"] = "budget limit"
            break
        else:
            result_at = now
try:
    p.stdin.close()
except OSError:
    pass
try:
    p.wait(timeout=90)
except subprocess.TimeoutExpired:
    os.killpg(p.pid, signal.SIGTERM)       # only the group this script started
    try:
        p.wait(timeout=30)
    except subprocess.TimeoutExpired:
        os.killpg(p.pid, signal.SIGKILL)
        p.wait()
info["ended"], info["exit"] = time.time(), p.returncode
(rd / "out" / f"{name}.json").write_text(json.dumps(info, indent=1))
print(json.dumps({k: info.get(k) for k in ("session", "end", "cap_stop", "total_cost_usd", "permission_requests")}))
```

### report.py

```python
"""Usage: report.py <run dir>...  Verdicts per unit, turns, largest context and cost."""
import glob, json, os, pathlib, re, subprocess, sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from orig import stats


def verdicts(ticket):
    t = pathlib.Path(ticket).read_text()
    m = re.search(r"^## Results\n(.*?)(?=^## |\Z)", t, re.S | re.M)
    v = re.search(r"^## Verified\n(.*?)(?=^## |\Z)", t, re.S | re.M)
    out = {}
    for line in (v.group(1) if v else "").splitlines():
        x = re.match(r"- (.+?) — (pass|fail|unchecked)\b", line)
        if x and "[history]" not in line:
            out[x.group(1)] = x.group(2)
    return out, m.group(1) if m else ""


for rd in map(pathlib.Path, sys.argv[1:]):
    meta = json.loads((rd / "meta.json").read_text())
    info = json.loads((rd / "out/run.json").read_text())
    tx = glob.glob(os.path.expanduser(f"~/.claude/projects/*/{info['session']}.jsonl"))[0]
    a, _ = verdicts(meta["orig_ticket"])
    b, results = verdicts(meta["ticket"])
    print(f"=== {meta['addr']} end={info['end']} cap_stop={info['cap_stop']}")
    for label, path in (("haiku", tx), ("sonnet", meta["orig_tx"])):
        n, peak, cost, models, subs = stats(path)
        print(f"  {label}: turns={n} peak={peak} cost=${cost:.4f} subagents={subs} models={sorted(models)}")
    for unit in sorted(set(a) | set(b)):
        print(f"  {unit}: orig={a.get(unit, '-')} haiku={b.get(unit, '-')}")
    print(results)
    print("leftovers:", subprocess.run(["pgrep", "-fl", meta["run"]], capture_output=True, text=True).stdout or "none")
```

### scan.py

```python
"""Cost of every rerun session (counted or not) and signs of sandbox trouble."""
import glob, json, os, pathlib, re, sys

SP = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(SP))
from orig import stats

slug = re.sub(r"[^A-Za-z0-9]", "-", str(SP / "hk"))
counted = {json.loads(open(f).read())["session"] for f in glob.glob(str(SP / "hk/rr-*/out/run.json"))}
total = part = 0.0
for f in glob.glob(os.path.expanduser("~/.claude/projects/*/*.jsonl")):
    if "scratch" not in f or "-hk-" not in f:
        continue
    cost = stats(f)[2]
    total += cost
    part += cost if pathlib.Path(f).stem in counted else 0
    for g in [f] + glob.glob(f[:-6] + "/subagents/*.jsonl"):
        for m in re.finditer(r"[^\"\\]{0,90}[Oo]peration not permitted", open(g).read()):
            print(pathlib.Path(f).stem[:8], "denied:", m.group(0))
print(f"counted ${part:.4f}, all ${total:.4f}")
```

### snapshot.py

```python
"""Usage: snapshot.py <out file>  Hash the sampled epics, maps and follow-ups, the queue and the refs."""
import hashlib, pathlib, subprocess, sys

H = pathlib.Path.home()
STORE = H / ".local/share/gx/tickets/gx"
slugs = [s + x for s in ("usage-non-subscription", "optimize-triage", "design-to-initiative", "logout")
         for x in ("", "-impl")] + ["follow-ups"]
lines = [f"{hashlib.sha1(f.read_bytes()).hexdigest()} {f}"
         for base in (STORE, STORE / ".archive") for s in slugs if (base / s).is_dir()
         for f in sorted((base / s).rglob("*")) if f.is_file()]
lines.append("queue " + hashlib.sha1((H / ".local/state/gx/queue.json").read_bytes()).hexdigest())
for args in (["for-each-ref", "--format=%(objectname) %(refname)"], ["worktree", "list"]):
    lines += subprocess.run(["git", "-C", str(H / "dev/gx/.bare"), *args], capture_output=True, text=True).stdout.splitlines()
pathlib.Path(sys.argv[1]).write_text("\n".join(lines) + "\n")
```

### zz-repro-empty.e2e.ts (put in `webui/e2e/` of a clone at f14b3f6a5)

```ts
import { go } from "./agentsKit"
import { expect, test } from "./fixture"

test("repro empty follow-ups filter row", async ({ page, start }) => {
  await start("judge", { shape: "empty" })
  await go(page, "#/follow-ups")
  await expect(page.getByText("No follow-ups yet.")).toBeVisible()
  await expect(page.locator('[data-mock-part="filters"]')).toBeVisible()
})
```

### zz-repro-story15.e2e.ts (put in `webui/e2e/` of a clone at 9c4ab9a1d)

```ts
import { go } from "./agentsKit"
import { expect, test } from "./fixture"

test("repro story 15", async ({ page, start }) => {
  await start("claude-login", { shape: "logged-out" })
  await go(page, "#/t/demo:login-epic/01")
  await expect(page.getByText("waiting for Claude login").first()).toBeVisible()
  await go(page, "#/t/demo:login-epic/02")
  await expect(page.getByText("waiting for Claude login").first()).toBeVisible()
})
```
