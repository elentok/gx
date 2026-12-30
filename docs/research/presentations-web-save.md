# What a save from the web needs in the code

Ticket `gx:presentations-change-by-hand/03`. Code read at 2b948553d. Each fact is marked **measured**,
**read** (file and line) or **unknown**. Recommendations are marked as such; none is a decision.

## Summary

- `presentations.Save` can be reused as it is for the write itself. It takes the whole file and the base
  revision. A save of the real 11-slide presentation took a median of 0.8 ms, and 129 ms with 5 diagrams.
- Missing: a web route, a revision in the show answer, a returned revision from `Save`, a typed
  "your content is invalid" error, a body limit, and a way for the page to take its own change without
  flagging it.
- The nearest route to copy is `POST /v1/scratchpad/save`.
- A commit of the docs repo took a median of 33 to 43 ms. The page does not need to wait for it.

## Web routes that write

### Kinds and request checks (read)

- `wire.WebMode`: `WebNone`, `WebRead`, `WebWrite`, `WebPublic`, `WebReadPrefix`; `wire.Route` also has
  `WebHandler` and `RawBody` (`server/wire/route.go:8-43`). A page write is `WebWrite`.
- The web mux runs `checkWriteRequest` on every non-GET request: `Origin` must be present and match
  `Host`, and `Content-Type` must be `application/json` unless the route has `RawBody`
  (`server/web/assets.go:28-44`, `server/web/web.go:240`). A failure is a 403.
- The login check wraps the whole mux (`server/web/web.go:210`). A 401 signs the page out
  (`webui/src/apiFetch.ts`).
