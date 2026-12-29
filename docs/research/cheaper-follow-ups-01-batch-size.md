# How much would bigger Fix batches save?

Research for `gx:cheaper-follow-ups/01`. Run on 2026-12-29 at source commit `06020f5a1`, on the gx
ticket store and local transcripts. No agent or model was run.

Words used here:

- **measured**: read from ticket frontmatter, ticket bodies or transcripts.
- **replayed**: the batch rule run again on the saved inputs.
- **modelled**: a cost formula applied to replayed tickets. Nobody has run these batches.

`-6` means `ready-follow-ups-6`. `f4 w77K` means at most 4 follow-ups and 77,000 work tokens per
ticket (today's defaults, `config/execution_queue.go`).

## Answer

- **Bigger batches save little.** The realistic changes save $2 to $9 on `-6`, which cost $145.41
  (modelled). The widest mixes reach $8 to $16.
- **The token limit is what binds, not the follow-up limit.** Raising only the follow-up limit (6 or
  8) removes 2 of 167 tickets in `-6`.
- **A higher token limit has a known risk and an unmeasured range.** No ticket today holds more than
  76,971 work tokens. Half of the 4 follow-up tickets already pass the 105K fork trigger.
- **A wider relation (parent folder) at today's limits saves about as much as `f6 w120K`** ($4.50 to
  $7 on `-6`), and keeps the ticket size cap.
- **With the 40 ticket cap, joining any waiting epic matters.** Newest epic only would add 27 tickets
  to `-6` ($3.50 to $5.50). Any waiting epic adds none.
- With the 5 minute cache also in place, expect these savings to be about 15% lower (modelled).

## Method and replay fidelity

Inputs, per follow-up:

- Files and work size from its `### From` block in the ticket (`tickets/readyepic/layout.go`,
  `Render`). All 829 blocks have both. A split follow-up uses each part ticket's `files`.
- Harness from the ticket's `judge_harness`.
- Publish time from `cancelled_at` of the follow-up closed as "promoted to ..."
  (`server/judges/ready.go`, `ready`).
- Same cause from the Judge's `submit_result` call in its transcript (`sameCause`). 26 of the 782
  follow-ups have one.

The replay is per real Ready epic, in publish order. For the limit variants it calls
`readybatch.Choose` itself and also a port with extra switches. The two agreed on every step. The
wider relation and "no newer-ticket rule" variants exist only in the port.

Result for today's rule (replayed against real):

| Epic | Real tickets | Identical in replay | Follow-ups in the same group |
| --- | --- | --- | --- |
| 1 to 5 and 7 | 331 | 331 | 480 of 480 |
| 6 | 167 | 161 | 286 of 302 |
| All | 498 | 492 (98.8%) | 766 of 782 (98.0%) |

The 6 differences in `-6` have a known cause. Five follow-ups were published into it and later removed
from it (`gx:follow-ups/2337`, `2524`, `2568`, `2571`, `2593`). The replay does not see them. The first
difference is in ticket 108, which held `2337`.

## 1. Tickets with one follow-up

287 tickets hold one follow-up, 82 of them in `-6` (measured, and the same in the replay).

| Kind | All seven epics | `-6` |
| --- | --- | --- |
| Part of a split follow-up (never joins) | 78 | 37 |
| No related partner in the same epic | 76 | 16 |
| Had a related partner | 133 | 29 |

What stopped the join, for tickets with a related partner. A ticket can have several reasons, one per
partner.

| Reason | All (of 133) | `-6` (of 29) |
| --- | --- | --- |
| 77,000 token limit | 111 | 19 |
| The partner joined another ticket | 52 | 8 |
| The partner's ticket is a split part | 41 | 12 |
| The partner is itself a split follow-up | 34 | 6 |
| A newer related ticket | 20 | 5 |
| 4 follow-up limit | 15 | 13 |
| Different harness | 0 | 0 |

Removing one constraint at a time (replayed, tickets with one follow-up, all epics):

| Change | Singles | `-6` singles |
| --- | --- | --- |
| Today | 287 | 82 |
| Follow-up limit 6 | 287 | 81 |
| Token limit 120K | 229 | 80 |
| No "newer related ticket" rule | 257 | 77 |
| Split parts may take a later follow-up | 243 | 57 |
| Parent folder also relates | 163 | 45 |

- In `-6`, split parts are the largest group of singles. Across all epics, split parts have a median
  size of 36,812 work tokens, and 46% are over half the token limit.

## 2. Higher limits and wider relation

Replayed. "Parent folder" adds a last step: two files relate when their folder or its parent folder
match (the repo root never counts). "Any" joins any open ticket: it is only a ceiling.

| Variant | Tickets (all) | `-6` tickets | `-6` batch sizes (size: count) |
| --- | --- | --- | --- |
| Today, `f4 w77K` | 498 | 167 | 1:82 2:32 3:32 4:21 |
| `f4 w100K` | 435 | 151 | 1:79 2:13 3:15 4:44 |
| `f4 w120K` | 419 | 151 | 1:80 2:15 3:8 4:48 |
| `f4 w150K` | 401 | 148 | 1:78 2:13 3:6 4:51 |
| `f6 w77K` and `f8 w77K` | 496 | 165 | 1:81 2:32 3:31 4:17 5:4 |
| `f6 w100K` | 427 | 145 | 1:79 2:11 3:16 4:23 5:11 6:5 |
| `f6 w120K` | 397 | 135 | 1:75 2:10 3:7 4:17 5:14 6:12 |
| `f6 w150K` | 376 | 131 | 1:75 2:11 3:8 4:4 5:9 6:24 |
| `f8 w100K` | 427 | 145 | 1:79 2:11 3:17 4:22 5:11 6:4 7:1 |
| `f8 w120K` | 397 | 135 | 1:77 2:11 3:6 4:16 5:13 6:6 7:4 8:2 |
| `f8 w150K` | 367 | 126 | 1:74 2:13 3:3 4:6 5:8 6:7 7:9 8:6 |
| `f4 w77K` parent | 410 | 132 | 1:45 2:15 3:37 4:35 |
| `f4 w77K` any | 366 | 124 | 1:37 2:9 3:41 4:37 |
| `f6 w120K` parent | 297 | 101 | 1:43 2:5 3:2 4:13 5:13 6:25 |
| `f6 w120K` any | 255 | 92 | 1:37 3:2 4:9 5:17 6:27 |
| `f8 w150K` parent | 267 | 90 | 1:43 2:5 4:1 5:8 6:9 7:17 8:7 |
| `f8 w150K` any | 219 | 81 | 1:38 5:5 6:13 7:15 8:10 |
| `f4 w77K` no newer rule | 475 | 160 | 1:77 2:25 3:33 4:25 |
| `f4 w77K` split parts join | 474 | 152 | 1:57 2:37 3:37 4:21 |
| `f4 w120K` split parts join | 387 | 132 | 1:51 2:19 3:11 4:51 |

The "newer related ticket" rule keeps build order between related fixes. Removing it saves little and
loses that order.

## 3. Forty tickets per Ready epic

Replayed. The cap counts tickets made from follow-ups. The model assumes the Person queues every
waiting epic at the times the real epics were queued. A full epic's tickets can still take a
follow-up.

| Variant | Tickets (all) | `-6` tickets | Epics (all) | Epics from `-6` |
| --- | --- | --- | --- | --- |
| `f4 w77K`, no cap | 498 | 167 | 7 | 1 |
| `f4 w77K`, newest epic only | 543 | 194 | 17 | 5 |
| `f4 w77K`, any waiting epic | 498 | 167 | 17 | 5 |
| `f4 w77K` parent, newest only | 434 | 147 | 14 | 4 |
| `f4 w77K` parent, any waiting | 410 | 132 | 14 | 4 |
| `f6 w120K`, newest only | 457 | 175 | 14 | 5 |
| `f6 w120K`, any waiting | 397 | 135 | 13 | 4 |
| `f8 w150K`, newest only | 423 | 162 | 14 | 5 |
| `f8 w150K`, any waiting | 367 | 126 | 13 | 4 |

- "Any waiting epic" gives the same tickets as no cap.
- If the Person queues each epic as soon as it is full, "any" behaves like "newest only". The two rows
  are the bounds.

## 4. Cost by batch size and savings

Measured: 485 done Claude follow-up tickets (the other 13 are open). A forked ticket leaves part of its
work to a child ticket (`NNa`), so each child's cost is added to its parent. 38 children, $24.76.

| Batch size | Tickets | Cost per follow-up, all | `-6` | Median, all | Mean work per follow-up |
| --- | --- | --- | --- | --- | --- |
| 1 | 278 | $0.521 | $0.559 | $0.390 | 32K |
| 2 | 118 | $0.350 | $0.386 | $0.316 | 30K |
| 3 | 59 | $0.277 | $0.291 | $0.242 | 23K |
| 4 | 30 | $0.207 | $0.222 | $0.200 | 17K |

