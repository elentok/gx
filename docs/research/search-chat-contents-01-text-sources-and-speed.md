# Text sources and speed of a search over open items

Research for gx:search-chat-contents/01. Measured 2026-12-30 on one computer, read-only.
Code references are at `2b948553d`.

## Answer

- **Conversation files are large, the text in them is tiny.** 234 files, 393 MB, hold 1.0 MB of
  text that Closed chats' reader searches. The ticket store holds 15.2 MB of open written text.
- **A full read per request costs about 320 to 390 ms warm with 8 workers**, and about 950 ms with
  one. This is a sum of parts measured apart, not one end-to-end run (see "Speed of a full read").
- About half of that is **finding the files**, not reading them: `indexFiles` takes 120 to 139 ms
  and reading all 2,026 conversation records takes 31 to 35 ms.
- **Text kept in memory** searches the conversations in under 3 ms and holds 1.2 MB more heap.
- **SQLite FTS5 (trigram)** queries in 0.1 to 0.2 ms, with a 5.7 MB database.
- A **raw byte check** does not help a common word: it stays near 250 ms with 8 workers.

## Method and limits

- Machine: Apple M6, 12 cores, 24 GB, macOS (Darwin 27.2). Load average 6.7 to 7.8, so maxima are
  noisy. Medians are reported.
- The probe is a test file inside `server/sessions/closedchats`, so it calls the real `indexFiles`,
  `group`, `find`, `readMessages` and `written`. It calls `tickets.Load` for the ticket store. It
  asks the running server for placements with `gx server snapshot --json`. It reads session metas,
  records and drafts straight from their files (the draft stores' constructors can delete files).
- **Warm**: the originals, 100% of pages resident (checked with `mincore`), median of 7 runs.
- **Cold**: run on private copies of the same files, never on the originals. Each copy was written
  with `F_NOCACHE`, then dropped with `msync(MS_INVALIDATE)` before every run. `mincore` showed 0%
  of pages resident. Median of 3 runs. Directory and inode metadata stayed cached, so this is not
  the state after a restart of the computer. The copies were deleted.
- Words: `error` (common), `deadlock` and `semaphore` (rare), `zzqxnotthere` (no match).
- Matching is `find`'s: a case-insensitive substring, line by line, stopping at the first hit.
- Not measured: an end-to-end HTTP request, several searches at once, cancelling a search, the web
  side, compressed Codex rollouts (no open item had one), subagent files.
- The data is live, so counts move by one or two between runs.
- Documented interfaces and provider terms for reading these files were not checked again. See
  "Documented interfaces and terms" in the `research/restore-chat-03-search` findings: Claude Code's
  transcript format is internal and can change on any release.

## Where each kind of text lives

"Store" below is the ticket store, `<data>/tickets/<project>/`. `<data>` is `~/.local/share/gx`,
`<state>` is `~/.local/state/gx`.

| Kind | Text is in | Lists and reads it | "Open" is | Opens at |
| --- | --- | --- | --- | --- |
| Plain chat | session name in `<data>/sessions/<id>/meta.json`; conversations in harness files | `Manager.ListSessionMetas` (`server/sessions/sessions.go:631`), `workspaces.Store.Place` (`server/workspaces/membership.go:88`), `closedchats` `group` and `find` (`closedchats.go:228`, `search.go:15`) | the session folder exists and its placement is `chat` (`membership.go:140-146`); stopped ones count | `agentHref(sessionId)` |
| Design | map epic in the store (`ticket.md`, `issues/*.md`); conversations in harness files | `tickets.Load` (`tickets/loader.go:27`); **no exported function found that lists a Design's conversations** | a map epic whose folder is not under `.archive` | `designHref(project:epic)` |
| Chat draft | `<state>/chat-drafts/<id>/draft.json` (`name`, `brief`) | `chatdrafts.Store.List` (`server/chatdrafts/store.go:140`) | the folder exists | `chatDraftHref(id)` |
| Design draft | `<state>/design-drafts/<id>/draft.json` (`slug`, `idea`) | `drafts.Store.List` (`server/designs/drafts/store.go:159`) | the folder exists | `draftHref(id)` |
| Epic | store `ticket.md` body | `tickets.Load`; the server already holds it, `Index.Loaded` (`server/index/index.go:274`) | not a dot folder (`loader.go:27`); held and finished ones count | `epicHref(project:epic)` |
| Ticket | store `issues/*.md` | same, `loadTicketFile` sets `Body` (`loader.go:149`) | its epic is open | `ticketHref(project:epic/NN)` |
| Map ticket | store `issues/*.md` of a map epic | same | its map is open | `ticketHref(project:epic/NN)` |
| Initiative | store `ticket.md`, `kind: initiative` | `tickets.Load`; page list `Epics.Initiatives` (`server/epics/initiatives.go:18`) | not under `.archive` | `initiativeHref(project:slug)` |
| Follow-up | store `follow-ups/issues/*.md` | `followuplist.Lister.Open` (`server/followuplist/followuplist.go:55`) or the loaded `follow-ups` epic | in `follow-ups`, not `follow-ups-archived` | `followUpHref(project:follow-ups/NN)` |
| One-off | store `one-offs/issues/*.md` | the loaded `one-offs` epic; `oneofflist` also lists archived ones | in `one-offs`, not `one-offs-archived` or `.aged-out` | `ticketHref(project:one-offs/NN)` |

- Web addresses are in `webui/src/hrefs.ts`, routes in `webui/src/routes.tsx`. Cards pick theirs in
  `jumpHref` (`webui/src/nav/JumpMenu.tsx:17`) and `titleHref` (`webui/src/epics/cardLinks.ts:5`).
  The new addresses were read from the code, not tried in a browser.
- `Followuplist.Open` leaves out follow-ups that are claimed or already decided by a judge.
- A done or cancelled one-off stays in `one-offs` for 30 days, then ages out
  (`server/queue/oneoffsweep.go:27`). So "open" includes finished and cancelled one-offs: of 1,735
  here, 1,458 are done, 226 cancelled, 31 paused, 20 open.
- **Backlog epics** (13, with 401 tickets) are a kind the map does not name.
- A Design card also stands for its `-impl` epic (`server/epics/epiclist.go:222`). The `-impl`
  epic's tickets are their own text; its agents' conversations are not counted as the Design's here.

### Open written text

| Kind | Count | Text |
| --- | --- | --- |
| Design (map) / map tickets | 36 / 222 | 0.4 / 0.8 MB |
| Loop epics / tickets | 27 / 569 | under 0.05 / 5.5 MB |
| Backlog epics / tickets | 13 / 401 | under 0.05 / 1.1 MB |
| Initiatives | 9 | 0.1 MB |
| Follow-ups | 156 | 0.3 MB |
| One-offs | 1,735 | 7.1 MB |
| Chat drafts / Design drafts | 2 / 1 | under 0.05 MB |
| **Total (tickets and epic bodies)** | 3,168 entries | **15.2 MB** |

- The archived follow-ups (2,139, 3.4 MB) are not in the total.
- Epic folders also hold 573 other `.md` files (3.0 MB), not in the total. A separate `fd` count of
  576 splits them: 529 publish drafts (copies of ticket text), 26 claim checks, 7 launch files, 14 at
  an epic's top level. No epic folder holds a `spec.md`.
- Searching this text in memory, one worker: 19 to 31 ms (`error` 574 entries matched, `deadlock`
  22, `semaphore` 2). The server's index already holds it, so a search reads no ticket file.
- Loading the store from disk took 320 to 390 ms the first time in the probe process (the OS cache
  was warm) and 16 to 18 ms again. The server pays this today, not per search.

## Design conversations and their files

**How a conversation maps to a file** (`server/sessions/closedchats/files.go`):

- Claude: `~/.claude/projects/<folder>/<conversation id>.jsonl` (`indexFiles`, `files.go:38`).
- Codex: the rollout under `~/.codex/sessions` or `archived_sessions` whose name ends in the id,
  plain or `.jsonl.zst` (`codexsession.RolloutsByID`, `codexsession/chat.go:87`).
- Any harness other than Codex reads as Claude.

**How a Design maps to conversations:**

- A session meta holds only the **newest** conversation (`conversation_id`,
  `server/sessions/sessmeta/sessmeta.go:105`).
- The conversation records, `<data>/conversations/<id>.json`, keep every one. A record belongs to a
  Design when the epic part of its `ticket` is the map's address (`tickets/oneoff.EpicAddress`;
  `conversations.SumEpicTotals` matches the same way).
