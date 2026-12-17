# Marketing scenario 01: sidebar queued rows

Question (gx:marketing-scenario/01): can a gxfixture scenario show a "Queued #N" epic row in the web
sidebar, next to running epics, for `billing-page-polish` (acme-web) and `offline-cache` (acme-mobile)?

Answer: yes. Seed one running epic and one queued epic per project, set `"max-agents":1` for that project
through `ProjectExtra`, set `Hold: true`, and queue the running epic first. The `default-harness`
scenario already does exactly this for project `demo`, and a real run showed "Queued #2" beside a running epic.

## What makes a card read "Queued #N"

- State: `epicListState` (`server/epics/epiclist.go:33-53`) returns `EpicListQueued` when the loop state
  is Waiting (or waiting-on-epic) or finished, and the epic holds a queue item (`queued`). A queueable
  epic with no queue item is `Ready` ("Not started"). A started epic takes its loop state (Running ...).
- Words: `loopStatusWords` (`server/epics/epiccard.go:51-52`) gives `fmt.Sprintf("Queued #%d", position)`.
- Section: `loopCardSection` puts Queued in `SectionImplementing` (`epiccard.go:27`); sort puts running
  first, then queued by slot (`implementingRank`, `epiccard.go:212-221, 264-266`).
- Sidebar: `cardStatus` (`webui/src/workspaces/sidebarModel.ts:298-303`) checks in this order: Needs you
  section, then `waiting_on_epic` ("Waiting"), then `isLive` (working word, tone running), else the
  server's `status_words`. A queued row is not working, so it shows `status_words`: "Queued #N".
- Slot number: `newQueueIndex` (`epiccard.go:150-166`) numbers queue roots 1-based in queue order. A
  running epic still holds a queue item, so it takes a slot. A queued epic behind one running epic reads
  "Queued #2", never "#1". The N is global to the queue, not per project (the judge shape showed "Queued #4").
- Time on the card: for a queued row the card time is the earliest enqueue time (`cardTimeFor`,
  `epiccard.go:191-195`), shown as elapsed ("<1m").

## Does a queued epic stay queued next to a running epic in the same project?

Only when a cap holds it. Without a cap the scheduler claims it as soon as a slot is free.

- Per-project cap: `max-agents` in `project.json` (`server/sched/claim.go:412-426`, `ProjectAtCap`; read
  on every decision, absent or <= 0 means no cap). The default global cap is 4 (`config/execution_queue.go:11`),
  so two epics in one project both run without a project cap.
- Fixture: `ProjectExtra` writes raw `project.json` members per project (`testutil/gxfixture/seed.go:273,293`,
  `spec.go:143-144`). The value is `,"max-agents":1`. Existing uses: `default-harness`
  (`spec/agents.go:56-68`), `rate-limited` (`catalog/scenarios.go:516`), `spend-limit`.
- Note: `ProjectExtra[project]` is applied in the loop over `sc.Epics`, so each project that needs the cap
  must own at least one epic (the marketing projects do).
- Alternative: global `execution-queue.max-agents=N` through `Scenario.Config` (used by `judge`,
  `judgeseed.go:168`). It cannot give a per-project result for two projects and is less direct. Prefer
  `ProjectExtra` per project: it puts the rule where the project owns it and reads the same as `default-harness`.
- Hold: running tickets stay running only while their fake worker is held. `Hold: true` gives a 1h hold
  (`seed.go:85-88`); without it the hold is 30s and the running epic would finish and free the slot.
- The card shows the reason too: the running fixture's queued card showed "Waiting for a slot: project cap 1/1"
  (`VerdictConcurrencyCap`, `webui/src/verdict.tsx:41`). That line is on the Epics page card, not in the sidebar.
- Queue order matters: the running epic must be listed first in `Scenario.Queue`, so it claims the single slot.

## A queued epic that waits on another epic reads "Waiting", not "Queued"

An epic whose own `blocked_by` names an unreleased epic gets `waiting_on_epic` (`server/epics/epicblockers.go:108-116`),
and `cardStatus` returns "Waiting" (tone muted, title "Waiting on X and N more") before it reaches `status_words`.
Seen live in `epic-waiting`: queued or not, such epics read "Waiting". Do not use `blocked_by` between the
two marketing epics.

## Ticket 04 of oauth-groundwork ("Queued, blocked by 03")

It does not show "Queued" anywhere. Tickets have no queued status word.

- Epic page rows use the ticket's rendered status: `blocked` (and "after 03" as the dependency note)
  (`webui/src/epic/rows.ts:12-23`, bucket "waiting"). Real run (`epic-waiting`, epic page of
  `notification-alignment-queued-impl`): rows `01 first`, `02 second` NOT STARTED, `03 third` blocked,
  `04 fourth` "after 03".
