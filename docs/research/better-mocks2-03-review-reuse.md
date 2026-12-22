# What a grouped mock review can reuse

Ticket `gx:better-mocks2/03`. Source reading at `eb867451f`, plus read-only counts of files on this
machine. No fixture or browser run. Each statement is **confirmed** (file:line, command output or
ticket address) unless it says **inferred**.

## Short answers

- **Images:** the viewer, its zoom/pan maths and the image routes can be reused. The viewer shows
  **one** image at a time, full screen. It cannot show two with a shared zoom and pan today.
- **Screenshots:** gx keeps **no** mock or built PNG. A result line stores no path and no copy. The
  PNGs live in the agent's session scratch folder under `/private/tmp`. They are small.
- **Questions:** a card has text, 2 to 6 options and `http(s)` links, no image field. A ticket holds
  one open question. Nothing keeps a partly answered group on the server.
- **Epic end:** code review, verify rounds, then merge and retro. No step waits for the Person.
  "Awaiting merge" can hold a finished epic without a paused ticket, but the gx project merges
  automatically, so it does not happen today. There is **no** review-pending state.
- **Gates:** two pieces of code refuse on an unapproved `fail`: the finish guard (implement and fix
  tickets) and the verify mock gate. Both use "fresh pass, or fail with every difference approved".
  A recorded difference is already written down; what is missing is a rule that accepts it as
  deferred, its pictures, and a place that collects it for the review.

## Images

### Viewer

- `webui/src/design/ImageViewer.tsx:21` takes `images`, a `source(image) => URL` function, `start`,
  `mode` (`readOnly` exists) and `fileName`. Any same-origin URL works as a source.
- It is used by chat, composer, draft, next-prompt and map pages (`ChatCore.tsx`,
  `ComposerImages.tsx`, `DraftImages.tsx`, `NextPromptStrip.tsx`, `map/MapPage.tsx`).
- It is a full-screen black `Modal`, not an inline view. It has arrows, swipe, a filmstrip,
  wheel/pinch/drag/double-tap zoom and keys `+ - 0 1`.
- Images are typed `SessionChatImage`; one with no `id` or with `placeholder` draws a placeholder box.
- `useZoomPan.ts` holds one `zoomed` view, one `natural` size and one `stage` size for one stage
  element. `viewerGeometry.ts` is pure functions (`fitView`, `zoomAt`, `clampPan`, `toggleView`).

### Two images with the same zoom and pan

Not supported: the viewer renders one `<img>` and each step calls `reset()`. To support it:

- the view state must be shared by two panes (or two images in one stage);
- the two natural sizes can differ. Of 338 mock/built pairs of picker states still on disk, 278 had
  equal pixel sizes and 60 did not (example: 286x36 mock, 298x42 built), so shared `scale, x, y`
  needs an alignment rule;
- for an **inline** view, `useZoomPan` today cancels every wheel event over the stage
  (`useZoomPan.ts`, `preventDefault` in `onWheel`) and the stage sets `touchAction: "none"`, so it
  would stop the page from scrolling (inferred from the code, not tried).

### Serving routes

| Route | Serves | Reusable for a review |
| --- | --- | --- |
| `GET /v1/designs/images`, `/v1/designs/images/read` (`server/designs/routes.go:90-97`) | a **map** epic's `images/` folder, live or archived (`draftroutes.go:236-269`) | no, map epics only |
| `GET /v1/sessions/images` (`server/sessions/prompt/routes.go:78`) | a session's Prompt images, in its state dir | tied to a session |
| `GET /v1/designs/drafts/images`, `/v1/agents/drafts/images` | draft attachments | tied to a draft |
| `GET /v1/files/<absolute path>` (`server/hostedfiles/hostedfiles.go:60`) | any file under a project worktree, the ticket store, `/tmp`, `/private/tmp`, `$TMPDIR` or an added root | yes, today |

- `server/imagestore` is the shared folder store: PNG, JPEG, GIF, WebP, max 20 MB, gx-made names,
  `Cache-Control: immutable`.
- The hosted-file checker denies gx's own folders, and the data dir **except** the ticket store
  (`server/files/check.go:31-34`, `denychecker.go:19-31`). A temp file must belong to the gx user.

## Screenshots

### Where they are

- `gx mock shot` writes `<state>-mock.png` and `<state>-<part>-mock.png` into any `--out` folder
  (`cmd/mock/shot.go`). The skill tells the agent to use its scratchpad
  (`skills/gx-ui-check/MOCK-CHECK.md`, step 3), and to name the built shot `...-built.png` (step 6).
