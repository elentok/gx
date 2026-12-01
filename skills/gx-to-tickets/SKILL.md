---
name: gx-to-tickets
description:
  Break a plan, spec, or the current conversation into a set of tracer-bullet tickets against gx's
  local markdown tracker, each declaring its blocking edges and its approved test seams.
disable-model-invocation: false
---

# gx To Tickets

Break a plan, spec, or conversation into a set of **tickets** — tracer-bullet vertical slices, each
declaring the tickets that **block** it — published to gx's local markdown tracker. See
[gx-local-tracker.md](../gx-local-tracker.md) for the full layout, frontmatter, and CLI contract;
this skill only covers how to break work up and what to put in each ticket.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.

This file says how to plan the tickets. [publishing.md](publishing.md) says how to draft, write and
publish them: read it once the plan is written. A Design with a stored plan,
`docs/specs/<epic>.tickets.yaml`, is already planned: read only publishing.md.

ralph-loop runs the published epic unattended, ticket by ticket, with no session-length limit — it
will happily churn through however many tickets the epic has, overnight if needed. The only budget
that matters is **context window per ticket**, never wall-clock time for the epic as a whole: split
a ticket because its implementation won't fit one fresh context window, not because the epic "would
take a while" to get through.

Estimate the tokens needed to implement each ticket; if a ticket will need more than 60K tokens of
work, split it. The 60K counts the ticket's work only. gx adds the start-up prefix itself. Multiply your first
guess by the median work-to-expected ratio of finished implement tickets (see calibration below). A ticket that
bundles more than about three jobs (for example registry, wire type, TS regeneration, component, e2e flow) is
split. When a ticket sits close to the 60K limit, or its prose does not list the files it touches, split it
instead of trusting the number. A long ticket also costs more per token, since every turn re-reads the context.

When estimating, budget for the work, not just the diff size. A ticket that only adds ~150
lines can still blow the budget once you add:

- **Full reads of existing files it touches.** If a ticket requires wiring new behavior through an
  existing file over ~300-400 lines (e.g. a central loop/dispatcher), count that file's size against
  the budget every time it's likely to be read (before editing, after review fixes, verification) —
  not once.
- **The verify/code-review pass.** Verification and code review add their own findings + fix +
  re-run cycles on top of the implementation itself; budget for at least one extra read+edit pass
  over any large file the ticket touches.
- **TDD iteration.** If the ticket will be built test-first, budget for multiple test-run cycles,
  not a single build+test at the end.
- **Variant fan-out.** Count how many independent states/variants the acceptance criteria describe
  (e.g. three distinct row badges, or a list-view change plus a separate preview-pane change). Each
  variant typically needs its own wiring and its own test assertion — treat N independent variants
  the same as threading a large file N times, and split by variant group if N is more than a couple.
  This is not optional when the variants also fall in different test files (see next bullet) — that
  conjunction, not variant count alone, is what blows a budget: one past ticket named 3 variants
  sharing one root cause and forked 4 times before merging, as the count alone didn't trigger a split.
- **Test-file fan-out.** Count how many *distinct existing test files* the ticket's Test Seams will
  need new cases in. Each file usually means its own read of existing fixtures/conventions before a
  new case can be written — 3+ files is the same cost shape as the explore/implement split below,
  even if the ticket reads as "mostly implementation" rather than "mostly tests." Don't let a single
  `expected_context_window` number smooth over this; split by file group (or route through
  explore/implement, below) once a ticket's Test Seams section names 3+ files. `publish` warns on 5
  or more acceptance criteria with 5 or more files; a warning means you re-check the slice first.
  The 3-or-more-test-files rule is not shown to predict overruns (precision 0.18, recall 0.31), so
  treat it as a prompt to look, not a limit.