Small follow-ups are the ones that get batched, so compare within a size bin (mean work per follow-up,
all epics, ticket count in brackets):

| Work per follow-up | 1 | 2 | 3 | 4 |
| --- | --- | --- | --- | --- |
| under 10K | $0.174 (10) | | | |
| 10K to 15K | $0.219 (28) | $0.160 (5) | $0.140 (2) | $0.119 (2) |
| 15K to 20K | $0.261 (27) | $0.198 (6) | $0.184 (4) | $0.213 (28) |
| 20K to 30K | $0.340 (55) | $0.305 (43) | $0.289 (53) | |
| 30K and over | $0.704 (158) | $0.409 (64) | | |

- Batching is still cheaper at the same size, but by much less than the first table suggests. In the
  20K to 30K bin a batch of 3 is 15% cheaper per follow-up than a single, against 47% uncorrected.
- The top bin is not a fair comparison: many of its singles are split parts (mean $0.70, against $0.41
  for other singles).
- Some cells hold 2 to 6 tickets. Treat them as weak.

**Cost model.** Least squares on the tickets, `cost = a + b × work` and `+ c × follow-ups`. Merging
keeps the work sum, so the saving is about `a` per ticket removed. `a` is $0.13 to $0.21 (all epics or
`-6`). R² is only 0.28 to 0.39. The controlled [batch build benchmark](optimize-triage-12-batch-build.md)
gives a similar $0.15 to $0.16 per ticket removed.

Saving on `-6`, against today's replay (modelled, range over the four linear fits):

| Variant | Tickets removed | Saving |
| --- | --- | --- |
| `f6 w77K`, `f8 w77K` | 2 | $0.30 to $0.40 |
| `f4 w100K`, `f4 w120K` | 16 | $2 to $3.30 |
| `f4 w150K` | 19 | $2.40 to $3.90 |
| `f6 w100K`, `f8 w100K` | 22 | $2.80 to $4.50 |
| `f6 w120K`, `f8 w120K` | 32 | $4.10 to $6.60 |
| `f6 w150K` | 36 | $4.60 to $7.40 |
| `f8 w150K` | 41 | $5.30 to $8.40 |
| `f4 w77K` parent | 35 | $4.50 to $7.20 |
| `f4 w77K` any (ceiling) | 43 | $5.50 to $8.80 |
| `f6 w120K` parent | 66 | $8.50 to $13.50 |
| `f8 w150K` parent | 77 | $9.90 to $15.80 |
| `f4 w77K` split parts join | 15 | $1.90 to $3.10 |
| `f4 w120K` split parts join | 35 | $4.50 to $7.20 |
| `f4 w77K` no newer rule | 7 | $0.90 to $1.40 |
| 40 cap, newest epic only | -27 | -$3.50 to -$5.50 |
| 40 cap, any waiting epic | 0 | $0 |

- Fits with a `work²` term give much larger savings for the higher token limits (up to $80 on `-6`,
  and over $100 with the parent folder too). I do not trust them. Their curve bends down because measured cost is flat from 50K to 80K of work, and they
  extrapolate that past 77K, where there is no ticket at all.
- The model prices a merge of loosely related follow-ups the same as a merge of closely related ones.
  For "parent" and "any" this is likely too kind.

## 5. Signs that bigger batches do worse

Measured, done Claude follow-up tickets:

| Batch size | 1 | 2 | 3 | 4 |
| --- | --- | --- | --- | --- |
| Median actual context | 63K | 86K | 97K | 104K |
| Over 105K (the fork trigger today) | 13% | 25% | 41% | 50% |
| Over 120K | 6% | 10% | 19% | 17% |
| Over 130K (smart zone) | 4% | 2% | 7% | 3% |
| Tickets with a child (fork or follow-on) | 9 of 278 | 10 of 118 | 10 of 59 | 4 of 30 |
| Child cost per follow-up | $0.030 | $0.026 | $0.034 | $0.021 |
| Tickets with 2 or more sessions | 0 | 0 | 0 | 0 |
| Review items per follow-up | 0.23 | 0.14 | 0.10 | 0.12 |

- **Context grows with batch size.** This is the one clear signal. Forks are somewhat more common at 3
  and 4.
- **No sign of worse code.** Review items per follow-up do not rise. They are the Spec and Quality raw
  findings that name a ticket, in the reviews of epics 1, 2, 5 and 6. Per ticket they rise from 0.23
  to 0.46. The numbers are small and many Quality findings name no ticket.
- The fork trigger in `skills/gx-implement/SKILL.md` changed during the period, so the 105K row shows
  today's line, not the line each ticket ran under.
- **Modelled**: the actual context rises about 0.9 tokens per work token between the 10K and 70K bins.
  A 100K ticket would then average about 125K, and a 120K ticket about 140K. Both pass the trigger.
  A higher token limit would likely buy forks, not one bigger session.

## Cache and epic size measurements

The caller's three scripts, run again. Results match the map's Notes, except where said.

`sizes.py`:

| Epic | Implement tickets | Total | Follow-ups | Batch sizes (size: count) |
| --- | --- | --- | --- | --- |
| 1 | 103 | $83.67 | 109 | 1:54 2:24 3:6 |
| 2 | 99 | $59.77 | 130 | 1:58 2:34 3:3 |
| 3 | 72 | $42.53 | 101 | 1:40 2:18 3:9 4:1 |
| 4 | 32 | $18.48 | 53 | 1:16 2:5 3:5 4:3 |
| 5 | 45 | $29.97 | 69 | 1:28 2:4 3:6 4:4 |
| 6 | 189 | $145.41 | 302 | 1:82 2:33 3:30 4:22 |
| 7 (not queued) | 13 | $0.00 | 17 | 1:9 2:4 |

`ttl.py <root> 2026-12-10`:

```
group | tickets | cost | write saving | expiry penalty | net | pauses>5m | tickets worse | worst loss
other epics | 1150 | 766.04 | 123.44 | 27.08 | 96.36 | 157 | 102 | 1.02
ready-follow-ups-3 | 72 | 34.51 | 5.91 | 0.44 | 5.47 | 3 | 3 | 0.08
ready-follow-ups-4 | 32 | 13.24 | 2.35 | 0.37 | 1.98 | 2 | 2 | 0.07
ready-follow-ups-5 | 45 | 23.71 | 3.95 | 0.58 | 3.37 | 3 | 3 | 0.11
ready-follow-ups-6 | 189 | 120.08 | 21.68 | 3.19 | 18.49 | 16 | 12 | 0.28
tickets with no transcript: 30
```

`warmstart.py <root> 2026-12-10`:

```
implement sessions 1488 median first read 11104 median first write 19791 share with a zero read 0.01
part sessions 639 median first read 8226 median first write 14583 share with a zero read 0.22
implement starts with another implement call in the 5 minutes before: 1364 without: 124
extra start cost with 5m: likely $3.06, upper bound $39.69
```

Differences from the map:

- Cache model: 1,488 tickets now, not 1,487. The sums are the same: $957.58, $157.33 saved, $31.66
  lost, about $122.60 net, 122 tickets worse, $1.02 at worst.
- The `-6` penalty is $3.19. The map says $3.30.
- "82 singles at $0.51, then $0.37, $0.26, $0.19" leaves out the fork children. With them it is $0.56,
  $0.39, $0.29, $0.22.
- `-6` has 15 child tickets, $10.68 in total, that carry follow-up work under their own address. Its
  other 7 non-follow-up implement tickets are the review's fixes ($3.01 in the map).

Errors and soft spots in the scripts. None changes a conclusion.

- `sizes.py`: a split follow-up counts once in "follow-ups" and once per part in "batch sizes" (302
  against a sum of 326 in `-6`). Its "implement" cost mixes follow-up, fork and review fix tickets.
- `ttl.py`: it measures a pause from the last line of one reply to the first line of the next, not from
  request to request. It assumes a pause over 5 minutes loses the whole cached read, and does not
  except pauses over 1 hour. The last two make the penalty too high.
- `ttl.py`: its Opus and Haiku prices differ from `ralphloop/metrics/pricing.go`. This has almost no
  effect: implement tickets since Dec 10 used Sonnet ($956.75), Haiku ($0.83) and Codex ($18.66, no
  Claude transcript).
- `warmstart.py`: "warm" ignores the model and project of the earlier call, so it can be too kind. It
  ignores calls from other ticket types, which is too strict. The $39.69 upper bound holds.

## Unknown and limits