- Using the metas alone finds 21 files (42.6 MB) for the open Designs. Using the records finds
  **185 files (321.7 MB)**. A Design has a median of 4 recorded conversations, p90 15, max 26.
- The chat-identity chain that Closed chats uses added nothing on top of the records.

**Sessions on this computer** (168 Design sessions, 144 of them of an archived or deleted Design):

| Harness, state | Has a file | No file |
| --- | --- | --- |
| Claude, live | 26 | 0 |
| Claude, exited | 68 | 70 |
| Codex, exited | 4 | 0 |

- No session lacked a conversation id.
- The **24 sessions of the 36 open Designs**: 19 live with a file, 2 exited with a file, 3 exited
  without one. All Claude.
- Of the open Designs' 212 recorded conversations, **27 have no file**. Their last use was 31 to 67
  days ago (median 57). This fits Claude Code deleting transcripts after 30 days by default
  ([sessions docs](https://code.claude.com/docs/en/sessions)). That cause is not confirmed.
- **8 of the 36 open Designs have no recorded conversation**: none has `design_started_at`, so no
  design session ever opened for them.
- A Design with lost or no files can still be found by its written text.

## Speed of a full read

### Sizes

| Open items | Items | Conversation files | Total | Median | p90 | Largest | No file |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Plain chats (41 live, 10 stopped) | 51 | 49 (42 Claude, 7 Codex) | 71.0 MB | 0.9 MB | 2.0 MB | 14.6 MB | 1 Claude, 1 Codex |
| Designs | 36 | 185 (all Claude) | 321.7 MB | 1.0 MB | 3.9 MB | 19.6 MB | 27 |

- Subagent files sit beside these and **are not read** by this reader: 28 files (24.4 MB) for chats,
  205 files (255 MB) for Designs.
- Text that `written` keeps (person prompts and commands, agent answers): 2,301 messages, 1.0 MB.
  It drops tool-call lines (1.6 MB), so tool input, including anything asked through a tool call, is
  not searched.

### `find` over the conversation files

Median milliseconds, **one worker / eight workers**. Each worker takes one item.

| Set | Word | Warm | Cold |
| --- | --- | --- | --- |
| Chats | `error` | 133 / 39 | 155 / 43 |
| Chats | `deadlock` | 144 / 42 | 158 / 41 |
| Chats | `semaphore` | 141 / 42 | 152 / 37 |
| Chats | no match | 132 / 43 | 152 / 37 |
| Designs | `error` | 433 / 109 | 420 / 102 |
| Designs | `deadlock` | 651 / 136 | 626 / 128 |
| Designs | `semaphore` | 638 / 140 | 628 / 139 |
| Designs | no match | 628 / 142 | 716 / 129 |
| Both | `error` | 576 / 160 | 582 / 137 |
| Both | `deadlock` | 795 / 156 | 770 / 177 |
| Both | `semaphore` | 739 / 245 | 802 / 156 |
| Both | no match | 802 / 155 | 805 / 190 |

- Items matched (of 87): `error` 26, `deadlock` 1, `semaphore` 0.
- Cold and warm are close: decoding the JSON costs far more than reading from this SSD.
- One job per file instead of per item (8 workers, warm) gave 128 to 141 ms on Designs and both.
- **One full search of both allocates 383 MB** (chats 84 MB, Designs 299 MB). A search on each
  keystroke would repeat this, and `find` takes no context, so it cannot be cancelled today.

### The fixed cost of each request

| Step | Median |
| --- | --- |
| Read every session meta (261) | 3 to 5 ms |
| Read every conversation record (2,026) | 31 to 35 ms |
| `indexFiles` (7,454 Claude and 1,046 Codex files) | 120 to 139 ms |
| For comparison: `RolloutsByID` alone | 4 to 5 ms |
| For comparison: `stat` of `transcript.ResolvedPathIn` for every record | 11 to 12 ms |

- So listing the Claude project folders is most of `indexFiles`.
- `ResolvedPathIn` (`transcript/transcript.go:90`) builds the path from the record's folder. How
  many of these records it finds was not measured here; an earlier run found 60 of 60
  (`research/restore-chat-03-search`).
- Adding it up, both sets, warm, 8 workers: about 170 ms of lookups + about 155 ms of `find` +
  20 to 30 ms of written text = **about 350 ms**. One worker: about 950 ms. That is over the
  ticket's 300 ms line.

## Ways to avoid a full read

All figures are for both sets (234 files) unless said otherwise. None of these removes the need to
know which files belong to which item; that lookup has to be cached or made cheaper in every case.

### Extracted text in memory, keyed by file size and time

| Measure | Chats | Both |
| --- | --- | --- |
| First build, 8 workers | 40 to 58 ms | 180 to 236 ms |
| Heap held | 0.4 MB | 1.2 MB |
| Extra heap for a lower-cased copy | 0.4 MB | 1.1 MB |
| Search, line by line, 1 worker | under 1 ms | 2 to 3 ms |
| Search of the lower-cased copy, 1 worker | under 0.2 ms | under 1 ms |
| `stat` of every file (is it still fresh?) | 0.1 ms | 0.2 to 0.6 ms |
| Re-read of the largest file after it grows | 21 ms (14.6 MB) | 32 ms (19.6 MB) |

- Adds: a map from path to size, time and messages, a lock, dropping of entries whose file or item
  is gone, and a first build after each restart. No new module. Results are the same as today's,
  because the same reader fills it.
- A file that grows is read again whole. Only the files that changed pay this.
- The lower-cased search gives a yes or no only. Returning the matching line needs the original.

### Raw byte check before parsing

A file is parsed only when its raw bytes hold the word. Median ms, one / eight workers, in-place
ASCII lower-casing (`bytes.ToLower` was slower in every case).

| Word | Both | Files parsed (of 234) |
| --- | --- | --- |
| `error` | 1,123 / 250 | 234 |
| `deadlock` | 878 / 196 | 62 |
| `semaphore` | 681 / 121 | 5 |
| no match | 474 / 90 | 0 |

- No result was lost for these four plain ASCII words.
- Adds: a few lines. It is a **quick fix**: the speed depends on the word, and typing starts with
  short, common fragments.
- It can miss matches: JSON escapes `"`, `\`, tabs and newlines
  ([RFC 8259, section 7](https://www.rfc-editor.org/rfc/rfc8259#section-7)), and ASCII folding does
  not fold other letters. Not measured. A compressed rollout has to be decoded first.

### SQLite FTS5 with the trigram tokenizer

One row per message, in a scratch database, not `spend.db`.

| Measure | Chats | Both |
| --- | --- | --- |
| Build from already extracted text | 55 to 61 ms | 200 to 214 ms |
| Database size | 2.2 MB | 5.7 MB |
| Query, files only or all matching rows | about 0.1 ms | 0.1 to 0.2 ms |
| Replace the rows of the largest file | 1.1 to 1.3 ms | 1.1 to 1.9 ms |

- The first build also needs the extraction above (about 0.2 s).
- Words under 3 characters match nothing in a full-text query; a trigram table can serve them with
  `LIKE`, without the index's gain ([FTS5 docs](https://sqlite.org/fts5.html#the_trigram_tokenizer)).
  Matching is case-insensitive by default. The short-word path was not measured.
- Adds: a schema and its version, a second copy of chat text on disk, and a job that notices changed,
  new and removed files and items. No new module (`modernc.org/sqlite` is already used).
  `spend.db` is described as a rebuildable cache of spend
  (`docs/adr/0056-spend-records-live-in-sqlite.md`).

### What differs between them

- At this size, memory and SQLite are both far below what a person notices. Memory holds little and
  needs no schema; it is rebuilt after each restart. SQLite survives a restart but has more parts
  that can go out of step.
- With cached text, the **written** text (15.2 MB, 19 to 31 ms per search) becomes the largest part.
- Open conversations grow with use. Claude's clean-up limits how far, if it is the cause of the
  missing files above.

## Probe commands

Everything is read-only on the real data. The program writes only under `$WORK` (copies of the
conversation files and two scratch databases) and deletes them when it ends.

```sh
CHECKOUT=<a gx worktree at 2b948553d>
WORK=<an empty scratch folder>
# save the program below as $CHECKOUT/server/sessions/closedchats/zz_probe_test.go, then:
cd "$CHECKOUT" && go test -c -o "$WORK/probe.test" ./server/sessions/closedchats
WORK="$WORK" "$WORK/probe.test" -test.run '^TestZZProbe$' -test.v -test.timeout 9m
rm "$CHECKOUT/server/sessions/closedchats/zz_probe_test.go" "$WORK/probe.test"
```

The count of other `.md` files by subfolder:

```sh
STORE=<the ticket store, from `gx config show`>
fd -e md -E issues -E ticket.md . "$STORE" --format '{//}' |
  awk -F/ -v skip="$(printf '%s' "$STORE" | awk -F/ '{print NF}')" \
    '{d=(NF>skip+2 ? $(skip+3) : "(epic top level)"); c[d]++} END {for (k in c) print c[k], k}'
```

It counts by the folder below the epic. It was run and gave: 529 `drafts`, 26 `claim-check`, 7
`launch`, 14 at the epic's top level.

The program:

```go
// Throwaway, read-only measurement. It prints counts, sizes, times and memory only.
package closedchats

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
	_ "modernc.org/sqlite"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/sessmeta"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/transcript"
)

// A common word, two rarer ones and one with no match; all lower case.
var words = []string{"error", "deadlock", "semaphore", "zzqxnotthere"}

func must(err error) {
	if err != nil {
		// Error text can hold a path, so only its type is printed.
		_, _, line, _ := runtime.Caller(1)
		panic(fmt.Sprintf("line %d: error of type %T", line, err))
	}
}

func mb(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/1e6) }

