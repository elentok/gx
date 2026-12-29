Follow the [Shell rules](../gx-shell-rules.md); a sub-agent prompt carries their short block.

## 1. Read the round and the inputs


**Collect.** Read only:

- its own ticket: it holds `## Out of Scope` and, when it has one, a starting table (step 5),
- `## Results` from every verify ticket in its `blocked_by`, in one call:
  `gx tickets show <epic> --section Results --tickets 31-46`. List lettered part ids
  comma-separated, one by one (`--tickets 31-46,18b,21c1`); a range takes numbers only.
  `--section` replaces hand-built `sed` or `head` loops over `gx tickets show`. And
- the epic's deviations, as a part does.

Do not read the spec. A collect ticket checks nothing itself, except the checks of one inline fix
(step 6).

**Lone.** The spec is `docs/specs/<epic-slug>.md`, then `<epic-dir>/spec.md`. Read only its User
Stories and Verification sections. Read them in full. Never cut the output with `head`, `tail` or a
line limit, and if the tool says lines were elided, read that range again. If neither file exists,
the epic's other tickets stand in for the spec. A ticket whose text says not to read the spec (the
verify of a fix) follows its own text instead.

- Read the other tickets of the epic with `gx tickets show <addr>` to learn what was built. Their
  `## Spec deviations` bullets are deliberate, so do not report them as findings.
- If the spec has no Verification section, derive one: for each user story, pick the catalog flows
  from step 3 and the CLI or server checks it implies.
- The Mock states list is part of the Verification section. Read it with the stories, and check its
  lines like a part does (step 4). Without `testutil/gxfixture` (step 2), skip the list.
- A lone ticket's fixture CLI checks use `gxfixture gx <scenario|pid> ...` (SKILL.md step 2), never
  the `gx` on PATH, and never cite a test you did not run in this session.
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

## 3. Map the diff to the flow catalog

Without `testutil/gxfixture` (step 2), skip the flow-catalog mapping below. The full check still
applies.

Lone: the Verification section names the flows to run. As a backstop, also map the diff to the
catalog:

- `git merge-base main HEAD` is the fixed point. `git diff --stat <fixed-point>...HEAD` lists what changed.
- For each changed web, CLI or server area, find the catalog flows that cover it. Add any the
  Verification section missed.
- Exception: a spec that names no flows (no Verification section, or one without flows) runs no e2e
  flow, and the backstop adds none. Report this under Spec deviations.
- Run the Verification section's e2e flows and the feature checks first, then the check command below.

