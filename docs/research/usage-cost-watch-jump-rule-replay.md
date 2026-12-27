# Jump rules on the average cost per session, replayed on the real spend history

Map ticket `gx:usage-cost-watch-cost-per-run-warning/01`, assumption A5. Measured December 27, 2026 on one snapshot of `spend.db` (read with `sqlite3 -readonly ... .backup`; data up to about 18:10 local). Code claims are at gx commit `89233c2a7`. All dates are 2026 local days.

## Verdict on A5

**A5 holds with limits.**

- It holds for the case that named it. Rules exist that catch the Evolve jump of Nov 26 the same evening or the next morning, and warn on only 7 or 8 of 35 days.
- It does not hold as a general promise to catch any 2x jump. In a planted test (one group's costs doubled from one day on), the recommended rule caught 55% by the next day. A plain "2.5x the baseline" rule caught about 25%.
- The rules were chosen after looking at these same five weeks. There is one large, clear jump in the data (Evolve), and two more (Code review, Merge) that start on Nov 28. Treat every count below as a fit to this history, not as a forecast.
- Very small groups (One-off, Triage, Initiative) and Codex cannot be watched this way at today's volume.

**Recommended: rule A.**

## Data and method

**Population.** `record` rows with `root <> ''`, `grp <> 'Other'` and a time. A session is one `(harness, root, grp)`. Claude only, unless a line says otherwise. Per-session numbers are dollars.

**Live check.** A check at time T sees only records with `at < T`. A running session counts with its cost so far. Checks run every hour from Nov 23 to Dec 27 (35 days; Dec 4 and Dec 11 have no records, so 33 days have data).

**Window and baseline.** "Current" is the sessions that start on the last 1 or 2 calendar days, today included. "Baseline" is the sessions that started in the 7 days before that window, pooled (not a mean of daily means). A rule is only checked on a group that has a session today.

**One warning per jump.** After a group warns, it can warn again only after 3 calendar days with no check that meets the rule.

**Judging** (with hindsight, final costs). "After" is the first 5 days with sessions of that group within 10 days after the warning day. It is compared with the 7 days before the warning day.

| Verdict | Test |
| --- | --- |
| lasting | after mean at least 1.5x and after median at least 1.3x |
| outlier (false alarm) | after mean under 1.25x, or after median under 1.0x |
| unclear | anything else |

"Lasting" here is a lasting rise of at least 1.5x. It is weaker than "a lasting 2x". The "after" column shows the real size.

**Planted jump.** For each group and each day X from Nov 27 to Dec 25 with at least 3 sessions of that group, every record of the group from midnight of X is multiplied by 2 (or 2.5). Checks run every 4 hours. "Caught" means the rule holds by the end of X+1 and did not hold at that check on the real data. Cases where the real data already warns and nothing new can be seen are left out.

**History starts on Nov 20.** All 46,270 Claude records from Nov 5 to Nov 19 ($1,158.50) have an empty `root`, so they cannot be put in a session. Every record from Nov 20 on has one. Checks in the first days have a short baseline, and sessions that began before Nov 20 are cut.

## The best rules

`z` means: the current mean must also be at least z standard errors above the baseline mean, `mean >= base_mean + z * base_stdev / sqrt(n)`. It adapts to how mixed a group is.

| | Rule A (recommended) | Rule B (faster) | Rule C (ratio only) |
| --- | --- | --- | --- |
| Window | 2 days | today | 2 days |
| Mean ratio | 1.5x | 1.75x | 2.5x |
| Extra test | z = 4 | z = 3 | median at least 1.5x |
| Sessions, current / baseline | 5 / 5 | 3 / 5 | 5 / 5 |
| Minimum rise of the mean | $0.25 | none | $0.50 |
| Warnings (days with a warning) | 8 (7) | 13 (8) | 5 (4) |
| lasting / unclear / outlier | 5 / 2 / 1 | 8 / 2 / 3 | 4 / 0 / 1 |
| Days with an outlier warning | 1 of 35 | 3 of 35 | 1 of 35 |
| Evolve first warned | Nov 27 08:00 | Nov 26 21:00 | Nov 27 08:00 |
| Planted 2x caught by next day | 96 of 173 (55%) | 108 of 176 (61%) | 45 of 178 (25%) |
| Planted 2.5x caught by next day | 121 of 174 (70%) | 122 of 177 (69%) | 82 of 179 (46%) |

The first expensive Evolve session started on Nov 26 at 16:09 ($6.62, then $4.18 from 20:30). So B warns after about 5 hours and A after about 16.

### Rule A warnings

| Date, time | Group | Mean now / before | Median now / before | n now / before | After (mean, median) | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| 11-24 10:00 | Queue implement | $0.74 / $0.42 | $0.60 / $0.33 | 108 / 229 | 1.38x, 1.57x | unclear (baseline has only Nov 20 on) |
| 11-27 08:00 | Evolve | $3.31 / $1.26 | $2.68 / $1.31 | 6 / 35 | 2.92x, 3.35x | lasting |
| 11-27 11:00 | Investigate | $0.87 / $0.40 | $0.76 / $0.36 | 6 / 22 | 1.57x, 1.70x | lasting, under 2x |
| 11-28 23:00 | Merge | $2.08 / $0.45 | $0.65 / $0.22 | 5 / 23 | 3.42x, 2.65x | lasting |
| 11-29 10:00 | Code review | $6.38 / $2.64 | $5.77 / $2.48 | 5 / 21 | 2.88x, 2.66x | lasting |
| 12-09 23:00 | Chat | $2.51 / $0.90 | $1.79 / $0.54 | 7 / 37 | 1.25x, 0.88x | outlier |
| 12-20 21:00 | Chat | $3.97 / $0.79 | $0.16 / $0.44 | 7 / 42 | 1.53x, 1.29x | unclear by the test; by hand a false alarm (one $30 session, median fell) |
| 12-22 14:00 | Queue verify | $0.58 / $0.30 | $0.56 / $0.24 | 86 / 395 | 1.52x, 1.58x | lasting, under 2x |

By hand: 3 warnings are real jumps of 2x or more, 2 are real but smaller rises, 1 is too early to trust, and 2 are false alarms (both Chat). Without Chat, rule A has 6 warnings and no false alarm.

### Rule B warnings

| Date, time | Group | Mean now / before | n now / before | After (mean, median) | Verdict |
| --- | --- | --- | --- | --- | --- |
| 11-24 10:00 | Queue implement | $1.22 / $0.51 | 6 / 331 | 1.38x, 1.57x | unclear |
| 11-24 11:00 | Merge | $0.81 / $0.33 | 3 / 6 | 3.94x, 2.22x | lasting |
| 11-26 21:00 | Evolve | $3.17 / $1.26 | 4 / 35 | 2.86x, 3.05x | lasting |
| 11-27 11:00 | Chat | $3.16 / $0.79 | 4 / 63 | 1.32x, 1.55x | unclear |
| 11-27 11:00 | Investigate | $0.93 / $0.43 | 4 / 24 | 1.57x, 1.70x | lasting |
| 11-28 20:00 | Code review | $7.04 / $2.64 | 3 / 21 | 3.57x, 2.70x | lasting |
| 11-28 23:00 | Merge | $2.50 / $0.45 | 4 / 24 | 3.42x, 2.65x | lasting |
| 12-09 22:00 | Chat | $2.82 / $1.07 | 5 / 25 | 1.25x, 0.88x | outlier |
| 12-14 13:00 | Investigate | $0.65 / $0.32 | 4 / 19 | 0.74x, 0.71x | outlier |
| 12-14 17:00 | Merge | $0.30 / $0.15 | 3 / 9 | 2.50x, 2.02x | lasting (15 to 30 cents) |
| 12-21 00:00 | Investigate | $0.54 / $0.28 | 18 / 39 | 2.06x, 1.86x | lasting |
| 12-22 01:00 | Queue implement | $1.38 / $0.59 | 4 / 638 | 1.19x, 1.25x | outlier |
| 12-22 12:00 | Queue verify | $0.56 / $0.30 | 37 / 368 | 1.52x, 1.58x | lasting |

A minimum rise of $1.00 cuts B to 6 warnings (4 lasting, 1 unclear, 1 outlier) and keeps Evolve at 21:00. It also hides any 2x jump in a cheap group (Judge, Queue verify, Merge).

### Rule C warnings

| Date, time | Group | Mean now / before | n now / before | After (mean, median) | Verdict |
| --- | --- | --- | --- | --- | --- |
| 11-27 08:00 | Evolve | $3.31 / $1.26 | 6 / 35 | 2.92x, 3.35x | lasting |
| 11-27 12:00 | Investigate | $2.01 / $0.40 | 6 / 22 | 1.57x, 1.70x | lasting |
| 11-28 23:00 | Merge | $2.08 / $0.45 | 5 / 23 | 3.42x, 2.65x | lasting |
| 11-29 17:00 | Code review | $6.89 / $2.64 | 6 / 21 | 2.88x, 2.66x | lasting |
| 12-09 22:00 | Chat | $2.34 / $0.90 | 7 / 37 | 1.25x, 0.88x | outlier |

C is easy to explain and quiet. But a threshold of 2.5x cannot promise to see a 2x jump, and Evolve (2.6x) only just passes it.

### The first rough rule

The rough script (day mean at least 2x the 7 days before, 3 or more sessions) still gives 14 warnings on 7 of 35 days and finds Evolve on Nov 26. It is not a live replay: it uses final session costs and counts each day once it is over. Replayed hourly, the same rule is true for 24 (group, day) pairs, gives 18 warnings after the repeat stopper (7 lasting, 4 unclear, 7 outlier), and has an outlier warning on 6 of 35 days.

## Settings that matter

8,448 ratio variants and 648 noise-aware variants were scored (1-day, 2-day, 3-day and newest-5/10-session windows; baselines of 7 and 14 days; mean, median, mean without the top session, mean with a median guard, geometric mean, z test).

- **A low ratio with no z test is a bad trade.** At 1.5x, 2x detection rises to 70 to 79%, with outlier warnings on 6 to 11 days.
- **Median alone did worse than the mean**: every median-only rule printed by the ratio sweep, among those that catch Evolve, had 4 outlier warnings or more.
- **Baseline.** 7 days is as good as or better than 14 and 5 for rule A (5 days: 12 warnings, 2 false days; 14 days: 9 warnings, 2 false days).
- **Few sessions.** A needs 2 days: with a 1-day window it misses Evolve. Raising the minimum to 8 current sessions loses Evolve.
- **Mixed groups.** Both clear false alarms of A are in Chat. Merge, Code review and Investigate were handled by the z test and the minimum count.
- **Rule A is sensitive to z**, not to the ratio. Ratio 1.5 to 1.75 gives the same 8 warnings. z = 3 gives 13 warnings (3 false days). z = 5 misses Evolve on Nov 26 and 27.
- **The $0.25 minimum rise hurts Judge.** Judge sessions cost about $0.25, so a 2x jump barely passes (A catches 7 of 18 planted). Without the minimum, A has 10 warnings, 2 false days and 59% detection.

Rule A on the planted 2x, caught by next day / cases: Queue implement 23/24, Design 19/25, Queue verify 14/22, Evolve 11/17, Code review 8/14, Merge 5/9, Judge 7/18, Investigate 5/20, Chat 4/17, Initiative 0/3, One-off 0/2, Triage 0/2.

## Repeats

Without a stopper, one lasting jump warns again on later days.

| Rule | (group, day) pairs with the rule true | Days Evolve met the rule | Warnings after "3 quiet days" |
| --- | --- | --- | --- |
| A | 19 | Nov 27, 28, 29, Dec 2, 3 | 8 |
| B | 17 | Nov 26, 28, 29, Dec 2 | 13 |
| C | 11 | Nov 27, 28, 29 | 5 |

The Evolve jump lasted to about Dec 7. The rule stops being true on its own after a few days, when the new level fills the 7-day baseline.

- "Warn once per run of days" is not enough: days with few sessions break the run (A: 10 warnings).
- **Re-arm after 3 calendar days with the rule not met** works: A gives 8. Waiting 7 days, a 7-day cooldown, or keeping the old baseline until the level falls below 1.5x gave the same 8 for A.

## Which day a session counts on

Claude sessions from Nov 23: 7,419. Only 114 (1.5%) run over midnight, with $309 of $6,636 (5%). The share is high for some groups: Chat 41% of dollars (24 of 219 sessions), Initiative 26%, Merge 21%.

| Choice | A warnings (false days) | B | First rough rule |
| --- | --- | --- | --- |
| Day it starts | 8 (1) | 13 (3) | 18 (6) |
| Day of its latest record | 8 (1) | 15 (5) | 20 (8) |
| Only when idle for 1 hour | 8 (1), Evolve 09:00 | 15 (6) | 21 (8) |
| Each day's spend as its own session | 8 (1) | 13 (3) | 15 (5) |

**Count a session once, on the day it starts, with its cost so far.** For A the choice does not change which warnings are lasting. It matters for rules that look at one day or use a low ratio. One effect to show or accept on the chart: a past day's average can still go up while a session from that day runs.

## Checks partway through a day

| Check every | A warnings (false days), Evolve | B |
| --- | --- | --- |
| 1 h | 8 (1), Nov 27 08:00 | 13 (3), Nov 26 21:00 |
| 3 h | 8 (1), Nov 27 09:00 | 14 (4), Nov 26 21:00 |
| 6 h | 8 (1), Nov 27 12:00 | 13 (3), Nov 27 00:00 |
| 12 h | 8 (1), Nov 27 12:00 | 12 (2), Nov 27 00:00 |
| 24 h | 8 (1), Nov 28 00:00 | 11 (2), Nov 27 00:00 |

A warns on the same groups and days at every cadence; only the time moves. One-day rules add warnings early in a day, when a few finished expensive sessions stand alone (the first rough rule: 12 warnings checked daily, 18 checked hourly).

## Coverage

`coverage` for Claude from Nov 20: observed on Dec 16, 17, 18, 19, 20, 22, 23, 25, 26; partial on the other 27 days with a row; no row and no records on Dec 4 and Dec 11. Codex is observed on every day. Dec 18 has 4 records and still reads observed.

| Treatment | A | B |
| --- | --- | --- |
| Use every day with records | 8 warnings | 13 warnings |
| Baseline = last 7 days that have any session | same 8 | 13 |
| Observed days only | 3 warnings, Evolve missed | 3, Evolve missed |

- A day with no records adds nothing to a pooled per-session mean. It only makes the baseline smaller.
- A partial day can lose whole sessions or part of a session. This data cannot show how much.
- **Use all days with records, and mark partial and empty days on the chart.** Dropping partial days switches the warning off for almost the whole history.

## Codex

The records support the same average in form, but not yet in volume.

- A Codex record has a root, a group and dollars. The root is the top thread, found by following `parent_thread_id`, so subagent spend is in its session ([`rootOf` and `fillRollout`](../../spendcollect/codex.go), [`ParentThreadID`](../../codexsession/childmeta.go)). In December, 2,716 of 10,607 Codex records came from 208 child threads and carry their top thread's root.
- From Nov 23, 275 of 329 Codex sessions, $124.40 of $214.80 (58%), are in Other. All November Codex sessions are in Other. A group needs launch evidence from gx; it is never guessed.
- Grouped sessions from Nov 23: Chat 22 (4 days with 3 or more), Design 18 (2 days), Queue 10 (2 days), One-off 4 (1 day).
- Rules A, B and C give no Codex warning.
- Pooling Claude and Codex by group gives A 8 warnings (6 lasting, 2 unclear, 0 outlier; Chat moves from Dec 9 to Dec 8). A change in the harness mix of a pooled group could itself look like a jump.

One Codex session (Dec 25) has 192 records in Chat and 1 record ($0.04) in Other, so it counts in Chat with that cost left out here. The cause was not looked into.

For comparison, Claude Other from Nov 23 is $81.80 of about $6,720 (1.2%).

## Claims about current code

All at commit `89233c2a7`.

- A record's `root` is the session. Root, project and group are set at first sight; a later upsert keeps them ([`Record` and `Upsert`](../../spendstore/store.go)). An exact launch can later move a Claude root out of Other ([`promoteOtherRoots`](../../migrations/claudecollect.go)).
- A Claude subagent file gets the session folder it lives under as its root ([`ClaudeFileObservations`](../../ralphloop/metrics/session_days.go)). A response with two candidate roots is stored with no root ([`upsertClaudeFiles`](../../migrations/claudecollect.go)).
- `SessionsDay` and `SessionsWindow` group by root, group **and step** ([sessions.go](../../spendstore/sessions.go)). An average per session must add the steps together first. `SessionsDay` also returns only that day's spend, so the "day it starts" rule needs a different query.
- The spike marks are on total dollars per bar, against the mean plus two standard deviations of the window ([`markSpikes`](../../server/stats/spend_spike.go)). They say nothing about cost per session.
- A Claude day with records and no stored coverage reads as observed ([`ClaudeCoverage`](../../spendstore/store.go)); a day with a record without a time reads as partial ([`Coverage`](../../spendcollect/coverage.go)).

## Probe commands

Python 3 standard library only. Save the three blocks as `load.py`, `replay.py` and `inject.py` in one private folder, then run:

```sh
SCRATCH=/path/to/private/scratch
sqlite3 -readonly "$HOME/.local/state/gx/spend.db" ".backup $SCRATCH/spend.db"
cd "$SCRATCH"
python3 load.py spend.db              # daily n, mean, median, max per group
python3 replay.py spend.db sweep      # 8,448 ratio variants
python3 replay.py spend.db detail     # warnings of A, B, C and the first rough rule
python3 replay.py spend.db sens       # session day, cadence, settings, coverage, harness
python3 replay.py spend.db repeats    # repeat stoppers
python3 replay.py spend.db facts      # midnight, Other, Codex, Evolve start times
python3 inject.py spend.db            # 648 noise-aware variants and the planted jump
python3 inject.py spend.db list       # planted jump per group
```

Also run: the earlier rough script, unchanged (it opens the live file with `mode=ro`), and these queries on the snapshot:

```sql
select harness, count(*), count(distinct root), sum(root=''), sum(at is null), sum(dollars), min(day), max(day) from record group by 1;
select state, group_concat(substr(day,6), ' ') from coverage where harness='claude' and day>='2026-11-20' group by state;
select day, count(*), sum(root=''), sum(dollars) from record where harness='claude' and day>='2026-11-01' group by day;
select harness, grp='Other', count(distinct root), sum(dollars) from record where day>='2026-11-23' group by 1,2;
select substr(day,1,7), count(*), count(distinct root), sum(substr(id,1,instr(id,'#')-1)<>root), count(distinct case when substr(id,1,instr(id,'#')-1)<>root then substr(id,1,instr(id,'#')-1) end) from record where harness='codex' group by 1;
```

### load.py

```python
"""Shared loading: sessions of the spend.db snapshot, one per (harness, root, group)."""

import collections
import datetime as dt
import sqlite3
import statistics as st
import sys


def load(path):
    db = sqlite3.connect(path)
    rows = db.execute(
        "select harness, root, grp, at, day, dollars from record "
        "where root <> '' and grp <> 'Other' and at is not null order by at"
    )
    sessions = collections.defaultdict(list)
    for harness, root, grp, at, day, usd in rows:
        sessions[(harness, root, grp)].append((at / 1e9, dt.date.fromisoformat(day), usd))
    return sessions


def D(s):
    return dt.date.fromisoformat(s)


def days(a, b):
    d = a
    while d <= b:
        yield d
        d += dt.timedelta(1)


def by_start_day(sessions, harness):
    """group -> start day -> [final cost of each session]."""
    out = collections.defaultdict(lambda: collections.defaultdict(list))
    for (h, _, g), recs in sessions.items():
        if harness in (None, h):
            out[g][recs[0][1]].append(sum(r[2] for r in recs))
    return out


if __name__ == "__main__":
    sessions = load(sys.argv[1])
    for harness in ("claude", "codex"):
        table = by_start_day(sessions, harness)
        for g in sorted(table):
            print(f"== {harness} {g}: day n mean median max")
            for d in days(D("2026-11-18"), D("2026-12-27")):
                xs = table[g].get(d)
                if xs:
                    print(f"  {d:%m-%d} {len(xs):4d} {st.mean(xs):7.2f} {st.median(xs):7.2f} {max(xs):7.2f}")
```

### replay.py

```python
"""Replay jump rules as live checks: a check at T sees only records with at < T.

usage: python3 replay.py spend.db <command>
  sweep      score every rule variant and print the best ones
  detail     list the warnings of the named rules, judged
  sens       vary session-day choice, check cadence, coverage, harness pooling
  repeats    count fire days and warnings under each repeat stopper
"""

import bisect
import collections
import datetime as dt
import itertools
import sqlite3
import statistics as st
import sys

from load import D, days, load

FIRST_DAY = D("2026-11-23")
LAST_DAY = D("2026-12-27")
IDLE = 3600  # a session idle this long counts as finished

sessions = load(sys.argv[1])
db = sqlite3.connect(sys.argv[1])
coverage = {
    (h, D(d)): s for h, d, s in db.execute("select harness, day, state from coverage")
}
DATA_END = db.execute("select max(at) from record").fetchone()[0] / 1e9

# (harness, group) -> [(first_at, times, cumulative dollars, days)]
PREP = collections.defaultdict(list)
for (h, root, g), recs in sessions.items():
    times = [r[0] for r in recs]
    cum = list(itertools.accumulate(r[2] for r in recs))
    PREP[(h, g)].append((times[0], times, cum, [r[1] for r in recs]))
for v in PREP.values():
    v.sort(key=lambda s: s[0])


def midnight(day):
    """Epoch of local midnight at the start of day."""
    return dt.datetime.combine(day, dt.time()).timestamp()


def check_times(step_hours):
    out = []
    for d in days(FIRST_DAY, LAST_DAY):
        for h in range(step_hours, 25, step_hours):
            t = midnight(d) + h * 3600
            if t - step_hours * 3600 < DATA_END:
                out.append((d, t))
    return out


def groups_of(harness):
    if harness == "both":
        names = {g for _, g in PREP}
        return {g: PREP.get(("claude", g), []) + PREP.get(("codex", g), []) for g in names}
    return {g: v for (h, g), v in PREP.items() if h == harness}


def view(group_sessions, t, mode):
    """[(day the session counts on, sort time, dollars so far)] as seen at t."""
    out = []
    for first, times, cum, sdays in group_sessions:
        if first >= t:
            continue
        i = bisect.bisect_left(times, t)
        if mode == "start":
            out.append((sdays[0], first, cum[i - 1]))
        elif mode == "last":
            out.append((sdays[i - 1], times[i - 1], cum[i - 1]))
        elif mode == "finished":
            if t - times[i - 1] >= IDLE:
                out.append((sdays[i - 1], times[i - 1], cum[i - 1]))
        elif mode == "slice":  # a session counts once per day, with that day's spend
            prev, j = 0.0, 0
            while j < i:
                k = j
                while k + 1 < i and sdays[k + 1] == sdays[j]:
                    k += 1
                out.append((sdays[j], times[j], cum[k] - prev))
                prev, j = cum[k], k + 1
    out.sort(key=lambda x: x[1])
    return out


def stats_of(cur, base):
    """(n_cur, n_base, mean, median, mean without top, base mean, base median,
    base standard deviation)."""
    if not cur or not base:
        return None
    total = sum(cur)
    mean = total / len(cur)
    trimmed = (total - max(cur)) / (len(cur) - 1) if len(cur) > 1 else 0.0
    return (
        len(cur), len(base), mean, st.median(cur), trimmed,
        sum(base) / len(base), st.median(base), st.pstdev(base),
    )


SNAP_CACHE = {}


def snapshots(harness, mode, step, window, base_days, cov="all"):
    """[(day, t, group, stats)] for every check time.

    window: ("days", w) = the w calendar days ending today, or ("last", k) = the
    newest k sessions, with the base_days before the oldest of them as baseline.
    cov: "all", "observed" (only days the coverage table calls observed), or
    "datadays" (baseline = the last base_days days that have any session).
    """
    key = (harness, mode, step, window, base_days, cov)
    if key in SNAP_CACHE:
        return SNAP_CACHE[key]
    rows = []
    live_days = collections.defaultdict(set)
    for (h, g), v in PREP.items():
        for s in v:
            live_days[h].update(s[3])
    all_live = sorted(set().union(*live_days.values()) if harness == "both" else live_days[harness])
    cov_harness = "claude" if harness == "both" else harness
    groups = groups_of(harness)
    for day, t in check_times(step):
        for g, gs in groups.items():
            v = view(gs, t, mode)
            if cov == "observed":
                v = [x for x in v if coverage.get((cov_harness, x[0])) == "observed"]
            if window[0] == "days":
                start = day - dt.timedelta(window[1] - 1)
                cur = [x[2] for x in v if start <= x[0] <= day]
                # A warning needs something new today.
                if not any(x[0] == day for x in v):
                    continue
            else:
                tail = v[-window[1]:]
                if len(tail) < window[1] or tail[-1][0] != day:
                    continue
                cur = [x[2] for x in tail]
                start = tail[0][0]
                v = v[: -window[1]]
            if cov == "datadays":
                prior = [d for d in all_live if d < start][-base_days:]
                low = prior[0] if prior else start
            else:
                low = start - dt.timedelta(base_days)
            base = [x[2] for x in v if low <= x[0] < start]
            if window[0] == "last":
                base = [x[2] for x in v if low <= x[0] <= start]
            s = stats_of(cur, base)
            if s:
                rows.append((day, t, g, s))
    SNAP_CACHE[key] = rows
    return rows


Rule = collections.namedtuple(
    "Rule",
    "harness mode step window base_days stat ratio min_cur min_base min_rise cov z",
)
DEFAULT = Rule("claude", "start", 1, ("days", 1), 7, "mean", 2.0, 3, 5, 0.0, "all", 0.0)


def fires(rule, s):
    n, nb, mean, med, trimmed, bmean, bmed, bsd = s
    if n < rule.min_cur or nb < rule.min_base:
        return False
    # The mean must also stand z standard errors above the baseline mean.
    if rule.z and mean < bmean + rule.z * bsd / n ** 0.5:
        return False
    r = rule.ratio
    if rule.stat == "mean":
        cur, base = mean, bmean
    elif rule.stat == "median":
        cur, base = med, bmed
    elif rule.stat == "trim":  # the mean still holds without the top session
        cur, base = trimmed, bmean
    elif rule.stat == "mean+median":  # median guard at 1.5x
        if not (bmed > 0 and med >= 1.5 * bmed):
            return False
        cur, base = mean, bmean
    else:
        raise ValueError(rule.stat)
    return base > 0 and cur >= r * base and cur - base >= rule.min_rise


def fired(rule):
    """[(day, t, group, stats)] of every check where the rule holds."""
    rows = snapshots(rule.harness, rule.mode, rule.step, rule.window, rule.base_days, rule.cov)
    return [row for row in rows if fires(rule, row[3])]


def first_per_day(hits):
    out = {}
    for day, t, g, s in hits:
        out.setdefault((day, g), (day, t, g, s))
    return sorted(out.values(), key=lambda x: (x[1], x[2]))


def dedupe(hits, quiet_days):
    """A group warns again only after quiet_days calendar days without a hit."""
    out, last = [], {}
    for day, t, g, s in first_per_day(hits):
        if g not in last or (day - last[g]).days > quiet_days:
            out.append((day, t, g, s))
        last[g] = day
    return out


def cooldown(hits, n):
    out, last = [], {}
    for day, t, g, s in first_per_day(hits):
        if g not in last or (day - last[g]).days >= n:
            out.append((day, t, g, s))
            last[g] = day
    return out


def frozen(rule, hits, fall=1.5, days_needed=2):
    """After a warning keep its baseline; re-arm once the day's level stays under
    fall x that baseline for days_needed checked days in a row."""
    rows = snapshots(rule.harness, rule.mode, rule.step, rule.window, rule.base_days, rule.cov)
    by_day = {}
    for day, t, g, s in rows:
        by_day[(g, day)] = s  # the last check of the day wins
    hit_first = {(x[0], x[2]): x for x in first_per_day(hits)}
    idx = 3 if rule.stat == "median" else 2
    out, held, under = [], {}, collections.Counter()
    for day in days(FIRST_DAY, LAST_DAY):
        for g in {g for g, _ in by_day}:
            if g not in held:
                if (day, g) in hit_first:
                    x = hit_first[(day, g)]
                    out.append(x)
                    held[g] = x[3][6] if rule.stat == "median" else x[3][5]
                    under[g] = 0
                continue
            s = by_day.get((g, day))
            if s and s[0] >= rule.min_cur:
                under[g] = under[g] + 1 if s[idx] < fall * held[g] else 0
                if under[g] >= days_needed:
                    del held[g]
    return sorted(out, key=lambda x: (x[1], x[2]))


# ---- judging, with hindsight (final costs, start day) ----

FINAL = {}


def final_table(harness):
    if harness not in FINAL:
        t = {}
        for g, gs in groups_of(harness).items():
            by = collections.defaultdict(list)
            for first, times, cum, sdays in gs:
                by[sdays[0]].append(cum[-1])
            t[g] = by
        FINAL[harness] = t
    return FINAL[harness]


def judge(harness, day, group):
    """Compare the next days of the group with the 7 days before the warning day.

    after = the first 5 days with sessions, within 10 days after the warning day.
    lasting: after mean >= 1.5x and after median >= 1.3x the baseline.
    outlier: after mean < 1.25x or after median < 1.0x the baseline.
    """
    by = final_table(harness)[group]
    base = [x for i in range(1, 8) for x in by.get(day - dt.timedelta(i), [])]
    later = [d for i in range(1, 11) if (d := day + dt.timedelta(i)) in by][:5]
    after = [x for d in later for x in by[d]]
    if not base or len(after) < 5 or len(later) < 2:
        return "unjudged", None, None, len(after)
    rm = st.mean(after) / st.mean(base)
    rd = st.median(after) / st.median(base)
    if rm >= 1.5 and rd >= 1.3:
        v = "lasting"
    elif rm < 1.25 or rd < 1.0:
        v = "outlier"
    else:
        v = "unclear"
    return v, rm, rd, len(after)


def score(rule, warnings):
    verdicts = [judge(rule.harness, d, g)[0] for d, _, g, _ in warnings]
    c = collections.Counter(verdicts)
    false_days = len({w[0] for w, v in zip(warnings, verdicts) if v == "outlier"})
    evolve = [w for w in warnings if w[2] == "Evolve" and D("2026-11-26") <= w[0] <= D("2026-11-27")]
    when = dt.datetime.fromtimestamp(evolve[0][1]).strftime("%m-%d %H:%M") if evolve else "-"
    return c, false_days, when


def show(rule, warnings):
    c, false_days, when = score(rule, warnings)
    print(
        f"  warnings {len(warnings)}: lasting {c['lasting']} unclear {c['unclear']} "
        f"outlier {c['outlier']} unjudged {c['unjudged']}; days with an outlier warning "
        f"{false_days}/35; Evolve caught {when}"
    )


def listing(rule, warnings):
    for day, t, g, s in warnings:
        v, rm, rd, na = judge(rule.harness, day, g)
        n, nb, mean, med, trimmed, bmean, bmed, _ = s
        after = f"after x{rm:.2f} mean x{rd:.2f} median n={na}" if rm else f"after n={na}"
        print(
            f"    {day:%m-%d} {dt.datetime.fromtimestamp(t):%H:%M} {g:16s} mean ${mean:.2f}/${bmean:.2f} "
            f"median ${med:.2f}/${bmed:.2f} n={n}/{nb} | {after} -> {v}"
        )


# Candidates picked from the two sweeps, and the first rough rule.
NAMED = {
    "A 2 days mean x1.5 and z4, base 7d, n>=5/5, rise>=$0.25": DEFAULT._replace(
        window=("days", 2), ratio=1.5, z=4.0, min_cur=5, min_rise=0.25),
    "B today mean x1.75 and z3, base 7d, n>=3/5": DEFAULT._replace(ratio=1.75, z=3.0),
    "C 2 days mean x2.5 + median x1.5, base 7d, n>=5/5, rise>=$0.5": DEFAULT._replace(
        window=("days", 2), stat="mean+median", ratio=2.5, min_cur=5, min_rise=0.5),
    "H first rough rule: today mean x2.0, base 7d, n>=3/1": DEFAULT._replace(min_base=1),
}


def detail():
    for name, rule in NAMED.items():
        print("##", name)
        hits = fired(rule)
        w = dedupe(hits, 3)
        show(rule, w)
        listing(rule, w)
        print(f"  days with the condition true, per group: {dict(collections.Counter(g for _, g in {(x[0], x[2]) for x in hits}))}")


def variant(label, rule, stop=lambda r, h: dedupe(h, 3)):
    w = stop(rule, fired(rule))
    c, false_days, when = score(rule, w)
    by = " ".join(f"{d:%m-%d}:{g}" for d, _, g, _ in w)
    print(
        f"  {label:34s} {len(w):2d} warn L{c['lasting']} U{c['unclear']} O{c['outlier']} ?{c['unjudged']} "
        f"false-days {false_days} Evolve {when} | {by}"
    )


def sens():
    for name, rule in NAMED.items():
        print("##", name)
        variant("base case (hourly, start day)", rule)
        for mode in ("last", "finished", "slice"):
            variant(f"session day = {mode}", rule._replace(mode=mode))
        for step in (3, 6, 12, 24):
            variant(f"check every {step} h", rule._replace(step=step))
        for ratio in (1.75, 2.0, 2.25, 2.5, 3.0):
            variant(f"ratio {ratio}", rule._replace(ratio=ratio))
        for rise in (0.0, 0.5, 1.0, 1.5):
            variant(f"min rise ${rise}", rule._replace(min_rise=rise))
        for n in (3, 5, 8):
            variant(f"min sessions {n}", rule._replace(min_cur=n))
        for z in (0.0, 2.0, 3.0, 4.0, 5.0):
            variant(f"z {z}", rule._replace(z=z))
        for w in (1, 2, 3):
            variant(f"window {w} days", rule._replace(window=("days", w)))
        for n in (5, 14):
            variant(f"baseline {n} days", rule._replace(base_days=n))
        variant("coverage: baseline = data days", rule._replace(cov="datadays"))
        variant("coverage: observed days only", rule._replace(cov="observed"))
        variant("harness: codex only", rule._replace(harness="codex"))
        variant("harness: claude+codex pooled", rule._replace(harness="both"))


def repeats():
    for name, rule in NAMED.items():
        print("##", name)
        hits = fired(rule)
        raw = first_per_day(hits)
        print(f"  raw (group, day) pairs with the condition true: {len(raw)}")
        ev = [f"{x[0]:%m-%d}" for x in raw if x[2] == "Evolve"]
        cr = [f"{x[0]:%m-%d}" for x in raw if x[2] == "Code review"]
        print(f"  Evolve days: {ev}\n  Code review days: {cr}")
        variant("no stopper", rule, lambda r, h: first_per_day(h))
        variant("once per consecutive run (quiet 1)", rule, lambda r, h: dedupe(h, 1))
        variant("re-arm after 3 quiet days", rule, lambda r, h: dedupe(h, 3))
        variant("re-arm after 7 quiet days", rule, lambda r, h: dedupe(h, 7))
        variant("cooldown 7 days", rule, lambda r, h: cooldown(h, 7))
        variant("cooldown 14 days", rule, lambda r, h: cooldown(h, 14))
        variant("frozen baseline 1.5x, 2 days", rule, frozen)


def times_of(group, day):
    """Every session of a group that started on day: start time and cost over time."""
    for first, times, cum, sdays in sorted(PREP[("claude", group)], key=lambda s: s[0]):
        if sdays[0] == day:
            f = lambda x: dt.datetime.fromtimestamp(x).strftime("%m-%d %H:%M")
            print(f"  start {f(first)} last {f(times[-1])} ${cum[-1]:.2f}")


def facts():
    print("Evolve sessions started 11-26:")
    times_of("Evolve", D("2026-11-26"))
    allc = [s for (h, g), v in PREP.items() if h == "claude" for s in v if s[3][0] >= D("2026-11-23")]
    over = [s for s in allc if s[3][0] != s[3][-1]]
    print(f"claude sessions from 11-23: {len(allc)}, over midnight {len(over)} "
          f"({len(over)/len(allc):.1%}), dollars {sum(s[2][-1] for s in over):.0f} of {sum(s[2][-1] for s in allc):.0f}")
    per = collections.defaultdict(lambda: [0, 0, 0.0, 0.0])
    for (h, g), v in PREP.items():
        for s in v:
            if h == "claude" and s[3][0] >= D("2026-11-23"):
                p = per[g]
                p[0] += 1
                p[3] += s[2][-1]
                if s[3][0] != s[3][-1]:
                    p[1] += 1
                    p[2] += s[2][-1]
    for g, p in sorted(per.items()):
        print(f"  {g:16s} sessions {p[0]:5d} over midnight {p[1]:3d} dollar share {p[2]/p[3]:.0%} "
              f"per day {p[0]/35:.1f}")
    for harness in ("claude", "codex"):
        rows = db.execute(
            "select sum(root='') , count(*), sum(grp='Other') from record where harness=? and day>='2026-11-23'",
            (harness,)).fetchone()
        print(harness, "records from 11-23: no root", rows[0], "of", rows[1], "; group Other", rows[2])
    for g, v in sorted(groups_of("codex").items()):
        ds = collections.Counter(s[3][0] for s in v if s[3][0] >= D("2026-11-23"))
        print(f"  codex {g}: sessions from 11-23 {sum(ds.values())}, days {len(ds)}, days with >=3 {sum(n >= 3 for n in ds.values())}")


def sweep():
    results = []
    variants = itertools.product(
        [("days", 1), ("days", 2), ("days", 3), ("last", 5), ("last", 10)],
        [7, 14],
        ["start", "last", "finished", "slice"],
    )
    for window, base_days, mode in variants:
        for stat, ratio, min_cur, min_base, rise in itertools.product(
            ["mean", "median", "trim", "mean+median"],
            [1.5, 1.75, 2.0, 2.5],
            [3, 5, 8],
            [5, 15],
            [0.0, 0.5, 1.0],
        ):
            if window[0] == "last" and min_cur != 3:
                continue
            rule = Rule("claude", mode, 1, window, base_days, stat, ratio, min_cur, min_base, rise, "all", 0.0)
            w = dedupe(fired(rule), 3)
            c, false_days, when = score(rule, w)
            results.append((rule, len(w), c, false_days, when))
        SNAP_CACHE.clear()
    print("variants", len(results))
    caught = [r for r in results if r[4] != "-"]
    print("catch Evolve on 11-26/27", len(caught), "; on 11-26", sum(r[4] < "11-27 00" or r[4] == "11-27 00:00" for r in caught))
    caught.sort(key=lambda r: (r[2]["outlier"] + r[2]["unclear"], r[4], r[1]))
    seen = collections.Counter()
    for rule, n, c, false_days, when in caught:
        key = (rule.stat, rule.window)
        seen[key] += 1
        if seen[key] <= 3:
            print(
                f"{rule.window} base{rule.base_days} {rule.mode} {rule.stat} x{rule.ratio} n>={rule.min_cur}/{rule.min_base} "
                f"rise>={rule.min_rise}: {n} warn, lasting {c['lasting']} unclear {c['unclear']} outlier {c['outlier']} "
                f"unjudged {c['unjudged']}, false days {false_days}, Evolve {when}"
            )


if __name__ == "__main__":
    cmd = sys.argv[2]
    {"sweep": sweep, "detail": detail, "sens": sens, "repeats": repeats, "facts": facts}[cmd]()
```

### inject.py

```python
"""Noise-aware rules, scored on real warnings and on a planted 2x (and 2.5x) jump.

usage: python3 inject.py spend.db [list]
  With no argument: score the whole family.
  list: print the judged warnings of the picks.

Planted jump: every record of one group from local midnight of day X is
multiplied by the factor. The jump counts as caught when the rule holds for
that group at a check before the end of X+1 (or of X), and did not already hold
at the same check on the unchanged data.
"""

import collections
import datetime as dt
import math
import statistics as st
import sys

import replay as R
from load import D, days

STEP = 4  # hours between checks for the planted jump
FIRST_X, LAST_X = D("2026-11-27"), D("2026-12-25")

Rule = collections.namedtuple("Rule", "window stat ratio z min_cur min_rise")


def stats_of(cur, base):
    if not cur or len(base) < 5:
        return None
    n = len(cur)
    mean, bmean = sum(cur) / n, sum(base) / len(base)
    logs = [math.log(x + 0.05) for x in cur]
    blogs = [math.log(x + 0.05) for x in base]
    return (
        n, len(base), mean, st.median(cur), math.exp(sum(logs) / n),
        bmean, st.median(base), math.exp(sum(blogs) / len(blogs)),
        st.pstdev(base), st.pstdev(blogs),
    )


def fires(rule, s):
    n, nb, mean, med, geo, bmean, bmed, bgeo, sd, lsd = s
    if n < rule.min_cur or mean - bmean < rule.min_rise:
        return False
    if rule.stat == "mean":  # ratio of means, and z standard errors above
        return mean >= rule.ratio * bmean and mean >= bmean + rule.z * sd / math.sqrt(n)
    if rule.stat == "geo":  # ratio of geometric means, z on the log scale
        return geo >= rule.ratio * bgeo and math.log(geo) >= math.log(bgeo) + rule.z * lsd / math.sqrt(n)
    if rule.stat == "mean+med15":  # ratio of means, and medians at 1.5x
        return mean >= rule.ratio * bmean and med >= 1.5 * bmed
    if rule.stat == "median+mean":  # both at the ratio
        return med >= rule.ratio * bmed and mean >= rule.ratio * bmean
    raise ValueError(rule.stat)


def rows_at(gs, day, t, window):
    v = R.view(gs, t, "start")
    if not any(x[0] == day for x in v):
        return None
    start = day - dt.timedelta(window - 1)
    low = start - dt.timedelta(7)
    return stats_of(
        [x[2] for x in v if start <= x[0] <= day], [x[2] for x in v if low <= x[0] < start]
    )


def scaled(gs, at, factor):
    out = []
    for first, times, cum, sdays in gs:
        total, new, prev = 0.0, [], 0.0
        for t, c in zip(times, cum):
            total += (c - prev) * (factor if t >= at else 1.0)
            prev = c
            new.append(total)
        out.append((first, times, new, sdays))
    return out


def relevant(gs, x):
    """Sessions that can be in a window or a baseline around day x."""
    low, high = R.midnight(x - dt.timedelta(12)), R.midnight(x + dt.timedelta(2))
    return [s for s in gs if low <= s[0] < high]


GROUPS = R.groups_of("claude")
CACHE = {}


def planted(window, factor):
    """[(group, x, [(hours after midnight of x, plain stats, jumped stats)])]."""
    key = (window, factor)
    if key not in CACHE:
        out = []
        for g, gs in sorted(GROUPS.items()):
            for x in days(FIRST_X, LAST_X):
                near = relevant(gs, x)
                # A group must have 3 sessions that day for the jump to be seen.
                if sum(s[3][0] == x for s in near) < 3:
                    continue
                jumped = scaled(near, R.midnight(x), factor)
                checks = []
                for h in range(STEP, 49, STEP):
                    t = R.midnight(x) + h * 3600
                    if t - STEP * 3600 >= R.DATA_END:
                        break
                    day = x if h <= 24 else x + dt.timedelta(1)
                    checks.append((h, rows_at(near, day, t, window), rows_at(jumped, day, t, window)))
                out.append((g, x, checks))
        CACHE[key] = out
    return CACHE[key]


def detection(rule, factor):
    """(cases, caught on day x, caught by the end of x+1, per group by x+1)."""
    total = same = next_day = 0
    per = collections.defaultdict(lambda: [0, 0])
    for g, x, checks in planted(rule.window, factor):
        hours = [
            h for h, plain, jumped in checks
            if jumped and fires(rule, jumped) and not (plain and fires(rule, plain))
        ]
        # A case the unchanged data already warns on says nothing.
        if not hours and any(p and fires(rule, p) for _, p, _ in checks):
            continue
        total += 1
        per[g][0] += 1
        if hours:
            next_day += 1
            per[g][1] += 1
            same += hours[0] <= 24
    return total, same, next_day, per


REAL = {}


def real(rule):
    """Deduplicated warnings on the unchanged data, checked hourly."""
    if rule.window not in REAL:
        rows = []
        for day, t in R.check_times(1):
            for g, gs in GROUPS.items():
                s = rows_at(gs, day, t, rule.window)
                if s:
                    rows.append((day, t, g, s))
        REAL[rule.window] = rows
    return R.dedupe([x for x in REAL[rule.window] if fires(rule, x[3])], 3)


def judged(rule):
    w = real(rule)
    verdicts = [R.judge("claude", d, g)[0] for d, _, g, _ in w]
    c = collections.Counter(verdicts)
    false_days = len({x[0] for x, v in zip(w, verdicts) if v == "outlier"})
    ev = [x for x in w if x[2] == "Evolve" and D("2026-11-26") <= x[0] <= D("2026-11-27")]
    when = dt.datetime.fromtimestamp(ev[0][1]).strftime("%m-%d %H:%M") if ev else "-"
    return w, c, false_days, when


def line(rule):
    w, c, false_days, when = judged(rule)
    t, same, nxt, _ = detection(rule, 2.0)
    t25, _, nxt25, _ = detection(rule, 2.5)
    days_with = len({x[0] for x in w})
    return (
        (len(w), c["outlier"], c["unclear"], false_days, when, nxt / t, nxt25 / t25),
        f"{rule.window}d {rule.stat} x{rule.ratio} z{rule.z} n>={rule.min_cur} rise>={rule.min_rise}: "
        f"{len(w)} warn on {days_with} days (L{c['lasting']} U{c['unclear']} O{c['outlier']} ?{c['unjudged']}), "
        f"false days {false_days}, Evolve {when} | 2x caught same day {same}/{t}, by next day {nxt}/{t} "
        f"({nxt / t:.0%}); 2.5x by next day {nxt25}/{t25} ({nxt25 / t25:.0%})",
    )


PICKS = [
    Rule(2, "mean", 1.5, 4.0, 5, 0.25),  # A
    Rule(1, "mean", 1.75, 3.0, 3, 0.0),  # B
    Rule(2, "mean+med15", 2.5, 0.0, 5, 0.5),  # C
    Rule(1, "mean", 2.0, 0.0, 3, 0.0),  # H, with 5 baseline sessions here
]


def main():
    if sys.argv[2:] == ["list"]:
        for rule in PICKS:
            key, text = line(rule)
            print("##", text)
            for day, t, g, s in real(rule):
                v, rm, rd, na = R.judge("claude", day, g)
                after = f"after x{rm:.2f} mean x{rd:.2f} median n={na}" if rm else f"after n={na}"
                print(
                    f"    {day:%m-%d} {dt.datetime.fromtimestamp(t):%H:%M} {g:16s} mean ${s[2]:.2f}/${s[5]:.2f} "
                    f"median ${s[3]:.2f}/${s[6]:.2f} n={s[0]}/{s[1]} | {after} -> {v}"
                )
            for factor in (2.0, 2.5):
                per = detection(rule, factor)[3]
                print(f"  planted {factor}x caught by next day: " + ", ".join(
                    f"{g} {b}/{a}" for g, (a, b) in sorted(per.items())))
        return
    results = []
    for window in (1, 2, 3):
        for stat in ("mean", "geo", "median+mean"):
            for ratio in (1.5, 1.75, 2.0, 2.5):
                for z in ((0.0, 2.0, 3.0, 4.0) if stat != "median+mean" else (0.0,)):
                    for min_cur in (3, 5):
                        for rise in (0.0, 0.25, 0.5):
                            results.append(line(Rule(window, stat, ratio, z, min_cur, rise)))
    print("variants", len(results))
    hit = [r for r in results if r[0][4] != "-"]
    print("catch Evolve on 11-26/27:", len(hit))
    # Best planted detection for each number of false days.
    best = {}
    for key, text in hit:
        false_days = key[3]
        score = (key[5], key[6], -key[0])
        if false_days not in best or score > best[false_days][0]:
            best[false_days] = (score, text)
    print("best 2x detection per number of days with an outlier warning:")
    for k in sorted(best):
        print(" ", best[k][1])
    for limit in (0.4, 0.5, 0.6):
        ok = sorted((r for r in hit if r[0][5] >= limit), key=lambda r: (r[0][3], r[0][1] + r[0][2], r[0][0]))
        print(f"fewest false days with 2x detection >= {limit:.0%}: {len(ok)} variants")
        for _, text in ok[:3]:
            print(" ", text)


if __name__ == "__main__":
    main()
```
