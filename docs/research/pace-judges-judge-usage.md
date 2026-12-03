# How much of each usage window one Judge uses

Research for ticket `gx:pace-judges/02`. Read at commit 94a78557a (main). Data read on 2026-12-03 from the state dir (`~/.local/state/gx`) and the ticket store (`~/.local/share/gx/tickets`).

## Answer

- One Judge uses about **0.37 points** of the 5-hour window (median) and **0.55** at p90. Range by method: 0.24 to 0.44 (median), 0.35 to 0.65 (p90).
- One Judge uses about **0.05 points** of the weekly window (median) and **0.07** at p90. Range by method: 0.03 to 0.18 (median), 0.05 to 0.27 (p90). Low confidence.
- A Judge runs **57 s** (median), **93 s** at p90, longest 213 s.
- Judge starts: 203 in two days, all on Claude. Bursts: 103, 29 and 24 in one clock hour. Quiet hours: 1 to 16 starts, about 4 typical.
- A 30-follow-up burst costs about **11 points** of the 5-hour window (p90 17) and about **1.5** of the weekly window. A cap of 3, 6 or 10 starts per hour clears it in 9, 4 or 2 hours. See the cap table.
- No Judge ran on Codex. All 203 Judge tickets have `agent: claude`.

## Data and method

All numbers come from these sources.

