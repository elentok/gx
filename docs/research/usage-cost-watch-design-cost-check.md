# Did Design cost per session go down?

Map ticket `gx:usage-cost-watch-cost-per-run-warning/02`. Measured December 27, 2026, on one snapshot of `spend.db`, the retained Claude Code transcripts, the gx conversation records and the local ticket store. Code and git history at `89233c2a7`.

## Answer

- **Per session, yes.** Mean $2.77 (Nov 28 to Dec 8) to $2.05 (Dec 20 to 26), down 26%. Median $1.51 to $1.18, down 22%.
- **Per whole Design, only a little by the last week.** $34.90, then $20.32, then $31.00. Per published ticket $1.62, then $1.06, then $1.54. The last step is down 11% per Design and 5% per ticket from Nov 28 to Dec 8, on 11 finished Designs.
- **A whole Design still costs more than on Nov 13 to 27** ($17.66, $1.01 per ticket). The per-session mean is back to about that level ($2.02 then).
- **Much of the fall to Dec 9 to 19 is not special to Design.** Cost per reply also fell in the implement, verify, code review, Evolve and Judge groups.
- **One Design saving lines up with a Design change:** ticket writing per published ticket, $0.56 to $0.22, then $0.31.
- **The mock (prototype) step did not get cheaper.**

## Population and periods

- Source: `record` rows of `spend.db` with `harness='claude'` and `grp='Design'`. A session is one `root`, so its subagents are in it. Its start day is the earliest local `day` of its records. All its records count, also later ones.
- All projects. Codex Design sessions (18, Dec 10 to 18, $25) are left out.
- Dollars are gx's estimate at API list prices. They are not a share of the weekly limit.
- Dec 27 is a part day (19 sessions, mean $1.64, median $1.59) and is in no comparison.
- The three known means are correct: $2.77 (297 sessions), $1.79 (245), $2.05 (196).

| Start day | Sessions | Total | Mean | Median | p90 | Replies per session, mean / median | Mtok per session, mean / median | $ per reply |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Nov 13 to 27 (context) | 225 | $454 | $2.02 | $0.95 | $4.87 | 50 / 22 | 6.32 / 1.93 | $0.040 |
| Nov 28 to Dec 8 | 297 | $822 | $2.77 | $1.51 | $5.67 | 65 / 34 | 8.63 / 3.55 | $0.043 |
| Dec 9 to 19 | 245 | $439 | $1.79 | $0.85 | $5.31 | 59 / 32 | 5.08 / 2.02 | $0.030 |
| Dec 20 to 26 | 196 | $402 | $2.05 | $1.18 | $4.54 | 48 / 27 | 5.26 / 2.10 | $0.042 |
| of it Dec 20 to 21 | 83 | | $1.44 | $0.59 | | 41 / 20 | | $0.035 |
| of it Dec 22 to 26 | 113 | | $2.50 | $1.61 | | 54 / 36 | | $0.047 |

A "reply" (turn) is one API response, the unit of one record. Mtok is input, output, cache read and cache write together. Leaving out sessions under $0.25 gives means of $2.78, $1.92 and $2.11 and medians of $1.51, $0.94 and $1.28.

## By model

`spend.db` keeps no model for Claude records, so the model comes from the transcripts. Every Design record from Nov 28 matched a transcript reply. Before Nov 28 only 419 of 11,333 did, so that period has no model split. A session's model below is the one with the most dollars in it.

| Start day | Model | Sessions | Mean | Median | $ per reply | ktok per reply |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Nov 28 to Dec 8 | sonnet-5-5 | 258 | $2.78 | $1.40 | $0.043 | 140 |
| | opus-5-5 | 39 | $2.69 | $2.26 | $0.043 | 89 |
| Dec 9 to 19 | sonnet-5-5 | 210 | $1.61 | $0.65 | $0.028 | 85 |
| | opus-5-5 | 35 | $2.89 | $1.85 | $0.040 | 92 |
| Dec 20 to 26 | sonnet-5-5 | 70 | $1.31 | $0.47 | $0.029 | 88 |
| | sonnet-5-6 | 91 | $2.40 | $1.48 | $0.045 | 125 |
| | opus-5-5 | 17 | $2.81 | $1.62 | $0.048 | 89 |
| | opus-5-6 | 18 | $2.46 | $2.19 | $0.086 | 128 |