The check command is `gx check --auto`. It reads the verify toggle `affected-verify` itself (the
`project.json` field wins, then the key in the repo's `.gx/config.json`, else `full`) and prints one
`auto:` line naming the run it picked: `gx check --full`, or `gx check --affected --since <trunk>`.
In a later collect round the affected run starts from the last passing `--auto` run of this epic
instead of the trunk, and the `auto:` line names that baseline (a sha, or the trunk when there is
none). Do not look for the toggle yourself, and never pick `--full` or `--affected` by hand.

Run the check command once per epic: in the lone ticket, or in the collect ticket when there are
parts. Pick one, and say which in your ticket, with the `auto:` line the run printed. Send each failure through
[the failing-tests rule](../gx-failing-tests.md). A branch fault is a finding.

The one command, run in the background (`run_in_background`):

```
gx check --auto
```

Do not pass `--require-quiet`, and never wait for the machine to go quiet: it is rarely quiet, and a
waiting ticket gets paused. On a loaded machine `gx check` warns and runs on. It also re-runs each
failing test once, alone; a test that then passes is a flake, listed as a warning, and the run is
not red for it. A test that fails again is a real failure: sort it with
[the failing-tests rule](../gx-failing-tests.md).

- Plain command: no pipe, no `|| gx check --full` fallback. A failing check exits non-zero too, so a
  fallback starts a second run.
- Do not wrap it in `scripts/proc-cap`. `gx check` already caps its own test processes, and the
  header of `scripts/proc-cap` says not to wrap `gx check`.
- Wait for the harness to say the background task ended, as
  [Skill conventions](../gx-local-tracker.md#skill-conventions) says for subagents and background
  checks. Do not start a Monitor for it.
- While it runs, start no other test, build or e2e run: they collide with it over processes and the
  Playwright results folder, and cause false failures. Do not `sleep` and poll. Do nothing until the
  "background task ended" notice.
- A failing check is a result to read. Send it through the failing-tests rule. Never run the check
  again because it failed.

**Flakes.** File each test that failed and then passed through
[gx-follow-up](../gx-follow-up/SKILL.md), unattended:

- This covers the check's `flaky test <name> failed, then passed when re-run alone` warning, a flow
  or test this ticket reruns and sees pass, and each `load flake` note on a `pass` line in the parts'
  Results (in a lone ticket, its own).
- Put the exact test or flow name in the title. An open follow-up with that test gets a "seen again"
  entry instead, as gx-follow-up says.
- The fail and the pass are the evidence: no extra rerun and no base run.
- File as soon as you read the warning or note, so a cap stop or a round-cap ask cannot lose it.
- The verdict does not change: a flake is still a warning, a `pass` line stays `pass`, the run is not
  red, and `finished` needs no `--check-failures` for it.
- A part that is not a lone ticket files nothing; its collect ticket does.

**Record a red one before you sort it.** A red flow or guard from the full check or a backstop flow
that no story covers goes into your ticket's `## Results` as a finding in the next call, before you
sort it. In a lone ticket, one that a story covers also follows the
[`fail` rule](SKILL.md#4-run-and-record). Say `not sorted yet` in each unsorted `fail` or finding. On
a relaunch, sort those lines first, even when the launch note says to skip the story. After sorting,
replace the record with the outcome: a flake is `pass` with the flake note, and a pre-existing
failure with no other covering check is `unchecked`, naming the follow-up.

Sort a flow that fails at HEAD with the steps in
[Sorting a failing test](../gx-failing-tests.md#sorting-a-failing-test). This is not an implement
ticket, so its Playwright exception does not apply. The base run there is
`gx brief -C webui playwright --base main <file> -g "<title>"`, at `git merge-base main HEAD`. A
flow that fails there too is not the epic's fault: record it as
`pre-existing, <addr of the follow-up>`.

When the spec names a time target for a check kind, compare the check line's time with it.
Read the Resolution the spec names, and write the result as a story line.

### Lone and collect cap stops

A lone or collect ticket stops at the same finish-up prompt. Do the first steps of its list, then
before you report finished, run `gxfixture stop <pid>` (a lone ticket's fixture) and stop every
background shell you started.
An inline fix is committed only in the step 6 order, with a green `gx check`. The
**Interrupted commands** rule of the [part cap stop](SKILL.md#part-cap-stop) applies here too.

- **Lone.** Record every story you have not checked as in step 1 of the part list.
  Follow **Cap-stop leftovers** in step 6 to generate and open the extra parts and open the collect
  ticket, all with the same `Round: N`. Write your results into that collect ticket as its starting
  table (step 5), and copy `## Out of Scope` into it. Do not name
  this ticket in its `blocked_by`: the collect ticket is its child, and a blocker waits on its whole
  fork subtree. Report `gx tickets set <addr> --iteration-status finished --commitless true` (drop
  `--commitless` if you committed an inline fix).
- **Collect.** Write the current table with the decisions made so far into your own ticket. Then open
  a new collect ticket for the same round, same `Round: N`, as a child: gx copies your table into it
  as its starting table. Step 6 covers copying `## Out of Scope` and setting
  `expected_context_window` and `blocked_by`. Report finished.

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
- Do not recheck a part's `pass`. Re-shoot only the Mock rows that are stale or missing: a verify
  part's fresh `pass` (same tree id and mock file hash) is not shot again, and an implement ticket's
  result never settles a verify row. A Mock row does not block the round.
- Never drop a row. gx refuses a `## Table` write that lacks a row the section already has.

## 6. Decide and open the work

For follow-on parts, write a YAML `stories` list with a `story` field per entry, for example
`stories: [{story: 3}, {story: 8}]`. `verify-parts --selection` reads the original counts, groups,
mock states and scenario from the Slice's retained round-one plan at
`$(gx tickets root)/<design>/verify-plans/<slice-epic>.yaml`. With structured Verification entries
and no retained plan, use `--plan <plan.yaml>` in place of `--selection <selection.yaml>` with the
full verify-plan format for the selected stories. `verify-parts` uses the same spec lookup as a lone
ticket in step 1.

**Cap-stop leftovers.** Select the unchecked stories, excluding `needs human` stories. Omit
`finding` and `fix_ticket`. Give each solo story below its own input file or hand-written part. Run
`gx tickets verify-parts <project:epic> --selection <selection.yaml> --round <N> --cap-stop` for each file
to pack them under the [45K part limit](part-body.md#the-verify-part-body) for the current round.
For hand-planned or derived checks that the command cannot render, [write the parts by hand](#write-follow-on-parts-by-hand)
in `Round: N` and leave out fix blockers. Open the parts and a collect ticket (the first one when you
are a lone ticket) that names them in `blocked_by`, all with the same `Round: N`.

- An `unchecked` story whose reason is only "read code" or "not run", with no cannot-drive reason,
  is a cap-stop leftover to rerun, not an accepted `unchecked`.
- A story left unchecked for the second time in a round gets a solo extra part (one story).
- If that solo part also stops at the cap, mark the story `fail`, "too large for one session",
  record every other decision, open all other work first, then run `gx tickets ask` for it last (see
  step 7).

**Checks that cannot pass as written.** Such an `unchecked` story is not a cap-stop leftover. Decide
it like a finding, one of two ways, and name the choice in its table row:

- Correct the check. Write the extra part by hand using [The verify part body](part-body.md#the-verify-part-body)
  and stay within its part limit. Put the corrected check text in place of the Verification entry.
  Open the part with a collect ticket for the current round, or use the next round if one opens anyway.
- Accept it as `unchecked`, with the reason in the table and in the `### Summary`. This is for
  stories only, never for a Mock row.

A state a verify ticket cannot reach gets a fix ticket whose `## Mock check` makes it reachable. A
missing mock file is a finding with a fix ticket. A state [handed to the mock review](SKILL.md) is
neither.

In both cases no new part repeats the same wording.

**Findings.**

- Exactly one small finding (30 changed lines or fewer, at most 2 files): fix it inline, in the order
  below. Name the commit in the table row. A small missing flow or scenario follows the same size
  rule. Write the fix by [gx-simple-code.md](../gx-simple-code.md).
  1. Edit the code.
  2. Rerun the check that failed. When that was `gx check --auto`, rerun only the failing test, flow
     or guard.
  3. Run `gx check` on the changed files: no `--full`, no `--kind`, in the foreground, unpiped, with
     a shell time limit of 600000 ms. It must pass. It rewrites format. Run it only after the
     background `gx check --auto` has ended. If the call moves to the background, follow
     [A check that outlasts the shell limit](../gx-local-tracker.md#a-check-that-outlasts-the-shell-limit).
  4. Commit everything, including what `gx check` rewrote, with the subject
     `<epic>/<ticket id>: <what changed>`.
  5. Report `finished` at close-out (step 7).
- Any edit after the green `gx check` (a test, a doc comment, a story test) needs another `gx check`
  before its commit, because the finish gate wants a passing run of the final tree. A `--kind` run
  does not count.
- **Visual inline fix.** A Mock row `fail`, or any finding only a look at the page can judge, is fixed
  inline only if this ticket then re-shoots that Mock state at its width, compares it to the mock, and
  the row gets a fresh result with the finding gone. Without that re-shot (state
  unreachable, no browser, cap reached), revert the inline edit and open a fix ticket with a
  `## Mock check` section.
- A row fixed inline but not re-compared is `unchecked` (never `pass`, never "fail, fixed inline" as a
  final state), with "needs re-check in round N+1" in its row. It opens Round N+1 with a part that
  re-shoots it, within the round cap.
- Never ask a person to accept an unchecked inline fix. If `gx check` still fails after the fix, sort
  the failure with [the failing-tests rule](../gx-failing-tests.md). If the fix cannot be made green,
  revert it and open a fix ticket for the finding.
- Otherwise, one child fix ticket per finding, or per group of findings that name the same fix. Do not
  fix some findings inline and open tickets for others.
- A finding outside the epic's scope goes to gx-follow-up ([gx-follow-up](../gx-follow-up/SKILL.md),
  unattended), not to a fix ticket. Judge it against the `## Out of Scope` section in your own
  ticket: a finding that section covers is out of scope. The table names each follow-up.
- A part's finding of wrong behaviour outside any story (every story passed) is decided like any
  finding: fix it in the epic if in scope, gx-follow-up if not. If neither applies, state why. Name
  the fix ticket, follow-up, inline commit or reason in its table row and in the Summary. It never
  ends only in prose.
- A fix ticket for a finding about look or layout (a difference from the mock) must carry a
  `## Mock check` section: the mock path plus the width to check, as the
  [code-review fix-ticket guide](../gx-to-tickets/fix-tickets.md) states
  (`<mock file>, <state>, <width>, parts: <parts>` lines and the fixture scenario line). Without it the implementing agent never opens the mock or a browser. For an unreachable
  state, the ticket lists the state and holds the work that makes it reachable.
- A part's `load flake` note on a `pass` line is accepted as is. Do not rerun that test to check it.
  File it as **Flakes.** (step 3) says.
- **History note.** When the only fix for a finding is rewording the message of a commit already
  merged, and no code, test or doc edit could settle it, write no inline fix, no fix ticket, no
  follow-up and no next round. In the story's Table row (finding column) put the commit sha, the
  facts the message lacks and the words `history note`. Repeat it in one line of the `### Summary`.
  If any file edit could settle the finding, the normal path above applies.
- The collect ticket never asks to approve a mock difference. One that is no build error stays for
  the mock review.

**Next round.** Open `Round: N+1` when there are fix tickets, or when the inline fix's rerun failed
or touched code of other passed stories, within the round cap below. Only a fix round raises N.

An unchanged blocker ([Blocked preconditions](SKILL.md#blocked-preconditions)) opens no round and no extra
part. Its stories stay `unchecked`, with the reason in the table and in the `### Summary`. A
`history note` finding is the same: no round.

- Select the failed and unchecked stories (not the blocked ones, the `needs human` ones, the
  `history note` ones, nor the ones accepted as `unchecked`) plus every passed story you expect a fix to touch, judged from the finding.
  Add `finding` and one of `fix_ticket` or `fix_commit` to each entry in the selection file. A story
  with a fix ticket gives `fix_ticket`, an existing ticket in this epic. A story fixed inline gives
  `fix_commit`, the sha of the fix. A round may mix both. Run
  `gx tickets verify-parts <project:epic> --selection <selection.yaml> --round <N+1>` with the next
  round number. For hand-planned or derived checks that the command cannot render,
  [write the parts by hand](#write-follow-on-parts-by-hand) in `Round: N+1`. Give each story its finding
  and existing in-epic fix ticket. Open the parts with the IDs of the fix tickets each part rechecks in
  `blocked_by`. Only fix tickets go there, never a commit.
- Also open a new collect ticket, `Round: N+1`, that names the new parts in `blocked_by`. gx copies
  your table into it (see "Opening tickets").

**Round cap.** From `Round: 3` on, a next round has limits:

- `history note` findings never count toward the cap or the ask.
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

- Run `verify-parts` with `--out-dir <dir>` (a new directory). Each stdout line is a part: `slug`,
  `type`, `expected_context_window`, `blocked_by` and the body file path. Use them with
  `gx tickets add`, pass the body file to `--body` and use your ticket as `--parent`. Never split
  the YAML by hand.
- `add --body` refuses an `implement` ticket that names the same file in `## Where to look` or
  `## Test seams` as another open `implement` ticket it is not chained to. Add the `--blocked-by`
  edge. Pass `--allow-file-overlap` only for overlaps that cannot conflict, such as separate rows of
  an index file.
- Every ticket you open is your child. Nothing about it is recorded on this ticket.
- Each gets `expected_context_window`: the sum of its per-story estimates plus the base (parts, at or
  under the [part limit](part-body.md#the-verify-part-body)), or the collect estimate (collect tickets).
- Every collect ticket you open gets a copy of `## Out of Scope`: from your own ticket, or for a
  lone ticket without one, from the spec.
- Write your own final `## Table` before you open a collect ticket. When you add a `--type verify`
  child with `Role: collect`, gx copies your table, without `### Summary`, into it as its starting
  table. Do not retype it into the body. Only a lone cap stop writes the starting table in the body,
  because its own ticket has no table yet.

### Write follow-on parts by hand

Use [the verify part body](part-body.md#the-verify-part-body) when you have no plan with counts for
these stories, or a selected story has no structured Verification entry. Keep the story numbers and
text from the lone ticket's inputs. Give the resolved spec path, or name the tickets the checks came
from when there is no spec. Put each carried-forward check under its story or in its shared
Verification block. Include the mock states still due for those stories with their original mock
paths, widths, parts and fixture scenario. Keep each story's record command and each mock state's
`gx tickets mock check` command.

Estimate each part from `gx tickets verify-plan --table`. Use the sum of the part base and the
included items for `expected_context_window`. Split at the 45K part limit with the solo-story
exception in the body format. Use the round and blockers from the cap-stop or fix-round step above.

## 7. Close out

- Run `gxfixture stop <pid>` for a fixture you started, and stop any background shell.
- Write a `### Summary` under `## Table` before you report. Keep it short: what you ran (lone), the
  result per story, what you did about findings (inline commit, tickets and
  follow-ups opened, or none), the stories left to a person (`needs human`), and anything you
  skipped. For each flake, name the address of its follow-up, or the archived address that
  gx-follow-up dropped the finding against. While any table row (story or Mock) is `unchecked` or unsettled, the Summary and the
  `finished` report never say "every story passes", "all passing" or the like. They list those rows by
  name and say which round re-checks them.
- **Round cap ask** (step 6): ask as the round cap says. Skip the `finished` reports below.
- **Cap-stop solo failure** (step 6): open all other work first, then run `gx tickets ask` last, with
  the same steps as the round cap ask.
- **Clean round**: every story passes and every finding was fixed inline with a passing rerun that
  touched no other passed story's code, sent to gx-follow-up, or has a stated reason. Blocked and
  `needs human` stories and Mock rows left for the mock review do not stop a clean round. Report
  `gx tickets set <addr> --iteration-status finished --commitless true`, unless this ticket made the
  inline fix.
- **Inline fix or tickets opened**: if you fixed inline, run `gx check` and then commit, in the step
  6 order. Report `finished` in a later tool call, without `--commitless` only if you committed. An
  inline fix with an un-rechecked visual row follows the table rule above, not a clean round.

Before you report `finished`, append your entry to `## Iteration summaries`
([format](../gx-local-tracker.md#iteration-summaries), inlined here so you need not look it up):
`gx tickets summary add <addr> --did '...' --went-wrong '...' --decisions '...' --left '...' --red-first '...'`.
The five flags are the bullets `Did`, `Went wrong`, `Decisions`, `Left`, `Red-first`
(`yes: <the failing assertion line>`, `no: <reason>` or `n/a: <reason>`), one line each. Single-quote
the values, so the shell expands nothing in them. gx writes the heading and keeps earlier entries.
