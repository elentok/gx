---
name: gx-verify-epic
description: >-
  Check a finished epic in a running gx. Starts a temporary gx server on the fixture, works through
  the spec's Verification section, and records one pass or fail line per user story. Launched for
  tickets with `type: verify`. Not for changed-file checks; that is gx-verify.
disable-model-invocation: true
---

# gx Verify Epic

Check that an epic works in a running gx, after code review has merged. You drive the web UI and
the CLI and server verbs against a temporary server. You do not verify the TUI.

See [gx-local-tracker.md](../gx-local-tracker.md) for the `verify` ticket type.

Run `gx tickets validate <addr>` on the ticket first. If it fails, stop and fix its frontmatter.

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.

`gx tickets set --status done` is refused, and `--status done` is never yours to set: gx decides it
after you report `finished`. To close a follow-up use `gx tickets close`; the server closes every
other ticket, so do not ask a person.

## Roles

Every verify ticket keeps `type: verify` and has one of three roles. The body names it with a
`Role: part` or `Role: collect` line next to the `Round: N` line at the top. **No `Role:` line means
lone**, so the `ensure-verify` stub and older verify tickets are lone tickets.

- **Part**: checks its own stories and records every result. It never fixes, never commits, never
  judges scope and never opens tickets. The one exception is a gx-to-spec follow-up for an unclear
  story (step 1).
- **Collect**: checks nothing itself. It merges the parts' results, decides and opens work.
- **Lone**: checks like a part and decides like a collect ticket. One-part epics and the stub are
  lone.

Follow the steps below for your role. A part follows steps 1 to 4. A collect ticket follows step 1
and steps 5 to 7. A lone ticket follows steps 1 to 4, then steps 5 to 7.

## The verify part body

This is the one definition of a part's body format. gx-to-tickets and the collect step link here.

- `Round: N` and `Role: part`, one per line, at the top.
- The resolved spec path.
- The fixture scenario to start.
- Per story: its spec number, its text word for word, and its token estimate.
- Each story's Verification entry, word for word. A numbered item of the spec's Verification section
  goes under its story. Otherwise the entry is the shared block of the `(stories A to B, C)` heading
  (ranges or single numbers, or `(story C)`) that holds the story. A block ends before the next such heading or the `**Mock states**` list.
- Each shared block appears once, in `## Verification blocks`, under `### Block <k>: <heading>` with
  a `Covers:` line listing the stories of this part that it covers. A covered story says
  `Verification: Block <k>` instead of repeating it.
- Per Mock states line of the spec's Verification section: the line word for word (mock path, state,
  width, scenario, parts), and its estimate from `gx tickets verify-plan --table`.
- Each story block and each Mock states line ends with its own record command, with the unit key
  filled in and `<addr>` left literal: `gx tickets verified add <addr> --unit 'Story 3' --verdict
  <pass|fail|unchecked> --note '<note>'`. A Mock states line adds `--mock-label 'Mock <mock path>
  <state> <width>'`. A story that points at a shared block still ends with its own command. Parts
  written by hand carry it too.
- A next-round part also adds, per story, the finding and the fix ticket it rechecks, and the same
  record command.

Section names are free. The part writes its results under `## Results` (step 4).

**Part limit.** A verify part holds at most 45K tokens: the part base plus its items. This includes
every part you open by hand (cap-stop leftovers, corrected checks, next round). Split the stories
into more parts to stay under it. One story that is over the limit alone gets its own part.

## 1. Read the round and the inputs

- The epic slug is the middle part of the ticket address. Read the ticket with
  `gx tickets show <addr>`. Never open ticket files by path.
- The round counter is the `Round: N` line at the top of the ticket body. No line means round 1.

**Part.** Read only:

- its own ticket, and
- the epic's deviations: `gx tickets show <epic> --section "Spec deviations"`. Those bullets are
  deliberate, so do not report them as findings.

