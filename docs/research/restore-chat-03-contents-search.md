# Cost of a contents search over closed chats

Research for gx:restore-chat/03. Measured 2026-12-26 on one computer, read-only.

## Answer

- Searching the files directly is **fast enough**.
- A raw `rg` hit is **not accurate**: 92% to 99.7% of matching lines are not in message text.
- **Do not reuse `GrepTranscripts`** for this. It silently drops results after a long line.
- What works: resolve each file by the record's folder, then read it with `chatreader` (the web
  transcript's reader) and match the message text. It is exact by definition and reads Claude, Codex
  and `.jsonl.zst`.
- For 37 closed Claude chats (54 MB) that decode took 148 ms with one worker, warm.

## Method and limits

- Machine: Apple M6, 12 cores, 24 GB, macOS. ripgrep 16.0.0. gx at `a6a599452`.
- The computer was busy: load average about 28. Times are on the high side and noisy.
- Cold times are **unknown**. The disk cache was not purged. "First" is the first run of a series,
  not a cold run.
- "Message text" is `ChatMessage.Text` from `chatreader.Read` (`chatreader/chatreader.go:26`):
  prompts, commands and agent answers. Tool-call summary lines are counted apart.
- Matching is a case-insensitive substring. Words: `error`, `test`, `config`, `banana`,
  `zzqxnotthere`.
- Populations:
  - **closed plain**: records with `kind: session` whose conversation id no session state dir holds
    (removed), or whose session is `exited` (stopped).
  - **all plain**: every `kind: session` record.
  - **all gx records**: every conversation record, tickets and Designs too. A stand-in for growth.
- A removed-looking id can also be an earlier conversation of a live session (for example after
  `/clear`). The record holds no session id, so the two cannot be told apart.
- The data is live, so counts move by one or two between runs.

## Files and sizes

Source: probe modes `time` and `accuracy`.

| Population | Records | Files found | Missing | Total | Median | p90 | Largest |
| --- | --- | --- | --- | --- | --- | --- | --- |
| closed plain (35 removed, 2 stopped) | 37 | 36 | 1 Codex | 53.6 MB | 0.8 MB | 2.1 MB | 20.0 MB |
| all plain | 61 | 60 | 1 Codex | 103.7 MB | 0.8 MB | 3.1 MB | 20.0 MB |
| all gx records | 1823 | 841 | 975 Claude, 7 Codex | 1254 MB | 0.9 MB | 2.3 MB | 34.3 MB |

- Closed plain by harness: 36 Claude records, 1 Codex record. The Codex file is the missing one.
  The accuracy run, a little later, had 38 records and 37 Claude files (54.5 MB).
