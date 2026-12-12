# Spend vs limit line (gx:spend-stats-hourly-spend/04)

Question: does 15-minute spend line up with the 5-hour and weekly limit percentages (Assumption A3), and what does the limit line need?

Data read on 2026-12-12 (local time, UTC+2), last 14 days (2026-11-28 15:04 to 2026-12-12 15:04), read only:

- `limit-history.json` in the gx state dir `~/.local/state/gx/` (533 KB; reader `server/limits/limitshistory.go`).
- Claude transcripts, `~/.claude/projects/**/*.jsonl` (4,932 files touched in the last 15 days, 256,632 usage-bearing assistant lines).
- Codex rollouts, `~/.codex/sessions/**/rollout-*.jsonl` (508 files, 11,266 `token_count` lines).

## Summary

- A3 holds, with conditions. Dollars per limit percentage point is steady inside a provider and window kind: Claude 5-hour median $1.33 (33 of 35 windows between $1.07 and $1.44), Claude weekly $9.6 to $10.0 in a clean window, Codex weekly $0.48 to $0.54 (coefficient of variation 0.04).
- Alignment by time: hourly spend vs percentage change correlates at 0.91 to 0.97 (Claude 5-hour), 0.89 (Claude weekly), 0.97 (Codex weekly). At 15 minutes it is 0.97 for Codex (using the percentage in rollouts), 0.86 for Codex (using gx's own reading), 0.72 for Claude 5-hour while gx read every 2 minutes, and 0.52 for Claude 5-hour at gx's present 30-minute reading rate.
- The 15-minute limit is the reading cadence and the whole-number percentage, not the spend data. One Claude 5-hour point is about $1.30 and one Claude weekly point about $10, so a 15-minute bar moves the line by 0 or 1 point.
- Conditions: Claude spend must be deduplicated by request ID and message ID (the per-line sum in `ClaudeSessionDays` is 2.1 to 3.5 times too high); Codex has a weekly limit only (no 5-hour limit exists on this account); the line must handle early resets (1 Claude 5-hour, 4 Codex weekly and 2 Claude weekly readings in 14 days) and bad readings (Claude weekly on 2026-12-01).
- Line shape: a step line (value held until the next sample), never a straight line between samples. Start it at the first reading, draw nothing before. Break it at an early reset and mark the break.

## Windows

How windows were built: samples grouped by `resets_at` rounded to the minute, joined when two resets differ by 120 s or less. Window start is reset time minus 5 hours or 7 days. A sample is written only when the percentage or reset time changes, or when the last sample is an hour old (`limitshistory.go:84-99`), so a gap between samples means "unchanged", not "no reading". gx reads every 30 minutes, every 15 near a limit, every 5 during a spend hold (map Notes).

### Claude 5-hour (`claude-5h`)

- 45 windows in the last 14 days, 1,418 samples, 3 to 98 per window (median 13).
- Two reading rates. Until 2026-12-03 the gap between samples had a median of 2.2 minutes (p10 0.4, p90 11.4): about 1,164 samples. From 2026-12-05 the median is 30 minutes (p10 12.9, p90 45): 211 samples. The cause was not probed. The dense era hides nothing at 15 minutes; the sparse era cannot see a percentage change nearer than the reading time.
- Window start times are not on a fixed grid: most start on the hour (07:00, 12:00, 17:00 and so on), a few at :20, :30 or :10 after a reset (2026-12-01 13:30 and 17:20, 2026-12-09 17:20, 2026-12-10 17:10). `resets_at` jitters by 1 second (`13:59:59` vs `14:00:00`) in 44 of 1,418 samples.
- Early reset: 1. The window 2026-12-01 13:30 to 18:30 ended at 17:21 with 90 percent, 66 minutes early. The next sample, 17:23:42, has 0 percent and `resets_at` 22:20. This is the manual reset on 2026-12-01 the map Notes mention.
- No reading at all: no window exists between 2026-12-03 22:00 and 2026-12-05 14:00 (the weekly limit was at 100 percent, so nothing ran). Reading outages inside windows: 185 minutes on 2026-12-01 04:02 (10 percent held), and hour-long gaps that are normal confirming samples.
- First reading after the window start: 2 of 45 windows. 2026-11-30 17:00 first sample at 17:31 with 16 percent; 2026-12-03 07:00 first sample 07:30 with 27 percent.
- Percentage drops inside one `resets_at` value: 0.

### Claude weekly (`claude-weekly`)

- 3 windows: 2026-11-28 14:00 to 2026-12-05 14:00 (165 samples), 2026-12-05 14:00 to 2026-12-12 14:00 (283), and the current one from 2026-12-12 14:00 (3 samples, 2 percent at 15:04).
- Windows are Saturday 14:00 to Saturday 14:00 local, so `resets_at` is stable; 1 second jitter in 102 of 451 samples.
- Two percentage drops inside one `resets_at` value, so a reset without a change of reset time: 2026-12-01 17:35 (100 to 1, the manual reset) and 2026-12-02 18:04 (97 to 50).
- Conflicting readings. After the manual reset the weekly reading went 1, 2, then 90 at 17:46 and 97 at 17:52, then nothing for 24 hours (1,452 minutes), then 50. The 5-hour reading for the same minutes went 0 to 18 percent. Spend from 17:35 to 17:46 was $10.4 (one point is about $10), so 90 cannot be right. Spend from 17:35 on 12-01 to 18:04 on 12-02 was $471.7, which is $9.63 per point for 49 points, so the 50 is right and the 90 and 97 were bad readings (cause not probed). The drop "97 to 50" is not a second reset; it is the first honest reading after the reset.
- Reading outages: 39 hours (2,339 minutes) from 2026-12-03 21:47 (100 percent) to 2026-12-05 13:47, and 1,452 minutes after 12-01 17:52. The hourly confirming sample is missing in both, so gx had no good reading.
- A weekly window can sit at 100 percent for days (2026-12-03 to 12-05), with no spend. It sat at 99 from 2026-12-10 to 12-12 with $0.2 of spend.

### Claude has no "unstarted" window state

In 14 days no Claude sample has `resets_at` equal to receive time plus the window length with 0 percent. A Claude 5-hour window with 0 percent and a future reset time exists (2026-12-10 17:10, 9 samples at 0 percent). Whether gx's own reading starts that window was not probed.

### Codex weekly (`codex-weekly`)

- Codex has no 5-hour limit on this account. `limit-history.json` has no `codex-5h` key at all (all 14 days and the whole file). Every Codex rollout `rate_limits` has `primary` with `window_minutes` 10080 and `secondary` null (11,265 of 11,265 readings). `parseCodexRateLimits` (`server/limits/readingparse.go:123-175`) keeps only windows of 300 or 10080 minutes, so a 5-hour Codex limit would be stored if Codex reported one. The Spend page must show no 5-hour line for Codex.
- 41 reset-value groups in 14 days: 35 are "unstarted" and 6 are real windows.
- Unstarted windows: while nothing has been used (0 percent), Codex returns `resets_at` equal to the reading time plus 7 days, so it moves with every reading (examples: 2026-12-12 06:04 to 13:39, a new "window" every 15 minutes, `resets_at` 12-19 06:04 then 06:19). The real window starts at the first use: 2026-12-12 13:41:39 (`resets_at` 12-19 13:41:39 from 13:54 on).
- `resets_at` jitter inside a real window: 3 s, 85 s, -15 s, -22 s. A tolerance of 120 s is too tight; use 5 minutes.
- Early resets: 4 in 14 days.
  - Window 11-28 10:42 to 12-05 was replaced by a window that starts 2026-12-02 08:18 (its first sample is 18:04, 0 percent). gx has no sample of the old window after 11-30 07:09 (26 percent); the rollouts show it reached 59 percent.
  - That 12-02 08:18 window (0 percent, no use) was replaced by the window that starts 2026-12-03 10:12 (first sample 10:30).
  - 2026-12-10 15:00: window 12-10 10:38 to 12-17 replaced at 95 percent, 6.8 days early.
  - 2026-12-12 06:04: window 12-10 15:01 to 12-17 replaced at 100 percent (it had sat at 100 from 12-11 10:19), 4.8 days early.
- The window 12-03 10:12 to 12-10 10:12 ended on time; after it come two unstarted readings (10:15, 10:30) and then the real window that starts 12-10 10:37.
- Longest outages inside a real window: 1,394 minutes (2026-11-28 21:24, 4 to 5 percent), 549 minutes (11-29 22:00, 26 percent held), 162 minutes.

## Spend method

- Claude: one response per (request ID, message ID) pair, the copy with the most output tokens, earliest timestamp, priced like `ralphloop/metrics/pricing.go` `TurnCost`. Same rule as `ReconcileClaudeResponses` in `ralphloop/metrics/claude_responses.go` on branch `usage-cost-watch-usage-by-group-impl` (read only). Result: 96,419 responses; 25 lines (of 256,632) had no request or message ID and were left out.
- The per-line sum without dedup (what `ClaudeSessionDays` in `ralphloop/metrics/session_days.go` does) is far too high: 2026-11-28 $922.7 vs $272.0, 12-02 $1,505.4 vs $473.5, 12-07 $575.1 vs $162.2, 12-09 $85.5 vs $39.8. Ratio 2.1 to 3.5. The weekly dollars per point below only hold with dedup.
- Codex: per rollout the difference between cumulative `total_token_usage` of consecutive `token_count` lines is one request, priced like `ralphloop/metrics/codex_pricing.go` `CodexRequestCost`, with the model from the last `turn_context`. 11,203 requests. 492 requests have model `codex-auto-review`, which `codexPriceFor` prices as the `sol` family (its price is unknown). No identical `token_count` line was found in two rollouts, so no fork duplicate was seen.
- Spend of other machines, claude.ai chat and Codex cloud use are not in these files. The steady dollars per point suggests they are small on this account.

## Dollars per percentage point

Window spend from the first to the last sample of the window (`spend[t0,t1]`) divided by the percentage gain, windows with a gain of at least 10 points.

| Limit | Windows | Min | Median | Mean | Max | Variation (cv) |
|---|---|---|---|---|---|---|
| Claude 5-hour | 35 | $0.78 | $1.33 | $1.29 | $1.44 | 0.11 |
| Codex weekly | 5 | $0.48 | $0.50 | $0.51 | $0.54 | 0.04 |
| Claude weekly | 2 | $10.01 | | | $21.27 | see below |

- Claude 5-hour: 33 of 35 windows are between $1.07 and $1.44. Outliers: 2026-12-08 19:00 ($0.78, 22 points for $17.1) and 2026-12-01 13:30 ($0.90, 90 points for $81.1, the window that was cut short by the manual reset). A full 5-hour window is about $130 of API-priced spend. Windows from 2026-11-28 to 12-01 run higher ($1.29 to $1.44) than 2026-12-05 to 12-10 ($1.24 to $1.42); no trend.
- Claude weekly, window 2026-12-05 to 12-12 (clean): $991.4 for 99 points, $10.01 per point. The running value stays between $9.52 and $10.01 from the first day on. In the 11-28 window the whole-window figure ($21.27) is wrong because of the reset. Split at the 12-01 reset: before it, $1,138.2 from 11-28 14:00 to 12-01 17:28 for a gain of about 95 points ($11.98 per point, first reading 5 percent); after it, $895.8 from 17:35 on 12-01 to 15:47 on 12-03 for 91 points ($9.84). The earlier Design measured $9.86 to $12.52 (map Notes); this agrees.
- Codex weekly, per real window: 11-28 window $0.50 (gain 26), 12-03 window $0.48 (79 points, $38.3), 12-10 10:38 window $0.54 (90 points), 12-10 15:01 window $0.50 (100 points, $50.0), 12-12 window $0.50 (14 points). With the percentages in the rollouts (all readings, not only the 15-minute poll): $0.505, $0.503, $0.485, $0.541, $0.500, $0.498. A full Codex weekly window is about $50.
- Weekly Claude is about 7.7 times a Claude 5-hour window ($10.0 / $1.30). Both are API-price estimates, not what the plan charges.

## Do jumps line up

15-minute bars (spend per bucket vs percentage change over the bucket, step-after reading):

| Limit | Period | Buckets | Active | Correlation | Notes |
|---|---|---|---|---|---|
| Claude 5-hour | 11-28 to 12-03 (read every ~2 min) | 497 | 352 | 0.72 | 42 active buckets with spend of at least one point and no change; 8 changes with under a quarter of the spend |
| Claude 5-hour | 12-05 to 12-12 (read every ~30 min) | 651 | 264 | 0.52 | 76 and 36 |
| Codex weekly, gx reading | 12-03 to 12-10 | 669 | 46 | 0.86 | 6 and 10 |
| Codex weekly, gx reading | 12-10 to 12-12 | 151 | 31 | 0.86 | 3 and 4 |
| Codex weekly, rollout percentage | 14 days | 113 | 113 | 0.97 | 0 of 55 buckets over $1 had no change; 2 changes under $0.10 |

Hourly and longer:

- Claude 5-hour, hourly bars: 0.97 (dense), 0.91 (sparse). Dollars per point 1.31 and 1.27.
- Claude weekly: hourly 0.89, 6-hourly 0.99, daily 1.00. $9.99 to $10.22 per point.
- Codex weekly, gx reading, hourly: 0.97.
- Intervals between consecutive stored 25 to 35 minute samples: Claude 5-hour 0.991 (157 intervals), Codex weekly 0.97 (98).

Lag: shifting the Claude 5-hour reading in time against the spend (dense era, 15-minute buckets) gives 0.72 at 0 minutes, 0.69 at +5, 0.58 at +10, 0.40 at +15, 0.58 at -5, 0.29 at -15. Spend and reading peak together within 5 minutes; no systematic lag of the percentage was found. A percentage change is seen at most one reading interval late (30 minutes now).

Why the 15-minute value is lower than the hourly value:

- The percentage is a whole number. One Claude 5-hour point is $1.3, one Claude weekly point $10, one Codex point $0.50. A bucket under that spend moves the line 0 or 1 point at random.
- gx sees the percentage only at reading times. The dense Claude era read every 2 minutes; since 2026-12-05 every 30.
- A percentage change is stamped with the time gx read it, not the time of the spend.

The other side of "do they line up": spend with no change. At 15 minutes there are such buckets (Claude 5-hour 42 dense and 76 sparse, Codex 3 to 6) because of the whole-number percentage and the reading time. At one hour there are none (0 for Claude 5-hour and weekly, 0 for Codex). A limit stuck at 100 percent has no spend (Claude 2026-12-03 to 12-05, Codex 2026-12-11 to 12-12 06:04).

## What the limit line needs

Draw between samples: a step line.

- Samples are written on change and every hour, so the percentage between two samples is the earlier sample's value. A straight line from a change to the next hourly confirming sample would draw a ramp that never happened (for example Codex 86 percent held from 2026-12-10 22:10 to 12-11 08:40).
- The step goes up at the sample's `received_at`. The true change happened up to one reading interval earlier (30 minutes now, 15 near a limit, 5 in a hold). Accept that, or show a ramp from the previous reading; the previous reading time is not stored for unchanged readings, so it cannot be done exactly.
- Extend the last step to now using the `latest` entry in `limit-history.json` (it may be newer than the last sample).
- Codex option: the rollouts carry the percentage on every request (11,265 readings in 14 days, correlation 0.97 at 15 minutes against 0.86 for gx's reading). Use them only if a finer Codex line is wanted; the poll is enough for a first version.

Before the first reading of a window: draw nothing.

- Windows start at `resets_at` minus 5 hours or 7 days, but the first reading can come late (2 of 45 Claude 5-hour windows; the first reading was 16 and 27 percent). Do not draw 0 percent back to the window start.
- Codex unstarted state: a reading of 0 percent with `resets_at` equal to the reading time plus 7 days is not a window yet. Show the bars empty and no line, and use the real window only from the first sample with a percentage above 0 or a stable `resets_at`. Do not take "the current Codex window start" from an unstarted reading: it moves every poll.
- If the first reading is above about 5 percent, start the line at that reading and mark the gap as "no reading before"; the bars before it still show.

Early reset: end the line and start a new one.

- Detect two ways. First, `resets_at` changes by more than 5 minutes while the old one was still in the future (Claude 5-hour 1 time, Codex weekly 4 times in 14 days). Second, the percentage drops inside one `resets_at` value (Claude weekly 12-01 17:35, 100 to 1, `resets_at` unchanged). Use both rules: the drop rule alone misses the Codex case where a 100 percent window is replaced by an unstarted window with 0.
- Mark the reset time with a vertical line labeled "reset early". Start the new segment at the first sample after it. For the window bounds on the page, use the latest sample's `resets_at` minus the span (the Codex start moves to the real first use, 2026-12-12 13:41).
- Group the resets by rounding to the minute and merging when they differ by up to 5 minutes (Claude 1 s jitter, Codex up to 85 s).
- Suspicious readings: a rise of more than a plausible spend (Claude weekly 2 to 90 in 7 minutes on 2026-12-01) cannot be told apart from a real jump by the percentage alone. A guard is to compare with spend: a rise of N points needs at least N times the dollars per point over a few windows, minus slack. Not required for the first version; list as a known glitch.
- Hold at 100 percent: a limit pinned at 100 has no spend; draw the flat line and let the bars be empty.
- A reading outage (no hourly confirming sample for more than two hours, seen twice) should break the line instead of carrying the last value. Check `latest.received_at` against now.

## Recommendation on A3

A3 holds. Keep it, with these changes in the Destination or notes:

- Say "the line follows spend" in terms of dollars per point per provider window kind, and show it only for what exists: Claude 5-hour, Claude weekly, Codex weekly. There is no Codex 5-hour line.
- The build needs deduplicated Claude spend (the usage-by-group per-response store, as the map already depends on). The per-line transcript sum breaks the match by a factor of 2 to 3.5.
- Expect a visible lag and noise at 15 minutes for Claude. At the present 30-minute reading rate the Claude 5-hour line aligns with 15-minute bars at about 0.5 and with hourly bars at 0.9. If a sharper Claude 5-hour line is wanted, raise the reading rate inside an open 5-hour window; this is a cost question, not a data question. For Codex the reading is good enough.
- Handle early resets and the "unstarted" Codex state as above, and treat 3 Claude weekly readings on 2026-12-01 as known-bad.

## Not probed

- Why Claude 5-hour readings were every 2 minutes until 2026-12-03 and every 30 minutes after (a different reading source before? not checked).
- Why the weekly Claude readings on 2026-12-01 17:46 and 17:52 were 90 and 97.
- Whether gx's own reading starts a Claude 5-hour window (windows with 0 percent exist).
- Spend by Agent group; only totals per provider were compared with the limits.
- Codex `codex-auto-review` price (priced as `sol`; 492 requests).
- Claude spend before 2026-11-27 (files older than 15 days were not read).

## Probe commands

Set a scratch directory, make the folders, and copy the limit history. The extract scripts read the transcript and rollout files and write compact copies; nothing is written outside `$SCRATCH`.

```sh
export SCRATCH=<an empty scratch directory>
mkdir -p $SCRATCH/data
cp ~/.local/state/gx/limit-history.json $SCRATCH/data/
```

Write each script below to `$SCRATCH/<name>`. Run them with `python3 -I` and the `SCRATCH` variable set (the scripts read it).

```sh
python3 -I $SCRATCH/extract_claude.py ~/.claude/projects $SCRATCH/data/claude.jsonl 15
python3 -I $SCRATCH/extract_codex.py ~/.codex/sessions $SCRATCH/data/codex.jsonl 15
python3 -I $SCRATCH/windows.py $SCRATCH/data/limit-history.json 14
python3 -I $SCRATCH/dump.py $SCRATCH/data/limit-history.json codex-weekly "12-10 08:00" "12-12 15:00"
python3 -I $SCRATCH/dump.py $SCRATCH/data/limit-history.json claude-weekly "12-01 15:00" "12-03 18:00"
python3 -I $SCRATCH/dump.py $SCRATCH/data/limit-history.json claude-5h "12-01 17:00" "12-01 18:10"
python3 -I $SCRATCH/anoms.py $SCRATCH/data/limit-history.json claude-weekly
python3 -I $SCRATCH/anoms.py $SCRATCH/data/limit-history.json claude-5h
python3 -I $SCRATCH/a1_daily.py
python3 -I $SCRATCH/a2_windows.py
python3 -I $SCRATCH/a3_intervals.py
python3 -I $SCRATCH/a4_weekly.py
python3 -I $SCRATCH/a5_codex.py
python3 -I $SCRATCH/a6_claude_buckets.py
python3 -I $SCRATCH/a7_windowtable.py
python3 -I $SCRATCH/a8_lag.py
python3 -I $SCRATCH/a9_reset.py
```

Run the last nine with `SCRATCH` exported, as above. The dates are local time; the analysis is tied to the data of 2026-12-12 (the `now` of the history) and the dates in the scripts (windows `11-28` to `12-12`) must be moved for a later run. Output is not pasted here.

`extract_claude.py`

```python
import json, os, sys, time

SRC, OUT, DAYS = sys.argv[1], sys.argv[2], int(sys.argv[3])
cut = time.time() - DAYS * 86400
n_files = n_lines = n_asst = 0
with open(OUT, "w") as out:
    for root, _, files in os.walk(SRC):
        for fn in files:
            if not fn.endswith(".jsonl"):
                continue
            p = os.path.join(root, fn)
            try:
                if os.path.getmtime(p) < cut:
                    continue
            except OSError:
                continue
            n_files += 1
            with open(p, errors="replace") as f:
                for line in f:
                    n_lines += 1
                    if '"type":"assistant"' not in line:
                        continue
                    try:
                        e = json.loads(line)
                    except Exception:
                        continue
                    if e.get("type") != "assistant":
                        continue
                    m = e.get("message") or {}
                    u = m.get("usage")
                    if not u:
                        continue
                    cc = u.get("cache_creation") or {}
                    n_asst += 1
                    out.write(json.dumps({
                        "t": e.get("timestamp"), "rid": e.get("requestId"), "mid": m.get("id"),
                        "model": m.get("model"), "in": u.get("input_tokens", 0) or 0,
                        "out": u.get("output_tokens", 0) or 0,
                        "cr": u.get("cache_read_input_tokens", 0) or 0,
                        "cw": u.get("cache_creation_input_tokens", 0) or 0,
                        "cw1h": cc.get("ephemeral_1h_input_tokens", 0) or 0,
                        "f": os.path.basename(p)[:8],
                    }) + "\n")
print("files", n_files, "lines", n_lines, "assistant", n_asst)
```

`extract_codex.py`

```python
import json, os, sys, time

SRC, OUT, DAYS = sys.argv[1], sys.argv[2], int(sys.argv[3])
cut = time.time() - DAYS * 86400
n_files = n_tc = 0
with open(OUT, "w") as out:
    for root, _, files in os.walk(SRC):
        for fn in files:
            if not (fn.startswith("rollout-") and fn.endswith(".jsonl")):
                continue
            p = os.path.join(root, fn)
            if os.path.getmtime(p) < cut:
                continue
            n_files += 1
            sid = None
            model = ""
            with open(p, errors="replace") as f:
                for line in f:
                    if '"session_meta"' in line[:200]:
                        try:
                            sid = json.loads(line)["payload"]["id"]
                        except Exception:
                            pass
                        continue
                    if '"turn_context"' in line[:200]:
                        try:
                            model = json.loads(line)["payload"].get("model", model)
                        except Exception:
                            pass
                        continue
                    if '"token_count"' not in line[:300]:
                        continue
                    try:
                        e = json.loads(line)
                    except Exception:
                        continue
                    pl = e.get("payload") or {}
                    if pl.get("type") != "token_count":
                        continue
                    info = pl.get("info") or {}
                    tot = info.get("total_token_usage") or {}
                    last = info.get("last_token_usage") or {}
                    rl = pl.get("rate_limits") or {}
                    pr = rl.get("primary") or {}
                    se = rl.get("secondary") or {}
                    n_tc += 1
                    out.write(json.dumps({
                        "t": e.get("timestamp"), "sid": sid or fn[-42:-6], "model": model,
                        "in": tot.get("input_tokens"), "ca": tot.get("cached_input_tokens"),
                        "cw": tot.get("cache_write_input_tokens"), "out": tot.get("output_tokens"),
                        "prompt": last.get("input_tokens"),
                        "p": [pr.get("used_percent"), pr.get("window_minutes"), pr.get("resets_at")] if pr else None,
                        "s": [se.get("used_percent"), se.get("window_minutes"), se.get("resets_at")] if se else None,
                    }) + "\n")
print("files", n_files, "token_count", n_tc)
```

`spendlib.py` (a copy of the price tables in `ralphloop/metrics/pricing.go` and `codex_pricing.go` as of 2026-12-12)

```python
import json, os, datetime as dt, bisect

D = os.environ["SCRATCH"] + "/data/"

# Claude prices (USD per MTok): input, write5m, write1h, read, output. Copy of
# ralphloop/metrics/pricing.go; (tier, version) -> tuple.
PRICES = {
    ("fable", "5-2"): (8, 10, 16, 0.20, 40), ("fable", "5-1"): (10, 12.5, 20, 0.25, 50), ("fable", "5"): (10, 12.5, 20, 1, 50),
    ("mythos", "5-2"): (8, 10, 16, 0.20, 40), ("mythos", "5-1"): (10, 12.5, 20, 0.25, 50), ("mythos", "5"): (10, 12.5, 20, 1, 50),
    ("opus", "5-5"): (4, 5, 8, 0.20, 20), ("opus", "5"): (5, 6.25, 10, 0.5, 25), ("opus", "4-8"): (5, 6.25, 10, 0.5, 25),
    ("opus", "4-7"): (5, 6.25, 10, 0.5, 25), ("opus", "4-6"): (5, 6.25, 10, 0.5, 25), ("opus", "4-5"): (5, 6.25, 10, 0.5, 25),
    ("opus", "4-1"): (15, 18.75, 30, 1.5, 75), ("opus", "4"): (15, 18.75, 30, 1.5, 75),
    ("sonnet", "5-5"): (2, 2.5, 4, 0.10, 10), ("sonnet", "5"): (2, 2.5, 4, 0.20, 10), ("sonnet", "4-6"): (3, 3.75, 6, 0.3, 15),
    ("sonnet", "4-5"): (3, 3.75, 6, 0.3, 15), ("sonnet", "4"): (3, 3.75, 6, 0.3, 15),
    ("haiku", "5-5"): (0.10, 0.125, 0.20, 0.01, 0.50), ("haiku", "4-5"): (1, 1.25, 2, 0.10, 5),
}
HAIKU55_LONG = (0.50, 0.625, 1, 0.05, 2.50)
import re
PAT = re.compile(r"(fable|mythos|opus|sonnet|haiku)((?:-\d+)*)")


def price(model):
    m = PAT.search((model or "").lower())
    if not m:
        tier, ver = "sonnet", ""
    else:
        tier = m.group(1)
        ver = "-".join(p for p in m.group(2).split("-") if p and len(p) < 8)
    if (tier, ver) in PRICES:
        return tier, ver, PRICES[(tier, ver)]
    # newest row of tier = first in insertion order
    for (t, v), p in PRICES.items():
        if t == tier:
            return t, v, p
    return "sonnet", "5-5", PRICES[("sonnet", "5-5")]


def turn_cost(r):
    tier, ver, p = price(r["model"])
    occ = r["in"] + r["cr"] + r["cw"]
    if (tier, ver) == ("haiku", "5-5") and occ > 100_000:
        p = HAIKU55_LONG
    w5 = r["cw"] - r["cw1h"]
    return (r["in"] * p[0] + w5 * p[1] + r["cw1h"] * p[2] + r["cr"] * p[3] + r["out"] * p[4]) / 1e6


def ts(s):
    return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()


def load_claude():
    """Return (responses, stats). One response per (requestId, messageId)."""
    groups = {}
    nolds = 0
    raw = 0
    for line in open(D + "claude.jsonl"):
        r = json.loads(line)
        raw += 1
        if not r["t"]:
            continue
        r["ts"] = ts(r["t"])
        if not r["rid"] or not r["mid"]:
            nolds += 1
            continue
        k = (r["rid"], r["mid"])
        g = groups.get(k)
        if g is None:
            groups[k] = {"best": r, "at": r["ts"]}
        else:
            g["at"] = min(g["at"], r["ts"])
            if r["out"] > g["best"]["out"]:
                g["best"] = r
    resp = []
    for g in groups.values():
        b = dict(g["best"])
        b["ts"] = g["at"]
        b["cost"] = turn_cost(b)
        resp.append(b)
    resp.sort(key=lambda x: x["ts"])
    return resp, {"raw": raw, "missing_ids": nolds, "responses": len(resp)}


def load_naive_claude():
    """Every assistant line priced, without dedup (what ClaudeSessionDays does)."""
    out = []
    for line in open(D + "claude.jsonl"):
        r = json.loads(line)
        if not r["t"]:
            continue
        r["ts"] = ts(r["t"])
        r["cost"] = turn_cost(r)
        out.append(r)
    out.sort(key=lambda x: x["ts"])
    return out


# Codex prices copy of ralphloop/metrics/codex_pricing.go: (normal, long) rate = (input, cached, output)
CODEX = [
    ("gpt-6.2-astra", (8, .4, 40), (16, .8, 60)), ("gpt-6.2-sol", (2, .1, 10), (4, .2, 15)),
    ("gpt-6.1-sol", (2, .1, 10), (4, .2, 15)), ("gpt-6.1-terra", (1, .05, 5), (2, .1, 7.5)),
    ("gpt-6-astra", (10, 1, 50), (20, 2, 75)), ("gpt-6-sol", (2, .2, 10), (4, .4, 15)),
    ("gpt-6-luna", (.1, .01, .5), (.2, .02, .75)), ("gpt-5.6-sol", (5, .5, 30), (10, 1, 45)),
    ("gpt-5.6-terra", (2, .2, 12), (4, .4, 18)), ("gpt-5.6-luna", (.2, .02, 1.2), (.4, .04, 1.8)),
    ("gpt-5.5", (5, .5, 30), (10, 1, 45)), ("gpt-5.4", (2.5, .25, 15), (5, .5, 22.5)),
    ("gpt-5.4-mini", (.75, .075, 4.5), (.75, .075, 4.5)), ("gpt-5.3-codex", (1.75, .175, 14), (1.75, .175, 14)),
]


def codex_price(model):
    for m, n, l in CODEX:
        if m == model:
            return n, l
    fam = "sol"
    for part in (model or "").split("-"):
        if part in ("astra", "terra", "luna"):
            fam = part
    for m, n, l in CODEX:
        if m.endswith("-" + fam):
            return n, l


def load_codex():
    """Per-request records from cumulative totals, per session, in file order.
    Returns (requests, rate_samples, stats)."""
    reqs, rates = [], []
    prev = {}
    seen_dup = 0
    seen = set()
    models = {}
    for line in open(D + "codex.jsonl"):
        r = json.loads(line)
        if r["in"] is None or not r["t"]:
            continue
        key = (r["t"], r["in"], r["ca"], r["out"], r["cw"])
        sid = r["sid"]
        p = prev.get(sid, (0, 0, 0, 0))
        cur = (r["in"] or 0, r["ca"] or 0, r["cw"] or 0, r["out"] or 0)
        d = [max(c - q, 0) for c, q in zip(cur, p)]
        prev[sid] = cur
        t = ts(r["t"])
        if r["p"] and r["p"][0] is not None:
            rates.append({"ts": t, "pct": r["p"][0], "mins": r["p"][1], "reset": r["p"][2], "sid": sid})
        if r["s"] and r["s"][0] is not None:
            rates.append({"ts": t, "pct": r["s"][0], "mins": r["s"][1], "reset": r["s"][2], "sid": sid, "sec": True})
        if not any(d):
            continue
        if key in seen:
            seen_dup += 1
        seen.add(key)
        n, l = codex_price(r["model"])
        rate = l if (r["prompt"] or 0) > 272_000 else n
        unc = max(d[0] - d[1] - d[2], 0)
        cost = (unc * rate[0] + d[1] * rate[1] + d[2] * rate[0] * 1.25 + d[3] * rate[2]) / 1e6
        models[r["model"]] = models.get(r["model"], 0) + 1
        reqs.append({"ts": t, "cost": cost, "sid": sid, "model": r["model"], "dup": key in seen})
    reqs.sort(key=lambda x: x["ts"])
    rates.sort(key=lambda x: x["ts"])
    return reqs, rates, {"dups_same_key_other_session": seen_dup, "models": models}


def load_limits():
    d = json.load(open(D + "limit-history.json"))
    return d["samples"]


def fmt(t):
    return dt.datetime.fromtimestamp(t).astimezone().strftime("%m-%d %H:%M")


def cum_index(items):
    """prefix sums of cost by ts for fast range queries"""
    ts_ = [x["ts"] for x in items]
    cs = [0.0]
    for x in items:
        cs.append(cs[-1] + x["cost"])
    return ts_, cs


def spend(idx, a, b):
    ts_, cs = idx
    return cs[bisect.bisect_right(ts_, b)] - cs[bisect.bisect_right(ts_, a)]
```

`windows.py`

```python
import json, sys, datetime as dt, collections

DATA = sys.argv[1]
DAYS = int(sys.argv[2]) if len(sys.argv) > 2 else 14
d = json.load(open(DATA))
now = max(s["received_at"] for v in d["samples"].values() for s in v)
cut = now - DAYS * 86400
fmt = lambda t: dt.datetime.fromtimestamp(t).astimezone().strftime("%m-%d %H:%M")
for lid, ss in sorted(d["samples"].items()):
    span = 5 * 3600 if lid.endswith("5h") else 7 * 86400
    print("==", lid, "total samples", len(ss), "first", fmt(ss[0]["received_at"]), "last", fmt(ss[-1]["received_at"]))
    by = collections.OrderedDict()
    for s in ss:
        if s["received_at"] < cut:
            continue
        by.setdefault(s["resets_at"], []).append(s)
    prev_end = None
    for r, v in by.items():
        pcts = [x["used_percentage"] for x in v]
        mono = all(b >= a for a, b in zip(pcts, pcts[1:]))
        first, last = v[0]["received_at"], v[-1]["received_at"]
        start = r - span
        flag = []
        if not mono:
            flag.append("NONMONO")
        if first > start + span * 0.2:
            flag.append("firstlate%.0fmin" % ((first - start) / 60))
        if last < r - span * 0.2 and (prev_end is None or True):
            flag.append("endsearly%.0fmin" % ((r - last) / 60))
        print(" win %s -> %s n=%d pct %.1f..%.1f first@%s last@%s %s" % (
            fmt(start), fmt(r), len(v), pcts[0], max(pcts), fmt(first), fmt(last), " ".join(flag)))
```

`dump.py`

```python
import json, sys, datetime as dt

DATA, LID, FROM, TO = sys.argv[1:5]
d = json.load(open(DATA))
print("keys", list(d["samples"].keys()), "latest", list(d["latest"].keys()))
f = lambda t: dt.datetime.fromtimestamp(t).astimezone().strftime("%m-%d %H:%M:%S")
lo = dt.datetime.strptime("2026-" + FROM, "%Y-%m-%d %H:%M").astimezone().timestamp()
hi = dt.datetime.strptime("2026-" + TO, "%Y-%m-%d %H:%M").astimezone().timestamp()
for s in d["samples"].get(LID, []):
    if lo <= s["received_at"] <= hi:
        print(f(s["received_at"]), "pct", s["used_percentage"], "resets", f(s["resets_at"]))
```

`anoms.py`

```python
import json, sys, datetime as dt

DATA, LID = sys.argv[1:3]
d = json.load(open(DATA))
f = lambda t: dt.datetime.fromtimestamp(t).astimezone().strftime("%m-%d %H:%M:%S")
prev = None
for s in d["samples"][LID]:
    if s["received_at"] < dt.datetime(2026, 11, 26).timestamp():
        prev = s
        continue
    if prev:
        drop = s["used_percentage"] < prev["used_percentage"]
        rchg = abs(s["resets_at"] - prev["resets_at"]) > 120
        if drop or rchg:
            print(f(prev["received_at"]), prev["used_percentage"], "->", f(s["received_at"]), s["used_percentage"],
                  "resets", f(prev["resets_at"]), "->", f(s["resets_at"]), "DROP" if drop else "", "RCHG" if rchg else "")
    prev = s
```

`a1_daily.py`

```python
import os, sys, collections, datetime as dt
sys.path.insert(0, os.environ["SCRATCH"])
import spendlib as L

resp, st = L.load_claude()
print("claude", st)
naive = L.load_naive_claude()
creq, crates, cst = L.load_codex()
print("codex requests", len(creq), cst)


def day(t):
    return dt.datetime.fromtimestamp(t).astimezone().strftime("%m-%d")


by = collections.defaultdict(lambda: [0.0, 0.0, 0.0])
for r in resp:
    by[day(r["ts"])][0] += r["cost"]
for r in naive:
    by[day(r["ts"])][1] += r["cost"]
for r in creq:
    by[day(r["ts"])][2] += r["cost"]
print("day  claude_dedup  claude_naive  codex")
for d in sorted(by)[-16:]:
    print(d, "%10.1f %10.1f %8.1f" % tuple(by[d]))
```

`a2_windows.py`

```python
import os, sys, collections, statistics as S
sys.path.insert(0, os.environ["SCRATCH"])
import spendlib as L

resp, _ = L.load_claude()
creq, crates, _ = L.load_codex()
idx = {"claude": L.cum_index(resp), "codex": L.cum_index(creq)}
samples = L.load_limits()
now = max(s["received_at"] for v in samples.values() for s in v)
cut14 = now - 14 * 86400


def windows(lid):
    span = 5 * 3600 if lid.endswith("5h") else 7 * 86400
    out = []
    for s in samples.get(lid, []):
        if s["received_at"] < cut14 - span:
            continue
        r = round(s["resets_at"] / 60) * 60
        if out and abs(out[-1]["reset"] - r) <= 120:
            out[-1]["s"].append(s)
        else:
            out.append({"reset": r, "s": [s]})
    return span, out


rows = []
for lid in ["claude-5h", "claude-weekly", "codex-weekly"]:
    prov = lid.split("-")[0]
    span, ws = windows(lid)
    print("==", lid)
    for w in ws:
        ss = w["s"]
        if ss[-1]["received_at"] < cut14:
            continue
        start = w["reset"] - span
        t0, t1 = ss[0]["received_at"], ss[-1]["received_at"]
        p0, p1 = ss[0]["used_percentage"], max(x["used_percentage"] for x in ss)
        # first sample time at the max
        sp_all = L.spend(idx[prov], t0, t1)
        sp_win = L.spend(idx[prov], start, min(t1, w["reset"]))
        dp = p1 - p0
        per = sp_all / dp if dp >= 10 else None
        perw = sp_win / p1 if (p1 >= 10 and p0 <= 5) else None
        print(" %s -> %s n=%3d p %5.1f->%5.1f  spend[t0,t1]=$%7.1f spend[start,t1]=$%7.1f  $/pt(delta)=%s $/pt(from start)=%s" % (
            L.fmt(start), L.fmt(w["reset"]), len(ss), p0, p1, sp_all, sp_win,
            "%.2f" % per if per else "  -  ", "%.2f" % perw if perw else "  -  "))
        if per:
            rows.append((lid, per))
        if perw:
            rows.append((lid + "-fs", perw))
print()
by = collections.defaultdict(list)
for k, v in rows:
    by[k].append(v)
for k, v in sorted(by.items()):
    v.sort()
    print(k, "n=%d min %.2f median %.2f mean %.2f max %.2f cv %.2f" % (len(v), v[0], S.median(v), S.mean(v), v[-1], (S.pstdev(v) / S.mean(v)) if len(v) > 1 else 0))
```

`a3_intervals.py`

```python
import os, sys, collections, statistics as S, math
sys.path.insert(0, os.environ["SCRATCH"])
import spendlib as L

resp, _ = L.load_claude()
creq, crates, _ = L.load_codex()
idx = {"claude": L.cum_index(resp), "codex": L.cum_index(creq)}
samples = L.load_limits()
now = max(s["received_at"] for v in samples.values() for s in v)
cut14 = now - 14 * 86400


def corr(x, y):
    if len(x) < 3:
        return float("nan")
    mx, my = S.mean(x), S.mean(y)
    sx = math.sqrt(sum((a - mx) ** 2 for a in x))
    sy = math.sqrt(sum((b - my) ** 2 for b in y))
    return sum((a - mx) * (b - my) for a, b in zip(x, y)) / (sx * sy) if sx and sy else float("nan")


def intervals(lid, maxgap, mingap=0):
    out = []
    ss = [s for s in samples[lid] if s["received_at"] >= cut14]
    for a, b in zip(ss, ss[1:]):
        if abs(a["resets_at"] - b["resets_at"]) > 120:
            continue
        g = b["received_at"] - a["received_at"]
        if g > maxgap or g < mingap:
            continue
        out.append((a["received_at"], b["received_at"], b["used_percentage"] - a["used_percentage"]))
    return out


def report(lid, prov, maxgap, mingap, label):
    iv = intervals(lid, maxgap, mingap)
    if not iv:
        print(label, "none")
        return
    ppp = {"claude-5h": 1.32, "claude-weekly": 10.0, "codex-weekly": 0.5}[lid]
    for lag in (0, 15, 30, 45):
        sp = [L.spend(idx[prov], a - lag * 60, b - lag * 60) for a, b, _ in iv]
        dp = [d for _, _, d in iv]
        print(" %s lag=%2dmin n=%d corr=%.3f" % (label, lag, len(iv), corr(sp, dp)))
    sp = [L.spend(idx[prov], a, b) for a, b, _ in iv]
    dp = [d for _, _, d in iv]
    jumps = [(s, d) for s, d in zip(sp, dp) if d >= 1]
    quiet = [(s, d) for s, d in zip(sp, dp) if d == 0]
    print("   dp>=1 intervals %d: with spend < 0.25*expected(dp*%.2f): %d ; dp==0 intervals %d: with spend > 1 pt worth ($%.2f): %d" % (
        len(jumps), ppp, sum(1 for s, d in jumps if s < 0.25 * d * ppp), len(quiet), ppp, sum(1 for s, d in quiet if s > ppp)))
    tot_sp, tot_dp = sum(sp), sum(d for d in dp if d > 0)
    print("   total spend $%.1f, total dp %.0f -> $/pt %.2f" % (tot_sp, tot_dp, tot_sp / tot_dp if tot_dp else 0))


print("claude-5h dense (gap<=10min)")
report("claude-5h", "claude", 600, 0, "dense")
print("claude-5h 25-35min gaps")
report("claude-5h", "claude", 2100, 1500, "30min")
print("claude-weekly gap<=35min")
report("claude-weekly", "claude", 2100, 0, "30min")
print("codex-weekly gap 10-20 min")
report("codex-weekly", "codex", 1200, 600, "15min")
print("codex-weekly gap<=35min")
report("codex-weekly", "codex", 2100, 0, "30min")

# Codex rollouts: per-request percent
print()
print("Codex rollout primary window (weekly) readings")
mins = collections.Counter(r["mins"] for r in crates if not r.get("sec"))
print("window_minutes seen:", dict(mins), "secondary readings:", sum(1 for r in crates if r.get("sec")))
rr = [r for r in crates if not r.get("sec") and r["ts"] >= cut14 and r["mins"] == 10080]
# collapse: sort globally, track change events
rr.sort(key=lambda r: r["ts"])
ev = []
last = None
for r in rr:
    if last and abs(r["reset"] - last["reset"]) <= 120 and r["pct"] != last["pct"]:
        ev.append((last["ts"], r["ts"], r["pct"] - last["pct"]))
    if not last or r["pct"] != last["pct"] or abs(r["reset"] - last["reset"]) > 120:
        last = r
print("change events", len(ev), "of readings", len(rr))
if ev:
    sp = [L.spend(idx["codex"], a, b) for a, b, _ in ev]
    dp = [d for _, _, d in ev]
    print("corr(spend between readings, dp) = %.3f" % corr(sp, dp))
    # effective $/pt on events with small gaps
    small = [(s, d) for s, d, (a, b, _) in zip(sp, dp, ev) if b - a < 1800 and d > 0]
    print("events gap<30min: n=%d total $%.1f total dp %.0f -> $/pt %.3f" % (len(small), sum(s for s, _ in small), sum(d for _, d in small), sum(s for s, _ in small) / sum(d for _, d in small)))
    per = sorted(s / d for s, d in small)
    print("per-event $/pt: p10 %.2f p50 %.2f p90 %.2f" % (per[len(per) // 10], per[len(per) // 2], per[len(per) * 9 // 10]))
```

`a3_intervals.py` note: its last block (Codex rollout change events merged across sessions) mixes stale readings of other sessions and gives a low 0.289; the numbers in this file come from `a5_codex.py`, which uses the running maximum.

`a4_weekly.py` (the first row of each window uses the previous window's last sample; ignore it)

```python
import os, sys, bisect
sys.path.insert(0, os.environ["SCRATCH"])
import spendlib as L

resp, _ = L.load_claude()
idx = L.cum_index(resp)
ss = L.load_limits()["claude-weekly"]
import datetime as dt


def at(t):
    # last sample at or before t (step-after)
    best = None
    for s in ss:
        if s["received_at"] <= t:
            best = s
        else:
            break
    return best


for start, end in [("2026-11-28 14:00", "2026-12-05 14:00"), ("2026-12-05 14:00", "2026-12-12 15:00")]:
    a = dt.datetime.strptime(start, "%Y-%m-%d %H:%M").astimezone().timestamp()
    b = dt.datetime.strptime(end, "%Y-%m-%d %H:%M").astimezone().timestamp()
    print("window", start, "->", end)
    t = a
    prev_sp, prev_p = 0.0, 0.0
    while t <= b:
        s = at(t)
        sp = L.spend(idx, a, t)
        p = s["used_percentage"] if s else None
        if p is not None:
            print("  %s  pct %5.1f  cum $%7.1f  cum$/pt %5.2f | day $%6.1f dpct %5.1f" % (L.fmt(t), p, sp, sp / p if p >= 5 else 0, sp - prev_sp, p - prev_p))
            prev_sp, prev_p = sp, p
        t += 86400 / 2
print()
# the Dec 1 manual reset segment
a = dt.datetime(2026, 12, 1, 17, 35).astimezone().timestamp()
print("spend 12-01 17:35 -> 12-03 15:47 (pct 1 -> 92):", L.spend(idx, a, dt.datetime(2026, 12, 3, 15, 47).astimezone().timestamp()))
print("spend 11-28 14:00 -> 12-01 17:28 (pct 5? -> 100):", L.spend(idx, dt.datetime(2026, 11, 28, 14, 0).astimezone().timestamp(), dt.datetime(2026, 12, 1, 17, 28).astimezone().timestamp()))
```

`a5_codex.py`

```python
import os, sys, math, statistics as S
sys.path.insert(0, os.environ["SCRATCH"])
import spendlib as L

creq, crates, cst = L.load_codex()
idx = L.cum_index(creq)
rr = sorted([r for r in crates if not r.get("sec") and r["mins"] == 10080], key=lambda r: r["ts"])
print("readings", len(rr), "first", L.fmt(rr[0]["ts"]), "last", L.fmt(rr[-1]["ts"]))

# running max per reset window (round resets to minute, merge within 120s)
wins = []
for r in rr:
    rs = round(r["reset"] / 60) * 60
    if wins and abs(wins[-1]["reset"] - rs) <= 120:
        wins[-1]["r"].append(r)
    else:
        wins.append({"reset": rs, "r": [r]})
print("rollout-reading windows (by reset +-2min):", len(wins))
for w in wins:
    if len(w["r"]) < 30:
        continue
    r = w["r"]
    mx = max(x["pct"] for x in r)
    st = w["reset"] - 7 * 86400
    sp = L.spend(idx, r[0]["ts"], r[-1]["ts"])
    print("  %s -> %s n=%d pct %.0f..%.0f spend $%.1f -> $/pt %.3f (sessions %d)" % (
        L.fmt(st), L.fmt(w["reset"]), len(r), r[0]["pct"], mx, sp, sp / (mx - r[0]["pct"]) if mx - r[0]["pct"] >= 5 else 0, len({x["sid"] for x in r})))

# stale-reading check: readings lower than the running max
stale = 0
tot = 0
for w in wins:
    m = -1
    for x in w["r"]:
        tot += 1
        if x["pct"] < m:
            stale += 1
        m = max(m, x["pct"])
print("readings below the running max in their window:", stale, "of", tot)

# 15-minute buckets: dp (running max) vs spend
B = 900
buckets = {}
for w in wins:
    m = None
    last_t = None
    for x in w["r"]:
        if m is None:
            m = x["pct"]
            last_t = x["ts"]
            continue
        if x["pct"] > m:
            b = int(x["ts"] // B)
            buckets.setdefault(b, 0)
            buckets[b] += x["pct"] - m
            m = x["pct"]
sp_b = {}
for r in creq:
    sp_b[int(r["ts"] // B)] = sp_b.get(int(r["ts"] // B), 0) + r["cost"]
keys = sorted(set(buckets) | set(sp_b))
now = max(r["ts"] for r in rr)
keys = [k for k in keys if k * B >= now - 14 * 86400]
dp = [buckets.get(k, 0) for k in keys]
sp = [sp_b.get(k, 0) for k in keys]


def corr(x, y):
    mx, my = S.mean(x), S.mean(y)
    sx = math.sqrt(sum((a - mx) ** 2 for a in x))
    sy = math.sqrt(sum((b - my) ** 2 for b in y))
    return sum((a - mx) * (b - my) for a, b in zip(x, y)) / (sx * sy)


print("15-min buckets with any codex activity:", len(keys), "corr(spend, dp) at lag 0: %.3f" % corr(sp, dp))
for lag in (1, 2):  # dp bucket lags spend bucket by `lag` buckets
    sp_l = [sp_b.get(k - lag, 0) for k in keys]
    print("  spend shifted earlier by %d bucket(s): corr %.3f" % (lag, corr(sp_l, dp)))
pos = [(s, d) for s, d in zip(sp, dp) if d > 0]
print("buckets with dp>0: %d, total spend in them $%.1f, total dp %.0f -> $/pt %.3f" % (len(pos), sum(s for s, _ in pos), sum(d for _, d in pos), sum(s for s, _ in pos) / sum(d for _, d in pos)))
print("buckets with spend>$1 but dp==0:", sum(1 for s, d in zip(sp, dp) if s > 1 and d == 0), "of", sum(1 for s in sp if s > 1))
print("buckets with dp>0 but spend<$0.1:", sum(1 for s, d in zip(sp, dp) if d > 0 and s < 0.1))
print("total spend in buckets $%.1f, total dp %.0f -> $/pt %.3f" % (sum(sp), sum(dp), sum(sp) / sum(dp)))
```

`a6_claude_buckets.py`

```python
import os, sys, math, statistics as S, bisect, datetime as dt
sys.path.insert(0, os.environ["SCRATCH"])
import spendlib as L

resp, _ = L.load_claude()
sb = {}
B = 900
for r in resp:
    k = int(r["ts"] // B)
    sb[k] = sb.get(k, 0) + r["cost"]
samples = L.load_limits()
CL = sb


def corr(x, y):
    mx, my = S.mean(x), S.mean(y)
    sx = math.sqrt(sum((a - mx) ** 2 for a in x))
    sy = math.sqrt(sum((b - my) ** 2 for b in y))
    return sum((a - mx) * (b - my) for a, b in zip(x, y)) / (sx * sy) if sx and sy else float("nan")


creq, _, _ = L.load_codex()
cb = {}
for r in creq:
    k = int(r["ts"] // B)
    cb[k] = cb.get(k, 0) + r["cost"]


def run(lid, t_from, t_to, ppp, label, bucket=B):
    sb = cb if lid.startswith("codex") else CL
    ss = samples[lid]
    ts_ = [s["received_at"] for s in ss]

    def state(t):
        i = bisect.bisect_right(ts_, t) - 1
        return ss[i] if i >= 0 else None

    a = dt.datetime.strptime(t_from, "%Y-%m-%d %H:%M").astimezone().timestamp()
    b = dt.datetime.strptime(t_to, "%Y-%m-%d %H:%M").astimezone().timestamp()
    sp, dp = [], []
    t = a
    while t < b:
        s0, s1 = state(t), state(t + bucket)
        if s0 and s1 and abs(s0["resets_at"] - s1["resets_at"]) <= 120 and s1["used_percentage"] >= s0["used_percentage"]:
            spend = sum(sb.get(k, 0) for k in range(int(t // B), int((t + bucket) // B)))
            sp.append(spend)
            dp.append(s1["used_percentage"] - s0["used_percentage"])
        t += bucket
    act = [(s, d) for s, d in zip(sp, dp) if s > 0.05 or d > 0]
    print("%s bucket=%dmin buckets=%d active=%d corr=%.3f  total $%.1f dp %.0f $/pt %.2f" % (
        label, bucket // 60, len(sp), len(act), corr(sp, dp), sum(sp), sum(dp), sum(sp) / sum(dp) if sum(dp) else 0))
    if act:
        print("   active buckets with dp==0 and spend>=1pt worth($%.2f): %d ; dp>0 with spend<25%% of dp*ppp: %d" % (
            ppp, sum(1 for s, d in act if d == 0 and s >= ppp), sum(1 for s, d in act if d > 0 and s < 0.25 * d * ppp)))


# cadence of samples per period
for lid in ("claude-5h",):
    ss = samples[lid]
    for lo, hi in (("2026-11-28", "2026-12-04"), ("2026-12-05", "2026-12-13")):
        a = dt.datetime.strptime(lo, "%Y-%m-%d").astimezone().timestamp()
        b = dt.datetime.strptime(hi, "%Y-%m-%d").astimezone().timestamp()
        g = [y["received_at"] - x["received_at"] for x, y in zip(ss, ss[1:]) if a <= x["received_at"] < b and abs(x["resets_at"] - y["resets_at"]) <= 120]
        g.sort()
        print(lid, lo, "->", hi, "samples", len(g) + 1, "gap p10/p50/p90 (min): %.1f %.1f %.1f" % (g[len(g) // 10] / 60, g[len(g) // 2] / 60, g[len(g) * 9 // 10] / 60))
print()
run("claude-5h", "2026-11-28 14:00", "2026-12-04 00:00", 1.32, "claude-5h dense era")
run("claude-5h", "2026-12-05 14:00", "2026-12-12 14:00", 1.32, "claude-5h sparse era")
run("claude-5h", "2026-12-05 14:00", "2026-12-12 14:00", 1.32, "claude-5h sparse era", 3600)
run("claude-5h", "2026-11-28 14:00", "2026-12-04 00:00", 1.32, "claude-5h dense era", 3600)
run("claude-weekly", "2026-12-05 14:00", "2026-12-12 14:00", 10.0, "claude-weekly", 3600)
run("claude-weekly", "2026-12-05 14:00", "2026-12-12 14:00", 10.0, "claude-weekly", 6 * 3600)
run("claude-weekly", "2026-12-05 14:00", "2026-12-12 14:00", 10.0, "claude-weekly", 86400)
run("codex-weekly", "2026-12-03 10:30", "2026-12-10 10:00", 0.5, "codex-weekly hist")
run("codex-weekly", "2026-12-10 15:15", "2026-12-12 05:00", 0.5, "codex-weekly hist")
run("codex-weekly", "2026-12-03 10:30", "2026-12-10 10:00", 0.5, "codex-weekly hist", 3600)
```

`a7_windowtable.py`

```python
import os, sys, collections
sys.path.insert(0, os.environ["SCRATCH"])
import spendlib as L

samples = L.load_limits()
now = max(s["received_at"] for v in samples.values() for s in v)
cut14 = now - 14 * 86400
print("now", L.fmt(now), "cut14", L.fmt(cut14))
for lid in ["claude-5h", "claude-weekly", "codex-weekly"]:
    span = 5 * 3600 if lid.endswith("5h") else 7 * 86400
    ss = [s for s in samples[lid]]
    wins = []
    for s in ss:
        r = round(s["resets_at"] / 60) * 60
        if wins and abs(wins[-1]["reset"] - r) <= 120:
            wins[-1]["s"].append(s)
        else:
            wins.append({"reset": r, "s": [s]})
    wins = [w for w in wins if w["s"][-1]["received_at"] >= cut14]
    unstarted = [w for w in wins if len(w["s"]) == 1 and w["s"][0]["used_percentage"] == 0 and abs(w["s"][0]["resets_at"] - w["s"][0]["received_at"] - span) < 300]
    real = [w for w in wins if w not in unstarted]
    print("==", lid, "windows in last 14d:", len(wins), "unstarted (resets_at = receive+span, pct 0):", len(unstarted), "real:", len(real))
    nsamp = [len(w["s"]) for w in real]
    print("   samples per real window: min %d median %d max %d total %d" % (min(nsamp), sorted(nsamp)[len(nsamp) // 2], max(nsamp), sum(nsamp)))
    late = early_end = nonmono = overlap = 0
    drops = []
    for i, w in enumerate(real):
        start = w["reset"] - span
        first = w["s"][0]
        if first["received_at"] - start > 0.1 * span or first["used_percentage"] > 10:
            late += 1
        p = -1
        for s in w["s"]:
            if s["used_percentage"] < p:
                nonmono += 1
                drops.append((L.fmt(s["received_at"]), p, s["used_percentage"]))
            p = s["used_percentage"]
        if i + 1 < len(real):
            nxt = real[i + 1]["s"][0]["received_at"]
            if nxt < w["reset"] - 300:
                early_end += 1
                print("   EARLY END: window ending %s replaced at %s (last pct %.0f, %.0f min before scheduled end)" % (
                    L.fmt(w["reset"]), L.fmt(nxt), w["s"][-1]["used_percentage"], (w["reset"] - nxt) / 60))
    print("   first sample late (>10%% of span after start, or first pct>10): %d ; early ends: %d ; pct drops inside one reset time: %d" % (late, early_end, nonmono))
    for d in drops:
        print("     drop in-window:", d)
    # gaps
    gaps = []
    for w in real:
        s = w["s"]
        for a, b in zip(s, s[1:]):
            gaps.append((b["received_at"] - a["received_at"], L.fmt(a["received_at"]), a["used_percentage"], b["used_percentage"]))
    gaps.sort(reverse=True)
    print("   longest in-window gaps (min, from, pct->pct):", [(round(g[0] / 60), g[1], g[2], g[3]) for g in gaps[:5]])
    # resets_at jitter
    jit = collections.Counter()
    for w in real:
        for s in w["s"]:
            jit[s["resets_at"] - w["reset"]] += 1
    print("   resets_at offsets from rounded minute (seconds): ", dict(sorted(jit.items(), key=lambda x: -x[1])[:6]))
```

`a8_lag.py`

```python
import os, sys, math, statistics as S, bisect, datetime as dt
sys.path.insert(0, os.environ["SCRATCH"])
import spendlib as L

resp, _ = L.load_claude()
B = 900
sb = {}
for r in resp:
    k = int(r["ts"] // B)
    sb[k] = sb.get(k, 0) + r["cost"]
ss = L.load_limits()["claude-5h"]
ts_ = [s["received_at"] for s in ss]


def corr(x, y):
    mx, my = S.mean(x), S.mean(y)
    sx = math.sqrt(sum((a - mx) ** 2 for a in x))
    sy = math.sqrt(sum((b - my) ** 2 for b in y))
    return sum((a - mx) * (b - my) for a, b in zip(x, y)) / (sx * sy)


def st(t):
    i = bisect.bisect_right(ts_, t) - 1
    return ss[i] if i >= 0 else None


a = dt.datetime(2026, 11, 28, 14, 0).astimezone().timestamp()
b = dt.datetime(2026, 12, 4, 0, 0).astimezone().timestamp()
for shift in (-900, -600, -300, 0, 300, 600, 900, 1800):
    sp, dp = [], []
    t = a
    while t < b:
        s0, s1 = st(t + shift), st(t + B + shift)
        if s0 and s1 and abs(s0["resets_at"] - s1["resets_at"]) <= 120 and s1["used_percentage"] >= s0["used_percentage"]:
            sp.append(sb.get(int(t // B), 0))
            dp.append(s1["used_percentage"] - s0["used_percentage"])
        t += B
    print("pct read shifted by %+4d min: n=%d corr=%.3f" % (shift // 60, len(sp), corr(sp, dp)))
```

`a9_reset.py`

```python
import os, sys, datetime as dt
sys.path.insert(0, os.environ["SCRATCH"])
import spendlib as L

resp, _ = L.load_claude()
idx = L.cum_index(resp)
f = lambda s: dt.datetime.strptime("2026-" + s, "%Y-%m-%d %H:%M").astimezone().timestamp()
print("spend 12-01 17:35 -> 12-02 18:04: $%.1f (pct 1 -> 50: $/pt %.2f)" % (L.spend(idx, f("12-01 17:35"), f("12-02 18:04")), L.spend(idx, f("12-01 17:35"), f("12-02 18:04")) / 49))
print("spend 12-01 17:35 -> 12-01 17:46 (weekly read 2 -> 90): $%.1f" % L.spend(idx, f("12-01 17:35"), f("12-01 17:46")))
print("spend 12-01 17:23 -> 12-01 17:46 (5h read 0 -> 18): $%.1f" % L.spend(idx, f("12-01 17:23"), f("12-01 17:46")))
```