Do not read the spec. Open it, at the path in the ticket, only for these cases:

- A story is unclear (its text or Verification entry cannot be checked as written). Read only that
  story's lines, then file a follow-up for gx-to-spec with
  [gx-follow-up](../gx-follow-up/SKILL.md), unattended, each time.
- A story is added from a fix diff (next round, below). That read files no follow-up.

**Collect.** Read only:

- its own ticket: it holds `## Out of Scope` and, when it has one, a starting table (step 5),
- `## Results` from every verify ticket in its `blocked_by`, in one call:
  `gx tickets show <epic> --section Results --tickets 31-46`. List lettered part ids
  comma-separated, one by one (`--tickets 31-46,18b,21c1`); a range takes numbers only.
  `--section` replaces hand-built `sed` or `head` loops over `gx tickets show`. And
- the epic's deviations, as a part does.

Do not read the spec. A collect ticket checks nothing itself, except the checks of one inline fix
(step 6).

**Next-round part.** Before you check anything, read the diff of the fix tickets in its
`blocked_by`. Add any other passed story whose code the diff changed: copy its text and Verification
entry from the spec into your ticket, in the format above. When its shared block is already in
`## Verification blocks`, only add the story to that block's `Covers:` line.

**Lone.** The spec is `docs/specs/<epic-slug>.md`, then `<epic-dir>/spec.md`. Read only its User
Stories and Verification sections. Read them in full. Never cut the output with `head`, `tail` or a
line limit, and if the tool says lines were elided, read that range again. If neither file exists,
the epic's other tickets stand in for the spec.

- Read the other tickets of the epic with `gx tickets show <addr>` to learn what was built. Their
  `## Spec deviations` bullets are deliberate, so do not report them as findings.
- If the spec has no Verification section, derive one: for each user story, pick the catalog flows
  from step 3 and the CLI or server checks it implies.
- The Mock states list is part of the Verification section. Read it with the stories, and check its
  lines like a part does (step 4). Without `testutil/gxfixture` (step 2), skip the list.
- If the epic has no web, CLI or server change, close the ticket now (step 7, clean round).
- Note the spec's `## Out of Scope` section. A lone ticket without one in its own ticket copies it
  from the spec when it opens a collect ticket (step 6).

**Lone with no story list** (added by hand, or the stub). Before you look for the spec, run
`gx tickets slices show <project:epic>`. A non-zero exit means the epic is no Slice: continue as
above. On a Slice:

- Try `docs/specs/<design-slug>.md` before `<epic-dir>/spec.md`, where `<design-slug>` is the bare
  slug of the `design:` line.
- Judge only the stories on the `stories:` line, and their Verification entries. A later Slice's
  story that does not work yet is no finding and no follow-up. `all (whole spec)` means every story.
- `none (pure refactor)` leaves no story lines: run the full check, judge any failure as usual and
  close.
- Check a Mock states line only when a ticket of this Slice builds that state (its `## Mock check`).

No step checks the whole spec after the last Slice.

## 2. Start the server

**No gx fixture.** When `[ -d testutil/gxfixture ]` fails from the repo root, start no gx server and
skip the rest of this step. Run the Verification entries with the project's own CLI, test or dev
server commands. Stop any dev server before you finish.

Start the temporary gx server on the fixture, using the build-and-start steps in
[FIXTURE.md](../gx-ui-check/FIXTURE.md). A part uses the fixture scenario named in its ticket. Every part session starts
its own server; never share one. The fixture is isolated: it uses temp state dirs and never touches
real gx state. Start it in the background (`run_in_background`), never `nohup` or `&`. Stop it before you finish.

If the fixture does not start, that is a finding. A part records it under its results. A lone ticket
decides it like any finding (steps 5 and 6).

## 3. Map the diff to the flow catalog

A part skips this step: it runs the Verification entries in its ticket.

Without `testutil/gxfixture` (step 2), skip the flow-catalog mapping below. The full check still
applies.

