# Session list read speed (gx:spend-stats-spike-investigation/08)

Question: how fast is the sessions-behind-a-bar read on the live `spend.db`, and does it need an index or a cache?

Measured on 2026-12-17 on a copy of the live file (`~/.local/state/gx/spend.db`, 172 MB, 258,740 records: 228,169 Claude in 1,062 roots, 30,571 Codex in 620 roots; 194,299 Claude records have an empty `root`). The live file was only copied (`cp`), never opened for writing.

## Recommendation

- No change. No new index and no cache.
- The read is one `GROUP BY root, grp, step` query over the bar's records. It takes 0.3 to 1 ms for an hour bar (61 sessions: about 1 ms) and 6.5 ms for the busiest 1-day bar (343 sessions, 10,561 records).
- The worst case is the Unknown sessions row of a day with empty roots: 16,055 records, 9.5 ms.
- Subagents need no extra work: their records carry the parent's `root`, so the same `GROUP BY root` rolls them up.
- A covering index `record(harness, at, root, grp, step, dollars)` would cut hour reads from 1.0 to 0.6 ms and the day-by-`at` read from 5.5 to 3.1 ms, but it adds 29 MB (+17%) and a write cost on every record. Not worth it.
- The planned one-time `root` fill changes no index need (see "Effect of the one-time fill").

## What the read must do

Sources: `spendstore/store.go` (schema, `SumDays`), `spendstore/spent.go` (`SpentWindow`), `server/stats/spend.go` (`fillBars`), `server/stats/spend_range.go` (`fillRangeBars`), `server/stats/spend_view.go` (`spendView.add`).

- Live path: `<state dir>/spend.db`, here `/Users/david/.local/state/gx/spend.db` (`spendstore.FileName`, opened by `filepath.Join(s.StateDir, spendstore.FileName)` in `server/stats/spend.go` and `spend_range.go`). No `-wal` file was present at copy time, so the copy is consistent.
- A bar is summed in one of two ways, and the list must use the same one or it will not add up to the bar:
  - Whole-day bars of a non-exact range (the 90-day custom range) sum by the `day` column (`SumDays`, `record_sum_day`). This also counts records with no `at`.
  - Every other bar (15-minute, hour, exact gateway window) uses `at` in `[from, to)` (`SpentWindow`, `record_sum_at`).
- The group and step filters run in Go, after the rows are read: `spendView.add` returns `keep` from `group` and from `skey`, where `skey` is the step key that `stepEntry` builds from (harness, group, step). So the step filter is not a plain SQL `step =` test. The list can read `(root, grp, step)` rows for the bar and filter them in Go with `spendView.add`, as `fillBars` does. This keeps the list equal to the bar by construction.
- The query shape measured (one row per root, group and step; Go sums the rows into one row per root and keeps the step breakdown for the "▸" rows of the mock):

```sql
SELECT root, grp, step, COUNT(*), SUM(dollars), MIN(at), MAX(at)
FROM record WHERE harness = ? AND at >= ? AND at < ? GROUP BY root, grp, step
-- day bar: ... WHERE harness = ? AND day = ? GROUP BY root, grp, step
```

## Timings

Method: `sqlite3` 3.54.0 CLI on the copy, file in the OS page cache (warm), `select count(*) from (<query>)` so the whole query runs, 5 runs each, `.timer on` real time. The app uses the pure-Go `modernc.org/sqlite` driver, which is usually slower than the C library; allow 2 to 3 times. Row scanning and the Go roll-up are not included, but they are tiny (at most 360 rows here).

