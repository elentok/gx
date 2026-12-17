# Root fill duration (spend-stats-spike-investigation/12)

Commit read: `ccba3ba1192702568a7b709415788fe6dcd8d535` (branch `spend-stats-spike-investigation-design`). Probe ran on 2026-12-17 on a copy of `spend.db`; the live file was not touched, no product code changed.

## Summary

- The fill takes about 20 seconds on this machine (Apple M-series, 12 cores): 18.4 s to read and parse 9,502 transcripts (9.1 GB on disk), about 1 s to join, 0.65 to 0.8 s to write all rows in one transaction.
- The time is almost all transcript parsing. The SQL part is under 2 s.
- It fills 155,576 of 194,299 empty-root Claude records ($4,767 of $5,743). The other 38,723 ($976) have no transcript left and stay empty: 34,349 of them are older than 30 days, 4,374 are inside the last 30 days.
- On this data there are no fork copies: no message id sits in two root conversations, so "first writer wins" is never used. Every matched id has exactly one root.
- A startup migration step does not block the HTTP listener (migrations run in a goroutine after `Serve`), but it holds back the ticket index, the first rescan, claiming and the spend collector for those 20 s, and the web UI shows the "Migrating tickets" strip. That is noticeable but harmless once, and it matches the existing `spend-store-import` step, which already reads every transcript at startup.
- Recommendation: run it as a named startup migration step (like `fixCodexCwd`), with a progress-safe design (done marker written last, chunked writes). Background is only worth it above roughly 30 seconds. See Recommendation.

## Timings

Two runs, each on a fresh copy of `spend.db`. The transcripts were already in the OS file cache (a purge was refused earlier and was not retried), so these are warm numbers. A truly cold first read of 9.1 GB would be slower; it was not measured.

| Phase | Run 1 | Run 2 |
| --- | --- | --- |
| Walk `~/.claude/projects` (file list) | 173 ms | 170 ms |
| Read and parse transcripts (`ClaudeFileObservations`) | 18.37 s | 18.33 s |
| Join to empty-root records (query + map lookup) | 1.07 s | 0.93 s |
| Write: one transaction, 155,576 prepared `UPDATE ... WHERE id=? AND root=''` | 0.82 s | 0.65 s |
| Total | 20.43 s | 20.08 s |

Notes:

- 456,637 usage-bearing lines with both ids were read into 190,900 distinct `requestId/messageId` ids. The transcript count grew by one between runs (a live session), so the two runs differ by about 50 lines.
- Parsing is CPU-bound on one goroutine (the probe is single-threaded, as the collector's loop is). Parsing files in parallel would cut the 18 s roughly by the core count, but this was not measured.
- The write is cheap because `record` has the `id` primary key (WITHOUT ROWID). The extra indexes (`record_root` and others) did not slow it past 0.8 s.

## Match counts

Empty-root Claude records in the copy: 194,299 ($5,743.09). All have step `~old`.

| Group | Records | Dollars |
| --- | --- | --- |
| Empty-root, total | 194,299 | $5,743.09 |
| of which in the last 30 days | 159,450 | $4,866.21 |
| Matched to a transcript (filled) | 155,576 | $4,767.11 |
| of which in the last 30 days | 155,076 | not split |
| Unmatched (no transcript holds the id) | 38,723 | $975.97 |
| of which older than 30 days | 34,349 | not split |
| of which in the last 30 days | 4,374 | not split |
| Matched with exactly one root | 155,576 | $4,767.11 |
| Fork-copy ambiguous (id under two root folders) | 0 | $0.00 |
| Subagent line whose recorded session differs from its parent root | 0 | $0.00 |

Across all 190,900 ids in the transcripts (not only the empty-root ones): 0 appear under more than one root folder, and 0 are `LineageConflicting` by the collector's rule. So the tie-break "the session that wrote it first gets it" is a safety rule for other machines, not something this data exercises. It is implemented in the probe (earliest `Usage.At`, then lowest root) but never decides a row here.

Only 500 records older than 30 days match (155,576 minus 155,076), so the older ~34k are almost all unmatched, as the ticket expected. The 4,374 unmatched recent records are the ones worth checking before shipping (see Caveats).

## Startup path

How steps run:

- The server starts the HTTP listener first, then runs the migrations in a goroutine: `go s.migrator.MigrateAll(ctx)` after `s.http.Serve(s.ln)` (`server/server.go:776`, `:791`). Steps do not block the listener.
- `MigrateAll` runs the projects one after another (`server/projects/migrate.go:98-135`). Each project takes an exclusive project lock and runs every pending step with `reg.Run` (`server/projects/migrate.go:193-205`, `migrations/registry.go:113-145`). A step is recorded as applied per project in the project's applied file after it returns.
- Machine-wide steps (`spend-store-import`, `codex-cwd-project`) are registered like project steps, so they are called once per project but guard themselves with a marker file in the state dir and return at once when it exists (`migrations/spendimport.go:18-20,41-44`, `migrations/spendcodexcwd.go:15-33`). The fill must do the same, or it would scan 9 GB once per project.
- What waits for the migrations (`Done`/`StartupDone`): the ticket index readiness (`server/server.go:689`), the first rescan, merge recovery and run reclaim (`server/lifecycle/startup.go:49-70`), the store watch (`server/server.go:808`), claiming (`server/sched/claim.go:26`) and the Claude spend collector (`server/limits/tokenpoll.go:455`, waits on `MigrationsDone`). The web UI shows a one-row "Migrating tickets" strip with project and step progress; it "blocks nothing" (`webui/src/restart/MigratingStrip.tsx:5-13`).
- So a 20 s step means: the server answers, the page loads, but ticket data and the queue stay not ready for about 20 extra seconds, and spend stats stop updating for that time.

What else runs there, from `server.log` (first rescan and later steps begin about 0.6 s after the last migration note on a normal restart, for example 2026-12-16 20:09:26.187 to 20:09:26.343): normal restarts spend well under a second in migrations because applied steps are skipped (`SkipApplied: true`).

The only comparable cost is the one-time `spend-store-import` step, which already reads every transcript (up to 90 days back) and writes spend.db at startup (`migrations/spendimport.go:37-83`, `spendBackfillDays = 90`). The new fill has the same shape and a similar order of cost, so startup already has a precedent. The cost of the other registered steps was not measured; most are no-ops (`migrations/steps.go:44-229`).

Writers on `spend.db`:

- The collector `Upsert` keeps the stored `Root` of an existing row (`spendstore/store.go:284`: `merged.Root = old.Root`), so it never fills an empty root by itself. A fill step is required; waiting for the collector does not work.
- All writers use the same connection settings: WAL, `synchronous(NORMAL)`, `busy_timeout` 5 s, immediate transactions (`spendstore/store.go:102-121`). A second writer waits up to 5 s for the lock, then gets SQLITE_BUSY.
- During a startup step the collector is not running (it waits for `MigrationsDone`), so there is no concurrent writer from the collector. The Codex step and spend import also run under the same rule.

## Recommendation

Run it as a startup migration step, like `fixCodexCwd`.

- Why: about 20 s once, one time per machine, with the UI already showing "Migrating tickets". No locking design is needed, because the collector waits for the migrations. It reuses the established step plus marker pattern and fails safe (a crash reruns it).
- Threshold I would use: up to about 30 s at startup is fine. Above that, or if a cold read of the transcripts is much slower on another machine, move it to the background. The probe is warm, so measure a cold run once if the Person's machine is the target: that is the case that could cross the line.
- Design of the step:
  - Name it, never rename it. Done-marker file in the state dir, written last. Return early when the marker exists, on `e.DryRun`, or with no `e.StateDir`.
  - Read every transcript once with `metrics.ClaudeFileObservations`, build `requestId/messageId` to first-writer root (earliest `At`, then lowest root; a subagent copy carries its parent's root through `Roots[0]`).
  - Update only `harness='claude' AND root=''`, never touch group, project or step. Write in chunks (for example 10,000 rows per transaction), not one transaction, so any other writer waits for a short lock, not the whole fill. One 155k-row transaction took under 0.8 s here, so this is a safety margin, not a need.
  - Rows with no transcript stay empty. Do not set a placeholder; write a count note so the Person sees "N records have no transcript".
  - Parse transcripts in a small worker pool (not measured) if the cold time is long.
- If you pick background instead, it needs:
  - A done marker plus a "running" state, so a restart does not start a second fill.
  - Writes in short chunked transactions with retry on SQLITE_BUSY, because the collector `Upsert` and `SetStep` writers use the same file and the 5 s busy timeout.
  - The `WHERE root=''` guard on every update, so a row the collector filled meanwhile is not overwritten.
  - The stats page must tolerate a half-filled `root` while it runs, and stay correct when it ends (show an "updating" note).
  - A named goroutine tied to the server context for clean stop, since `MigrateAll` does not stop a step in progress when ctx ends (`server/projects/migrate.go:95-97`).
  Tradeoff: no startup delay, but more moving parts and a window of mixed results. For a 20 s one-time job that is the worse trade.

## Caveats

- Warm cache only. Cold read time of 9.1 GB was not measured; the OS purge was refused earlier and was not retried.
- The copy of `spend.db` was taken without its `-wal` file, so rows written in the last minutes before the copy may be missing. The counts (194,299 empty root; 159,450 in the last 30 days) match a query on the first copy.
- File count: the probe walked 9,502 `.jsonl` files (subagent transcripts included). The ticket text said about 6,337; the larger number counts every transcript under `~/.claude/projects`.
- 4,374 empty-root records inside the last 30 days found no transcript. Likely causes are lines the collector's reader skips, or transcripts deleted since; the cause was not checked. If the fill ships, these stay without a root.
- The "fork-copy ambiguous" count is 0 here, so the first-writer rule was not exercised on real data. Test it with a synthetic pair of transcripts.
- The id used for the join is the stored one, `requestId/messageId` (`migrations/claudecollect.go:310`), not the message id alone.
- The collector stores `root` only when `Lineage() == LineageRoot` (`migrations/claudecollect.go:285-288`); a conflicting response stays empty there. The held design is looser: the fill assigns the first writer for those. Record this difference in the ticket, because later collector ticks will not reach the same answer for such an id.
- Dollars of the unmatched split by age were not computed.

## Probe commands

Setup and run, in order. `$SCRATCH` is any scratch directory; `$REPO` is a checkout of this repo at the commit above (the probe imports its packages through a `replace`).

```sh
SCRATCH=/path/to/scratchpad
REPO=/path/to/gx-checkout
mkdir -p $SCRATCH/probe
cp ~/.local/state/gx/spend.db $SCRATCH/spend.db
rm -f $SCRATCH/spend.db-wal $SCRATCH/spend.db-shm
```

`$SCRATCH/probe/go.mod` (then copy `$REPO/go.sum` next to it and run `go -C $SCRATCH/probe mod tidy`):

```
module probe

go 1.27.3

require github.com/elentok/gx v0.0.0

replace github.com/elentok/gx => /path/to/gx-checkout
```

`$SCRATCH/probe/main.go`:

```go
package main

import (
	"database/sql"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/ralphloop/metrics"
	_ "modernc.org/sqlite"
)

type first struct {
	at    time.Time
	root  string
	roots map[string]bool // union of every copy's evidence, as the collector reconciles it
	paths map[string]bool // distinct path-derived roots
	n     int
}

func main() {
	dbPath, home := os.Args[1], os.Args[2]
	t0 := time.Now()

	// Phase 1: read and parse every transcript (collector's own reader).
	var files []string
	_ = filepath.WalkDir(filepath.Join(home, ".claude", "projects"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".jsonl") {
			files = append(files, p)
		}
		return nil
	})
	tWalk := time.Since(t0)
	ids := map[string]*first{}
	lines := 0
	for _, f := range files {
		obs, err := metrics.ClaudeFileObservations(home, f)
		if err != nil {
			fmt.Fprintln(os.Stderr, "read", err)
			continue
		}
		for _, o := range obs {
			r := o.Observation
			if r.RequestID == "" || r.MessageID == "" || len(o.Roots) == 0 {
				continue
			}
			lines++
			id := r.RequestID + "/" + r.MessageID
			e := ids[id]
			if e == nil {
				e = &first{roots: map[string]bool{}, paths: map[string]bool{}}
				ids[id] = e
			}
			e.n++
			for _, x := range o.Roots {
				e.roots[x] = true
			}
			e.paths[o.Roots[0]] = true
			at := r.Usage.At
			if e.root == "" || (!at.IsZero() && (e.at.IsZero() || at.Before(e.at))) ||
				(at.Equal(e.at) && o.Roots[0] < e.root) {
				e.at, e.root = at, o.Roots[0]
			}
		}
	}
	tRead := time.Since(t0)

	// Phase 2: join to empty-root records.
	q := url.Values{}
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Opaque: dbPath, RawQuery: q.Encode()}).String())
	if err != nil {
		panic(err)
	}
	defer db.Close()
	t1 := time.Now()
	rows, err := db.Query(`select id, day, dollars from record where harness='claude' and root=''`)
	if err != nil {
		panic(err)
	}
	type upd struct{ id, root string }
	var ups []upd
	cut := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	var total, unmatched, matched, collectorRoot, forkAmb, subSess int
	var dTotal, dMatched, dUnm, dCollector, dFork, dSub float64
	var recent, recentMatched int
	for rows.Next() {
		var id, day string
		var d float64
		_ = rows.Scan(&id, &day, &d)
		total++
		dTotal += d
		if day >= cut {
			recent++
		}
		e := ids[id]
		if e == nil {
			unmatched++
			dUnm += d
			continue
		}
		matched++
		dMatched += d
		if day >= cut {
			recentMatched++
		}
		switch {
		case len(e.roots) == 1:
			collectorRoot++
			dCollector += d
		case len(e.paths) > 1:
			forkAmb++
			dFork += d
		default:
			subSess++
			dSub += d
		}
		ups = append(ups, upd{id, e.root})
	}
	rows.Close()
	tJoin := time.Since(t1)

	// Phase 3: batch UPDATE in one transaction.
	t2 := time.Now()
	tx, err := db.Begin()
	if err != nil {
		panic(err)
	}
	st, _ := tx.Prepare(`update record set root=? where id=? and harness='claude' and root=''`)
	for _, u := range ups {
		if _, err := st.Exec(u.root, u.id); err != nil {
			panic(err)
		}
	}
	st.Close()
	if err := tx.Commit(); err != nil {
		panic(err)
	}
	tWrite := time.Since(t2)

	multiPath, multiRoots := 0, 0
	for _, e := range ids {
		if len(e.paths) > 1 {
			multiPath++
		}
		if len(e.roots) > 1 {
			multiRoots++
		}
	}
	fmt.Printf("all ids: in_two_or_more_root_dirs=%d conflicting_by_collector=%d\n", multiPath, multiRoots)
	fmt.Printf("files=%d lines=%d distinct_ids=%d\n", len(files), lines, len(ids))
	fmt.Printf("walk=%v read_parse=%v (cumulative %v) join=%v write=%v total=%v\n", tWalk, tRead-tWalk, tRead, tJoin, tWrite, time.Since(t0))
	fmt.Printf("empty_root=%d ($%.2f) last30=%d matched=%d ($%.2f) matched_last30=%d unmatched=%d ($%.2f)\n", total, dTotal, recent, matched, dMatched, recentMatched, unmatched, dUnm)
	fmt.Printf("matched: single_root=%d ($%.2f) fork_copy_ambiguous=%d ($%.2f) subagent_session_mismatch=%d ($%.2f)\n", collectorRoot, dCollector, forkAmb, dFork, subSess, dSub)
}
```

Build and run (copy a fresh `spend.db` before each run, because the probe writes to it):

```sh
go -C $SCRATCH/probe build -o $SCRATCH/probe/probe .
cp ~/.local/state/gx/spend.db $SCRATCH/spend.db && rm -f $SCRATCH/spend.db-wal $SCRATCH/spend.db-shm
$SCRATCH/probe/probe $SCRATCH/spend.db "$HOME"
```

Side queries on the copy (before the probe writes):

```sh
sqlite3 $SCRATCH/spend.db "select count(*), sum(root=''), round(sum(case when root='' then dollars else 0 end),2) from record where harness='claude'"
sqlite3 $SCRATCH/spend.db "select count(*), round(sum(dollars),2) from record where harness='claude' and root='' and day>=date('now','-30 day')"
sqlite3 $SCRATCH/spend.db "select step, count(*) from record where harness='claude' and root='' group by step"
```

Results: 229,560 Claude records, 194,299 with empty root ($5,743.09); 159,450 of them ($4,866.21) in the last 30 days; all 194,299 have step `~old`.

No probe was denied.