- `gx tickets mock add --verdict pass` needs two PNGs and only checks them
  (`tickets/mockresults/add.go:135-155`). A `fail` needs no PNG at all (`add.go:97-100`).
- The result line has eight fields: mock file, state, width, part, verdict, tree binding, mock hash,
  note (`tickets/mockresults/record.go`, `Result.Line`, `ParseLine` at `:48`). No image reference.
- So `gx:model-select-impl` has 771 result lines (503 pass, 268 fail) in 86 tickets, and no stored
  picture for any of them. Its tickets and run log name only two PNG paths.

### Do they survive?

- They are **not** in the worktree. gx removes iteration worktrees
  (`ralphloop/worktree/worktree.go:66`); the scratch folder is outside them.
- gx does not copy or delete them (no such code in `mockresults`, `mockgate`, `server/cleanup`).
  They last as long as the OS and Claude Code keep `/private/tmp`. macOS runs
  `com.apple.tmp_cleaner` daily; its age rule was not checked.
- On this machine today, files named `*-mock.png` / `*-built.png` still exist (5768). This is luck,
  not storage: no ticket line says which file belongs to which result.
- The mock side can be shot again from the stored mock (`gx mock shot`, needs a browser session).
  The built side needs a fixture run of a build of that code.

### Sizes

| Set | Count | Median | 90th pct | Max | Total |
| --- | --- | --- | --- | --- | --- |
| all mock/built PNGs on disk | 5768 | 4 KB | 35 KB | 315 KB | 71 MB |
| picker states only | 1030 | 2 KB | 20 KB | 32 KB | 7 MB |

The stored picker mock itself is 3.9 MB of HTML.

### What store could keep them until the merge

| Store | Survives worktree and scratch | Web can serve it today | Catch |
| --- | --- | --- | --- |
| a folder in the epic, in the ticket store | yes | yes, `/v1/files/` | the store is a git repo and already tracks `model-select/images/*.png`, so binaries can enter history (which command commits them was not checked). Archiving moves the folder, so absolute paths would break |
| gx data dir outside the ticket store | yes | no, denied | needs its own route and cleanup |
| session images | only while the session's state dir lives (inferred) | yes | tied to one session, not an epic |

In every case `mock add` must copy the PNGs itself and the line, or a side file, must point to them.

## Questions

### What a card can hold

`tickets/ticketlog/question.go`:

- `## Question` summary line (max 120 characters) and free markdown detail; a `## Handoff` is
  required (`server/ticketops/ask.go`).
- One `gx-question` block with keys `type` (`yes-no`, `options`, `text`), `yes`, `no`, `options`
  (2 to 6, each `id`, `label`, `consequence`), `recommended`, `links`, `difference`, `unit`, `fork`.
  Unknown keys are refused.
- `links` need a label and an `http://` or `https://` URL (`checkLinks`). A relative gx URL is
  refused.
- No image key, and an option has no image. The web card draws context, title, markdown body, link
  chips, options, "Huh?" and a note (`webui/src/ui/question-sheet/Question.tsx`).
- The body is rendered by `Markdown` without `files`, so `![x](/v1/files/...)` in the detail text
  would draw a plain `<img>` with no zoom (**inferred** from `Markdown.tsx:183-224`; not tried). An
  option "preview" is monospace text only (`PreviewPane.tsx`).
- `difference` names **one** `state | part | property`. An approving answer approves exactly that
  one and is then used up (`mockapprovals/answer.go:117`, `ErrUsed` at `:108`). A `no` blocks asking
  the same key again (`CheckAsk`, `ErrDeclined`). Only web or TUI answers count.
- The other approval path cites a done ticket or a spec heading, for a ticket with no running agent
  (`server/ticketops/block.go`, `approveMock`).

### How a group of answers is saved

| Surface | Several questions at once | Partial answers |
| --- | --- | --- |
| Ticket question (`ticket/AnswerForm.tsx`) | no: one open question per ticket (`ask.go:37-46`) | the unsent pick is in browser memory only; a reload clears it (`ticket/draft.ts`, `keyedStore.ts`) |
| Session round: Design and stepped pages | yes, a sheet of cards | `localStorage`, one entry per session and round; survives a reload, not another device (`design/roundDraft.ts`, `drafts.ts`). Submit needs all answered (`question-sheet/round.ts:83`) |

So no surface keeps a partly answered round **on the server**. Each answered ticket question is kept,
because it is its own `pause.answer` log line (`server/ticketops/answer.go`). The review shape
decided on the map (answer per group, stop, come back) needs a server record per group.

## Epic end

### Steps between the last verify and the merge

