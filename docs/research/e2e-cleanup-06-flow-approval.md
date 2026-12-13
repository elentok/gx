# How specs declare e2e flows, and where `maxFlows` is raised

Research for map ticket gx:e2e-cleanup/06. Read-only: code and docs only, no Playwright flow run. Line
numbers are from branch `research/e2e-cleanup-06` (cut from `e2e-cleanup-design` at d8a82a716).

## Short answer

- Nothing in the chain says "a spec lists each new flow and a count". A spec may list new flows, but only
  as free text, and no tool reads it.
- `maxFlows` is a plain Go constant. The guard compares the suite total with it and nothing else. Any
  commit can change the number. Only prose in `gx-only-e2es` says when to raise it.
- The create-tickets quiz is the wrong place for approval: it is skipped by default and it asks about
  tickets. The right place is the spec step (spec rounds and review rounds), where the Person already
  answers.
- Cleanest enforcement: a count the spec states in one fixed line, checked by a Go guard against the
  raise in the same branch. Details under "Enforcement options".

## What the spec records today

- `skills/gx-to-spec/SKILL.md:113-120`: `## Testing Decisions` lists what makes a good test, the modules
  tested, the seams with reasons and prior art. It has no list of flows. Line 34 says to record each
  seam with its reason there.
- New flows appear in `## Verification` (`skills/gx-to-spec/SKILL.md:121-135`): each story entry lists
  "The new flows or scenarios to write, if the catalog does not cover the story. These become
  implementation tickets" (line 132-133). Scenarios and flows share one bullet. There is no count and no
  field for "approved".
- Real specs vary:
  - `docs/specs/build-from-webui.md:160-170` names seven flows (A to G) with a one-line scope each. The
    budget comment for them (`playwrightguard/budget_test.go:123-142`) says "the spec asks for flow A"
    and so on: 7 raises of +1.
  - `docs/specs/dev-mode.md:295-297` says "Default to no new Playwright flow ... add one flow only for the
    multi-state pill journey". The list at `:440-443` names "the multi-state pill flow" and the extension
    of an existing flow. Budget: Dev mode flow (+1), `budget_test.go:32-34`.
  - `docs/specs/spend-stats-stats-sections.md:140` names one new file, `stats-sections.e2e.ts`, plus
    "a new step in `spend.e2e.ts`" (`:145`, `:152`). No count.
  - `docs/specs/multi-impl-slices.md:363-365` has one "New flow to write" with its behaviour.
  - `docs/specs/promote-to-design.md:134,139` names two flows by title.
- So the list exists in some specs, as prose, mixed with scenario and fixture work. Counts are never
  stated, and "extend a flow" and "add a flow" are not told apart by any rule.

## How tickets carry flows, and what gx-implement says

- Plan key `playwright` (`skills/gx-to-tickets/SKILL.md:221`; type `PlaywrightCheck{File, Flows []int,
  Grep}` at `tickets/ticketspec/draft.go:76-81`) names flows to RUN (`file`, flow numbers, `-g` pattern).
  It does not say a flow is new and holds no count. Flow numbers cannot name a flow that does not exist
  yet.
- `skills/gx-to-tickets/SKILL.md:190-191`: each new flow or scenario in `## Verification` becomes an
  implementation ticket. Nothing carries an approved number into the ticket.
- Writer (`skills/gx-to-tickets/writer.md:163-166, 191-193`): the Test seams part gives `-g` filters and
  tells the agent to load `gx-playwright-tests`. It never mentions `maxFlows` or the e2e budget.
- `skills/gx-implement/SKILL.md`: line 406 sends the agent to `gx-only-e2es` for the flow rules; lines
  521-537 ("E2e work: one order") cover red run, green, repeat runs. There is no word on `maxFlows`,
  approval or a count. An agent learns about the budget from `gx-only-e2es` or from the guard failure
  text.
- `.claude/skills/gx-only-e2es/SKILL.md:16-44`: default is no new flow; allowed only for a server round
  trip, real layout or several pages. The Budget bullet (`:38-40`): "`playwrightguard` fails when the suite
  has more flows than `maxFlows`. Raise it only in a ticket whose title says why, and only after you tried
  moving the check to vitest. Lower it whenever you remove flows." "Say why in the PR or commit" (`:41`).
  No approval step, no count.

## Where the Person approves the spec today

- Spec step (`skills/gx-design/spec.md:49-70`): the main agent hands over the spec path as a
  `gx files url` link. Design questions return as grilling rounds, recorded as closed `spec-round-`
  tickets, capped at 2 rounds. A flow list in the spec is therefore already read by the Person here.
- Review step (`skills/gx-design/review.md:19-35`, Step 6): findings and claim cards go to the Person in
  one grilling round. The spec is amended as each finding resolves (`amend-spec.md`).
- Create-tickets (`skills/gx-design/slices.md:6-17`; `skills/gx-to-tickets/publishing.md:63-81`): the
  quiz runs only when a trigger fires (estimate over 45K, prefactor ticket, "consider splitting",
  spec did not name the tickets) and is always skipped when unattended. It approves a ticket breakdown,
  not tests. It is not a reliable approval point for flows. The split card
  (`skills/gx-to-tickets/splitting.md:66-110`) is shown always, but is about Slices.
- Fit: approve the list and count at the spec step. A flow list in `## Verification` is shown in the
  spec link the Person already opens, and a "flows" claim can ride the review round's cards.

## The budget guard and how raises are justified

- Count rule (`playwrightguard/budget_test.go:261-277`): sum of `(?m)^\s*test\(` matches over
  `../webui/e2e/*.e2e.ts`. Fails when `total > maxFlows`; `const maxFlows = 229` at `:259`. Titles
  are not read. Flow titles do begin with a number (for example `254. Spend page: ...` in
  `webui/e2e/spend.e2e.ts:39`), but the guard ignores it.
