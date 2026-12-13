# A6: does a custom range of up to 90 days read from `spend.db` in under 250 ms?

Ticket `gx:spend-stats-stats-sections/03`. Read at commit `ebec6a2851c8fe71977e72da459efb24d9c82264` (branch `spend-stats-stats-sections-design`). Machine: the Person's Mac, local time zone, `modernc.org/sqlite` through `spendstore.Open`.

## Answer

Yes for a fresh process and warm, no for an OS-cold read of the seeded 821 MB file. Every case is far under 250 ms, with and without a group, fresh process and warm. The slowest is the 90-date Claude read at about 102 ms (fresh process) and 101 ms (warm), which is 41 percent of the budget. After `sudo purge` (run by the Person) the same read took 5.8 ms to open plus 700.6 ms for the first read, which is 2.8 times the budget. So A6 holds only while the OS file cache holds the index pages. In the earlier runs "cold" meant a fresh process and connection, which is what the server does on every request, with a warm OS cache (see Cold and warm).

## Setup measured

- Database: `testutil/spendseed` `Full(1, 2026-12-13 12:00 local).FillStore`, Claude and Codex filler records over 365 days, 821 MB on disk. Proof: the `build` run below printed `filled 2378680 count 2378680`.
- Records actually seeded: 2,378,680 (the 2,400,000 target minus 2 x (9,700 + 960) records that `WriteFiles` would put in transcripts and rollouts; the probe wrote no files, so the files' 21,320 records are missing). Proof: `Full` in `testutil/spendseed/spendseed.go` lines 33-35 and `FillStore` line 134.
- Spread: about 6,500 records a day, 90 percent Claude, 10 percent Codex (`i%10 == 0` is Codex, `spendseed.go` line 147). The 90-day range holds about 530,000 Claude records and 12.9 times the records of the last 7 days. The live ratio on 2026-12-13 was 5.2 (spec `docs/specs/spend-stats-stats-sections.md` line 178), so the seeded 90-day range is the heavier case.
- Range: always ends on the last seeded day (2026-12-13) and starts `dates - 1` days earlier.
- Filler fields: 4 groups (Queue, Chat, Design, Other), one project `proj`, empty reason, `at` between 08:00 and 18:00 UTC of each day.

## Code path read

- 1 and 14 dates: `Store.SpentWindow(harness, from, to)` (`spendstore/spent.go` lines 14-31), then a Go loop that filters by group and adds each record to a 15-minute or hourly bar. This is how `fillBars` in `server/stats/spend.go` (lines 100-117) uses it: the group filter is in Go, after the read.
- 15 and 90 dates: `Store.SumDays(harness, from, to)` (`spendstore/store.go` lines 344-360), then a Go loop that filters by group and adds each day sum. `SumDays` has no group parameter, so the group is in the `GROUP BY` and the filter is in Go.
- The server opens the store on each request (`spendstore.Open` in `buildSpend`, `server/stats/spend.go` line 36), so a request starts with an empty SQLite page cache. `Open` also runs the schema script; it took 0.3 to 0.4 ms.
- Both Claude and Codex are timed on their own. A page that reads both costs the sum (about 114 ms for 90 dates).

## Query plans

Proof: the `plan` run in Probe commands (same SQL as the store, with literal values).

- `SpentWindow` (1 and 14 dates): `SEARCH record USING COVERING INDEX record_sum_at (harness=? AND at>? AND at<?)`. No sort: the index order serves `ORDER BY at`. No row lookup in the table.
- `SumDays` (15 and 90 dates): `SEARCH record USING COVERING INDEX record_sum_day (harness=? AND day>? AND day<?)`. No temp b-tree for `GROUP BY`: the index order is `harness, day, project, grp, reason`, which matches the `GROUP BY`. No row lookup in the table.
- Both indexes are defined in `spendstore/store.go` lines 148-149. A `grp = ?` pushed into the SQL of `SumDays` would add `USE TEMP B-TREE FOR GROUP BY` (probe `plan`, third query) because `grp` is skipped in the index; it is not needed, since the group filter in Go costs nothing on 360 rows. This variant was planned but not timed.

## Timings

Milliseconds. "Fresh process" is a new process that opens the store and runs the read once (open plus read; 5 processes per case, median shown, min and max in the raw output). "Warm" is the median of 9 repeat reads on one open connection after the first read. Rows is what the query returns to Go (records for 1 and 14 dates, day sums for 15 and 90). Proof: the `all` run in Probe commands.

Claude (90 percent of the records):

| Dates | Bars | Index | Rows | Group | Fresh process | Warm | Under 250 ms |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 15 min | `record_sum_at` | 5,889 | none | 1.8 | 1.1 | yes |
| 1 | 15 min | `record_sum_at` | 5,889 | Chat | 1.4 | 1.1 | yes |
| 14 | hourly | `record_sum_at` | 81,506 | none | 17.8 | 15.9 | yes |
| 14 | hourly | `record_sum_at` | 81,506 | Chat | 17.6 | 15.7 | yes |
| 15 | daily | `record_sum_day` | 60 | none | 17.0 | 16.1 | yes |
| 15 | daily | `record_sum_day` | 60 | Chat | 17.0 | 16.0 | yes |
| 90 | daily | `record_sum_day` | 360 | none | 102.4 | 100.6 | yes |
| 90 | daily | `record_sum_day` | 360 | Chat | 101.6 | 100.9 | yes |

Codex (10 percent of the records):

| Dates | Group | Fresh process | Warm |
| --- | --- | --- | --- |
| 1 | none / Chat | 0.4 / 0.4 | 0.1 / 0.1 |
| 14 | none / Chat | 2.0 / 2.0 | 1.7 / 1.6 |
| 15 | none / Chat | 2.3 / 2.2 | 1.8 / 1.8 |
| 90 | none / Chat | 11.9 / 12.0 | 11.2 / 11.2 |

Spread: in the raw output the 5 fresh-process runs of a case differ by under 2 ms, and the 9 warm runs by under 3 ms. Nothing came near the limit, so there is no case over 250 ms and no case to explain as over.

## What dominates the time

- Row count in the index range. The time is close to linear in the records the index range covers, not in the rows returned: 14 dates read 81,506 Claude records in about 16 ms, and 15 dates read about 87,000 records in about 16 ms (60 returned rows); 90 dates read about 530,000 records in about 100 ms (360 returned rows). That is about 0.19 microseconds per record, so the 90-date cost scales with the records of the range. Proof: the two row counts and the warm medians in the table; the 15-date and 90-date record counts are estimates from 6,500 records a day (Claude's share), not measured counts.
- Index choice does not hurt: both plans are covering searches with no sort and no temp b-tree.
- Bucketing is cheap: the 14-date read, which buckets 81,506 records one by one in Go, took about the same time (15.9 ms warm) as the 15-date SQL grouping over a similar number of records (16.1 ms warm), so bucketing is not the cost.
- Group filter: no measurable change in either path (rows scanned are identical).
- Open: 0.3 to 0.4 ms per request.
- Headroom: 250 ms at 0.19 microseconds per record is about 1.3 million Claude records in one 90-day range, about 2.5 times the seeded range. The `at`-based reads need no scaling concern at 14 dates.

## Cold and warm

- Fresh process: every cold number is a new process (the probe re-runs its own binary), a new SQLite connection and an empty SQLite page cache. This matches the server, which opens the store per request.
- OS file cache, emptied by the Person: the researcher's `purge` failed (it needs root). The Person then ran `sudo purge && $PROBE one $DB claude 90 - 0` and pasted this line (no secrets):
  `{"case":"claude dates=90 group=\"\"","rows":360,"total":1049870.0599999994,"open_ms":5.804,"first_ms":700.584}`
  So the OS-cold 90-date Claude read is about 706 ms (open 5.8 ms plus first read 700.6 ms), against about 102 ms with a warm OS cache. The work is the same; the extra 600 ms is reading the `record_sum_day` index range (about 530,000 records, 0.19 µs each warm) from disk. It is one run, not a median.
- Scale: the seeded file is 821 MB and the 90-day range holds about 530,000 Claude records. The live database had about 225k records (ticket), so a live OS-cold read is expected to be smaller, but that was not measured here. The earlier cold `sqlite3` sum of 0.43 s on the live copy is not the server code path and was not re-run, so it is not compared.

## Not covered

- OS-cold reads of the other cases (1, 14 and 15 dates), and of a live-sized database: only the 90-date Claude read was run OS-cold, once.
- The real transcripts' 21,320 records (`WriteFiles` plus a collect pass) are not in the database; the effect on the read is under 1 percent of the records.
- The time of the rest of the page (limits, coverage, JSON, HTTP). Only the spend reads were timed. The spec's own speed check (spec `spend-stats-hourly-spend.md` line 158) times the whole `gx server stats` commands.
- A day with no `at` (NULL) is in `SumDays` and not in `SpentWindow`; the seeded data has none.
- The timed data is uniform: 6,500 records a day. A real busy week can hold more per day; the 0.19 microseconds per record rate gives the cost.

## Probe commands

The probe is a throwaway `main` package at `testutil/a6probe/main.go` in the repo checkout, deleted after the run and never committed. Its full text:

```go
// Throwaway A6 probe. Not committed.
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"time"

	_ "modernc.org/sqlite"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/spendseed"
)

var endDay = time.Date(2026, 12, 13, 12, 0, 0, 0, time.Local)

type result struct {
	Case    string    `json:"case"`
	Rows    int       `json:"rows"`
	Total   float64   `json:"total"`
	OpenMs  float64   `json:"open_ms"`
	FirstMs float64   `json:"first_ms"`
	RunsMs  []float64 `json:"runs_ms,omitempty"`
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// run is one read as the server would do it: bars by `at` for up to 14 dates,
// daily bars from SumDays above that. group "" keeps every group (filter in Go,
// as fillBars does).
func run(st *spendstore.Store, harness string, dates int, group string) (int, float64, error) {
	toDay := endDay
	fromDay := toDay.AddDate(0, 0, -(dates - 1))
	var total float64
	if dates <= 14 {
		unit := 15 * time.Minute
		if dates > 1 {
			unit = time.Hour
		}
		from := time.Date(fromDay.Year(), fromDay.Month(), fromDay.Day(), 0, 0, 0, 0, time.Local)
		to := time.Date(toDay.Year(), toDay.Month(), toDay.Day()+1, 0, 0, 0, 0, time.Local)
		spent, err := st.SpentWindow(harness, from, to)
		if err != nil {
			return 0, 0, err
		}
		bars := map[int64]float64{}
		for _, r := range spent {
			if group != "" && r.Group != group {
				continue
			}
			total += r.Dollars
			bars[int64(r.At.Sub(from)/unit)] += r.Dollars
		}
		return len(spent), total, nil
	}
	sums, err := st.SumDays(harness, fromDay.Format(time.DateOnly), toDay.Format(time.DateOnly))
	if err != nil {
		return 0, 0, err
	}
	for _, s := range sums {
		if group != "" && s.Group != group {
			continue
		}
		total += s.Dollars
	}
	return len(sums), total, nil
}

func one(path, harness string, dates int, group string, warm int) result {
	t0 := time.Now()
	st, err := spendstore.Open(path)
	if err != nil {
		panic(err)
	}
	defer st.Close()
	r := result{Case: fmt.Sprintf("%s dates=%d group=%q", harness, dates, group), OpenMs: ms(time.Since(t0))}
	t1 := time.Now()
	r.Rows, r.Total, err = run(st, harness, dates, group)
	if err != nil {
		panic(err)
	}
	r.FirstMs = ms(time.Since(t1))
	for range warm {
		t := time.Now()
		if _, _, err := run(st, harness, dates, group); err != nil {
			panic(err)
		}
		r.RunsMs = append(r.RunsMs, ms(time.Since(t)))
	}
	return r
}

func median(x []float64) float64 {
	y := append([]float64(nil), x...)
	sort.Float64s(y)
	return y[len(y)/2]
}

func main() {
	switch os.Args[1] {
	case "build":
		st, err := spendstore.Open(os.Args[2])
		if err != nil {
			panic(err)
		}
		t := time.Now()
		n, err := spendseed.Full(1, endDay).FillStore(st)
		if err != nil {
			panic(err)
		}
		c, _ := st.Count()
		fmt.Println("filled", n, "count", c, "in", time.Since(t))
		st.Close()
	case "one": // one <db> <harness> <dates> <group> <warm>: JSON line
		d, _ := strconv.Atoi(os.Args[4])
		w, _ := strconv.Atoi(os.Args[6])
		g := os.Args[5]
		if g == "-" {
			g = ""
		}
		b, _ := json.Marshal(one(os.Args[2], os.Args[3], d, g, w))
		fmt.Println(string(b))
	case "all": // all <db> <coldRuns>: each cold run is a new process
		db := os.Args[2]
		cold, _ := strconv.Atoi(os.Args[3])
		for _, h := range []string{"claude", "codex"} {
			for _, d := range []int{1, 14, 15, 90} {
				for _, g := range []string{"-", "Chat"} {
					var firsts, opens, totals []float64
					var rows int
					for range cold {
						out, err := exec.Command(os.Args[0], "one", db, h, strconv.Itoa(d), g, "0").Output()
						if err != nil {
							panic(err)
						}
						var r result
						json.Unmarshal(out, &r)
						firsts = append(firsts, r.FirstMs+r.OpenMs)
						opens = append(opens, r.OpenMs)
						rows, totals = r.Rows, append(totals, r.Total)
					}
					out, err := exec.Command(os.Args[0], "one", db, h, strconv.Itoa(d), g, "9").Output()
					if err != nil {
						panic(err)
					}
					var w result
					json.Unmarshal(out, &w)
					sort.Float64s(firsts)
					fmt.Printf("%-6s dates=%-2d group=%-4s rows=%-7d total=%.2f | fresh-process open+read ms: min %.1f median %.1f max %.1f (open alone median %.1f) | warm median %.1f (runs %v)\n",
						h, d, g, rows, totals[0], firsts[0], median(firsts), firsts[len(firsts)-1], median(opens), median(w.RunsMs), w.RunsMs)
				}
			}
		}
	case "plan":
		db, err := sql.Open("sqlite", "file:"+os.Args[2]+"?mode=ro")
		if err != nil {
			panic(err)
		}
		qs := []struct{ name, q string }{
			{"SpentWindow (1 and 14 dates)", `EXPLAIN QUERY PLAN SELECT at, grp, dollars FROM record WHERE harness = 'claude' AND at >= 1 AND at < 2 ORDER BY at`},
			{"SumDays (15 and 90 dates)", `EXPLAIN QUERY PLAN SELECT day, project, grp, reason, COUNT(*), SUM(input), SUM(output), SUM(cache_read), SUM(cache_write), SUM(dollars) FROM record WHERE harness = 'claude' AND day >= 'a' AND day <= 'b' GROUP BY day, project, grp, reason ORDER BY day, project, grp, reason`},
			{"SumDays with grp = ? added in SQL (not the store's query)", `EXPLAIN QUERY PLAN SELECT day, project, grp, reason, COUNT(*), SUM(dollars) FROM record WHERE harness = 'claude' AND day >= 'a' AND day <= 'b' AND grp = 'Chat' GROUP BY day, project, grp, reason`},
		}
		for _, q := range qs {
			fmt.Println("--", q.name)
			rows, err := db.Query(q.q)
			if err != nil {
				panic(err)
			}
			for rows.Next() {
				var a, b, c int
				var d string
				rows.Scan(&a, &b, &c, &d)
				fmt.Println("  ", d)
			}
			rows.Close()
		}
	}
}
```

Setup and runs, in order, from the repo root at the commit above (`SCRATCH` is any scratch folder):

```sh
SCRATCH=/path/to/scratchpad
mkdir -p testutil/a6probe          # then save the Go text above as testutil/a6probe/main.go
go build -o "$SCRATCH/a6probe" ./testutil/a6probe
scripts/proc-cap "$SCRATCH/a6probe" build "$SCRATCH/a6.db"      # about 72 s, prints: filled 2378680 count 2378680
"$SCRATCH/a6probe" plan "$SCRATCH/a6.db"                         # EXPLAIN QUERY PLAN
purge                                                            # failed: Operation not permitted (needs root)
scripts/proc-cap "$SCRATCH/a6probe" all "$SCRATCH/a6.db" 5       # the timing table
rm -r testutil/a6probe                                           # cleanup
```

Raw output of `all` for the Claude 90-date rows (the rest of the output is in the tables above):

```
claude dates=90 group=-    rows=360     total=1049870.06 | fresh-process open+read ms: min 101.5 median 102.4 max 103.4 (open alone median 0.3) | warm median 100.6
claude dates=90 group=Chat rows=360     total=261747.73 | fresh-process open+read ms: min 101.5 median 101.6 max 102.5 (open alone median 0.3) | warm median 100.9
```
