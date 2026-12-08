# Queued later Slice of a split Design (map gx:multi-impl-slice-pages, ticket 01)

Checked at commit a74c3f455 on branch `multi-impl-slice-pages-design`. Paths are repo-relative.

## Summary

- A later Slice can be queued while the earlier Slice is not queued or not merged. Nothing refuses it.
- The Design card, the sidebar and the Hold button read only the current Slice's queue state. The queued later Slice is invisible there.
- Hold on such a Design is offered, then refused by the server with "Remove it from the queue first". The card shows no queued Slice, so the Person cannot tell why.
- A reorder of Slices needs no change to the queue, to holds or to the base branch. It only rewrites `blocked_by` (and must keep `gx_blocked_by` consistent). The web needs new queue facts per Slice.

## How a queued later Slice is queued and shown

- Queue refusal ignores epic blockers. The rules are map, backlog, Initiative, merged, follow-ups, draft, not-open, no open ticket (`server/queue/queue.go:300-330`, `EpicQueueable` at `:117`). A Slice that waits on another epic passes. Fixture: `gx server queue add demo:two-part-2` was accepted at slot 1 while `demo:two-impl` was not queued.
- The list state of a queued waiting epic is `queued` (`server/epics/epiclist.go:46`). `waiting-on-epic` counts as a waiting loop state there. Fixture: `gx server epics detail demo:two-part-2 --json` gave `queued: true`, `queueable: false`, `state: waiting-on-epic`.
- A queued item is keyed by epic root, so every ticket of the epic shares one slot (`server/epics/epiccard.go:149-168`). `RootQueued` is a plain match on project and epic (`server/queue/rootref.go:43`).

## What the Person sees (fixture `two-slice`, later Slice queued by CLI)

- Epics page: one card `two`, section "Ready to queue", words "Not started", a "Queue" button. The card's `queued` is false and `queueable` is true (`gx server epics --json`). Cause: `joinImplementation` copies the current Slice's row (`server/epics/designcard.go:164-168`). The other Slice rows go to `Addresses` only (`:94`, `:101`). `queued`, `queue_slot` and `state` all come from `two-impl`.
- Sidebar: row `two`, "Not started", no queued mark. `sidebarModel.ts:333` reads `r.queued` from that same card.
- Hold in the sidebar menu: enabled. The page menu rule disables Hold only when `e.queued` (`webui/src/actions/registry.ts:170-175`). Clicking it showed the toast "Remove it from the queue first". `gx server hold demo:two` gave `refused (hold-queued)`.
- Why the server refuses: `holdTargetOf` resolves a Slice or Design to the Design key and the roots `[design, ...all Slices]` (`server/workspaces/hold.go:95-99`). `holdOne` refuses when any root is queued (`:127-128`, text at `server/wire/workspaces.go:136`). The check is on all Slices. The web check is on the current Slice only. So the two disagree.
- The later Slice's own page (`#/e/demo:two-part-2`): "Waiting on two-impl", "Blocked by two-impl", the hint "two-impl is not queued. This epic stays put until it is merged." (`webui/src/epic/waiting.ts:23,59`). No Queue button, no queued mark, no remove-from-queue button. The page menu holds only "View map" and "Copy ID", no Hold: the Slice has no card, so `inWorkspace` is false. `detail.queued` is true (`server/epics/epicdetail.go:160`), and the page reads `card?.queued ?? detail.queued` (`webui/src/epic/EpicPage.tsx:395`), but nothing shows it.
- Dead end for a web-only Person: a queued later Slice blocks Hold and cannot be seen or removed from the queue in the web. The CLI (`gx server queue list` / remove) is the only way.
- Not checked in the fixture: the case where the earlier Slice is queued too (card slot is then the earlier Slice's slot, from code at `server/epics/epiclist.go:319`), and the Queue tab. Answered from code only.

## Server rule for the blocked state and the queue order

- A ticket of an epic with `UnreleasedBlockers` renders Blocked, except a Merge ticket (`tickets/status.go:202`). Queued but blocked, so nothing runs; the item stays in the queue.
- For a Slice of a split, a blocker releases only on merge, whatever the release policy (`tickets/blockedby.go:104`). So a queued Slice starts only after the Slice before it merges.
- Queue order is not tied to Slice order. The queue is one list of items by add time (or `Front`); the blocker chain decides who can run.
- A Slice's base branch ignores the chain: `g.slices.InSplit(epic)` returns trunk (`tickets/basederive.go:47`).

## What a reorder must change

- The chain is `blocked_by` in each Slice's `ticket.md`. Publish writes `After` (the Slice before) as the blocker (`cmd/ticketspublish/split.go:72`, `:155-160`). Slices also have `gx_blocked_by` (`AddedBlockers`, `tickets/loader.go:322`), the list of entries gx added. `server/epics/blocker.go:71,98-123` keeps it in step when gx adds or removes one, and leaves a person's entry alone. The reorder must do the same: a chain edge it adds or drops goes in or out of `gx_blocked_by` too.
- Cycle and ref checks: `tickets.CheckEpicBlockerAdd` (used at `cmd/ticketspublish/split.go:160`, `server/epics/blocker.go:90`).
- No change needed for: the queue (items keyed by root, not by order), holds (one key per Design, `server/workspaces/hold.go:95-99`), the base branch, the blocked state (recomputed on load by `resolveEpicHold`, `tickets/blockedby.go:55-90`).
- A queued Slice is allowed to move under the charted rule (no branch, no ticket left `open`). It keeps its queue slot. After a move its blocked state flips: a queued Slice moved to first becomes runnable at once.
- Other readers of the chain (all recompute from `blocked_by`, none cache it): `tickets/blockedby.go:104`, `tickets/status.go:202`, `tickets/blockedby_cycles.go`, `server/epics/epicblockers.go` (walk), `server/epics/state.go:62`, `ralphloop/schedule/schedule.go:42`, `ralphloop/release.go`, `tickets/readyepic/waits.go:180` (AddedBlockers), `tickets/ticketspec/sliceorder.go` (check-only edges, not written).

## What the web must add or fix for a queued later Slice

- The Design card needs a queued fact over all Slices (a flag or the Slice's own slot), so the sidebar and Hold agree with the server. Clean fix: compute `queued` for a Design card as "any Slice root queued" in `joinImplementation` or its caller, not copy the current Slice's flag.
- Hold's disabled rule can then use that flag. Clean alternative: show which Slice is queued, since the refusal text names none.
- The planned Slices list on the Design page can show "queued" per Slice from each Slice row (`EpicListRow` per Slice is built in `designcard.go:82-84`; `c.row.Queued` and `QueueSlot` are available there but dropped). Needs a wire field.
- The Slice page should show its own queued state and a way to remove it.

## Probe commands

```
SCRATCH=<scratchpad dir>
gx brief web-build
go run ./testutil/gxfixture --env two-slice > "$SCRATCH/fx.env"   # background call
source "$SCRATCH/fx.env"
"$GXF_GX" server queue add demo:two-part-2
"$GXF_GX" server epics --json
"$GXF_GX" server hold demo:two
"$GXF_GX" server epics detail demo:two-part-2 --json
go run ./testutil/gxfixture open "$GXF_PID"
# browser (playwright-cli -s=$GXF_BROWSER_SESSION): sidebar "More actions" > Hold; goto "$GXF_WEB_URL#/e/demo:two-part-2"
go run ./testutil/gxfixture stop "$GXF_PID"
```