- Nothing above 77,000 work tokens or 4 follow-ups was ever built. Cost and quality there are unknown.
- The replay holds Judge results fixed. A Judge might size or route a follow-up differently.
- Ready epic review cost is left out. It was about the same per ticket in three epics (map), so fewer
  tickets may lower it a little.
- Follow-ups removed from an epic are not replayed.
- Whether loosely related follow-ups (parent folder) save as much as closely related ones is not
  measured here. The benchmark's one loosely related group still saved about 31%, but its batch of 4
  passed 130K of context.

## Probe commands

Setup. `ROOT` is the output of `gx tickets root`. `REPO` is a gx checkout at `06020f5a1`. `WORK` is an
empty folder that holds the scripts below. Put `main.go` in `$REPO/zz_replay/` (not committed).

```bash
ROOT="$(gx tickets root)"
python3 -I "$WORK/sizes.py" "$ROOT"
python3 -I "$WORK/ttl.py" "$ROOT" 2026-12-10
python3 -I "$WORK/warmstart.py" "$ROOT" 2026-12-10
python3 -I "$WORK/extract.py" "$ROOT" "$WORK/data.json"
cd "$REPO"
go run ./zz_replay "$WORK/data.json" "$WORK/replay.json"
python3 -I "$WORK/analyze.py" "$WORK/data.json" "$WORK/replay.json"
python3 -I "$WORK/more.py" "$WORK/data.json" "$WORK/replay.json"
python3 -I "$WORK/models.py" "$ROOT" 2026-12-10
```

The ticket store and transcripts keep changing, so later runs will count more tickets.

### sizes.py

```python
"""Per ready epic: tickets, follow-ups, cost by type, days open, and follow-up origins."""
import collections, glob, os, re, sys

ROOT = sys.argv[1]


def parse(path):
    text = open(path, encoding="utf-8").read()
    m = re.match(r"---\n(.*?)\n---", text, re.S)
    return (m.group(1) if m else ""), text


def field(fm, k):
    m = re.search(rf"^{k}: (.*)$", fm, re.M)
    return m.group(1).strip() if m else ""


def listing(fm, k):
    m = re.search(rf"^{k}:(.*)\n((?:    - .*\n?)*)", fm + "\n", re.M)
    if not m:
        return []
    one = m.group(1).strip()
    return [one] if one else re.findall(r"- (.*)", m.group(2))


for epic in sorted(glob.glob(ROOT + "/ready-follow-ups*") + glob.glob(ROOT + "/.archive/ready-follow-ups*")):
    efm, _ = parse(epic + "/ticket.md")
    costs, count = collections.Counter(), collections.Counter()
    fus, sizes, days = [], collections.Counter(), collections.Counter()
    for f in glob.glob(epic + "/issues/*.md"):
        fm, _ = parse(f)
        t = field(fm, "type")
        count[t] += 1
        costs[t] += float(field(fm, "actual_cost") or 0)
        o = [x for x in listing(fm, "original_address") if ":follow-ups/" in x]
        if t == "implement" and o:
            fus += o
            sizes[len(o)] += 1
            days[field(fm, "created_at")[:10]] += 1
    print(os.path.basename(epic), "created", field(efm, "created_at")[:16], "queued", field(efm, "queued_at")[:16])
    print("  tickets", dict(count), "total $%.2f" % sum(costs.values()), {k: round(v, 2) for k, v in costs.items()})
    print("  follow-ups", len(set(fus)), "batch sizes", dict(sorted(sizes.items())))
    print("  tickets created per day", dict(sorted(days.items())))
```

### ttl.py

```python
"""Model the 5-minute cache for finished Claude implement tickets.

Per API call (deduplicated by message id + request id):
  saving  = 1h cache-write tokens * (4.00 - 2.50) per million (scaled by model input price)
  penalty = when the pause since the previous call in the same transcript is > 5 min,
            cache-read tokens are written again: * (1.25 - 0.10) * input price
"""
import collections, datetime, glob, json, os, re, sys

ROOT = sys.argv[1]
HOME = os.path.expanduser("~/.claude/projects")
SINCE = sys.argv[2] if len(sys.argv) > 2 else "2026-12-10"
PRICE = {"sonnet": 2.0, "opus": 5.0, "haiku": 1.0}

index = {}
for p in glob.glob(HOME + "/*/*.jsonl"):
    index[os.path.basename(p)[:-6]] = p


def front(path):
    text = open(path, encoding="utf-8").read()
    m = re.match(r"---\n(.*?)\n---", text, re.S)
    return m.group(1) if m else ""


def ts(s):
    return datetime.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()


def calls(path):
    seen = {}
    for line in open(path, encoding="utf-8"):
        if '"usage"' not in line:
            continue
        try:
            d = json.loads(line)
        except ValueError:
            continue
        m = d.get("message") or {}
        u = m.get("usage")
        if d.get("type") != "assistant" or not u or not d.get("timestamp"):
            continue
        k = (m.get("id"), d.get("requestId"))
        t = ts(d["timestamp"])
        if k in seen:
            seen[k]["last"] = t
            continue
        cc = u.get("cache_creation") or {}
        seen[k] = {
            "t": t, "last": t, "model": m.get("model", ""),
            "w1h": cc.get("ephemeral_1h_input_tokens", 0),
            "w5m": cc.get("ephemeral_5m_input_tokens", 0),
            "read": u.get("cache_read_input_tokens", 0),
        }
    return sorted(seen.values(), key=lambda c: c["t"])


agg = collections.defaultdict(lambda: collections.Counter())
missing = 0
for epic in glob.glob(ROOT + "/*") + glob.glob(ROOT + "/.archive/*"):
    name = os.path.basename(epic)
    for f in glob.glob(epic + "/issues/*.md"):
        fm = front(f)
        if not re.search(r"^type: implement$", fm, re.M):
            continue
        done = re.search(r"^done_at: (\S+)", fm, re.M)
        if not done or done.group(1) < SINCE:
            continue
        ids = re.findall(r"^    - ([0-9a-f-]{36})$", fm, re.M)
        cost = re.search(r"^actual_cost: (\S+)", fm, re.M)
        group = name if name.startswith("ready-follow-ups") else "other epics"
        a = agg[group]
        found = False
        save = pen = 0.0
        for sid in ids:
            p = index.get(sid)
            if not p:
                continue
            found = True
            for tp in [p] + glob.glob(p[:-6] + "/subagents/*.jsonl"):
                prev = None
                for c in calls(tp):
                    price = next((v for k, v in PRICE.items() if k in c["model"]), 0)
                    save += c["w1h"] * (2.0 - 1.25) * price / 1e6
                    if prev is not None and c["t"] - prev > 300:
                        pen += c["read"] * (1.25 - 0.10) * price / 1e6
                        a["pauses"] += 1
                    prev = c["last"]
        if not found:
            missing += 1
            continue
        a["tickets"] += 1
        a["cost"] += float(cost.group(1)) if cost else 0
        a["save"] += save
        a["pen"] += pen
        a["worse"] += pen > save
        a["worst_loss"] = max(a["worst_loss"], pen - save)

print("group | tickets | cost | write saving | expiry penalty | net | pauses>5m | tickets worse | worst loss")
for g in sorted(agg):
    a = agg[g]
    print(g, a["tickets"], *(round(x, 2) for x in (a["cost"], a["save"], a["pen"], a["save"] - a["pen"])),
          a["pauses"], a["worse"], round(a["worst_loss"], 2), sep=" | ")
print("tickets with no transcript:", missing)
```

### warmstart.py