The 5.6 models appear from Dec 22. Their list prices equal those of 5.5 ([Anthropic pricing](https://platform.claude.com/docs/en/about-claude/pricing), read Dec 27). gx has no 5.6 price row and uses the 5.5 row (`ralphloop/metrics/pricing.go`, `lookupPrice`), which gives the right figure here. A reprice of the transcript tokens equals the stored dollars for every period and model.

## By Design step

Step labels exist from **Dec 16**. 27 sessions that start on Dec 16, or before, still hold records without one. So Dec 9 to 19 has only a labelled tail: Dec 16 to 19, sessions with no unlabelled record.

"Per session with it" is the mean cost of that step in the sessions that ran it. "Share of mean" is the step's total divided by all sessions; the rows add up to the period mean.

| Step | Sessions Dec 16 to 19 / Dec 20 to 26 | Per session with it | Median | Share of mean |
| --- | ---: | ---: | ---: | ---: |
| chart | 9 / 16 | $3.77 / $4.91 | $3.14 / $4.21 | $0.40 / $0.40 |
| tickets (map tickets) | 34 / 99 | $1.20 / $1.07 | $0.58 / $0.57 | $0.48 / $0.54 |
| spec | 11 / 23 | $1.33 / $1.34 | $1.31 / $1.34 | $0.17 / $0.16 |
| spec grilling | 5 / 6 | $0.28 / $0.38 | $0.29 / $0.42 | $0.02 / $0.01 |
| claim check | 12 / 23 | $0.33 / $0.56 | $0.26 / $0.56 | $0.05 / $0.07 |
| review | 11 / 20 | $1.60 / $1.71 | $1.68 / $1.36 | $0.21 / $0.17 |
| findings grilling | 8 / 24 | $0.32 / $0.55 | $0.15 / $0.38 | $0.03 / $0.07 |
| ticket writing | 7 / 11 | $4.49 / $6.89 | $3.08 / $5.99 | $0.37 / $0.39 |
| before the first step report | 85 / 196 | $0.26 / $0.25 | $0.17 / $0.18 | $0.26 / $0.25 |
| **All sessions** | **85 / 196** | **mean $1.98 / $2.05** | **$0.86 / $1.18** | |

Against this labelled tail the Dec 20 to 26 mean is up only $0.07. The samples per step are small.

## Per Design

### All sessions of a Design

Every session from Nov 28 has a conversation record that names its map (`<gx data>/conversations/<id>.json`, fields `ticket` and `design`). The table counts finished maps (`design_step` `branch` or `done`) by start day, with every linked session. "Published tickets" are the implementation tickets of the map's Slices, without verify, review, merge, investigate and fork tickets.

| Start day | Designs | Sessions per Design, mean / median | $ per Design, mean / median | Published tickets, median | $ per published ticket, pooled / median |
| --- | ---: | ---: | ---: | ---: | ---: |
| Nov 13 to 27 | 26 | 8.4 / 8 | $17.66 / $17.44 | 16 | $1.01 / $1.16 |
| Nov 28 to Dec 8 | 24 | 12.5 / 11 | $34.90 / $29.40 | 16 | $1.62 / $1.46 |
| Dec 9 to 19 | 18 | 11.0 / 10 | $20.32 / $23.20 | 14 | $1.06 / $0.99 |
| Dec 20 to 26 | 11 | 15.0 / 14 | $31.00 / $27.18 | 17 | $1.54 / $1.65 |

19 finished maps of Nov 13 to 27 and 2 of Dec 9 to 19 have no linked session and are left out. So cheaper sessions did not only mean more sessions in Dec 9 to 19: that period had both fewer sessions per Design and fewer dollars.

### Step numbers saved on the map

`design_step_stats` covers older Designs that have no step labels in `spend.db`. Pooled dollars per published ticket:

| Start day | Designs / tickets | chart | map tickets | spec | claim check | review | findings grilling | ticket writing |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Nov 13 to 27 | 43 / 732 | $0.12 | $0.16 | $0.06 | $0.00 | $0.16 | $0.03 | $0.39 |
| Nov 28 to Dec 8 | 24 / 517 | $0.10 | $0.27 | $0.10 | $0.03 | $0.18 | $0.07 | $0.56 |
| Dec 9 to 19 | 20 / 359 | $0.11 | $0.20 | $0.10 | $0.03 | $0.20 | $0.05 | $0.22 |
| Dec 20 to 26 | 11 / 221 | $0.13 | $0.33 | $0.19 | $0.06 | $0.21 | $0.08 | $0.31 |

By map ticket type, pooled dollars per map ticket of that type:

| Start day | prototype | grilling | research |
| --- | ---: | ---: | ---: |
| Nov 13 to 27 | $0.59 (44) | $0.12 (198) | $0.11 (31) |
| Nov 28 to Dec 8 | $0.81 (39) | $0.23 (123) | $0.10 (55) |
| Dec 9 to 19 | $1.73 (21) | $0.27 (77) | $0.11 (21) |
| Dec 20 to 26 | $2.16 (12) | $0.54 (66) | $0.16 (22) |

The split by type is an estimate from `claimed_at` to `done_at` (`tickets/schema/designstats.go`). Before `82530eb9e` (Dec 10) a claim time was not always set, so the older type figures can be too low. The "map tickets" column above does not have this gap.

## Why the mean rose after Dec 19

It rose from $1.79 to $2.05. **It is a general rise from Dec 22, in map-ticket sessions and in replies that carry more.** It is not a few expensive sessions.

- **Not a few sessions.** Without the 1, 3 or 10 most costly sessions, the means are $1.75, $1.67 and $1.50 (Dec 9 to 19) against $1.95, $1.85 and $1.61 (Dec 20 to 26). Sessions under $0.50 fell from 36% to 24%. The p90 fell.
- **It started on Dec 22.** Dec 20 to 21 had a mean of $1.44, below the period before. Dec 22 to 26 had $2.50.
- **By session kind, all of the net rise is map-ticket sessions.** They were 37% of sessions in both periods. Their mean rose from $0.88 to $1.56, which adds $0.25 to the period mean. The other sessions stayed at $2.32 and $2.33. Inside Dec 22 to 26 both kinds were higher ($1.64 and $3.32).
- **Not mainly the step mix.** Against Dec 16 to 19 the step shares are close (see the step table).
- **Replies got dearer outside Design too.** In Dec 22 to 26, sonnet-5-6 replies cost more than sonnet-5-5 replies of the same days, in each group shown:

| Group, Dec 22 to 26 | Sessions 5.5 / 5.6 | Mean | $ per reply | ktok per reply | Main-loop tool calls per reply |
| --- | ---: | ---: | ---: | ---: | ---: |
| Judge | 66 / 250 | $0.21 / $0.34 | $0.026 / $0.037 | 45 / 66 | 1.46 / 2.33 |
| Queue implement | 19 / 249 | $0.78 / $0.72 | $0.016 / $0.032 | 57 / 82 | 1.33 / 2.17 |
| Queue verify | 23 / 142 | $0.43 / $0.57 | $0.012 / $0.022 | 44 / 66 | 1.05 / 1.86 |
| Design | 4 / 94 | $5.12 / $2.03 | $0.029 / $0.044 | 88 / 118 | 1.33 / 2.62 |

The model change came with a Claude Code update: 5.6 replies ran on CLI 2.1.355 and 2.1.358, 5.5 replies almost all on 2.1.339. The data cannot separate the two. Judge is the closest control: a fixed job with about 9 replies a session on both, and its session mean was 62% higher. Which session got which model was not random.

A per-reply figure is not the same unit before and after: a 5.6 reply makes more tool calls. Implement sessions made fewer replies (37 to 23 a session) and their mean rose only from $0.65 (Dec 20 to 21) to $0.72. Design sessions did not get shorter: 41 replies on Dec 20 to 21 and 54 on Dec 22 to 26. Their tool results grew from 248k to 757k characters a session.

## Skill changes since Nov 28

From git history, by commit date. A commit date is not the day a running session used the text.

### `skills/gx-design`

- Nov 30: `f67324854`.
- Dec 1: `429c8e379`, `fe95fe4cc`, `367a25dda`, `35f4d8ff5`, `8885021ce`, `41a37ad57`, `a0fd52fa7`, `a23d03c65` (spec writer reads each map ticket in full), `a52b57edb`, `727a421c5`.
- Dec 2: `33700e61f` (writers in waves), `563f332e5` (code areas), `1c55f0c81` (claim lists, claim checker, claim cards), `dbf7477d3`, `5d6348fca`.
- Dec 3: `a28c3e850`, `eaebd675e`, `f947cca0f`, `9c1021dda`, `c4b00d1c4`, `43ce2e8dd`, `160ebf802`, `37f565318`.
- Dec 5 to 7: `3d2e04a85`, `73cf84e29`, `dab1939cd`, `0ee34c51b`, `19a6f570a`, `7d0c099d3`, `e753a14bf`, `7a618a8fe`, `a825bee36` (Slices).
- Dec 10: `2b6bda636` (load less context), `6354041c6` (steps 4 to 8 in own files), `82530eb9e` (one map ticket per session), `c00ef291c`.
- Dec 16: `44029fe4c`. Dec 21: `ef3f6eac5`, `d1ec5c3b2`.
- Dec 24: `14410152e` (better mocks), `1ede8632d` (fewer questions, Final review), `e9fa8e237` (simpler designs).

### Skills and texts it calls

`gx-wayfinder`, `gx-grilling`, `gx-research`, `gx-prototype`, `gx-domain-modeling`, `gx-to-spec`, `gx-to-tickets`, `gx-writer`. The main changes that touch how much a session reads or starts:

- Nov 30: `98104ff27`, `03a80250f`. Dec 1: `a359ebbe9` (shared ticket writing rules), `61c3cb813`.
- Dec 2: `66501398a`, `ad0c62555` (split `gx-to-tickets`), `86c5e85b9` (lean writer agent), `22a971447`.
- Dec 3: `7123c9e1c` (mock styling facts), `70583e2e7` (card rules), `5e33f60d4`, `e82aa8e21`.
- Dec 6 to 7: `f06ce16ca`, `c880998c1`, `27794f2c7`, `9f9ca0e20`, `31cc3d9a6`.
- Dec 8: the review-merge-cost epics (last one `47ffce33f`): `gx tickets draft` prints more facts, gx commands save a mock and take its screenshots.
- Dec 9: `40daa36e4` (cut writer exploration, call cap), `82c0704fd` (`gx tickets draft context`). Dec 10: `37e333a49`, `d85da5c90`, `795590846`.
- Dec 14 to 20: `716e77d5c`, `6da3d0eec`, `d4d4b2895`.
- Dec 21: `1d5673f0b` (mock check gate), `d98739363` (measured mock checks). Dec 24: `c1dc451e5`. Dec 26: `a6a599452`.

The full list comes from the `git log` commands in `Probe commands`.

### What lines up with a cost change

These are matches in time, not proof of cause.

| Change | What moved with it |
| --- | --- |
| Dec 8 to 9: draft facts, writer call cap, draft context | Ticket writing per published ticket $0.56 to $0.22. Design subagent share of dollars 62% to 52%. Other pre-build steps stayed flat. |
| Dec 10: less start-up context | Median prompt of the first request 42k to 37k tokens for sonnet-5-5 (38k on Dec 20 to 21, 40k for sonnet-5-6). |
| Dec 10: one map ticket per session | Map-ticket sessions appear (first on Dec 12), 37% of Dec 9 to 19 sessions, with a lower mean ($0.88). This changes what "one session" is. |
| Dec 8: mock save and screenshot commands | No fall: prototype cost per ticket rose. |
| Dec 24: fewer questions, simpler designs | Nothing visible. Daily means were $2.55 and $3.22 on Dec 22 and 23, then $1.92, $2.37, $3.04. Too few finished Designs started after it. |

The general fall from the first to the second period: cost per reply went from $0.029 to $0.019 for implement, $0.026 to $0.013 for verify and $0.033 to $0.025 for Judge. Design went from $0.043 to $0.030. CLI versions changed too (2.1.332 to 2.1.334, then 2.1.339). This study did not find the cause.

## Caveats

- **Coverage.** `spend.db` marks most days from Nov 27 to Dec 15 as partial, plus Dec 21, 24 and 27. Missing replies would make older sessions look cheaper. Dec 4, 10, 11 and 18 have no Design records.
- **A session changed meaning** on Dec 10 (one map ticket each). Compare per Design too.
- **Finished Designs only.** The last period has 11. A long Design that started then and is still open is left out, which lowers that figure.
- **Size and difficulty differ.** Published tickets are a rough size measure. Nothing here measures the quality of a Design.
- **Model, CLI and skill changes overlap** around Dec 22 to 24.
- **Step labels** cover only Dec 16 on.
- **Estimated dollars**, not the weekly limit.
- **The data changes.** `spend.db` is live, so a new snapshot can differ a little.

## Probe commands

All commands only read, except the snapshot, which writes a copy. The scripts print aggregates, map addresses and no prompt text.

```sh
SCRATCH=/path/to/private/scratch   # put the five scripts here
REPO=/path/to/gx
sqlite3 -readonly "$HOME/.local/state/gx/spend.db" ".backup $SCRATCH/spend.db"
ARGS=("$SCRATCH/spend.db" "$HOME/.claude/projects" "$HOME/.local/share/gx")
python3 -I "$SCRATCH/analyze.py" "${ARGS[@]}"
python3 -I "$SCRATCH/split.py" "${ARGS[@]}"
python3 -I "$SCRATCH/control.py" "${ARGS[@]}"
python3 -I "$SCRATCH/prototypes.py" "${ARGS[@]}"
python3 -I "$SCRATCH/models_by_group.py" "$SCRATCH/spend.db" "$HOME/.claude/projects"
sqlite3 "$SCRATCH/spend.db" "select * from coverage where harness='claude' and day>='2026-11-27' and state<>'observed'"
git -C "$REPO" log --since=2026-11-28 --date=short --format='%h %ad %s' -- skills/gx-design
git -C "$REPO" log --since=2026-11-28 --date=short --format='%h %ad %s' -- skills/gx-design skills/gx-wayfinder skills/gx-grilling skills/gx-research skills/gx-prototype skills/gx-to-spec skills/gx-to-tickets skills/gx-ticket-writing.md skills/gx-ticket-sizing.md skills/gx-domain-modeling skills/gx-shell-rules.md skills/gx-local-tracker.md skills/gx-tracker-maps.md skills/gx-tracker-questions.md skills/gx-start-design skills/claudeagents skills/claude_agents.go
```

`analyze.py`

```python
"""Design cost per session. Usage: python3 -I analyze.py SPEND_COPY CLAUDE_PROJECTS GX_DATA"""
import datetime as dt
import glob
import json
import os
import re
import sqlite3
import sys
from collections import Counter, defaultdict
from statistics import mean, median

db_path, projects_dir, gx_data = sys.argv[1:4]
PERIODS = [('P0 Nov13-27', '2026-11-13', '2026-11-27'), ('A Nov28-Dec8', '2026-11-28', '2026-12-08'),
           ('B Dec9-19', '2026-12-09', '2026-12-19'), ('C Dec20-26', '2026-12-20', '2026-12-26'),
           ('D Dec27 (part)', '2026-12-27', '2026-12-27')]


def period(day):
    for name, lo, hi in PERIODS:
        if lo <= day <= hi:
            return name
    return None


def pct(values, q):
    v = sorted(values)
    pos = (len(v) - 1) * q
    lo = int(pos)
    hi = min(lo + 1, len(v) - 1)
    return v[lo] + (v[hi] - v[lo]) * (pos - lo)


db = sqlite3.connect(f'file:{db_path}?mode=ro', uri=True)
rows = db.execute("""select id, root, day, step, input, output, cache_read, cache_write, dollars, project
                     from record where harness='claude' and grp='Design'""").fetchall()
sessions = defaultdict(lambda: {'recs': [], 'day': '9999', 'cost': 0.0})
for r in rows:
    s = sessions[r[1]]
    s['recs'].append(r)
    s['day'] = min(s['day'], r[2])
    s['cost'] += r[8]
    s['project'] = r[9]
sessions = {k: v for k, v in sessions.items() if period(v['day'])}

# Transcripts: model, sub-agent flag and recorded usage per response id.
files = defaultdict(list)
for path in glob.glob(os.path.join(projects_dir, '*', '*.jsonl')):
    root = os.path.basename(path)[:-6]
    if root in sessions:
        files[root].append((path, False))
for path in glob.glob(os.path.join(projects_dir, '*', '*', 'subagents', '**', '*.jsonl'), recursive=True):
    root = os.path.relpath(path, projects_dir).split(os.sep)[1]
    if root in sessions:
        files[root].append((path, True))
info = {}
opening = {}
cmd_re = re.compile(r'<command-name>/?([\w:.-]+)</command-name>')
for root, paths in files.items():
    for path, sub in paths:
        with open(path, 'rb') as f:
            for line in f:
                if not sub and root not in opening and b'<command-name>' in line:
                    m = cmd_re.search(line.decode('utf-8', 'replace'))
                    if m and m[1] not in ('clear', 'model', 'effort', 'new', 'compact'):
                        opening[root] = m[1]
                if b'"usage"' not in line or b'"assistant"' not in line:
                    continue
                try:
                    o = json.loads(line)
                except ValueError:
                    continue
                if not isinstance(o, dict) or o.get('type') != 'assistant':
                    continue
                msg = o.get('message') or {}
                u = msg.get('usage')
                model = msg.get('model') or ''
                if not u or model.startswith('<'):
                    continue
                key = f"{o.get('requestId')}/{msg.get('id')}"
                prev = info.get(key)
                out = u.get('output_tokens') or 0
                if prev is None or out > prev[3]:
                    info[key] = (model, sub if prev is None else prev[1] and sub,
                                 (u.get('cache_creation') or {}).get('ephemeral_1h_input_tokens') or 0, out)

# Conversation records link a session to its Design map.
link = {}
for path in glob.glob(os.path.join(gx_data, 'conversations', '*.json')):
    try:
        c = json.load(open(path))
    except ValueError:
        continue
    if c.get('design') and c.get('ticket'):
        link[c['id']] = c['ticket']

PRICES = {('opus', '5-6'): 'fallback', ('opus', '5-5'): (4, 5, 8, .20, 20), ('opus', '5'): (5, 6.25, 10, .50, 25),
          ('sonnet', '5-5'): (2, 2.5, 4, .10, 10), ('sonnet', '5'): (2, 2.5, 4, .20, 10),
          ('fable', '5-2'): (8, 10, 16, .20, 40), ('fable', '5-1'): (10, 12.5, 20, .25, 50),
          ('fable', '5'): (10, 12.5, 20, 1, 50), ('haiku', '5-5'): (.10, .125, .20, .01, .50),
          ('haiku', '4-5'): (1, 1.25, 2, .10, 5)}


def short(model):
    return re.sub(r'-\d{8}$', '', model.replace('claude-', ''))


for root, s in sessions.items():
    s['period'] = period(s['day'])
    s['turns'] = len(s['recs'])
    s['tok'] = sum(r[4] + r[5] + r[6] + r[7] for r in s['recs'])
    s['kind'] = [sum(r[i] for r in s['recs']) for i in (4, 5, 6, 7)]
    models = defaultdict(float)
    sub_cost = 0.0
    matched = 0
    main_turns = main_prompt = 0
    peak = 0
    for r in s['recs']:
        i = info.get(r[0])
        if not i:
            continue
        matched += 1
        models[short(i[0])] += r[8]
        if i[1]:
            sub_cost += r[8]
        else:
            main_turns += 1
            peak = max(peak, r[4] + r[6] + r[7])
    s['matched'] = matched
    s['models'] = models
    s['main_model'] = max(models, key=models.get) if models else 'no transcript'
    s['sub_cost'] = sub_cost
    s['main_turns'] = main_turns
    s['peak'] = peak
    t = link.get(root)
    s['ticket'] = t
    s['ticketkind'] = 'no link' if not t else ('map ticket' if re.search(r'/\d+\w*$', t) else 'map (no ticket)')
    steps = defaultdict(float)
    for r in s['recs']:
        steps[r[3]] += r[8]
    s['steps'] = steps


def table(title, groups):
    print(f'\n== {title}')
    print('group | n | total$ | mean | median | p75 | p90 | max | turns mean/med | Mtok mean/med | $/turn | $/Mtok | sub% | peakctx med')
    for name, g in groups:
        if not g:
            continue
        c = [s['cost'] for s in g]
        t = [s['turns'] for s in g]
        k = [s['tok'] / 1e6 for s in g]
        peaks = [s['peak'] for s in g if s['peak']]
        print(f"{name} | {len(g)} | {sum(c):.0f} | {mean(c):.2f} | {median(c):.2f} | {pct(c, .75):.2f} | {pct(c, .9):.2f} | {max(c):.1f} | "
              f"{mean(t):.0f}/{median(t):.0f} | {mean(k):.2f}/{median(k):.2f} | {sum(c) / sum(t):.4f} | {sum(c) / sum(k):.3f} | "
              f"{100 * sum(s['sub_cost'] for s in g) / sum(c):.0f} | {median(peaks) if peaks else 0:.0f}")


by = {name: [s for s in sessions.values() if s['period'] == name] for name, _, _ in PERIODS}
table('periods', by.items())
table('periods, sessions >= $0.25', [(n, [s for s in g if s['cost'] >= .25]) for n, g in by.items()])
table('periods, gx project', [(n, [s for s in g if s['project'] == 'gx']) for n, g in by.items()])
table('periods, not gx', [(n, [s for s in g if s['project'] != 'gx']) for n, g in by.items()])

print('\n== concentration')
for n, g in by.items():
    c = sorted((s['cost'] for s in g), reverse=True)
    if not c:
        continue
    k = max(1, round(len(c) * .05))
    print(n, f'top5%({k}) share {100 * sum(c[:k]) / sum(c):.0f}% mean-without {mean(c[k:]):.2f}; >$10: {sum(x > 10 for x in c)} (${sum(x for x in c if x > 10):.0f}); '
          f'<$0.10: {sum(x < .1 for x in c)}; <$0.50: {sum(x < .5 for x in c)}; >$5: {sum(x > 5 for x in c)}')

print('\n== cost buckets (share of sessions)')
edges = [0, .25, .5, 1, 2, 5, 10, 1e9]
for n, g in by.items():
    if g:
        print(n, [f'{100 * sum(lo <= s["cost"] < hi for s in g) / len(g):.0f}%' for lo, hi in zip(edges, edges[1:])],
              'mean contribution', [round(sum(s['cost'] for s in g if lo <= s['cost'] < hi) / len(g), 3) for lo, hi in zip(edges, edges[1:])])

print('\n== token kinds per session (mean Mtok: input, output, cache read, cache write)')
for n, g in by.items():
    if g:
        print(n, [round(mean(s['kind'][i] for s in g) / 1e6, 4) for i in range(4)])

print('\n== transcript coverage')
for n, g in by.items():
    if g:
        print(n, f"records matched {sum(s['matched'] for s in g)}/{sum(s['turns'] for s in g)}; sessions linked to a map {sum(bool(s['ticket']) for s in g)}/{len(g)}")

print('\n== dollars by model, share; and $ per turn, tokens per turn, by model')
for n, g in by.items():
    m = defaultdict(lambda: [0.0, 0, 0])
    for s in g:
        for r in s['recs']:
            i = info.get(r[0])
            x = m[short(i[0]) if i else 'no transcript']
            x[0] += r[8]
            x[1] += 1
            x[2] += r[4] + r[5] + r[6] + r[7]
    tot = sum(v[0] for v in m.values()) or 1
    for k, v in sorted(m.items(), key=lambda kv: -kv[1][0]):
        print(n, k, f'{100 * v[0] / tot:.0f}% ${v[0]:.0f} turns {v[1]} $/turn {v[0] / v[1]:.4f} ktok/turn {v[2] / v[1] / 1000:.0f} $/Mtok {v[0] / max(v[2], 1) * 1e6:.3f}')

names = sorted({s['main_model'] for s in sessions.values()})
for model in names:
    table(f'main model = {model} (largest $ in session)', [(n, [s for s in g if s['main_model'] == model]) for n, g in by.items()])

for kind in ('map (no ticket)', 'map ticket', 'no link'):
    table(f'session kind: {kind}', [(n, [s for s in g if s['ticketkind'] == kind]) for n, g in by.items()])

print('\n== opening command')
for n, g in by.items():
    print(n, Counter(opening.get(r, 'none') for r, s in sessions.items() if s['period'] == n).most_common(6))

# Steps, only where recorded.
print('\n== first day with a step label', min(r[2] for r in rows if r[3] not in ('', '~old')))
labelled = [('B Dec16-19 labelled', '2026-12-16', '2026-12-19'), ('C Dec20-26', '2026-12-20', '2026-12-26')]
keys = sorted({r[3] for r in rows if r[3] != '~old'})
for name, lo, hi in labelled:
    g = [s for s in sessions.values() if lo <= s['day'] <= hi and '~old' not in s['steps']]
    excluded = [s for s in sessions.values() if lo <= s['day'] <= hi and '~old' in s['steps']]
    total = sum(s['cost'] for s in g)
    print(f'\n-- {name}: {len(g)} sessions, mean {total / len(g):.2f}, median {median([s["cost"] for s in g]):.2f}; excluded (have ~old) {len(excluded)} mean {mean([s["cost"] for s in excluded]) if excluded else 0:.2f}')
    print('step | sessions with it | total$ | mean per such session | median | contribution to mean | $/turn | turns mean')
    for k in keys:
        costs = [s['steps'][k] for s in g if k in s['steps']]
        if not costs:
            continue
        turns = [sum(r[3] == k for r in s['recs']) for s in g if k in s['steps']]
        print(f'{k or "(none)"} | {len(costs)} | {sum(costs):.0f} | {mean(costs):.2f} | {median(costs):.2f} | {sum(costs) / len(g):.3f} | {sum(costs) / sum(turns):.4f} | {mean(turns):.0f}')
    print('by largest step: step | n | mean | median | total')
    main = defaultdict(list)
    for s in g:
        main[max(s['steps'], key=s['steps'].get)].append(s['cost'])
    for k, v in sorted(main.items()):
        print(f'{k or "(none)"} | {len(v)} | {mean(v):.2f} | {median(v):.2f} | {sum(v):.0f}')

print('\n== daily: sessions, mean, median, main-model top')
days = defaultdict(list)
for s in sessions.values():
    days[s['day']].append(s)
for d in sorted(days):
    g = days[d]
    if d >= '2026-11-28':
        print(d, len(g), f"{mean(s['cost'] for s in g):.2f} {median([s['cost'] for s in g]):.2f}", Counter(s['main_model'] for s in g).most_common(3))

print('\n== top 12 sessions of C and B: cost, day, turns, models, kind, ticket, sub$')
for n in ('B Dec9-19', 'C Dec20-26'):
    for s in sorted(by[n], key=lambda s: -s['cost'])[:12]:
        print(n, f"{s['cost']:.1f} {s['day']} {s['turns']} {dict((k, round(v, 1)) for k, v in s['models'].items())} {s['ticket']} sub {s['sub_cost']:.1f} steps {dict((k, round(v, 1)) for k, v in s['steps'].items())}")

# Check stored dollars against a reprice of transcript tokens at current rows.
print('\n== reprice check (stored vs current table), by period and model')
chk = defaultdict(lambda: [0.0, 0.0])
for s in sessions.values():
    for r in s['recs']:
        i = info.get(r[0])
        if not i:
            continue
        mm = re.match(r'(fable|opus|sonnet|haiku)-(.*)', short(i[0]))
        if not mm:
            continue
        tier, ver = mm[1], mm[2]
        p = PRICES.get((tier, ver))
        if p == 'fallback' or (p is None and tier == 'sonnet'):
            p = PRICES[(tier, '5-5')]
        if p is None:
            continue
        if tier == 'haiku' and ver == '5-5' and r[4] + r[6] + r[7] > 100000:
            p = (.5, .625, 1, .05, 2.5)
        h = min(i[2], r[7])
        cost = (r[4] * p[0] + (r[7] - h) * p[1] + h * p[2] + r[6] * p[3] + r[5] * p[4]) / 1e6
        c = chk[(s['period'], short(i[0]))]
        c[0] += r[8]
        c[1] += cost
for k, v in sorted(chk.items()):
    print(k, f'stored {v[0]:.2f} repriced {v[1]:.2f}')

# Whole Design: sum every linked session of a map.
maps = defaultdict(list)
for root, s in sessions.items():
    if s['ticket']:
        maps[re.sub(r'/\d+\w*$', '', s['ticket'])].append((root, s))
allmaps = {}
for root_dir, _, names_ in os.walk(os.path.join(gx_data, 'tickets')):
    if 'ticket.md' not in names_:
        continue
    text = open(os.path.join(root_dir, 'ticket.md'), errors='replace').read()
    if not text.startswith('---'):
        continue
    front = text.split('---', 2)[1]
    if not re.search(r'^kind: map$', front, re.M):
        continue
    rel = os.path.relpath(root_dir, os.path.join(gx_data, 'tickets')).split(os.sep)
    allmaps[(rel[0], rel[-1])] = (front, root_dir, text)


def field(front, key):
    m = re.search(rf'^{key}:\s*"?([^"\n]*)"?$', front, re.M)
    return m[1].strip() if m else ''


def published(project, front):
    slices = re.findall(r'^\s+-?\s*epic:\s*(\S+)', front, re.M)
    n = found = 0
    for sl in slices:
        hits = [p for p in glob.glob(os.path.join(gx_data, 'tickets', project, '**', sl, 'issues'), recursive=True, include_hidden=True)]
        for h in hits[:1]:
            found += 1
            for t in glob.glob(os.path.join(h, '*.md')):
                fm = open(t, errors='replace').read().split('---', 2)
                if len(fm) < 3:
                    continue
                typ = field(fm[1], 'type')
                if typ in ('verify', 'code-review', 'merge', 'investigate', 'conflict-resolution', 'mock-review') or field(fm[1], 'parent'):
                    continue
                n += 1
    return n if found else None


designs = []
for (project, slug), (front, folder, text) in allmaps.items():
    addr = f'{project}:{slug}'
    linked = maps.get(addr, []) + maps.get(f'{project}:.archive/{slug}', [])
    steps_cost = 0.0
    block = re.search(r'^design_step_stats:\n((?:[ \t]+.*\n)+)', front, re.M)
    step_stats = {}
    if block:
        current = None
        for line in block[1].splitlines():
            m = re.match(r'    (\w+):\s*$', line)
            if m:
                current = m[1]
                continue
            m = re.match(r'        cost: ([\d.e-]+)', line)
            if m and current:
                step_stats[current] = float(m[1])
    ntk = len(glob.glob(os.path.join(folder, 'issues', '*.md')))
    designs.append({'addr': addr, 'step': field(front, 'design_step'), 'start': field(front, 'design_started_at')[:10],
                    'created': field(front, 'created_at')[:10], 'ver': field(front, 'design_gx_version'),
                    'stats': step_stats, 'linked': linked, 'map_tickets': ntk, 'published': published(project, front)})

finished = [d for d in designs if d['step'] in ('branch', 'done')]
print('\n== maps', len(designs), 'finished', len(finished))


def when(d):
    days_ = [s['day'] for _, s in d['linked']]
    return d['start'] or (min(days_) if days_ else d['created'])


DPER = [PERIODS[0], PERIODS[1], PERIODS[2], PERIODS[3]]
print('\n== whole Design from spend.db linked sessions (finished, started in period, >=1 linked session)')
print('period | designs | sessions/design mean/med | $/design mean/med | $/session in them | map tickets med | designs with tickets count | published med | $/published ticket pooled / median')
for name, lo, hi in DPER:
    g = [d for d in finished if d['linked'] and lo <= when(d) <= hi]
    if not g:
        continue
    n = [len(d['linked']) for d in g]
    c = [sum(s['cost'] for _, s in d['linked']) for d in g]
    wp = [(sum(s['cost'] for _, s in d['linked']), d['published']) for d in g if d['published']]
    print(f"{name} | {len(g)} | {mean(n):.1f}/{median(n):.0f} | {mean(c):.2f}/{median(c):.2f} | {sum(c) / sum(n):.2f} | {median([d['map_tickets'] for d in g]):.0f} | {len(wp)} | "
          f"{median([p for _, p in wp]) if wp else 0:.0f} | {sum(x for x, _ in wp) / max(1, sum(p for _, p in wp)):.2f} / {median([x / p for x, p in wp]) if wp else 0:.2f}")
    no_link = [d for d in finished if not d['linked'] and lo <= when(d) <= hi]
    print('    finished without any linked session:', len(no_link))

print('\n== per Design step stats saved on the map (finished maps, by start day)')
for name, lo, hi in DPER:
    g = [d for d in finished if d['stats'] and lo <= when(d) <= hi]
    if not g:
        continue
    print(name, 'designs', len(g))
    keys_ = ['chart', 'tickets', 'spec_grilling', 'spec', 'claim_check', 'review', 'findings_grilling', 'ticket_writing']
    for k in keys_:
        v = [d['stats'][k] for d in g if k in d['stats']]
        if v:
            print(f'   {k} n={len(v)} mean={mean(v):.2f} median={median(v):.2f}')
    tot = [sum(d['stats'].get(k, 0) for k in keys_) for d in g]
    print(f'   total n={len(tot)} mean={mean(tot):.2f} median={median(tot):.2f}')
    full = [d for d in g if all(k in d['stats'] for k in ('spec', 'review', 'ticket_writing')) and d['published']]
    if full:
        post = [sum(d['stats'].get(k, 0) for k in ('spec', 'claim_check', 'review', 'ticket_writing')) for d in full]
        print(f"   spec..ticket writing per published ticket: n={len(full)} pooled={sum(post) / sum(d['published'] for d in full):.2f} median={median([p / d['published'] for p, d in zip(post, full)]):.2f}")
```

`split.py`

```python
"""Why did the mean move? Run after analyze.py, with the same three arguments."""
import contextlib
import io
import os
import re
import runpy
import sys
from collections import Counter, defaultdict
from statistics import mean, median

here = os.path.dirname(os.path.abspath(__file__))
with contextlib.redirect_stdout(io.StringIO()):
    g = runpy.run_path(os.path.join(here, 'analyze.py'))
sessions, info, files, rows, gx_data = (g[k] for k in ('sessions', 'info', 'files', 'rows', 'gx_data'))
import glob
import json

spans = [('A Nov28-Dec8', '2026-11-28', '2026-12-08'), ('B Dec9-19', '2026-12-09', '2026-12-19'),
         ('C1 Dec20-21', '2026-12-20', '2026-12-21'), ('C2 Dec22-26', '2026-12-22', '2026-12-26')]


def of(lo, hi):
    return {r: s for r, s in sessions.items() if lo <= s['day'] <= hi}


def line(label, v):
    if not v:
        return
    c = [s['cost'] for s in v]
    t = [s['turns'] for s in v]
    print(f"{label} | n={len(v)} mean={mean(c):.2f} med={median(c):.2f} turns={mean(t):.0f}/{median(t):.0f} "
          f"$/turn={sum(c) / sum(t):.4f} ktok/turn={sum(s['tok'] for s in v) / sum(t) / 1000:.0f} <$0.50={100 * sum(x < .5 for x in c) / len(c):.0f}% >$5={100 * sum(x > 5 for x in c) / len(c):.0f}%")


# First main-loop request of each session: its prompt size, and the CLI version.
first = {}
version = {}
for root in sessions:
    for path, sub in files.get(root, []):
        if sub:
            continue
        with open(path, 'rb') as f:
            for ln in f:
                if b'"usage"' not in ln or b'"assistant"' not in ln:
                    continue
                o = json.loads(ln)
                if not isinstance(o, dict) or o.get('type') != 'assistant':
                    continue
                m = o.get('message') or {}
                u = m.get('usage')
                if not u or (m.get('model') or '<').startswith('<'):
                    continue
                size = sum(u.get(k) or 0 for k in ('input_tokens', 'cache_creation_input_tokens', 'cache_read_input_tokens'))
                first[root] = (size, re.sub(r'claude-|-\d{8}$', '', m['model']))
                version[root] = o.get('version')
                break


def ticket_type(t):
    m = re.match(r'([^:]+):(.+)/(\d+\w*)$', t or '')
    if not m:
        return 'map (no ticket)'
    project, slug, num = m.groups()
    slug = slug.replace('.archive/', '')
    base = os.path.join(gx_data, 'tickets', project)
    for d in (slug, '.archive/' + slug, '.aged-out/' + slug):
        for p in glob.glob(os.path.join(base, d, 'issues', num + '-*.md')):
            mm = re.search(r'^type:\s*([\w-]+)', open(p, errors='replace').read(), re.M)
            return mm[1] if mm else 'untyped'
    return 'ticket not found'


for r, s in sessions.items():
    s['type'] = ticket_type(s['ticket'])

for name, lo, hi in spans:
    v = of(lo, hi)
    print('\n==', name)
    line('all', list(v.values()))
    for kind in ('map (no ticket)', 'map ticket'):
        sub = [s for s in v.values() if s['ticketkind'] == kind]
        print(f'  share {kind}: {100 * len(sub) / len(v):.0f}%')
        line('  ' + kind, sub)
    for t in sorted({s['type'] for s in v.values()} - {'map (no ticket)'}):
        line('  ticket type ' + t, [s for s in v.values() if s['type'] == t])
    for model in sorted({s['main_model'] for s in v.values()}):
        line('  main model ' + model, [s for s in v.values() if s['main_model'] == model])
        for kind in ('map (no ticket)', 'map ticket'):
            line(f'    {model}, {kind}', [s for s in v.values() if s['main_model'] == model and s['ticketkind'] == kind])
    print('  first-request prompt ktok (median) by first model:')
    by_model = defaultdict(list)
    for r in v:
        if r in first:
            by_model[first[r][1]].append(first[r][0] / 1000)
    for k, x in sorted(by_model.items()):
        print(f'    {k}: n={len(x)} median={median(x):.0f} mean={mean(x):.0f}')
    print('  CLI versions', Counter(version.get(r) for r in v).most_common(6))
    print('  projects', Counter(s['project'] for s in v.values()).most_common(3))

print('\n== same day-range Dec22-26, map-ticket sessions by type and model')
v = of('2026-12-20', '2026-12-26')
for t in sorted({s['type'] for s in v.values()}):
    for model in sorted({s['main_model'] for s in v.values()}):
        line(f'{t} {model}', [s for s in v.values() if s['type'] == t and s['main_model'] == model])

print('\n== decomposition of mean change by kind: share*mean contributions')
for name, lo, hi in spans + [('C Dec20-26', '2026-12-20', '2026-12-26')]:
    v = list(of(lo, hi).values())
    print(name, {k: round(sum(s['cost'] for s in v if s['ticketkind'] == k) / len(v), 3) for k in ('map (no ticket)', 'map ticket')})

print('\n== C without its most costly 1, 3, 10 sessions; same for B')
for name, lo, hi in (('B', '2026-12-09', '2026-12-19'), ('C', '2026-12-20', '2026-12-26')):
    c = sorted((s['cost'] for s in of(lo, hi).values()), reverse=True)
    print(name, {k: round(mean(c[k:]), 3) for k in (0, 1, 3, 10)})
```

`control.py`

```python
"""Controls. Same three arguments as analyze.py."""
import contextlib
import io
import os
import re
import runpy
import sqlite3
import sys
from statistics import mean, median

here = os.path.dirname(os.path.abspath(__file__))
with contextlib.redirect_stdout(io.StringIO()):
    g = runpy.run_path(os.path.join(here, 'analyze.py'))
spans = [('A Nov28-Dec8', '2026-11-28', '2026-12-08'), ('B Dec9-19', '2026-12-09', '2026-12-19'),
         ('C1 Dec20-21', '2026-12-20', '2026-12-21'), ('C2 Dec22-26', '2026-12-22', '2026-12-26')]
db = sqlite3.connect(f'file:{sys.argv[1]}?mode=ro', uri=True)
print('== other Agent groups, Claude, sessions by start day')
for grp in ('Design', 'Queue implement', 'Queue verify', 'Code review', 'Evolve', 'Judge'):
    rows = db.execute("""select root, min(day), sum(dollars), count(*), sum(input+output+cache_read+cache_write), sum(output)
                         from record where harness='claude' and grp=? group by root""", (grp,)).fetchall()
    for name, lo, hi in spans:
        v = [r for r in rows if lo <= r[1] <= hi]
        if v:
            turns = sum(r[3] for r in v)
            print(f'{grp} | {name} | n={len(v)} mean={mean(r[2] for r in v):.2f} med={median([r[2] for r in v]):.2f} '
                  f'$/turn={sum(r[2] for r in v) / turns:.4f} ktok/turn={sum(r[4] for r in v) / turns / 1000:.0f} '
                  f'out/turn={sum(r[5] for r in v) / turns:.0f} turns={turns / len(v):.0f}')

print('\n== saved step cost per published ticket, finished maps by start day')
for name, lo, hi in [('P0 Nov13-27', '2026-11-13', '2026-11-27')] + spans[:2] + [('C Dec20-26', '2026-12-20', '2026-12-26')]:
    v = [d for d in g['finished'] if d['stats'] and d['published'] and lo <= g['when'](d) <= hi]
    n = sum(d['published'] for d in v)
    out = {k: round(sum(d['stats'].get(k, 0) for d in v) / n, 3)
           for k in ('chart', 'tickets', 'spec', 'claim_check', 'review', 'findings_grilling', 'ticket_writing')}
    print(name, f'designs={len(v)} published={n}', out, 'all', round(sum(sum(d['stats'].values()) - 0 for d in v) / n, 3))

print('\n== first day of a session linked to a map ticket', min(s['day'] for s in g['sessions'].values() if s['ticketkind'] == 'map ticket'))

# How many tool calls and tool-result characters each main-loop reply carries, Design sessions.
import json
print('\n== Design sessions: tool calls and tool result chars per session, main and sub transcripts')
for name, lo, hi in spans:
    calls, chars, turns, images, n, skill = [], [], [], [], 0, []
    for root, s in g['sessions'].items():
        if not lo <= s['day'] <= hi or root not in g['files']:
            continue
        c = ch = im = sk = 0
        ids = set()
        for path, sub in g['files'][root]:
            with open(path, 'rb') as f:
                for ln in f:
                    if b'"tool_use"' not in ln and b'"tool_result"' not in ln:
                        continue
                    o = json.loads(ln)
                    if not isinstance(o, dict):
                        continue
                    body = (o.get('message') or {}).get('content') if isinstance(o.get('message'), dict) else None
                    if not isinstance(body, list):
                        continue
                    for x in body:
                        if x.get('type') == 'tool_use' and x.get('id') not in ids:
                            ids.add(x.get('id'))
                            c += 1
                        elif x.get('type') == 'tool_result':
                            r = x.get('content')
                            if isinstance(r, str):
                                ch += len(r)
                            elif isinstance(r, list):
                                ch += sum(len(y.get('text', '')) for y in r if y.get('type') == 'text')
                                im += sum(y.get('type') == 'image' for y in r)
        calls.append(c)
        chars.append(ch / 1000)
        images.append(im)
        turns.append(s['turns'])
    print(f'{name} | n={len(calls)} calls/session={mean(calls):.1f} calls/turn={sum(calls) / sum(turns):.2f} result kchars/session={mean(chars):.0f} kchars/turn={sum(chars) / sum(turns):.2f} images/session={mean(images):.2f}')
```

`prototypes.py`

```python
"""Saved prototype-step cost per prototype map ticket, and by-model saved cost. Same args as analyze.py."""
import contextlib
import io
import os
import re
import runpy
from statistics import median

here = os.path.dirname(os.path.abspath(__file__))
with contextlib.redirect_stdout(io.StringIO()):
    g = runpy.run_path(os.path.join(here, 'analyze.py'))
folders = {f'{p}:{s}': folder for (p, s), (_, folder, _) in g['allmaps'].items()}
fronts = {f'{p}:{s}': front for (p, s), (front, _, _) in g['allmaps'].items()}
for name, lo, hi in [('P0 Nov13-27', '2026-11-13', '2026-11-27'), ('A Nov28-Dec8', '2026-11-28', '2026-12-08'),
                     ('B Dec9-19', '2026-12-09', '2026-12-19'), ('C Dec20-26', '2026-12-20', '2026-12-26')]:
    for kind in ('prototype', 'research', 'grilling'):
        per = []
        total = count = 0
        for d in g['finished']:
            if not (d['stats'] and lo <= g['when'](d) <= hi):
                continue
            m = re.search(rf'^        {kind}:\n(?:            .*\n)*?            cost: ([\d.e-]+)', fronts[d['addr']], re.M)
            if not m:
                continue
            issues = os.path.join(folders[d['addr']], 'issues')
            n = sum(bool(re.search(rf'^type:\s*{kind}\b', open(os.path.join(issues, f), errors='replace').read(), re.M))
                    for f in os.listdir(issues) if f.endswith('.md'))
            if n:
                per.append(float(m[1]) / n)
                total += float(m[1])
                count += n
        if count:
            print(f'{name} | {kind}: designs={len(per)} tickets={count} pooled ${total / count:.2f}/ticket, median per design ${median(per):.2f}')
```

`models_by_group.py`

```python
"""Model, CLI version and per-reply figures of every group, Dec20-26. Args: SPEND_COPY CLAUDE_PROJECTS"""
import glob
import json
import os
import re
import sqlite3
import sys
from collections import Counter, defaultdict
from statistics import mean, median

db = sqlite3.connect(f'file:{sys.argv[1]}?mode=ro', uri=True)
roots = {}
q = """select root, grp, min(day), sum(dollars), count(*), sum(input+output+cache_read+cache_write)
       from record where harness='claude' group by root"""
for root, grp, day, cost, turns, tok in db.execute(q):
    if '2026-12-20' <= day <= '2026-12-26':
        roots[root] = (grp, 'C1 Dec20-21' if day <= '2026-12-21' else 'C2 Dec22-26', cost, turns, tok)
found = {}
for path in glob.glob(os.path.join(sys.argv[2], '*', '*.jsonl')):
    root = os.path.basename(path)[:-6]
    if root not in roots:
        continue
    model = version = None
    calls = set()
    replies = set()
    with open(path, 'rb') as f:
        for line in f:
            if b'"assistant"' not in line:
                continue
            o = json.loads(line)
            if not isinstance(o, dict) or o.get('type') != 'assistant':
                continue
            msg = o.get('message') or {}
            if (msg.get('model') or '<').startswith('<') or not msg.get('usage'):
                continue
            model = model or re.sub(r'claude-|-\d{8}$', '', msg['model'])
            version = version or o.get('version')
            replies.add(msg.get('id'))
            for x in msg.get('content') or []:
                if isinstance(x, dict) and x.get('type') == 'tool_use':
                    calls.add(x.get('id'))
    if model:
        found[root] = (model, version, len(calls), len(replies))

cells = defaultdict(list)
versions = defaultdict(Counter)
for root, (model, version, calls, replies) in found.items():
    grp, span, cost, turns, tok = roots[root]
    cells[(grp, span, model)].append((cost, turns, tok, calls, replies))
    versions[(span, model)][version] += 1
print('group | span | model | n | mean | median | turns/session | $/turn | ktok/turn | main tool calls/reply')
for key, v in sorted(cells.items()):
    turns = sum(x[1] for x in v)
    print(*key, len(v), f'{mean(x[0] for x in v):.2f}', f'{median([x[0] for x in v]):.2f}', f'{turns / len(v):.0f}',
          f'{sum(x[0] for x in v) / turns:.4f}', f'{sum(x[2] for x in v) / turns / 1000:.0f}',
          f'{sum(x[3] for x in v) / sum(x[4] for x in v):.2f}', sep=' | ')
print('\nCLI version of the first reply, by span and model')
for key, c in sorted(versions.items()):
    print(*key, dict(c))
```
