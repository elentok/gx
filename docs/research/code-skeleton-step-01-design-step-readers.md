# What a new Design step value touches

Map ticket `gx:code-skeleton-step/01`. Question: what must change in gx to add one
`design_step` value (here `skeleton`, the Code skeleton step) between `grill-findings`
and `create-tickets`? Method: code reading of main at `da664fc5c`, no live probes.

## Answer in short

- One edit in `tickets/schema/flow.go` (the const, `DesignSteps`, the `Labels`) makes
  `gx tickets set --design-step`, `gx agent step`, the loader check, the backward-move
  check and the Progress step list accept and order the new value.
- Four tables are keyed by step name and are NOT derived from the enum. Left alone, they
  break or show a wrong thing: `cmd/agent/agent_fits.go:stepGrowth`,
  `server/epics/mapprogress.go:progressLabels`, `server/epics/designcard.go:designWords`
  and `reportedStepSteps`, plus the `wire.Progress*` constants (a Go test fails).
- No schema migration step is needed (the snapshot guard does not see the value).
- `server/designs/designresume.go:resumeDesign` resumes only at `create-tickets`; a
  session that ends during `skeleton` is not resumed (a gap, not a break).

## The enum and its order

- `tickets/schema/flow.go`: `const Step*`, `DesignSteps` (the order), and
  `flowSpecs[FlowDesign].Labels` (a hand-written label map). `FlowSpec.Steps` is
  `DesignStepNames()`, so it follows the new order on its own. `Labels` does not: a missing
  key gives an empty label. `Final` stays `branch`, `done`. `NeedsPerson` is empty.
- `tickets/design_step.go`: re-exports each `Step*` const by hand. Add `StepSkeleton`
  there, or callers of the `tickets` package cannot name it.
- `tickets/schema/stepkeys.go:StepKeyOfReported`: a `switch` on the step. `skeleton` has
  no case, so it returns `ok=false`, the same as `branch` and `done`.
  `spendcollect/codex.go:DesignStepAt` calls it, so spend of a `skeleton` run is not put
  under any Epic costs key (`DesignStepKeys` has eight keys; a ninth would need
  `KeyCodeSkeleton`, a label in `stepLabels`, and the `len == 8` assertion in
  `tickets/schema/stepkeys_test.go:TestStepLabels`).
- `tickets/schema/flow.go:CheckDesignStep` and `ParseDesignStep` use `DesignSteps`: they
  accept `skeleton` once the slice has it. Callers: `tickets/loader.go` (frontmatter
  check, an unknown value becomes a `FrontmatterErrs` entry),
  `tickets/epicwrite/epic_set.go:SetEpic`, `cmd/agent/agents.go:runAgentStep` (the
  `gx agent step` typo check), `server/sessions/sessionlink.go:reportSessionStep`,
  `server/queue/ticketviews.go:MapProgress` (an unknown stored value shows Chart).
- Order-sensitive reader: `server/epics/designcard.go:designPercent` uses
  `len(tickets.DesignSteps)`: the ring fraction changes (the denominator is one
  larger, and every step from `skeleton` on moves one index up). A stored map at
  `create-tickets` shows a different ring value after the change. Tests with literal
  ring numbers (for example `server/epics/designcard_test.go` "30 (3 of 10)") need new
  numbers.

## Schema migration step

- `.ai/index.md` "Adding a Migration step" asks for a new step for an "enum value".
  `migrations/testdata/schema.snapshot` lists enums only for `category`,
  `iteration_status`, `judge_result`, `judge_state`, `pause_kind`, `pause_reason`,
  `status` and `type`. `design_step` is a plain `string` field there
  (`DesignStep string`), so `TestSchemaSnapshot` does not fail when the enum grows.
- No stored value changes meaning: every existing `design_step` value is still valid and
  still at the same relative place. A migration step would have nothing to rewrite.
  `tickets/ticketmigrate/migrate_design_step.go:GuessDesignStep` only fills a missing
  value on old maps; it never needs to yield `skeleton`, because a guess only picks a
  step that is already evident from files and a new step has no file evidence.
- Recommendation: add no `migrations/steps.go` step. If the project wants the rule kept
  literally, a no-op named step would be the only form it could take, and it would do
  nothing.

## `gx tickets set --design-step` and the backward check

- `cmd/tickets/tickets_set.go`: the flag help is built from
  `tickets.DesignStepNames()`, so it lists `skeleton` on its own.
- `tickets/epicwrite/epic_set.go:checkDesignStepMove` compares
  `slices.Index(tickets.DesignSteps, ...)`. It follows the new order with no edit:
  `grill-findings -> skeleton -> create-tickets` is forward; `create-tickets -> skeleton`
  needs `--allow-backward`.