- A web-only route (nil `Handler`) needs no CLI verb and no allowlist entry (`.ai/index.md`, "Adding a
  server route"). The CLI already has `gx presentations save`.
- `locate` turns an address into a path without using request text as a path, and refuses a linked folder
  (`server/presentationlist/detail.go:28-46`). A save route can reuse it.

### Body size limits (read)

- There is no common limit. Each route sets its own with `http.MaxBytesReader`: diff comments 3 MiB
  (`server/diff/comments.go:20,90-96`, answers 413), pins 4 KiB (`server/stats/pins.go:21,88`), image
  uploads the image limit plus 64 KiB (`server/chatdrafts/images.go:139`).
- The scratchpad and chat draft saves set no limit (`server/scratchpad/scratchpad.go:44`,
  `server/chatdrafts/chatdrafts.go:91-97`).
- `presentations.Save` has no size limit of its own. The real `slides.json` is 6,920 bytes (measured).
- Recommendation: cap the body at 3 MiB, as diff comments do, and answer 413 with a plain message.

### How the page shows a refusal (read)

- Common shape: HTTP 200 with `{refused, reason, message}`. `useWrite` toasts `message || reason`, or a
  caller shows it in place (`webui/src/useWrite.ts`).
- A non-200 answer carries plain text, thrown as `WriteError` with the server's text.
- A stale save: `{refused: true, reason: "revision-conflict"}` (`server/wire/ops/designdrafts.go:12`),
  turned into `{kind: "conflict"}` (`webui/src/scratchpad/client.ts`).

### The nearest route to copy (read, recommendation)

`POST /v1/scratchpad/save`: web-only, saves against a revision, refuses a stale one without writing,
publishes a change event after a save (`server/scratchpad/scratchpad.go:42-68`,
`server/scratchpad/store.go:54-85`). Differences to handle:

- Its revision is a number. A presentation's revision is a SHA-256 string
  (`presentations/store.go` `Revision`). `useRevisionAutosave` asks for a numeric `revision`
  (`webui/src/useRevisionAutosave.ts:26`), so it cannot be used unchanged.
- It has no body cap. Take that from `server/diff/comments.go:90-96`.
- It has no invalid-content case. Every `Save` error except `ErrStale` and `ErrNoPresentation` is a plain
  `error` today (`presentations/store.go:88-110`), so a handler cannot tell a broken request from a disk
  fault. Recommendation: give `Parse`, image and diagram refusals one error type, and answer them as a
  refusal with the message.

## How long a save takes

Measured on copies, 10 runs each, Apple M6 (12 cores), go1.27.5, load average 5 to 6. Command:
`probe <docs-copy> <docs-copy>/gx/gx-marketing/slides.json 10` (see Probe commands).

| Step (median, min to max) | real deck: 11 slides, 8 images | same plus 5 diagram slides (16 slides) |
| --- | --- | --- |
| **`Save`, whole** | **0.78 ms** (0.66 to 1.34) | **128.8 ms** (116 to 207) |
| parse | 0.18 ms (0.17 to 0.60) | 0.34 ms (0.26 to 0.53) |
| image checks | 0.58 ms (0.38 to 0.73) | 0.57 ms (0.43 to 0.72) |
| diagrams | 0.00 ms | 145.2 ms (120 to 183) |
| encode and warnings | 0.05 ms (0.03 to 0.25) | 0.06 ms (0.04 to 0.11) |
| lock, read, revision, atomic write | 0.33 ms (0.19 to 3.07) | 0.38 ms (0.27 to 1.17) |

The steps are timed one by one next to the whole `Save`, so they do not add up exactly.

The diagram time, split (measured, 10 runs):

- Compiling the Pele script: **113 ms** (110 to 129), once in **every** save.
- Loading it and drawing the first diagram: 2.2 ms (2.0 to 3.7).
- Drawing one diagram after that: 0.5 to 2.2 ms each (the five medians).

So the cost is the compile, not the number of diagrams. `drawer.program` lives only for one `check` call
(`presentations/diagram.go`). A save with no diagram compiles nothing.

Recommendation: compile the script once per process (`sync.OnceValues`; goja documents that a `Program`
"can be run in multiple runtimes (possibly at the same time)", `goja/runtime.go:1445-1447`). That should bring a 5-diagram save to about 15 ms. This figure is an estimate from
the table, not measured. It does not help the CLI, which is a new process each time.

## What runs after a save

### Compared with `POST /v1/presentations/changed` (read)

`changedRoute` (`server/presentationlist/routes.go:38-60`) does, in order:

1. Record the chat. A web save has no chat, so it should **not** call this. The Presentation chat then
   stays the last chat that changed the presentation. `presentations.Save` itself records nothing.
2. Publish `EventPresentationChanged` with the address. A web save needs this: other tabs and devices
   refetch on it.
3. Commit the docs repo (`FlushDocsCommits`, `server/settings/holder.go:177-183`). A web save should too,
   so each change by hand has its own commit, as an Agent's does.

### The commit (measured, 10 runs each, same command)

| | real deck | 5-diagram deck |
| --- | --- | --- |
| `Loop.Flush` after a change (`git status`, `add -A`, `commit`) | 33 ms (31 to 45) | 43 ms (32 to 88) |
| `Loop.Flush` with nothing to commit | 7.6 ms (7.1 to 11) | 9.0 ms (7.1 to 15) |

The docs repo is small: 2.9 MB on disk, 14 commits, 10 tracked files, no remote (measured). The time on a
much larger docs repo is unknown. A push, when set, runs on its own goroutine and never delays a commit
(`storecommit/storecommit.go`, `runPush`).

### May the page wait?

It could (tens of ms), but it should not depend on it. `changedRoute` answers **500** when the commit
fails. Copied into a web save, that would report a failure for a file that is already written, and the
page's base revision would then be stale. A failed commit is retried anyway: the loop checks for dirty
files every 60 s and commits after the quiet period (`storecommit/storecommit.go:129`, `run`).

Recommendation: save, publish, commit; log a commit error and answer the save as successful.

## The page's own change event

### Measured (jsdom probe, `zzProbe.test.tsx` below)

One event after each version of the slides. "Remounted" compares the DOM node before and after.

| Change in the server's answer | fetches | "Slide N changed" | slide remounted | first part remounted |
| --- | --- | --- | --- | --- |
| edit the slide on screen | 1 | no | no | no |
| edit a slide, then leave it before the event | 1 | **yes, "Slide 2"** | no | no |
| move the slide on screen | 1 | no | **yes** | yes |
| move two other slides | 1 | no | no | no |
| delete the slide on screen | 1 | no | no | yes |
| delete another slide | 1 | no | no | no |
| no difference from what the page has | 1 | no | no | no |
| delete the shown slide, then restore it | 1 + 1 | **yes, after the restore** | **yes** | yes |
| delete another slide, then restore it | 1 + 1 | **yes, after the restore** | no | no |

After "delete the shown slide, then restore", the page stays on the slide that took its place. The
restored slide is not shown (counter "3 / 3", button "Slide 2 changed →").

### Why (read)

- One event means one fetch (`PresentationPage.tsx:54-75,103`). A page that also refetches after its save
  would fetch twice.
- The slide is keyed by its **index** (`PresentationPage.tsx:380`), and `useFollowedIndex` follows the
  shown slide by `id` (`slideTracking.ts:8-33`). So a move of the shown slide remounts it: diagrams redraw,
  fit runs again, and an editor inside it would be lost.
- `useUnseenChange` compares each new server answer with the one before, per slide `id`
  (`slideTracking.ts:58-78`). It cannot know who made a change. A restored slide is new to it.
- Each refetch parses new slide objects, so `useSlideFit` measures again even when nothing differs
  (`useSlideFit.ts:43`).

### What the page needs (recommendation)

- The save answer returns the new revision and the saved presentation.
- The page puts its own change into what `useUnseenChange` compares against. It must not rely on the save
  answer arriving before the event: the server publishes before it answers.
- Then the event's refetch finds no difference, which the probe shows is quiet.
- Keying the slide by `id` instead of index would keep it mounted when it moves. That is for the editing
  and reordering work to settle.

## How the page learns the base revision

- Today it cannot. `wirelist.Presentation` has no revision
  (`server/wire/presentationlist/presentationlist.go`), and `ReadShown` does not return the bytes
  (`presentations/shown.go`). `gx presentations show` prints `Revision(data)` to stderr
  (`cmd/presentations/presentations.go`, `newShow`). (read)
- Recommendation: add `revision` to the show answer, computed from the **same bytes** that `ReadShown`
  views. A second read could give the revision of another version.
- `Save` re-encodes the file, so the new revision is not the hash of the request body, and `Save` does not
  return it (`presentations/store.go:88-110`). `Save` should return it. (read)
- The page paints a `sessionStorage` copy first (`useFetched`). It should save only over a network answer
  (`source === "network"`), or the base may be old. (read)

### What the page can send back (measured)

For a presentation that passes `Parse`, the page's form is the whole file: `version: 1` plus the shown
`title` and `slides`, sent to `Parse` and `Encode`, gave **byte-identical** files for the real deck and for
the 5-diagram one (`zzprobe3`). The request was 4,201 bytes for the real deck (file: 6,920).

So the route can take `{address, base, presentation}` and hand `presentation` to `Save` as it is. This
holds only if the page never edits a file that fails `Parse`: see the loose-view section, where the shown
form drops content.

## An Agent saves after the Person changed the file

Measured with the CLI built from 2b948553d on a scratch HOME (`stale.sh`). The Person's change was made
with a second `gx presentations save` (no web save exists yet; it is the same `presentations.Save`):

```
Error: presentation gx:gx-marketing changed since revision 01daf0af609381f2271398ca793d74d85424a3828702bdbd567893a6cae675d7; read it again with `gx presentations show gx:gx-marketing`
exit=1
```

- The Person's title stayed on disk and the Agent's was not written.
- A direct edit of the file (one added newline) also moves the revision and refuses the save.
- The skill says: "When it refuses because the presentation changed, run `show` again and redo the change."
  (`skills/gx-presentation/SKILL.md`, "Change a presentation", step 4). (read)
- The skill does not tell the Agent to keep the Person's edits in words; it gets them by reading again and
  applying its own change to the new JSON. Whether a real Agent does that, rather than saving its old file
  with the new revision, is **unknown** (not tested with an Agent).

## Shown but not saved

`View` (`presentations/view.go:20-134`) asks only for valid JSON, `version` 1, at least one slide, a title
and a known layout per slide, and 1 or 2 columns. `Parse` and `Save` ask for much more.

Measured (`zzprobe2`: each file through `View`, then `Save` with its own revision):

| File | Shown as | Save says |
| --- | --- | --- |
| no presentation title | shown (folder name as title) | `title: missing or empty` |
| unknown field at top, slide or part; `columns` on an opening slide | shown | `unknown field "…"` |
| bad or duplicate `id` | shown | `id "S_1": must be …` / `duplicate id "a"` |
| empty column | shown | `the column is empty` |
| unknown part type | "gx cannot show this part" | `unknown type "quote"` |
| text with a blank line | shown | `text: must be one paragraph, without a blank line` |
| link that is not http or https | shown | `link "file:///x" is not http or https` |
| empty list item | shown | `items: item 2 is empty` |
| 4 cards | shown | `cards: needs 1 to 3 cards` |
| 1-column table; ragged row | shown | `head: needs 2 to 5 columns` / `row 1 has 1 cells; head has 2` |
| diagram Pele cannot draw | shown ("This diagram cannot be drawn") | `the diagram cannot be drawn: …` |
| image file gone | "This image is missing" | `no image … in this presentation` |

All messages for a slide start with its place, such as `slide 1, column 1, component 1:`.

These states come from a hand-edited file, a removed image file, a file written by another gx version, or a
newer Pele. gx's own `create` and `save` refuse them (read: `prepare`, `presentations/store.go`).

What a Person would see (inferred from the code, no web save exists): the edit is made, then the save is
refused, even when they changed **another** slide, because every save checks the whole file. Worse, the
wire form of a broken part holds only `id` and `problem`, and unknown fields are not in it at all. A route
that saved the wire form would be refused for an unknown part, but would **silently drop** unknown fields.

Recommendation: the show answer also says when the file cannot be saved, with the message, and the page
offers no editing then. `Parse` and the image check took under 1 ms (measured above). The diagram check is
the slow one until the compile is cached.

## Every place that writes a presentation today

Read at 2b948553d.

Product code:

- `presentations/store.go:63` `Create`, writes at line 84.
- `presentations/store.go:88` `Save`, writes at line 109.
- `presentations/images.go:23` `AddImage`, writes an image (not `slides.json`) at line 31, through
  `server/imagestore/imagestore.go:81`.
- Callers, all CLI: `cmd/presentations/presentations.go:47` (`add-image`), `:75` (`save`), `:160`
  (`create`).
- No web route and no server route writes a presentation. `changed` only records, publishes and commits.

Fixtures and tests:

- `testutil/gxfixture/presentationsseed/presentationsseed.go:152-190` writes files straight to disk.
- `testutil/gxfixture/catalog/presentationschat.go:102-130` copies a changed file over the real one, then
  calls `gx server presentations changed`.

Outside gx's code: Agents can have the docs folder as a writable root
(`server/projects/codexroots.go:45-51`), so a direct file edit is possible and skips every check.

`Create` and `Save` take a file lock per presentation folder, in the state dir, so the server and the CLI
write one at a time (`presentations/store.go`, `lock`; `projectlock/projectlock.go:87`).

## Unknown

- The time of a whole web save over HTTPS, from a phone or tablet. The route does not exist.
- How a real browser looks during the refetch (flash, scroll, on-screen keyboard), and whether a text
  editor survives the refit. Needs the editing prototype and a real iPhone or iPad.
- Commit time on a large docs repo.
- Whether an Agent really redoes its change after a refusal.

## Probe commands

Setup. `W` is a worktree of 2b948553d, `S` an empty scratch folder outside it. The real docs folder is only
read. The throwaway files are not committed.

```bash
W=<worktree>
S=<scratch>
pnpm --dir $W/webui install --frozen-lockfile
# write the files below: $S/{diagrams.json,setup.sh,stale.sh}, $W/presentations/zz_probe.go,
# $W/zzprobe{,2,3}/main.go, $W/webui/src/presentations/zzProbe.test.tsx
bash $S/setup.sh $S $S/diagrams.json
cd $W && go build -o $S/probe ./zzprobe && go build -o $S/gx .
```

Runs:

```bash
for h in real five; do D=$S/$h/.local/share/gx/docs; "$S/probe" "$D" "$D/gx/gx-marketing/slides.json" 10; done
bash $S/stale.sh $S
cd $W && go run ./zzprobe2 $S
cd $W && for f in "$HOME/.local/share/gx/docs/gx/gx-marketing/slides.json" "$S/five.json"; do go run ./zzprobe3 "$f"; done
pnpm --dir $W/webui exec vitest run src/presentations/zzProbe.test.tsx --silent=false --disableConsoleIntercept
```

`probe`, `zzprobe2` and `zzprobe3` ran with the real `HOME`. They touched only scratch copies (`zzprobe3`
only reads), but `Save` leaves its empty lock files under `~/.local/state/gx/locks`.

`$S/diagrams.json`:

```json
[
  "flowchart LR\n  I[Idea] --> D[Design]\n  D --> S[Spec]\n  S --> T[Tickets]\n  T --> Q[Queue]\n  Q --> M[Merged]",
  "flowchart TD\n  A[Ticket is ready] --> B[Agent works in a worktree]\n  B --> C{Question?}\n  C -->|yes| P[A person answers]\n  P --> B\n  C -->|no| M[gx merges the commits]",
  "flowchart TD\n  A[Ask] --> B[Plan]\n  B --> C[Design]\n  C --> D{Agreed?}\n  D -->|no| B\n  D -->|yes| E[Tickets]\n  E --> F[Queue]\n  F --> G[Agent]\n  G --> H[Tests]\n  H --> I{Green?}\n  I -->|no| G\n  I -->|yes| J[Review]\n  J --> K[Merge]\n  K --> L[Verify]\n  L --> M[Done]",
  "sequenceDiagram\n  participant P as Person\n  participant W as gx web\n  participant S as Server\n  participant A as Agent\n  P->>W: Edit a slide\n  W->>S: Save with a revision\n  S-->>W: Saved\n  S->>W: Changed event\n  A->>S: Save with an old revision\n  S-->>A: Refused\n  A->>S: Show\n  S-->>A: New JSON",
  "stateDiagram-v2\n  [*] --> Open\n  Open --> Claimed\n  Claimed --> Paused\n  Paused --> Claimed\n  Claimed --> Done\n  Done --> [*]"
]
```

`$S/setup.sh`:

```bash
#!/usr/bin/env bash
# usage: setup.sh <scratch-dir> <diagrams.json>
# Makes a scratch HOME with copies of the docs repo: the real deck, and the same deck
# with 5 diagram slides added. The real docs folder is only read.
set -euo pipefail
S=$1
for h in real five cli; do
  data=$S/$h/.local/share/gx
  mkdir -p "$data/tickets/gx"
  jq -n '{name: "gx"}' >"$data/tickets/gx/project.json"
  rm -rf "$data/docs"
  cp -Rp "$HOME/.local/share/gx/docs" "$data/docs"
done
deck=$S/five/.local/share/gx/docs/gx/gx-marketing/slides.json
jq --slurpfile d "$2" '.slides += [$d[0] | to_entries[] | {id: "diag-\(.key)", layout: "content",
  title: "Diagram \(.key + 1)", columns: [[{id: "diagpart-\(.key)", type: "diagram", source: .value}]]}]' \
  "$deck" >"$S/five.json"
cp "$S/five.json" "$deck"
```

`$S/stale.sh`:

```bash
#!/usr/bin/env bash
# usage: stale.sh <scratch-dir>   (needs setup.sh and the built gx)
# env -i: no live server, config or store can be reached from the scratch HOME.
set -uo pipefail
S=$1
gx() { env -i HOME="$S/cli" PATH="$PATH" "$S/gx" "$@"; }
name=gx:gx-marketing

echo "--- Agent reads"
gx presentations show $name >"$S/agent.json" 2>"$S/agent.rev"
cat "$S/agent.rev"
base=$(awk '{print $2}' "$S/agent.rev")

echo "--- Person changes by hand (a second writer saves with the same base)"
jq '.slides[1].title = "Changed by the Person"' "$S/agent.json" >"$S/person.json"
gx presentations save $name "$S/person.json" --base "$base"
echo "exit=$?"

echo "--- Agent saves with its old base"
jq '.slides[2].title = "Changed by the Agent"' "$S/agent.json" >"$S/agent-new.json"
gx presentations save $name "$S/agent-new.json" --base "$base"
echo "exit=$?"

echo "--- Titles on disk"
jq -r '.slides[1,2].title' "$S/cli/.local/share/gx/docs/gx/gx-marketing/slides.json"

echo "--- Direct edit of the file also moves the revision"
gx presentations show $name >"$S/agent.json" 2>"$S/agent.rev"
base=$(awk '{print $2}' "$S/agent.rev")
file=$S/cli/.local/share/gx/docs/gx/gx-marketing/slides.json
echo >>"$file"
gx presentations save $name "$S/agent.json" --base "$base"
echo "exit=$?"
```

`$W/presentations/zz_probe.go`:

```go
// Throwaway probe: the time of each step of Save. Not committed.
package presentations

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/dop251/goja"
	"github.com/elentok/gx/fsutil"
)

// Probe runs n timed rounds of every step of Save on the presentation at path.
func Probe(path string, n int, commit func() error) error {
	steps := map[string][]time.Duration{}
	var order []string
	timed := func(name string, f func() error) error {
		start := time.Now()
		err := f()
		if _, ok := steps[name]; !ok {
			order = append(order, name)
		}
		steps[name] = append(steps[name], time.Since(start))
		return err
	}
	for i := range n {
		data, err := Read(path)
		if err != nil {
			return err
		}
		var p *Presentation
		if err := timed("parse", func() (err error) { p, err = Parse(data); return }); err != nil {
			return err
		}
		if err := timed("images", func() error { return p.checkImages(path) }); err != nil {
			return err
		}
		if err := timed("diagrams (writeChecker.check)", func() error {
			warnings, err := writeChecker.check(p)
			if len(warnings) > 0 {
				fmt.Println("diagram warnings:", warnings)
			}
			return err
		}); err != nil {
			return err
		}
		var encoded []byte
		if err := timed("encode+warnings", func() (err error) {
			encoded, err = p.Encode()
			_ = p.Warnings()
			return
		}); err != nil {
			return err
		}
		if err := timed("lock+read+revision+atomic write", func() error {
			unlock, err := lock(path)
			if err != nil {
				return err
			}
			defer unlock()
			current, err := Read(path)
			if err != nil {
				return err
			}
			_ = Revision(current)
			return fsutil.WriteFileAtomic(path, encoded)
		}); err != nil {
			return err
		}
		// A real change, so that the commit has something to do.
		p.Title = fmt.Sprintf("Probe title %d", i)
		changed, err := p.Encode()
		if err != nil {
			return err
		}
		current, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := timed("Save (whole)", func() error {
			_, err := Save(path, changed, Revision(current))
			return err
		}); err != nil {
			return err
		}
		if err := timed("commit of the docs repo (Loop.Flush)", commit); err != nil {
			return err
		}
		if err := timed("Flush with nothing to commit", commit); err != nil {
			return err
		}
	}
	// The diagram check again, split into its parts.
	data, err := Read(path)
	if err != nil {
		return err
	}
	p, err := Parse(data)
	if err != nil {
		return err
	}
	for range n {
		var program *goja.Program
		index := 0
		for _, c := range p.components() {
			if c.Type != "diagram" {
				continue
			}
			index++
			d := drawer{diagramChecker: writeChecker}
			if program == nil {
				if err := timed("  compile pele (once per save)", func() (err error) {
					program, err = goja.Compile("pele", d.script, false)
					return
				}); err != nil {
					return err
				}
				d.program = program
				if err := timed("  load pele + first diagram", func() error {
					refusal, fault := d.draw(c.Source)
					if refusal != "" {
						return fmt.Errorf("%s", refusal)
					}
					return fault
				}); err != nil {
					return err
				}
			}
			d.program = program
			// Two draws: the first of this drawer loads pele, the second only draws.
			if _, fault := d.draw(c.Source); fault != nil {
				return fault
			}
			if err := timed(fmt.Sprintf("  draw only, diagram %d", index), func() error {
				_, fault := d.draw(c.Source)
				return fault
			}); err != nil {
				return err
			}
		}
	}
	for _, name := range order {
		t := slices.Clone(steps[name])
		slices.Sort(t)
		ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
		fmt.Printf("%-42s n=%d min=%.2fms median=%.2fms max=%.2fms\n", name, len(t), ms(t[0]), ms(t[len(t)/2]), ms(t[len(t)-1]))
	}
	return nil
}
```

`$W/zzprobe/main.go`:

```go
// Throwaway probe. Not committed. usage: probe <docs-copy> <slides.json> <runs>
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/storecommit"
)

func main() {
	n, err := strconv.Atoi(os.Args[3])
	check(err)
	loop, err := storecommit.Start(os.Args[1], time.Hour)
	check(err)
	defer loop.Stop()
	// What is in the copy before the first run goes into one commit.
	check(loop.Flush())
	check(presentations.Probe(os.Args[2], n, loop.Flush))
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

`$W/zzprobe2/main.go`:

```go
// Throwaway probe: files that View shows and Save refuses. Not committed.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/presentations"
)