- The oldest plain record was 7 days old. So these numbers do not show a steady state.
- Why files are missing from older records is **not confirmed**. Claude Code deletes transcripts
  after 30 days by default ([sessions docs](https://code.claude.com/docs/en/sessions)).
- Claude subagent files sit beside the main file and are not in the lists: 28 files (50 MB) for
  closed plain, 1015 files (1345 MB) for all gx records.
- Estimate, not measured: about 9 new plain chats a day and 30 days of retention give about 270
  chats and 450 MB.
- All of `~/.claude/projects`: 16,137 files, 10.3 GB; 10,102 are `.jsonl` (9.65 GB); largest
  `.jsonl` 34.3 MB.

### Finding the files

Source: probe mode `lookup`, 60 plain Claude records, 5,596 project folders, two runs.

| Way | Time | Found |
| --- | --- | --- |
| `transcript.FindByID` per record (`transcript/transcript.go:130`) | 8.7 s and 11.3 s | 60 of 60 |
| stat of `ResolvedPathIn(home, record.Dir, id)` | under 1 ms | 60 of 60 |
| one glob of every `*/*.jsonl` | 144 ms and 193 ms | 6,909 files |

- `FindByID` costs about 150 to 190 ms **per chat**, because the glob lists every project folder.
- `ResolvedPathIn` should be tried first. `transcript.Locator` already does this, with the glob as
  the fallback.
- Codex lookup walks the Codex home (`codexsession/chat.go:55`): 9 to 25 ms for 2 records over
  1,030 rollouts. It grows with records times rollouts.

## Search times

Source: probe modes `time` and `full`. Warm numbers are the median of the later runs.

| Population (Claude files) | `rg --json -i` first / later | `rg -l -i -F` first / later |
| --- | --- | --- |
| closed plain, 36 files, `error` | 198 / 95 ms | 19 / 23 ms |
| closed plain, `test` | 59 / 85 ms | 16 / 19 ms |
| all plain, 59 files, `error` | 94 / 104 ms | 18 / 18 ms |
| all gx records, 822 files, `error` | 627 / 586 ms | 41 / 38 ms |
| all gx records, `test` | 848 / 1106 ms | 35 / 31 ms |
| `~/.claude/projects`, `error` | 10.4 / 10.5 s | 2.6 / 2.6 s |
| `~/.claude/projects`, `banana` | 2.9 / 4.1 s | 4.2 / 3.2 s |

- `rg --json` output is large: 21 MB for `error` on closed plain, 541 MB on all gx records and
  5.6 GB on the whole folder. `GrepTranscripts` holds all of it in memory (`claudehistory/grep.go`,
  `runRg`).
- `config` and words with no match are within the same ranges (for no match, 20 to 42 ms on the
  plain lists, 62 to 147 ms on all gx records).
- `GrepTranscripts` itself: 254 ms (`error`) on closed plain, 418 ms on all plain, 1.5 s on all gx
  records. Those times include the loss described below. On the whole folder it was run only for
  `banana`: 3.9 s.

Time to read every file with `chatreader` (warm, files already listed):

| Population | 1 worker | 8 workers |
| --- | --- | --- |
| closed plain, 37 files, 54 MB | 148 ms | 68 ms |
| all plain, 60 files, 102 MB | 338 ms | 101 ms |
| all gx records, 823 files, 1234 MB | 3.5 s | 984 ms |

## Raw matches against visible text

Source: probe mode `accuracy`.

Lines, closed plain, 37 Claude files:

| Word | Raw matching lines | Not in message text | Only in a long base64-like run |
| --- | --- | --- | --- |
| `error` | 1,698 | 1,689 (99.5%) | 0 |
| `test` | 2,132 | 1,956 (91.7%) | 12 |
| `config` | 3,140 | 3,131 (99.7%) | 0 |

- Most of the noise, by line type: tool results, `api-request*` records (request metadata),
  `attachment`, tool calls, `queue-operation` and `last-prompt`.
- Encoded data is small: at most 22 of 3,297 lines on all plain and 163 of 35,675 on all gx records.
  A "long base64-like run" is 400 or more base64 characters, so it also covers non-image blobs.
- The line numbers read each line alone with `chatreader`.

Files, which is what a list filter needs. "Truth" is the file having the word in message text.
Closed plain, 37 Claude files:

| Word | Truth (+ tool-call lines) | raw `rg` | `GrepDecodeMatch`, any kept line | `GrepDecodeMatch`, word in decoded text |
| --- | --- | --- | --- | --- |
| `error` | 7 (12) | 37 | 15 (8 wrong) | 7 |
| `test` | 34 (35) | 37 | 35 (1 wrong) | 34 |
| `config` | 1 (4) | 37 | 16 (15 wrong) | 1 |

The same on all gx records, 823 Claude files:

| Word | Truth (+ tool-call lines) | raw `rg` | any kept line | word in decoded text |
| --- | --- | --- | --- | --- |
| `error` | 139 (220) | 823 | 787 (648 wrong) | 138 (1 missed) |
| `test` | 473 (619) | 823 | 814 (341 wrong) | 473 |
| `config` | 104 (175) | 823 | 584 (480 wrong) | 102 (2 missed) |

- Raw `rg` missed none of the truth files for these plain ASCII words.
- The two `GrepDecodeMatch` columns call the function on every raw line, **without** the scanner
  limit below.
- `GrepDecodeMatch` returns a snippet even when the word is not in the decoded text
  (`claudehistory/grep.go`, `centerSnippet`, the `byteIdx < 0` branch). A filter must check the text
  itself.
- It also reads only the first text block of a message (`claudehistory/conversations.go`,
  `decodeMessageText`), and it accepts `ai-title` and `last-prompt` lines. The web transcript does
  not show those two as messages.
- A raw search cannot match a query with `"`, `\`, a tab or a newline, because JSON escapes them
  ([RFC 8259, section 7](https://www.rfc-editor.org/rfc/rfc8259#section-7)). Not measured.
- `GrepTranscripts` passes the query as a regular expression, so `(` is an error
  (`claudehistory/grep_test.go`, `TestGrepTranscriptsSurfacesRgStderr`).

### `GrepTranscripts` drops results

`GrepTranscripts` reads `rg --json` with a 1 MiB line buffer and never checks `scanner.Err()`
(`claudehistory/grep.go:95-96`). The first longer output line ends the loop with no error. Source:
probe mode `limit`.

| Population, word | Results returned | Expected | Output lines over 1 MiB |
| --- | --- | --- | --- |
| closed plain, `test` | 253 | 296 | 3 |
| all plain, `test` | 108 | 420 | 4 |
| all gx records, `error` | 22 | 1,239 | 7 |
| all gx records, `test` | 33 | 3,874 | 18 |
| all gx records, `config` | 14 | 1,258 | 20 |

This is a bug in today's `gx claude history` search too.

## Codex rollouts

Source: probe modes `codex` and `zstd`, `rg` commands below.

Codex home on this computer (all Codex use, not only gx):

| Folder and kind | Files | Size | Largest |
| --- | --- | --- | --- |
| `sessions`, `.jsonl` | 606 | 636 MB | 22.2 MB |
| `sessions`, `.jsonl.zst` | 418 | 244 MB | 69.3 MB |
| `archived_sessions`, `.jsonl` | 3 | 0.4 MB | 0.2 MB |
| `archived_sessions`, `.jsonl.zst` | 3 | 0.4 MB | 0.1 MB |

- 421 of 1,030 rollouts are compressed, and most of them are in `sessions`. A search must look for
  both kinds in both folders.
- `rg -z --json -i` over both folders: `error` 2.6 s first, 2.4 s later (359 MB of output);
  `banana` 1.5 / 1.4 s.
- gx-recorded Codex chats are few: all plain has 1 file found (2.2 MB, `rg -z` 7 to 20 ms); all gx
  records has 19 files (21.7 MB, `rg -z` 14 to 20 ms warm).
- **`rg -z` needs a `zstd` program on PATH.** On a synthetic file: with `zstd` on PATH it found the
  matches; without it, it reported no match (exit 1) and no error.
- `rg -z -l` over the real folders exits 2: `rg` stops at the first hit and `zstd` reports
  "Broken pipe". `rg -z --json` exited 0. gx treats exit 2 as a failure (`claudehistory/grep.go`).
- Go needs no program: gx already has `chatreader.ReadZstdFile` (`chatreader/chatreader.go:45`,
  `klauspost/compress`). Reading all 421 compressed rollouts and matching `error`: 3.3 to 3.5 s with
  one worker, 0.9 to 1.1 s with 8; 0 unreadable.
- `GrepDecodeMatch` knows only Claude line types. It dropped **every** Codex line.
- Raw accuracy, 609 plain rollouts in the Codex home (all Codex use):

| Word | Raw lines | Not in message text | Truth files | raw `rg` files |
| --- | --- | --- | --- | --- |
| `error` | 12,981 | 94.3% | 271 | 601 |
| `test` | 25,876 | 91.3% | 482 | 604 |
| `config` | 9,034 | 94.1% | 277 | 609 |

- Reading those 609 files with `chatreader`: 2.7 s with one worker, 1.1 s with 8.

### Codex's own search

- `codex app-server generate-json-schema --experimental` on `codex-cli 0.177.4` lists
  `thread/search` and `thread/searchOccurrences`. The schema says the second finds a "Case-insensitive
  literal substring" in "visible user messages and both partial and final assistant answers" of one
  paginated thread.
- The [app-server page](https://learn.chatgpt.com/docs/app-server.md) (first 100,000 of 131,837
  characters read) documents only `thread/list` with `searchTerm`, which matches the title.
- So content search there is experimental. Its speed, accuracy and handling of compressed rollouts
  are **unknown**: no app-server was run against the real Codex home.

## Documented interfaces and terms

- Claude Code docs: the transcript "entry format is internal to Claude Code and changes between
  versions, so scripts that parse these files directly can break on any release"
  ([sessions](https://code.claude.com/docs/en/sessions), "Where transcripts are stored"). They point
  to `/export` and to the `claude -p` and Agent SDK interfaces. That page documents no
  non-interactive content search. gx already parses these files.
- Codex: the app-server page describes JSONL logs and promises no file format.
- Terms: the [Anthropic consumer terms](https://www.anthropic.com/legal/consumer-terms) and the
  [OpenAI terms of use](https://openai.com/policies/terms-of-use/) restrict automated use of their
  services. Neither page says anything about reading the files stored on your own computer. Other
  policy pages were not read.

## Is rg required

- **No.** `SETUP.md` "Requirements" lists Git, a coding agent and macOS or Linux. The Homebrew cask
  in `.goreleaser.yaml` declares no dependency. `zstd` is not listed either.
- The gx server never runs `rg` today. `GrepTranscripts` is called only by the TUI
  (`ui/history/run.go:19`). The server imports `claudehistory` only for `ConversationMeta`
  (`server/stats/spend_names.go`).
- When `rg` is missing, `GrepTranscripts` returns `ErrRgNotFound` and the TUI shows "ripgrep (rg)
  not found in PATH — brew install ripgrep" (`ui/history/grep_page.go:161`, `:176`).
- `gx tickets draft` also uses `rg` and notes when it is missing (`cmd/ticketsdraft/draft_check.go`).
- On macOS the server gets the PATH of the shell that ran `gx server install`
  (`cmd/serverctl/server_launchd.go`, `launchdEnvKeys`). On this computer it holds
  `/opt/homebrew/bin`, where `rg` and `zstd` are.

## Search index and SQLite

- gx has one database, `spend.db` (`spendstore`, `modernc.org/sqlite`;
  `docs/adr/0056-spend-records-live-in-sqlite.md`).
- Its tables are `record`, `progress`, `coverage` and `step_report` (`spendstore/store.go:188`).
  They hold tokens, cost, paths and steps. **No chat text.**
- There is **no search index**: no `CREATE VIRTUAL TABLE` or FTS table in the non-test Go code, and
  no search library in `go.mod`.
- The driver is built with FTS5 (`SQLITE_ENABLE_FTS5` in `modernc.org/sqlite@v1.64.0`), so an index
  would need no new module. ADR 0056 calls `spend.db` a rebuildable cache of spend. A chat-text
  index would be a second copy of chat text, which the map leaves out.

## What this suggests

A recommendation, not a decision:

1. List the files with `ResolvedPathIn(record.Dir)`, with the glob only as a fallback.
2. Match the query as plain text against `chatreader` message text, a few files at a time. No `rg`,
   no `zstd` program, no new requirement.
3. If it gets slow, keep the decoded text in memory, keyed by path and modification time. Add an
   index only after that.

At the estimated 450 MB, step 2 would take about 1.3 s with one worker and 0.4 s with 8 (scaled from
the all gx records times; not measured).

## Probe commands

Run from a gx checkout. Everything is read-only on the real data and prints counts, sizes and times.

```sh
CHECKOUT=<a gx checkout or worktree>
WORK=<a scratch folder>
# save the program below as $CHECKOUT/zz_probe/main.go, then:
cd "$CHECKOUT" && go build -o "$WORK/zz_probe_bin" ./zz_probe
"$WORK/zz_probe_bin" time
"$WORK/zz_probe_bin" lookup
"$WORK/zz_probe_bin" accuracy
"$WORK/zz_probe_bin" limit
"$WORK/zz_probe_bin" codex
"$WORK/zz_probe_bin" zstd
"$WORK/zz_probe_bin" full
rm -r "$CHECKOUT/zz_probe"
```

Differences between the program below and the first `time` run:

- That run found files with `transcript.FindByID` per record. Its path lookup took 5.6 s for 37
  records and 6 min 33 s for 1,823 records (this included a walk of subagent folders).
- That run counted the `rg --json` summary line as a match. The `--json` line counts in this file are
  corrected or come from later runs. The program now counts only `--json` matches, so it prints
  `lines 0` for `-l`.

Other commands:

```sh
CX=$HOME/.codex
fd -e zst . "$CX/sessions" "$CX/archived_sessions" | wc -l
bash -c "rg -z -l -i -F -e error $CX/sessions $CX/archived_sessions >/dev/null 2>$WORK/rgerr.txt; echo \$?"
rg -z --json -i -e error "$CX/sessions" "$CX/archived_sessions" >/dev/null; echo $?
# sample.jsonl: two synthetic lines that repeat the word "test"
zstd -q -f "$WORK/sample.jsonl" -o "$WORK/packed.jsonl.zst"
env PATH=/opt/homebrew/bin rg -z -c test "$WORK/packed.jsonl.zst"; echo $?
env PATH=/usr/bin:/bin /opt/homebrew/bin/rg -z -c test "$WORK/packed.jsonl.zst"; echo $?
codex app-server generate-json-schema --experimental --out "$WORK/codex-schema"
rg -o --no-filename '"thread/[A-Za-z/]*"' "$WORK/codex-schema"
rg -m3 -o SQLITE_ENABLE_FTS5 "$(go env GOMODCACHE)/modernc.org/sqlite@v1.64.0/lib/sqlite_darwin_arm64.go"
```

The program:

```go
// Command zz_probe is a throwaway, read-only measurement of a contents search
// over conversation files. It prints counts, sizes and times only.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/chatreader"
	"github.com/elentok/gx/claudehistory"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/transcript"
)

var (
	home      = os.Getenv("HOME")
	codexHome = filepath.Join(home, ".codex")
	projects  = filepath.Join(home, ".claude", "projects")
)

type file struct {
	path string
	kind agentrunner.Kind
	size int64
}

type population struct {
	name  string
	files []file
}

func must(err error) {
	if err != nil {
		// Error text can hold a path, so only its type is printed.
		fmt.Printf("error of type %T\n", err)
		os.Exit(1)
	}
}

func mb(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/1e6) }

func paths(files []file, kind agentrunner.Kind) []string {
	var out []string
	for _, f := range files {
		if f.kind == kind {
			out = append(out, f.path)
		}
	}
	return out
}

// sessionStates maps a conversation id to "stopped" or "live" for every
// session state dir.
func sessionStates() map[string]string {
	out := map[string]string{}
	metas, err := filepath.Glob(filepath.Join(home, ".local/share/gx/sessions/*/meta.json"))
	must(err)
	for _, m := range metas {
		data, err := os.ReadFile(m)
		must(err)
		var meta struct {
			ConversationID string `json:"conversation_id"`
			Status         struct {
				State string `json:"state"`
			} `json:"status"`
		}
		must(json.Unmarshal(data, &meta))
		state := "live"
		if meta.Status.State == "exited" {
			state = "stopped"
		}
		if out[meta.ConversationID] != "live" {
			out[meta.ConversationID] = state
		}
	}
	return out
}

// claudeIndex lists the projects folder once: conversation id to its files.
var claudeIndex = sync.OnceValue(func() map[string][]string {
	out := map[string][]string{}
	matches, err := filepath.Glob(filepath.Join(projects, "*", "*.jsonl"))
	must(err)
	for _, m := range matches {
		id := strings.TrimSuffix(filepath.Base(m), ".jsonl")
		out[id] = append(out[id], m)
	}
	return out
})

// lookup times the ways to find a record's file.
func lookup(records []conversations.Record) {
	dirs, err := os.ReadDir(projects)
	must(err)
	fmt.Printf("== lookup: %d records, %d project folders\n", len(records), len(dirs))
	var claude, codex []conversations.Record
	for _, r := range records {
		if r.Harness == string(harness.Codex) {
			codex = append(codex, r)
		} else {
			claude = append(claude, r)
		}
	}
	for range 2 {
		start, found := time.Now(), 0
		for _, r := range claude {
			m, err := transcript.FindByID(home, r.ID)
			must(err)
			found += len(m)
		}
		fmt.Printf("   FindByID per record: %d records %s, found %d\n", len(claude), ms(time.Since(start)), found)

		start, found = time.Now(), 0
		for _, r := range claude {
			if _, err := os.Stat(transcript.ResolvedPathIn(home, r.Dir, r.ID)); err == nil {
				found++
			}
		}
		fmt.Printf("   direct stat of slug(record dir)/id: %s, found %d of %d\n", ms(time.Since(start)), found, len(claude))

		start = time.Now()
		matches, err := filepath.Glob(filepath.Join(projects, "*", "*.jsonl"))
		must(err)
		fmt.Printf("   one glob of every */*.jsonl: %s, %d files\n", ms(time.Since(start)), len(matches))

		start, found = time.Now(), 0
		for _, r := range codex {
			found += len(resolve(r))
		}
		fmt.Printf("   Codex rollout lookup per record: %d records %s, found %d\n", len(codex), ms(time.Since(start)), found)
	}
}

func resolve(r conversations.Record) (found []file) {
	if r.Harness == string(harness.Codex) {
		p, ok, err := codexsession.RolloutPathIn(codexHome, r.ID)
		must(err)
		if !ok {
			p, ok, err = codexsession.ArchivedRolloutIn(codexHome, r.ID)
			must(err)
		}
		if ok {
			st, err := os.Stat(p)
			must(err)
			found = append(found, file{p, harness.Codex, st.Size()})
		}
		return found
	}
	for _, m := range claudeIndex()[r.ID] {
		st, err := os.Stat(m)
		must(err)
		found = append(found, file{m, harness.Claude, st.Size()})
	}
	return found
}

func stats(name string, records []conversations.Record) population {
	p := population{name: name}
	missing := map[string]int{}
	byHarness := map[string]int{}
	multiple, subFiles := 0, 0
	var subSize int64
	start := time.Now()
	for _, r := range records {
		byHarness[r.Harness]++
		found := resolve(r)
		if len(found) == 0 {
			missing[r.Harness]++
			continue
		}
		if len(found) > 1 {
			multiple++
		}
		p.files = append(p.files, found...)
		for _, f := range found {
			dir := strings.TrimSuffix(f.path, ".jsonl")
			if f.kind == harness.Claude {
				_ = filepath.WalkDir(dir, func(q string, d fs.DirEntry, err error) error {
					if err == nil && !d.IsDir() && strings.HasSuffix(q, ".jsonl") {
						if st, err := d.Info(); err == nil {
							subFiles++
							subSize += st.Size()
						}
					}
					return nil
				})
			}
		}
	}
	lookup := time.Since(start)
	var sizes []int64
	var total int64
	kinds := map[agentrunner.Kind][]int64{}
	for _, f := range p.files {
		sizes = append(sizes, f.size)
		total += f.size
		kinds[f.kind] = append(kinds[f.kind], f.size)
	}
	slices.Sort(sizes)
	fmt.Printf("\n== %s: records=%d by harness=%v files=%d missing=%v ids with >1 file=%d\n", name, len(records), byHarness, len(p.files), missing, multiple)
	if len(sizes) == 0 {
		return p
	}
	fmt.Printf("   total=%s median=%s p90=%s largest=%s; path lookup %v\n", mb(total), mb(sizes[len(sizes)/2]), mb(sizes[len(sizes)*9/10]), mb(sizes[len(sizes)-1]), lookup.Round(time.Millisecond))
	for k, s := range kinds {
		var t int64
		for _, v := range s {
			t += v
		}
		fmt.Printf("   %s: files=%d total=%s largest=%s\n", k, len(s), mb(t), mb(slices.Max(s)))
	}
	fmt.Printf("   Claude subagent files beside these (not in the list): %d, %s\n", subFiles, mb(subSize))
	return p
}

func populations() []population {
	recs, err := conversations.List(filepath.Join(home, ".local/share/gx/conversations"))
	must(err)
	states := sessionStates()
	var plain, closed, removed, stopped []conversations.Record
	for _, r := range recs {
		if !r.IsSession() {
			continue
		}
		plain = append(plain, r)
		switch states[r.ID] {
		case "":
			removed = append(removed, r)
			closed = append(closed, r)
		case "stopped":
			stopped = append(stopped, r)
			closed = append(closed, r)
		}
	}
	if len(plain) > 0 {
		fmt.Printf("plain records: %d, removed=%d stopped=%d, oldest recorded %.1f days ago\n", len(plain), len(removed), len(stopped), time.Since(plain[0].RecordedAt).Hours()/24)
	}
	return []population{stats("closed plain chats", closed), stats("all plain chats", plain), stats("all gx records", recs)}
}

type counter struct {
	bytes, matches, long, afterLong int
}

// runRg streams rg's output so a huge result is not held in memory.
func runRg(args []string, visit func(line []byte)) (time.Duration, counter) {
	var c counter
	start := time.Now()
	cmd := exec.Command("rg", args...)
	cmd.Env = os.Environ()
	out, err := cmd.StdoutPipe()
	must(err)
	must(cmd.Start())
	r := bufio.NewReaderSize(out, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			c.bytes += len(line)
			isMatch := bytes.HasPrefix(line, []byte(`{"type":"match"`))
			if len(line) > 1<<20 {
				c.long++
			}
			if isMatch {
				c.matches++
				if c.long > 0 {
					c.afterLong++
				}
			}
			if visit != nil {
				visit(line)
			}
		}
		if err == io.EOF {
			break
		}
		must(err)
	}
	if err := cmd.Wait(); err != nil {
		if e, ok := err.(*exec.ExitError); !ok || e.ExitCode() != 1 {
			fmt.Printf("   rg exit status: %v\n", err)
		}
	}
	return time.Since(start), c
}

