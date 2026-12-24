# Where extra stories come from (gx:simple-design/01)

Researched 2026-12-24 on four archived designs: `bionic-reading`, `sidebar-project-name`, `logout` and `queue-prompt` (202 user stories). All four maps and specs were found.

## Answer

- **Most stories are not extras.** 23 of 202 (11%) are extras nobody asked for. 16 of those 23 are in `logout`. In the other three designs it is 7 of 142 (5%).
- **Core and must-keep are the biggest group:** 96 of 202 (48%).
- **Rare cases and regression lines are the bigger share of the rest:** 37 harmless rare cases (18%) and 46 "keeps working as today" lines (23%).
- **Ticket answers add the most removable stories.** Removable here means extra or harmless rare: 60 in total. 50 come from ticket answers, 6 from the first draft, 3 from charting, 1 from review and none from the request.
- **The first draft adds length, not features.** It added 24 stories: 13 regression lines, 6 rare cases, 4 core, 1 must-keep and no extra.
- **Review added one story** (`queue-prompt` 54). It did add implementation text: see [Spec growth](#spec-growth).

### Where a rule would remove the most

1. **Ticket grilling rounds (including mock and spec rounds): 50 of the 60 removable stories** (21 extras, 29 rare cases). The rule: an edge case or an extra goes to the left-out list by default, and is not asked as something to build. This matches what charting already decided for the map.
2. **The spec writer: 46 regression lines (23% of all stories).** The rule: no user story for behaviour that does not change; it goes in Verification. The draft itself introduced 13 of them, ticket answers 26, charting 6 and the request 1, but the writer writes every story line, so one rule there reaches all 46. These lines mostly add no build work, so this cuts length more than code (judgement).

The charting note names the User Stories template ("A LONG, numbered list") as a known cause. These four designs support that for **length**, not for **new features**. Stories are traced by the first appearance of the behaviour, so this count cannot see the writer splitting one decision into several lines. That splitting is real: see [Core stories that repeat each other](#core-stories-that-repeat-each-other).

## Method

Each story got exactly one step and one kind. A script checked that both add up to the spec's story count (see [Probe commands](#probe-commands)).

**Step** is where the behaviour first appears:

- **request**: the map's `## Initial prompt`. For `sidebar-project-name` this is the promoted chat, which holds settled decisions.
- **charting**: the map's charting decisions and Destination, including the ones labelled "by default".
- **ticket**: a ticket Resolution (grilling, spec round, mock or research ticket).
- **draft**: the first spec commit, when no earlier text states it. A code fact in the map's Notes does not count as a decision.
- **review**: added after the first draft because of a review finding.

Stories 52 and 53 of `queue-prompt` were added after the first draft by ticket 08, so they count as **ticket**.

**Kind** is judged against the request plus what the feature needs to work:

- **core**: the request, or the feature fails or is unclear without it.
- **extra**: the feature works without it and the request did not ask. A Person picking it in a later answer does not make it core. One exception: the shared strip (`logout` 57) was the Person's own unprompted note at charting, so it is core.
- **rare**: a harmless rare case or special state.
- **today**: states that something stays as it is. This wins over must-keep when the behaviour already exists (for example keyboard focus from a shared component).
- **must**: new work needed against data loss, or for security or accessibility.

**What is judgement:** every kind, and the step wherever a story joins several facts. The story counts, the spec commits, the word counts and the sums are facts. The closest calls are listed in [Closest calls](#closest-calls).

## Sources

- `gx tickets show gx:<design>` and `gx tickets show gx:<design> --section Resolution`.
- `docs/specs/<design>.md` and these commits (first draft, then the last commit of the design step):

| Design | First draft | End of design |
| --- | --- | --- |
| bionic-reading | `68c8e6f14` | `f8afbbc87` |
| sidebar-project-name | `796ee556a` | `9f493d8fb` |
| logout | `835efecc0` | `aae9b250d` |
| queue-prompt | `b3d4e59a9` | `567da65a0` |

Later implementation commits changed some story text (for example `sidebar-project-name` 19 and 20). Stories are counted at their origin.

## Results per design

### bionic-reading (42 stories)

| Step | core | extra | rare | today | must | total |
| --- | --- | --- | --- | --- | --- | --- |
| request | 5 | 0 | 0 | 0 | 0 | 5 |
| charting | 11 | 0 | 0 | 2 | 0 | 13 |
| ticket | 7 | 2 | 3 | 5 | 1 | 18 |
| draft | 3 | 0 | 2 | 1 | 0 | 6 |
| review | 0 | 0 | 0 | 0 | 0 | 0 |
| **total** | **26** | **2** | **5** | **8** | **1** | **42** |

- **core:** 12 "agent replies ... show the start of each word in bold"; 21 "the body of each question"; 32 "about 40% of its letters bold".
- **extra** (only two): 20 "a file path that gx found ... to stay plain"; 35 "words that contain a digit ... to stay plain".
- **rare:** 6 "gx open in two tabs"; 8 "browser blocks site storage"; 37 "Hebrew combining marks ... stay attached".
- **today:** 16 "tool-call lines and command output to stay plain"; 30 "tickets, epics, the map and the file viewer to stay unchanged"; 11 "Escape to close the menu as it does today".
- **must** (only one): 40 "who uses a screen reader".

Story 20 is the costly extra: it needed changes in two renderers and drew three review findings (judgement).

### sidebar-project-name (46 stories)

| Step | core | extra | rare | today | must | total |
| --- | --- | --- | --- | --- | --- | --- |
| request | 4 | 0 | 0 | 1 | 0 | 5 |
| charting | 0 | 1 | 0 | 0 | 0 | 1 |
| ticket | 17 | 0 | 5 | 3 | 0 | 25 |
| draft | 1 | 0 | 2 | 12 | 0 | 15 |
| review | 0 | 0 | 0 | 0 | 0 | 0 |
| **total** | **22** | **1** | **7** | **16** | **0** | **46** |

- **core:** 1 "each epic row in the sidebar to show its project"; 33 "epic and Design rows of the active workspace to show their project"; 15 "every two-line row to be 46px high".
- **extra** (only one): 42 "typing a project name to find that project's epics and Designs".
- **rare:** 9 "a very long project name cut off ... and a tooltip"; 24 "judge rows ... keep status and project on line 2 in every sort other than By project"; 37 "a row with no project to stay 60px high".
- **today:** 14 "holding Alt ... still works the way it does today"; 29 "select mode ... bulk actions work as today"; 45 "the command palette to stay as it is".
- **must:** none.

### logout (60 stories)

| Step | core | extra | rare | today | must | total |
| --- | --- | --- | --- | --- | --- | --- |
| request | 3 | 0 | 0 | 0 | 0 | 3 |
| charting | 7 | 1 | 1 | 1 | 0 | 10 |
| ticket | 8 | 15 | 12 | 7 | 5 | 47 |
| draft | 0 | 0 | 0 | 0 | 0 | 0 |
| review | 0 | 0 | 0 | 0 | 0 | 0 |
| **total** | **18** | **16** | **13** | **8** | **5** | **60** |

- **core:** 1 "a strip on every page when Claude is logged out"; 38 "log in from a dialog"; 19 "gx to carry stopped queue agents on".
- **extra:** 28 "the server to refuse those starts" for the CLI too; 42 "one open sign-in that survives reloads and shows on all my devices"; 48 "a Claude login row in Settings".
- **rare:** 6 "a 401 ... to stay unclear for 15 minutes"; 20 "a ticket whose agent keeps failing while the test request succeeds to pause"; 47 "a gx restart to end an open sign-in and say so".
- **today:** 16 "Codex tickets, chats and designs to keep working"; 25 "my own Retry on a queue ticket to stay allowed"; 58 "moved notices to keep their texts and buttons".
- **must:** 17 "wait in place without being finished, merged or paused"; 43 "Cancel to keep my current login"; 45 "link and code never written to logs".

### queue-prompt (54 stories)

| Step | core | extra | rare | today | must | total |
| --- | --- | --- | --- | --- | --- | --- |
| request | 2 | 0 | 0 | 0 | 0 | 2 |
| charting | 11 | 0 | 0 | 3 | 1 | 15 |
| ticket | 6 | 4 | 9 | 11 | 3 | 33 |
| draft | 0 | 0 | 2 | 0 | 1 | 3 |
| review | 0 | 0 | 1 | 0 | 0 | 1 |
| **total** | **19** | **4** | **12** | **14** | **5** | **54** |

- **core:** 10 "send the Next prompt when the session turns Idle"; 15 "Edit on the strip"; 28 "skip the 'the conversation moved' check".
- **extra:** 9 "the strip in a Design session to also say 'Auto-advance will not start'"; 14 "both parts with a divider"; 29 "a Next prompt that starts with `/` to be accepted".
- **rare:** 38 "a waiting Next prompt to go before an Action"; 53 "a plain send ... either text starts with `/`, to be refused"; 54 "joined images would pass the per-prompt image limit".
- **today:** 5 "plain Send when the session is Idle"; 40 "gx never to join an Action into my Next prompt"; 51 "`gx agents prompt` to keep refusing".
- **must:** 12 "survive a gx server restart"; 16 Edit keeps the draft and images; 31 "kept when the session Exits".

Story 29 is one extra that pulled in more work: the agent recommended refusing slash text, the Person chose to accept it (ticket 06), and that led to a claim check, a probe on two CLIs (ticket 07), a new ruling (ticket 08) and stories 52 and 53.

## Questions asked one by one, or decided by default

Some ticket stories come from lines the ticket labels "Decided by default" (the agent chose, the Person did not object). Judgement on which story maps to which line:

- `logout`: about 8 removable stories come from such lines (5, 7, 9, 18, 24, 39, 40, 47).
- `queue-prompt`: 1 (story 34).
- `bionic-reading`: none of its removable stories.
- `sidebar-project-name`: its tickets label none.

So about 9 of the 50 removable ticket stories were labelled defaults. The rest sit in ticket answers, but an answer or a mock approval can carry many details, so this data does not show that the Person chose each one.

## Spec growth

Words in the spec, first draft to end of design (`wc -w`), with story counts:

| Design | Stories | Words | Growth |
| --- | --- | --- | --- |
| bionic-reading | 42 to 42 | 2910 to 3483 | 20% |
| sidebar-project-name | 46 to 46 | 4220 to 4618 | 9% |
| logout | 60 to 60 | 12826 to 13495 | 5% |
| queue-prompt | 51 to 54 | 4273 to 6074 | 42% |

The added text is mostly implementation rules and checks from claim checks and review findings, for example the `queue-prompt` "Send now" section with its meta lock, and the second test seam (a login clock) in `logout`. A story rule alone will not limit this (judgement).

## Core stories that repeat each other

These are counted as core, but one build step covers each group (judgement):

- `sidebar-project-name`: 15 and 22 (46px rows); 32, 33, 35 and 38 (jump rows show the project); 1, 2, 16 and 18 (each row type shows the project).
- `bionic-reading`: 27, 28 and 29 (three pages that share one question card).
- `queue-prompt`: 1, 2 and 3 (send while Working, in both boxes).

Dropping repeats would shorten the lists and remove no code.

## Closest calls

Moving these would change the counts by a few, not the order of the two steps:

- `queue-prompt` 2 (Design sessions) is core. The request says "chat"; charting added Design.
- `queue-prompt` 15 (Edit) is core, because the request points at the CLIs, which allow it.
- `logout` 3 and 5 to 7 (false-logout protection) are rare. They could be must-keep, because a false logout stops work.
- `logout` 27 and 28 (disable and refuse starts) are extra. The request mentions a new chat that still said "logged out", which could make them core.
- `logout` 49 (logout notification) is core and 51 (warning notification) is extra: the request asks for a banner, not a warning notification.
- `bionic-reading` 36 (Latin, Greek, Cyrillic, Hebrew) is rare for the non-Latin part.

## Probe commands

The commands only read. `$REPO` is a checkout of gx and `$SCRATCH` any temporary folder.

```sh
gx tickets show gx:bionic-reading
gx tickets show gx:bionic-reading --section Resolution
# the same two for sidebar-project-name, logout and queue-prompt

git -C "$REPO" log --all --format='%h %ad %s [%D]' --date=iso -- docs/specs/queue-prompt.md
# the same for the other three specs

git -C "$REPO" diff 68c8e6f14 f8afbbc87 -U0 -- docs/specs/bionic-reading.md
git -C "$REPO" diff 796ee556a 9f493d8fb -U0 -- docs/specs/sidebar-project-name.md
git -C "$REPO" diff 835efecc0 aae9b250d -U0 -- docs/specs/logout.md
git -C "$REPO" diff b3d4e59a9 567da65a0 -U0 -- docs/specs/queue-prompt.md
```

Story and word counts:

```sh
cd "$REPO"
for r in 68c8e6f14:bionic-reading f8afbbc87:bionic-reading 796ee556a:sidebar-project-name 9f493d8fb:sidebar-project-name 835efecc0:logout aae9b250d:logout b3d4e59a9:queue-prompt 567da65a0:queue-prompt; do
  s=$(git show "${r%%:*}:docs/specs/${r##*:}.md" | rg -c '^[0-9]+\. As ' -)
  w=$(git show "${r%%:*}:docs/specs/${r##*:}.md" | wc -w)
  echo "$r stories=$s words=$w"
done
```

The classification of all 202 stories, and the sum check. Save as `$SCRATCH/tally.py` and run `python3 -I "$SCRATCH/tally.py"`:

```python
"""Check that every story has exactly one step and one kind, then print counts."""

STEPS = ["request", "charting", "ticket", "draft", "review"]
KINDS = ["core", "extra", "rare", "today", "must"]


def nums(text):
    out = []
    for part in text.split():
        lo, _, hi = part.partition("-")
        out += range(int(lo), int(hi or lo) + 1)
    return out


DATA = {
    "bionic-reading": (
        42,
        {
            "request": "1 12 13 21 27",
            "charting": "2-5 7 16 17 28-32 41",
            "ticket": "10 11 14 18 20 22-26 33-40",
            "draft": "6 8 9 15 19 42",
            "review": "",
        },
        {
            "core": "1-5 7 9 12-15 17-19 21-24 27-29 31-34 41",
            "extra": "20 35",
            "rare": "6 8 36-38",
            "today": "10 11 16 25 26 30 39 42",
            "must": "40",
        },
    ),
    "sidebar-project-name": (
        46,
        {
            "request": "1 2 31-33",
            "charting": "42",
            "ticket": "3-5 8-11 15-23 25 26 34-40",
            "draft": "6 7 12-14 24 27-30 41 43-46",
            "review": "",
        },
        {
            "core": "1-5 7 15 16 18-23 25 32-36 38 40",
            "extra": "42",
            "rare": "8-10 17 24 37 41",
            "today": "6 11-14 26-31 39 43-46",
            "must": "",
        },
    ),
    "logout": (
        60,
        {
            "request": "1 33 38",
            "charting": "2 8 10 15 16 19 49 51 56 57",
            "ticket": "3-7 9 11-14 17 18 20-32 34-37 39-48 50 52-55 58-60",
            "draft": "",
            "review": "",
        },
        {
            "core": "1 2 4 8 10 15 19 31 33 34 37 38 41 46 49 50 57 60",
            "extra": "11 14 21 22 27 28 32 35 40 42 44 48 51 52 54 55",
            "rare": "3 5-7 9 13 18 20 24 39 47 53 56",
            "today": "16 23 25 29 30 36 58 59",
            "must": "12 17 26 43 45",
        },
    ),
    "queue-prompt": (
        54,
        {
            "request": "1 10",
            "charting": "2 7 11-13 15 18-20 23 25 26 41 45 51",
            "ticket": "3-6 8 9 14 16 17 21 22 24 27-29 31-40 42-44 46 49 50 52 53",
            "draft": "30 47 48",
            "review": "54",
        },
        {
            "core": "1-4 6-8 10 11 13 15 18-20 23 25 28 41 49",
            "extra": "9 14 17 29",
            "rare": "22 24 33 34 37 38 42 47 48 52-54",
            "today": "5 21 26 27 35 36 39 40 43-46 50 51",
            "must": "12 16 30-32",
        },
    ),
}

total = {(s, k): 0 for s in STEPS for k in KINDS}
for name, (count, steps, kinds) in DATA.items():
    want = list(range(1, count + 1))
    for axis in (steps, kinds):
        got = sorted(n for v in axis.values() for n in nums(v))
        assert got == want, (name, sorted(set(want) ^ set(got)), len(got))
    print(name, count)
    print("  " + " " * 9 + "".join(f"{k:>7}" for k in KINDS) + "  total")
    for s in STEPS:
        row = [len(set(nums(steps[s])) & set(nums(kinds[k]))) for k in KINDS]
        for k, v in zip(KINDS, row):
            total[s, k] += v
        print(f"  {s:<9}" + "".join(f"{v:>7}" for v in row) + f"  {sum(row):>5}")
    col = [len(nums(kinds[k])) for k in KINDS]
    print(f"  {'total':<9}" + "".join(f"{v:>7}" for v in col) + f"  {sum(col):>5}")

print("all four")
for s in STEPS:
    row = [total[s, k] for k in KINDS]
    print(f"  {s:<9}" + "".join(f"{v:>7}" for v in row) + f"  {sum(row):>5}")
col = [sum(total[s, k] for s in STEPS) for k in KINDS]
print(f"  {'total':<9}" + "".join(f"{v:>7}" for v in col) + f"  {sum(col):>5}")
```