const good = `{"version":1,"title":"T","slides":[{"layout":"opening","title":"A"}]}`

func part(component string) string {
	return `{"version":1,"title":"T","slides":[{"layout":"content","title":"A","columns":[[` + component + `]]}]}`
}

var cases = [][2]string{
	{"control: a good file", good},
	{"no presentation title", `{"version":1,"slides":[{"layout":"opening","title":"A"}]}`},
	{"unknown top field", `{"version":1,"title":"T","theme":"x","slides":[{"layout":"opening","title":"A"}]}`},
	{"unknown slide field", `{"version":1,"title":"T","slides":[{"layout":"opening","title":"A","notes":"n"}]}`},
	{"columns on an opening slide", `{"version":1,"title":"T","slides":[{"layout":"opening","title":"A","columns":[]}]}`},
	{"bad id", `{"version":1,"title":"T","slides":[{"id":"S_1","layout":"opening","title":"A"}]}`},
	{"duplicate id", `{"version":1,"title":"T","slides":[{"id":"a","layout":"opening","title":"A"},{"id":"a","layout":"opening","title":"B"}]}`},
	{"empty column", `{"version":1,"title":"T","slides":[{"layout":"content","title":"A","columns":[[]]}]}`},
	{"unknown part type", part(`{"type":"quote","text":"q"}`)},
	{"unknown part field", part(`{"type":"text","text":"q","color":"red"}`)},
	{"two paragraphs in one text", part(`{"type":"text","text":"a\n\nb"}`)},
	{"link that is not http", part(`{"type":"text","text":"[a](file:///x)"}`)},
	{"empty list item", part(`{"type":"list","items":["a",""]}`)},
	{"4 cards", part(`{"type":"cards","cards":[{"title":"a","text":"a"},{"title":"b","text":"b"},{"title":"c","text":"c"},{"title":"d","text":"d"}]}`)},
	{"1-column table", part(`{"type":"table","head":["a"],"rows":[["b"]]}`)},
	{"ragged table row", part(`{"type":"table","head":["a","b"],"rows":[["c"]]}`)},
	{"diagram that cannot be drawn", part(`{"type":"diagram","source":"flowchart TD\n  A[Tag -->"}`)},
	{"image file is gone", part(`{"type":"image","src":"img-1-00000000.png","alt":"a"}`)},
}

