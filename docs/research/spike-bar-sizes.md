# Spend bar sizes and spike rules

Ticket: gx:spend-stats-spike-investigation/02. Measured on 2026-12-17 (local clock IST) on the live `spend.db`, opened read only, plus `limit-history.json` for the window bounds. All numbers below are quoted lines from the script output in `Probe commands`; dollars are as stored in `record.dollars`.

## Answer in short

- Best rule on this data: **a bar above mean + 2 standard deviations of the window's non-empty bars**. It marks 4.1 to 5.2 percent of non-empty bars on every card kind with enough windows, it marks nothing in windows with too few bars to have a spike, and it marks the bars a Person would point at (the isolated tall bar, for example `$108.23` on a day where the usual day bar is `$1.65`).
- "Median times N" does not scale across card kinds. N=3 marks 7 percent of non-empty bars on the Claude 5-hour card but 18 to 21 percent on the weekly and monthly cards, where the bar sizes are heavy tailed. On a weekly window that is 12 marked bars in about 98, which a Person would not call spikes.
- "Above the 90th percentile" always marks about 10 percent of non-empty bars, even in a flat window, and it always marks the top bar of a window with 1 to 3 non-empty bars. It is a ranking, not a spike test.
- The share-of-limit rule can be tried only on the 5-hour and weekly cards, with a limit estimated from the percent reading. There is no live gateway limit on this machine, so the gateway period (monthly) rule cannot use it.
- The rule itself is cheap: all 8 rules together take about 0.2 to 0.3 ms on a 90-day read. The read dominates (the day-sum query took 61 ms for Claude and 0.9 ms for Codex, Python, median of 20 runs).

## How bars were built

- Same shape as the product: 5-hour card = 15-minute bars over `[reset - 5h, reset)`, weekly card = 1-hour bars over `[reset - 7d, reset)`, bars floored on the local clock from the window start (`fillBars` in `server/stats/spend.go`, sizes in `server/limits/spendwindows.go`). Windows are grouped from `limit-history.json` with the same 5-minute reset merge and the same early-reset cut as `realWindows` and `PastSpendBounds` in `server/limits/spendwindows.go`. These are the real window bounds, not rolling windows.
- Day bars follow `fillRangeBars` in `server/stats/spend_range.go`: they sum the `day` column per local day.
- Gateway periods: `~/.local/state/gx` holds no `claude-spend-limit.json` or `spend-history.json`, so the live gateway card does not exist here (the code path needs a period, reset time and amount: `server/limits/spendgateway.go`, `usable()`). The measurement uses **calendar months with 1-day bars** instead (the same bar size as the gateway card, `limitMonthlyBar = 24h`). Real gateway periods can start on another day of the month; the bars would be the same size.
- Windows counted: only closed windows with spend, for the rule statistics. The open window is reported on its own, with only the bars that have started.
- Records have `at` in unix nanoseconds; all records with `at` set are used. No Agent group filter (the default view).
- Few windows on some kinds. Claude weekly has 6 closed windows in the reading history, Claude monthly has 2, Codex 5-hour has 1 (Codex spend stops on 12-15 and its 5-hour windows were mostly unstarted readings). Codex numbers for those kinds are anecdotes, not statistics.
- "Usual bar" below means the median of the window's non-empty bars.

## Bar sizes per card kind and harness

Pooled over the closed windows of each kind (empty share is over every bar of the window, not only the bars before the first spend).

| Card kind | Harness | Bars | Empty | Non-empty | Median | P90 | Top |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 5-hour, 15 min | Claude | 2758 | 39.5% | 1668 | $2.71 | $8.68 | $48.24 |
| 5-hour, 15 min | Codex | 21 | 95.2% | 1 | $0.08 | $0.08 | $0.08 |
| Weekly, 1 h | Claude | 1010 | 55.3% | 451 | $8.65 | $30.54 | $79.49 |
| Weekly, 1 h | Codex | 728 | 87.4% | 92 | $1.00 | $10.31 | $20.83 |
| Month, 1 day | Claude | 61 | 55.7% | 27 | $123.15 | $273.05 | $313.72 |
| Month, 1 day | Codex | 245 | 56.7% | 106 | $2.37 | $19.27 | $108.23 |
| 90-day range, 1 day | Claude | 90 | 53.3% | 42 | $161.80 | $294.29 | $473.50 |
| 90-day range, 1 day | Codex | 90 | 64.4% | 32 | $1.65 | $26.27 | $108.23 |

Source lines:

```
POOLED claude 5h: bars=2758 empty=39.5% nonempty=1668 median=2.7102 p90=8.6805 max=48.24
PER-WINDOW claude 5h: non-empty bars per window min=1 median=14 p90=20 max=21; windows with <=3 non-empty=14
POOLED claude weekly: bars=1010 empty=55.3% nonempty=451 median=8.6475 p90=30.5368 max=79.49
PER-WINDOW claude weekly: non-empty bars per window min=12 median=98 p90=103 max=104; windows with <=3 non-empty=0
POOLED claude month: bars=61 empty=55.7% nonempty=27 median=123.1500 p90=273.0469 max=313.72
RANGE90 claude: bars=90 empty=53.3% nonempty=42 median=161.7955 p90=294.2929 max=473.50
POOLED codex 5h: bars=21 empty=95.2% nonempty=1 median=0.0828 p90=0.0828 max=0.08
POOLED codex weekly: bars=728 empty=87.4% nonempty=92 median=1.0002 p90=10.3147 max=20.83
PER-WINDOW codex weekly: non-empty bars per window min=4 median=13 p90=20 max=23; windows with <=3 non-empty=0
POOLED codex month: bars=245 empty=56.7% nonempty=106 median=2.3716 p90=19.2719 max=108.23
RANGE90 codex: bars=90 empty=64.4% nonempty=32 median=1.6494 p90=26.2741 max=108.23
```

Other sizes `rangeBar` produces (not rules, only sizes), from today's data:

```
--- claude range of 1 day(s) ending today (15-minute bars): RANGE1: bars=43 empty=65.1% nonempty=15 median=2.9382 p90=5.2480 max=7.57
--- claude range of 14 day(s) ending today (60-minute bars): RANGE14: bars=323 empty=39.3% nonempty=196 median=6.6427 p90=23.3556 max=59.04
--- codex range of 14 day(s) ending today (60-minute bars): RANGE14: bars=323 empty=88.9% nonempty=36 median=1.9749 p90=11.5128 max=18.43
```

What this shows:

- A Claude 5-hour window has a median of 14 non-empty bars out of 20 (p90 20, max 21). Windows with 3 or fewer non-empty bars exist (14 of 135), but they are a small tail.
- The weekly card is dense for Claude (median 98 non-empty hourly bars of 168) and sparse for Codex (median 13). Its bar sizes spread widely: p90 is 3.5 times the median for Claude and about 10 times for Codex.
- Day bars for Claude barely spread (p90 / median = 1.7 over 90 days); for Codex they spread a lot (p90 / median = 16).