func ms(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000) }

func med(n int, f func()) string {
	var t []time.Duration
	for range n {
		start := time.Now()
		f()
		t = append(t, time.Since(start))
	}
	slices.Sort(t)
	return fmt.Sprintf("median %s (min %s, max %s, n=%d)", ms(t[len(t)/2]), ms(t[0]), ms(t[n-1]), n)
}

type conv struct {
	harness, id, path string
	size              int64
}

// item is one searched thing: a chat or a Design with its conversations.
type item struct {
	held []conversations.Record
}

func parallel(n, workers int, f func(i int)) {
	ch := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range ch {
				f(i)
			}
		})
	}
	for i := range n {
		ch <- i
	}
	close(ch)
	wg.Wait()
}

// filesOf lists the distinct conversation files of items.
func filesOf(index fileIndex, items []item) (out []conv, missing map[string]int, missingAge []float64) {
	seen := map[string]bool{}
	missing = map[string]int{}
	for _, it := range items {
		for _, r := range it.held {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			p := index.path(r.Harness, r.ID)
			if p == "" {
				missing[r.Harness]++
				at := r.LastUsedAt
				if at.IsZero() {
					at = r.RecordedAt
				}
				if !at.IsZero() {
					missingAge = append(missingAge, time.Since(at).Hours()/24)
				}
				continue
			}
			st, err := os.Stat(p)
			must(err)
			out = append(out, conv{r.Harness, r.ID, p, st.Size()})
		}
	}
	return out, missing, missingAge
}