1. A `code-review` ticket waits on every non-verify ticket (`tickets/status.go:289-325`); it is made
   by `gx tickets ensure-code-review` or `tickets/readyepic`. It opens fix tickets as children
   (`tickets/typedticket/typedticket.go:122-130`).
2. `verify` part tickets wait on the code review, then a collect ticket (`status.go:330`). A
   finding opens fix tickets and `Round: N+1` (`skills/gx-verify-epic/collect-and-lone.md`, step 6).
3. When every ticket is done, `CompleteRootIfDone` merges (`server/merge/epicmerge_root.go:36-60`,
   decision at `:195-260`). A branch that is not a fast-forward gets a `merge` ticket, at most 3
   (`server/merge/mergefork.go:18`).
4. The retro is submitted at the first completion, merged or not
   (`epicmerge_root.go:178-183`, `:337`).

**Person-only checks** are bullets in the epic's `## Person-only checks` section
(`skills/gx-to-tickets/SKILL.md:190-192`, `gx-verify-epic/SKILL.md:148-156`). No code reads them as
a gate: the heading appears only in the section list (`tickets/schema/verified.go:16,25`). The epic
page shows `## Summary` only (`server/epics/epicdetail.go:340`); no web code names the section.

### Where an epic can wait for the Person without a paused ticket

| Mechanism | Code | What the Person sees | Holds at the end, before merge? |
| --- | --- | --- | --- |
| Awaiting merge: auto-merge off (project `auto-ff-merge`, or epic `auto_merge`) | `server/epics/epicsummary.go:286`, `epicneeds.go:99-108`, `epicmerge_root.go:218` | "Needs you" card, pill "Awaiting merge", "Auto-merge is off for X", Merge button; Merge on the epic page (`webui/src/epic/EpicPage.tsx:315`) | yes |
| Awaiting merge: the Person removed the epic from the queue | `epicneeds.go:94-98`, `epicmerge_root.go:218` | card with a Merge button, no pill | yes, but gx does not queue a removed epic's tickets by itself (`server/queue/queue.go:315-330`, `AddUnlessRemoved`) |
| PR delivery: Awaiting PR, PR open | `server/epics/epicpr.go:29-70` | Create PR, Mark as merged, merge on GitHub | yes, `pr` projects only; gx is not one |
| Merge block (needs rebase, dirty trunk, trunk missing, merge error) | `epicdetail.go:206-208` | "Paused / Merge blocked" with buttons | only on a failure; ADR 0042 counts it as a pause |
| Draft epic | `server/wire/queue.go:156` | draft | no, before the start |
| Judge questions on follow-ups | `server/judgequestions.go`, `server/judges/asking.go` | notice "a Judge asks a question", Follow-ups page | no, not tied to an epic |

Waits that are not for the Person: the trunk-conflict hold (`epicmerge_root.go:73-81`), Waiting on
epic, and a running rebase.

**There is no mechanism that holds an epic for a review.** Facts that matter for adding one:

- The gx project has `"auto-ff-merge": true` in its `project.json`, so a finished gx epic merges at
  once.
- No CLI or web code sets an epic's `auto_merge`; code only reads it (`tickets/loader.go:421`).
- Merge is one button for the whole epic and checks no mock state (`server/merge/epicmerge.go`).
- "Awaiting merge" is reached after the root leaves the queue. Fix tickets for rejected groups would
  need the epic queued again (**inferred** from `epicmerge_root.go:257`).
- The retro runs before such a review would (step 4).

## Gates

### Who refuses what

| Gate | Code | Applies to | Refuses |
| --- | --- | --- | --- |
| Finish guard | `cmd/tickets/tickets_finish_guard.go:76-81` → `mockresults.Unsettled` (`unsettled.go`) | `gx tickets set --iteration-status finished` for a ticket with `## Mock check` units | a listed state with no result, a stale one, `unchecked`, or a `fail` with an unapproved difference. No worktree also refuses. It writes nothing and never pauses |
| Verify mock gate | `ralphloop/mockgate/gate.go:62-125`, `read.go`; called from `ralphloop/finish.go:89,403` | a collect or lone verify ticket | the same per row. It reads results only from itself and its verify parts; implement results never count |
| Finish block cap | `ralphloop/finish.go:95-96`, `:353` | the gate above | after 2 blocks, the third `finished` returns an error (what the person then sees was not traced) |
| Units checked | `finish.go:360-393` | any verify ticket | a unit with no `## Verified` entry at HEAD. Any verdict counts, `fail` too (`tickets/schema/verified.go:50`) |
| Fork progress | `tickets/forkprogress/forkprogress.go:66-90` | forking a ticket that inherited mock states | a second link in a row that settled none, until the Person answers |
| Hand-over | `tickets/mockhandover` | moving a state to a later ticket | a settled state, a non-open or unrelated target |
| Pass evidence | `add.go:135-155` | `mock add --verdict pass` | missing or blank PNGs, stale web build |

