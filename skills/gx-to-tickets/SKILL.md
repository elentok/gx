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
`from: <address of the follow-up>` (a list for a group; a group body needs one `### From <address>` group with at least one `- [ ]` item
under `## Acceptance criteria` per member, and `publish` refuses it otherwise). Run `ensure-code-review` for the ready epic, then
`gx tickets set <epic> --status open` last, only if the epic is still `draft` (a re-run of the same
Triage publishes into the epic it already made). `expected_context_window` is the Triage row's
estimate (summed for a group, one per split part); `verify-plan --table` figures are not implement estimates.

### 2. Explore the codebase (optional)

If you have not already explored the codebase, do so to understand the current state of the code.
Ticket titles and descriptions should use the project's domain glossary vocabulary, and respect ADRs
in the area you're touching. Use no separate explore or draft subagent: you write the plan, and the writers (step 4d) explore.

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

### 4. Declare each ticket's test seams

Every `implement` ticket must declare its **approved public test seams** under a `## Test seams`
heading. Verify and research tickets have no such section. Any non-blank line under the heading
passes, including `none — <reason>`. The seams are the public interfaces `gx-tdd` (or whatever implements the ticket) is allowed to test against. This
skill runs unattended under ralph-loop, so the seam decision has to be made now, in the ticket, not
negotiated live with a human later.

For each seam, name the interface and what behavior it should demonstrate — not a specific assertion
or test name. If no automated seam is appropriate for a ticket (pure documentation, a design-only
split, exploratory research), write an explicit `none` entry with the rationale — never leave the
section silent.

A seam may name the narrow `gx brief` command (e.g. `gx brief go-test -run 'TestX' ./pkg`) as an
iteration hint. It is not the end-of-ticket check: that is always `gx check`.
Write web commands as `gx brief -C webui vitest <paths>` and `gx brief -C webui tsc`; never `cd` plus
`npx`, `npx`, or bare `pnpm exec` (denied). Vitest paths are `webui`-relative in the command, not repo-root.
For a package near a `sizeguard` limit, name its line cap in Test seams.

For a ticket that changes **skill text**, the seam is one shared test file per skill area (extend the
existing one, e.g. `skills/skilltext/mock_rules_test.go`), and each phrase is asserted once. Name the anchors as
structural (headings, link paths, selector names, numbers), never long prose.

For a **bug-fix ticket**, the regression seam must also say "the test must fail on the old code" and
name the test form the Decisions chose (table test, server-level test, ...). A test that passes on
the old code proves nothing. A test that reads a new field or calls a new function cannot run on the
old code: it does not compile. For such a seam write "must fail to compile or fail on the old code",
and the agent confirms the compile error as the red step. When a seam names `ClaimNext`, name the queue
step that feeds it too (e.g. `h.Client.QueueAdd(...)`), or the test never reaches the branch under test.

A required red proof that cannot be shown after a reasonable attempt does not pause the agent: it records the seam, what it tried and why it stayed green under `## Spec deviations`, then continues.
For every seam file, state what the agent cannot guess:

- **Test environment**: name the environment of each seam file (read its first lines for
  `// @vitest-environment node`). A seam that checks the DOM (`data-state`, roles) in a node-environment
  file cannot be met; name a DOM-environment file or say to add one.
- **Playwright filters**: give a `-g` pattern that matches the full test title. Check it with
  `gx brief -C webui playwright <file> <flow numbers>`. A `^` anchor finds no tests, because Playwright
  matches `-g` against the full title, which starts with the project and file prefix.
- **Playwright skill**: when the seams include a Playwright file, tell the agent to load
  `gx-playwright-tests` (its rules on waits before state reads and on `-g` filters). For gx's own
  rules, point it at the `.ai/index.md` Testing section.
- **Generated files**: when the ticket says "regenerate", name the exact command (e.g.
  `make web-types`) after checking the Makefile target exists.
- **Mock path**: for a ticket that builds from a stored mock, give the mock HTML path
  (`$(gx tickets root)/<map>/mocks/<file>.html`), not only its name.
- **Examples against the helper**: when a ticket reuses a predicate or helper (e.g.
  `!needsTranscript(failure)`) and also gives examples of what it shows or hides, read the helper and
  check each example against it. If they disagree, say which one wins.

### 4b. Write each implement ticket's "Where to look" map

Every `type: implement` ticket must carry a `## Where to look` section. You already have this from
the planning pass; the implementing agent starts cold and otherwise overruns its context
rediscovering it, then misses shared fixtures and fails the full suite late.