## Candidate rules: how many bars each marks

Per closed window. "Share" is marked bars over non-empty bars. "Few" is windows with 1 to 3 non-empty bars.

### Claude 5-hour (135 closed windows, 15-minute bars)

```
median x2                    marks/window mean=2.18 median=2 p90=5 max=9 | windows with >=1 mark=80% | marked share of non-empty=16.7% | windows with 1-3 non-empty bars: 14, marks mean=0.07 max=1
median x3                    marks/window mean=0.87 median=0 p90=3 max=4 | windows with >=1 mark=46% | marked share of non-empty=7.0% | windows with 1-3 non-empty bars: 14, marks mean=0.00 max=0
median x4                    marks/window mean=0.48 median=0 p90=2 max=4 | windows with >=1 mark=29% | marked share of non-empty=4.3% | windows with 1-3 non-empty bars: 14, marks mean=0.00 max=0
above p90                    marks/window mean=1.53 median=2 p90=2 max=2 | windows with >=1 mark=96% | marked share of non-empty=14.9% | windows with 1-3 non-empty bars: 14, marks mean=0.64 max=1
mean+2sd (non-empty)         marks/window mean=0.61 median=1 p90=1 max=2 | windows with >=1 mark=59% | marked share of non-empty=4.1% | windows with 1-3 non-empty bars: 14, marks mean=0.00 max=0
mean+2sd (all bars)          marks/window mean=1.19 median=1 p90=2 max=3 | windows with >=1 mark=95% | marked share of non-empty=19.2% | windows with 1-3 non-empty bars: 14, marks mean=1.29 max=2
Tukey Q3+1.5 IQR             marks/window mean=0.50 median=0 p90=1 max=3 | windows with >=1 mark=38% | marked share of non-empty=3.7% | windows with 1-3 non-empty bars: 14, marks mean=0.00 max=0
median x3, >=8 non-empty     marks/window mean=0.77 median=0 p90=3 max=4 | windows with >=1 mark=40% | marked share of non-empty=5.3% | windows with 1-3 non-empty bars: 14, marks mean=0.00 max=0
pooled median x3 (all windows) marks/window mean=1.47 median=0 p90=5 max=8 | windows with >=1 mark=43% | marked share of non-empty=9.1% | windows with 1-3 non-empty bars: 14, marks mean=0.00 max=0
```

