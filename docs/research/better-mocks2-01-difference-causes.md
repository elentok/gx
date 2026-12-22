# Causes of the mock differences in `gx:model-select-impl`

Ticket: `gx:better-mocks2/01`. Read on 2026-12-22.

Marks: **confirmed** = seen in a ticket, log, chat, commit or code line. **inferred** = my reading of
that evidence. `$T` is the epic's `issues/` folder.

Counting rule, used for every difference number below:

- **fail line**: one `## Mock results` line with verdict `fail`.
- **mention**: one (fail line, property) pair.
- **difference**: one distinct (state, part, property, cause). Its other mentions are **repeats**.

## Short answers

- **Causes** (confirmed counts, inferred sorting): 771 result lines, 268 of them `fail`. These give
  442 mentions = 194 differences + 248 repeats. The largest causes are other sample data (73), real
  build errors (50), stale mock (16) and mock missing known behaviour (16).
- **Prevented by the charting decisions** (inferred): of the 194, up to 24 would not appear at all,
  36 could be repaired without asking, 73 depend on "same sample data" (the Destination, not one
  of the five decisions), and 61 are not covered. 24 + 36 + 73 + 61 = 194.
- **Shared causes**: 30 groups. The five largest hold 29 + 27 + 26 + 15 + 12 = 109 of 194.
- **Questions**: 52 = 48 from agents (all about mocks) + 4 "no commits" from gx.
- **Fork children and rounds**: many only re-recorded rows or waited for approval. Rounds 3, 4 and 5
  started because a web source change made old mock rows stale.
- **Zero-commit pauses**: 21-12 at 23:26, 23:52, 23:57 and 22-12 at 14:14 (local). The rule is in
  `ralphloop/finish.go:112-146`.
- **Settling**: no confirmed read before the page settled. y=481 was read with the built page at
  1280x900, while the mock state is 1280x800. y=481 and y=430 both mean "opened below the button";
  y=8 means "opened above". Which side it takes seems to depend on open order (inferred).

## Differences by cause

Confirmed: the counts come from the script. Inferred: which cause each rule assigns.

| Cause | Differences | Mentions | Repeats |
| --- | ---: | ---: | ---: |
| Other sample data | 73 | 195 | 122 |
| Real build error | 50 | 50 | 0 |
| Stale mock (main changed before the mock was saved) | 16 | 36 | 20 |
| Mock lacks or contradicts behaviour the spec or app already had | 16 | 70 | 54 |
| Wrong or order-dependent measurement | 9 | 25 | 16 |
| Mock capture or prototype artifact | 8 | 10 | 2 |
| Markup only (tag, nesting) | 7 | 19 | 12 |
| A decision written after the mock was saved | 4 | 8 | 4 |
| Part that another ticket builds | 4 | 16 | 12 |
| Unclear | 4 | 4 | 0 |
| Mock state is a different page than the one checked | 3 | 9 | 6 |
| **Total** | **194** | **442** | **248** |

- The same data has 177 distinct (state, part, property) keys. The 17 extra differences are keys
  that had more than one cause at different times.
- Dropping copied lines (same state, part, web tree, mock hash and note) leaves 226 of 268 fail lines.

Evidence for the main causes:

- **Sample data** (confirmed): the mock's picker rows are not fixture data. They are hard-coded demo
  data in `webui/src/shell/PrototypeModelPicker.tsx` at `44ea0319d` (`CLAUDE_ROWS` line 32,
  `CODEX_ROWS` 57, `TIER_MODEL` 63, `SESSION_MODEL` 67, `SESSION_EFFORT` 68).
- **Dimming** (confirmed): the app dims a row when `latest` is set (`modelPickerList.ts:41` at
  `44ea0319d`). The demo rows set it on fewer models than the fixtures do.
- **Stale** (confirmed): card radius changed in `ef3f6eac5` (09:01), the 760px card width cap went
  in `4e18efdba` (09:56) and `d9994aca8` (10:04). The mock was saved at 17:32.
- **Capture** (confirmed): the model button in several mock states carries `data-mock-ps-hover`, so
  the mock shows the hover look (`chip.py`). `06a1` built that hover colour as the resting colour
  (`c6675af4c`). `07a` removed it (`2d60e8629`).
- **Build** (confirmed): 26 of the 50 are one regression. `679936973` (ticket `40e15`) capped the
  picker at 360px. `40e35` (`207a71874`) fixed it. Another 15 are the session picker look in `09a1`.

The mock changed three times during the epic (confirmed by file hashes), so early and late rows were
compared with different mocks: `59da2c6a` (06a1 to 11a), `e7cdb225` (07a1, 08a, 11a1, 12a1),
`a6e03c7a` (verify rounds 1 and 2), `7ff0fa65` (rounds 3 to 5, current).

## Shared-cause groups

Each difference is in one group (the group of its first mention), so the sizes add up to 194
differences and 442 mentions.