- **Entry points**: `file:func` where the change starts.
- **Test helpers**: the existing helpers and fakes for each named seam (not just "the server with
  runnerfake" — name the helper and the file it lives in).
- **Shared contract**: callers, tests and fixtures that depend on a contract the ticket changes, and
  which side of a package split (e.g. `server/` vs `ralphloop/`) each call site sits on.
- **Regression data**: inline any transcript or fixture the ticket relies on. Never point at another
  ticket for it.
- **Consumers of a changed field or enum**: when the ticket changes a wire field (JSON tag,
  `omitempty`), a schema field or an enum, run `rg` for the symbol and list every consumer: loaders
  and in-memory structs, server and CLI call sites, web code, and comments that mirror it (e.g. a
  "must match" note). Put every existing test that mentions it in Test seams, so the agent re-runs
  them instead of finding them by failure.
- **Removed or changed behaviour**: when the ticket deletes or changes behaviour, run `rg` for the
  removed names and the changed label or text across all tests, e2e flows and fixtures. Read every
  hit in full (no `| head`). List each affected test in Test seams, and give a scoped run (`-run`
  pattern or file list) that covers every hit. Don't scope by the new feature's name. When a hit is
  in an e2e flow, also name the e2e flows to run (`gx brief -C webui playwright <file> <flow numbers>`).
- **Caller lists are verified, not recalled**: build every list of call sites with gopls
  `go_symbol_references` (not from memory or a ticket's prose) and stamp it `verified at {{commit}}`;
  `publish` fills in the commit. If gopls is unavailable, use `rg` and label the list
  `not verified`, followed on the same bullet by the exact command that checks the claim.
- **Doc pointers**: cite only a doc section you opened and confirmed exists (file and heading). A
  pointer to guidance that is not there sends the agent searching.

### 4c. Check every claim against the code

A ticket that contradicts the code costs a deviation and several runs. `gx tickets draft` checks
the paths and symbols a plan names and stamps the caller lists (see 4d). The judgment checks below
stay yours. Cite the file (`file:func`) in the ticket next to each claim:

- **Current behaviour**: every sentence of the form "X shows / allows / hides / does Y". Read the
  function that decides it (e.g. an `isMergeable` or `isExpanded` predicate), not just the label.
  If the code or an existing e2e flow disagrees with the spec, say so in the ticket and state which
  one wins.
- **Migration numbers**: read the highest one now in use; never write "from 50 up" from memory.
  Ticket IDs are not written by hand: use `{{slug}}`.
- **Where a value is set**: when a ticket changes a field's value, name the function that sets it
  (e.g. where a message id is assigned), not only the files that read it.
- **Signature fallout**: when a hint says "do it as `other.ts` does", check that the pattern fits
  here. If the shared function must change (e.g. become generic), say so.
- **Wire shapes**: when the ticket reads a JSON payload, inline the field path (e.g. `message.usage.input_tokens`).
- **Helper prerequisites**: for each helper or fixture a ticket cites, name its prerequisites (e.g.
  `StartWithStore` needs a seeded project via `servertest.WriteTicket`) and its return value (e.g.
  `CreateEpic` returns the epic dir).
- **Names a seam or hint relies on**: for a fake, helper or generated type that a seam or hint
  names, run the `rg` the implementing agent would run and confirm it hits. A seam that finds nothing is not a seam.
- **Seam reach**: the test a seam asks for must be able to use it.
  - Name each seam's test file and package, internal or external (Go: `package x` or `package x_test`; same idea elsewhere).
  - Read the declaration of every hook, function and fixture the seam relies on: it is exported, or
    the test is internal. If neither, change the seam, or say what the ticket exports or adds.
  - For a seam that needs setup, name the existing helper that provides it. With none, pick a cheaper
    seam, or put the new fixture in the ticket's scope and add its cost to `expected_context_window`.
- **Literal commands**: for a regenerate or test step, write the exact command (e.g. `go test
  ./schema -run TestSchema -update`), never "check the Makefile". Find it by running or reading
  the real target, not from memory.
- **Seam commands are dry-run**: before publishing, run each seam's command once (or its compile/
  `-run -list` form if the test does not exist yet) and confirm it resolves.
- **Reused helpers fit**: when a ticket says "reuse X", read X and check that it counts or covers
  what this ticket needs (e.g. a counter keyed by session ids cannot see other agents). If it does
  not fit, say so and name the change it needs.
- **Criteria vs must-keep-passing tests**: for a fix ticket, read each test the ticket says must
  keep passing and check every criterion against it. If a criterion contradicts a test, say which
  one wins. Give the exact site (`file:func`) of each change, never "where rows are rendered".
- **Wiring**: name the hidden registration points (route tables, allowlists, parity tests, the
  query-and-prop path that feeds a page) and give `file:func` for anything the ticket says only by
  line number or role. For a new server route, point at `.ai/index.md` "Adding a server route".
- **Test patterns**: keep a `-run` pattern as narrow as the seams allow. A broad pattern can hit the
  test-run time cap.
- **Behaviour that must not change**: list one seam per state or variant of that behaviour, not only
  the ones the ticket edits.
- **Line numbers**: name a symbol, not a line. Check the premises in [premises](premises.md) too:
  run each named flow on the base, label unrun facts `unverified`.

Before you publish, run `gx tickets lint-claims <project:epic> --manifest <file>` once. It checks
the `gx` commands and flags, file paths (also a plain `Spec:` line), `-run` patterns and flow ids that the tickets quote. A raw `go test` or `npx vitest` on a "Scoped run" line is also a miss. Fix each miss, or check that it is a false alarm.
`gx tickets publish` runs the same lint again and refuses on a miss in an `implement` or `research` ticket. Misses in a `verify` ticket are only warnings.
A name that the ticket or a blocker marks as created is shown as planned and is fine.

**How to tell a real miss from a false alarm.** A miss is real until you find a reason, often a name an earlier unpublished ticket creates. A bare mention plans nothing.
Mark it in that ticket's "What to build" or "Acceptance criteria": one of the whole words `new`, `add`, `adds`, `added` or `adding` on the same line within the five words before the name ("adds `x`", "a new file `x`"), or `(new` directly after it ("`x` (new)").
Mark a function name or `-run` pattern itself; for an unknown flag mark the flag, or its command on a line with the flag; for a flow write "new flow N". One mark covers later mentions.
Block on that ticket and keep the claim out of `verify` entries. If no rewrite fits, `publish --allow-claim-misses` skips claim misses only.

If no map applies, write an explicit `none — <rationale>`, as with test seams. Code-review fix
tickets follow the next section instead.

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

### 4d. Draft the bodies

Write a plan (slugs, titles, `blocked_by`, window, one-line scope) and run:

```sh
gx tickets draft <project:epic> --plan <plan.yaml> --manifest <manifest.yaml>
```

It writes the manifest and a body skeleton per ticket, checks the paths and symbols the plan names,
and prints the environment facts. Each skeleton has two TODO parts: "What to build" and the
acceptance criteria. Verify tickets do not count as agent-written.

- **Under 4 agent-written tickets** (bodies with TODO markers): write all bodies yourself in one pass.
- **4 or more**: start min(3, ticket count) writer subagents in one wave, with the tickets split
  evenly in manifest order. Use the model from `gx agent model worker`, on Claude and Codex alike
  (see [Skill conventions](../gx-local-tracker.md#skill-conventions)).
- **A writer** fills the two TODO parts of its bodies and explores the code it needs. It never edits
  slugs or `blocked_by`. It reports any missing plan fact (an edge, entry symbol, test file, mock
  state) to you instead. It fills bodies with Edit, never `sed -i`, `cat >` or a heredoc, one command per call.
- **After all writers finish**, edit the plan and re-run `draft` once. A re-run keeps the writers'
  parts.
- **Progress**: give each Agent call a description that starts with `writer N`. Print a start line
  `writers started: writer 1: <tickets>, ...`, then `writer N finished` as each one ends. Each writer appends one-line progress notes to `<manifest>.<writer>.log` next to the
  manifest.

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

`publish` enforces the authoring rules from steps 3, 4 and 4b: an `implement` ticket needs a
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
- `body`: the ticket body, from the per-ticket template below.

To refer to another ticket from a body, write `{{slug}}`; `publish` replaces it with that ticket's
ID. Name only tickets your entry is blocked by (describe a later one in words), or `publish` refuses
unless `--allow-unordered-refs`; `verify` and `code-review` bodies are exempt. Quote a literal as
`\{{`. Write the manifest to a scratchpad file with Write; never a heredoc, never edit a ticket file
by path (see "Write a body once" in the tracker).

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

<ticket-template>

```markdown
# <Ticket title>

## What to build

The end-to-end behaviour this ticket makes work, from the user's perspective — not a layer-by-layer
implementation list.

## Test seams

- Seam 1: the public interface and the behavior it should demonstrate.
- Seam 2: ...

(Or, when no automated seam applies: `none — <rationale>`.)

If the implementing agent drops or changes a seam named here, it must log that under `## Spec deviations`, with the reason.
For a ticket that changes gx CLI code, write its Run lines as `go run . <cmd>`: the installed `gx` is stale.

## Where to look

- Entry points: `file:func` ...
- Test helpers: ...
- Shared contract (callers, tests, fixtures): ...

(Or: `none — <rationale>`.)

## Mock check

- Mock file: `<full path>`
- States: `<state name>` at `<width>`, ...
- Parts this ticket builds: ..., each with a line of styling facts: colours, casing, placement, tokens
- Fixture scenario: `<gxfixture scenario>`

(Only on an implement ticket that builds part of a stored mock. A UI ticket that builds no mock
part has no `## Mock check`. A fix ticket for a look or layout finding also gets this section.)

## Acceptance criteria

- [ ] Acceptance criterion 1 (name the flow number or test name; label unrun premises `unverified`, with the checking command)
- [ ] Acceptance criterion 2
```

</ticket-template>

**Flake and timeout tickets** follow [gx-flake-tickets](../gx-flake-tickets.md): the acceptance
criterion names one exact `-run '^TestX$'` and one `-count`.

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

Avoid specific file paths or code snippets in the body — they go stale fast. Exceptions: the
`## Where to look` section, which exists to name them, and a
snippet from a prototype. If a prototype produced a snippet that encodes a decision more precisely than prose can (state machine,
reducer, schema, type shape), inline it and note briefly that it came from a prototype. Trim to the
decision-rich parts — not a working demo, just the important bits.