func ms(d time.Duration) string { return fmt.Sprintf("%.0f ms", float64(d.Microseconds())/1000) }

func timeRg(label string, reps int, args []string) {
	var times []time.Duration
	var c counter
	for range reps {
		d, got := runRg(args, nil)
		times, c = append(times, d), got
	}
	first := times[0]
	rest := slices.Clone(times[1:])
	slices.Sort(rest)
	warm := "n/a"
	if len(rest) > 0 {
		warm = fmt.Sprintf("median %s, range %s..%s (n=%d)", ms(rest[len(rest)/2]), ms(rest[0]), ms(rest[len(rest)-1]), len(rest))
	}
	fmt.Printf("   %-28s first %s; later %s; output %s; lines %d\n", label, ms(first), warm, mb(int64(c.bytes)), c.matches)
}

func grepTimes(files []string, words []string) {
	for _, q := range words {
		start := time.Now()
		res, err := claudehistory.GrepTranscripts(q, files)
		d := time.Since(start)
		must(err)
		hit := map[string]bool{}
		for _, r := range res {
			hit[r.FilePath] = true
		}
		fmt.Printf("   GrepTranscripts(%q): %s, results=%d files=%d\n", q, ms(d), len(res), len(hit))
	}
}

var words = []string{"error", "test", "config", "banana", "zzqxnotthere"}