func describe(name string, items []item, files []conv, missing map[string]int, age []float64) {
	var sizes []int64
	var total int64
	byHarness := map[string]int{}
	zst := 0
	var subFiles int
	var subBytes int64
	for _, f := range files {
		sizes = append(sizes, f.size)
		total += f.size
		byHarness[f.harness]++
		if strings.HasSuffix(f.path, ".zst") {
			zst++
		}
		if f.harness != string(harness.Codex) {
			_ = filepath.WalkDir(strings.TrimSuffix(f.path, ".jsonl"), func(p string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.HasSuffix(p, ".jsonl") {
					if st, err := d.Info(); err == nil {
						subFiles++
						subBytes += st.Size()
					}
				}
				return nil
			})
		}
	}
	slices.Sort(sizes)
	slices.Sort(age)
	fmt.Printf("\n== %s: items=%d files=%d %v zst=%d missing=%v\n", name, len(items), len(files), byHarness, zst, missing)
	if len(sizes) > 0 {
		fmt.Printf("   total=%s median=%s p90=%s largest=%s; subagent files beside them (not read): %d, %s\n",
			mb(total), mb(sizes[len(sizes)/2]), mb(sizes[len(sizes)*9/10]), mb(sizes[len(sizes)-1]), subFiles, mb(subBytes))
	}
	if len(age) > 0 {
		fmt.Printf("   missing files, days since last use: min %.0f median %.0f max %.0f\n", age[0], age[len(age)/2], age[len(age)-1])
	}
}

func search(index fileIndex, items []item, q string, workers int) (hits int) {
	var n atomic.Int64
	log := slog.New(slog.DiscardHandler)
	parallel(len(items), workers, func(i int) {
		// A title of "" never matches, so only the files decide.
		if _, ok := index.find(q, "", items[i].held, log); ok {
			n.Add(1)
		}
	})
	return int(n.Load())
}

// evict drops a probe-owned copy from the page cache. Never call it on an original.
func evict(path string) {
	f, err := os.Open(path)
	must(err)
	defer f.Close()
	st, err := f.Stat()
	must(err)
	if st.Size() == 0 {
		return
	}
	b, err := unix.Mmap(int(f.Fd()), 0, int(st.Size()), unix.PROT_READ, unix.MAP_SHARED)
	must(err)
	must(unix.Msync(b, unix.MS_INVALIDATE|unix.MS_SYNC))
	must(unix.Munmap(b))
}

// resident is the share of path's pages in memory.
func resident(path string) (in, all int) {
	f, err := os.Open(path)
	must(err)
	defer f.Close()
	st, err := f.Stat()
	must(err)
	if st.Size() == 0 {
		return 0, 0
	}
	b, err := unix.Mmap(int(f.Fd()), 0, int(st.Size()), unix.PROT_READ, unix.MAP_SHARED)
	must(err)
	defer func() { must(unix.Munmap(b)) }()
	vec := make([]byte, (len(b)+os.Getpagesize()-1)/os.Getpagesize())
	_, _, errno := syscall.Syscall(syscall.SYS_MINCORE, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&vec[0])))
	if errno != 0 {
		must(errno)
	}
	for _, v := range vec {
		if v&1 != 0 {
			in++
		}
	}
	return in, len(vec)
}

func residency(files []conv) string {
	in, all := 0, 0
	for _, f := range files {
		i, a := resident(f.path)
		in, all = in+i, all+a
	}
	return fmt.Sprintf("%.0f%% of pages resident", 100*float64(in)/float64(max(all, 1)))
}

// copyUncached copies the files into dir without filling the page cache, and
// returns an index of the copies.
func copyUncached(files []conv, dir string) (fileIndex, []conv) {
	index := fileIndex{claude: map[string]string{}, codex: map[string]string{}}
	var out []conv
	for _, f := range files {
		ext := ".jsonl"
		if strings.HasSuffix(f.path, ".zst") {
			ext = ".jsonl.zst"
		}
		dst := filepath.Join(dir, f.id+ext)
		src, err := os.Open(f.path)
		must(err)
		w, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		must(err)
		_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, w.Fd(), 48 /* F_NOCACHE */, 1)
		if errno != 0 {
			must(errno)
		}
		_, err = io.Copy(w, src)
		must(err)
		must(w.Sync())
		must(w.Close())
		must(src.Close())
		if agentrunner.Kind(f.harness) == harness.Codex {
			index.codex[f.id] = dst
		} else {
			index.claude[f.id] = dst
		}
		c := f
		c.path = dst
		out = append(out, c)
	}
	return index, out
}

type doc struct {
	size  int64
	mtime time.Time
	msgs  []string
}

func extract(f conv) doc {
	st, err := os.Stat(f.path)
	must(err)
	messages, err := readMessages(agentrunner.Kind(f.harness), f.path)
	must(err)
	d := doc{size: st.Size(), mtime: st.ModTime()}
	for _, m := range messages {
		if written(m) {
			// Clone, so a sub-string cannot pin a whole decoded line.
			d.msgs = append(d.msgs, strings.Clone(m.Text))
		}
	}
	return d
}

func heap() uint64 {
	runtime.GC()
	runtime.GC()
	var s runtime.MemStats
	runtime.ReadMemStats(&s)
	return s.HeapAlloc
}