func main() {
	dir, err := os.MkdirTemp(os.Args[1], "view")
	if err != nil {
		panic(err)
	}
	for i, c := range cases {
		path := filepath.Join(dir, fmt.Sprint(i), "slides.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			panic(err)
		}
		if err := os.WriteFile(path, []byte(c[1]), 0o644); err != nil {
			panic(err)
		}
		_, slides, reason := presentations.View([]byte(c[1]), func(string) bool { return false })
		shown := "shown"
		if reason != "" {
			shown = "NOT shown: " + reason
		}
		for _, s := range slides {
			for _, col := range s.Columns {
				for _, p := range col {
					if p.Problem != "" {
						shown = "shown, part marked " + string(p.Problem)
					}
				}
			}
		}
		_, err := presentations.Save(path, []byte(c[1]), presentations.Revision([]byte(c[1])))
		saved := "saved"
		if err != nil {
			saved = "refused: " + strings.ReplaceAll(err.Error(), "\n", " ")
		}
		fmt.Printf("%s | %s | %s\n", c[0], shown, saved)
	}
}
```

`$W/zzprobe3/main.go`:

```go
// Throwaway probe: is the page's form of a presentation the whole file? Not committed.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"github.com/elentok/gx/presentations"
	wirelist "github.com/elentok/gx/server/wire/presentationlist"
)