func timeLists(pops []population) {
	for _, p := range pops {
		claude := paths(p.files, harness.Claude)
		fmt.Printf("\n== timing: %s, %d Claude files\n", p.name, len(claude))
		for _, q := range words {
			timeRg("rg --json -i "+q, 6, append([]string{"--json", "-i", "-e", q}, claude...))
			timeRg("rg -l -i -F "+q, 6, append([]string{"-l", "-i", "-F", "-e", q}, claude...))
		}
		if all := paths(p.files, harness.Codex); len(all) > 0 {
			fmt.Printf("   Codex: %d files\n", len(all))
			for _, q := range words[:2] {
				timeRg("rg -z --json -i "+q, 6, append([]string{"-z", "--json", "-i", "-e", q}, all...))
				timeRg("rg -z -l -i -F "+q, 6, append([]string{"-z", "-l", "-i", "-F", "-e", q}, all...))
			}
		}
		// The first word is what the TUI would do; GrepTranscripts buffers all of
		// rg's output, so keep the big population to two words.
		grepTimes(claude, []string{"error", "banana"})
	}
}

func folderSize(dir string, suffix string) (n int, total, largest int64) {
	_ = filepath.WalkDir(dir, func(q string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(q, suffix) {
			if st, err := d.Info(); err == nil {
				n++
				total += st.Size()
				largest = max(largest, st.Size())
			}
		}
		return nil
	})
	return n, total, largest
}