- The ticket page badge is the raw `d.status` with a muted tone (`webui/src/ticket/header.ts:12-20`):
  "blocked" for a blocked ticket (an open one reads "open"). Not "Queued".
- The only "Queued, after X" words are for a queued Slice (`webui/src/epic/rows.ts:83-84`,
  `webui/src/epic/waiting.ts:30`), when the epic is waiting-on-epic and has a `slice_place`.
- I did not open the ticket page of a blocked ticket in the browser; the epic-page text above is the
  real run, the ticket-page badge is read from code. The spec should not promise the words "Queued, blocked by 03".

## Which sidebar rows really showed (browser, 3 fixtures)

| Row | Seen | Where |
| --- | --- | --- |
| Needs you | yes | `paused`: `approve-epic` and `paused-epic`, status "Needs you" |
| Waiting | yes | `epic-waiting`: `notification-alignment-impl`, `notification-alignment-queued-impl`, status "Waiting" (title "Waiting on deliver-primitive-impl and 1 more") |
| Queued | yes | `default-harness`: `waiting-epic` "Queued #2" under `running-epic`; `judge --shape queued`: epic `ready-follow-ups` "Queued #4" and a follow-ups row "4 follow-ups waiting for web-perf", status "Queued" |
| Judging | yes | `judge --shape queued`: "Backup script skips files with spaces in the name", status "Judging" |
| Working | no | A running epic card reads its working word instead: "Implementing" (`working_word`, `sidebarModel.ts:301`). The literal "Working" is only the fallback word and the status of a working chat session (`sessionStatus`); no fixture I opened showed it (chat sessions there were "Idle"). |

Other words seen: "Implemented", "Not started", "Merged", "Idle" (chat sessions), "Implementing".

Sidebar rows seen in `default-harness` (full):

- Chat "Claude Code", Idle, demo
- Chat "Claude Code", Idle, dotfiles
- dotfiles-epic, Implemented, dotfiles
- gx-epic, Implemented, gx
- running-epic, Implementing, demo
- waiting-epic, "Queued #2", demo

Two kinds of "Queued" exist in the sidebar: an epic row ("Queued #N", `status_words`) and a per-project
follow-ups row (`judgeRows`, `sidebarModel.ts:255-271`, word "Queued"). The marketing scenario needs the first.

## Recommendation for the spec

- In `marketing`, project `acme-web`: one running epic (held, listed first in `Queue`), then
  `billing-page-polish` queued. Project `acme-mobile`: one running epic, then `offline-cache` queued. Set
  `ProjectExtra[acme-web]` and `ProjectExtra[acme-mobile]` to `,"max-agents":1`. Set `Hold: true`.
- Each queued epic needs at least one open ticket (queueable) and no `blocked_by`.
- Expect "Queued #2" and "Queued #4" or similar, not "#1": the number counts running epics ahead in the one
  global queue. The queue order fixes the numbers; list `acme-web` pair then `acme-mobile` pair, or
  interleave runners first so the queued ones read #3 and #4. Pick the order the spec wants and write it.
- If the destination's "next to running epics" means the same project, the per-project cap is the clean
  mechanism. A running epic in each project is what the Implementing section shows beside it.
- The Waiting word is for epics with `blocked_by` on an epic; do not mix it in unless Waiting is wanted.
- No gx fault found; nothing to file.

## Probe commands

```sh
SCRATCH=<scratchpad dir>
cd <gx checkout>
gx brief web-build
# one fixture per call, each in its own background shell call:
go run ./testutil/gxfixture --env default-harness > "$SCRATCH/fx-dh.env"
go run ./testutil/gxfixture --env paused > "$SCRATCH/fx-paused.env"
go run ./testutil/gxfixture --env --shape queued judge > "$SCRATCH/fx-judge.env"
go run ./testutil/gxfixture --env epic-waiting > "$SCRATCH/fx-ew.env"
# once an env file is non-empty:
go run ./testutil/gxfixture open default-harness --snapshot   # also: paused, judge, epic-waiting
playwright-cli -s=<browser_session> --raw eval "() => document.querySelector('[aria-label=Sidebar]').innerText"
playwright-cli -s=<browser_session> goto "<web_url>#/e/demo:notification-alignment-queued-impl"
playwright-cli -s=<browser_session> --raw eval "() => document.body.innerText"
# stop each:
go run ./testutil/gxfixture stop default-harness   # also: paused, judge, epic-waiting
```

The first fixture's page was read with `snapshot`; later ones with `open ... --snapshot` and `eval`.