Lone: the Verification section names the flows to run. As a backstop, also map the diff to the
catalog:

- `git merge-base main HEAD` is the fixed point. `git diff --stat <fixed-point>...HEAD` lists what changed.
- For each changed web, CLI or server area, find the catalog flows that cover it. Add any the
  Verification section missed.
- Run these flows and the feature checks, then the full check below.

Run `gx check --full` once per epic: in the lone ticket, or in the collect ticket when there are
parts. Pick one, and say which in your ticket. Send each failure through
[the failing-tests rule](../gx-failing-tests.md). A branch fault is a finding.

The one command, run in the background (`run_in_background`):

```
gx check --full --require-quiet
```

`--require-quiet` makes a loaded machine fail in seconds (exit 2, naming the load) instead of after a
long run. If it stops the run, wait for the load to drop and run it again; do not drop the flag.

- Plain command: no pipe, no `|| gx check --full` fallback. A failing check exits non-zero too, so a
  fallback starts a second full run.
- Do not wrap it in `scripts/proc-cap`. `gx check` already caps its own test processes, and the
  header of `scripts/proc-cap` says not to wrap `gx check`.
- Wait for the harness to say the background task ended. Do not start a Monitor for it.
- While it runs, start no other test, build or e2e run: they collide with it over processes and the
  Playwright results folder, and cause false failures. Do not `sleep` and poll. Do nothing until the
  "background task ended" notice.
- A failing check is a result to read. Send it through the failing-tests rule. Never run the check
  again because it failed.

