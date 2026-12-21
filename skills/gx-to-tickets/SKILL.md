---
name: gx-to-tickets
description:
  Break a plan, spec, or the current conversation into a set of tracer-bullet tickets against gx's
  local markdown tracker, each declaring its blocking edges and its approved test seams.
disable-model-invocation: false
---

# gx To Tickets

Break a plan, spec, or conversation into a set of **tracer-bullet tickets**, each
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

Make that first guess with the [ticket sizing guide](../gx-ticket-sizing.md), then apply the
multiplier. Budget for the work, not just the diff size. A ticket that only adds ~150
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
  or more acceptance criteria with 5 or more files; a warning means you re-check the ticket first.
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

If an earlier run may have drafted this epic (a Design with a manifest in its map's `drafts/`, or a
`--manifest` file), first follow "Resume a draft" in [retry-and-resume.md](retry-and-resume.md).

### 1. Gather context

Work from whatever is already in the conversation context. If the user passes a reference (a spec
path, a ticket address) as an argument, read its full body (`gx tickets show <addr>` for a ticket).

#### No spec mode

When the input is follow-up bodies and no spec, the input is the bodies
themselves. In this "no spec" mode: skip `verify-plan`, `ensure-verify` and the quiz (the "spec does
not name the tickets" trigger does not apply); no verify ticket is made. The plan and its `writer`
numbers work as in step 4. With no Design, `draft` and every `draft submit` take `--manifest <file>`.
After the last `draft` run (a re-run drops it), give each manifest entry
`from: <address of the follow-up>` (a list for a group). Run `ensure-code-review` for the ready epic, then
`gx tickets set <epic> --status open` last, only if the epic is still `draft` (a re-run publishes into
the epic it already made). `expected_context_window` is the follow-up's estimate (summed for a group, one per split part); `verify-plan --table` figures are not implement estimates.

### 2. Explore the codebase (optional)

If you have not already explored the codebase, do so to understand the current state of the code.
Ticket titles and descriptions should use the project's domain glossary vocabulary, and respect ADRs
in the area you're touching. Use no separate explore or draft subagent: you write the plan, and the writers (step 5) verify
your pointers.

**Keep pointers.** While you explore, note per ticket the files, symbols and line ranges a writer needs:
entry points, test helpers, the function that decides the current behaviour. After `draft`, write them
to a pointers file next to the manifest: a `<slug>:` line per ticket, then one indented pointer per line
(`path`, `path:Symbol`, `path:12-40`). `gx tickets draft context` turns them into a pack, so a writer
reads the pack and not seven copies of the same files. It reads symbols of Go, TypeScript and Python
files; for other files a symbol gets rg hits.

**Code areas.** In a Design, first read the map: `gx tickets show <project:epic> --section "Code areas"`
(the epic without `-impl`). With that section, cut tickets inside its areas, group them by area and
do not explore the whole code again. With no section, explore the code yourself, and name no `area`.

Look for opportunities to prefactor the code: "Make the change easy, then make the easy change."
If a ticket will move code out of a package or free N lines or files, read
[prefactor-tickets.md](prefactor-tickets.md) before drafting it. Tickets that add entries to one registry file (for example `testutil/gxfixture/catalog/scenarios.go`)
conflict at cherry-pick. Name that file in each ticket and chain those tickets with `blocked_by`. If
the chain would be longer than about 3, add a prefactor ticket first that splits the registration.

### 3. Draft tracer-bullet tickets

Break the work into **tracer bullet** tickets.

<tracer-bullet-rules>

- Each ticket cuts a narrow but COMPLETE path through every layer (schema, API, UI, tests) —
  vertical, NOT a horizontal cut of one layer
- A completed ticket is demoable or verifiable on its own
- Each ticket is sized to fit in a single fresh context window
- Any prefactoring should be done first
- A pnpm scaffold ticket must commit `allowBuilds` for its build tools in `pnpm-workspace.yaml`

</tracer-bullet-rules>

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

**Wide refactors are the exception to tracer bullets.** When one mechanical change breaks so many
call sites that no tracer-bullet ticket can stay green, read [wide-refactors.md](wide-refactors.md)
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
`-g <flow>` (see `gx-ui-check`). This holds for implement tickets too: when a ticket's Test seams
touch `webui/e2e/*.e2e.ts`, add the line "Load `gx-only-e2es` and `gx-playwright-tests` before
editing a flow" to its body.

A ticket that renames or removes a `data-mock-part` value or `data-testid` lists the e2e specs using
the old value (from `rg` in `webui/e2e`, not memory) and scopes them in. Never list their flows under
"Should pass unchanged".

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

**Never publish person-only work.** The [ticket writing rules](../gx-ticket-writing.md) define it.
Once the epic exists, add it to `## Person-only checks` (on a split, of the Slice epic that holds its work), one bullet per check (what to do, what a pass looks like):
`gx tickets section --append <project:epic> "Person-only checks" -`. Human-only verify stories stay planned.

### 4. Write the plan

If the spec's `## Verification` section lists new flows or scenarios to write, turn each into an
implementation ticket. The verify ticket runs them; it writes one only when small (see gx-verify-epic).

**Mock sizing rules.** For an implement ticket, add 14000 to `expected_context_window` per mock state
in its `## Mock check` (it covers seeding, fixture start and web-build, so name the seeding mechanism
in the ticket), and allow at most 4 mock states per implement ticket. Both count mock states: one state
section of the mock file, one name at one width. Over the cap, split the ticket. The first ticket
builds the parts and checks the first 4 states. A follow-on implement ticket, blocked by the first,
checks the remaining states and fixes what differs.

**Mock check rules.** No `testutil/gxfixture`: plan no mock units and no 14000 per mock state. Else name the
gxfixture scenario for every mock state; if none exists, add an implement ticket that creates it and
block every ticket that checks it. List a state only in the ticket that builds what makes it visible,
with its fixture or seed work in that ticket or one that blocks it. Read "Fixture-unrenderable states" in `webui/e2e/CATALOG.md`: never
list a fixture-unrenderable state in `## Mock check`. The ticket's writer adds `### Styling facts`
there ([writer.md](writer.md)), not the plan. Parts: [mock-parts.md](mock-parts.md).

Write the plan file (YAML) in the scratchpad:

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

Other ticket keys: `type`, `mock_states`, `changed_symbols`, `changed_fields`, `make_targets`,
`helpers`, `migrations`, `playwright` (a list of `{file, flows, grep}`). gx refuses any other key, so
a ticket's scope goes to whoever writes its body, not into the plan. A `mock_states` line reads
`<mock file>, <state>, <width>, parts: <parts>`. Name every test file each ticket's seams will use in
`test_files`.

**Slices.** For a Design's plan, follow [splitting.md](splitting.md): when to split it, the `slices:`
and `no_split_reason` keys, and the split card. A run with no Design never splits.

**`area`.** When the map has a "Code areas" section, every agent-written ticket has an `area` key: one
area's name from its `###` headings, or `none`. `draft` copies that block into the body under
`## Area pointers`. A `miss:` for a pointer path that does not exist means the map is stale: fix the
section with `gx tickets section <project:epic> "Code areas" -` and re-run `draft`.

**Writers.** Verify tickets do not count as agent-written.

- **Under 4 agent-written tickets**: name no `writer`. You write the bodies.
- **4 or more**: name a `writer` (1, 2, ...) on every agent-written ticket. Group the tickets by code
  area, so that one writer explores one area: tickets with the same `area` share a writer where the
  cap allows. A writer gets at most 3 tickets. Pick the groups yourself, with no subagent.

The plan file takes no pointer keys, so the pointers file and each writer's user stories go in its
prompt (step 5). Where the Design left a ticket's code unexplored, say so in
the prompt: that writer searches for it, within its cap.

Every ticket body follows [writer.md](writer.md), including bodies you write yourself. Code-review fix
tickets follow [fix-tickets.md](fix-tickets.md) instead.

### 5. Draft, write and publish

With the plan written, follow [publishing.md](publishing.md): draft, writers and hand-in, quiz,
publish, Summary, verify tickets and frontmatter fields.