```python
"""How much of a ticket's first call is read from cache, and would a 5-minute cache still have it?

implement: first-call cache reads, and whether any other implement session made a call in the 5 minutes before.
verify parts (already on 5m since Dec 10): the first-call reads they really get.
"""
import datetime, glob, json, os, re, statistics as st, sys, bisect

ROOT, SINCE = sys.argv[1], sys.argv[2]
index = {os.path.basename(p)[:-6]: p for p in glob.glob(os.path.expanduser("~/.claude/projects") + "/*/*.jsonl")}


def ts(s):
    return datetime.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()


def usage_calls(path):
    seen = {}
    for line in open(path, encoding="utf-8"):
        if '"usage"' not in line:
            continue
        try:
            d = json.loads(line)
        except ValueError:
            continue
        m = d.get("message") or {}
        if d.get("type") != "assistant" or not m.get("usage") or not d.get("timestamp"):
            continue
        seen.setdefault((m.get("id"), d.get("requestId")), (ts(d["timestamp"]), m["usage"], m.get("model", "")))
    return sorted(seen.values(), key=lambda c: c[0])


firsts = {"implement": [], "part": []}
allcalls = []  # (time, session)
for f in glob.glob(ROOT + "/*/issues/*.md") + glob.glob(ROOT + "/.archive/*/issues/*.md"):
    text = open(f, encoding="utf-8").read()
    m = re.match(r"---\n(.*?)\n---", text, re.S)
    fm = m.group(1) if m else ""
    done = re.search(r"^done_at: (\S+)", fm, re.M)
    if not done or done.group(1) < SINCE:
        continue
    if re.search(r"^type: implement$", fm, re.M):
        kind = "implement"
    elif re.search(r"^type: verify$", fm, re.M) and re.search(r"^Role: part$", text, re.M):
        kind = "part"
    else:
        continue
    for sid in re.findall(r"^    - ([0-9a-f-]{36})$", fm, re.M):
        if sid not in index:
            continue
        cs = usage_calls(index[sid])
        if not cs:
            continue
        t, u, model = cs[0]
        firsts[kind].append((t, sid, u.get("cache_read_input_tokens", 0), u.get("cache_creation_input_tokens", 0), model))
        if kind == "implement":
            allcalls += [(c[0], sid) for c in cs]

allcalls.sort()
times = [c[0] for c in allcalls]
for kind, rows in firsts.items():
    reads = [r[2] for r in rows]
    print(kind, "sessions", len(rows), "median first read", int(st.median(reads)), "median first write",
          int(st.median([r[3] for r in rows])), "share with a zero read %.2f" % (sum(r == 0 for r in reads) / len(reads)))

warm = cold = 0
lost = total = 0.0
for t, sid, read, _, _ in firsts["implement"]:
    i = bisect.bisect_left(times, t)
    is_warm = False
    while i > 0 and times[i - 1] > t - 300:
        i -= 1
        if allcalls[i][1] != sid:
            is_warm = True
            break
    price = read * (2.50 - 0.10) / 1e6
    total += price
    if is_warm:
        warm += 1
    else:
        cold += 1
        lost += price
print("implement starts with another implement call in the 5 minutes before:", warm, "without:", cold)
print("extra start cost with 5m: likely $%.2f, upper bound $%.2f" % (lost, total))
```

### extract.py

```python
"""Read the ready epics of a gx ticket store into one JSON file for the batching replay.

usage: extract.py <ticket root> <out.json> [project]

Per ticket: frontmatter, body "Follow-ups" blocks, and code review mentions.
Per follow-up: publish time (when its backlog ticket was closed as promoted) and the
Judge's sameCause (from the Judge's submit_result call in the Claude or Codex transcripts).
"""
import collections, glob, json, os, re, sys

ROOT, OUT = sys.argv[1], sys.argv[2]
PROJECT = sys.argv[3] if len(sys.argv) > 3 else "gx"
CLAUDE = os.path.expanduser("~/.claude/projects")
JUDGES = os.path.expanduser("~/.local/state/gx/judges")


def parse(path):
    text = open(path, encoding="utf-8").read()
    m = re.match(r"---\n(.*?)\n---\n", text, re.S)
    return (m.group(1) if m else ""), (text[m.end():] if m else text)


def field(fm, k):
    m = re.search(rf"^{k}: (.*)$", fm, re.M)
    return m.group(1).strip().strip('"') if m else ""


def listing(fm, k):
    m = re.search(rf"^{k}:(.*)\n((?:    - .*\n?)*)", fm + "\n", re.M)
    if not m:
        return []
    one = m.group(1).strip()
    return [one] if one else [x.strip() for x in re.findall(r"- (.*)", m.group(2))]


def members(body):
    """Mirror of readyepic.Members plus the Size and Files lines."""
    out, fenced, section, evidence = [], False, "", False
    for line in body.split("\n"):
        if line.strip().startswith("```"):
            fenced = not fenced
        if fenced:
            continue
        if line.startswith("## "):
            section = line[3:].strip()
            continue
        if section != "Follow-ups":
            continue
        if line.startswith("### From "):
            out.append({"address": line[9:].strip(), "plain": 0, "work": 0, "files": [], "title": ""})
            evidence = False
        elif not out or evidence:
            continue
        elif line.strip() == "#### Evidence":
            evidence = True
        elif line.startswith("- Size: "):
            m = re.match(r"- Size: (\d+) plain, (\d+) work", line)
            if m:
                out[-1]["plain"], out[-1]["work"] = int(m.group(1)), int(m.group(2))
        elif line.startswith("- Files: "):
            out[-1]["files"] = line[9:].split(", ")
        elif line.startswith("- Title: "):
            out[-1]["title"] = line[9:].strip()
    return out


dirs = sorted(glob.glob(ROOT + "/*") + glob.glob(ROOT + "/.archive/*"))
epics, tickets, promoted = [], [], []
for d in dirs:
    name = os.path.basename(d)
    ready = re.fullmatch(r"ready-follow-ups(-\d+)?", name)
    if ready and os.path.exists(d + "/ticket.md"):
        efm, _ = parse(d + "/ticket.md")
        epics.append({"name": name, "created": field(efm, "created_at"), "queued": field(efm, "queued_at")})
    for f in sorted(glob.glob(d + "/issues/*.md")):
        fm, body = parse(f)
        if ready:
            tid = field(fm, "id")
            costs = re.search(r"^model_costs:\n((?:    .*\n?)*)", fm + "\n", re.M)
            tickets.append({
                "epic": name, "id": tid, "type": field(fm, "type"), "status": field(fm, "status"),
                "origins": listing(fm, "original_address"), "files": listing(fm, "files"),
                "window": int(field(fm, "expected_context_window") or 0),
                "actual": int(field(fm, "actual_context_window") or 0),
                "cost": float(field(fm, "actual_cost") or 0),
                "harness": field(fm, "judge_harness"), "created": field(fm, "created_at"),
                "done": field(fm, "done_at"), "sessions": listing(fm, "session_ids"),
                "parent": field(fm, "parent"), "elapsed": int(field(fm, "elapsed_time") or 0),
                "friction": re.search(r"^friction:(.*(?:\n    .*)*)", fm, re.M).group(1).strip()
                if re.search(r"^friction:", fm, re.M) else "",
                "models": re.findall(r"^    (\S+): ", costs.group(1), re.M) if costs else [],
                "launches": len(re.findall(r"claimed_at:", fm.split("launch:", 1)[1])) if "launch:" in fm else 0,
                "members": members(body), "body_len": len(body),
                "summaries": body.split("## Iteration summaries", 1)[1] if "## Iteration summaries" in body else "",
                "review": body if field(fm, "type") == "code-review" else "",
            })
        m = re.search(r"^- note: promoted to (.*gx:ready-follow-ups.*)$", body, re.M)
        if m:
            orig = re.search(r"^- original: (\S+)", body, re.M)
            promoted.append({
                "address": orig.group(1) if orig else field(fm, "original_address"),
                "at": field(fm, "cancelled_at") or field(fm, "done_at"),
                "targets": [t.strip() for t in m.group(1).split(",")],
                "judge": field(fm, "current_judge"),
            })

# Judge one-off -> sameCause of its last ready submit_result.
cause = {}
for d in glob.glob(f"{CLAUDE}/*-{PROJECT}-one-offs-item-*"):
    n = d.rsplit("-", 1)[1]
    for p in sorted(glob.glob(d + "/*.jsonl"), key=os.path.getmtime):
        for line in open(p, encoding="utf-8", errors="replace"):
            if "submit_result" not in line or '"tool_use"' not in line:
                continue
            for c in (json.loads(line).get("message") or {}).get("content") or []:
                if isinstance(c, dict) and c.get("type") == "tool_use" and c.get("name", "").endswith("submit_result"):
                    if c["input"].get("result") == "ready":
                        cause[n] = c["input"].get("sameCause") or ""
codex_found = 0
for d in glob.glob(f"{JUDGES}/{PROJECT}%3Aone-offs%2F*.codex"):
    n = d.rsplit("%2F", 1)[1].split(".")[0]
    for p in sorted(glob.glob(d + "/sessions/**/*.jsonl", recursive=True)):
        for line in open(p, encoding="utf-8", errors="replace"):
            if "submit_result" not in line:
                continue
            pay = json.loads(line).get("payload") or {}
            raw = None
            if pay.get("type") == "function_call" and pay.get("name", "").endswith("submit_result"):
                raw = json.loads(pay.get("arguments") or "{}")
            elif pay.get("type") == "mcp_tool_call_end" and (pay.get("invocation") or {}).get("tool") == "submit_result":
                raw = pay["invocation"].get("arguments")
            if raw and raw.get("result") == "ready":
                cause[n] = raw.get("sameCause") or ""
                codex_found += 1
for p in promoted:
    n = p["judge"].rsplit("/", 1)[-1] if p["judge"] else ""
    p["cause_known"] = n in cause
    p["cause"] = cause.get(n, "")