// lineScan matches as find does: line by line, lower-casing each line.
func lineScan(msgs []string, q string) bool {
	for _, m := range msgs {
		for line := range strings.Lines(m) {
			if strings.Contains(strings.ToLower(line), q) {
				return true
			}
		}
	}
	return false
}

func memoryOption(name string, files []conv) {
	base := heap()
	docs := make([]doc, len(files))
	start := time.Now()
	parallel(len(files), 8, func(i int) { docs[i] = extract(files[i]) })
	build := time.Since(start)
	held := heap() - base
	var text int64
	msgs := 0
	for _, d := range docs {
		msgs += len(d.msgs)
		for _, m := range d.msgs {
			text += int64(len(m))
		}
	}
	fmt.Printf("\n== memory option, %s: build (8 workers) %s; messages=%d text=%s; heap held +%s\n", name, ms(build), msgs, mb(text), mb(int64(held)))
	for _, w := range words {
		for _, workers := range []int{1, 8} {
			var hits atomic.Int64
			t := med(9, func() {
				hits.Store(0)
				parallel(len(docs), workers, func(i int) {
					if lineScan(docs[i].msgs, w) {
						hits.Add(1)
					}
				})
			})
			fmt.Printf("   line-by-line %q workers=%d: %s, files matched=%d\n", w, workers, t, hits.Load())
		}
	}
	base = heap()
	low := make([]string, len(docs))
	for i, d := range docs {
		low[i] = strings.ToLower(strings.Join(d.msgs, "\n"))
	}
	fmt.Printf("   extra heap for a lower-cased copy +%s\n", mb(int64(heap()-base)))
	for _, w := range words {
		for _, workers := range []int{1, 8} {
			t := med(9, func() {
				parallel(len(low), workers, func(i int) { _ = strings.Contains(low[i], w) })
			})
			fmt.Printf("   lower-cased copy %q workers=%d: %s\n", w, workers, t)
		}
	}
	fmt.Printf("   stat of all %d files (freshness check): %s\n", len(files), med(9, func() {
		for _, f := range files {
			_, err := os.Stat(f.path)
			must(err)
		}
	}))
	largest := slices.MaxFunc(files, func(a, b conv) int { return int(a.size - b.size) })
	fmt.Printf("   re-read of the largest file (%s) after it grows: %s\n", mb(largest.size), med(9, func() { extract(largest) }))
	runtime.KeepAlive(docs)
	runtime.KeepAlive(low)
}

func rawBytes(f conv) []byte {
	if strings.HasSuffix(f.path, ".zst") {
		return nil
	}
	b, err := os.ReadFile(f.path)
	must(err)
	return b
}

// foldASCII lower-cases ASCII letters in place.
func foldASCII(b []byte) {
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 32
		}
	}
}

func rawCheckOption(name string, files []conv) {
	fmt.Printf("\n== raw byte check before parsing, %s\n", name)
	for _, w := range words {
		truth := make([]bool, len(files))
		parallel(len(files), 8, func(i int) { truth[i] = lineScan(extract(files[i]).msgs, w) })
		for _, mode := range []string{"bytes.ToLower", "in-place ASCII fold"} {
			for _, workers := range []int{1, 8} {
				var parsed, hits, missed atomic.Int64
				t := med(5, func() {
					parsed.Store(0)
					hits.Store(0)
					missed.Store(0)
					parallel(len(files), workers, func(i int) {
						raw := rawBytes(files[i])
						if raw != nil {
							if mode == "bytes.ToLower" {
								raw = bytes.ToLower(raw)
							} else {
								foldASCII(raw)
							}
							if !bytes.Contains(raw, []byte(w)) {
								if truth[i] {
									missed.Add(1)
								}
								return
							}
						}
						parsed.Add(1)
						// The same per-file work find does after the check.
						m, err := readMessages(agentrunner.Kind(files[i].harness), files[i].path)
						must(err)
						for _, msg := range m {
							if !written(msg) {
								continue
							}
							for line := range strings.Lines(msg.Text) {
								if strings.Contains(strings.ToLower(line), w) {
									hits.Add(1)
									return
								}
							}
						}
					})
				})
				fmt.Printf("   %q %s workers=%d: %s; parsed %d of %d, matched %d, missed %d\n", w, mode, workers, t, parsed.Load(), len(files), hits.Load(), missed.Load())
			}
		}
	}
}

func ftsOption(name string, files []conv, work string) {
	docs := make([]doc, len(files))
	parallel(len(files), 8, func(i int) { docs[i] = extract(files[i]) })
	path := filepath.Join(work, "fts-"+strings.ReplaceAll(name, " ", "-")+".db")
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	must(err)
	defer db.Close()
	_, err = db.Exec(`CREATE VIRTUAL TABLE t USING fts5(file UNINDEXED, body, tokenize='trigram')`)
	must(err)
	first, last := make([]int64, len(docs)), make([]int64, len(docs))
	insert := func(i int) {
		tx, err := db.Begin()
		must(err)
		for j, m := range docs[i].msgs {
			res, err := tx.Exec(`INSERT INTO t(file, body) VALUES (?, ?)`, i, m)
			must(err)
			id, err := res.LastInsertId()
			must(err)
			if j == 0 {
				first[i] = id
			}
			last[i] = id
		}
		must(tx.Commit())
	}
	start := time.Now()
	for i := range docs {
		insert(i)
	}
	build := time.Since(start)
	_, err = db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	must(err)
	st, err := os.Stat(path)
	must(err)
	fmt.Printf("\n== SQLite FTS5 trigram, %s: build from extracted text %s; database %s\n", name, ms(build), mb(st.Size()))
	for _, w := range words {
		var files, rows int
		grouped := med(9, func() {
			r, err := db.Query(`SELECT file, min(rowid) FROM t WHERE body MATCH ? GROUP BY file`, `"`+w+`"`)
			must(err)
			files = 0
			for r.Next() {
				files++
			}
			must(r.Err())
			r.Close()
		})
		all := med(9, func() {
			r, err := db.Query(`SELECT file, body FROM t WHERE body MATCH ?`, `"`+w+`"`)
			must(err)
			rows = 0
			for r.Next() {
				var f int
				var body string
				must(r.Scan(&f, &body))
				rows++
			}
			must(r.Err())
			r.Close()
		})
		fmt.Printf("   %q: files only %s (files=%d); with every matching message's text %s (rows=%d)\n", w, grouped, files, all, rows)
	}
	big := 0
	for i := range files {
		if files[i].size > files[big].size {
			big = i
		}
	}
	fmt.Printf("   replace the rows of the largest file (%d rows): %s\n", len(docs[big].msgs), med(5, func() {
		_, err := db.Exec(`DELETE FROM t WHERE rowid BETWEEN ? AND ?`, first[big], last[big])
		must(err)
		insert(big)
	}))
}