func timeFull() {
	n, total, largest := folderSize(projects, "")
	j, jt, jl := folderSize(projects, ".jsonl")
	fmt.Printf("== ~/.claude/projects: all files=%d %s largest=%s; .jsonl files=%d %s largest=%s\n", n, mb(total), mb(largest), j, mb(jt), mb(jl))
	for _, q := range []string{"error", "banana"} {
		timeRg("rg --json -i "+q, 3, []string{"--json", "-i", "-e", q, projects})
		timeRg("rg -l -i -F "+q, 3, []string{"-l", "-i", "-F", "-e", q, projects})
	}
	grepTimes([]string{projects}, []string{"banana"})
}

var longRun = regexp.MustCompile(`[A-Za-z0-9+/=]{400,}`)

func contains(s, q string) bool { return strings.Contains(strings.ToLower(s), q) }

func visible(kind agentrunner.Kind, r io.Reader, q []string) (text, calls []bool) {
	text, calls = make([]bool, len(q)), make([]bool, len(q))
	res, err := chatreader.Read(kind, r, "")
	must(err)
	for _, m := range res.Messages {
		for i, w := range q {
			if contains(m.Text, w) {
				text[i] = true
			}
			for _, c := range m.Calls {
				if contains(c, w) {
					calls[i] = true
				}
			}
		}
	}
	return text, calls
}