- Judge tickets: `type: judge` files in `<project>/one-offs/issues` under `~/.local/share/gx/tickets` (gx 178, blf 10, telegram-downloader 6, newsletter 5, calendar 2, coloring 1, dotfiles 1 = 203). `one-offs-archived` holds no Judge tickets. Fields used: `created_at`, `claimed_at`, `iteration_finished_at` (a Judge has no `done_at`; cancelled and done ones both set `iteration_finished_at`), `status`, `agent`.
- Ledger: `token-ledger.json` `seen`, keys `<ticket addr>@<session id>`. 200 of the 203 Judges have a ledger entry (3 have none).
- Window samples: `limit-history.json` `samples` for `claude-5h` and `claude-weekly` (`used_percentage` is an integer, `received_at`, `resets_at`).
- Transcripts: `~/.claude/projects/*/*.jsonl`. I took each assistant message once (by message id) from 2026-11-25 on: its `timestamp`, model and `usage` (input, cache write, cache read, output). That is 57,705 messages. 6,533 of the 6,570 ledger sessions have a transcript.
- Dollars per message: token counts times the price table in `ralphloop/metrics/pricing.go` (sonnet-5-5: 2 / 4 (1h cache write) / 0.10 / 10 per million tokens; opus-5-5 and haiku-5-5 from the same file). This covers every session in `~/.claude/projects`, so it includes interactive sessions the ledger does not know.
- Judge sessions: the session ids in the ledger `seen` keys of Judge addresses. 1,929 messages. All other messages are "others".
- Window rise: samples cut into 30-minute (and 60-minute) buckets. Per bucket, the rise is the last sample value at the bucket end minus the one at the previous bucket end. At a window reset (`resets_at` changes by more than 10 minutes) the rise is the new value. Buckets with a negative rise or no sample are dropped.
- Points per dollar: least squares of bucket rise on (Judge dollars, other dollars) with no intercept, plus the pooled total (sum of points over sum of dollars) and a direct read of the 2026-12-02 11:00 burst.
- Points per Judge: Judge dollars (median/p90 of the Judge's own sessions) times points per dollar.

Scripts were throwaway Python (not kept in the repo). To redo: group messages by session, price them, bucket by 1800 s, join to sample deltas.

## Dollars per Judge

| Source | median | p90 | mean |
|---|---|---|---|
| Ledger `seen` (200 Judges) | $0.226 | $0.404 | $0.253 |
| Transcripts, `pricing.go` prices (200 Judges) | $0.412 | $0.614 | $0.425 |

The two disagree by about 1.8x. The ledger is lower than the price table applied to the transcripts for Judge sessions (ledger total $50.6 for 200 Judges; transcripts about $85). I did not find out why. The window fit uses the transcript dollars on both sides, so the unit cancels out. Points per Judge below use transcript dollars.

## Points per dollar

| Window | Judges (fit) | Others (fit) | Pooled | Buckets |
|---|---|---|---|---|
| 5-hour, 30 min buckets | 0.57 | 0.97 | 1.06 | 325 |
| 5-hour, 60 min buckets | 0.85 | 0.99 | 1.05 | 170 |
| 5-hour, burst 1 only (2026-12-02 11:00 to 13:00) | 0.88 | | | 35 points / $39.7 Judge + $8.3 other |
| weekly, 30 min buckets | 0.074 | 0.109 | 0.126 | 277 |
| weekly, 60 min buckets | 0.44 | 0.109 | 0.123 | 145 |

Reading:

- The 5-hour window is about 1 point per transcript dollar for Judges and for others alike. So a 5-hour window is roughly $95 of usage.
- The weekly window is about 0.12 points per dollar, roughly $800 a week. A weekly point is $8, and a Judge is $0.41, so one Judge moves the integer by 0.05. The weekly fit for Judges swings from 0.07 to 0.44 between bucket sizes, so it is noise. Use the pooled 0.12 as the weekly central value.
- Burst 1 weekly: the weekly series has no samples from 2026-12-01 17:52 to 2026-12-02 18:04 (the server was not sampling, and the weekly window reset in that gap, 97 to 50). So the first burst has no weekly rise at all.

## Points per Judge

| | median | p90 | Low estimate | High estimate |
|---|---|---|---|---|
| 5-hour | 0.37 | 0.55 | 0.24 / 0.35 (rate 0.57) | 0.44 / 0.65 (rate 1.06) |
| weekly | 0.05 | 0.07 | 0.03 / 0.045 (rate 0.074) | 0.18 / 0.27 (rate 0.44) |

Central rates used: 0.9 (5-hour), 0.12 (weekly). Median $0.412, p90 $0.614.

Share of the window in the burst hours (transcript dollars, 30-min buckets):

| Burst | Judge starts (`claimed_at`, 2 h from the start) | Judge $ | Other $ | 5-hour rise |
|---|---|---|---|---|
| 2026-12-02 11:00 | 104 | 39.7 | 8.3 | 35 points (65 to 99, then 100 at 12:30) |
| 2026-12-03 07:00 | 35 | 16.6 (13.6 in the 07:00 hour) | not measured | 5-hour window 27 at 07:30 to 51 at 08:30; no sample from 03:00 to 07:30, and other agents ran too |
| 2026-12-03 14:00 | 24 | 9.8 | 28.5 | 42 at 14:02 to 100 at 15:32 (step 42 to 89 at 14:32) |

For burst 3 the sample at 14:32 jumps 42 to 89 while only $9.8 of Judge work ran, so most of that rise is other agents. Judges are not a safe explanation for a step in the 5-hour window.

## Judge starts

Source: `claimed_at` of the 203 Judge tickets, local time (+02:00).

- Per day: 2026-12-02: 136, 2026-12-03: 67 (so far). Judges began on 2026-12-02.
- Per hour, top hours: 12-02 11:00: 103; 12-03 07:00: 29; 12-03 14:00: 24; 12-02 18:00: 16; 12-03 09:00: 8; 12-03 08:00: 6. The other hours have 1 to 5. (The ticket text says 78 in the first burst; `claimed_at` gives 103 in that clock hour, `created_at` gives the same count. 89 of the 203 Judges were cancelled, so some of the 103 were cancelled right after they started.)
- Average over the 27 hours from the first to the last start: 7.4 per hour. Quiet hours: 1 to 5 per hour.
- Wait from `created_at` to `claimed_at`: median 353 s, p90 2,378 s, max 2,874 s. In the first burst, `max-judges` (2) did the pacing: 104 Judges finished by 12:30, 87 minutes after the first start.
- Concurrency never went over 2 (the `max-judges` default).

## Run time of one Judge

Source: `iteration_finished_at` minus `claimed_at`, 203 Judges.

- Median 57 s, p90 93 s, max 213 s.
- Done (114): median 57 s, p90 90 s. Cancelled (89): median 58 s, p90 93 s. The same, so cancelled ones also ran their course (cancelled Judges still used dollars).

## What a rate cap means for a 30-follow-up burst

Model: the cap counts starts in the last 60 minutes (the decision on the map). All 30 are waiting at time 0. `max-judges` stays 2. A Judge runs 1 minute, so 2 at a time is never the limit (3 starts take about 2 minutes). The first N start at once. Each later batch starts when the oldest start leaves the 60-minute window. 5-hour points per hour use the central 0.37 (p90 0.55); weekly uses 0.05.

| Cap N per hour | Batches | Hours to start the last one | 5-hour points per hour | 5-hour points per hour at p90 | Weekly points per hour |
|---|---|---|---|---|---|
| 3 | 10 | 9 | 1.1 | 1.7 | 0.15 |
| 6 | 5 | 4 | 2.2 | 3.3 | 0.30 |
| 10 | 3 | 2 | 3.7 | 5.5 | 0.50 |
| no cap (today) | 1 | 0, done in about 15 min | about 11 in 15 min | about 17 | 1.5 |

Whole burst: 30 Judges is 11 points of the 5-hour window (p90 17) and 1.5 of the weekly window (p90 2.2; worst case 5.4 with the high weekly rate). A continuous cap over a full 5-hour window would hold at most 5 times the hourly figure: 5.5 / 11 / 18.5 points for N = 3 / 6 / 10 at the median.

Compare: the window was at 51 percent before the first burst and hit 100 percent at 12:30 during it, with Judges at 82 percent of that span's dollars.

## Codex

No Judge ran on Codex: all 203 Judge tickets have `agent: claude`, and `~/.codex/sessions` holds no Judge session. There is no Codex number.

## Confidence

- Judge run time: high. Direct ticket timestamps, 203 samples. It includes queue-free run time only (claim to finish), not worktree wait.
- Judge starts per hour and per day: high for what happened, but there are only two days and three bursts. Judges began on 2026-12-02.
- Dollars per Judge: medium. Ledger and transcripts disagree by 1.8x, and I did not find why.
- 5-hour points per Judge: medium. Methods agree within a factor of 2 (0.24 to 0.44 median). Window points are integers and the bucket fit mixes in other agents, interactive sessions, and any use the transcripts do not see (other machines, claude.ai, which count against the same window). The 5-hour window saturates at 100, which hides rises (burst 1 hit 100 at 12:30; burst 3 at 15:32).
- Weekly points per Judge: low. One Judge is a twentieth of a point, below the integer step. The fit is unstable (0.07 to 0.44 points per dollar). Only the pooled rate (0.12) is steady. The weekly window had no samples across burst 1.
- Cap table: medium-high for the timing (it is arithmetic on run time and the cap rule), medium for the points (they inherit the 5-hour points per Judge).
- The price table in `pricing.go` may not match what the plan's window counts (cache reads and writes can weigh differently). Judges are cache-read heavy (91M of 108M tokens), so a different weighting would move their points per dollar. The fit gives Judges 0.57 to 0.88 points per dollar and others 0.97, which suggests Judges are not under-counted.