- Justification is a comment block above the constant (`budget_test.go:10-258`): each raise adds a
  paragraph "<name> flow (+N): why a flow, which vitest or Go test covers each part alone". No check
  reads the comments. The `(+N)` values in the comments add up to 107; the constant grew from 111 at
  the 2026-11-03 slim to 229 (118). So about 11 flows of the growth have no `(+N)` mark in the
  comments (comment blocks with no number, or counted differently). Commits that changed the constant since 2026-11-03: about 86
  (`git log -G"const maxFlows"` diff lines, 172 `+`/`-` lines).
- Flows split for the 45 s slow limit, by what the comments say (a lower bound, read by hand):
  - Clear splits: Pause recovery (+7, `:28-31`), Chords (+1, `:38-39`), Sidebar rows (+1, `:40-41`),
    Workspaces touch (+1, `:42-43`), Epic PWA (+1, `:76-77`), Interrupt (+1, `:78-79`), Workspaces
    manage (+1, `:156-157`). That is 13 of 229, about 12% of the 118 growth.
  - Partly for the limit: Question card (+1, `:82-83`), Judge board (+3, `:181-184`), Quiet and failed
    writers (+1, `:207-208`), Failed promote (+1, `:228-230`), Spend limit tray (+3, `:232-234`). Up to
    9 more, so 13 to 22 in all, about 11% to 19% of the growth.
  - The other flows were added for a new feature or page. Of those, dev build (7), spend (7 to 8) and
    judge flows (about 13) are the largest groups.
- Raises are made in the same commit as the flow, by the same agent, so the guard only fails when the
  author forgot the constant. It stops no growth.

## Enforcement options

All three assume the Design spec states the approved count in one fixed line, for example
`New e2e flows: 3` in `## Verification`, plus the flow list under it.

1. Prose rule only. Add to `gx-to-spec` (`## Verification` lists each new flow with its reason and a
   count), `gx-implement` / `gx-only-e2es` ("raise `maxFlows` only by the spec's count") and the writer
   (copy the count into the ticket).
   - Cost: a few lines in 3 skills; no code.
   - Stops: an agent that reads the rule and has no reason to bypass it.
   - Lets through: any raise by an agent that did not read it, a raise of one more "just in case", flows
     added without a spec (fix tickets, follow-ups), the split-for-45s case. This is the status quo plus
     a sentence, and the status quo produced the 118 growth.
2. Ledger file per Design (for example `docs/e2e-flows/<epic>.txt` with one approved flow title per
   line). The guard reads the ledger, lists every flow title in the files, and fails on a title that is in
   no ledger or baseline.
   - Cost: a baseline file of the 229 (or about 150 after cleanup) existing titles to start; a guard of
     about 60 lines; flow numbers and titles change when people rename flows, so the ledger churns;
     the agent must edit the ledger, which any agent can do without approval.
   - Stops: a new flow with no ledger line, a renamed flow that was never approved, count drift.
   - Lets through: an agent that adds the title to the ledger itself. The ledger is not tied to the
     Person's approval; the spec is.
3. Guard compares with a number in the spec (a `Flows approved: N` style line per Design spec, and the
   baseline `maxFlows` in code). The guard (a Go test in `playwrightguard`) finds the specs changed on the
   branch relative to trunk (`git diff trunk...HEAD -- docs/specs`), reads each approved N, and fails
   when `maxFlows(HEAD) - maxFlows(trunk) > sum of N`. A branch that raises with no approved line fails.
   - Cost: a Go test that runs git (needs the merge-base; the test must skip with no git history, as in
     CI shallow clones); a fixed line format that `gx-to-spec` writes and a lint that checks it; one
     decision for fix tickets that need no Design (raise 0, or an explicit `Flows approved:` line in
     the ticket or follow-up spec).
   - Stops: raises with no spec line, raises larger than the approved count, a second raise in a later
     ticket of the same Slice (the sum counts once).
   - Lets through: an agent that edits the spec's number (so the spec change is a visible diff the Person
     sees in the PR), flows added in place of removed ones (net zero, which is fine), and a count that
     is approved but never used (harmless; the guard could also fail on "raised less" to force lowering).
- Which I would pick: option 3, with the prose rule of option 1 as its explanation. It puts the check
  where the approval lives (the spec the Person reads), it is a number and not a title list that churns,
  and it fails the branch before merge. Option 2 adds a second file that agents can edit without the
  Person. Option 1 alone changes nothing a guard can see.
- Open points for the design (not settled here): whether a pure split for the 45 s limit counts as a
  new flow (see "Not yet specified" on the map); and how fix tickets that need one flow get a count with
  no Design.

## Probe commands

Only read commands were run. Rerun from the repo root of the worktree (set `WT` to the worktree path):

```
WT=<path of the worktree, for example the scratchpad wt-06>
rg -n -i "testing decisions|test seam|new flows" $WT/skills/gx-to-spec/SKILL.md
rg -n -i "playwright|e2e|maxFlows|flow" $WT/skills/gx-to-tickets $WT/skills/gx-implement
rg -n "maxFlows|^// .*\(\+[0-9]+" $WT/playwrightguard/budget_test.go
rg -o "\(\+[0-9]+" $WT/playwrightguard/budget_test.go | tr -d '(+' | paste -sd+ | bc
git -C $WT log -p --since=2026-11-03 -G"const maxFlows" --format='%h' -- playwrightguard/budget_test.go | rg "^[+-]const maxFlows" | wc -l
```