// lineClass names what kind of line a match is on, from harness enum values only.
func lineClass(line []byte) string {
	var l struct {
		Type    string `json:"type"`
		IsMeta  bool   `json:"isMeta"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
		Payload struct {
			Type string `json:"type"`
			Role string `json:"role"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &l) != nil {
		return "not JSON"
	}
	class := l.Type
	if l.Payload.Type != "" {
		class += "/" + l.Payload.Type
		if l.Payload.Role != "" {
			class += "/" + l.Payload.Role
		}
		return class
	}
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(l.Message.Content, &blocks) == nil {
		var types []string
		for _, b := range blocks {
			if !slices.Contains(types, b.Type) {
				types = append(types, b.Type)
			}
		}
		sort.Strings(types)
		class += "[" + strings.Join(types, ",") + "]"
	} else if len(l.Message.Content) > 0 {
		class += "[string]"
	}
	if l.IsMeta {
		class += " meta"
	}
	return class
}

func top(m map[string]int, n int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return m[keys[i]] > m[keys[j]] })
	var out []string
	for _, k := range keys[:min(n, len(keys))] {
		out = append(out, fmt.Sprintf("%s=%d", k, m[k]))
	}
	return strings.Join(out, ", ")
}

func accuracy(p population, kind agentrunner.Kind) {
	files := paths(p.files, kind)
	if len(files) == 0 {
		return
	}
	q := []string{"error", "test", "config", "banana"}
	fmt.Printf("\n== accuracy: %s, %d %s files\n", p.name, len(files), kind)

	truthText, truthCalls := map[string][]bool{}, map[string][]bool{}
	var mu sync.Mutex
	read := func(workers int) time.Duration {
		start := time.Now()
		ch := make(chan string)
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() {
				for path := range ch {
					f, err := os.Open(path)
					must(err)
					t, c := visible(kind, f, q)
					f.Close()
					mu.Lock()
					truthText[path], truthCalls[path] = t, c
					mu.Unlock()
				}
			})
		}
		for _, path := range files {
			ch <- path
		}
		close(ch)
		wg.Wait()
		return time.Since(start)
	}
	read(8)
	fmt.Printf("   chatreader decode of every file: 1 worker %s, 8 workers %s (warm)\n", ms(read(1)), ms(read(8)))

	for i, word := range q {
		raw, decodeTrue, grepShown := map[string]bool{}, map[string]bool{}, map[string]bool{}
		lines := map[string]int{}
		classesNot := map[string]int{}
		args := []string{"-n", "--no-heading", "--with-filename", "--null", "-i", "-F", "-e", word}
		_, c := runRg(append(args, files...), func(out []byte) {
			pathBytes, rest, ok := bytes.Cut(out, []byte{0})
			if !ok {
				return
			}
			_, line, _ := bytes.Cut(rest, []byte{':'})
			line = bytes.TrimSpace(line)
			path := string(pathBytes)
			raw[path] = true
			lines["raw"]++
			if len(line) > 1<<20 {
				lines["line over 1 MiB"]++
			}
			if !contains(string(longRun.ReplaceAll(line, nil)), word) {
				lines["only inside a long base64-like run"]++
			}
			text, _ := visible(kind, bytes.NewReader(line), q)
			if text[i] {
				lines["in web-reader message text"]++
			} else {
				classesNot[lineClass(line)]++
			}
			snippet, _, preview := claudehistory.GrepDecodeMatch(line, word)
			switch {
			case snippet == "":
				lines["GrepDecodeMatch drops"]++
			case contains(preview, word):
				lines["GrepDecodeMatch keeps, word in decoded text"]++
				decodeTrue[path] = true
				grepShown[path] = true
			default:
				lines["GrepDecodeMatch keeps, word NOT in decoded text"]++
				grepShown[path] = true
			}
		})
		_ = c
		truth, withCalls := 0, 0
		for _, path := range files {
			if truthText[path][i] {
				truth++
			}
			if truthText[path][i] || truthCalls[path][i] {
				withCalls++
			}
		}
		compare := func(name string, got map[string]bool) {
			tp, fp, fn := 0, 0, 0
			for _, path := range files {
				switch {
				case got[path] && truthText[path][i]:
					tp++
				case got[path]:
					fp++
				case truthText[path][i]:
					fn++
				}
			}
			fmt.Printf("     %-40s files=%d right=%d wrong=%d missed=%d\n", name, len(got), tp, fp, fn)
		}
		fmt.Printf("   %q: raw match lines=%d; files with it in message text=%d, in message text or tool-call lines=%d\n", word, lines["raw"], truth, withCalls)
		fmt.Printf("     lines: %s\n", top(lines, 10))
		fmt.Printf("     lines not in message text, by line type: %s\n", top(classesNot, 8))
		compare("rg raw match", raw)
		compare("GrepTranscripts (any kept line)", grepShown)
		compare("GrepDecodeMatch with word-in-text check", decodeTrue)
	}
}