| Case | Records read | Result rows | Time (5 runs) |
|---|---|---|---|
| A. 1-day bar 2026-12-16 in a 90-day range (busiest real day: 343 sessions, 10,561 records), by `day` | 10,561 | 360 | 6.5 to 7.6 ms |
| A2. same day, by `at` range | 10,561 | 360 | 5.5 to 6.9 ms |
| A3. same day, group filter `Queue implement` pushed into SQL | 4,626 match (10,561 scanned) | 163 | 5.4 to 6.8 ms |
| B. Busy hour 2026-12-16 15:00 (61 sessions, 1,488 records), unfiltered | 1,488 | 61 | 0.94 to 1.02 ms |
| B2. busy hour, group filter pushed into SQL | 1,488 scanned | 49 | 0.92 to 0.95 ms |
| B3. busy hour, group and step pushed into SQL | 1,488 scanned | 49 | 0.94 to 0.99 ms |
| C. quiet hour 2026-12-16 03:00 | 0 | 0 | 0.23 to 0.27 ms |
| D. Unknown row, day 2026-12-02 (16,055 records, all empty root) by `day` | 16,055 | 10 | 9.4 to 11.6 ms |
| D2. Unknown row, busiest hour of that day (1,616 records) | 1,616 | 5 | 1.1 ms |
| E. 15-minute bar inside the busy hour | 374 | 21 | 0.42 to 0.45 ms |
| F. whole 90-day range, every (day, root, grp, step), by `day` (for a "load all bars at once" design) | 228,169 | 1,404 | 145 to 183 ms |
| G. Codex busiest day 2026-12-10 (111 sessions, 6,017 records) | 6,017 | 111 | 3.6 to 3.9 ms |

- The hour bar of case "an hour bar in a 14-day range" is case B: the read touches only that hour's rows, so the range length does not matter. The same holds for the day bar in the 90-day range (case A): only that day is read.
- Pushing the group or step filter into SQL saves nothing (B vs B2/B3 within noise), because the index has no `root` or `step`, so every row of the bar is visited anyway. Keep the filter in Go.
- Case F shows that reading the whole range is the only slow shape (about 150 ms). The click read never needs it: it reads one bar. Do not build the list by loading every bar's sessions with the chart.

## Query plans

`EXPLAIN QUERY PLAN` (unmodified schema, copy of the live file):

```
-- day bar (A, A3, D)
SEARCH record USING INDEX record_sum_day (harness=? AND day=?)
USE TEMP B-TREE FOR GROUP BY
-- time bar (A2, B, B2, B3, C, D2, E)
SEARCH record USING INDEX record_sum_at (harness=? AND at>? AND at<?)
USE TEMP B-TREE FOR GROUP BY
```

- Both plans are index range searches on the leading columns (`harness` plus `day` or `at`). No full scan.
- Neither is a COVERING INDEX. `record_sum_day` is `(harness, day, project, grp, reason, input, ..., dollars)` and `record_sum_at` is `(harness, at, grp, input, ..., dollars)`. Neither holds `root` or `step`, so SQLite looks up each matching row in the table (a `WITHOUT ROWID` table, so the lookup walks the primary key `id`). That is the cost in the timings above, and it is small.
- The sort for `GROUP BY` uses a temporary B-tree (`USE TEMP B-TREE FOR GROUP BY`). With 61 to 360 groups that is cheap.

## Do the existing indexes cover it?

Existing indexes in `spendstore/store.go`: `record_at(at)`, `record_day(day)`, `record_root(root)`, `record_sum_day`, `record_sum_at`.

- Yes for the range search: `record_sum_day` and `record_sum_at` bound the rows by bar. The planner picks them.
- Not for the columns: `root` and `step` are not in them. This costs a table lookup per record, which is 1 ms per 1,500 records.
- `record_root` is not used by this read. It stays useful for `RootRecords`, `RewriteGroup` and similar per-root reads.

Candidate index tested on a second copy (`CREATE INDEX record_bar_root ON record(harness, at, root, grp, step, dollars); ANALYZE;`): plan became `SEARCH record USING COVERING INDEX record_bar_root`. File grew from 172,060,672 to 201,424,896 bytes (+29 MB, +17%).

| Case | Now | With candidate |
|---|---|---|
| A2 day by `at` | 5.5 to 6.9 ms | 3.0 to 3.2 ms |
| B busy hour | 0.94 to 1.02 ms | 0.58 to 0.62 ms |
| D2 hour of Unknown | 1.1 ms | 0.66 to 0.70 ms |
| E 15-minute bar | 0.42 to 0.45 ms | 0.34 to 0.39 ms |
| A, D (by `day`) | unchanged | unchanged (planner keeps `record_sum_day`) |