| Group | Cause | Diffs | Mentions | Tickets |
| --- | --- | ---: | ---: | --- |
| Session fixture lacks the mock's models | data | 29 | 37 | 24 32 33 35 40e28 |
| Codex fixture lists other models | data | 27 | 120 | 36 37 38 40d 40e11 40e12 40e30 40e31 40e32 40e47 40e48 |
| 360px picker cap | build | 26 | 26 | 40e20 40e21 40e23 40e24 40e25 |
| Session picker look | build | 15 | 15 | 09a1 |
| Refused model row (spec story 15) | omits | 12 | 46 | 38 40e13 40e32 40e47 40e48 |
| New session picker placement | measure | 9 | 25 | 08a 08a1 23 |
| Default model name | data | 9 | 20 | 21 26 40e25 40e4 40e42 |
| Card radius | stale | 8 | 16 | 07a1 07a3 07a4 11a1 21 26 27 33 |
| Card width cap | stale | 8 | 20 | 09a1 09a3 11 11a 32 |
| Model button captured in hover | capture | 5 | 5 | 21 24 27 40e25 |
| Prototype's hand-written model list | data | 4 | 12 | 07a1 07a3 07a4 26 40e25 40e4 40e42 40e47 40e48 |
| 6px gap on a button with one child | markup | 4 | 6 | 07a3 07a4 21 26 27 |
| Tier rows with versions | decision | 4 | 8 | 08a 08a1 |
| Banner built by ticket 11 | other ticket | 4 | 16 | 09a1 09a3 11 11a |
| Draft picker look | build | 3 | 3 | 06a3 |
| Design draft checked against the chat draft mock | page | 3 | 9 | 07a1 07a3 07a4 |
| Codex refusal alert | omits | 3 | 21 | 12a1, Codex verify parts |
| Codex card div, form, p tags | markup | 3 | 13 | Codex verify parts |
| 2 each: chat draft Composer menu (build), mock list clipped (capture), default model and row count (data), rows 9px higher (unclear), tier-settings line (data), Codex card shadow (build) | mixed | 12 | 16 | 06a3 07a3 07a4 08a 08a1 26 31 40e28 40e11 40e12 |
| 1 each: phone filter focus (build), Design draft Default text (unclear), tier alias (build), wrong staged row in prototype (capture), phone focus ring (omits), filter 8px higher (unclear) | mixed | 6 | 8 | 06a1 07a1 11a1 32 33 40b |
| **Total** | | **194** | **442** | |

For one grouped review (inferred): one answer per group would cover all its rows and states.

## Mock questions

Confirmed: 52 `pause.question` events in `$T/*.jsonl`. 48 came from agents, all about mocks. 4 are
gx's zero-commit question. Also 21 `mock.approval` events, all from the web.

Each of the 48 is put in one class by its main cause (inferred).