func scanLimit(p population) {
	files := paths(p.files, harness.Claude)
	fmt.Printf("\n== 1 MiB scanner limit: %s\n", p.name)
	for _, q := range []string{"error", "test", "config"} {
		_, c := runRg(append([]string{"--json", "-i", "-e", q}, files...), nil)
		res, err := claudehistory.GrepTranscripts(q, files)
		must(err)
		kept := 0
		_, _ = runRg(append([]string{"--no-filename", "--no-line-number", "-i", "-e", q}, files...), func(line []byte) {
			if s, _, _ := claudehistory.GrepDecodeMatch(line, q); s != "" {
				kept++
			}
		})
		fmt.Printf("   %q: rg --json match lines=%d, output lines over 1 MiB=%d, match lines at or after the first such line=%d; GrepTranscripts results=%d, expected without the limit=%d\n",
			q, c.matches, c.long, c.afterLong, len(res), kept)
	}
}

func codex() {
	fmt.Println("== Codex home")
	for _, dir := range []string{"sessions", "archived_sessions"} {
		for _, suffix := range []string{".jsonl", ".jsonl.zst"} {
			n, total, largest := folderSize(filepath.Join(codexHome, dir), suffix)
			fmt.Printf("   %s %s: files=%d total=%s largest=%s\n", dir, suffix, n, mb(total), mb(largest))
		}
	}
	dirs := []string{filepath.Join(codexHome, "sessions"), filepath.Join(codexHome, "archived_sessions")}
	dirs = slices.DeleteFunc(dirs, func(d string) bool { _, err := os.Stat(d); return err != nil })
	for _, q := range []string{"error", "banana"} {
		timeRg("rg -z --json -i "+q, 4, append([]string{"-z", "--json", "-i", "-e", q}, dirs...))
		timeRg("rg -z -l -i -F "+q, 4, append([]string{"-z", "-l", "-i", "-F", "-e", q}, dirs...))
	}
	var all population
	all.name = "every plain rollout in the Codex home"
	for _, d := range dirs {
		_ = filepath.WalkDir(d, func(q string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.HasSuffix(q, ".jsonl") {
				if st, err := e.Info(); err == nil {
					all.files = append(all.files, file{q, harness.Codex, st.Size()})
				}
			}
			return nil
		})
	}
	accuracy(all, harness.Codex)
}