The gain is at most 3 ms and 0.4 ms in the cases that matter. It does not pay for 29 MB and a slower insert on the collector path. If a future measure shows hour reads over 20 ms, this is the index to add; then also widen it for the day form (`(harness, day, root, grp, step, dollars)`).

## Cache

Not needed. Every read is a few milliseconds and runs on a click, one bar at a time. A cache would also have to be dropped when `SetStep`, `RewriteGroup` or `RewriteProject` rewrite old rows, and when the open bar gets new records. That is more risk than the gain.

## Effect of the one-time fill

The planned fill that sets `root` on the 194,299 old Claude records (a separate ticket) changes no index need.

- It rewrites `root` on existing rows; `record_root` is already maintained for that. The two covering indexes do not hold `root`, so they are untouched.
- After it, the old Unknown rows split into real sessions: an old day bar returns more groups (about as many as that day had sessions, not 10), still bounded by the sessions of one day. Case A (360 groups) is the right size to expect, so the read stays under about 10 ms.
- Records that cannot be matched stay in one empty-root group, as in case D. The Unknown sessions row is one more group, not a new query.
- The read of an Unknown row for a day with 16,000 records (case D) is the worst case measured and stays near 10 ms.

## Caveats

- Warm page cache and the C SQLite CLI. A cold file read, or modernc, will be slower; both would need to be 10 times slower to reach 100 ms for the worst case.
- Live concurrent writes (the collector) were not present in the copy. WAL readers do not block on the writer, per the package doc in `spendstore/store.go`.
- Hour and day bars come from the user's own data of 2026-12-17; the busiest real day (12-16) had 343 sessions. Step values on that day are mostly `~old` (the step column exists since 2026-12-16 19:00 UTC); step shape does not change the cost, since step is not in any index.
- Local-time bar edges: the probe computes them with SQLite's `'utc'` modifier on a local time, which matches the app's local-day `day` column for this machine's timezone.

## Probe commands

```bash
# Setup. SCRATCH is any temp dir; the live file is only copied.
SCRATCH=$(mktemp -d)
cp ~/.local/state/gx/spend.db "$SCRATCH/spend-copy.db"
cp "$SCRATCH/spend-copy.db" "$SCRATCH/spend-idx.db"
sqlite3 "$SCRATCH/spend-idx.db" "CREATE INDEX record_bar_root ON record(harness, at, root, grp, step, dollars); ANALYZE;"

# Shape of the data
sqlite3 "$SCRATCH/spend-copy.db" "select count(*), count(distinct root), sum(root='') from record; select harness, count(*), count(distinct root) from record group by 1;"
# Busiest hours (last 14 days) and busiest days (last 90 days) by sessions
sqlite3 "$SCRATCH/spend-copy.db" "select strftime('%Y-%m-%d %H', at/1000000000,'unixepoch','localtime') h, count(distinct root) n, count(*) from record where harness='claude' and at>=strftime('%s','now','-14 days')*1000000000 group by h order by n desc limit 4;"
sqlite3 "$SCRATCH/spend-copy.db" "select day, count(distinct root) n, count(*) from record where harness='claude' and day>=date('now','-90 days') group by day order by n desc limit 5;"

# Timings and query plans: baseline, then with the candidate index.
# The script below is saved as $SCRATCH/probe.sh. The dates inside are the ones
# measured on 2026-12-17; change them for a later rerun.
SCRATCH=$SCRATCH bash "$SCRATCH/probe.sh"
SCRATCH=$SCRATCH DB="$SCRATCH/spend-idx.db" bash "$SCRATCH/probe.sh"
```

`$SCRATCH/probe.sh` in full:

```bash
#!/usr/bin/env bash
# Usage: SCRATCH=<dir> ./probe.sh   (expects $SCRATCH/spend-copy.db)
set -u
SCRATCH=${SCRATCH:?set SCRATCH}
DB=${DB:-$SCRATCH/spend-copy.db}
N=${N:-5}

ns() { # local wall-clock "YYYY-MM-DD HH:MM:SS" -> unix nanoseconds
  echo "$(sqlite3 "$DB" "select strftime('%s','$1','utc')")000000000"
}

# Session list read: one row per (root, group, step); Go rolls up and filters.
# Time-bar form (hour, 15-minute bars): at range.
q_at() { # $1=from_ns $2=to_ns $3=extra predicate
  echo "SELECT root, grp, step, COUNT(*), SUM(dollars), MIN(at), MAX(at) FROM record WHERE harness='claude' AND at >= $1 AND at < $2 $3 GROUP BY root, grp, step"
}
# Day-bar form (whole-day range, non-exact): by the day column.
q_day() { # $1=day $2=extra predicate
  echo "SELECT root, grp, step, COUNT(*), SUM(dollars), MIN(at), MAX(at) FROM record WHERE harness='claude' AND day = '$1' $2 GROUP BY root, grp, step"
}
# Alternative: every (bar, root) of a whole range in one pass (cache-like).
q_range() { # $1=from_day $2=to_day
  echo "SELECT day, root, grp, step, SUM(dollars) FROM record WHERE harness='claude' AND day >= '$1' AND day <= '$2' GROUP BY day, root, grp, step"
}

run() { # $1=label $2=sql
  echo "== $1"
  echo "-- rows: $(sqlite3 "$DB" "select count(*) from ($2)")"
  echo "-- plan:"
  sqlite3 "$DB" "EXPLAIN QUERY PLAN $2" | sed 's/^/   /'
  for i in $(seq "$N"); do
    sqlite3 "$DB" ".timer on" "select count(*) from ($2);" | rg -o 'real [0-9.]+' | tr '\n' ' '
  done
  echo
}

H_FROM=$(ns '2026-12-16 15:00:00'); H_TO=$(ns '2026-12-16 16:00:00')
Q_FROM=$(ns '2026-12-16 03:00:00'); Q_TO=$(ns '2026-12-16 04:00:00')
U_FROM=$(ns '2026-12-02 08:00:00'); U_TO=$(ns '2026-12-02 09:00:00')

run "A day bar 2026-12-16 (343 sessions), unfiltered" "$(q_day 2026-12-16 '')"
run "A2 same day bar, at-range form" "$(q_at "$(ns '2026-12-16 00:00:00')" "$(ns '2026-12-17 00:00:00')" '')"
run "A3 day bar, group filter pushed down (Queue implement)" "$(q_day 2026-12-16 "AND grp='Queue implement'")"
run "B busy hour 2026-12-16 15:00 (61 sessions), unfiltered" "$(q_at "$H_FROM" "$H_TO" '')"
run "B2 busy hour, group filter pushed down" "$(q_at "$H_FROM" "$H_TO" "AND grp='Queue implement'")"
run "B3 busy hour, group + step pushed down" "$(q_at "$H_FROM" "$H_TO" "AND grp='Queue implement' AND step='~old'")"
run "C quiet hour 2026-12-16 03:00" "$(q_at "$Q_FROM" "$Q_TO" '')"
run "D Unknown-root day 2026-12-02 (16,055 records, empty root)" "$(q_day 2026-12-02 '')"
run "D2 Unknown-root busiest hour 2026-12-02 08:00 (1,616 records)" "$(q_at "$U_FROM" "$U_TO" '')"
run "E 15-minute bar inside the busy hour" "$(q_at "$H_FROM" "$((${H_FROM%000000000}+900))000000000" '')"
run "F whole 90-day range, every (day, root, group, step)" "$(q_range 2026-09-18 2026-12-17)"
run "G codex busiest day 2026-12-10 (111 sessions, 6,017 records)" "SELECT root, grp, step, COUNT(*), SUM(dollars), MIN(at), MAX(at) FROM record WHERE harness='codex' AND day='2026-12-10' GROUP BY root, grp, step"
```

To save the script: write the block above to `$SCRATCH/probe.sh` with a file-write tool (the commands read it from there).
