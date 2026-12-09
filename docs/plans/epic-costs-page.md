# Epic costs page

A page that shows the cost and elapsed time of one Design and all its implementation Slices.
Numbers are stamped into the epic files. A new migration backfills past epics.

## Decisions

- Page: new route, linked from the epic card and the epic page.
- Scope: one page per Design (the map plus every `<map>-impl-N` Slice). A loop epic with no Design shows the implementation half only.
- Storage: Design steps in the map `ticket.md`. Implementation steps in each Slice `ticket.md`. The page sums the Slices on load.
- Time: totals show agent time and wall-clock. Steps show agent time only.
- Design parts: chart, tickets by type (grilling, research, prototype), spec, spec grilling, claim check, spec review, findings grilling, create tickets.
- Spec grilling and findings grilling are two lines. Spec grilling is the `spec-round-N` tickets (design questions the spec writer returned). Findings grilling is the `grill-findings` step. `claim-round-` tickets count as findings grilling.
- Tickets by type: cost and agent time are estimates, taken from the transcript turns between each ticket's `claimed_at` and `done_at`. The page labels them as estimates.
- Implementation parts: implementation, code review, code review fixes (implement ticket with a `code-review` parent), verify, verify fixes (implement ticket with a `verify` parent), merge, conflict resolution, CI fix. Each is its own line, so the parts add up to the Slice cost.
- Excluded: cancelled and started-over tickets (ADR 0041).
- Retro: the Design and each Slice get a "Retro" line. Their done Retro one-offs are found by dedupe key (`oneoff.RetroKey`) in the live and archived one-offs epics, and summed on load. An unstamped Retro shows count and time only and marks the page partial.
- Extras: tokens, rework ratio (fix cost / implementation cost), cost per Slice, cost per 1,000 changed lines, Design fault counts.
- Codex: show the cost with the note "Codex subagents not counted".
- Open epics: the page computes figures from stamped tickets while the epic runs. The stamp is written when the Design completes and when a Slice merges. (Default, not yet confirmed.)
- Backfill: new named migration step modelled on `backfill-design-stats`. It stamps only what the remaining transcripts allow. Unmeasurable steps stay empty, not zero.

## Tasks

- [x] Add a verify-fix helper next to `ForkParents.IsReviewFix` (`tickets/parentgraph.go`).
- [x] Extend `designstats` with repeatable marks for chart, resolve-tickets, spec-round and grill-findings (`designstats/marks.go`). Spec grilling is the gaps between spec-writer runs; findings grilling is the `grill-findings` step..
- [x] Add per-type estimates from `claimed_at` and `done_at` windows.
- [x] Add the new Design fields to the schema and `EpicServerStamped` (impl side done: `impl_step_stats`).
- [x] Add the per-step fields to loop epics. Stamp them in `epicstats` when a Slice merges.
- [x] Register the backfill migration (`impl-step-stats` and `design-grilling-stats`). Update the schema snapshot with `go test ./migrations -update-schema-snapshot`.
- [x] Add the API endpoint and wire types (`GET /v1/epics/costs`).
- [x] Build the web page (`#/costs/<address>`) and the link from the epic page. The epic card has a Costs entry in its menu.
- [x] Test for `BackfillDesignGrilling` (the `designstats` and API tests are done). (Step classifier, API join and page tests are done.)