- Existing maps stored at `create-tickets` that the skill later moves to `skeleton` need
  `--allow-backward`; skill text for the flow must say so. A move from `grill-findings`
  straight to `create-tickets` stays legal (skipping is allowed), so a skill that does not
  know the new step keeps working.

## Web Design page Progress

- `server/epics/mapprogress.go:designProgressSteps` builds from `tickets.DesignSteps`
  and `mapSteps` walks it: the new step appears in the list with state done, current or
  todo, with no edit.
- `mapSteps` takes the label from `progressLabels` (a hand-written
  `map[wire.ProgressStep]string`). No entry means an EMPTY label: the Progress row for the
  step renders blank. This is the main "shows the wrong thing" case. It needs
  `wire.ProgressSkeleton` and `progressLabels[...] = "Code skeleton"`.
- `currentStepNote` is a `switch` with no `skeleton` case: no suffix, which is fine.
- `server/wire/epiclist.go`: `ProgressStep` constants are literals (tygo cannot resolve
  another package's const). `server/epics/mapprogress_test.go:TestProgressStepsMatchTickets`
  hard-lists them and FAILS when `tickets.DesignSteps` gains a value without a matching
  `wire.Progress*` const and test list.
- `webui/src/generated/server.ts` is generated from the wire types (`Makefile`, tygo
  target); regenerate to get `ProgressSkeleton`. Only types are imported by the web code
  (`webui/src/stepped/model.ts` says the constants are not runtime values).
- `webui/src/stepped/Progress.tsx` and `webui/src/stepped/model.ts` render whatever
  `detail.steps` holds; no hard-coded list. Hard-coded step names: `RESOLVE_TICKETS`,
  `CREATE_TICKETS` and `DONE` in `model.ts`, and `webui/src/design/DesignPage.tsx`
  (`resumable` is true only at `"create-tickets"`, matching the server). The new step
  needs no edit there unless it should show a count line or resume.
- Tests with the step list: `webui/src/design/DesignPage.testutil.tsx:STEPS` (eight
  entries, indexes used by `stepsAt(n)`), `webui/src/stepped/Progress.test.tsx` ("eight
  steps"), `webui/src/stepped/model.test.ts`, `webui/src/epic/EpicPage.test.tsx`.
  `stepsAt` indexes shift by one after `grill-findings`.
- Working word on the card: `server/epics/designcard.go:designWords` has no `skeleton`
  entry, and `reportedStepSteps` (reported step to Design step) has none either. With a
  live session at `skeleton` the card says "Designing..." instead of a step word. Add
  `designWords[wire.ProgressSkeleton]` ("Writing skeleton") and a `"skeleton"` entry.
  Note `reportedStepSteps` maps `grill-findings` to `ProgressReview`, so the existing
  mapping is not one to one.
- Other `server/epics` readers key on `ProgressChart`, `ProgressBranch`, `ProgressDone`
  and `ProgressCreateTickets` only (`mappicker.go:mapNotStarted`, `reachedBranch`,
  `creatingTickets`): unaffected.

## `designstats`

- `designstats/marks.go:addCall` reads `gx tickets set ... --design-step <v>` and
  `gx agent step <v>` calls from transcripts. Matches by literal strings: `review`,
  `create-tickets`, `branch`, and `grill-findings` in `grillWindows`. A `skeleton` value
  is recorded as a `stepSet` but matches no case, so it opens no window.
- Effect on the findings-grilling window: `grillWindows` ends the window at the next
  `stepSet` whose step is not `grill-findings`. The `skeleton` set ends it, which is
  correct. Time spent in `skeleton` is then not counted as any measured step (no
  `m.writing` mark until `create-tickets`), so it falls into the unlabeled gap of the
  Design total. Not an error; the numbers just have no row for the skeleton work.
- `designstats/designstats.go` step kinds (`specGrillStep`, `findingsGrillStep`) and
  `schema.DesignStepKeys` have no `skeleton` key: a Code skeleton row in Epic costs needs
  a new key, a label, a `designstats` window and a backfill (that last part may be a
  migration step: `migrations/steps.go` "design-grilling-stats" is the precedent for
  adding stats fields, and the schema snapshot's `design_step_stats` struct would change).
- `server/designs/stats.go:measuredStep` lists the steps whose move stamps stats:
  `review`, `grill-findings`, `create-tickets`, `branch`, `done`. `skeleton` is not in it,
  so entering `skeleton` does not stamp; the next stamp is at `create-tickets`. Wrong only
  if skeleton cost must be saved at that moment.
- `server/designs/designs.go:pastBranchStep`, `server/stats/statsdesigns.go`,
  `server/stats/statsbuild.go` use only `branch` and `done`: unaffected.

## `gx agent context-window --fits <step>`

- `cmd/agent/agent_fits.go:stepGrowth` is a hand-written map of context growth per step.
  `checkFitsStep` accepts only keys of that map (plus `spec-redraft`). With `skeleton`
  missing, `gx agent context-window --fits skeleton` exits with
  `step "skeleton"; want one of ...` (an error). The skill says an error means end the run
  (auto-advance then starts the next session). So the flow still works, but it can never
  chain into `skeleton` in the same session: it always ends the run and restarts. This is
  the quietest break.
- Fix: add `string(tickets.StepSkeleton): <padded median>` (comment there says
  grill-findings through branch share 80_000; a new value needs a measured number).
  `cmd/agent/agent_fits_test.go` has a table of steps (line 38 `grill-findings`) and a
  loop over `stepGrowth`; add a row.

## Server auto-advance and Design resume (`server/designs`)

- `server/designs/designresume.go:resumeDesign` resumes an ended Design session only when
  the stored step is `create-tickets` (`"the step is not create-tickets"`).
  `DesignEnded`'s doc says the same. A session that ends at `skeleton` is not resumed.
  Whether it should be depends on the step: if the skeleton step can be interrupted by a
  context stop and must continue, extend this check to `skeleton` (and the web side,
  `DesignPage.tsx` `resumable`). Otherwise the existing ended-session path (the person
  taps Continue; `designcard.go` shows "No design session is running" and Continue) is
  the fallback.
- Auto-advance: `server/sessions/prompt` (`AutoSends`, `autoqueue.go` checks
  `step == branch`, `actionable.go` checks `branch`/`done`), `server/sessions/chat/actionable.go:ContinueAction`
  (uses `FlowSpec.Skill`/`ContinueArg`, not step names): no step-value dependency except
  `FlowSpec.NeedsPerson`/`Final`, which do not list `skeleton`. The next step is chosen
  by the `gx-design` skill's detection, not by the server. So the server needs no edit
  for auto-advance; the skill must set `--design-step skeleton` and report it.
- `server/designs/designs.go:resolvesTickets` and `server/sessions/designticket.go`
  test `branch`/`done` only: unaffected.
- `server/sessions/sessionlink.go:reportSessionStep` stores the reported step in
  `Meta.ReportedStep` after `CheckDesignStep`: works with the new value.

## gxfixture design scenarios

- Fixtures use symbolic names (`tickets.StepResolveTickets` and the like) or literal
  strings, never positions. `testutil/gxfixture/seed.go` runs
  `gx tickets set <addr> --design-step <step>` on a map with no stored step, so no
  backward check applies and `skeleton` can be seeded once the enum has it.
- None of the existing scenarios breaks: scenarios at `create-tickets` stay there:
  `testutil/gxfixture/spec/design.go:DesignBranchReady`, `catalog/ticketwriters.go`,
  `catalog/codeareas.go`, `spec/splitdesign/splitdesign.go`; at `grill-findings`:
  `catalog/claimcards.go`. `testutil/gxfixture/designflows/united_test.go:147` runs
  `--design-step create-tickets` (not a backward move from `grill-findings`).
- `webui/e2e/ticket-writers.e2e.ts` and `webui/src/gallery/registry.tsx` hard-code
  `create-tickets`/other names; unaffected.
- To test the new step: `spec/design.go:DesignScript(tickets.StepSkeleton, ...)` with
  `catalog/scenarios.go` registration, and a case in the Design catalog
  (`webui/e2e/CATALOG.md`).

## Generated web types

- `webui/src/generated/server.ts`: `ProgressStep` consts come from
  `server/wire/epiclist.go` through tygo (`Makefile` target at the "Regenerates
  webui/src/generated/server.ts" comment). Add `ProgressSkeleton` to the wire file, then run
  the target. CI (`.github/workflows/ci.yml`, line 37) runs `git diff --exit-code webui/src/generated`,
  so a stale generated file fails CI.

## Skill text tests (`skills/skilltext`)

- No skilltext test reads the enum list: none calls `DesignStepNames` or `DesignSteps`.
  The tests are phrase checks on skill Markdown (`requirePhrases`), so they pass when the
  Go enum changes alone.
- Skill text that lists the values and needs an edit so the flow can use the step:
  `skills/gx-design/SKILL.md` (the "moves it with ..." list at lines 22-31, the detection
  list, "After every run" `--fits <next step>`), `skills/gx-design/review.md` (sets
  `grill-findings`, then the move to `create-tickets`; a new file such as `skeleton.md` is
  the pattern for steps 4 to 8), `skills/gx-tracker-epics.md:48` (value list),
  `GLOSSARY.md` Progress entry (lists the steps).
- Phrase tests that pin text near the changed spots (they fail if the edit rewords the
  pinned phrase): `skills/skilltext/gx_design_rules_test.go` (`--design-step` rules
  around lines 335, 372-411; step 7 `--design-step create-tickets` before planning at
  line 872), `gx_grilling_card_rules_test.go:21` ("9. The first round of a grill-findings
  section"), `to_tickets_split_test.go:159` ("`design_step` is `create-tickets` and the
  first Slice epic is still `draft`"), `gx_design_startup_test.go`.
- `skills/skilltext/doc_size_test.go` caps skill file sizes (`gx-tracker-epics.md` is in
  its list); `skills/bundle_test.go:requiredFiles` lists files the bundle promises; a new
  `skeleton.md` next to `gx-design/SKILL.md` is only needed there if other files refer to it
  by relative link (not checked in detail).

## Which break, which show the wrong thing, if only the enum changes

Breaks (a test or command fails):

- `server/epics/mapprogress_test.go:TestProgressStepsMatchTickets` fails (the wire list
  is hard-coded, `wire.Progress*` has no `skeleton`).
- `cmd/agent/agent_fits.go:checkFitsStep`: `--fits skeleton` is refused with an error,
  so the skill can never chain into the step in one session.
- Tests with literal step lists or ring numbers: `webui/src/design/DesignPage.testutil.tsx:STEPS`
  and the specs using it (`Progress.test.tsx`, `model.test.ts`, `EpicPage.test.tsx`),
  `server/epics/designcard_test.go` ring values, `server/epics/placedesign_test.go`.
- The generated `webui/src/generated/server.ts` is out of step with `wire` (only if it is
  checked for drift).

Shows the wrong thing (compiles and passes, output is wrong):

- Progress row for `skeleton` has an EMPTY label (`mapprogress.go:progressLabels`), and
  its flow label too (`flow.go:Labels`).
- The Design card says "Designing..." at `skeleton` instead of a step word
  (`designcard.go:designWords`, `reportedStepSteps`).
- The ring percent for every map shifts (`designcard.go:designPercent`).
- Spend and Epic costs of the skeleton work have no row (`stepkeys.go:StepKeyOfReported`,
  `designstats`), and entering `skeleton` does not stamp stats
  (`server/designs/stats.go:measuredStep`).
- A session that ends at `skeleton` is not resumed (`designresume.go:resumeDesign`).

Unaffected: the order checks (`checkDesignStepMove`, `ParseDesignStep`, `CheckDesignStep`,
`CheckFlowStep`), `gx tickets set` help text, `Progress.tsx`, `model.ts`, `MapProgress`
(a stored `skeleton` is valid once the enum has it), every `branch`/`done` reader, the
gxfixture scenarios, the schema snapshot, and all skilltext phrase tests.

## Checklist of edits

- `tickets/schema/flow.go`: const, `DesignSteps` (between `StepGrillFindings` and
  `StepCreateTickets`), `Labels` entry "Code skeleton".
- `tickets/design_step.go`: re-export `StepSkeleton`.
- `server/wire/epiclist.go`: `ProgressSkeleton`; regenerate `webui/src/generated/server.ts`.
- `server/epics/mapprogress.go:progressLabels`, `server/epics/designcard.go:designWords`
  and `reportedStepSteps`.
- `cmd/agent/agent_fits.go:stepGrowth` (a measured number).
- Optional by design choice: `schema.StepKeyOfReported` plus a new step key, `designstats`
  window and `measuredStep`; `designresume.go:resumeDesign` and `DesignPage.tsx`
  `resumable`.
- Tests and fixtures: `TestProgressStepsMatchTickets`, `agent_fits_test.go`,
  `DesignPage.testutil.tsx:STEPS` and dependent web tests, ring-percent tests, a
  `DesignScript(tickets.StepSkeleton, ...)` scenario.
- Skill text: `skills/gx-design/SKILL.md` (and a step file), `skills/gx-tracker-epics.md`,
  `GLOSSARY.md`; keep the pinned phrases of the skilltext tests.
- No `migrations/steps.go` step.

## Probe commands

None: this finding comes from reading code (`rg` over the checkout at commit
`da664fc5c`); no command was run to get a fact beyond file reads.
