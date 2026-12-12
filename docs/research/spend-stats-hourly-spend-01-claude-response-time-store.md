# Claude response time store (gx:spend-stats-hourly-spend/01)

Question: where do Claude 15-minute spend buckets live, and does the store stay fast (Assumption A2)?

Code read is branch `usage-cost-watch-usage-by-group-impl` at `cbf0c05fc` (not merged on 2026-12-12). Data is the Person's real transcripts, copied to a temp dir, on 2026-12-12.

## Answer

- The branch already sees every response's time. The reconciled response has `At` (earliest copy), but `claudeResponsesOf` keeps only `Day` and drops it. Keeping it costs one field: +39 bytes per record in the indented JSON (+11.5%), no extra parsing.
- The size problem is not the time field. The per-response file is already 68 MB on this machine (197,648 records) and the branch rewrites the whole file on every commit. After a year at today's rate it is about 830 MB without time and 924 MB with it.
- SQLite (`modernc.org/sqlite`, pure Go, BSD-3-Clause) is the only option that keeps the 30 s poll and the Stats page inside the budget after a year. Recommended.
- A bigger risk sits outside the store: the live pass re-reads all 9.35 GB of transcripts (22 s, warm) whenever any transcript file changed. That is almost every tick while a session runs. Per-file progress (the store already has a `Progress` map) makes it 54 ms. This must land with any store choice.

## Does the branch see each response's time