// zstdSearch decodes every compressed rollout with gx's own reader and looks
// for a word in the message text.
func zstdSearch() {
	var files []string
	var packed, unpacked int64
	for _, dir := range []string{"sessions", "archived_sessions"} {
		_ = filepath.WalkDir(filepath.Join(codexHome, dir), func(q string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(q, ".jsonl.zst") {
				files = append(files, q)
				st, err := d.Info()
				must(err)
				packed += st.Size()
			}
			return nil
		})
	}
	for _, workers := range []int{1, 1, 8, 8} {
		start := time.Now()
		var mu sync.Mutex
		var wg sync.WaitGroup
		hits, failed := 0, 0
		unpacked = 0
		ch := make(chan string)
		for range workers {
			wg.Go(func() {
				for path := range ch {
					res, err := chatreader.ReadZstdFile(harness.Codex, path, "")
					var text int64
					hit := false
					for _, m := range res.Messages {
						text += int64(len(m.Text))
						hit = hit || contains(m.Text, "error")
					}
					mu.Lock()
					if err != nil {
						failed++
					}
					if hit {
						hits++
					}
					unpacked += text
					mu.Unlock()
				}
			})
		}
		for _, f := range files {
			ch <- f
		}
		close(ch)
		wg.Wait()
		fmt.Printf("gx zstd decode + match, %d workers: %d files (%s packed), %s, files with \"error\" in message text=%d, unreadable=%d, message text %s\n",
			workers, len(files), mb(packed), ms(time.Since(start)), hits, failed, mb(unpacked))
	}
}

func main() {
	mode := os.Args[1]
	switch mode {
	case "codex":
		codex()
		return
	case "full":
		timeFull()
		return
	case "zstd":
		zstdSearch()
		return
	case "lookup":
		recs, err := conversations.List(filepath.Join(home, ".local/share/gx/conversations"))
		must(err)
		recs = slices.DeleteFunc(recs, func(r conversations.Record) bool { return !r.IsSession() })
		lookup(recs)
		return
	}
	pops := populations()
	switch mode {
	case "time":
		timeLists(pops)
	case "accuracy":
		for _, p := range pops {
			accuracy(p, harness.Claude)
			accuracy(p, harness.Codex)
		}
	case "limit":
		for _, p := range pops {
			scanLimit(p)
		}
	}
}
```