| Class | Count | Questions (ticket #seq) |
| --- | ---: | --- |
| Several causes in one question | 9 | 06a3 #1, 07a4 #1, 08a #1 #3, 09a #1, 09a1 #1, 11a1 #1 #3, 40 #1 |
| Wrong measurement | 8 | 08a1 #1 #7 #10 #13 #16 #19 #22 #25 |
| Mock lacks known behaviour | 8 | 12a1 #1 #3 #6 #9, 40b #1 #3, 40e16 #1 #4 |
| Decision written after the mock | 4 | 08a1 #4 #28 #37 #40 |
| Sample data | 3 | 08a1 #31 #34 #43 |
| Build error | 3 | 06a1 #1 #3, 06a4 #1 |
| Capture | 1 | 07a4 #3 |
| Only "how do we proceed" | 12 | 07a1 #1 #3 #5, 07a3 #1 #3 #5 #7, 09a1 #3 #5, 40e #1, 40e48 #1 #3 |
| **Total** | **48** | |

Re-asks caused by how gx records answers (confirmed in question texts and chats):

- A reply typed in the chat does not count as an approval (`mock-approve-not-person`):
  `07a4`, `11a1`, `09a1` #3 and #5.
- A question without a `difference:` key applies nothing: `08a` #3, `12a1` #3, `40b` #3.
- One key per question: `08a1` needed 15 questions, and `12a1` one per state.
- `40e16` asked again for a difference already approved on `12a1`.

What the charting decisions change (inferred), for the 48:

- 12 "how do we proceed" questions should go if tickets finish with open differences written down.
- The other 36 approval questions move into the one review. Of these, 12 (known behaviour 8, later
  decision 4) could be repaired with proof and not asked at all.
- The remaining 24 (several 9, measurement 8, sample data 3, build 3, capture 1) would still reach
  the review, unless the fix for that cause removes them first.

## Charting decisions: what they would have prevented

All of this section is inferred. Numbers are differences (total 194).

| Result | Count | Parts |
| --- | ---: | --- |
| Would not appear | up to 24 | Prototype code: session look 15, draft look 3, Codex shadow 2 (= 20). Review at the end, all parts built: 4 |
| Repaired without asking, with proof | 36 | Stale 16, later decision 4, known behaviour 16 |
| Needs "same sample data" (Destination; see ticket 04) | 73 | Sample data |
| Not covered | 61 | Other build errors 30 (26 cap regression, 4 others), measurement 9, capture 8, markup 7, unclear 4, wrong page 3 |

- "Up to": taking the prototype's code helps only where the build copies it.
- Prototype code does **not** bring the sample data: the rows are constants inside the prototype.
- "Known behaviour" repairs need the agent to name the commit or spec line. Story 45, story 13,
  story 15 and the tier-settings line were already in the spec draft `fcde76f33` (16:56, before the
  mock). Tier rows with versions came in `ecaecdde5` (17:37, after the mock).
- The Scope decision covers chains, rounds and pauses, but it does not itself say how to remove them.

## Fork children

Confirmed: commit kinds from `tickets.py`. "Why" is from each ticket's iteration summary.
Conflict-resolution and investigate children are merge or gx work, not mock work.

| Child | Why it exists | What it needed |
| --- | --- | --- |
| 06a | `06` passed its context budget | code |
| 06a1 | mock check not run yet | code (look fixes) |
| 06a3 | Person refused approving the phone focus ring | code, then a re-check |
| 06a4 | Person chose a fork over "pass all" | code |
| 07a | mock check not run in `07` | fixture and product code |
| 07a1 | 4 parts failed | fixture and product code |
| 07a3 | parts still failed | fixture and product code |
| 07a4 | parts still failed | **no code**: approvals only |
| 08a | context overrun; e2e flows and mock check left | test code only |
| 08a1 | 11 fails needed approval | **no code**: 15 questions |
| 09a | mock check not run, no part hooks | code (hooks) |
| 09a1 | fixture had one model; look differences | code |
| 09a3 | banner and spacing left | code |
| 11a | mock check not run | two hooks (commit absorbed into a chat commit, `8b5800a8a`) |
| 11a1 | look differences | **no code**: approvals |
| 12a | mock check not run | code |
| 12a1 | fixture data, a row, focus ring | code and fixture |
| 40a | no test for stories 5, 52, 69 | test code |
| 40b | session mock not reachable | **no code**: rows re-recorded, approval |
| 40c, 40d | re-check for round 2 | **no code** |
| 40e | collect round 2 | test code only (`c107fa700`) |

No code commit, `06` to `12`: `06a2`, `06a5`, `07a2`, `07a5`, `08b`, `09a2`, `09a4`, `11a2`-`11a5`
(conflict or investigate), and `07a4`, `08a1`, `11a1` (mock approvals).

## Verify rounds

| Round | Parts | Mock lines on parts | Why it started | Needed |
| --- | --- | ---: | --- | --- |
| 1 | 21-39, collect 40 | 95 | first check | led to 40a (tests), 40b (mock) |
| 2 | 40c, 40d (collect 40e) | 7 | story gaps and the 40b mock | no code in parts; test commit in 40e |
| 3 | 40e1-40e13 (collect 40e14) | 95 | `c107fa700`, a test-only commit, changed the `webui/src` tree, so rows were stale or missing | re-check only, but it found 4 bugs: `40e15`-`40e18` (code) |
| 4 | 40e20-40e32 (collect 40e33) | 95 | `40e15`-`40e18` changed web code, so all 13 rows were stale | found the 360px regression: `40e35`-`40e38` (code, tests) |
| 5 | 40e40-40e46 (collect 40e47) | 53 on parts + 83 on 40e47 | `40e35`-`40e38` changed web code | **no code**; `40e48` waited for approvals, then cancelled |

- Counting rule for "Mock lines": every `pass` or `fail` line on those ticket files, copies
  included (`rounds.py`). Rounds give 95 + 7 + 95 + 95 + 136 = 428 lines. Other tickets hold 343.
  428 + 343 = 771.
- Why rows go stale (confirmed, `tickets/mockresults/record.go`): a result counts only while both
  the `webui/src` tree id and the mock file hash match. Even a test file under `webui/src` changes it.
- The verify cap stopped `40e14`, `40e21`, `40e33` and `40e47` (`run-log.jsonl`,
  `verify-cap-stopped`). `40e19`, `40e39` and `40e48` continued them.

## The "no commits" pauses

Confirmed (`run-log.jsonl`, ticket logs, agent chats). Times are local (+02:00).

| Ticket | Paused | Before it | End |
| --- | --- | --- | --- |
| 11a2 | 21-12 23:26:14 | conflict ticket with nothing left to pick; agent ended without a report. Not mock related | cancelled |
| 11a1 | 21-12 23:52:00 | chat answer could not be recorded; `set --iteration-status finished --commitless true` refused for unapproved differences | manual merge |
| 07a4 | 21-12 23:57:55 | chat "Yes" refused by `mock-approve`; agent ended the turn waiting | manual merge |
| 40e48 | 22-12 14:14:30 | finish blocked at 13:51 ("unsettled Mock rows"); Person chose leave-open; agent stopped | cancelled |

- All four had a `stall-nudged` event 8 to 30 seconds earlier.
- The rule: `ralphloop/finish.go` `settleFinish`. With 0 commits ahead it tries
  `adoptCommitlessFinish` (line 112, defined at 332). That needs `commitless: true` **and** a
  `finished` report. Otherwise line 146 calls `pauseAsking(events.ZeroCommit, …)`.
- Why an approval-only ticket lands there (inferred from the chats): the finish guard
  (`cmd/tickets/tickets_finish_guard.go:79`, `mockresults.Unsettled`) refuses `finished` while a
  difference is unapproved. So the agent has no report to give, and it has no commit.
- `skills/gx-implement/SKILL.md` asks for `--commitless true` when a ticket needs no commit (near
  lines 247 and 614). Its mock-approval text does not mention it (searched `approv`, `commitless`).
- No web button closes a leave-open ticket: `gx:follow-ups/2323`.

## Measuring before the page settles

What `0c1064341` does (confirmed, `mockcapture/look.js:123-146`): `look` waits for fonts, running
finite animations and two frames, on both the built page and the mock. It does not wait for data,
it does not open the picker, and it sets the viewport for the **mock** page only.

| Reading | Built page | Box | Cause |
| --- | --- | --- | --- |
| y=481 (`08a`, `08a1`) | 1280x**900** | 298x410 | opened below, at the wrong viewport (confirmed size; the mock state is 1280x800) |
| y=8/9 (mock fix chat, `40e2` "seen once") | 1280x800 | 298x372 | opened with the list ready, flips above (inferred) |
| y=430/431 (`23`, `40e2`, `40e21`) | 1280x800 | 298x360 | opened below before the list arrived, then limited to the space there (inferred; `40e15` saw that the first open differed) |

- So the number in the 8 `08a1` box-y questions came from a 900px viewport (confirmed). The dialog
  is centred, so 100px more height moves it down 50px: 431 + 50 = 481 (inferred). At 800px the same
  difference may still have shown, as y=431 against 9. The mock-fix chat got y=8 at 800px, on an
  open that landed above.
- The earlier idea that 481 was read during the dialog animation is not supported.
- I found **no** confirmed read before the page settled after `0c1064341`. I did not run a probe, so
  I cannot rule it out.
- Still open in the tool: `look` does not check the built page's viewport against
  `data-mock-height`. `MOCK-CHECK.md` asks the agent to set it. Runs at 1280x900 also happened in
  `07a3`, `12a1`, `24` and `36` (`viewport.py`).
- Order still matters. Since `40e35`, the New session picker off phone has a 362px cap
  (`DraftModelPicker.tsx:120`).

## Corrections to the map

- "The mock was saved from fixture `fork-source`": the pages were, but the picker rows were constants
  in the prototype. No fixture could match them without being edited to copy them.
- A chat note says `41f` removed the height cap and so moved the New session picker to y=430.
  `b2135545a` changed the session picker host. New session uses `DraftModelPicker`
  (`NewSessionForm.tsx:325`).
- The collect ticket called `session-confirm-desktop` box-x (414 vs 310) sample data. It is
  (968 - 760) / 2 = 104px, the removed width cap (inferred).

## Unknowns

- The cause of 4 differences: rows 9px higher on `26`, a filter 8px higher on `32`, and the Default
  text and Fewer models row on `07a1`.
- Whether y=8 against y=431 is fully explained by open order. No probe was run.
- Whether the gx binary used by `08a` already had `0c1064341`. It does not change the viewport finding.
- The cause sorting is rule-based and by hand. Some rows could be argued into another class, mostly
  between "sample data" and "build".

## Probe commands

```bash
REPO=<a gx checkout that has the model-select-impl branch>
T=~/.local/share/gx/tickets/gx/model-select-impl/issues
CHATS=~/.claude/projects
SCRATCH=<a scratch folder holding the scripts below>
cd "$SCRATCH"
python3 -I classify.py "$T" --table          # causes, groups, every difference
python3 -I tickets.py "$T" "$REPO"           # commits per fork child
python3 -I rounds.py "$T"                    # mock lines per verify round
python3 -I viewport.py "$CHATS"              # built-page size before each `gx mock look`
python3 -I outputs.py "$CHATS" 07a3 08a 08a1 23 36 38   # picker box readings per run
python3 -I chip.py <mock.html>               # hover state on model buttons
rg -c '"pause.question"' "$T"                # questions per ticket
rg '"verify-cap-stopped"|"stall-nudged"|no commits merged' "$T/run-log.jsonl"
git -C "$REPO" show 44ea0319d:webui/src/shell/PrototypeModelPicker.tsx | sed -n 25,70p
```

`classify.py`:

```python
"""Sort every mock difference in an epic's "## Mock results" fail lines into a cause.

Usage: python3 -I classify.py <tickets root>/model-select-impl/issues [--table]

Counting rule:
  fail line   one "## Mock results" line with verdict fail.
  mention     one (fail line, property) pair. A line that names 3 properties gives 3 mentions.
  difference  one distinct (state, part, property, cause). Its other mentions are repeats.
"""
import collections
import glob
import os
import re
import sys

CAUSES = {
    "stale": "Stale mock: main changed before the mock was saved",
    "data": "Other sample data",
    "omits": "Mock lacks or contradicts behaviour the spec or app already had",
    "page": "Mock state is a different page than the one checked",
    "capture": "Mock capture or prototype artifact",
    "decision": "A decision written after the mock was saved",
    "measure": "Wrong or order-dependent measurement",
    "build": "Real build error",
    "other-ticket": "Part that another ticket builds",
    "markup": "Markup only, nothing to see",
    "unclear": "Unclear",
}


def read_lines(root):
    for path in sorted(glob.glob(os.path.join(root, "*.md"))):
        ticket = os.path.basename(path).split("-")[0]
        inside = False
        for line in open(path, encoding="utf-8"):
            line = line.rstrip("\n")
            if line.startswith("## "):
                inside = line.strip() == "## Mock results"
                continue
            if not inside or not line.startswith("- /"):
                continue
            f = [x.strip() for x in line[2:].split(" | ", 7)]
            if len(f) >= 7:
                yield dict(ticket=ticket, state=f[1], part=f[3], verdict=f[4], web=f[5],
                           mock=f[6], note=f[7] if len(f) > 7 else "")


def fragments(part, note):
    """One fragment per difference; a piece that does not name a part continues the one before."""
    out = []
    for piece in note.split(";"):
        piece = piece.strip()
        if not piece:
            continue
        if re.match(r"(%s)\b" % re.escape(part), piece) or not out:
            out.append(piece)
        elif piece.startswith("top-right"):
            out.append(part + " menu " + piece)
        else:
            out[-1] += "; " + piece
    return out


def prop(part, frag):
    body = frag[len(part):].lstrip(" :") if frag.startswith(part) else frag
    low = body.lower()
    head = re.split(r":|\bmock\b|\bvs\b|\(", low)[0]
    rules = [
        (r"menu|more-actions|second button", "menu button"),
        (r"focus[- ]ring|box-shadow mock|box-shadow focus ring", "focus ring"),
        (r"^picker differences", None),
        (r"alert-below-panel|p\[1\] element", "refusal alert"),
        (r"(div|form)\[1\][- ]element|card-element-tag", "element tag"),
        (r"picked-row|button\[2\][- ]element", "picked row"),
        (r"^box-shadow", "card shadow"),
        (r"^tier-note", "tier-settings line"),
        (r"^no size or style difference", "position y"),
        (r"box-x", "position x"),
        (r"box-y|^dialog", "position y"),
        (r"radius", "radius"),
        (r"gap", "gap"),
        (r"margin", "margin"),
        (r"inset", "inset"),
        (r"background", "background"),
        (r"dimming|color", "text colour"),
        (r"default dim text|visibility", "row visibility"),
        (r"child-count", "child count"),
        (r"element|presence|missing", "element missing"),
        (r"current-row|staged[- ]row|selected row|row mock|row style", "selected row look"),
        (r"row order", "row set"),
        (r"height|width|box|size", "size"),
        (r"text|labels|value|count", "text"),
    ]
    if "box-shadow" in low and ("focus" in low or "0px 0px 0px 2px inset" in low):
        return "focus ring"
    for pattern, name in rules:
        if re.search(pattern, head):
            return name
    for pattern, name in rules:
        if re.search(pattern, low):
            return name
    return "UNMATCHED"


def cause(r, p):
    """(cause, one-group key) for one mention."""
    state, part, t = r["state"], r["part"], r["ticket"]
    card = part in ("composer", "session-header")
    codex = state.startswith("codex")

    # Card look: radius and width changed on main before the mock was saved.
    if p == "radius":
        return "stale", "card radius 16/15 to 12 (ef3f6eac5)"
    if card and p == "size" and t in ("09a1", "09a3", "11", "11a"):
        return "stale", "card width cap removed (4e18efdba, d9994aca8)"
    if state == "session-confirm-desktop" and p == "position x":
        return "stale", "card width cap removed (4e18efdba, d9994aca8)"

    if card and p == "menu button":
        if state == "draft-more-models-desktop":
            return "page", "Design draft checked against the chat draft mock"
        return "build", "chat draft had no Composer menu"
    if p == "margin":
        return "page", "Design draft checked against the chat draft mock"
    if p in ("background", "gap") and state.startswith("draft"):
        if p == "gap":
            return "markup", "6px gap on a button with one child"
        return "capture", "model button captured in hover"
    if t == "24" and p == "background":
        return "capture", "model button captured in hover"

    if p == "focus ring":
        if state == "draft-phone":
            return "build", "draft filter not focused on phone"
        return "omits", "phone focus ring against story 45"
    if p == "refusal alert":
        if codex:
            return "omits", "Codex refusal alert"
        return "data", "tier-settings line shows for this fixture"
    # 40e13 ran on the aligned fork-source fixture: only the picked row differs, and it moves
    # every part by 18px. So the geometry of the refused state comes from that one row.
    if "refused" in state and (p in ("picked row", "position y", "size") or t == "40e13"):
        return "omits", "refused model row (story 15)"
    if p == "element tag":
        return "markup", "Codex card div, form and p tags"
    if p == "card shadow":
        return "build", "Codex card had no shadow"
    if p == "tier-settings line":
        return "data", "tier-settings line shows for this fixture"

    if codex:
        return "data", "Codex fixture lists other models"

    if state.startswith("new-session"):
        if t in ("08a", "08a1"):
            if p == "position y" or (p == "size" and part == "model-picker"):
                return "measure", "New session picker placement (viewport height, open order)"
            if p == "text" and part.startswith("tier-row"):
                return "decision", "tier rows with versions"
            return "data", "default model and row count"
        if t == "23":
            return "measure", "New session picker placement (viewport height, open order)"
        if t in ("40e21", "40e23"):
            return "build", "360px picker cap (40e15)"

    if state.startswith("draft"):
        if t in ("40e20", "40e24"):
            return "build", "360px picker cap (40e15)"
        if t == "40e25" and part != "session-header" and p in ("position y", "size", "row visibility"):
            return "build", "360px picker cap (40e15)"
        if t == "40e25" and p == "background":
            return "capture", "model row captured in hover"
        if t in ("07a3", "07a4"):
            if p == "text colour":
                return "data", "prototype's hand-written model list"
            if part in ("model-picker", "effort"):
                return "capture", "mock list clipped to the capture height"
        if p == "text colour":
            return "data", "prototype's hand-written model list"
        if t == "07a1":
            if p == "row visibility":
                return "unclear", "07a1 Default text and Fewer models row"
            if part == "session-header" and p == "text":
                return "build", "tier alias not resolved in Design draft"
            return "data", "prototype's hand-written model list"
        if t == "26" and p == "position y":
            return "unclear", "26 rows 9px higher"
        if t in ("06a3", "06a4"):
            return "build", "draft picker look"
        if t in ("21", "26", "40e4", "40e25", "40e42", "40e47", "40e48"):
            return "data", "default model name"

    # Session states.
    if t == "09a1":
        if part == "latest-model" or (part == "model-picker" and p == "size"):
            return "other-ticket", "banner built by ticket 11"
        return "build", "session picker look"
    if t in ("09a3", "11", "11a"):
        return "other-ticket", "banner built by ticket 11"
    if t == "11a1" and part == "model-picker":
        return "capture", "prototype highlights the wrong staged row"
    if t == "32" and p == "position y":
        return "unclear", "32 filter 8px higher"
    if t in ("24", "33", "40e28", "32", "35"):
        return "data", "session fixture without the mock's models"
    return "unclear", "no rule"


def main():
    lines = list(read_lines(sys.argv[1]))
    fails = [r for r in lines if r["verdict"] == "fail"]
    mentions = []
    for r in fails:
        seen = {}
        for frag in fragments(r["part"], r["note"]):
            p = prop(r["part"], frag)
            if r["ticket"] == "11a1" and r["part"] == "model-picker":
                p = "selected row look"  # its three clauses describe one row highlight
            if p == "refusal alert" and not r["state"].startswith("codex"):
                p = "tier-settings line"  # a p element in the session picker
            if p is None:
                continue
            seen.setdefault(p, frag)
        for p, frag in seen.items():
            c, group = cause(r, p)
            mentions.append((r["state"], r["part"], p, c, group, r["ticket"], frag))

    diffs = collections.OrderedDict()
    for m in mentions:
        diffs.setdefault(m[:4], []).append(m)

    print("result lines", len(lines), "pass", len(lines) - len(fails), "fail", len(fails))
    print("fail lines after dropping copies (same state, part, web tree, mock hash, note):",
          len({(r["state"], r["part"], r["web"], r["mock"], r["note"]) for r in fails}))
    print("mentions", len(mentions), "differences", len(diffs), "repeats", len(mentions) - len(diffs))
    print("unique (state, part, property):", len({d[:3] for d in diffs}))
    print()
    print("| cause | differences | mentions | repeats |")
    by_d = collections.Counter(d[3] for d in diffs)
    by_m = collections.Counter(m[3] for m in mentions)
    for key, label in CAUSES.items():
        print(f"| {label} | {by_d[key]} | {by_m[key]} | {by_m[key] - by_d[key]} |")
    print(f"| total | {sum(by_d.values())} | {sum(by_m.values())} | {sum(by_m.values()) - sum(by_d.values())} |")
    print()
    print("| shared cause (one group) | cause | differences | mentions | states | tickets |")
    # A difference belongs to the group of its first mention, so group sizes add up to the total.
    groups = collections.OrderedDict()
    for ms in diffs.values():
        groups.setdefault((ms[0][4], ms[0][3]), []).extend(ms)
    for (group, c), ms in sorted(groups.items(), key=lambda kv: -len({m[:4] for m in kv[1]})):
        print("|", group, "|", c, "|", len({m[:4] for m in ms}), "|", len(ms), "|",
              len({m[0] for m in ms}), "|", " ".join(sorted({m[5] for m in ms})), "|")
    print("groups", len(groups), "differences", sum(len({m[:4] for m in ms}) for ms in groups.values()),
          "mentions", sum(len(ms) for ms in groups.values()))
    if "--table" in sys.argv:
        print()
        for d, ms in diffs.items():
            print(" | ".join(d), "|", ",".join(m[5] for m in ms), "|", ms[0][6][:110])


main()
```

`tickets.py`:

```python
"""One row per ticket of the epic's chains: status, commits, commit kinds and recorded mock lines.

Usage: python3 -I tickets.py <tickets root>/model-select-impl/issues <gx checkout>
"""
import glob
import os
import re
import subprocess
import sys

issues, repo = sys.argv[1], sys.argv[2]
log = subprocess.run(
    ["git", "-C", repo, "log", "--all", "--no-merges",
     "--format=%x01%h%x02%(trailers:key=Ralph-Loop-Ticket,valueonly,separator=%x2C)", "--name-only"],
    capture_output=True, text=True, check=True).stdout
commits = {}
for block in log.split("\x01")[1:]:
    head, _, names = block.partition("\n")
    sha, _, ticket = head.partition("\x02")
    files = [n for n in names.split("\n") if n]
    ticket = ticket.strip().rsplit("/", 1)[-1]
    if ticket and "model-select-impl/" in head:
        commits.setdefault(ticket, {})[tuple(files)] = sha


def kind(path):
    if re.search(r"\.(test|testutil)\.tsx?$|\.e2e\.ts$|_test\.go$|CATALOG\.md$", path):
        return "test"
    if path.startswith("testutil/"):
        return "fixture"
    if path.startswith("docs/"):
        return "docs"
    return "product"


for path in sorted(glob.glob(os.path.join(issues, "*.md"))):
    name = os.path.basename(path)[:-3]
    ticket = name.split("-")[0]
    if not re.match(r"(06|07|08|09|11|12|40)([a-z]|$)", ticket):
        continue
    text = open(path, encoding="utf-8").read()
    status = re.search(r"^status: (\S+)", text, re.M).group(1)
    kinds = sorted({kind(f) for files in commits.get(ticket, {}) for f in files})
    results = re.findall(r"^- /.*? \| (?:[^|]*\| ){3}(pass|fail) \|", text, re.M)
    print(ticket, status, "commits=%d" % len(commits.get(ticket, {})), ",".join(kinds) or "-",
          "pass=%d fail=%d" % (results.count("pass"), results.count("fail")), name[len(ticket) + 1:])
```

`rounds.py`:

```python
"""Count the "## Mock results" lines on the tickets of each verify round.

Usage: python3 -I rounds.py <tickets root>/model-select-impl/issues

Counting rule: every mock line in the ticket file counts once, copies included. A ticket
belongs to the round named below. Collect tickets are listed apart because they copy lines.
"""
import glob
import os
import re
import sys

ROUNDS = {
    "round 1 parts (21-39)": [str(n) for n in range(21, 40)],
    "round 1 collect (40)": ["40"],
    "round 2 (40c, 40d)": ["40c", "40d"],
    "round 2 collect (40e)": ["40e"],
    "round 3 parts (40e1-40e13)": ["40e%d" % n for n in range(1, 14)],
    "round 3 collect (40e14)": ["40e14"],
    "round 4 parts (40e20-40e32)": ["40e%d" % n for n in range(20, 33)],
    "round 4 collect (40e33)": ["40e33"],
    "round 5 parts (40e40-40e46)": ["40e%d" % n for n in range(40, 47)],
    "round 5 collect (40e47)": ["40e47"],
}

counts = {}
for path in glob.glob(os.path.join(sys.argv[1], "*.md")):
    text = open(path, encoding="utf-8").read()
    ticket = os.path.basename(path).split("-")[0]
    verdicts = re.findall(r"^- /.*? \| (?:[^|]*\| ){3}(pass|fail) \|", text, re.M)
    counts[ticket] = (verdicts.count("pass"), verdicts.count("fail"))

total_p = total_f = 0
for label, tickets in ROUNDS.items():
    p = sum(counts.get(t, (0, 0))[0] for t in tickets)
    f = sum(counts.get(t, (0, 0))[1] for t in tickets)
    total_p += p
    total_f += f
    print(f"{label}: tickets={sum(t in counts for t in tickets)} pass={p} fail={f} lines={p + f}")
listed = {t for tickets in ROUNDS.values() for t in tickets}
op = sum(v[0] for t, v in counts.items() if t not in listed)
of = sum(v[1] for t, v in counts.items() if t not in listed)
print(f"other tickets: pass={op} fail={of} lines={op + of}")
print(f"all: pass={total_p + op} fail={total_f + of} lines={total_p + total_f + op + of}")
```

`viewport.py`:

```python
"""Which built-page viewport was last set before each `gx mock look` run in the epic's chats.

Usage: python3 -I viewport.py ~/.claude/projects

Reads only the Bash tool calls of the `...model-select-impl-item-*` transcripts and their subagents.
"""
import collections
import glob
import json
import os
import re
import sys

SIZE = re.compile(r"\bresize (\d{3,4}) (\d{3,4})|setViewportSize\(\{\s*width:\s*(\d+),\s*height:\s*(\d+)")
STATE = re.compile(r"--state[= ]([a-z][a-z0-9-]+)")

seen = collections.Counter()
for folder in sorted(glob.glob(os.path.join(sys.argv[1], "*model-select-impl-item-*"))):
    ticket = folder.rsplit("item-", 1)[1]
    for path in glob.glob(os.path.join(folder, "**", "*.jsonl"), recursive=True):
        size = "never set"
        for line in open(path, encoding="utf-8", errors="replace"):
            try:
                entry = json.loads(line)
            except ValueError:
                continue
            content = (entry.get("message") or {}).get("content")
            if entry.get("type") != "assistant" or not isinstance(content, list):
                continue
            for block in content:
                if block.get("type") != "tool_use" or block.get("name") != "Bash":
                    continue
                command = block["input"].get("command", "")
                events = [(m.start(), "size", m) for m in SIZE.finditer(command)]
                events += [(m.start(), "look", m) for m in re.finditer(r"mock look (?!--help)[^\n;|&]*", command)]
                for _, what, m in sorted(events, key=lambda e: e[0]):
                    if what == "size":
                        g = [x for x in m.groups() if x]
                        size = g[0] + "x" + g[1]
                    else:
                        for state in STATE.findall(m.group(0)):
                            seen[(ticket, state, size)] += 1

for (ticket, state, size), n in sorted(seen.items()):
    width, _, height = size.partition("x")
    want = {"390": "844", "1280": "800"}.get(width)
    flag = "" if height == want else "  <- not the mock's height" if want else "  <- unknown"
    print(f"{ticket:7} {state:34} {size:10} x{n}{flag}")
```

`outputs.py`:

```python
"""Print, per `gx mock look` run of one ticket, the viewport and the model-picker box rows it returned.

Usage: python3 -I outputs.py ~/.claude/projects <ticket> [<ticket> ...]
"""
import glob
import json
import os
import re
import sys

SIZE = re.compile(r"\bresize (\d{3,4}) (\d{3,4})|setViewportSize\(\{\s*width:\s*(\d+),\s*height:\s*(\d+)")

for ticket in sys.argv[2:]:
    pattern = os.path.join(sys.argv[1], "*model-select-impl-item-" + ticket, "**", "*.jsonl")
    for path in glob.glob(pattern, recursive=True):
        size, looks = "never set", {}
        for line in open(path, encoding="utf-8", errors="replace"):
            try:
                entry = json.loads(line)
            except ValueError:
                continue
            content = (entry.get("message") or {}).get("content")
            if not isinstance(content, list):
                continue
            for block in content:
                if block.get("type") == "tool_use" and block.get("name") == "Bash":
                    command = block["input"].get("command", "")
                    for m in SIZE.finditer(command):
                        g = [x for x in m.groups() if x]
                        size = g[0] + "x" + g[1]
                    if re.search(r"mock look (?!--help)", command):
                        looks[block["id"]] = (size, entry.get("timestamp", "")[11:19])
                elif block.get("type") == "tool_result" and block.get("tool_use_id") in looks:
                    text = json.dumps(block.get("content"))
                    rows = re.findall(r"model-picker(?:\\t|\s+)(box|box-y)(?:\\t|\s+)([0-9a-z. ]+?)(?:\\t|\s{2,})([0-9a-z. ]+?)(?:\\t|\s{2,})(\w+)", text)
                    vp, when = looks[block["tool_use_id"]]
                    print(ticket, when, vp, rows[:2])
```

`chip.py`:

```python
"""List the header model buttons of each mock state, with their captured pseudo states.

Usage: python3 -I chip.py <mock.html> [<mock.html> ...]
"""
import html.parser
import sys


class States(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.frames = []  # (mock-state, srcdoc)
        self.state = ""

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if "data-mock-state" in a:
            self.state = a["data-mock-state"]
        if tag == "iframe" and a.get("srcdoc"):
            self.frames.append((a.get("data-mock-state") or self.state, a["srcdoc"]))


class Buttons(html.parser.HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.open = None
        self.found = []

    def handle_starttag(self, tag, attrs):
        if tag == "button":
            self.open = [dict(attrs), ""]

    def handle_data(self, data):
        if self.open:
            self.open[1] += data

    def handle_endtag(self, tag):
        if tag == "button" and self.open:
            attrs, text = self.open
            text = " ".join(text.split())
            if text.startswith(("Opus", "Fable", "Claude")) and len(text) < 30:
                pseudo = sorted(k for k in attrs if k.startswith("data-mock-ps-"))
                self.found.append((text, pseudo, "aria-expanded=" + str(attrs.get("aria-expanded"))))
            self.open = None


for path in sys.argv[1:]:
    states = States()
    states.feed(open(path, encoding="utf-8").read())
    print(path, "frames", len(states.frames))
    for name, doc in states.frames:
        buttons = Buttons()
        buttons.feed(doc)
        for found in buttons.found:
            print("  ", name, found)
```