- Transcript reader: `transcript/response.go:24-54` builds an observation per assistant line. Its `Usage.At` is "the assistant line's time" (`transcript/transcript.go:23-26`).
- Reconciler: `ralphloop/metrics/claude_responses.go:30-31` keeps `At` as "the earliest recorded timestamp of any copy"; `:96-98` computes it; `:111-113` derives `Day` from it. A response with no time sets `UnknownDay`.
- Rebuild (`migrations/claudestep.go:39-86`) and live collection (`migrations/claudecollect.go:74-121`) both call `claudeResponsesOf` (`claudecollect.go:14-37`). It builds `tokenledger.Response{ID, Day, Project, Group, Reason, Input, CacheWrite, CacheRead, Output, Dollars}` (`tokenledger/claude.go:31-42`). `r.At` is not copied. So both paths see the time and both drop it.
- Real data: 466,859 raw observations reconcile to 197,648 responses. Zero responses lack a time (`unknownDay=false`, `incompleteDays=0`).
- Cost of keeping it: add `At time.Time json:"at"` to `Response`. RFC 3339 with the local offset or Z is 20 to 30 bytes; the measured delta is 39 bytes per indented record (7.88 MB for 197,648 records). No extra reads. Records already stored by the branch before this change have no time. A rescan replaces a record when the new output is not smaller (`claudecollect.go:26`), so records whose transcripts still exist get a time on the next rescan. Records whose transcripts were pruned stay without one.
- When `At` is stored, a later copy of the same response must not raise it: keep the smaller time on replace (the reconciler's rule is "earliest copy").

## Data on this machine

- 9,741 transcript files, 9.35 GB, under `~/.claude/projects` (5,000 project directories).
- Records per day (from 197,648 responses, 37 days with data between 2026-10-22 and 2026-12-12). Transcripts before about 2026-11-12 are sparse (8 to 500 records per day), so the rate is read from the last 30 days.
- Last 30 days (2026-11-13 to 2026-12-12): 188,826 records, mean 6,294 per calendar day, 6,744 per active day (28 active days), peak 16,055 (2026-12-02).
- A year at 6,294 per day is about 2.30 million records. The scaled test used 2,371,776 records (12 copies of the real set with shifted times), about 3% above that.

## Size

| Store | Now (197,648 records) | Year (2.37 M records) |
| --- | --- | --- |
| `claude-usage.json` as the branch writes it (no time) | 68.3 MB | 829 MB |
| Same with `at` per record | 76.2 MB (+7.9 MB) | 924 MB (+95 MB) |
| 15-minute aggregate file (per bucket, project, Agent group: dollars, output) | 2.6 MB, 38,318 rows | 31.3 MB, 461,379 rows |
| SQLite, `responses` table with `at` and an index on `at` | 40.1 MB | 495 MB |

Caveat: the branch's attribution (project and Agent group) needs ticket data, so the probe gives each response a synthetic project (12 values) and group (11 values) by hashing. IDs, times, token counts and dollars are real. Real group and project names are of similar length, so sizes hold within a few percent. The aggregate row count depends on how many project and group pairs are active per bucket; real data has fewer projects than 12, so the aggregate is, if anything, smaller.

## Timings

Median of 5 to 9 runs on this laptop (12 cores). "Update" is one live pass that adds 30 responses.

| Step | JSON file with time | JSON plus 15-minute aggregate file | SQLite |
| --- | --- | --- | --- |
| Load, now | 196 ms | aggregate 12.6 ms | open and first query 0.4 ms |
| Load, year | 2.71 s | aggregate 156 ms | 0.4 ms |
| Update, now | 404 ms (load, upsert, indent, atomic write) | 404 ms + 23 ms | 0.1 ms |
| Update, year | 7.04 s | 7.04 s + 311 ms | 0.1 ms |
| 5-hour window query, now (after load) | 3.5 ms | 0 ms | 0.3 ms |
| 5-hour window query, year (after load) | 75 ms | 0.3 ms | 0.3 ms |
| Weekly window query, now (after load) | 6.2 ms | 0.6 ms | 22.1 ms |
| Weekly window query, year (after load) | 77.7 ms | 0.8 ms | 35.6 ms |
| 5-hour query including load, year | 2.78 s | 156 ms | 0.3 ms |
| Weekly query including load, year | 2.79 s | 155 ms | 35.6 ms |
| Bulk fill of all records | n/a | n/a | 0.47 s now, 7.77 s year |

- The queries group by 15-minute bucket and Agent group. The SQLite query is `SELECT at/900*900, grp, sum(dollars) ... GROUP BY 1,2` on an indexed `at`. Its weekly cost is in the 35 ms range at 2.4 M rows because a week holds about 45,000 rows; an hourly or 15-minute rollup table would make it constant, but it is not needed.
- The JSON aggregate update adds little, but the per-response file still has to be rewritten on each commit (`Commit` does `load`, change, `MarshalIndent`, `WriteFileAtomic` under a lock: `tokenledger/claude.go:131-154`). That is the 404 ms and 7 s.
- The Stats page reads the file on every call: `ClaudeLedger.Range` calls `load()` (`tokenledger/claude.go:171-174`), reached from `server/stats/claudeusage.go:30,94`. So today's Stats request already pays the 196 ms load (2.7 s after a year) with no change to the time field.

## Budget and the poll

Budget I measured against (my choice, not a gx rule): the poll interval is 30 s (`server/limits/tokenpoll.go:31`); a collection pass should be under 500 ms (under 2% of the interval, and it holds the store lock); a page request should answer in under 250 ms so the page feels instant.

| Option | Poll pass, now | Poll pass, year | Page request, now | Page request, year |
| --- | --- | --- | --- | --- |
| JSON file with time | 404 ms, passes | 7.0 s, fails | about 200 ms, borderline | 2.8 s, fails |
| JSON plus aggregate | 427 ms, passes | 7.4 s, fails | 13 ms, passes | 156 ms, passes |
| SQLite | 0.1 ms, passes | 0.1 ms, passes | 22 ms, passes | 36 ms, passes |

The aggregate fixes the page but not the poll, because the per-response rewrite stays.

### The transcript re-read (outside the store, but it decides A2)

- `collectClaude` sets `rescan` when `storeSignature` of the whole transcript tree differs from the last tick (`server/limits/tokenpoll.go:239-250`). `CollectClaude` with `Rescan` then reads every transcript via `claudeReconciled` (`migrations/claudecollect.go:93-97`).
- Measured on the copy: the signature walk is 236 ms for 9,741 files (paid every tick); a full re-read is 20.4 s first time and 22.3 s warm (about 15 s of CPU; 466,859 observations, reconcile adds 0.44 s). Any file written since the last tick, in any session, triggers it. With a session running that is almost every tick, so a tick can take 22 s of a 30 s interval.
- Reading only files changed in the last 10 minutes (21 files, 23.3 MB) takes 54 ms.
- Fix to ship with the store: keep a per-file checkpoint (size and mtime, or byte offset) in the `Progress` map the store already has (`tokenledger/claude.go:60-62`) and read only changed files, with a full recovery scan on start. Because a response can sit in several files and the payload with the most output wins, an incremental read must merge with the stored record (keep the larger output, the earlier `At`); the branch already has the output rule at `claudecollect.go:26`.

## SQLite driver

- Pure Go: `modernc.org/sqlite` v1.64.0 (a Go translation of SQLite via `modernc.org/libc`; no cgo). Used through `database/sql` with driver name `sqlite`. Measured above.
- License: BSD-3-Clause for the driver (`LICENSE` in the module: "Copyright (c) 2017 The Sqlite Authors", three-clause text). SQLite itself is public domain (`LICENSE-SQLITE` in the module). Its dependencies in the build are `modernc.org/libc`, `modernc.org/mathutil`, `modernc.org/memory` and `github.com/remyoudompheng/bigfft`; check their licenses (BSD-style) when the ADR is written. `go list -m all` shows no other database driver in gx.
- Cost: `go get modernc.org/sqlite` adds 5 modules. A hello-world program grows from 2.4 MB to 9.6 MB with the import (+7.2 MB). gx has no database dependency today.
- Other pure-Go option, not measured: `github.com/ncruces/go-sqlite3` (MIT, SQLite compiled to WebAssembly, runs on wazero). Not probed, so its numbers are unknown.
- Settings used: WAL, `synchronous(NORMAL)`, `busy_timeout(5000)`, `WITHOUT ROWID` table keyed by the response ID, `ON CONFLICT(id) DO UPDATE` for replace semantics. Several processes can open the file at once; WAL gives readers that do not block the writer.

## Recommendation

Use SQLite (`modernc.org/sqlite`) for the Claude per-response store, with `at` per record, and answer the 15-minute and hourly queries with `GROUP BY` on `at`. Record it in the ADR with these numbers.

- A year at today's rate: poll update 0.1 ms against 7.0 s, page query 0.3 to 36 ms against 2.8 s, file 495 MB against 924 MB.
- It is the only option where the write cost does not grow with the whole history, so the poll cannot get slower as data piles up.
- The JSON plus aggregate option is the right answer only if the Person wants no new dependency; then split the files: keep per-response records in the old JSON (still slow to write), and read only the aggregate for the page. It does not fix the poll, so it is a stopgap.
- Do not store only the aggregate: the response ID is what stops double counting and lets a rescan replace a partial streaming snapshot.
- Ship with it: (1) the per-file checkpoint so the poll stops re-reading 9.35 GB, (2) a one-time import of existing `claude-usage.json` records into SQLite (the branch is unmerged, so do the schema change before merge if the other session agrees; otherwise a migration step), (3) the Interactive-to-Chat rename as a column update in the same migration.
- Option to cap size (not measured): response IDs are only needed while their transcripts exist. Older rows could be folded into a 15-minute rollup table, which also gives constant-time weekly queries. Decide this in the build, not now.

## Caveats

- No `claude-usage.json` exists on this machine yet (the branch is not merged), so records were rebuilt with the branch's own reader and reconciler (`ClaudeObservations`, `ReconcileClaudeResponses`), not read from the file. Project and group are synthetic.
- The year numbers are 12 copies of the real set with shifted times, not a real year. Transcripts older than about a month are missing on this machine, so a real year cannot be rebuilt from disk; the store would accumulate it.
- Timings are single-machine medians with a warm page cache after the first read. The JSON writes use `os.WriteFile` and rename with no fsync, and SQLite uses WAL with `synchronous(NORMAL)`; neither forces a flush per write, so the comparison is fair, but the durable-write cost is not measured (`synchronous(FULL)` was not run). Memory use of the JSON load was not measured (the probe's heap figure was taken after the loaded copy was freed, so it is left out).
- The Codex side is out of scope here (ticket 02).

## Sources

- `tokenledger/claude.go` (branch `usage-cost-watch-usage-by-group-impl`, `cbf0c05fc`): `Response`, `Commit`, `load`, `Range`.
- `migrations/claudecollect.go`, `migrations/claudestep.go`, `ralphloop/metrics/claude_responses.go`, `ralphloop/metrics/session_days.go`, `transcript/response.go`, `transcript/transcript.go`, `server/limits/tokenpoll.go`, `server/stats/claudeusage.go`, `server/claudestats.go` (same branch).
- `modernc.org/sqlite` v1.64.0 module source and `LICENSE`, fetched with `go get`.

## Probe commands

The probe runs against a detached worktree of the usage-by-group branch (read only for the branch itself; the probe files are untracked scratch files there). It needs the `modernc.org/sqlite` module added to that worktree's `go.mod`.

```sh
S=/private/tmp/claude-501/s/436633762586/scratchpad   # scratch root; change it
REPO=/Users/david/dev/gx/spend-stats-hourly-spend-design
git -C $REPO worktree add --detach $S/impl usage-cost-watch-usage-by-group-impl
mkdir -p $S/home/.claude $S/home2/.claude
cp -R ~/.claude/projects $S/home/.claude/projects        # APFS clone, fast
cp -Rp ~/.claude/projects $S/home2/.claude/projects      # keeps mtimes, for the scan step
cd $S/impl && go get modernc.org/sqlite@latest
mkdir -p $S/impl/cmd/rtprobe $S/impl/cmd/szA $S/impl/cmd/szB
# write cmd/rtprobe/main.go and cmd/rtprobe/read.go and cmd/szA, cmd/szB from the listings below
go build -o $S/rtprobe ./cmd/rtprobe
go build -o $S/szA ./cmd/szA
go build -o $S/szB ./cmd/szB
cd $S
./rtprobe extract $S/home $S/out > extract.txt          # reads transcripts, 21 s, writes out/responses.json
./rtprobe bench $S/out                                  # sizes and timings, now
mkdir -p out12 && cp out/responses.json out12/
SCALE=12 ./rtprobe bench $S/out12                       # about 2.37 M records, 90 s
./rtprobe scan $S/home2                                 # signature walk, incremental read, full re-read
ls -l szA szB                                           # binary size with and without sqlite
rg '^day (2026-11-1[3-9]|2026-11-[23]|2026-12)' extract.txt | awk '{s+=$3; n++} END {print s, n, s/30, s/n}'
```

`cmd/szA/main.go`:

```go
package main

import "fmt"

func main() { fmt.Println("hi") }
```

`cmd/szB/main.go`:

```go
package main

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

func main() {
	db, _ := sql.Open("sqlite", ":memory:")
	fmt.Println("hi", db != nil)
}
```

`cmd/rtprobe/read.go`:

```go
package main

import "github.com/elentok/gx/transcript"

func transcriptRead(path string) ([]transcript.ClaudeResponseObservation, bool, error) {
	return transcript.ReadClaudeResponseObservations(path)
}
```

`cmd/rtprobe/main.go`:

```go
// rtprobe measures where Claude 15-minute spend buckets could live.
// Usage: rtprobe extract HOME OUT   (read transcripts, write OUT/responses.json)
//        rtprobe bench OUT          (build the stores and time them)
//        rtprobe scan HOME          (time the live-poll side)
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tokenledger"
	_ "modernc.org/sqlite"
)

type Rec struct {
	ID         string    `json:"id"`
	Day        string    `json:"day"`
	At         time.Time `json:"at"`
	Project    string    `json:"project"`
	Group      string    `json:"group"`
	Reason     string    `json:"reason,omitempty"`
	Input      int64     `json:"input"`
	CacheWrite int64     `json:"cacheWrite"`
	CacheRead  int64     `json:"cacheRead"`
	Output     int64     `json:"output"`
	Dollars    float64   `json:"dollars"`
}

type Agg struct {
	Bucket  int64   `json:"b"` // unix seconds of the 15 minute start
	Project string  `json:"p"`
	Group   string  `json:"g"`
	Dollars float64 `json:"d"`
	Output  int64   `json:"o"`
}

var groups = []string{"Queue", "Queue", "Queue", "Design", "Design", "Chat", "Chat", "Judge", "Triage", "One-off", "Other"}

func pick(s string, n int) int {
	h := fnv.New32a()
	h.Write([]byte(s))
	return int(h.Sum32()) % n
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func since(t time.Time) string { return time.Since(t).Round(time.Millisecond).String() }

func extract(home, out string) {
	must(os.MkdirAll(out, 0o755))
	t0 := time.Now()
	obs, err := metrics.ClaudeObservations(home)
	must(err)
	t1 := time.Now()
	rec := metrics.ReconcileClaudeResponses(obs, time.Local)
	t2 := time.Now()
	fmt.Printf("observations=%d read=%s reconcile=%s responses=%d unknownDay=%v incompleteDays=%d\n",
		len(obs), t1.Sub(t0).Round(time.Millisecond), t2.Sub(t1).Round(time.Millisecond), len(rec.Responses), rec.Coverage.UnknownDay, len(rec.Coverage.IncompleteDays))
	var recs []Rec
	for _, r := range rec.Responses {
		if r.Day == "" {
			continue
		}
		src := ""
		if len(r.Sources) > 0 {
			src = filepath.Base(filepath.Dir(r.Sources[0]))
		}
		u := r.Usage
		recs = append(recs, Rec{
			ID: r.RequestID + "|" + r.MessageID, Day: r.Day, At: r.At,
			Project: fmt.Sprintf("proj%d", pick(src, 12)), Group: groups[pick(r.RequestID, len(groups))],
			Input: int64(u.InputTokens), CacheWrite: int64(u.CacheCreationInputTokens),
			CacheRead: int64(u.CacheReadInputTokens), Output: int64(u.OutputTokens), Dollars: r.CostUSD,
		})
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].At.Before(recs[j].At) })
	b, _ := json.Marshal(recs)
	must(os.WriteFile(filepath.Join(out, "responses.json"), b, 0o644))
	perDay := map[string]int{}
	var dollars float64
	for _, r := range recs {
		perDay[r.Day]++
		dollars += r.Dollars
	}
	days := make([]string, 0, len(perDay))
	for d := range perDay {
		days = append(days, d)
	}
	sort.Strings(days)
	fmt.Printf("records=%d days=%d first=%s last=%s totalDollars=%.0f\n", len(recs), len(days), days[0], days[len(days)-1], dollars)
	for _, d := range days {
		fmt.Printf("day %s %d\n", d, perDay[d])
	}
}

func bucketOf(t time.Time) int64 { return t.Unix() / 900 * 900 }

func ledgerFile(path string, recs []Rec, withAt bool) int {
	// Same shape the branch writes: map keyed by ID, MarshalIndent.
	type d struct {
		Responses map[string]any    `json:"responses"`
		Coverage  map[string]any    `json:"coverage"`
		Progress  map[string]string `json:"progress"`
	}
	data := d{Responses: map[string]any{}, Coverage: map[string]any{}, Progress: map[string]string{}}
	for _, r := range recs {
		if withAt {
			data.Responses[r.ID] = r
		} else {
			data.Responses[r.ID] = tokenledger.Response{ID: r.ID, Day: r.Day, Project: r.Project, Group: r.Group,
				Input: r.Input, CacheWrite: r.CacheWrite, CacheRead: r.CacheRead, Output: r.Output, Dollars: r.Dollars}
		}
	}
	b, err := json.MarshalIndent(data, "", "  ")
	must(err)
	must(os.WriteFile(path, b, 0o644))
	return len(b)
}

type store struct {
	Responses map[string]Rec `json:"responses"`
	Coverage  map[string]any `json:"coverage"`
	Progress  map[string]string
}

func loadJSON(path string) store {
	b, err := os.ReadFile(path)
	must(err)
	var s store
	must(json.Unmarshal(b, &s))
	return s
}

func heap() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc >> 20
}

func med(f func() time.Duration, n int) time.Duration {
	var ds []time.Duration
	for range n {
		ds = append(ds, f())
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	return ds[len(ds)/2].Round(100 * time.Microsecond)
}

func sumWindow(recs map[string]Rec, from, to time.Time) map[string]float64 {
	out := map[string]float64{}
	for _, r := range recs {
		if !r.At.Before(from) && r.At.Before(to) {
			out[fmt.Sprintf("%d|%s", bucketOf(r.At), r.Group)] += r.Dollars
		}
	}
	return out
}

func sumAgg(aggs []Agg, from, to time.Time) map[string]float64 {
	out := map[string]float64{}
	lo, hi := bucketOf(from), to.Unix()
	for _, a := range aggs {
		if a.Bucket >= lo && a.Bucket < hi {
			out[fmt.Sprintf("%d|%s", a.Bucket, a.Group)] += a.Dollars
		}
	}
	return out
}

func buildAgg(recs []Rec) []Agg {
	m := map[string]*Agg{}
	for _, r := range recs {
		b := bucketOf(r.At)
		k := fmt.Sprintf("%d|%s|%s", b, r.Project, r.Group)
		a := m[k]
		if a == nil {
			a = &Agg{Bucket: b, Project: r.Project, Group: r.Group}
			m[k] = a
		}
		a.Dollars += r.Dollars
		a.Output += r.Output
	}
	out := make([]Agg, 0, len(m))
	for _, a := range m {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bucket < out[j].Bucket })
	return out
}

func bench(out string) {
	b, err := os.ReadFile(filepath.Join(out, "responses.json"))
	must(err)
	var recs []Rec
	must(json.Unmarshal(b, &recs))
	if k := os.Getenv("SCALE"); k != "" {
		var n int
		fmt.Sscan(k, &n)
		base := recs
		span := base[len(base)-1].At.Sub(base[0].At) + time.Hour
		var all []Rec
		for c := n - 1; c >= 1; c-- {
			for _, r := range base {
				r.ID = fmt.Sprintf("%s#%d", r.ID, c)
				r.At = r.At.Add(-time.Duration(c) * span)
				r.Day = r.At.Local().Format("2006-01-02")
				all = append(all, r)
			}
		}
		recs = append(all, base...)
	}
	last := recs[len(recs)-1].At
	fmt.Printf("records=%d first=%s last=%s\n", len(recs), recs[0].At.Format(time.RFC3339), last.Format(time.RFC3339))
	to := last.Add(time.Minute)
	from5 := to.Add(-5 * time.Hour)
	from7 := to.Add(-7 * 24 * time.Hour)
	// new responses for one live pass: 30 fresh IDs.
	fresh := make([]Rec, 30)
	for i := range fresh {
		fresh[i] = recs[len(recs)-1-i]
		fresh[i].ID = fmt.Sprintf("fresh-%d|msg_%d", i, i)
		fresh[i].At = last.Add(time.Duration(i) * time.Second)
	}

	// --- file sizes
	asIs := filepath.Join(out, "claude-usage-asis.json")
	withAt := filepath.Join(out, "claude-usage-at.json")
	sz0 := ledgerFile(asIs, recs, false)
	sz1 := ledgerFile(withAt, recs, true)
	aggs := buildAgg(recs)
	aggB, _ := json.Marshal(aggs)
	aggPath := filepath.Join(out, "claude-spend-15m.json")
	must(os.WriteFile(aggPath, aggB, 0o644))
	fmt.Printf("size asis(day only)=%.2fMB withAt=%.2fMB (+%.2fMB, +%d B/rec) agg15m=%.2fMB aggRows=%d\n",
		float64(sz0)/1e6, float64(sz1)/1e6, float64(sz1-sz0)/1e6, (sz1-sz0)/len(recs), float64(len(aggB))/1e6, len(aggs))

	// --- JSON as it is (+ at): load, update, query
	fmt.Printf("JSON(+at) load=%s heapMB=%d\n", med(func() time.Duration { t := time.Now(); _ = loadJSON(withAt); return time.Since(t) }, 5), heap())
	fmt.Printf("JSON(asis,no at) load=%s\n", med(func() time.Duration {
		t := time.Now()
		bb, _ := os.ReadFile(asIs)
		var s struct {
			Responses map[string]tokenledger.Response `json:"responses"`
		}
		must(json.Unmarshal(bb, &s))
		return time.Since(t)
	}, 5))
	s := loadJSON(withAt)
	fmt.Printf("JSON(+at) query5h=%s query7d=%s\n",
		med(func() time.Duration { t := time.Now(); sumWindow(s.Responses, from5, to); return time.Since(t) }, 9),
		med(func() time.Duration { t := time.Now(); sumWindow(s.Responses, from7, to); return time.Since(t) }, 9))
	upd := filepath.Join(out, "upd.json")
	fmt.Printf("JSON(+at) update(load+30 upsert+MarshalIndent+atomic write)=%s\n", med(func() time.Duration {
		t := time.Now()
		st := loadJSON(withAt)
		for _, r := range fresh {
			st.Responses[r.ID] = r
		}
		bb, err := json.MarshalIndent(st, "", "  ")
		must(err)
		must(os.WriteFile(upd+".tmp", bb, 0o644))
		must(os.Rename(upd+".tmp", upd))
		return time.Since(t)
	}, 5))

	// --- JSON + 15m aggregate (separate file)
	loadAgg := func() []Agg {
		bb, err := os.ReadFile(aggPath)
		must(err)
		var a []Agg
		must(json.Unmarshal(bb, &a))
		return a
	}
	fmt.Printf("AGG load=%s\n", med(func() time.Duration { t := time.Now(); loadAgg(); return time.Since(t) }, 9))
	a := loadAgg()
	fmt.Printf("AGG query5h=%s query7d=%s (after load)\n",
		med(func() time.Duration { t := time.Now(); sumAgg(a, from5, to); return time.Since(t) }, 9),
		med(func() time.Duration { t := time.Now(); sumAgg(a, from7, to); return time.Since(t) }, 9))
	fmt.Printf("AGG query5h incl load=%s query7d incl load=%s\n",
		med(func() time.Duration { t := time.Now(); sumAgg(loadAgg(), from5, to); return time.Since(t) }, 9),
		med(func() time.Duration { t := time.Now(); sumAgg(loadAgg(), from7, to); return time.Since(t) }, 9))
	fmt.Printf("AGG update (JSON response update above + agg load/merge/write)=%s\n", med(func() time.Duration {
		t := time.Now()
		ag := loadAgg()
		idx := map[string]int{}
		for i, x := range ag {
			idx[fmt.Sprintf("%d|%s|%s", x.Bucket, x.Project, x.Group)] = i
		}
		for _, r := range fresh {
			k := fmt.Sprintf("%d|%s|%s", bucketOf(r.At), r.Project, r.Group)
			if i, ok := idx[k]; ok {
				ag[i].Dollars += r.Dollars
			} else {
				ag = append(ag, Agg{Bucket: bucketOf(r.At), Project: r.Project, Group: r.Group, Dollars: r.Dollars})
			}
		}
		bb, _ := json.Marshal(ag)
		must(os.WriteFile(upd+".agg.tmp", bb, 0o644))
		must(os.Rename(upd+".agg.tmp", upd+".agg"))
		return time.Since(t)
	}, 5))

	// --- SQLite (modernc.org/sqlite)
	dbPath := filepath.Join(out, "spend.db")
	os.Remove(dbPath)
	os.Remove(dbPath + "-wal")
	os.Remove(dbPath + "-shm")
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	must(err)
	_, err = db.Exec(`CREATE TABLE responses(id TEXT PRIMARY KEY, day TEXT, at INTEGER, project TEXT, grp TEXT, reason TEXT,
		input INTEGER, cache_write INTEGER, cache_read INTEGER, output INTEGER, dollars REAL) WITHOUT ROWID;
		CREATE INDEX responses_at ON responses(at);`)
	must(err)
	ins := func(tx *sql.Tx, rs []Rec) {
		st, err := tx.Prepare(`INSERT INTO responses VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET
			day=excluded.day, at=excluded.at, project=excluded.project, grp=excluded.grp, reason=excluded.reason,
			input=excluded.input, cache_write=excluded.cache_write, cache_read=excluded.cache_read, output=excluded.output, dollars=excluded.dollars`)
		must(err)
		defer st.Close()
		for _, r := range rs {
			_, err := st.Exec(r.ID, r.Day, r.At.Unix(), r.Project, r.Group, r.Reason, r.Input, r.CacheWrite, r.CacheRead, r.Output, r.Dollars)
			must(err)
		}
	}
	t0 := time.Now()
	tx, _ := db.Begin()
	ins(tx, recs)
	must(tx.Commit())
	fmt.Printf("SQLite bulk insert %d rows=%s\n", len(recs), since(t0))
	db.Close()
	fi, _ := os.Stat(dbPath)
	fmt.Printf("SQLite file size=%.2fMB\n", float64(fi.Size())/1e6)

	open := func() *sql.DB {
		d, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
		must(err)
		return d
	}
	fmt.Printf("SQLite open+first query (cold open)=%s\n", med(func() time.Duration {
		t := time.Now()
		d := open()
		var n int
		must(d.QueryRow(`SELECT count(*) FROM responses WHERE at >= ?`, from5.Unix()).Scan(&n))
		d.Close()
		return time.Since(t)
	}, 5))
	d := open()
	defer d.Close()
	q := func(from time.Time) {
		rows, err := d.Query(`SELECT at/900*900 AS b, grp, sum(dollars) FROM responses WHERE at >= ? AND at < ? GROUP BY b, grp`, from.Unix(), to.Unix())
		must(err)
		defer rows.Close()
		for rows.Next() {
			var b int64
			var g string
			var s float64
			must(rows.Scan(&b, &g, &s))
		}
	}
	fmt.Printf("SQLite query5h=%s query7d=%s (open handle)\n",
		med(func() time.Duration { t := time.Now(); q(from5); return time.Since(t) }, 9),
		med(func() time.Duration { t := time.Now(); q(from7); return time.Since(t) }, 9))
	fmt.Printf("SQLite update(30 upserts, one tx)=%s\n", med(func() time.Duration {
		t := time.Now()
		tx, _ := d.Begin()
		ins(tx, fresh)
		must(tx.Commit())
		return time.Since(t)
	}, 9))
	var n int
	_ = d.QueryRow(`SELECT count(*) FROM responses`).Scan(&n)
	fmt.Printf("SQLite rows=%d heapMB=%d\n", n, heap())
}

// scan times the live-poll side: the store signature walk, a read of only the
// files changed in the last window, and a full re-read.
func scan(home string, window time.Duration) {
	root := filepath.Join(home, ".claude", "projects")
	type f struct {
		path string
		mod  time.Time
		size int64
	}
	t0 := time.Now()
	var files []f
	var total int64
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			files = append(files, f{p, fi.ModTime(), fi.Size()})
			total += fi.Size()
		}
		return nil
	})
	fmt.Printf("signature walk: files=%d bytes=%.2fGB time=%s\n", len(files), float64(total)/1e9, since(t0))
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	cut := files[0].mod.Add(-window)
	var n, nb int64
	t1 := time.Now()
	var obsN int
	for _, x := range files {
		if x.mod.Before(cut) {
			break
		}
		obs, _, err := transcriptRead(x.path)
		must(err)
		obsN += len(obs)
		n++
		nb += x.size
	}
	fmt.Printf("changed within %s of newest: files=%d bytes=%.1fMB obs=%d read=%s\n", window, n, float64(nb)/1e6, obsN, since(t1))
	t2 := time.Now()
	obs, err := metrics.ClaudeObservations(home)
	must(err)
	t3 := time.Now()
	rec := metrics.ReconcileClaudeResponses(obs, time.Local)
	fmt.Printf("full re-read (warm): obs=%d read=%s reconcile=%s resp=%d\n", len(obs), t3.Sub(t2).Round(time.Millisecond), since(t3), len(rec.Responses))
}

func main() {
	switch os.Args[1] {
	case "scan":
		scan(os.Args[2], 10*time.Minute)
	case "extract":
		extract(os.Args[2], os.Args[3])
	case "bench":
		bench(os.Args[2])
	}
}
```

Raw results (kept short): `extract` printed `observations=466859 read=20.43s reconcile=446ms responses=197648 unknownDay=false incompleteDays=0`; `scan` printed `signature walk: files=9741 bytes=9.35GB time=236ms`, `changed within 10m0s of newest: files=21 bytes=23.3MB obs=1388 read=54ms`, `full re-read (warm): obs=467064 read=22.267s reconcile=440ms`; `szA` is 2,429,714 bytes and `szB` is 9,606,690 bytes.