json.dump({"epics": epics, "tickets": tickets, "promoted": promoted}, open(OUT, "w"))
fu = [t for t in tickets if t["type"] == "implement" and any(":follow-ups/" in o for o in t["origins"])]
print("epics", len(epics), "tickets", len(tickets), "follow-up tickets", len(fu))
print("origin epics", collections.Counter(o.split("/")[0] for t in tickets for o in t["origins"]))
print("member blocks", sum(len(t["members"]) for t in fu), "without Size", sum(not m["work"] for t in fu for m in t["members"]),
      "without Files", sum(not m["files"] for t in fu for m in t["members"]))
print("tickets where members != origins", sum([m["address"] for m in t["members"]] != t["origins"] for t in fu))
print("promoted records", len(promoted), "cause known", sum(p["cause_known"] for p in promoted),
      "non-empty cause", sum(bool(p["cause"]) for p in promoted), "codex submits", codex_found)
```

### zz_replay/main.go

```go
// Command zz_replay replays the Fix batch rule over the follow-ups of the ready epics.
//
// usage: go run ./zz_replay <data.json from extract.py> <out.json>
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/elentok/gx/tickets/readybatch"
)

type member struct {
	Address     string
	Plain, Work int
	Files       []string
}

type ticket struct {
	Epic, ID, Type, Harness, Created string
	Origins, Files                   []string
	Members                          []member
}

type data struct {
	Epics    []struct{ Name, Created, Queued string }
	Tickets  []ticket
	Promoted []struct {
		Address, At, Cause string
		Targets            []string
	}
}

type part struct {
	files []string
	work  int
	real  string // the real ticket, epic/id
}

type follow struct {
	epic, address, harness, cause string
	at                            time.Time
	causeSet                      []string
	parts                         []part
}

type cand struct {
	follows []string // follow-up addresses
	files   []string
	work    int
	harness string
	noJoin  bool
	seq     int
	epic    int // replayed epic number
}

type variant struct {
	name                 string
	maxF, maxW           int
	wide                 string // "", "parent", "any"
	noBlock              bool
	splitJoin            bool // parts of a split follow-up may take a later one
	cap                  int
	anyEpic              bool
}

func folders(files []string, up bool) []string {
	var out []string
	for _, f := range files {
		d := path.Dir(f)
		if d == "." {
			continue
		}
		out = append(out, d)
		if p := path.Dir(d); up && p != "." {
			out = append(out, p)
		}
	}
	return out
}

func overlap(a, b []string) bool {
	return slices.ContainsFunc(a, func(x string) bool { return slices.Contains(b, x) })
}

func sameCause(f follow, c cand) bool { return overlap(f.causeSet, c.follows) }
func sameFile(f follow, c cand) bool  { return overlap(f.parts[0].files, c.files) }
func sameFolder(f follow, c cand) bool {
	return overlap(folders(f.parts[0].files, false), folders(c.files, false))
}

func relations(v variant, f follow) []func(cand) bool {
	rel := []func(cand) bool{
		func(c cand) bool { return sameCause(f, c) },
		func(c cand) bool { return sameFile(f, c) },
		func(c cand) bool { return sameFolder(f, c) },
	}
	if v.wide == "parent" || v.wide == "any" {
		rel = append(rel, func(c cand) bool {
			return overlap(folders(f.parts[0].files, true), folders(c.files, true))
		})
	}
	if v.wide == "any" {
		rel = append(rel, func(cand) bool { return true })
	}
	return rel
}

// reasons says why f cannot take c, leaving the "newer related" rule aside.
func reasons(v variant, f follow, c cand) []string {
	var out []string
	if c.noJoin {
		out = append(out, "split")
	}
	if c.harness != f.harness {
		out = append(out, "harness")
	}
	if len(c.follows)+1 > v.maxF {
		out = append(out, "count")
	}
	if c.work+f.parts[0].work > v.maxW {
		out = append(out, "tokens")
	}
	return out
}

// blocked: cands are in creation order, so "newer" is a later index.
func blocked(f follow, cands []cand, i int) bool {
	for j := i + 1; j < len(cands); j++ {
		if sameCause(f, cands[j]) || sameFile(f, cands[j]) {
			return true
		}
	}
	return false
}

// choose ports readybatch.Choose and adds the variant switches.
func choose(v variant, f follow, cands []cand) (int, bool) {
	for _, related := range relations(v, f) {
		for i, c := range cands {
			if !related(c) || len(reasons(v, f, c)) > 0 {
				continue
			}
			if v.noBlock || !blocked(f, cands, i) {
				return i, true
			}
		}
	}
	return 0, false
}

// real calls the product's Choose with the same inputs.
func real(v variant, f follow, cands []cand) (int, bool) {
	cause := ""
	if len(f.causeSet) > 0 {
		cause = "cause"
	}
	rc := make([]readybatch.Candidate, len(cands))
	for i, c := range cands {
		var addr []string
		if sameCause(f, c) {
			addr = []string{"cause"}
		}
		rc[i] = readybatch.Candidate{
			Addresses: addr, Created: time.Unix(int64(c.seq), 0), FollowUps: len(c.follows),
			Work: c.work, Harness: c.harness, Files: c.files, NoJoin: c.noJoin,
		}
	}
	return readybatch.Choose(
		readybatch.Follow{Cause: cause, Files: f.parts[0].files, Work: f.parts[0].work, Harness: f.harness},
		readybatch.Limits{MaxFollowUps: v.maxF, MaxWork: v.maxW}, rc)
}

type outTicket struct {
	Window  string // the real epic whose follow-ups these are
	Epic    int
	Follows []string
	Work    int
	Split   bool
}

type result struct {
	Name       string
	Tickets    []outTicket
	Epics      map[string]int // per window
	Mismatches int            // choose against readybatch.Choose
}

type single struct {
	Epic, Address            string
	Split, Related           bool
	OwnReasons, LaterReasons []string
}

func main() {
	raw, err := os.ReadFile(os.Args[1])
	check(err)
	var d data
	check(json.Unmarshal(raw, &d))

	follows, fallback := load(d)
	windows := []string{}
	for _, e := range d.Epics {
		windows = append(windows, e.Name)
	}
	sort.Slice(windows, func(a, b int) bool { return len(windows[a]) < len(windows[b]) || len(windows[a]) == len(windows[b]) && windows[a] < windows[b] })

	base := variant{name: "today", maxF: 4, maxW: 77000}
	with := func(name string, edit func(*variant)) variant {
		v := base
		v.name = name
		edit(&v)
		return v
	}
	variants := []variant{base}
	for _, f := range []int{4, 6, 8} {
		for _, w := range []int{77000, 100000, 120000, 150000} {
			if f == 4 && w == 77000 {
				continue
			}
			variants = append(variants, with(fmt.Sprintf("f%d w%dK", f, w/1000), func(v *variant) { v.maxF, v.maxW = f, w }))
		}
	}
	for _, l := range [][2]int{{4, 77000}, {6, 120000}, {8, 150000}} {
		tag := fmt.Sprintf("f%d w%dK", l[0], l[1]/1000)
		for _, wide := range []string{"parent", "any"} {
			variants = append(variants, with(tag+" "+wide, func(v *variant) { v.maxF, v.maxW, v.wide = l[0], l[1], wide }))
		}
		variants = append(variants, with(tag+" noblock", func(v *variant) { v.maxF, v.maxW, v.noBlock = l[0], l[1], true }))
		for _, any := range []bool{false, true} {
			for _, wide := range []string{"", "parent"} {
				n := tag + " cap40 newest"
				if any {
					n = tag + " cap40 anyepic"
				}
				if wide != "" {
					n += " " + wide
				}
				variants = append(variants, with(n, func(v *variant) { v.maxF, v.maxW, v.cap, v.anyEpic, v.wide = l[0], l[1], 40, any, wide }))
			}
		}
	}

	variants = append(variants,
		with("f4 w77K splitjoin", func(v *variant) { v.splitJoin = true }),
		with("f4 w120K splitjoin", func(v *variant) { v.maxW, v.splitJoin = 120000, true }))

	var results []result
	var singles []single
	for _, v := range variants {
		res := result{Name: v.name, Epics: map[string]int{}}
		for _, w := range windows {
			var fs []follow
			for _, f := range follows {
				if f.epic == w {
					fs = append(fs, f)
				}
			}
			cands, mism, rejected := replay(v, fs)
			res.Mismatches += mism
			for _, c := range cands {
				res.Tickets = append(res.Tickets, outTicket{Window: w, Epic: c.epic, Follows: c.follows, Work: c.work, Split: c.noJoin})
				res.Epics[w] = max(res.Epics[w], c.epic+1)
			}
			if v.name == "today" {
				singles = append(singles, explain(v, w, fs, cands, rejected)...)
			}
		}
		results = append(results, res)
	}

	out, err := json.Marshal(map[string]any{"results": results, "singles": singles})
	check(err)
	check(os.WriteFile(os.Args[2], out, 0o644))
	causes := 0
	for _, f := range follows {
		if f.cause != "" {
			causes++
		}
	}
	fmt.Println("follow-ups", len(follows), "publish time from ticket created_at", fallback, "with a cause", causes, "variants", len(variants))
	for _, r := range results {
		if r.Mismatches > 0 && (r.Name == "today" || strings.HasPrefix(r.Name, "f")) {
			fmt.Println("port differs from readybatch.Choose", r.Name, r.Mismatches)
		}
	}
}

