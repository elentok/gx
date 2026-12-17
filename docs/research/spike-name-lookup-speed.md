# Name lookup speed for the roots of one bar (gx:spend-stats-spike-investigation/11)

Question: how long does it take to resolve session names for the roots of one bar, and what order of lookups keeps a click free of a visible wait on live data?

Measured on 2026-12-17 on live data (read only; `spend.db` was copied). Threshold used for "no visible wait": 200 ms from click to the names being ready (the read of the sessions itself is 1 to 10 ms, per ticket 08).

## Summary

- Held order works: conversation record, then ticket `session_ids`, then harness title, then fallback label. For the busiest bar (343 roots, 2026-12-16) it resolves 39 roots from a conversation record, 289 from a ticket, 12 from a transcript title and 3 to the fallback label (3 transcripts are gone). Only 15 roots (4.4%) reach the title step.
- The cost does not depend on the number of roots. It is two fixed scans: one ticket scan (about 115 ms) and, only when a root needs a title, one transcript listing (about 80 ms). The per-root work is 1 ms for 343 roots plus about 0.7 ms per title parse.
- Reusing `migrations.Attribute` as it is takes about 750 ms. That alone misses the target. A light scan that reads only each ticket's frontmatter and H1 takes about 115 ms.
- Looking up a transcript with a `Glob` per root is a trap: 63 ms per root (4973 project dirs under `~/.claude/projects`), 21.7 s for 343 roots. List all transcripts once instead.
- Target met without an index, but with a thin margin: 155 to 165 ms (parallel scans) against 200 ms. Sequential scans reach 200 to 240 ms in the worst case and miss it.
- Not measured: a truly cold disk cache (`purge` needs root and was refused: "Operation not permitted"). The "cold" rows below are the first run of a new process, with the OS file cache already warm.

## Timings

All times are wall clock of a Go probe (`cmd/zzprobe`, full text in Probe commands), 3 to 5 runs, ranges shown. "Cold" is the first run in a fresh process (no in-process cache); "warm" is runs 2 to 5. The OS file cache was warm in both.

### The building blocks