func main() {
	original, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	title, slides, reason := presentations.View(original, func(string) bool { return true })
	sent, err := json.Marshal(struct {
		Version int                          `json:"version"`
		Title   string                       `json:"title"`
		Slides  []wirelist.PresentationSlide `json:"slides"`
	}{1, title, slides})
	if err != nil {
		panic(err)
	}
	p, err := presentations.Parse(sent)
	if err != nil {
		panic(err)
	}
	encoded, err := p.Encode()
	if err != nil {
		panic(err)
	}
	fmt.Printf("reason=%q file=%d bytes, request=%d bytes, same after Encode=%t\n",
		reason, len(original), len(sent), bytes.Equal(original, encoded))
}
```

`$W/webui/src/presentations/zzProbe.test.tsx`:

```tsx
// @vitest-environment jsdom
// Throwaway probe: what the page does when the change event follows a save.
import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { MemoryRouter, Route, Routes } from "react-router"
import { afterEach, test } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import {
  EventPresentationChanged,
  type Presentation,
  type PresentationSlide,
} from "../generated/presentationlist"
import { renderThemed } from "../ui/render"
import { PresentationPage } from "./PresentationPage"

const slide = (n: number): PresentationSlide => ({
  id: `s${n}`,
  layout: "content",
  title: `Slide ${n}`,
  columns: [[{ id: `p${n}`, type: "text", text: `Text ${n}` }]],
})
const [s1, s2, s3] = [slide(1), slide(2), slide(3)]
const deck: Presentation = {
  address: "gx:epic",
  project: "gx",
  title: "Deck",
  updated_at: new Date().toISOString(),
  reason: "",
  slides: [s1, s2, s3],
}