type written_ struct {
	title, body string
}

func writtenSearch(texts []written_, q string) (hits int) {
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t.title), q) {
			hits++
			continue
		}
		if lineScan([]string{t.body}, q) {
			hits++
		}
	}
	return hits
}

func describeWritten(name string, texts []written_) int64 {
	var total int64
	for _, t := range texts {
		total += int64(len(t.title) + len(t.body))
	}
	fmt.Printf("   %-28s count=%d text=%s\n", name, len(texts), mb(total))
	return total
}

func TestZZProbe(t *testing.T) {
	home := os.Getenv("HOME")
	work := os.Getenv("WORK")
	data := filepath.Join(home, ".local/share/gx")
	state := filepath.Join(home, ".local/state/gx")
	store := filepath.Join(data, "tickets")
	projects, err := harness.ClaudeProjectsDirIn(nil)
	must(err)
	codexHome := os.Getenv("CODEX_HOME")
	if codexHome == "" {
		codexHome = filepath.Join(home, ".codex")
	}
	log := slog.New(slog.DiscardHandler)

	// Sessions, as sessions.ReadMeta reads them.
	var metas []sessmeta.Meta
	readMetas := func() {
		metas = metas[:0]
		entries, err := os.ReadDir(filepath.Join(data, "sessions"))
		must(err)
		for _, e := range entries {
			b, err := os.ReadFile(filepath.Join(data, "sessions", e.Name(), "meta.json"))
			if err != nil {
				continue
			}
			var m sessmeta.Meta
			if json.Unmarshal(b, &m) == nil {
				metas = append(metas, m)
			}
		}
	}
	readMetas()
	var records []conversations.Record
	readRecs := func() {
		records, _ = conversations.ListReadable(filepath.Join(data, "conversations"))
	}
	readRecs()
	var index fileIndex
	fmt.Printf("== per-request lookups: sessions=%d records=%d\n", len(metas), len(records))
	fmt.Printf("   read every session meta: %s\n", med(5, readMetas))
	fmt.Printf("   read every conversation record: %s\n", med(5, readRecs))
	fmt.Printf("   indexFiles (lists Claude projects and Codex trees): %s\n", med(5, func() { index = indexFiles(projects, codexHome, log) }))
	fmt.Printf("   files indexed: claude=%d codex=%d\n", len(index.claude), len(index.codex))
	fmt.Printf("   RolloutsByID alone: %s\n", med(5, func() { _, _ = codexsession.RolloutsByID(codexHome) }))
	fmt.Printf("   stat of ResolvedPathIn for every record: %s\n", med(5, func() {
		for _, r := range records {
			_, _ = os.Stat(transcript.ResolvedPathIn(home, r.Dir, r.ID))
		}
	}))

	// Open chats: the placements the server itself sends.
	out, err := exec.Command("gx", "server", "snapshot", "--json").Output()
	must(err)
	var snap struct {
		Sessions   []struct{ ID string } `json:"sessions"`
		Placements []struct {
			Session, Kind string
		} `json:"placements"`
	}
	must(json.Unmarshal(out, &snap))
	placedChats := map[string]bool{}
	for _, p := range snap.Placements {
		if p.Kind == "chat" {
			placedChats[p.Session] = true
		}
	}
	chats := group(metas, records)
	var chatItems, chatLatest []item
	plain, exited, noConv := 0, 0, 0
	harnesses := map[string]int{}
	for _, m := range metas {
		if !placedChats[m.ID] {
			continue
		}
		harnesses[m.Harness]++
		if m.IsPlainChat() {
			plain++
		}
		if !live(m) {
			exited++
		}
		held := chats[identity(m)].held
		if len(held) == 0 {
			noConv++
		}
		chatItems = append(chatItems, item{held})
		var latest []conversations.Record
		if m.ConversationID != "" {
			latest = []conversations.Record{{ID: m.ConversationID, Harness: m.Harness}}
		}
		chatLatest = append(chatLatest, item{latest})
	}
	fmt.Printf("\n== snapshot: sessions=%d placed chats=%d; of them in metas=%d plain=%d exited=%d with no conversation=%d harness=%v\n",
		len(snap.Sessions), len(placedChats), len(chatItems), plain, exited, noConv, harnesses)
	f, miss, age := filesOf(index, chatLatest)
	describe("open chats, newest conversation only", chatLatest, f, miss, age)
	chatFiles, miss, age := filesOf(index, chatItems)
	describe("open chats, every held conversation", chatItems, chatFiles, miss, age)

	// Tickets, as the index loads them.
	dirs, err := tickets.ProjectDirs(store)
	must(err)
	loaded := map[string][]tickets.Epic{}
	start := time.Now()
	for _, d := range dirs {
		es, err := tickets.Load(d)
		must(err)
		loaded[d] = es
	}
	firstLoad := time.Since(start)
	mapAddr := map[string]bool{}
	ticketsOnMap := 0
	texts := map[string][]written_{}
	var specBytes, otherMD int64
	specs, others := 0, 0
	statuses := map[string]map[string]int{}
	for d, es := range loaded {
		project := tickets.ProjectName(d)
		for _, e := range es {
			kind, tkind := "epic (loop)", "ticket"
			switch {
			case e.Name == tickets.OneOffsEpic:
				kind, tkind = "", "one-off (open)"
			case e.Name == tickets.ArchivedOneOffsEpic:
				kind, tkind = "", "one-off (archived)"
			case e.Name == tickets.FollowUpsEpic:
				kind, tkind = "", "follow-up (open epic)"
			case e.Name == tickets.ArchivedFollowUpsEpic:
				kind, tkind = "", "follow-up (archived)"
			case e.IsMap:
				kind, tkind = "Design (map)", "map ticket"
				mapAddr[project+":"+e.Name] = true
				ticketsOnMap += len(e.Tickets)
			case e.IsBacklog:
				kind, tkind = "backlog", "backlog ticket"
			case e.IsInitiative:
				kind, tkind = "Initiative", "initiative ticket"
			}
			if kind != "" {
				texts[kind] = append(texts[kind], written_{e.Name, e.Body})
				_ = filepath.WalkDir(e.Path, func(p string, de fs.DirEntry, err error) error {
					if err != nil || de.IsDir() || !strings.HasSuffix(p, ".md") {
						return nil
					}
					rel, _ := filepath.Rel(e.Path, p)
					if rel == "ticket.md" || filepath.Dir(rel) == "issues" {
						return nil
					}
					st, err := de.Info()
					if err != nil {
						return nil
					}
					if rel == "spec.md" {
						specs++
						specBytes += st.Size()
					} else {
						others++
						otherMD += st.Size()
					}
					return nil
				})
			}
			for _, tk := range e.Tickets {
				texts[tkind] = append(texts[tkind], written_{tk.Title, tk.Body})
				if statuses[tkind] == nil {
					statuses[tkind] = map[string]int{}
				}
				statuses[tkind][tk.Status]++
			}
		}
	}
	fmt.Printf("\n== written text in the ticket store: projects=%d, first load of this process %s, again (stat cache) %s\n",
		len(dirs), ms(firstLoad), med(5, func() {
			for _, d := range dirs {
				_, err := tickets.Load(d)
				must(err)
			}
		}))
	var open []written_
	var openBytes int64
	for _, k := range []string{"Design (map)", "map ticket", "epic (loop)", "ticket", "backlog", "backlog ticket", "Initiative", "initiative ticket", "follow-up (open epic)", "one-off (open)", "follow-up (archived)", "one-off (archived)"} {
		n := describeWritten(k, texts[k])
		if !strings.Contains(k, "(archived)") {
			open = append(open, texts[k]...)
			openBytes += n
		}
	}
	fmt.Printf("   ticket statuses: %v\n", statuses)
	fmt.Printf("   open written text: %d entries, %s; also spec.md: %d files %s; other .md in epic folders: %d files %s\n",
		len(open), mb(openBytes), specs, mb(specBytes), others, mb(otherMD))
	for _, w := range words {
		hits := 0
		fmt.Printf("   search of in-memory written text %q, 1 worker: %s, matched %d\n", w, med(9, func() { hits = writtenSearch(open, w) }), hits)
	}

	// Drafts, read as their Store.Get reads them (New would prune files).
	for _, kind := range []string{"chat-drafts", "design-drafts"} {
		var texts []written_
		read := func() {
			texts = texts[:0]
			entries, err := os.ReadDir(filepath.Join(state, kind))
			if err != nil {
				return
			}
			for _, e := range entries {
				b, err := os.ReadFile(filepath.Join(state, kind, e.Name(), "draft.json"))
				if err != nil {
					continue
				}
				if kind == "chat-drafts" {
					var d ops.ChatDraft
					must(json.Unmarshal(b, &d))
					texts = append(texts, written_{d.Name, d.Brief})
				} else {
					var d ops.DesignDraft
					must(json.Unmarshal(b, &d))
					texts = append(texts, written_{d.Slug, d.Idea})
				}
			}
		}
		timing := med(5, read)
		describeWritten(kind, texts)
		fmt.Printf("      read all: %s\n", timing)
	}

	// Designs.
	var designItems []item
	byDesign := map[string]map[string]conversations.Record{}
	for a := range mapAddr {
		byDesign[a] = map[string]conversations.Record{}
	}
	for _, r := range records {
		if m := byDesign[oneoff.EpicAddress(r.Ticket)]; m != nil {
			m[r.ID] = r
		}
	}
	fromTicket := 0
	for _, m := range byDesign {
		fromTicket += len(m)
	}
	sessions, live_, exited_, archivedOrGone := 0, 0, 0, 0
	type key struct {
		harness, state string
	}
	noID, noFile, has := map[key]int{}, map[key]int{}, map[key]int{}
	latest := map[string][]conversations.Record{}
	viaChain := 0
	for _, m := range metas {
		if !m.IsDesign() {
			continue
		}
		sessions++
		st := "live"
		if !live(m) {
			st = "exited"
			exited_++
		} else {
			live_++
		}
		k := key{m.Harness, st}
		switch {
		case m.ConversationID == "":
			noID[k]++
		case index.path(m.Harness, m.ConversationID) == "":
			noFile[k]++
		default:
			has[k]++
		}
		addr := oneoff.EpicAddress(m.Ticket)
		set := byDesign[addr]
		if set == nil {
			archivedOrGone++
			continue
		}
		if m.ConversationID != "" {
			latest[addr] = append(latest[addr], conversations.Record{ID: m.ConversationID, Harness: m.Harness})
			if _, ok := set[m.ConversationID]; !ok {
				set[m.ConversationID] = conversations.Record{ID: m.ConversationID, Harness: m.Harness, LastUsedAt: m.StatusChangedAt}
			}
		}
		for _, r := range chats[identity(m)].held {
			if _, ok := set[r.ID]; !ok {
				set[r.ID] = r
				viaChain++
			}
		}
	}
	var designLatest []item
	perDesign := []int{}
	noConvDesign := 0
	for a, set := range byDesign {
		var held []conversations.Record
		for _, r := range set {
			held = append(held, r)
		}
		slices.SortFunc(held, func(a, b conversations.Record) int { return a.LastUsedAt.Compare(b.LastUsedAt) })
		designItems = append(designItems, item{held})
		designLatest = append(designLatest, item{latest[a]})
		perDesign = append(perDesign, len(held))
		if len(held) == 0 {
			noConvDesign++
		}
	}
	slices.Sort(perDesign)
	fmt.Printf("\n== Design sessions=%d live=%d exited=%d, of a Design that is archived or gone=%d\n", sessions, live_, exited_, archivedOrGone)
	fmt.Printf("   no conversation id %v\n   id but no file %v\n   has file %v\n", noID, noFile, has)
	fmt.Printf("   open Designs=%d (map tickets=%d), with no conversation=%d; records linked by ticket=%d, extra via chat chain=%d; conversations per Design median %d p90 %d max %d\n",
		len(designItems), ticketsOnMap, noConvDesign, fromTicket, viaChain, perDesign[len(perDesign)/2], perDesign[len(perDesign)*9/10], perDesign[len(perDesign)-1])
	// Sessions of open Designs only, and why some Designs have no conversation.
	openState := map[string]int{}
	for _, m := range metas {
		if !m.IsDesign() || byDesign[oneoff.EpicAddress(m.Ticket)] == nil {
			continue
		}
		s := m.Harness + " exited"
		if live(m) {
			s = m.Harness + " live"
		}
		switch {
		case m.ConversationID == "":
			s += " no id"
		case index.path(m.Harness, m.ConversationID) == "":
			s += " no file"
		default:
			s += " has file"
		}
		openState[s]++
	}
	fmt.Printf("   sessions of open Designs: %v\n", openState)
	empty := map[string]int{}
	mdKinds := map[string]int{}
	for d, es := range loaded {
		for _, e := range es {
			if e.IsMap && len(byDesign[tickets.ProjectName(d)+":"+e.Name]) == 0 {
				switch {
				case e.DesignStartedAt.IsZero():
					empty["no design_started_at"]++
				case time.Since(e.DesignStartedAt) > 30*24*time.Hour:
					empty["started over 30 days ago"]++
				default:
					empty["started within 30 days"]++
				}
			}
			if !e.IsMap && !e.IsPlanEpic() && e.Name != tickets.OneOffsEpic && e.Name != tickets.FollowUpsEpic && !strings.HasSuffix(e.Name, "-archived") {
				_ = filepath.WalkDir(e.Path, func(p string, de fs.DirEntry, err error) error {
					if err == nil && !de.IsDir() && strings.HasSuffix(p, ".md") {
						rel, _ := filepath.Rel(e.Path, p)
						if rel != "ticket.md" && filepath.Dir(rel) != "issues" {
							first, _, nested := strings.Cut(rel, string(filepath.Separator))
							if !nested {
								first = "(top level)"
							}
							mdKinds[first]++
						}
					}
					return nil
				})
			}
		}
	}
	fmt.Printf("   open Designs with no recorded conversation: %v\n", empty)
	fmt.Printf("   other .md files of loop epics by folder: %v\n", mdKinds)

	f, miss, age = filesOf(index, designLatest)
	describe("open Designs, sessions' newest conversation only", designLatest, f, miss, age)
	designFiles, miss, age := filesOf(index, designItems)
	describe("open Designs, every recorded conversation", designItems, designFiles, miss, age)

	allItems := slices.Concat(chatItems, designItems)
	allFiles := slices.Concat(chatFiles, designFiles)

	// Kinds of message text the written() filter keeps and drops.
	var mu sync.Mutex
	kinds := map[string]int64{}
	parallel(len(allFiles), 8, func(i int) {
		res, err := readMessages(agentrunner.Kind(allFiles[i].harness), allFiles[i].path)
		must(err)
		mu.Lock()
		defer mu.Unlock()
		for _, m := range res {
			n := int64(len(m.Text))
			for _, c := range m.Calls {
				n += int64(len(c))
			}
			kinds[m.Role+"/"+m.Kind] += n
		}
	})
	fmt.Printf("\n== bytes of message text by role/kind, chats+Designs: %v\n", kinds)

	// Full search on the originals (warm).
	fmt.Printf("\n== originals before warm runs: %s\n", residency(allFiles))
	pops := []struct {
		name  string
		items []item
		files []conv
	}{{"open chats", chatItems, chatFiles}, {"open Designs", designItems, designFiles}, {"both", allItems, allFiles}}
	for _, p := range pops {
		search(index, p.items, words[2], 8)
		for _, w := range words {
			for _, workers := range []int{1, 8} {
				hits := 0
				timing := med(7, func() { hits = search(index, p.items, w, workers) })
				fmt.Printf("   warm find %s %q workers=%d: %s, items matched=%d\n", p.name, w, workers, timing, hits)
			}
		}
		perFile := make([]item, len(p.files))
		for i, f := range p.files {
			perFile[i] = item{[]conversations.Record{{ID: f.id, Harness: f.harness}}}
		}
		fmt.Printf("   warm find %s %q workers=8, one job per file: %s\n", p.name, words[2], med(7, func() { search(index, perFile, words[2], 8) }))
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		search(index, p.items, words[2], 8)
		runtime.ReadMemStats(&after)
		fmt.Printf("   one full %s search allocates %s\n", p.name, mb(int64(after.TotalAlloc-before.TotalAlloc)))
	}
	fmt.Printf("== originals after warm runs: %s\n", residency(allFiles))

	// Cold, on copies only.
	copyDir, err := os.MkdirTemp(work, "copy-")
	must(err)
	defer os.RemoveAll(copyDir)
	copyIndex, copies := copyUncached(allFiles, copyDir)
	ids := map[string]bool{}
	for _, f := range chatFiles {
		ids[f.id] = true
	}
	for _, p := range pops {
		var part []conv
		for _, c := range copies {
			if p.name == "both" || ids[c.id] == (p.name == "open chats") {
				part = append(part, c)
			}
		}
		for _, w := range words {
			for _, workers := range []int{1, 8} {
				var t []time.Duration
				res := ""
				for range 3 {
					for _, c := range part {
						evict(c.path)
					}
					res = residency(part)
					start := time.Now()
					search(copyIndex, p.items, w, workers)
					t = append(t, time.Since(start))
				}
				slices.Sort(t)
				fmt.Printf("   cold find %s %q workers=%d: median %s (min %s, max %s, n=3); before the last run %s\n", p.name, w, workers, ms(t[1]), ms(t[0]), ms(t[2]), res)
			}
		}
	}

	memoryOption("open chats", chatFiles)
	memoryOption("both", allFiles)
	rawCheckOption("open chats", chatFiles)
	rawCheckOption("both", allFiles)
	ftsOption("open chats", chatFiles, copyDir)
	ftsOption("both", allFiles, copyDir)

	var usage syscall.Rusage
	must(syscall.Getrusage(syscall.RUSAGE_SELF, &usage))
	fmt.Printf("\npeak resident memory of the whole probe: %s\n", mb(usage.Maxrss))
}
```

The listing differs from the run in one way: lines that did nothing (an unused map of records and a
blank reference to the `chatreader` package, with its import) are left out. The listing compiles; it
was not run again after that.