| Step | Time | Notes |
|---|---|---|
| `migrations.Attribute` (project gx only; today's join) | 742 to 786 ms | globs transcripts, lists 1520 conversation records, reads session metas, loads and parses every live, archived and aged-out ticket |
| Ticket scan A: `tickets.Load` + `LoadArchived` + `AgedOutEpics` + `schema.ParseTicket` (gx only, 10,893 ids) | 712 to 735 ms | the ticket half of `Attribute`; this is what makes it slow |
| Ticket scan B: walk all 14 projects, read frontmatter and H1 only, 8 workers (11,128 ids) | cold 124, warm 113 to 120 ms | 14,415 files under gx `.archive` plus 3764 live files; the directory walk alone is about 50 ms |
| Scan B, live epics only (961 ids) | 56 to 84 ms | mostly the walk |
| Scan B, `.archive` and `.aged-out` only (10,167 ids) | 97 to 102 ms | |
| `conversations.List` (1520 records) | cold 24, warm 16 ms | not needed: a record is read by file name `conversations/<root>.json` |
| Conversation record by file name, per root | about 0.003 ms | 343 roots: part of the 1 ms below |
| Codex `session_index.jsonl` (433 names, 439 lines) | cold 2.4, warm 0.2 to 0.5 ms | one read per click |
| Transcript listing: one `Glob("~/.claude/projects/*/*.jsonl")`, 6337 files | 74 to 84 ms | needed once, only when a root has no gx name |
| Transcript lookup with one `Glob` per root | 63 ms per root | 21.7 s for 343 roots |
| `claudehistory.ConversationMeta` (full parse, title) for all 343 roots | 334 ms total, 1 ms per root | no single transcript over 20 ms |
| Tail-only read (last 256 KB, byte search) for all 343 roots | 58 ms total | found a title for all 343; not needed at 15 roots |

### Resolve the roots of one bar, whole path

Sequential order: ticket scan B, then Codex index, then per-root lookups, then (one listing and) title parses.

| Roots | Roots needing a title | Sequential (cold, then warm) | Parallel scans (3 to 5 runs) |
|---|---|---|---|
| 1 (a ticket-named root) | 0 | scan 140 ms cold, 115 to 120 ms warm; no listing | not needed; about 115 ms |
| 1 (a root with no gx name) | 1 | 133 + 84 + 1 = about 220 ms cold; 118 + 81 + 1 = about 200 ms warm | 153 to 155 ms |
| 50 (first 50 by dollars) | 2 | about 115 + 80 + 3 = about 200 ms | 156 to 161 ms |
| 343 (busiest day, 2026-12-16) | 15 | 146 + 1 + 94 = about 240 ms cold; 115 + 1 + 80 + 10 = about 205 ms warm | 153 to 189 ms (first run 189, then 154 to 156) |
| Full ticket scan alone (scan B) | | 113 to 124 ms | |

Parallel = the ticket scan, the transcript listing and the Codex index run at the same time; the per-root lookups follow (3 ms for 50 roots, 10 ms for 343).

## Order of lookups

1. Conversation record: read `conversations/<root>.json` by file name; no directory scan. Its `ticket` field is the name (the map address for a Design). 39 of 343 roots.
2. Ticket `session_ids`: a map from one ticket scan per read (id to ticket address and H1). 289 of 343.
3. Harness title, only for roots still unnamed. Claude: transcript path from one listing, then `ConversationMeta`. Codex: the `session_index.jsonl` map. 12 of 343 (3.5%).
4. Fallback label (group, harness, first 8 characters of the root id, first day of spend). 3 of 343, these have no transcript left.

Why the order is not the cost driver: the ticket scan runs first and costs the same for 1 or 343 roots. Only the transcript listing is skipped when every root has a gx name.

## Is an index needed

- Not to meet 200 ms on this machine with a warm file cache: the parallel path is about 155 to 165 ms, the ticket-only path (no unnamed roots) about 115 to 145 ms.
- The margin is 35 to 45 ms. A busy machine (server collector, agents running tests) or a cold disk cache would eat it. The scans touch about 18,000 small ticket files and 4973 directories.
- If a repeat click must cost almost nothing, keep an in-process memo of resolved names (root id to name) with positive hits only. A name found through a ticket or a record does not change (the `session_ids` of an archived ticket and a conversation record are write-once in practice; not verified for every code path). After one click on a bar, every later click on its roots costs about 1 ms.
- A persistent index (a table in `spend.db` or a file) is the heavier option. It needs invalidation when a ticket is archived, aged out or gets a new `session_ids` entry, and when `RewriteGroup` or `SetStep` run. Not worth it at 155 ms.
- The transcript listing (80 ms) is the second cost. The collector already reads each transcript path when it collects records, so it could save the path next to the root. Not built or measured; mention only as the cut if the listing proves too slow.

## Recommendation

One design, no index:

- On a click, run two scans at once: a light ticket scan (frontmatter `session_ids` and the H1 only; do not call `migrations.Attribute`) and, only if some root lacks a conversation record and a ticket match, a single transcript listing. Read the Codex `session_index.jsonl` in the same step.
- Resolve every root in the held order from those maps. Parse titles only for the few unnamed roots.
- Keep an in-process memo of resolved names so a second click on the same or an overlapping bar costs milliseconds.

Tradeoff: this meets 200 ms only by a margin of about 40 ms on a first click (about 155 to 165 ms), and it does not hold on a cold file cache (not measured). Against that, there is no new data to keep in sync. Choose this; add a path cache from the collector only if a measurement on a loaded machine shows the first click over 200 ms.

Do not do these:

- Reuse `migrations.Attribute`: about 750 ms, because it parses every ticket with the full parser and does extra work for group and project that a name does not need.
- Glob the transcripts per root: 63 ms per root.
- Run the scans one after the other: 200 to 240 ms in the worst case.

## Caveats

- Warm OS file cache only. The first click after a long idle (cold cache) was not measured.
- One machine, one busy day. The ticket store holds 14,415 files under gx `.archive` and grows with every archived epic: the ticket scan grows with them (about 100 ms for 10,167 archived ids), so the margin shrinks as time goes. The archived part is the one most worth memoizing or indexing if growth continues.
- The title for the few unnamed roots was checked only for presence (12 of 15 found); the text was not compared with what a UI would show.
- `ConversationMeta` uses a 256 KB line buffer; a transcript line over that stops the scan early. No such file showed up in the 343 roots.
- The ticket scan B finds `session_ids` by text. It found 11,128 ids across all projects against 10,893 for the full parser on the gx project alone; the two were not compared id by id.

## Probe commands

```bash
# Setup. S is a scratch dir; the live spend.db is only copied.
S=$(mktemp -d)
mkdir -p "$S/db"
cp ~/.local/state/gx/spend.db "$S/db/spend.db"

# A temporary worktree of this repo, to build the probe inside the module (it imports gx packages).
git worktree add "$S/wt" HEAD
# Write the Go program below to $S/wt/cmd/zzprobe/main.go (a file write, not committed), then:
(cd "$S/wt" && go build -o "$S/probe" ./cmd/zzprobe)

# Roots of the busiest day (343 roots), by dollars. Format: harness|root
sqlite3 "$S/db/spend.db" "select harness, root from record where day='2026-12-16' and root<>'' group by harness, root order by sum(dollars) desc" > "$S/roots343.txt"
# One root with no gx name (found with SHOW_UNNAMED=1; first line of the output):
SHOW_UNNAMED=1 "$S/probe" "$S/roots343.txt" 343 resolve | rg '^UNNAMED' | sed -n 1p
# put that line (without the UNNAMED| prefix) in $S/roots1u.txt

# Timings (run each 3 to 5 times; the first run is "cold" = new process, warm OS cache)
"$S/probe" "$S/roots343.txt" 343 attribute      # today's join
"$S/probe" "$S/roots343.txt" 343 scanA          # tickets via the full parser, gx only
"$S/probe" "$S/roots343.txt" 343 scanB          # light ticket scan, all projects
"$S/probe" "$S/roots343.txt" 343 scanLive
"$S/probe" "$S/roots343.txt" 343 scanArchive
"$S/probe" "$S/roots343.txt" 343 convlist
for n in 50 343; do "$S/probe" "$S/roots343.txt" $n resolve; "$S/probe" "$S/roots343.txt" $n resolvepar; done
"$S/probe" "$S/roots1u.txt" 1 resolve
"$S/probe" "$S/roots1u.txt" 1 resolvepar
"$S/probe" "$S/roots343.txt" 1 resolve          # one ticket-named root
"$S/probe" "$S/roots343.txt" 343 titledetail    # per-root Glob cost, full parse, tail read

# Cold cache attempt (refused without root: "Unable to purge disk buffers: Operation not permitted")
purge

# Cleanup
git worktree remove --force "$S/wt"
```

`cmd/zzprobe/main.go` in full (it reads the files and writes nothing):

```go
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/claudehistory"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

type hit struct{ addr, title string }

var t0 time.Time

// scanFilter, when set, limits scanB to the paths it accepts.
var scanFilter func(string) bool

func lap(label string) {
	fmt.Printf("%-52s %8.1f ms\n", label, float64(time.Since(t0).Microseconds())/1000)
	t0 = time.Now()
}

func main() {
	rootsFile, nStr, mode := os.Args[1], os.Args[2], os.Args[3]
	n, _ := strconv.Atoi(nStr)
	home, _ := os.UserHomeDir()
	data := filepath.Join(home, ".local/share/gx")
	ticketsDir := filepath.Join(data, "tickets")

	type root struct{ h, id string }
	var roots []root
	f, _ := os.Open(rootsFile)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		h, id, _ := strings.Cut(sc.Text(), "|")
		roots = append(roots, root{h, id})
	}
	if n > len(roots) {
		n = len(roots)
	}
	roots = roots[:n]
	t0 = time.Now()

	switch mode {
	case "attribute": // today's join, as is (gx project only)
		a, err := migrations.Attribute(config.DirsFrom(os.Environ()), filepath.Join(ticketsDir, "gx"))
		lap(fmt.Sprintf("migrations.Attribute (gx project) err=%v", err))
		_ = a
		return
	case "scanA": // allEpics + ParseTicket for one project, like Attribute's ticket half
		m := scanA(filepath.Join(ticketsDir, "gx"))
		lap(fmt.Sprintf("scanA gx: Load+LoadArchived+AgedOut+ParseTicket (%d ids)", len(m)))
		return
	case "scanLive", "scanArchive": // split the scan: live epics vs .archive + .aged-out
		wantDot := mode == "scanArchive"
		scanFilter = func(p string) bool {
			isDot := strings.Contains(p, "/.archive/") || strings.Contains(p, "/.aged-out/")
			return isDot == wantDot
		}
		m := scanB(ticketsDir)
		lap(fmt.Sprintf("%s: light scan, all projects (%d ids)", mode, len(m)))
		return
	case "scanB": // light scan of every project: frontmatter only, 8 workers
		m := scanB(ticketsDir)
		lap(fmt.Sprintf("scanB all projects: light frontmatter scan (%d ids)", len(m)))
		return
	case "resolve":
		// full resolve in the held order for the first n roots
		m := scanB(ticketsDir)
		lap(fmt.Sprintf("1 ticket scan (scanB, %d ids)", len(m)))
		cx := codexIndex(home)
		lap(fmt.Sprintf("codex session_index (%d names)", len(cx)))
		cdir := filepath.Join(data, "conversations")
		var nConv, nTicket, nTitle, nFallback int
		var needTitle []root
		for _, r := range roots {
			if b, err := os.ReadFile(filepath.Join(cdir, r.id+".json")); err == nil {
				var rec conversations.Record
				if json.Unmarshal(b, &rec) == nil && rec.Ticket != "" {
					nConv++
					continue
				}
			}
			if _, ok := m[r.id]; ok {
				nTicket++
				continue
			}
			needTitle = append(needTitle, r)
		}
		lap(fmt.Sprintf("conv-record + ticket lookups (%d conv, %d ticket)", nConv, nTicket))
		if os.Getenv("SHOW_UNNAMED") != "" {
			for _, r := range needTitle {
				fmt.Printf("UNNAMED|%s|%s\n", r.h, r.id)
			}
		}
		var byID map[string]string
		for _, r := range needTitle {
			if r.h == "codex" {
				if cx[r.id] != "" {
					nTitle++
				} else {
					nFallback++
				}
				continue
			}
			if byID == nil { // one listing of every project dir, only when a title is needed
				g0 := time.Now()
				byID = map[string]string{}
				all, _ := filepath.Glob(filepath.Join(home, ".claude/projects/*/*.jsonl"))
				for _, p := range all {
					byID[strings.TrimSuffix(filepath.Base(p), ".jsonl")] = p
				}
				fmt.Printf("  (one transcript listing: %d files, %.1f ms)\n", len(all), float64(time.Since(g0).Microseconds())/1000)
			}
			p, ok := byID[r.id]
			if !ok {
				nFallback++
				continue
			}
			c, err := claudehistory.ConversationMeta(p)
			if err == nil && c.Title != "" {
				nTitle++
			} else {
				nFallback++
			}
		}
		lap(fmt.Sprintf("titles for %d unnamed roots (%d title, %d fallback)", len(needTitle), nTitle, nFallback))
		return
	case "resolvepar":
		// same order, but the ticket scan and the transcript listing run at once
		// and the listing is only waited for when a root needs a title.
		var m map[string]hit
		var byID map[string]string
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); m = scanB(ticketsDir) }()
		listed := make(chan struct{})
		go func() {
			defer close(listed)
			byID = map[string]string{}
			all, _ := filepath.Glob(filepath.Join(home, ".claude/projects/*/*.jsonl"))
			for _, p := range all {
				byID[strings.TrimSuffix(filepath.Base(p), ".jsonl")] = p
			}
			wg.Done()
		}()
		cx := codexIndex(home)
		wg.Wait() // worst case: both done (a click needs the listing only for unnamed roots)
		_ = listed
		lap(fmt.Sprintf("parallel: ticket scan + transcript listing + codex index (%d ids)", len(m)))
		cdir := filepath.Join(data, "conversations")
		var nConv, nTicket, nTitle, nFallback int
		for _, r := range roots {
			if b, err := os.ReadFile(filepath.Join(cdir, r.id+".json")); err == nil {
				var rec conversations.Record
				if json.Unmarshal(b, &rec) == nil && rec.Ticket != "" {
					nConv++
					continue
				}
			}
			if _, ok := m[r.id]; ok {
				nTicket++
				continue
			}
			if r.h == "codex" {
				if cx[r.id] != "" {
					nTitle++
				} else {
					nFallback++
				}
				continue
			}
			p, ok := byID[r.id]
			if !ok {
				nFallback++
				continue
			}
			if c, err := claudehistory.ConversationMeta(p); err == nil && c.Title != "" {
				nTitle++
			} else {
				nFallback++
			}
		}
		lap(fmt.Sprintf("per-root lookups (%d conv, %d ticket, %d title, %d fallback)", nConv, nTicket, nTitle, nFallback))
		return
	case "titles": // worst case: parse a transcript title for every root, no gx names
		var bytesRead int64
		for _, r := range roots {
			if r.h != "claude" {
				continue
			}
			ps, _ := filepath.Glob(filepath.Join(home, ".claude/projects/*", r.id+".jsonl"))
			if len(ps) == 0 {
				continue
			}
			if st, err := os.Stat(ps[0]); err == nil {
				bytesRead += st.Size()
			}
			_, _ = claudehistory.ConversationMeta(ps[0])
		}
		lap(fmt.Sprintf("ConversationMeta for ALL %d roots (%.1f MB)", len(roots), float64(bytesRead)/1e6))
		return
	case "titledetail", "titlefast":
		// per root: Glob time, full-parse time, and a tail-only read of the last 256 KB.
		var totGlob, totParse, totFast time.Duration
		var found, fastFound int
		for _, r := range roots {
			if r.h != "claude" {
				continue
			}
			g0 := time.Now()
			ps, _ := filepath.Glob(filepath.Join(home, ".claude/projects/*", r.id+".jsonl"))
			totGlob += time.Since(g0)
			if len(ps) == 0 {
				continue
			}
			st, _ := os.Stat(ps[0])
			if mode == "titledetail" {
				p0 := time.Now()
				c, _ := claudehistory.ConversationMeta(ps[0])
				d := time.Since(p0)
				totParse += d
				if c.Title != "" {
					found++
				}
				if d > 20*time.Millisecond {
					fmt.Printf("  %6.1f MB parse %7.1f ms\n", float64(st.Size())/1e6, float64(d.Microseconds())/1000)
				}
			}
			f0 := time.Now()
			title := tailTitle(ps[0], st.Size())
			totFast += time.Since(f0)
			if title != "" {
				fastFound++
			}
		}
		fmt.Printf("glob total %.1f ms, full parse total %.1f ms (%d titled), tail-256KB total %.1f ms (%d titled)\n",
			float64(totGlob.Microseconds())/1000, float64(totParse.Microseconds())/1000, found,
			float64(totFast.Microseconds())/1000, fastFound)
		return
	case "convlist":
		recs, _ := conversations.List(filepath.Join(data, "conversations"))
		lap(fmt.Sprintf("conversations.List (%d records)", len(recs)))
		return
	}
}

func scanA(project string) map[string]hit {
	out := map[string]hit{}
	live, _ := tickets.Load(project)
	arch, _ := tickets.LoadArchived(project)
	aged, _ := tickets.AgedOutEpics(project)
	for _, e := range append(append(live, arch...), aged...) {
		for _, t := range e.Tickets {
			st, err := schema.ParseTicket(t.FilePath())
			if err != nil {
				continue
			}
			for _, id := range st.SessionIDs {
				out[id] = hit{e.Name + "/" + t.Identifier, t.Title}
			}
		}
	}
	return out
}

// scanB walks every ticket file and reads only the frontmatter lines it needs.
func scanB(dir string) map[string]hit {
	var mu sync.Mutex
	out := map[string]hit{}
	paths := make(chan string, 256)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range paths {
				b, err := os.ReadFile(p)
				if err != nil || !bytes.HasPrefix(b, []byte("---\n")) {
					continue
				}
				end := bytes.Index(b[4:], []byte("\n---"))
				if end < 0 {
					continue
				}
				fm, body := string(b[4:4+end]), b[4+end:]
				i := strings.Index(fm, "session_ids:")
				if i < 0 {
					continue
				}
				var ids []string
				for _, l := range strings.Split(fm[i+len("session_ids:"):], "\n")[1:] {
					l = strings.TrimSpace(l)
					if !strings.HasPrefix(l, "- ") {
						break
					}
					ids = append(ids, strings.TrimSpace(l[2:]))
				}
				title := ""
				if j := bytes.Index(body, []byte("\n# ")); j >= 0 {
					rest := body[j+3:]
					if k := bytes.IndexByte(rest, '\n'); k >= 0 {
						rest = rest[:k]
					}
					title = string(rest)
				}
				mu.Lock()
				for _, id := range ids {
					out[id] = hit{filepath.Base(p), title}
				}
				mu.Unlock()
			}
		}()
	}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".md") && strings.Contains(p, "/issues/") && (scanFilter == nil || scanFilter(p)) {
			paths <- p
		}
		return nil
	})
	close(paths)
	wg.Wait()
	return out
}

// tailTitle reads the last 256 KB of a transcript and returns the last
// custom-title or ai-title found there, by plain byte search.
func tailTitle(path string, size int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	const win = 256 * 1024
	off := size - win
	if off < 0 {
		off = 0
	}
	buf := make([]byte, size-off)
	if _, err := f.ReadAt(buf, off); err != nil && len(buf) == 0 {
		return ""
	}
	title := ""
	for _, line := range bytes.Split(buf, []byte("\n")) {
		if !bytes.Contains(line, []byte(`"ai-title"`)) && !bytes.Contains(line, []byte(`"custom-title"`)) {
			continue
		}
		var d struct{ CustomTitle, AITitle string }
		if json.Unmarshal(line, &d) == nil {
			if d.CustomTitle != "" {
				title = d.CustomTitle
			} else if d.AITitle != "" && title == "" {
				title = d.AITitle
			}
		}
	}
	return title
}

func codexIndex(home string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(filepath.Join(home, ".codex/session_index.jsonl"))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var d struct{ ID, ThreadName string }
		var raw map[string]string
		if json.Unmarshal(sc.Bytes(), &raw) == nil {
			d.ID, d.ThreadName = raw["id"], raw["thread_name"]
			out[d.ID] = d.ThreadName
		}
	}
	return out
}
```
