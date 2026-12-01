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
in the area you're touching. Use no separate explore or draft subagent: you write the plan, and the writers (step 4c) explore.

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

**Never publish person-only work.** Publish no ticket or acceptance criterion that only a person can
do (real hardware or device, a check by eye no tool can drive, a human sign-off). Once the epic
exists, add it to `## Person-only checks`, one bullet per check (what to do, what a pass looks like):
`gx tickets section <project:epic> "Person-only checks" --append -`. Human-only verify stories stay planned.

### 4. Ticket bodies

Every body follows [writer.md](writer.md): the template, the test seam and "Where to look" rules and
the claim checks. It is the one source for them. Writer subagents read only that file. Read it
yourself before you write a body (under 4 tickets, a code-review fix, a mid-flight fork).
`publish` fills in the `{{commit}}` of a caller list.

### 4c. Draft the bodies

Write a plan file (YAML) in the scratchpad:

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

Then run:

```sh
gx tickets draft <project:epic> --plan <plan.yaml>
```

For a Design, gx keeps the manifest and the body files in `drafts/` in the map's ticket-store folder.
For an epic with no Design, add `--manifest <manifest.yaml>`; the bodies go next to it. Use the
printed `manifest:` path in every later command. `draft` refuses a plan that breaks the writer rules,
writes a body skeleton per ticket, checks the paths and symbols the plan names and prints the
environment facts.

**Under 4**: follow writer.md for every body, then hand in each one with
`gx tickets draft submit <project:epic> <slug>` (add `--manifest <file>` when `draft` took it).