func replay(v variant, fs []follow) (cands []cand, mismatches int, rejected map[string][]string) {
	rejected = map[string][]string{}
	epic, inEpic, seq := 0, 0, 0
	for _, f := range fs {
		var open []cand
		var at []int
		for i, c := range cands {
			if v.anyEpic || c.epic == epic {
				open = append(open, c)
				at = append(at, i)
			}
		}
		if len(f.parts) == 1 {
			i, ok := choose(v, f, open)
			// Only plain variants have a product counterpart.
			if v.wide == "" && !v.noBlock {
				if ri, rok := real(v, f, open); rok != ok || (ok && ri != i) {
					mismatches++
				}
			}
			// Why each related ticket was refused.
			for j, c := range open {
				if !sameCause(f, c) && !sameFile(f, c) && !sameFolder(f, c) {
					continue
				}
				why := reasons(v, f, c)
				if len(why) == 0 && blocked(f, open, j) {
					why = []string{"newer"}
				}
				rejected[f.address] = append(rejected[f.address], why...)
			}
			if ok {
				c := &cands[at[i]]
				c.follows = append(c.follows, f.address)
				c.work += f.parts[0].work
				for _, file := range f.parts[0].files {
					if !slices.Contains(c.files, file) {
						c.files = append(c.files, file)
					}
				}
				continue
			}
		}
		if v.cap > 0 && inEpic > 0 && inEpic+len(f.parts) > v.cap {
			epic, inEpic = epic+1, 0
		}
		for _, p := range f.parts {
			seq++
			inEpic++
			cands = append(cands, cand{
				follows: []string{f.address}, files: slices.Clone(p.files), work: p.work,
				harness: f.harness, noJoin: len(f.parts) > 1 && !v.splitJoin, seq: seq, epic: epic,
			})
		}
	}
	return cands, mismatches, rejected
}

// explain says, for each ticket left with one follow-up, what kept others away.
func explain(v variant, w string, fs []follow, cands []cand, rejected map[string][]string) []single {
	by := map[string]follow{}
	for _, f := range fs {
		by[f.address] = f
	}
	var out []single
	for _, c := range cands {
		if len(c.follows) != 1 {
			continue
		}
		me := by[c.follows[0]]
		s := single{Epic: w, Address: me.address, Split: c.noJoin, OwnReasons: uniq(rejected[me.address])}
		var later []string
		for _, g := range fs {
			if g.address == me.address {
				continue
			}
			asCand := c
			related := sameCause(g, asCand) || sameFile(g, asCand) || sameFolder(g, asCand)
			// The partner may also be the older side: me joining g's work.
			for _, p := range g.parts {
				if overlap(me.causeSet, []string{g.address}) || overlap(c.files, p.files) ||
					overlap(folders(c.files, false), folders(p.files, false)) {
					related = true
				}
			}
			if !related {
				continue
			}
			s.Related = true
			if !g.at.After(me.at) {
				continue
			}
			if len(g.parts) > 1 {
				later = append(later, "partner-split")
				continue
			}
			why := reasons(v, g, asCand)
			if len(why) == 0 {
				// It fitted as far as the final state says, yet went elsewhere.
				why = []string{"partner-went-elsewhere"}
			}
			later = append(later, why...)
		}
		s.LaterReasons = uniq(later)
		out = append(out, s)
	}
	return out
}

func uniq(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return slices.Compact(out)
}