Two ways already let a ticket end with open differences: `mockgate` skips when the finishing ticket
opened a child (`gate.go:64`), and a hand-over marks a state as settled in the source ticket
(`unsettled.go`, `HandedStates`).

### What would have to change so differences are written down and the ticket finishes

- **The settle rule** (`PartSettled`, `unsettled.go:110`; `partReason`, `gate.go:88`): accept a fresh
  `fail` as deferred to the review. Both places hold their own copy of the rule and both must change.
  Whether `unchecked`, "no result" and stale also pass is a design question.
- **Pictures:** require and copy the two PNGs for a `fail` (today only `pass` takes them), at record
  time.
- **A record the review can read:** `fail` notes are only `<part> <property>` lines
  (`add.go:158-175`). They hold no values, cause, group, or repair proof.
- **Staleness:** a result is bound to the `webui/src` tree id and the mock hash. Any later web change,
  or a mock repair, makes it stale. An epic-end list must be re-shot at the final tree, or must
  accept older results.
- **Carry to the epic end:** implement results stay on their own ticket and the verify gate ignores
  them. Something must collect them.
- **Answers:** one answer must be able to approve or reject a group, and the answers must be stored
  outside a paused ticket.
- **Merge:** a hold until the review is done (see Epic end).
- **Also affected:** `UnsettledCount` (context note, `cmd/agent/agent_context_note.go:127`),
  `UnsettledKeys` (hand-over, fork), `schema.MockRowVerdict` (`tickets/schema/results.go:178`).
- **Skill and spec text** that orders the opposite: `gx-implement` (refused while unsettled),
  `gx-verify-epic` ("Any other difference is a finding with a fix ticket", "run `gx tickets ask`",
  "Clean round: every Mock row is `pass` or an approved `fail`"), `MOCK-CHECK.md`,
  `docs/specs/mock-check-gate.md`.

## Not checked

- No browser run: the inline zoom behaviour and markdown images in a question card are inferred.
- What the web shows after the verify finish-block cap is spent.
- Which command commits files in the ticket store, and whether new PNGs would be committed.
- The age rule of macOS's temp cleaner.

## Probe commands

Read-only. `TMP` is Claude Code's temp root for this user, `OUT` an empty scratch folder, `ROOT`
the project's `gx tickets root`.

```bash
TMP=/private/tmp/claude-$(id -u)
ROOT=$(gx tickets root)
OUT=<scratch folder>

# result lines and verdicts of the build epic
rg -l "Mock results" $ROOT/model-select-impl/issues | wc -l
rg -o "^- [^|]*\| [^|]*\| [^|]*\| [^|]*\| (pass|fail|unchecked) \|" $ROOT/model-select-impl/issues \
  --no-filename | awk -F'|' '{print $5}' | sort | uniq -c

# PNGs still on disk
fd -u -e png -t f . $TMP | rg "(mock|built)\.png$" > $OUT/pngs.txt
du -cb $(cat $OUT/pngs.txt) | sort -n | awk '{a[NR]=$1} END {n=NR-1;
  print "files="n, "min="a[1], "median="a[int(n/2)], "p90="a[int(n*0.9)], "max="a[n], "total="a[NR]}'
rg "(model-picker|picker-filter|latest-model|effort)[^/]*-(mock|built)\.png$" $OUT/pngs.txt > $OUT/picker.txt

python3 -I $OUT/sizes.py $OUT/picker.txt

# does the ticket store track images
git -C ~/.local/share/gx/tickets ls-files gx/model-select/images gx/model-select/mocks
```

`sizes.py`:

```python
import os, struct, sys

files = set(l.strip() for l in open(sys.argv[1]))

def dim(p):
    with open(p, "rb") as f:
        return struct.unpack(">II", f.read(24)[16:24])

sizes = sorted(os.path.getsize(p) for p in files)
print(len(sizes), "median", sizes[len(sizes) // 2], "p90", sizes[int(len(sizes) * 0.9)],
      "max", sizes[-1], "total", sum(sizes))

same = differ = 0
for p in sorted(files):
    if not p.endswith("-mock.png"):
        continue
    built = p[: -len("-mock.png")] + "-built.png"
    if built in files:
        if dim(p) == dim(built):
            same += 1
        else:
            differ += 1
print("same", same, "differ", differ)
```