Examples (the window with the median mark count among windows with 10 or more non-empty bars; "usual" is that window's median of non-empty bars):

```
examples for median x3:
  example window 12-13 17:00..12-13 21:59 (19 non-empty, median 2.4660, 1 marked):
    bar 12-13 21:45  $13.6441  = 5.5x the window median
examples for above p90:
  example window 11-29 07:00..11-29 12:00 (17 non-empty, median 4.0797, 2 marked):
    bar 11-29 07:15  $11.7628  = 2.9x the window median
    bar 11-29 09:45  $9.5710  = 2.3x the window median
examples for mean+2sd (non-empty):
  example window 11-30 22:00..12-01 03:00 (16 non-empty, median 8.0372, 1 marked):
    bar 12-01 01:45  $17.7464  = 2.2x the window median
examples for Tukey Q3+1.5 IQR:
  example window 12-08 08:59..12-08 13:59 (15 non-empty, median 8.0466, 1 marked):
    bar 12-08 10:45  $25.9776  = 3.2x the window median
```

### Claude weekly (6 closed windows, 1-hour bars)

```
median x2                    marks/window mean=20.83 median=20 p90=36 max=38 | windows with >=1 mark=100% | marked share of non-empty=28.5% | windows with 1-3 non-empty bars: 0
median x3                    marks/window mean=11.67 median=8 p90=23 max=23 | windows with >=1 mark=100% | marked share of non-empty=17.8% | windows with 1-3 non-empty bars: 0
median x4                    marks/window mean=7.00 median=3 p90=16 max=18 | windows with >=1 mark=100% | marked share of non-empty=11.6% | windows with 1-3 non-empty bars: 0
above p90                    marks/window mean=8.00 median=10 p90=11 max=11 | windows with >=1 mark=100% | marked share of non-empty=11.6% | windows with 1-3 non-empty bars: 0
mean+2sd (non-empty)         marks/window mean=3.33 median=3 p90=5 max=7 | windows with >=1 mark=100% | marked share of non-empty=4.8% | windows with 1-3 non-empty bars: 0
mean+2sd (all bars)          marks/window mean=8.17 median=8 p90=11 max=12 | windows with >=1 mark=100% | marked share of non-empty=15.2% | windows with 1-3 non-empty bars: 0
Tukey Q3+1.5 IQR             marks/window mean=2.83 median=3 p90=3 max=4 | windows with >=1 mark=100% | marked share of non-empty=6.2% | windows with 1-3 non-empty bars: 0
pooled median x3 (all windows) marks/window mean=10.67 median=11 p90=20 max=27 | windows with >=1 mark=67% | marked share of non-empty=10.5% | windows with 1-3 non-empty bars: 0
```

Examples:

```
examples for median x3:
  example window 11-21 14:00..11-28 13:59 (103 non-empty, median 9.0214, 13 marked):
    bar 11-27 11:00  $46.1510  = 5.1x the window median
    bar 11-27 07:00  $42.9719  = 4.8x the window median
examples for above p90:
  example window 12-05 13:59..12-12 13:59 (96 non-empty, median 5.6504, 10 marked):
    bar 12-05 17:00  $59.0387  = 10.4x the window median
    bar 12-08 11:00  $53.8229  = 9.5x the window median
examples for mean+2sd (non-empty):
  example window 11-28 13:59..12-05 13:59 (104 non-empty, median 18.2412, 4 marked):
    bar 11-29 18:00  $79.4931  = 4.4x the window median
    bar 12-03 14:00  $61.9281  = 3.4x the window median
examples for Tukey Q3+1.5 IQR:
  example window 11-21 14:00..11-28 13:59 (103 non-empty, median 9.0214, 3 marked):
    bar 11-27 11:00  $46.1510  = 5.1x the window median
    bar 11-27 07:00  $42.9719  = 4.8x the window median
```

### Codex weekly (7 closed windows, 1-hour bars)

```
median x2                    marks/window mean=3.86 median=4 p90=6 max=8 | windows with >=1 mark=86% | marked share of non-empty=25.9% | windows with 1-3 non-empty bars: 0
median x3                    marks/window mean=2.86 median=3 p90=5 max=8 | windows with >=1 mark=86% | marked share of non-empty=19.1% | windows with 1-3 non-empty bars: 0
median x4                    marks/window mean=2.29 median=2 p90=4 max=7 | windows with >=1 mark=71% | marked share of non-empty=12.9% | windows with 1-3 non-empty bars: 0
above p90                    marks/window mean=1.86 median=2 p90=2 max=3 | windows with >=1 mark=100% | marked share of non-empty=16.1% | windows with 1-3 non-empty bars: 0
mean+2sd (non-empty)         marks/window mean=0.86 median=1 p90=1 max=2 | windows with >=1 mark=71% | marked share of non-empty=5.2% | windows with 1-3 non-empty bars: 0
mean+2sd (all bars)          marks/window mean=3.43 median=3 p90=6 max=8 | windows with >=1 mark=86% | marked share of non-empty=25.2% | windows with 1-3 non-empty bars: 0
Tukey Q3+1.5 IQR             marks/window mean=1.00 median=0 p90=3 max=3 | windows with >=1 mark=43% | marked share of non-empty=6.5% | windows with 1-3 non-empty bars: 0
```

Examples:

```
examples for median x3:
  example window 11-28 10:41..12-02 08:17 (13 non-empty, median 0.9997, 3 marked):
    bar 11-29 21:00  $9.2856  = 9.3x the window median
    bar 11-30 10:00  $7.7703  = 7.8x the window median
examples for above p90:
  example window 12-03 10:12..12-10 10:12 (17 non-empty, median 1.3126, 2 marked):
    bar 12-08 21:00  $10.2530  = 7.8x the window median
    bar 12-08 20:00  $5.7937  = 4.4x the window median
examples for mean+2sd (non-empty):
  example window 12-03 10:12..12-10 10:12 (17 non-empty, median 1.3126, 1 marked):
    bar 12-08 21:00  $10.2530  = 7.8x the window median
examples for Tukey Q3+1.5 IQR:
  example window 11-21 10:33..11-28 10:33 (18 non-empty, median 0.2528, 3 marked):
    bar 11-27 19:00  $3.6058  = 14.3x the window median
    bar 11-27 21:00  $1.3132  = 5.2x the window median
```

### Codex 5-hour (1 closed window with spend)

```
POOLED codex 5h: bars=21 empty=95.2% nonempty=1 median=0.0828 p90=0.0828 max=0.08
mean+2sd (all bars)          marks/window mean=1.00 median=1 p90=1 max=1 | windows with >=1 mark=100% | marked share of non-empty=100.0% | windows with 1-3 non-empty bars: 1, marks mean=1.00 max=1
```

All other rules mark 0 there. One window with one `$0.08` bar is too little to rank rules, but it shows the "all bars" variant of mean+2sd marking the only bar of a window.

### Month (gateway fallback, 1-day bars)

Claude (2 closed months with spend; the first is the ledger's first, partial month):

```
median x2                    marks/window mean=2.50 median=2 p90=4 max=5 | windows with >=1 mark=50% | marked share of non-empty=9.6% | windows with 1-3 non-empty bars: 1, marks mean=0.00 max=0
median x3                    marks/window mean=0.00 median=0 p90=0 max=0 | windows with >=1 mark=0% | marked share of non-empty=0.0% | windows with 1-3 non-empty bars: 1, marks mean=0.00 max=0
above p90                    marks/window mean=1.50 median=1 p90=2 max=3 | windows with >=1 mark=50% | marked share of non-empty=5.8% | windows with 1-3 non-empty bars: 1, marks mean=0.00 max=0
mean+2sd (non-empty)         marks/window mean=0.00 median=0 p90=0 max=0 | windows with >=1 mark=0% | marked share of non-empty=0.0% | windows with 1-3 non-empty bars: 1, marks mean=0.00 max=0
mean+2sd (all bars)          marks/window mean=0.50 median=0 p90=0 max=1 | windows with >=1 mark=50% | marked share of non-empty=50.0% | windows with 1-3 non-empty bars: 1, marks mean=1.00 max=1
```

Codex (8 closed months with spend):

```
median x2                    marks/window mean=4.25 median=3 p90=8 max=9 | windows with >=1 mark=100% | marked share of non-empty=31.0% | windows with 1-3 non-empty bars: 0
median x3                    marks/window mean=3.12 median=2 p90=6 max=7 | windows with >=1 mark=88% | marked share of non-empty=21.4% | windows with 1-3 non-empty bars: 0
median x4                    marks/window mean=2.38 median=1 p90=5 max=6 | windows with >=1 mark=88% | marked share of non-empty=18.4% | windows with 1-3 non-empty bars: 0
above p90                    marks/window mean=1.62 median=1 p90=3 max=3 | windows with >=1 mark=100% | marked share of non-empty=14.0% | windows with 1-3 non-empty bars: 0
mean+2sd (non-empty)         marks/window mean=0.75 median=1 p90=1 max=2 | windows with >=1 mark=62% | marked share of non-empty=4.8% | windows with 1-3 non-empty bars: 0
mean+2sd (all bars)          marks/window mean=1.88 median=2 p90=3 max=3 | windows with >=1 mark=100% | marked share of non-empty=18.3% | windows with 1-3 non-empty bars: 0
Tukey Q3+1.5 IQR             marks/window mean=1.12 median=1 p90=2 max=3 | windows with >=1 mark=75% | marked share of non-empty=11.2% | windows with 1-3 non-empty bars: 0
```

Examples:

```
examples for median x3 (Codex month):
  example window 2026-11-01..2026-11-30 (18 non-empty, median 0.7788, 6 marked):
    bar 2026-11-13  $108.2345  = 139.0x the window median
    bar 2026-11-30  $17.0289  = 21.9x the window median
examples for mean+2sd (non-empty) (Codex month):
  example window 2026-11-01..2026-11-30 (18 non-empty, median 0.7788, 1 marked):
    bar 2026-11-13  $108.2345  = 139.0x the window median
examples for above p90 (Claude month):
  example window 2026-11-01..2026-11-30 (26 non-empty, median 126.1488, 3 marked):
    bar 2026-11-29  $313.7208  = 2.5x the window median
    bar 2026-11-30  $296.3108  = 2.3x the window median
examples for Tukey Q3+1.5 IQR (Codex month):
  example window 2026-08-01..2026-08-31 (10 non-empty, median 3.9113, 2 marked):
    bar 2026-08-03  $81.5135  = 20.8x the window median
    bar 2026-08-04  $72.9925  = 18.7x the window median
```

(The Claude November window has the day bars `$313.72` and `$296.31` at 2.5x and 2.3x the usual `$126.15`: a Person would not call these spikes. Only `above p90` marks them, which is the p90 rule's flaw.)

### 90-day range (1-day bars, 2026-09-19 to 2026-12-17; one window per harness)

```
RANGE90 claude: bars=90 empty=53.3% nonempty=42 median=161.7955 p90=294.2929 max=473.50
    median x2                    marks 3 of 42 non-empty: 2026-12-02 $473.50, 2026-12-03 $386.63, 2026-12-01 $384.79
    median x3                    marks 0 of 42 non-empty
    median x4                    marks 0 of 42 non-empty
    above p90                    marks 5 of 42 non-empty: 2026-12-02 $473.50, 2026-12-03 $386.63, 2026-12-01 $384.79, 2026-11-29 $313.72
    mean+2sd (non-empty)         marks 1 of 42 non-empty: 2026-12-02 $473.50
    mean+2sd (all bars)          marks 4 of 42 non-empty: 2026-12-02 $473.50, 2026-12-03 $386.63, 2026-12-01 $384.79, 2026-11-29 $313.72
    Tukey Q3+1.5 IQR             marks 0 of 42 non-empty
    median of non-empty = 161.7955
RANGE90 codex: bars=90 empty=64.4% nonempty=32 median=1.6494 p90=26.2741 max=108.23
    median x2                    marks 10 of 32 non-empty: 2026-11-13 $108.23, 2026-12-10 $96.26, 2026-10-30 $61.84, 2026-12-08 $27.30
    median x3                    marks 9 of 32 non-empty: 2026-11-13 $108.23, 2026-12-10 $96.26, 2026-10-30 $61.84, 2026-12-08 $27.30
    median x4                    marks 8 of 32 non-empty: 2026-11-13 $108.23, 2026-12-10 $96.26, 2026-10-30 $61.84, 2026-12-08 $27.30
    above p90                    marks 4 of 32 non-empty: 2026-11-13 $108.23, 2026-12-10 $96.26, 2026-10-30 $61.84, 2026-12-08 $27.30
    mean+2sd (non-empty)         marks 2 of 32 non-empty: 2026-11-13 $108.23, 2026-12-10 $96.26
    mean+2sd (all bars)          marks 3 of 32 non-empty: 2026-11-13 $108.23, 2026-12-10 $96.26, 2026-10-30 $61.84
    Tukey Q3+1.5 IQR             marks 5 of 32 non-empty: 2026-11-13 $108.23, 2026-12-10 $96.26, 2026-10-30 $61.84, 2026-12-08 $27.30
```

On Claude's 90 days the top day (`$473.50`, 2.9 times the usual `$161.80`) is the only day a Person might call a spike. `median x3` and Tukey mark nothing; `mean+2sd (non-empty)` marks that one day. On Codex, `median x3` marks 9 of 32 non-empty days (28 percent), including `$27.30` against a usual `$1.65`; `mean+2sd (non-empty)` marks the two days over `$90`.

### Share of the window's limit (5-hour and weekly only)

There is no dollar limit on these cards, only a percent reading. The limit is estimated as the window's spend divided by its final percent, using only windows at 10 percent or more (the percent is an integer, so a small percent gives a coarse estimate). The gateway card has a real dollar limit, but there is no live gateway limit on this machine, so it was not measured.

```
claude 5h  (110 windows with percent>=10)
    bar >  2% of window limit: marks/window mean=7.88 median=7 p90=15 max=20 windows with >=1 mark=99%
    bar >  5% of window limit: marks/window mean=3.01 median=2 p90=8 max=12 windows with >=1 mark=78%
    bar > 10% of window limit: marks/window mean=0.73 median=0 p90=2 max=4 windows with >=1 mark=40%
claude weekly  (6 windows)
    bar >  2% of window limit: marks/window mean=12.17 median=14 p90=16 max=18 windows with >=1 mark=100%
    bar >  5% of window limit: marks/window mean=1.83 median=1 p90=4 max=5 windows with >=1 mark=50%
    bar > 10% of window limit: marks/window mean=0.67 median=0 p90=2 max=3 windows with >=1 mark=33%
codex weekly  (7 windows)
    bar >  2% of window limit: marks/window mean=5.57 median=4 p90=9 max=9 windows with >=1 mark=100%
    bar >  5% of window limit: marks/window mean=4.00 median=4 p90=6 max=8 windows with >=1 mark=100%
    bar > 10% of window limit: marks/window mean=1.71 median=2 p90=3 max=4 windows with >=1 mark=71%
```

(The `claude 5h`, `claude weekly` and `codex weekly` header lines above are labels added to the script's three blocks; the rows are the script's own lines.)

Behaviour:

- It is the only rule that asks "is this bar big for the limit", so it does not mark a small bar in a quiet window. But the share is not a spike test: a window at 90 percent of its limit has many bars above 5 percent. Claude 5-hour at 5 percent marks about 3 bars in a typical window (more than any other rule except `median x2` and `above p90`), at 10 percent it marks 0.73.
- It does not move while a window is open: the limit is a fixed number once the percent is known. Early in a window the percent is small and the estimate unstable.
- It needs the percent reading, so a window with no reading and the whole 90-day range cannot use it.

## Windows with few non-empty bars

Claude 5-hour is the only kind with a real sample: 14 windows with 1 to 3 non-empty bars.

```
median x2                    ... windows with 1-3 non-empty bars: 14, marks mean=0.07 max=1
median x3                    ... windows with 1-3 non-empty bars: 14, marks mean=0.00 max=0
median x4                    ... windows with 1-3 non-empty bars: 14, marks mean=0.00 max=0
above p90                    ... windows with 1-3 non-empty bars: 14, marks mean=0.64 max=1
mean+2sd (non-empty)         ... windows with 1-3 non-empty bars: 14, marks mean=0.00 max=0
mean+2sd (all bars)          ... windows with 1-3 non-empty bars: 14, marks mean=1.29 max=2
Tukey Q3+1.5 IQR             ... windows with 1-3 non-empty bars: 14, marks mean=0.00 max=0
```

- `above p90` marks the top bar of a window with 3 non-empty bars (mean 0.64 marks over 14 windows, never more than 1): it marks the biggest bar even when the three bars are about equal. With 3 bars the 90th percentile lies between the second and third bar, so the top bar is always above it unless they tie.
- `mean+2sd (all bars)` marks 1.29 bars in these windows (max 2): the many empty bars pull the mean down, so the few real bars all look high. It also marks the single `$0.08` bar of the one closed Codex 5-hour window and 50 percent of the non-empty bars in Claude's partial first month. Do not use it.
- `mean+2sd (non-empty)` marks nothing here. This is also a bound of the formula, not luck: with the population standard deviation, the largest possible z-score of one value among n is (n - 1) / sqrt(n), which is 1.41 for n = 3 and 1.79 for n = 5, below 2. So the rule cannot mark a window with fewer than 6 non-empty bars. The Claude month with 1 non-empty bar and the Codex 5-hour window show the same (derived from the formula, confirmed by the `max=0` lines above).
- `median x3` marks nothing in few-bar windows on this data, but it is not bounded: a window with the bars `$1, $1, $5` has median `$1` and marks the `$5`. With 3 bars it is a coin flip about what the Person sees as usual. `median x3, >=8 non-empty` is the guarded form: the results are close to plain `median x3` (5-hour 5.3 percent against 7.0 percent of non-empty bars).

## The open window

Current windows at 10:36 local time.

```
OPEN window 12-17 07:00..12-17 12:00: elapsed bars=15 of 20, non-empty=15, spend so far=$52.74, percent=38
    median non-empty=2.9382 max=7.5691 (last bar 2.8230 is still filling)
    median x2                    marks 1: 12-17 08:00 $7.569
    median x3                    marks 0
    above p90                    marks 2: 12-17 08:00 $7.569, 12-17 09:30 $5.382
    mean+2sd (non-empty)         marks 1: 12-17 08:00 $7.569
    mean+2sd (all bars)          marks 1: 12-17 08:00 $7.569
    Tukey Q3+1.5 IQR             marks 0
    marks without the still-filling last bar (median x3): 0 vs with it: 0
OPEN window 12-12 14:00..12-19 14:00: elapsed bars=117 of 168, non-empty=100, spend so far=$857.01, percent=87
    median non-empty=7.4330 max=37.3641 (last bar 7.1875 is still filling)
    median x2                    marks 18: 12-12 15:00 $17.718, 12-13 16:00 $15.017, 12-13 21:00 $20.443
    median x3                    marks 7: 12-14 10:00 $37.364, 12-15 15:00 $30.353, 12-16 14:00 $30.394
    above p90                    marks 10: 12-13 21:00 $20.443, 12-14 10:00 $37.364, 12-14 11:00 $19.233
    mean+2sd (non-empty)         marks 6: 12-14 10:00 $37.364, 12-15 15:00 $30.353, 12-16 14:00 $30.394
    Tukey Q3+1.5 IQR             marks 2: 12-14 10:00 $37.364, 12-16 17:00 $32.456
OPEN month 2026-12-01: bars so far=17 non-empty=15 median=188.29 max=473.50 (today 52.74 is still filling)
    median x3                    marks 0
    mean+2sd (non-empty)         marks 1: 2026-12-02 $473.50
OPEN month 2026-12-01 (codex): bars so far=17 non-empty=10 median=3.25 max=96.26 (today 0.00 is still filling)
    median x3                    marks 2: 2026-12-08 $27.30, 2026-12-10 $96.26
    mean+2sd (non-empty)         marks 1: 2026-12-10 $96.26
```

The first Codex 5-hour open window has 1 elapsed bar and no spend (`OPEN window 12-17 10:31..12-17 15:31: elapsed bars=1 of 21, non-empty=0`), and the Codex weekly open window has 0 non-empty bars (`OPEN window 12-16 15:13..12-23 15:13: elapsed bars=20 of 169, non-empty=0`), so nothing is marked.

Flicker: the share of marks made on the first half of a finished window that the finished window drops (replay, bars from the start to half of the window):

```
claude 5h     median x3  early marks=47 dropped later=17 (36%)
claude 5h     above p90  early marks=108 dropped later=33 (31%)
claude 5h     mean+2sd (non-empty)  early marks=29 dropped later=7 (24%)
claude 5h     Tukey Q3+1.5 IQR  early marks=37 dropped later=15 (41%)
claude 5h     pooled median x3 (all windows) early marks=98 dropped later=0 (0%)
claude weekly median x3  early marks=15 dropped later=2 (13%)
claude weekly above p90  early marks=25 dropped later=3 (12%)
claude weekly mean+2sd (non-empty)  early marks=9 dropped later=1 (11%)
codex weekly  mean+2sd (non-empty)  early marks=3 dropped later=2 (67%)
codex weekly  median x3  early marks=8 dropped later=1 (12%)
```

(Lines are shortened to the rule rows; the full output is in `Probe commands`.)

- Any rule that uses the window's own bars can unmark a bar while the window is open, because the median and the spread move as new bars arrive. On the Claude 5-hour card 24 to 48 percent of marks made at the half point are gone at the end; on the weekly card 0 to 29 percent.
- Marks made from a fixed baseline outside the window (`pooled median x3`: the median of all closed windows of that kind and harness) never get dropped (0 percent), but it marks 9.1 percent of non-empty 5-hour bars and 10.5 percent of weekly bars, and a quiet window gets no marks while a busy window gets many (weekly: 67 percent of windows have a mark, max 27).
- The bar still filling (the latest bar, which is partial) can be above the threshold early in the window: the 12-17 5-hour check gave 0 against 0 with and without it, so it did not matter today, but a rule should not mark or count the bar that is still filling (the map marks it `Partial`, see `fillRangeBars`).
- `limit-history.json` and `spend.db` agree on the current Claude window (5-hour ends `12-17 12:00`; `percent=38`) with `claude-limits.json` (`"five_hour":{"used_percentage":38,...}`).

## Cost over a 90-day range

Python 3 on the live file (open read only, 20 runs, local):

```
TIMING claude 90-day: day-sum SQL median=61.45 ms (max 141.64 ms); all 8 rules median=0.322 ms
TIMING codex 90-day: day-sum SQL median=0.89 ms (max 10.70 ms); all 8 rules median=0.187 ms
```

- All rules together take less than a millisecond on 90 bars. The query dominates and is the one the 90-day read already runs (`SumDays`, one row per day; `fillRangeBars` for day bars).
- Claude's query is slow (61 ms) probably because the Claude table is large (227226 records; the cause was not checked); the rule adds 0.5 percent to that. Python timing is not Go timing, so treat the figures as an order of magnitude, not a benchmark of the product.
- For 5-hour and weekly cards the bars come from `SpentWindow` (one query per window), not timed here: the rule runs on at most 168 bars, so its cost is smaller than the query's.

## Rule comparison against what a Person would call a spike

| Rule | Marked share of non-empty bars | Fits "isolated tall bar" | Few-bar windows | Moves while open |
| --- | --- | --- | --- | --- |
| median x2 | 16.7% 5h, 28.5% weekly (Claude) | no: marks the top sixth to third | marks rarely | yes |
| median x3 | 7.0% 5h, 17.8% weekly, 21.4% Codex month | 5-hour yes; weekly and month no; 90-day Claude marks nothing, 90-day Codex marks 28% | unguarded | yes |
| median x4 | 4.3% 5h, 11.6% weekly, 18.4% Codex month | closer, but misses the Claude day spike | unguarded | yes |
| above p90 | 14.9% 5h, 11.6% weekly, 14.0% Codex month | no: marks 2.3x bars (Claude November) and always about a tenth | always marks the top bar | yes |
| mean+2sd (non-empty) | 4.1% 5h, 4.8% weekly, 5.2% Codex weekly, 4.8% Codex month | yes on every kind | never marks under 6 non-empty bars | yes |
| mean+2sd (all bars) | 19.2% 5h, 15.2% weekly | no: empty bars make the mean low | marks 1.29 bars | yes |
| Tukey Q3+1.5 IQR | 3.7% 5h, 6.2% weekly, 6.5% Codex weekly, 11.2% Codex month | yes, a little stricter; misses the Claude 90-day top day | needs 4 non-empty bars | yes |
| share of limit 5% / 10% | 3.01 / 0.73 marks per 5-hour window | a different question (big for the limit) | none: needs a reading | no |
| pooled median x3 | 9.1% 5h, 10.5% weekly, 24.3% Codex month | no: depends on the busy level | no | no |

Recommendation: `x > mean + 2 * stdev` over the window's non-empty bars, ignoring the still-filling bar. With the population standard deviation it never fires on a window with fewer than 6 non-empty bars. If the product wants a floor so the rule stays quiet on tiny totals, a small dollar minimum on top is a separate decision; this data has no case that needs it. It marks 4.1 to 5.2 percent of non-empty bars on the four kinds with enough windows (Claude 5-hour 4.1, Claude weekly 4.8, Codex weekly 5.2, Codex month 4.8). Its weak point is the 24 to 67 percent early flicker while a window is open (Codex weekly numbers rest on 3 early marks).

What was not measured:

- Gateway period windows with a real period and limit (no gateway card on this machine).
- A rule that fuses a baseline from earlier windows with the window's own bars (the pooled rule shows such a baseline does not flicker but follows the busy level).
- Different Agent group filters (the view's `split` / `group`): all groups together were used.
- The cost inside the Go server (Python timing only).

## Probe commands

The script reads `spend.db` read only (`mode=ro`) and `limit-history.json`. `STATE` is the gx state directory.

```
SCRATCH=<a scratch directory>
STATE=$HOME/.local/state/gx
```

Quick checks (read only; the first worked on the live file, no copy was needed):

```
sqlite3 -readonly "$STATE/spend.db" "select harness,count(*),min(at),max(at) from record group by 1"
ls "$STATE" | rg -i "spend|gateway|limit"
```

Write the script below to `$SCRATCH/spike_bars.py`, then run it:

```
python3 -I "$SCRATCH/spike_bars.py" "$STATE" --examples > "$SCRATCH/out.txt"
```

Output was 315 lines; every quoted line above comes from it, unchanged.

Script (`spike_bars.py`, in full):

```python
"""Measure Spend bar sizes and spike rules on the live spend.db (read only).

usage: python3 -I spike_bars.py <state dir> [--examples]
"""
import json, sqlite3, statistics, sys, time, datetime as dt
from collections import defaultdict

STATE = sys.argv[1]
EXAMPLES = "--examples" in sys.argv
NOW = int(time.time())

# ---------- helpers ----------
def q(xs, p):
    xs = sorted(xs)
    if not xs:
        return 0.0
    k = (len(xs) - 1) * p
    lo = int(k)
    hi = min(lo + 1, len(xs) - 1)
    return xs[lo] + (xs[hi] - xs[lo]) * (k - lo)

def since_midnight(ts):
    t = time.localtime(ts)
    return t.tm_hour * 3600 + t.tm_min * 60 + t.tm_sec

def fmt(ts):
    return time.strftime("%m-%d %H:%M", time.localtime(ts))

def conn():
    c = sqlite3.connect("file:%s/spend.db?mode=ro" % STATE, uri=True)
    return c

# ---------- windows from the limit readings (same grouping as realWindows) ----------
H = json.load(open(STATE + "/limit-history.json"))
MERGE = 300
SPAN = {"5h": 5 * 3600, "weekly": 7 * 86400}
UNIT = {"5h": 900, "weekly": 3600}
LIMIT_ID = {("claude", "5h"): "claude-5h", ("claude", "weekly"): "claude-weekly",
            ("codex", "5h"): "codex-5h", ("codex", "weekly"): "codex-weekly"}

def unstarted(lid, s):
    return lid.startswith("codex") and s["used_percentage"] == 0 and s["resets_at"] == s["received_at"] + 7 * 86400

def real_windows(lid):
    groups = []
    for s in H["samples"].get(lid, []):
        if s["resets_at"] == 0 or unstarted(lid, s):
            continue
        if groups and abs(s["resets_at"] - groups[-1][-1]["resets_at"]) <= MERGE:
            groups[-1].append(s)
        else:
            groups.append([s])
    return groups

def windows(harness, kind):
    lid = LIMIT_ID[(harness, kind)]
    span = SPAN[kind]
    groups = real_windows(lid)
    out = []
    for i, g in enumerate(groups):
        reset = g[-1]["resets_at"]
        start, end, cut = reset - span, reset, False
        if i + 1 < len(groups):
            nxt = groups[i + 1][-1]["resets_at"] - span
            if nxt < reset:
                end, cut = nxt, True
        if end <= start:
            continue
        out.append(dict(start=start, end=end, pct=g[-1]["used_percentage"], open=end > NOW, cut=cut))
    # the current window comes from the latest reading when it is not in the groups
    lat = H["latest"].get(lid)
    if lat and lat["resets_at"] > NOW and not unstarted(lid, lat):
        if not out or abs(out[-1]["end"] - lat["resets_at"]) > MERGE:
            out.append(dict(start=lat["resets_at"] - span, end=lat["resets_at"], pct=lat["used_percentage"], open=True, cut=False))
    for w in out:
        w["open"] = w["end"] > NOW
    return out

# ---------- bars ----------
def load_records(c, harness):
    return c.execute("SELECT at/1000000000, dollars FROM record WHERE harness=? AND at IS NOT NULL ORDER BY at", (harness,)).fetchall()

def fill_bars(recs_at, recs_d, start, end, unit):
    first = start - (since_midnight(start) % unit)
    n = 0
    t = first
    while t < end:
        n += 1
        t += unit
    bars = [0.0] * n
    import bisect
    lo = bisect.bisect_left(recs_at, start)
    hi = bisect.bisect_left(recs_at, end)
    for i in range(lo, hi):
        bars[int((recs_at[i] - first) // unit)] += recs_d[i]
    return first, bars

def day_bars(c, harness, first_day, last_day):
    rows = c.execute("SELECT day, SUM(dollars) FROM record WHERE harness=? AND day>=? AND day<=? GROUP BY day", (harness, first_day, last_day)).fetchall()
    m = dict(rows)
    d = dt.date.fromisoformat(first_day)
    end = dt.date.fromisoformat(last_day)
    days, bars = [], []
    while d <= end:
        days.append(d.isoformat())
        bars.append(m.get(d.isoformat(), 0.0))
        d += dt.timedelta(days=1)
    return days, bars

# ---------- rules: each returns a set of marked bar indexes ----------
def rule_set(pooled_median=None, limit=None):
    R = {}
    def med(n):
        def f(bars):
            ne = [b for b in bars if b > 0]
            if not ne: return set()
            m = statistics.median(ne)
            return {i for i, b in enumerate(bars) if b > n * m}
        return f
    for n in (2, 3, 4):
        R["median x%d" % n] = med(n)
    def p90(bars):
        ne = [b for b in bars if b > 0]
        if not ne: return set()
        t = q(ne, 0.9)
        return {i for i, b in enumerate(bars) if b > t}
    R["above p90"] = p90
    def msd_ne(bars):
        ne = [b for b in bars if b > 0]
        if len(ne) < 2: return set()
        t = statistics.mean(ne) + 2 * statistics.pstdev(ne)
        return {i for i, b in enumerate(bars) if b > t}
    R["mean+2sd (non-empty)"] = msd_ne
    def msd_all(bars):
        if len(bars) < 2: return set()
        t = statistics.mean(bars) + 2 * statistics.pstdev(bars)
        return {i for i, b in enumerate(bars) if b > t}
    R["mean+2sd (all bars)"] = msd_all
    def tukey(bars):
        ne = [b for b in bars if b > 0]
        if len(ne) < 4: return set()
        t = q(ne, .75) + 1.5 * (q(ne, .75) - q(ne, .25))
        return {i for i, b in enumerate(bars) if b > t}
    R["Tukey Q3+1.5 IQR"] = tukey
    def guarded(bars):  # median x3, only with >= 8 non-empty bars
        ne = [b for b in bars if b > 0]
        if len(ne) < 8: return set()
        m = statistics.median(ne)
        return {i for i, b in enumerate(bars) if b > 3 * m}
    R["median x3, >=8 non-empty"] = guarded
    return R

def pooled_rule(pm, n=3):
    def f(bars):
        return {i for i, b in enumerate(bars) if b > n * pm}
    return f

# ---------- report ----------
def stats_line(label, allbars):
    ne = [b for b in allbars if b > 0]
    empty = 1 - len(ne) / len(allbars) if allbars else 0
    return "%s: bars=%d empty=%.1f%% nonempty=%d median=%.4f p90=%.4f max=%.2f" % (
        label, len(allbars), empty * 100, len(ne), statistics.median(ne) if ne else 0, q(ne, .9), max(ne) if ne else 0)

def summarize(label, wins, rules, show_examples):
    """wins: list of dict(bars, first, unit, open, pct, ...) closed windows only for rule stats."""
    print("  rules on %s (%d closed windows with spend):" % (label, len(wins)))
    for name, f in rules.items():
        counts, ne_counts, shares, anyw = [], [], [], 0
        few_marks = []
        for w in wins:
            ne = sum(1 for b in w["bars"] if b > 0)
            m = f(w["bars"])
            counts.append(len(m))
            ne_counts.append(ne)
            if ne: shares.append(len(m) / ne)
            if m: anyw += 1
            if 1 <= ne <= 3: few_marks.append(len(m))
        n = len(wins)
        if not n: continue
        print("    %-28s marks/window mean=%.2f median=%d p90=%d max=%d | windows with >=1 mark=%.0f%% | marked share of non-empty=%.1f%%%s" % (
            name, statistics.mean(counts), statistics.median(counts), q(counts, .9), max(counts), 100 * anyw / n,
            100 * statistics.mean(shares) if shares else 0,
            (" | windows with 1-3 non-empty bars: %d, marks mean=%.2f max=%d" % (len(few_marks), statistics.mean(few_marks), max(few_marks))) if few_marks else " | windows with 1-3 non-empty bars: 0"))

def examples(label, wins, f, unit_label, k=2):
    # pick the closed windows with >=10 non-empty bars and at least one mark; show the 2 with the median mark count
    cand = [w for w in wins if sum(1 for b in w["bars"] if b > 0) >= 10 and f(w["bars"])]
    if not cand:
        print("      (no example)"); return
    cand.sort(key=lambda w: len(f(w["bars"])))
    w = cand[len(cand) // 2]
    bars = w["bars"]
    ne = [b for b in bars if b > 0]
    m = statistics.median(ne)
    marked = sorted(f(bars), key=lambda i: -bars[i])[:k]
    print("      example window %s..%s (%d non-empty, median %.4f, %d marked):" % (w["lbl_start"], w["lbl_end"], len(ne), m, len(f(bars))))
    for i in marked:
        print("        bar %s  $%.4f  = %.1fx the window median" % (w["lbl"](i), bars[i], bars[i] / m))

def truncated_flicker(wins, f, unit, frac=0.5):
    """marks at frac of the window that the finished window does not keep."""
    seen = dropped = 0
    for w in wins:
        if w.get("cut"): continue
        nb = len(w["bars"])
        k = int(nb * frac)
        part = w["bars"][:k]
        if sum(1 for b in part if b > 0) == 0: continue
        early = f(part)
        final = f(w["bars"])
        seen += len(early)
        dropped += len(early - final)
    return seen, dropped

def main():
    c = conn()
    print("now=%s  tz=%s" % (fmt(NOW), time.strftime("%Z")))
    for harness in ("claude", "codex"):
        rows = load_records(c, harness)
        rat = [r[0] for r in rows]
        rd = [r[1] for r in rows]
        print("\n=== harness %s: %d records, %s .. %s" % (harness, len(rows), fmt(rat[0]), fmt(rat[-1])))
        for kind in ("5h", "weekly"):
            unit = UNIT[kind]
            ws = windows(harness, kind)
            built = []
            for w in ws:
                first, bars = fill_bars(rat, rd, w["start"], w["end"], unit)
                if w["open"]:
                    elapsed = int((NOW - first) // unit) + 1
                    obars = bars[:elapsed]
                else:
                    obars = bars
                w2 = dict(w, bars=obars, first=first, full_len=len(bars), total=sum(bars))
                w2["lbl_start"], w2["lbl_end"] = fmt(w["start"]), fmt(w["end"])
                w2["lbl"] = (lambda first_: (lambda i: fmt(first_ + i * unit)))(first)
                built.append(w2)
            closed = [w for w in built if not w["open"] and w["total"] > 0]
            opened = [w for w in built if w["open"]]
            pooled = [b for w in closed for b in w["bars"]]
            print("\n--- %s %s card (%d-minute bars): %d windows from readings, %d closed with spend, %d open" % (
                harness, kind, unit // 60, len(ws), len(closed), len(opened)))
            print(stats_line("POOLED %s %s" % (harness, kind), pooled))
            wne = [sum(1 for b in w["bars"] if b > 0) for w in closed]
            if wne:
                print("PER-WINDOW %s %s: non-empty bars per window min=%d median=%d p90=%d max=%d; windows with <=3 non-empty=%d" % (
                    harness, kind, min(wne), statistics.median(wne), q(wne, .9), max(wne), sum(1 for x in wne if x <= 3)))
            pne = [b for b in pooled if b > 0]
            pm = statistics.median(pne) if pne else 0
            rules = rule_set()
            rules["pooled median x3 (all windows)"] = pooled_rule(pm, 3)
            summarize("%s %s" % (harness, kind), closed, rules, EXAMPLES)
            # share of estimated limit
            usable = [w for w in closed if w["pct"] >= 10]
            print("  share-of-limit rule (limit estimated as window spend / final percent; windows with percent>=10: %d):" % len(usable))
            for share in (0.02, 0.05, 0.10):
                counts = []
                for w in usable:
                    L = w["total"] / (w["pct"] / 100.0)
                    counts.append(sum(1 for b in w["bars"] if b > share * L))
                if counts:
                    print("    bar > %2d%% of window limit: marks/window mean=%.2f median=%d p90=%d max=%d windows with >=1 mark=%.0f%%" % (
                        share * 100, statistics.mean(counts), statistics.median(counts), q(counts, .9), max(counts), 100 * sum(1 for x in counts if x) / len(counts)))
            print("  flicker (marks made on the first half of a finished window that the finished window drops):")
            for name, f in rules.items():
                s, d = truncated_flicker(closed, f, unit)
                print("    %-28s early marks=%d dropped later=%d (%.0f%%)" % (name, s, d, 100 * d / s if s else 0))
            if EXAMPLES:
                for name in ("median x3", "above p90", "mean+2sd (non-empty)", "Tukey Q3+1.5 IQR"):
                    print("    examples for %s:" % name)
                    examples("", closed, rules[name], "")
            # open window
            for w in opened:
                bars = w["bars"]
                ne = [b for b in bars if b > 0]
                print("  OPEN window %s..%s: elapsed bars=%d of %d, non-empty=%d, spend so far=$%.2f, percent=%s" % (
                    w["lbl_start"], w["lbl_end"], len(bars), w["full_len"], len(ne), sum(bars), w["pct"]))
                if ne:
                    print("    median non-empty=%.4f max=%.4f (last bar %.4f is still filling)" % (statistics.median(ne), max(ne), bars[-1]))
                for name, f in rules.items():
                    m = sorted(f(bars))
                    print("    %-28s marks %d%s" % (name, len(m), (": " + ", ".join("%s $%.3f" % (w["lbl"](i), bars[i]) for i in m[:3])) if m else ""))
                # the same rule one bar earlier (does the still-filling bar matter)
                no_last = bars[:-1]
                print("    marks without the still-filling last bar (median x3): %d vs with it: %d" % (len(rule_set()["median x3"](no_last)), len(rule_set()["median x3"](bars))))

        # ---- day bars: calendar months (gateway fallback) and 90-day range
        today = dt.date.fromtimestamp(NOW)
        first_day = c.execute("SELECT MIN(day) FROM record WHERE harness=?", (harness,)).fetchone()[0]
        fd = dt.date.fromisoformat(first_day)
        months = []
        y, m = fd.year, fd.month
        while (y, m) <= (today.year, today.month):
            s = dt.date(y, m, 1)
            e = dt.date(y + (m == 12), (m % 12) + 1, 1) - dt.timedelta(days=1)
            months.append((s, e))
            y, m = (y + (m == 12), (m % 12) + 1)
        mw = []
        for s, e in months:
            last = min(e, today)
            days, bars = day_bars(c, harness, s.isoformat(), last.isoformat())
            if sum(bars) <= 0: continue
            w = dict(bars=bars, open=e >= today, pct=0, total=sum(bars), lbl_start=s.isoformat(), lbl_end=e.isoformat(), days=days)
            w["lbl"] = (lambda d_: (lambda i: d_[i]))(days)
            mw.append(w)
        # first month starts mid-month when the ledger starts later: bars before the first record are empty days, as in the card
        closed = [w for w in mw if not w["open"]]
        opened = [w for w in mw if w["open"]]
        pooled = [b for w in closed for b in w["bars"]]
        print("\n--- %s calendar-month windows (1-day bars; gateway fallback, no live gateway limit file): %d closed with spend, %d open" % (harness, len(closed), len(opened)))
        print(stats_line("POOLED %s month" % harness, pooled))
        pne = [b for b in pooled if b > 0]
        pm = statistics.median(pne) if pne else 0
        rules = rule_set()
        rules["pooled median x3 (all windows)"] = pooled_rule(pm, 3)
        if closed:
            wne = [sum(1 for b in w["bars"] if b > 0) for w in closed]
            print("PER-WINDOW %s month: non-empty bars per window min=%d median=%d max=%d" % (harness, min(wne), statistics.median(wne), max(wne)))
            summarize("%s month" % harness, closed, rules, EXAMPLES)
            if EXAMPLES:
                for name in ("median x3", "above p90", "mean+2sd (non-empty)", "Tukey Q3+1.5 IQR"):
                    print("    examples for %s:" % name)
                    examples("", closed, rules[name], "")
        for w in opened:
            bars = w["bars"]; ne = [b for b in bars if b > 0]
            print("  OPEN month %s: bars so far=%d non-empty=%d median=%.2f max=%.2f (today %.2f is still filling)" % (
                w["lbl_start"], len(bars), len(ne), statistics.median(ne) if ne else 0, max(ne) if ne else 0, bars[-1]))
            for name, f in rules.items():
                mk = sorted(f(bars))
                print("    %-28s marks %d%s" % (name, len(mk), (": " + ", ".join("%s $%.2f" % (w["lbl"](i), bars[i]) for i in mk[:4])) if mk else ""))

        # 90-day range ending today
        s = today - dt.timedelta(days=89)
        t0 = time.perf_counter()
        days, bars = day_bars(c, harness, s.isoformat(), today.isoformat())
        t_sql = time.perf_counter() - t0
        w = dict(bars=bars, lbl=(lambda d_: (lambda i: d_[i]))(days), lbl_start=days[0], lbl_end=days[-1])
        print("\n--- %s 90-day range %s..%s (1-day bars)" % (harness, days[0], days[-1]))
        print(stats_line("RANGE90 %s" % harness, bars))
        rules90 = rule_set()
        for name, f in rules90.items():
            mk = sorted(f(bars), key=lambda i: -bars[i])
            ne = [b for b in bars if b > 0]
            print("    %-28s marks %d of %d non-empty%s" % (name, len(mk), len(ne), (": " + ", ".join("%s $%.2f" % (days[i], bars[i]) for i in mk[:4])) if mk else ""))
        print("    median of non-empty = %.4f" % (statistics.median([b for b in bars if b > 0])))
        # timing: 90-day read (SQL group-by-day) and all rules, 20 runs
        ts, tr = [], []
        for _ in range(20):
            t0 = time.perf_counter(); day_bars(c, harness, s.isoformat(), today.isoformat()); ts.append(time.perf_counter() - t0)
            t0 = time.perf_counter()
            for f in rules90.values(): f(bars)
            tr.append(time.perf_counter() - t0)
        print("    TIMING %s 90-day: day-sum SQL median=%.2f ms (max %.2f ms); all %d rules median=%.3f ms" % (
            harness, statistics.median(ts) * 1000, max(ts) * 1000, len(rules90), statistics.median(tr) * 1000))
        # the intraday ranges that rangeBar sizes: 14-day range = 1h bars, 1 day = 15 min bars
        for ndays, unit in ((1, 900), (14, 3600)):
            sd = today - dt.timedelta(days=ndays - 1)
            start = int(time.mktime(sd.timetuple()))
            end = int(time.mktime((today + dt.timedelta(days=1)).timetuple()))
            first, bars = fill_bars(rat, rd, start, end, unit)
            elapsed = int((NOW - first) // unit) + 1
            bars = bars[:elapsed]
            ne = [b for b in bars if b > 0]
            print("--- %s range of %d day(s) ending today (%d-minute bars): %s" % (harness, ndays, unit // 60, stats_line("RANGE%d" % ndays, bars)))

main()
```