func load(d data) (follows []follow, fallback int) {
	byReal := map[string]ticket{}
	sameOrigins := map[string]int{}
	for _, t := range d.Tickets {
		byReal[t.Epic+"/"+t.ID] = t
		if len(t.Origins) > 0 {
			sameOrigins[t.Epic+"|"+strings.Join(t.Origins, ",")]++
		}
	}
	index := map[string]int{}
	for _, t := range d.Tickets {
		if t.Type != "implement" || !slices.ContainsFunc(t.Origins, func(o string) bool { return strings.Contains(o, ":follow-ups/") }) {
			continue
		}
		split := sameOrigins[t.Epic+"|"+strings.Join(t.Origins, ",")] > 1
		for _, m := range t.Members {
			key := t.Epic + "|" + m.Address
			p := part{files: m.Files, work: m.Work, real: t.Epic + "/" + t.ID}
			if split {
				p.files = t.Files
			}
			if i, ok := index[key]; ok {
				follows[i].parts = append(follows[i].parts, p)
				continue
			}
			f := follow{epic: t.Epic, address: m.Address, harness: t.Harness, parts: []part{p}}
			for _, pr := range d.Promoted {
				if pr.Address == m.Address && slices.ContainsFunc(pr.Targets, func(x string) bool { return strings.HasPrefix(x, "gx:"+t.Epic+"/") }) {
					f.at, f.cause = parseTime(pr.At), pr.Cause
				}
			}
			if f.at.IsZero() {
				f.at = parseTime(t.Created)
				fallback++
			}
			index[key] = len(follows)
			follows = append(follows, f)
		}
	}
	sort.SliceStable(follows, func(a, b int) bool { return follows[a].at.Before(follows[b].at) })
	for i, f := range follows {
		if f.cause == "" {
			continue
		}
		// A cause names an older ready ticket: any of its follow-ups stands for it.
		set := []string{f.cause}
		if t, ok := byReal[strings.TrimPrefix(f.cause, "gx:")]; ok {
			for _, m := range t.Members {
				if m.Address != f.address {
					set = append(set, m.Address)
				}
			}
		}
		follows[i].causeSet = set
	}
	return follows, fallback
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	check(err)
	return t
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
```

### analyze.py

```python
"""Fidelity, singles, variant sizes and cost of the batching replay.

usage: analyze.py <data.json> <replay.json>
"""
import collections, json, re, statistics as st, sys

data = json.load(open(sys.argv[1]))
rep = json.load(open(sys.argv[2]))
FU = ":follow-ups/"
real = [t for t in data["tickets"] if t["type"] == "implement" and any(FU in o for o in t["origins"])]
results = {r["Name"]: r for r in rep["results"]}

# A ticket that forks leaves part of its work to a child (NNa), which is not a follow-up
# ticket. Count the child's cost on the parent, or big batches look cheaper than they were.
kids = collections.defaultdict(list)
for t in data["tickets"]:
    if t["parent"] and t["type"] == "implement":
        kids[(t["epic"], t["parent"])].append(t)


def family(t):
    return [c for k in kids[(t["epic"], t["id"])] for c in [k, *family(k)]]


OWN_ONLY = "--own-only" in sys.argv
for t in real:
    t["kids"] = family(t)
    if not OWN_ONLY:
        t["cost"] += sum(c["cost"] for c in t["kids"])
print("child tickets of follow-up tickets", sum(len(t["kids"]) for t in real),
      "their cost $%.2f" % sum(c["cost"] for t in real for c in t["kids"]), "(own-only)" if OWN_ONLY else "(added to parents)")
EPICS = sorted((e["name"] for e in data["epics"]), key=lambda n: (len(n), n))


def hist(sizes):
    return dict(sorted(collections.Counter(sizes).items()))


print("== fidelity: replay of today's rule against the real tickets ==")
tot = collections.Counter()
for e in EPICS:
    a = collections.Counter(tuple(sorted(t["origins"])) for t in real if t["epic"] == e)
    b = collections.Counter(tuple(sorted(t["Follows"])) for t in results["today"]["Tickets"] if t["Window"] == e)
    same = sum((a & b).values())
    pa = {x: k for k in a for x in k}
    pb = {x: k for k in b for x in k}
    fsame = sum(pa[x] == pb.get(x) for x in pa)
    print(e, "real", sum(a.values()), hist(len(k) for k in a.elements()), "replay", sum(b.values()),
          hist(len(k) for k in b.elements()), "identical tickets", same, "follow-ups with same group", fsame, "/", len(pa))
    tot.update(real=sum(a.values()), replay=sum(b.values()), same=same, fsame=fsame, fu=len(pa))
print("TOTAL", dict(tot))

print("\n== Q1: tickets with one follow-up (replay of today's rule) ==")
for scope in ("all", "ready-follow-ups-6"):
    s = [x for x in rep["singles"] if scope == "all" or x["Epic"] == scope]
    n_real = sum(len(t["origins"]) == 1 for t in real if scope == "all" or t["epic"] == scope)
    print(scope, "real singles", n_real, "replay singles", len(s))
    print("  split part", sum(x["Split"] for x in s),
          "| no related partner", sum(not x["Related"] and not x["Split"] for x in s),
          "| had a related partner", sum(x["Related"] and not x["Split"] for x in s))
    rel = [x for x in s if x["Related"] and not x["Split"]]
    multi, combo = collections.Counter(), collections.Counter()
    for x in rel:
        why = sorted(set((x["OwnReasons"] or []) + (x["LaterReasons"] or [])))
        multi.update(why or ["(no reason recorded)"])
        combo["+".join(why) or "(none)"] += 1
    print("  reasons, a ticket can have several:", dict(multi.most_common()))
    print("  exact reason sets:", dict(combo.most_common(12)))

print("\n== Q2/Q3: variants ==")
print("name | tickets | sizes | follow-ups/ticket | tickets ready-follow-ups-6 | sizes -6 | epics total | epics -6")
for r in rep["results"]:
    t6 = [t for t in r["Tickets"] if t["Window"] == "ready-follow-ups-6"]
    print(r["Name"], len(r["Tickets"]), hist(len(t["Follows"]) for t in r["Tickets"]),
          round(sum(len(t["Follows"]) for t in r["Tickets"]) / len(r["Tickets"]), 2), len(t6),
          hist(len(t["Follows"]) for t in t6), sum(r["Epics"].values()), r["Epics"].get("ready-follow-ups-6"), sep=" | ")

# ---------------- cost ----------------
info = {(t["epic"], m["address"]): m for t in real for m in t["members"]}
claude = [t for t in real if t["status"] == "done" and t["cost"] > 0 and t["harness"] == "claude"
          and all("claude" in m for m in t["models"])]
for t in claude:
    t["n"] = len(t["members"])
    t["w"] = sum(m["work"] for m in t["members"])
print("\n== Q4: real cost, done Claude follow-up tickets ==", len(claude), "of", len(real))
print("status of the rest", collections.Counter((t["epic"], t["status"], t["harness"], t["cost"] > 0) for t in real if t not in claude))
print("models", collections.Counter(",".join(sorted(t["models"])) for t in claude))


def table(rows, label):
    print(f"-- {label}: size | tickets | mean cost/ticket | cost/follow-up (sum/sum) | median cost/follow-up | mean work/follow-up | $ per 10K work")
    for n in range(1, 5):
        g = [t for t in rows if t["n"] == n]
        if g:
            c, f, w = sum(t["cost"] for t in g), sum(t["n"] for t in g), sum(t["w"] for t in g)
            print(n, len(g), round(c / len(g), 3), round(c / f, 3), round(st.median(t["cost"] / n for t in g), 3),
                  int(w / f), round(c / w * 1e4, 3), sep=" | ")


table(claude, "all epics")
table([t for t in claude if t["epic"] == "ready-follow-ups-6"], "ready-follow-ups-6")

print("-- cost/follow-up within bins of mean work per follow-up (tickets in brackets)")
BINS = [(0, 10000), (10000, 15000), (15000, 20000), (20000, 30000), (30000, 10**9)]
acc = collections.defaultdict(list)
for lo, hi in BINS:
    cells = []
    for n in range(1, 5):
        g = [t for t in claude if t["n"] == n and lo <= t["w"] / n < hi]
        if g:
            v = sum(t["cost"] for t in g) / sum(t["n"] for t in g)
            acc[n].append((lo, v, len(g)))
            cells.append(f"{n}: ${v:.3f} ({len(g)})")
    print(f"{lo // 1000}K-{'' if hi > 10**8 else str(hi // 1000) + 'K'}", " | ".join(cells), sep=" | ")
# Standardised to the follow-up size mix of all tickets.
weight = {lo: sum(t["n"] for t in claude if lo <= t["w"] / t["n"] < hi) for lo, hi in BINS}
for n in range(1, 5):
    have = {lo: v for lo, v, _ in acc[n]}
    w = sum(weight[lo] for lo in have)
    print("size-mix-corrected cost/follow-up, batch of", n, round(sum(have[lo] * weight[lo] for lo in have) / w, 3),
          "bins covered", len(have))


def solve(a, b):
    n = len(b)
    m = [row + [y] for row, y in zip(a, b)]
    for i in range(n):
        p = max(range(i, n), key=lambda r: abs(m[r][i]))
        m[i], m[p] = m[p], m[i]
        for r in range(n):
            if r != i:
                f = m[r][i] / m[i][i]
                m[r] = [x - f * y for x, y in zip(m[r], m[i])]
    return [m[i][n] / m[i][i] for i in range(n)]


def ols(rows, feats):
    x = [feats(t["n"], t["w"] / 1e4) for t in rows]
    y = [t["cost"] for t in rows]
    k = len(x[0])
    beta = solve([[sum(r[i] * r[j] for r in x) for j in range(k)] for i in range(k)],
                 [sum(r[i] * v for r, v in zip(x, y)) for i in range(k)])
    pred = [sum(b * f for b, f in zip(beta, r)) for r in x]
    mean = sum(y) / len(y)
    r2 = 1 - sum((a - p) ** 2 for a, p in zip(y, pred)) / sum((a - mean) ** 2 for a in y)
    return beta, r2


MODELS = {
    "A: a + b*W": lambda n, w: [1, w],
    "B: a + b*W + c*n": lambda n, w: [1, w, n],
    "C: a + b*W + c*W^2": lambda n, w: [1, w, w * w],
    "D: a + b*W + c*n + d*W^2": lambda n, w: [1, w, n, w * w],
}
fits = {}
for scope, rows in (("all", claude), ("-6", [t for t in claude if t["epic"] == "ready-follow-ups-6"])):
    for name, feats in MODELS.items():
        beta, r2 = ols(rows, feats)
        fits[(scope, name)] = (beta, feats)
        print("fit", scope, name, "coef (W in 10K)", [round(b, 4) for b in beta], "R2", round(r2, 3))

print("\n== modelled $ on ready-follow-ups-6: saving against the replay of today's rule ==")
sum6 = sum(t["cost"] for t in real if t["epic"] == "ready-follow-ups-6")
print("measured cost of its follow-up tickets $%.2f (%d tickets)" % (sum6, sum(t["epic"] == "ready-follow-ups-6" for t in real)))


def predict(name, key, window):
    beta, feats = fits[key]
    total = 0.0
    for t in results[name]["Tickets"]:
        if window in (None, t["Window"]):
            total += sum(b * f for b, f in zip(beta, feats(len(t["Follows"]), t["Work"] / 1e4)))
    return total


keys = list(fits)
print("name | tickets-6 | fewer than today | " + " | ".join(f"{s} {m.split(':')[0]}" for s, m in keys))
today = {k: predict("today", k, "ready-follow-ups-6") for k in keys}
print("today predicted", " ".join(f"{today[k]:.2f}" for k in keys))
n6 = lambda name: sum(t["Window"] == "ready-follow-ups-6" for t in results[name]["Tickets"])
for r in rep["results"][1:]:
    print(r["Name"], n6(r["Name"]), n6("today") - n6(r["Name"]),
          *(f"{today[k] - predict(r['Name'], k, 'ready-follow-ups-6'):.2f}" for k in keys), sep=" | ")
print("\n== modelled $ saving on all seven epics ==")
today = {k: predict("today", k, None) for k in keys}
for r in rep["results"][1:]:
    print(r["Name"], *(f"{today[k] - predict(r['Name'], k, None):.2f}" for k in keys), sep=" | ")

# ---------------- quality ----------------
print("\n== Q5: signs of worse work by batch size ==")
for t in real:
    t["n"] = len(t["members"])
findings = collections.defaultdict(list)  # ticket -> review lines
mention = collections.Counter()
for t in data["tickets"]:
    if t["type"] != "code-review" or not t["review"]:
        continue
    raw = t["review"].split("## Raw findings", 1)
    if len(raw) < 2:
        continue
    print(t["epic"], "review headings:", re.findall(r"^## .*$", t["review"], re.M))
print("size | tickets | median actual context | share >120K | share >130K | with 2+ sessions | with a child ticket | friction not empty | mean elapsed s | median actual/estimate")
children = collections.defaultdict(int)
for t in data["tickets"]:
    if t["parent"]:
        children[(t["epic"], t["parent"])] += 1
for n in range(1, 5):
    g = [t for t in claude if t["n"] == n]
    print(n, len(g), int(st.median(t["actual"] for t in g)),
          f"{sum(t['actual'] > 120000 for t in g) / len(g):.2f}", f"{sum(t['actual'] > 130000 for t in g) / len(g):.2f}",
          sum(len(t["sessions"]) > 1 for t in g), sum(children[(t["epic"], t["id"])] > 0 for t in g),
          sum(t["friction"] not in ("", "{}") for t in g), int(st.mean(t["elapsed"] for t in g)),
          round(st.median(t["actual"] / t["window"] for t in g), 2), sep=" | ")
print("friction keys", collections.Counter((t["n"], k) for t in claude for k in re.findall(r"(\w[\w-]*):", t["friction"])))
```

### more.py

```python
"""Checks behind the cost and quality answers: sizes, linearity, replay differences, review findings.

usage: more.py <data.json> <replay.json>
"""
import collections, json, re, statistics as st, sys

data = json.load(open(sys.argv[1]))
rep = json.load(open(sys.argv[2]))
FU = ":follow-ups/"
real = [t for t in data["tickets"] if t["type"] == "implement" and any(FU in o for o in t["origins"])]
results = {r["Name"]: r for r in rep["results"]}
for t in real:
    t["n"] = len(t["members"])
    t["w"] = sum(m["work"] for m in t["members"])
done = [t for t in real if t["cost"] > 0]
kid_rows = collections.defaultdict(list)
for c in data["tickets"]:
    if c["parent"] and c["type"] == "implement":
        kid_rows[(c["epic"], c["parent"])].append(c)
print("-- forks: batch size | follow-up tickets | with a child | child cost $ | child cost per follow-up $ | child body says Forked")
for n in range(1, 5):
    g = [t for t in done if t["n"] == n]
    ch = [c for t in g for c in kid_rows[(t["epic"], t["id"])]]
    print(n, len(g), sum(bool(kid_rows[(t["epic"], t["id"])]) for t in g), round(sum(c["cost"] for c in ch), 2),
          round(sum(c["cost"] for c in ch) / sum(t["n"] for t in g), 3), len(ch), sep=" | ")

same_origins = collections.Counter((t["epic"], tuple(t["origins"])) for t in real)
split = [t for t in real if same_origins[(t["epic"], tuple(t["origins"]))] > 1]
six = [t for t in done if t["epic"] == "ready-follow-ups-6"]
print("ready-follow-ups-6 median actual context: size 1", int(st.median(t["actual"] for t in six if t["n"] == 1)),
      "size 3-4", int(st.median(t["actual"] for t in six if t["n"] >= 3)))
others = [t for t in data["tickets"] if t["epic"] == "ready-follow-ups-6" and t["type"] == "implement" and t not in real]
print("ready-follow-ups-6 implement tickets that are not follow-up tickets", len(others), "cost $%.2f" % sum(t["cost"] for t in others),
      "of which children of a follow-up ticket", sum(t["parent"] != "01" for t in others),
      "cost $%.2f" % sum(t["cost"] for t in others if t["parent"] != "01"))
print("share of tickets with actual context over 105K (fork trigger) by size",
      {n: round(sum(t["actual"] > 105000 for t in done if t["n"] == n) / sum(t["n"] == n for t in done), 3) for n in range(1, 5)})
print("split-part tickets", len(split), "median work", int(st.median(t["w"] for t in split)),
      "share >38.5K (half the limit)", round(sum(t["w"] > 38500 for t in split) / len(split), 2),
      "mean cost", round(st.mean(t["cost"] for t in split if t["cost"]), 3))
for name, rows in (("single, not split", [t for t in done if t["n"] == 1 and t not in split]),
                   ("single, split part", [t for t in done if t in split])):
    print(name, len(rows), "mean cost", round(st.mean(t["cost"] for t in rows), 3), "median work",
          int(st.median(t["w"] for t in rows)))
ws = sorted(t["w"] for t in real)
print("ticket work: median", ws[len(ws) // 2], "p90", ws[int(len(ws) * .9)], "max", ws[-1], "over 77K", sum(w > 77000 for w in ws))

print("-- cost by ticket work (all batch sizes): bin | tickets | mean cost | mean actual context")
for lo in range(0, 90000, 10000):
    g = [t for t in done if lo <= t["w"] < lo + 10000]
    if g:
        print(f"{lo // 1000}K", len(g), round(st.mean(t["cost"] for t in g), 3),
              int(st.mean(t["actual"] for t in g)), sep=" | ")

print("-- replay differences from the real tickets")
a = collections.Counter((t["epic"], tuple(sorted(t["origins"]))) for t in real)
b = collections.Counter((t["Window"], tuple(sorted(t["Follows"]))) for t in results["today"]["Tickets"])
by = {(t["epic"], tuple(sorted(t["origins"]))): t for t in real}
for k in a - b:
    t = by[k]
    print("real only", k[0], t["id"], t["created"][:19], [o.split("/")[1] for o in k[1]], t["w"])
for k in b - a:
    print("replay only", k[0], [o.split("/")[1] for o in k[1]])

held = {(t["epic"], o) for t in data["tickets"] for o in t["origins"]}
print("-- follow-ups closed as promoted that no ready ticket holds now")
for p in data["promoted"]:
    epic = p["targets"][0].split(":")[1].split("/")[0]
    if (epic, p["address"]) not in held:
        print(p["address"], p["at"][:19], p["targets"])
print("-- Spec and Quality raw review items that name a follow-up ticket, by its batch size")
tick = {(t["epic"], t["id"]): t for t in real}
hits = collections.Counter()
reviewed = set()
for t in data["tickets"]:
    if t["type"] != "code-review" or "## Raw findings" not in t["review"]:
        continue
    reviewed.add(t["epic"])
    raw = t["review"].split("## Raw findings", 1)[1].split("## Consultant triage", 1)[0]
    for item in re.split(r"\n(?=\d+\. |- |#)", raw):
        if not re.match(r"(\d+\. |- )", item):
            continue
        m = re.search(r"(ready-follow-ups(?:-\d+)?)/(\d+[a-z]?\d*)", item)
        if m and (m.group(1), m.group(2)) in tick:
            hits[(m.group(1), m.group(2))] += 1
print("epics with a review", sorted(reviewed))
for scope in [sorted(reviewed)] + [[e] for e in sorted(reviewed)]:
    print(scope if len(scope) == 1 else "all reviewed")
    for n in range(1, 5):
        g = [t for t in real if t["n"] == n and t["epic"] in scope]
        if g:
            c = sum(hits[(t["epic"], t["id"])] for t in g)
            f = sum(t["n"] for t in g)
            print(f"  size {n}: tickets {len(g)} items {c} per ticket {c / len(g):.3f} per follow-up {c / f:.3f}")

print("-- child tickets of follow-up tickets (parent batch size)")
kids = collections.Counter()
for c in data["tickets"]:
    p = tick.get((c["epic"], c["parent"]))
    if p and c["parent"]:
        kids[p["n"]] += 1
print(dict(sorted(kids.items())), "parents", dict(sorted(collections.Counter(t["n"] for t in real).items())))
print("-- iteration summaries: share of tickets that report a handoff, fork or retry")
for n in range(1, 5):
    g = [t for t in done if t["n"] == n]
    went = [re.findall(r"^- Went wrong: (.*)$", t["summaries"], re.M) for t in g]
    print(n, len(g),
          "two or more agent summaries", sum(t["summaries"].count("— agent") > 1 for t in g),
          "context overrun", sum(any("context overrun" in x for x in w) for w in went),
          "fork/handoff mentioned", sum(bool(re.search(r"(?i)\b(forked|handed off|handoff to)\b", t["summaries"])) for t in g))
```

### models.py

```python
"""Which models did the implement tickets finished since a date use, by cost? (checks ttl.py's price table)

usage: models.py <ticket root> <since date>
"""
import collections, glob, re, sys

ROOT, SINCE = sys.argv[1], sys.argv[2]
cost = collections.Counter()
for f in glob.glob(ROOT + "/*/issues/*.md") + glob.glob(ROOT + "/.archive/*/issues/*.md"):
    m = re.match(r"---\n(.*?)\n---", open(f, encoding="utf-8").read(), re.S)
    fm = m.group(1) if m else ""
    done = re.search(r"^done_at: (\S+)", fm, re.M)
    if not done or done.group(1) < SINCE or not re.search(r"^type: implement$", fm, re.M):
        continue
    block = re.search(r"^model_costs:\n((?:    .*\n?)*)", fm + "\n", re.M)
    for name, value in re.findall(r"^    (\S+): (\S+)$", block.group(1) if block else "", re.M):
        cost[name] += float(value)
print({k: round(v, 2) for k, v in cost.most_common()})
```