Separate "the capability doesn't exist yet" from "something consumes a capability that now exists"
into different tickets — a plumbing/infra ticket vs. a feature-on-top ticket. This applies whenever
a ticket both builds a new capability and builds the thing that uses it, not only when a large
pre-existing file is threaded twice (e.g. "add the data/plumbing" ticket vs. "add the user-facing
command" ticket; or "add a new backend control path" vs. "add the UI that calls it").

Before finalizing estimates in an epic that already has finished tickets, run
`gx tickets calibration <project:epic>`. With 3 or more finished tickets, use the epic's ratio on
the tickets not yet started and split any now oversized. Otherwise use the default, 1.4. The command
never changes a number; you apply the ratio by hand.

## Process

### 1. Gather context

Work from whatever is already in the conversation context. If the user passes a reference (a spec
path, a ticket address) as an argument, read its full body (`gx tickets show <addr>` for a ticket).

#### No spec mode

When the input is follow-up bodies (gx-triage-follow-ups Write) and no spec, the input is the bodies
themselves. In this "no spec" mode: skip `verify-plan`, `ensure-verify` and the quiz (the "spec does
not name the slices" trigger does not apply); no verify ticket is made. Each manifest entry carries
`from: <address of the follow-up>` (a list for a group, whose body follows the group rule in [writer.md](writer.md#template)). Run `ensure-code-review` for the ready epic, then
`gx tickets set <epic> --status open` last, only if the epic is still `draft` (a re-run of the same
Triage publishes into the epic it already made). `expected_context_window` is the Triage row's
estimate (summed for a group, one per split part); `verify-plan --table` figures are not implement estimates.

### 2. Explore the codebase (optional)

If you have not already explored the codebase, do so to understand the current state of the code.
Ticket titles and descriptions should use the project's domain glossary vocabulary, and respect ADRs
in the area you're touching. Use no separate explore or draft subagent: whoever writes the plan explores for it, and the writers explore their own tickets.

Look for opportunities to prefactor the code: "Make the change easy, then make the easy change."
If a ticket will move code out of a package or free N lines or files, read
[prefactor-tickets.md](prefactor-tickets.md) before drafting it. Tickets that add entries to one registry file (for example `testutil/gxfixture/catalog/scenarios.go`)
conflict at cherry-pick. Name that file in each ticket and chain those tickets with `blocked_by`. If
the chain would be longer than about 3, add a prefactor ticket first that splits the registration.

### 3. Draft vertical slices

Break the work into **tracer bullet** tickets.

<vertical-slice-rules>

- Each slice cuts a narrow but COMPLETE path through every layer (schema, API, UI, tests) —
  vertical, NOT a horizontal slice of one layer
- A completed slice is demoable or verifiable on its own
- Each slice is sized to fit in a single fresh context window
- Any prefactoring should be done first
- A pnpm scaffold ticket must commit `allowBuilds` for its build tools in `pnpm-workspace.yaml`

</vertical-slice-rules>

Give each ticket its **blocking edges** — the other tickets that must complete before it can start.
A ticket with no blockers can start immediately.

Every set of tickets that share the same blockers runs **in parallel** — ralph-loop starts them
together, each on its own branch, and cherry-picks them back one by one. Two rules follow:

- **Siblings that edit the same files get chained, not fanned out.** If two tickets would touch the
  same source file, test file, or test fake, make one block the other. `publish`, `add --body` and
  `validate` refuse unchained `implement` tickets that name one file in "Where to look" or "Test
  seams"; pass `--allow-file-overlap` only if they cannot conflict (separate rows of an index file).
- **A cross-cutting ticket (logging, config, metrics, tracing) is blocked by the features it
  instruments** — or, if it's plumbing they should call, the features are blocked by it. Never run
  it beside them: it can't see code that isn't merged yet, so it ships incomplete and code review
  spawns a follow-up to wire it in.

**Wide refactors are the exception to vertical slicing.** When one mechanical change breaks so many
call sites that no vertical slice can stay green, read [wide-refactors.md](wide-refactors.md)
before drafting; it sequences the work as expand–contract.

**Explore/implement split for foreseeably-wide test/e2e changes.** Trigger this whenever a ticket's
Test Seams will fall in 3+ distinct existing test files (test-file fan-out, above) — not only when
the ticket reads as "mostly test work" as a whole. It's foreseeable in advance that implementing it
requires reading a lot of files first (e.g. surveying an existing test suite's conventions,
fixtures, and helpers across many files before writing new cases); split it into two tickets
instead of one, blocked in sequence:

1. **Explore**: read the necessary files and write the findings — conventions, fixtures, helpers,
   the concrete approach — into this ticket's own body (its answer/notes), with no implementation.
2. **Implement**: blocked by the explore ticket. Read its findings and implement from those notes
   instead of re-exploring from scratch.

This keeps each ticket in budget: no session pays for both wide exploration and implementation.

A UI or e2e explore ticket must run the suite and check locators and section placement against the
running UI, not by reading code. Its findings must say which flows fail now. Write that into the
explore ticket's acceptance criteria. The implement ticket then runs one flow at a time with
`-g <flow>` (see `gx-ui-check`).

An explore ticket stays `type: implement`. **Never publish a `type: research` ticket into an epic this
skill produces.** A loop-driven epic contains work ralph-loop claims and closes; `research` is a
diagnosis or a decision handed to a *person* to plan, which is why `gx-investigate` files one as
`draft` — deliberately not schedulable. Publishing one `open` inside an epic makes a hand-driven
decision schedulable and hands a design question to an unattended agent that cannot ask you
anything.

When the work needs a decision rather than a fact, it belongs in a charting session (`/gx-design`)
*before* this skill runs — that's where grilling lives, and grilling must never end up
inside an implementation ticket. Bounded fact-finding that genuinely belongs inside the epic is an
explore ticket, typed `implement`. A diagnosis or idea for a person to plan is a follow-up: file it
with the `gx-follow-up` skill (passing `unattended` when this skill runs unattended), never with a
plain `add`.

If the spec's `## Verification` section lists new flows or scenarios to write, turn each into an
implementation ticket. The verify ticket runs them; it writes one only when small (see gx-verify-epic).

**Never publish person-only work.** Publish no ticket or acceptance criterion that only a person can
do (real hardware or device, a check by eye no tool can drive, a human sign-off). Once the epic
exists, add it to `## Person-only checks`, one bullet per check (what to do, what a pass looks like):
`gx tickets section <project:epic> "Person-only checks" --append -`. Human-only verify stories stay planned.

#### Mock check rules

No `testutil/gxfixture`: plan no mock units and no 14000 per mock state. Else name the
gxfixture scenario for every mock state; if none exists, add an implement ticket that creates it and
block every ticket that checks it. Read "Fixture-unrenderable states" in `webui/e2e/CATALOG.md`: never
list a fixture-unrenderable state in `## Mock check`. Add one styling facts line per part from the mock HTML.

Implement tickets keep their own rule (none without `testutil/gxfixture`): add 14000 to `expected_context_window` per mock state in the
ticket's `## Mock check` (it covers seeding, fixture start and web-build, so name the seeding mechanism
in the ticket), and allow at most 4 mock states per implement ticket. Both the 14000 and the
cap count mock states: one state section of the mock file, one name at one width. Over the cap,
split the ticket. The first ticket builds the parts and checks the first 4 states. A follow-on
implement ticket, blocked by the first, checks the remaining states and fixes what differs.

### 4. Ticket bodies

Every body follows [writer.md](writer.md): the template, the test seam and "Where to look" rules and
the claim checks. It is the one source for them. Writer subagents read only that file. Read it
yourself before you write a body (under 4 tickets, a code-review fix, a mid-flight fork).
`publish` fills in the `{{commit}}` of a caller list.

### 4c. Plan file

Write a plan file (YAML) in the scratchpad (a Design's spec step writes it in the repo instead):

```yaml
scenario: <gxfixture scenario of the Mock check sections>
tickets:
  - slug: export-api
    title: Export endpoint
    window: 40000
    blocked_by: [export-schema]
    writer: 1
    entry_symbols: [handleExport]
    test_files: [server/export_test.go]
```

Other ticket keys: `type`, `changed_symbols`, `changed_fields`, `mock_states`, `make_targets`,
`helpers`, `migrations`, `playwright` (a list of `{file, flows, grep}`).

**Writers.** Verify tickets do not count as agent-written.

- **Under 4 agent-written tickets**: name no `writer`. You write the bodies.
- **4 or more**: name a `writer` (1, 2, ...) on every agent-written ticket. Group the tickets by code
  area, so that one writer explores one area. A writer gets at most 3 tickets. Pick the groups
  yourself, with no subagent.

### 4d. Code-review fix tickets

[gx-code-review](../gx-code-review/SKILL.md) files its approved findings through this skill. Fix
agents pay for every wrong detail, so:

- **Check each "Where to look" path against the diff before filing.** Open the file and confirm the
  symbol lives there, and that the fix goes through it (a fix named in `install_plan.go` may really
  belong in `syncSourceDir` in `cmd/skills/skills.go`). Give `file:func` and the component or helper
  file, not only the e2e files.
- **File one call per ticket**, body on stdin, and read the printed address before the next call:
  `gx tickets add <epic> --parent <id> --slug <slug> --type implement --blocked-by <ids> --expected-context-window <tokens> --body -`
- **Use real ticket ids, never batch numbers.** "Tickets 1 and 2 of this batch" means nothing to the
  agent. Write the printed ids (`14a`, `14b`) into later `--blocked-by` flags and bodies.
- **Chain tickets that touch the same file up front** with `--blocked-by <earlier-id>` (`14c` on
  `14b`, `14b` on `14a`; drop the flag when nothing blocks). Otherwise `add --body` refuses the file
  overlap; pass `--allow-file-overlap` only when it cannot conflict (separate rows of an index file).
- **Reject acceptance wording that contradicts an existing test.** Read each test the ticket must
  keep passing; "exit is clean" is wrong when an existing test requires an error exit. State which
  one wins.
- **Do not bundle unrelated fixes** into one ticket; split at the ticket size cap.

Then draft, write and publish: [publishing.md](publishing.md).