afterEach(() => {
  cleanup()
  sessionStorage.clear()
})

const edit = (s: PresentationSlide) => ({ ...s, title: `${s.title} edited` })

const cases: [string, number, number | undefined, PresentationSlide[]][] = [
  // name, slide on screen (1-based), slide to move to before the event, slides after the save
  ["edit the shown slide", 2, undefined, [s1, edit(s2), s3]],
  ["edit a slide, then leave it before the event", 2, 3, [s1, edit(s2), s3]],
  ["move the shown slide down", 2, undefined, [s1, s3, s2]],
  ["move another slide", 1, undefined, [s1, s3, s2]],
  ["delete the shown slide", 2, undefined, [s1, s3]],
  ["delete another slide", 1, undefined, [s1, s3]],
  ["no change at all", 2, undefined, [s1, s2, s3]],
]

async function run(on: number, moveTo: number | undefined, versions: PresentationSlide[][]) {
  let fetches = 0
  let next = deck
  let emit = () => {}
  const state = { tick: 0, connected: true } as unknown as ConnectionState
  const conn = {
    subscribe: () => () => {},
    getState: () => state,
    onEvent: (f: (address: string | undefined, type: string) => void) => {
      emit = () => f(deck.address, EventPresentationChanged)
      return () => {}
    },
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      <MemoryRouter initialEntries={[`/presentations/gx:epic?n=${on}`]}>
        <Routes>
          <Route
            path="/presentations/:address"
            element={
              <PresentationPage
                fetchPresentation={async () => {
                  fetches++
                  return structuredClone(next)
                }}
              />
            }
          />
        </Routes>
      </MemoryRouter>
    </ConnectionContext.Provider>,
  )
  await screen.findByTestId("slide-counter")
  await act(async () => {})
  const frame = () => document.querySelector('[data-mock-part^="slide-"]')!.firstElementChild
  const part = () => document.querySelector('[data-testid="slide-column"]')?.firstElementChild
  if (moveTo) {
    fireEvent.click(screen.getByRole("button", { name: /^Next slide/ }))
    await act(async () => {})
  }
  const out: string[] = []
  for (const slides of versions) {
    const [frameBefore, partBefore, before] = [frame(), part(), fetches]
    next = { ...deck, slides, updated_at: new Date().toISOString() }
    await act(async () => emit())
    await act(async () => {})
    const button = screen.queryByRole("button", { name: /changed →$/ })?.textContent
    out.push(
      `fetches=${fetches - before} counter="${screen.getByTestId("slide-counter").textContent}"` +
        ` button=${button ? `"${button}"` : "none"}` +
        ` slideRemounted=${frame() !== frameBefore} partRemounted=${part() !== partBefore}`,
    )
  }
  return out
}

for (const [name, on, moveTo, slides] of cases)
  test(name, async () => {
    process.stdout.write(`PROBE ${name}: ${await run(on, moveTo, [slides])}\n`)
  })

test("delete the shown slide, then undo", async () => {
  const out = await run(2, undefined, [[s1, s3], deck.slides])
  process.stdout.write(`PROBE delete then undo: ${out.join(" | ")}\n`)
})

test("delete another slide, then undo", async () => {
  const out = await run(1, undefined, [[s1, s3], deck.slides])
  process.stdout.write(`PROBE delete other then undo: ${out.join(" | ")}\n`)
})
```