Sort a flow that fails at HEAD with the steps in
[Sorting a failing test](../gx-failing-tests.md#sorting-a-failing-test). This is not an implement
ticket, so its Playwright exception does not apply. The base run there is
`gx brief -C webui playwright --base main <file> -g "<title>"`, at `git merge-base main HEAD`. A
flow that fails there too is not the epic's fault: record it as
`pre-existing, <addr of the follow-up>`.

When the spec names a time target for a check kind, compare the `gx check --full` line's time with it.
Read the Resolution the spec names, and write the result as a story line.

## 4. Run and record

- Run each selected flow and each CLI or server verb check from the Verification entry.
- Drive the browser by hand only for a gap no flow covers. Use text snapshots, not screenshots. For
  Mock states lines, follow `MOCK-CHECK.md` (below); its screenshots are allowed.
- A harness failure (the fixture crashes, a flow fails for a reason unrelated to the epic, a
  selector is stale) is a finding, like any other.
- Before you write a story's line, quote its text, and name the test or check that covers it. Read
  that test or run that check; do not infer it from a file name. A required check you skipped (such
  as a mutation check) leaves the story without a verdict.
- The line format is `- Story <n>: pass, <covering test or check>`, `- Story <n>: fail, <what
  failed>` or `- Story <n>: unchecked, <why>`. Use `unchecked` when you named no covering test or
  check, or did not run it. Never write `pass` for a story you did not read or verify.
- When one attempt shows that a check cannot pass as written (its runs cannot fit the load window it
  names, for example), write `- Story <n>: unchecked, cannot pass as written: <measured numbers>` and
  do not rerun it. This holds for a part and a lone ticket. The collect or lone ticket decides it
  (step 6). Never ask a person from a part for this.
- **Timing runs on a loaded host.** A story that measures how long something takes does not wait for
  a quiet machine, also when the spec says "on a quiet machine". Measure once, put the 1-minute load
  average of the runs on the story line, and report the result anyway: `pass` or `fail` by the
  measured numbers. Do not rerun it because of the load. For a Go package against a base ref, use the
  repo's timing script when it has one (`scripts/timing.sh <package> <base-ref>`). It runs both
  sides interleaved, adds a run under its own load and prints the medians with the load averages.
  This rule covers timing runs only: `gx check --full --require-quiet` (step 3) still waits.

**Mock states lines.** These steps apply only when the part (or lone ticket) has Mock states lines.
With none, skip this block: the epic verifies as before.

- Check each line like a story. Start the line's fixture scenario, screenshot the whole state section
  of the mock and the built page at the line's width, and compare them by eye. Follow the steps in
  [gx-ui-check/MOCK-CHECK.md](../gx-ui-check/MOCK-CHECK.md); do not copy them here.
- A missing mock file named by a Mock states line is an `unchecked` line plus a finding, never a
  silent skip.
- Write one result line per Mock states line, with the same verdicts as a story line (`pass`, `fail`,
  `unchecked`), in the format `- Mock <mock path> <state> <width>: pass, <what you compared>`.
  Record it with `--mock-label` ([Verified section](#verified-section)).
- A difference listed in the epic's `## Spec deviations` is not a finding.
- Any other look difference is a finding. Step 6 decides it like any finding, so it gets a fix ticket.

**Part.** Record each story in your own ticket only, right after you check that story, with one call
([Verified section](#verified-section)) and the spec's story numbers. Do not wait to record them all
at the end. When one run covers several stories (a batch of flows), record every covered story before
the next check. Run the block's own record command before you read the next story. Findings go below the result lines, with enough detail for someone else to fix them.
To add one, read the section with `gx tickets show <addr> --section Results`, write all of it plus
the finding to a scratchpad file with Write, then `gx tickets section <addr> "Results" - < <file>`
(never a heredoc, never edit the ticket file by path). A part never fixes, never commits, never
judges scope and never opens tickets.

**Lone.** Record the stories and findings the same way, in your own ticket.

**Human-only stories.** A story that needs hardware or a person (marked `needs_human` in the plan, or
plainly so) is not a reason to ask. Record it with `--verdict unchecked --note 'needs human'`
([Verified section](#verified-section)); an `unchecked` entry with a reason passes the finish check.
Its line stays `- Story <n>: unchecked, needs human` at a cap stop. A part only records its lines.

A lone or collect ticket opens no ticket for these stories. It appends one bullet per story to the
epic's `## Person-only checks` section: the story number, what to check and the expected result.
First read `gx tickets show <epic> --section "Person-only checks"` and skip every story already
listed there. Then run `gx tickets section --append <project:epic> "Person-only checks" -` with the
new bullets. Never run `gx tickets ask` for them.

A `needs human` story does not block a clean round, gets no extra part and no next round, and never
fails as "too large for one session".

### Blocked preconditions

A blocked precondition is something outside the repo that a check needs and that a person can remove
during the run, such as an expired agent login or a missing credential. It is not a human-only story
(above), where a person or hardware must do the check itself. These rules hold for a part, a lone and
a collect ticket.

- **Probe first.** Before a long check (a script or flow with such a precondition), run one scenario
  with a short timeout.
- **Look for an earlier ask.** When it fails on the precondition, run
  `gx tickets show <epic> --section Results`, also as a part. A `blocked:` line for the same blocker
  means the epic has already asked: do not ask. Record your blocked stories and
  carry on.
- **Ask once, at the first failing check.** Do not wait out the other scenarios. First record the
  results you have, and each blocked story with `--verdict unchecked --note 'blocked: <reason>'`
  ([Verified section](#verified-section)). Then run
  `gx tickets ask` following [gx-local-tracker.md](../gx-local-tracker.md)'s announce-and-stop rule,
  naming the blocker and what the person must do. End your turn.
- **After the answer**, probe again. If the blocker is gone, check the blocked stories. If it is
  still there or cannot be removed, each blocked story keeps
  `- Story <n>: unchecked, blocked: <reason>`. Do not ask again. Finish the other stories.

### Verified section

One call records a unit. Run it in your worktree:

```
gx tickets verified add <addr> --unit 'Story <n>' --verdict pass|fail|unchecked --note '<note>'
```

- It writes the `## Results` line `- Story <n>: <verdict>, <note>` and the `## Verified` entry
  `- <story> — <verdict> @ <commit>`, where `<commit>` is `git rev-parse HEAD`. An `unchecked` entry
  carries the note as its reason. Never write either line by hand.
- `<note>` is the covering check, the failure or the reason.
- Copy `--unit` from the unit key in the ticket's `## Stories` section (one key per numbered story
  and per Mock states line), and never edit `## Stories`. The command exits 1 and lists the valid
  keys when the key matches no `## Stories` unit.
- A Mock states unit also needs `--mock-label 'Mock <mock path> <state> <width>'`, which starts its
  result line.
- A second call for a unit or a label replaces its line and entry. Findings and `[history]` entries
  stay.

On a relaunch, start from that section. An entry counts only when its commit equals the current
HEAD and it is not an `unchecked` without a reason: trust it and skip that story. Check every
other story, including entries marked `[history]`. The launch note lists up to three groups:
"Skip these stories", "Re-check these stories" (the earlier verdict does not count at HEAD) and
"Not yet checked" (no entry).

### Part cap stop

When the session shows a finish-up prompt, stop checking.

**Interrupted commands.** Check what a command the stop interrupted did before you record or report
it. For example, check whether an interrupted `gx tickets add` created the part before you open it
again or write that only some tickets are left to open. A check or story run that the stop killed is
not a pass. This holds for every cap stop below.

1. Record every story you have not checked with `--verdict unchecked --note 'cap stop'`
   ([Verified section](#verified-section)).
2. Stop the fixture server and any other background shell.
3. Report `gx tickets set <addr> --iteration-status finished --commitless true`.

### Part close-out

When every story has a line, stop the fixture server and any other background shell, then report
`gx tickets set <addr> --iteration-status finished --commitless true`. A part commits nothing.

### Lone and collect cap stops

A lone or collect ticket stops at the same finish-up prompt. Do the first steps of its list, then
stop every background shell you started (the fixture, for a lone ticket) before you report finished.
An inline fix is committed only in the step 6 order, with a green `gx check`. The
**Interrupted commands** rule of the [part cap stop](#part-cap-stop) applies here too.

- **Lone.** Record every story you have not checked as in step 1 of the part list.
  Open extra parts for the unchecked stories plus a collect ticket, all with the same `Round: N`
  (step 6). Write your results into that collect ticket as its starting table (step 5), and copy
  `## Out of Scope` into it. Do not name
  this ticket in its `blocked_by`: the collect ticket is its child, and a blocker waits on its whole
  fork subtree. Report `gx tickets set <addr> --iteration-status finished --commitless true` (drop
  `--commitless` if you committed an inline fix).
- **Collect.** Write the current table with the decisions made so far into your own ticket. Then open
  a new collect ticket for the same round, same `Round: N`, as a child: gx copies your table into it
  as its starting table. Step 6 covers copying `## Out of Scope` and setting
  `expected_context_window` and `blocked_by`. Report finished.

The rest of this skill (steps 5 to 7) is for a collect or lone ticket.

## 5. Merge the results into one table

A lone ticket uses its own results from step 4 as the part results.

Write one table for all stories into your ticket, under `## Table`, with
`gx tickets section <addr> "Table" - < <file>`. Use the spec's story numbers. Each Mock states line
gets a row too, labelled `Mock <state> <width>`. Columns:

| story | verdict | covering check | round last checked | finding, with fix ticket, follow-up or inline-fix commit |
| ----- | ------- | -------------- | ------------------ | -------------------------------------------------------- |

- Carry the previous collect ticket's table forward: start from the table in your own ticket and
  update only the rows the parts re-checked.
- Take each verdict and covering check from the parts' `## Results` lines. Keep `unchecked` for
  every story a cap stop left unchecked, and note the cap stop in its row. It stays `unchecked`
  until its extra part runs.
- Do not recheck a part's `pass`.
- Never drop a row. gx refuses a `## Table` write that lacks a row the section already has.

## 6. Decide and open the work

**Cap-stop leftovers.** For the unchecked stories (never the `needs human` ones), open extra parts
plus a collect ticket (the first one when you are a lone ticket) that names them in `blocked_by`, all
with the same `Round: N`. Each extra part keeps the [part limit](#the-verify-part-body).

- A story left unchecked for the second time in a round gets a solo extra part (one story).
- If that solo part also stops at the cap, mark the story `fail`, "too large for one session",
  record every other decision, open all other work first, then run `gx tickets ask` for it last (see
  step 7).

**Checks that cannot pass as written.** Such an `unchecked` story is not a cap-stop leftover. Decide
it like a finding, one of two ways, and name the choice in its table row:

- Correct the check. Open an extra part with a collect ticket, as for cap-stop leftovers, or use the
  next round if one opens anyway. The part carries the corrected check text in place of the
  Verification entry, within the [part limit](#the-verify-part-body).
- Accept it as `unchecked`, with the reason in the table and in the `### Summary`.

In both cases no new part repeats the same wording.

**Findings.**

- Exactly one small finding (30 changed lines or fewer, at most 2 files): fix it inline, in the order
  below. Name the commit in the table row. A small missing flow or scenario follows the same size
  rule.
  1. Edit the code.
  2. Rerun the check that failed. When that was `gx check --full`, rerun only the failing test, flow
     or guard.
  3. Run `gx check` on the changed files: no `--full`, no `--kind`, in the foreground, unpiped, with
     a shell time limit of 600000 ms. It must pass. It rewrites format. Run it only after the
     background `gx check --full` has ended. If the call moves to the background, follow
     [A check that outlasts the shell limit](../gx-local-tracker.md#a-check-that-outlasts-the-shell-limit).
  4. Commit everything, including what `gx check` rewrote, with the subject
     `<epic>/<ticket id>: <what changed>`.
  5. Report `finished` at close-out (step 7).
- Any edit after the green `gx check` (a test, a doc comment, a story test) needs another `gx check`
  before its commit, because the finish gate wants a passing run of the final tree. A `--kind` run
  does not count.
- Never ask a person to accept an unchecked inline fix. If `gx check` still fails after the fix, sort
  the failure with [the failing-tests rule](../gx-failing-tests.md). If the fix cannot be made green,
  revert it and open a fix ticket for the finding.
- Otherwise, one child fix ticket per finding, or per group of findings that name the same fix. Do not
  fix some findings inline and open tickets for others.
- A finding outside the epic's scope goes to gx-follow-up ([gx-follow-up](../gx-follow-up/SKILL.md),
  unattended), not to a fix ticket. Judge it against the `## Out of Scope` section in your own
  ticket: a finding that section covers is out of scope. The table names each follow-up.
- A fix ticket for a finding about look or layout (a difference from the mock) must carry a
  `## Mock check` section: the mock path plus the width to check, in the format of `## Mock check`
  in [gx-to-tickets](../gx-to-tickets/writer.md) (Mock file, States at width, Parts, Fixture
  scenario). Without it the implementing agent never opens the mock or a browser.

**Next round.** Open `Round: N+1` when there are fix tickets, or when the inline fix's rerun failed
or touched code of other passed stories, within the round cap below. Only a fix round raises N.

An unchanged blocker ([Blocked preconditions](#blocked-preconditions)) opens no round and no extra
part. Its stories stay `unchecked`, with the reason in the table and in the `### Summary`.

- Open next-round parts in the format of [The verify part body](#the-verify-part-body), covering the
  failed and unchecked stories (not the blocked ones, the `needs human` ones, nor the ones accepted
  as `unchecked`) plus every passed story you expect a fix to touch, judged from the finding. Each
  story carries its finding and fix ticket. Each part names its fix tickets in `blocked_by`. Split
  them into as many parts as the [part limit](#the-verify-part-body) needs.
- Also open a new collect ticket, `Round: N+1`, that names the new parts in `blocked_by`. gx copies
  your table into it (see "Opening tickets").

**Round cap.** From `Round: 3` on, a next round has limits:

- `Round: 3` or `Round: 4` with stories still failing: if every failing story has a clear fix ticket
  (a named cause and a concrete change, opened by this ticket now), open the next round without
  asking.
- If any failing story has no clear fix ticket, open no next round and ask. This includes load-only
  failures, flaky results and a check that cannot pass as written, unless you accepted that check as
  `unchecked`.
- `Round: 5`: never open round 6. Ask if stories are still failing or need a recheck.

To ask, first open the other fix tickets and record every decision. Commit anything green, write the
body, then run `gx tickets ask` following [gx-local-tracker.md](../gx-local-tracker.md)'s
announce-and-stop rule. The question names the stories without a clear fix ticket, or at `Round: 5`
the stories still failing or needing a recheck. End your turn. Do not report `finished`.

**Opening tickets.** Use `gx tickets add <epic> --parent <this ticket id> --slug <slug>
[--type verify] [--blocked-by <ids>] --expected-context-window <tokens> --body -`.
`<tokens>` is full tokens (`57000`), never K (`57`); values under 1000 are rejected.

- `add --body` refuses an `implement` ticket that names the same file in `## Where to look` or
  `## Test seams` as another open `implement` ticket it is not chained to. Add the `--blocked-by`
  edge. Pass `--allow-file-overlap` only for overlaps that cannot conflict, such as separate rows of
  an index file.
- Every ticket you open is your child. Nothing about it is recorded on this ticket.
- Each gets `expected_context_window`: the sum of its per-story estimates plus the base (parts, at or
  under the [part limit](#the-verify-part-body)), or the collect estimate (collect tickets).
- Every collect ticket you open gets a copy of `## Out of Scope`: from your own ticket, or for a
  lone ticket without one, from the spec.
- Write your own final `## Table` before you open a collect ticket. When you add a `--type verify`
  child with `Role: collect`, gx copies your table, without `### Summary`, into it as its starting
  table. Do not retype it into the body. Only a lone cap stop writes the starting table in the body,
  because its own ticket has no table yet.

## 7. Close out

- Stop the server and any other background shell.
- Write a `### Summary` under `## Table` before you report. Keep it short: what you ran (lone), the
  result per story, what you did about findings (inline commit, tickets and
  follow-ups opened, or none), the stories left to a person (`needs human`), and anything you
  skipped.
- **Round cap ask** (step 6): ask as the round cap says. Skip the `finished` reports below.
- **Cap-stop solo failure** (step 6): open all other work first, then run `gx tickets ask` last, with
  the same steps as the round cap ask.
- **Clean round**: every story passes and every finding was fixed inline with a passing rerun that
  touched no other passed story's code, or sent to gx-follow-up. Blocked and `needs human` stories do
  not stop a clean round. Report
  `gx tickets set <addr> --iteration-status finished --commitless true`, unless this ticket made the
  inline fix.
- **Inline fix or tickets opened**: if you fixed inline, run `gx check` and then commit, in the step
  6 order. Report `finished` in a later tool call, without `--commitless` only if you committed.

Before you report `finished`, append your entry to `## Iteration summaries`
([format](../gx-local-tracker.md#iteration-summaries), inlined here so you need not look it up):
`gx tickets summary add <addr> --did '...' --went-wrong '...' --decisions '...' --left '...' --red-first '...'`.
The five flags are the bullets `Did`, `Went wrong`, `Decisions`, `Left`, `Red-first`
(`yes: <the failing assertion line>`, `no: <reason>` or `n/a: <reason>`), one line each. Single-quote
the values, so the shell expands nothing in them. gx writes the heading and keeps earlier entries.