**4 or more**: start all writers together, in waves where the harness limits parallel subagents
(see [Skill conventions](../gx-local-tracker.md#skill-conventions)). Use the model from
`gx agent model worker`.

- **Claude**: set `subagent_type: gx-writer` on the Agent call, and give it a description that starts
  with `writer N`.
- **Codex**: a normal subagent with no agent type. Set `task_name: writer_N`; a retry may use
  `writer_N_2`.

A writer's prompt holds:

- The full path of [writer.md](writer.md), with the instruction to read it first and no other
  gx-to-tickets file.
- The exact submit command, with the epic address and `--manifest <file>` when `draft` took it.
- Its ticket slugs and body file paths, the spec path and the plan facts those tickets need.

Print a start line `writers started: writer 1: <tickets>, ...`, then `writer N finished` as each one
ends.

**After all writers finish**, fix the plan facts they reported and run `draft` once more. It keeps the
writers' parts, checks every handed-in body again and exits non-zero with the refused ones. Fix those
bodies and submit them again.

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

### 5. Quiz the user (only when a trigger fires)

Run `gx tickets publish <project:epic> --manifest <file> --dry-run` first: trigger 3 needs its output.
Skip the quiz unless one of these triggers fires:

1. A ticket estimate is over 45K tokens.
2. The breakdown has a prefactor or wide-refactor ticket.
3. `publish --dry-run` prints a "consider splitting" line.
4. The spec does not name the slices, so you guessed the split.

Always skip it when running unattended (e.g. inside ralph-loop): publish the breakdown as drafted
and let the tickets themselves carry the record of what was decided.

After a skip, publish (step 6), print the breakdown table (title, blocked by, estimate, test seam
files) and the epic Summary, then print `quiz skipped: no trigger fired` (or name the trigger that
fired, if you ran the quiz). Open the epic; do not hold it as `draft`. The person corrects it in chat
or in a fresh run before the Queue-tab launch, and you edit the tickets with `gx tickets` commands.

When a trigger fires, follow [quiz-format.md](quiz-format.md) and iterate until the user approves the breakdown.

### 6. Publish the tickets

Write the whole breakdown as one manifest file and publish it with one call. `publish` creates the
implementation epic as a `draft` when it does not exist, so the scheduler cannot queue it before its
tickets exist. It also assigns the IDs, in dependency order:

```sh
gx tickets publish <project:epic> --manifest <file>
```

`publish` runs the claim lint of `gx tickets lint-claims <project:epic> --manifest <file>` and
refuses on a miss in an `implement` or `research` ticket; misses in a `verify` ticket are warnings.
Fix each miss ([writer.md](writer.md#what-submit-checks) says how to mark a planned name). If no
rewrite fits a false alarm, `--allow-claim-misses` skips claim misses only. Check the premises of a
body you wrote by hand before you publish it.

`publish` also enforces: an `implement` ticket needs a
non-empty `## Test seams`, a `## Where to look`, and a window at or under the cap. It also prints a
"consider splitting" line for a ticket with 5 or more acceptance criteria and 5 or more files; that
line never refuses a publish.

Add `--dry-run` first to print the IDs it would assign, without writing. Opening the epic is the
very last step, after the Summary, `ensure-code-review` and `ensure-verify` (end of this step).

The manifest is a YAML list with one entry per ticket. Each entry has these fields:

- `slug`: the ticket's slug.
- `type`: the ticket type, for example `implement`.
- `blocked_by`: the tickets it depends on. List slugs from this manifest, or a bare ID for a ticket
  that already exists. Never put a `/` in it. Leave it out when nothing gates the ticket.
- `expected_context_window`: the estimate from step 4.
- `from`: optional. The address (or a list of addresses) of the follow-ups this ticket promotes. Publish checks every one
  is a draft or open follow-up of the project, stamps them as the ticket's `original_address`, and
  archives them last as `promoted`.
- `body`: the ticket body file, which follows [writer.md](writer.md).

`publish` replaces each `{{slug}}` with that ticket's ID, and refuses one that names a ticket the
entry is not blocked by, unless `--allow-unordered-refs`. `draft` writes the manifest: change it with
a file edit, and write one by hand (in the scratchpad) only when no `draft` made it. Never edit a
ticket file by path (see "Write a body once" in the tracker).

Always write a `## Summary` on the epic as part of publishing. Never skip it, never block publishing
on it, and never copy a map Destination into it:

```sh
gx tickets section <project:epic>-impl Summary -
```

- One paragraph, at most 3 sentences and about 60 words, in B2 English and in `GLOSSARY.md` terms.
- Say what the epic delivers and why, from the user's view. No ticket numbers, file paths or code
  names.
- Source: the spec's Problem Statement and Solution (after review amendments), rewritten, not
  copied. With no spec, summarize the plan or the conversation. With no clear summary, still write
  one from whatever is available.
- An unattended run (step 5 is skipped) publishes the summary as drafted.

Work the **frontier** (see [gx-local-tracker.md](../gx-local-tracker.md)): any ticket whose blockers
are all done. For a purely linear chain that means top to bottom.

Do NOT close or modify any parent/source ticket this epic was generated from.

An epic is either hand-driven or loop-driven, never both. When the source you're breaking up is a
wayfinder map, publish the implementation tickets into a **new** epic directory — never into the map
epic's own `issues/` (a `kind: map` epic, which the server never schedules). A map's tickets are
decisions its author resolves by hand, through `gx tickets set`; implementation tickets are claimed and closed by ralph-loop, which takes ownership
of `status` for the whole epic it runs. Putting both kinds in one directory puts two writers on the
same status field.

`publish` validates every ticket and prints the failures. For a ticket added with `gx tickets add`,
run `gx tickets validate <addr>` on it before considering it published. Fix any reported error and
re-validate until it passes. Do not publish a ticket that fails validation.

`gx-implement` can also fork tickets **mid-flight**, when one outgrows its budget: same template and
publishing mechanics. See [gx-local-tracker.md](../gx-local-tracker.md)'s mid-flight forking section
for the numbering, blocking-edge, and `parent` mechanics.

If the breakdown appends a trailing `type: code-review` ticket, run
`gx tickets ensure-code-review <epic-slug>` instead of publishing it by hand (a no-op if one exists).
Skip it only if the user asked for a second code-review ticket.

If the spec's `## Verification` section lists new flows or scenarios to write, turn each into an
implementation ticket. The verify ticket runs them; it writes one only when small (see gx-verify-epic).

#### Verify tickets

After the implement and code-review tickets, split the spec's user stories into budgeted verify
tickets. Skip this and `ensure-verify` when the epic has no user-visible behavior, meaning the spec
changes no web, CLI or server behavior (a docs-only, skills-only or refactor epic). The spec for epic
`<name>-impl` is `docs/specs/<name>.md`; this is the resolved spec path.

**Plan the verify tickets** with `gx tickets verify-plan <project:epic> --plan <file> --manifest
<manifest>`; the plan format and entry shapes are in [verify-planning.md](verify-planning.md).
Publish the manifest once, together with the implement tickets. `gx tickets
verify-plan --table` prints the estimates. Do not copy them into the skill or the tickets.

Implement tickets keep their own rule (none without `testutil/gxfixture`, see "**Mock check rules.**"): add 14000 to `expected_context_window` per mock state in the
ticket's `## Mock check` (it covers seeding, fixture start and web-build, so name the seeding mechanism
in the ticket), and allow at most 4 mock states per implement ticket. Both the 14000 and the
cap count mock states: one state section of the mock file, one name at one width. Over the cap,
split the ticket. The first ticket builds the parts and checks the first 4 states. A follow-on
implement ticket, blocked by the first, checks the remaining states and fixes what differs.

**Verify acceptance criteria must apply.** An autonomous verify ticket gets no acceptance criterion
that cannot apply to the epic's project, such as "checked in a running gx" on a non-gx epic.
After `publish`, run `gx tickets ensure-verify <epic-slug>`. It is a no-op when the epic already has
a verify ticket.

Last, once every ticket is written and validated, the Summary is written and `ensure-code-review`
(and `ensure-verify`, when it ran) have run, open the epic you created as a draft: `gx tickets set <project:epic>-impl --status open`.
Nothing comes after this call.

**Mock check rules.** No `testutil/gxfixture`: plan no mock units and no 14000 per mock state. Else name the
gxfixture scenario for every mock state; if none exists, add an implement ticket that creates it and
block every ticket that checks it. Read "Fixture-unrenderable states" in `webui/e2e/CATALOG.md`: never
list a fixture-unrenderable state in `## Mock check`. Add one styling facts line per part from the mock HTML.

### Frontmatter fields

See [gx-local-tracker.md](../gx-local-tracker.md) for the full field reference. New tickets are
published as `open` unless instructed otherwise, with no `--blocked-by` when nothing gates them —
`gx tickets add --body` writes the body, the fields and the status in one write, so there's no window where an
empty ticket is schedulable. Without `--body`, the stub is
`draft`; fill in the body first, then `gx tickets set <addr> --status open` to publish it.

`parent` is only for descendants — a mid-flight fork or a code-review fix ticket — and is written on
the descendant alone, with `--parent <id>` on `gx tickets add`, never a later `gx tickets set`
(the scheduler can claim the ticket in between); a ticket published from a plan or spec has no `parent` and records nothing
about the tickets that follow it.
