---
name: gx-implement
description:
  Implement a piece of work against gx's local ticket tracker, unattended under ralph-loop. Use to
  claim and implement the next ticket from a directory of tickets.
disable-model-invocation: true
---

# gx Implement

Implement a ticket from gx's local markdown tracker (see [gx-local-tracker.md](../gx-local-tracker.md)).

Write and repair code by the checklist in [gx-simple-code.md](../gx-simple-code.md).

If given a directory of tickets rather than a single ticket, work the **frontier**: the
lowest-numbered ticket that is unblocked (every ticket in its `blocked_by` is `done`) and unclaimed.
Implement exactly that one ticket, then stop — do not continue on to the next ticket in the same
run, even if it's now unblocked.

A `type: code-review` ticket belongs to `/gx-code-review`, which ralph-loop launches directly. If you
hold one anyway, stop and ask the user to run `/gx-code-review <addr>`.

Before starting work on the ticket you're about to claim, run
`gx tickets validate <addr> --allow-file-overlap` on it. If it fails, stop and fix the ticket's
frontmatter (or hand it back) before doing anything else — do not begin implementation against a
ticket that fails validation. The flag skips the authoring-time file-overlap check, which a claimed
ticket cannot fix.

When validation fails on a missing mock file or a state that is not in the mock, ask the Person with
`gx tickets ask` and a `unit: "<state>"` key in the `gx-question` block
([stuck.md](stuck.md)).

## Tickets made from follow-ups

A ticket with a `## Follow-ups` section: read [follow-up-tickets.md](follow-up-tickets.md) before you build.

`gx tickets set --status done` is refused: gx decides `done` after you report `finished`. To close a
follow-up use `gx tickets close`; the server closes every other ticket, so do not ask a person.

## Plan the reading before you read

A ticket should fit in the smart-zone section of the context window (~130K tokens). What overflows
it is reading, not writing.

Before the first edit:

1. Read the ticket with `gx tickets show <addr>` — never open its file by path. **Only** the ticket. Go to the spec/map for a named section, never in full - one
   naive read of a spec is most of a window. The output ends with a **Blockers** block: what each
   blocker left. Read it and do not re-derive what it states. Where it contradicts the body, the
   blocker's recorded state wins; record that under `## Spec deviations`. When the block holds a
   hint instead of sections, run its `Spec deviations` command, and its `Iteration summaries`
   command only when you need it.
2. Write the seams down ([gx-tdd](../gx-tdd/SKILL.md)) and, from them, **list the files you will
   touch**.
3. Every new test needs a red run on the old code before the change is written (or committed). On a
   ticket with Test seams a `Red-first: no:` reason must start with `premise rejected`, `interrupted`
   or `test-only`; gx refuses any other at `summary add`. Detail: [red run](#other-notes).
4. Read exactly those files, once each.

If the ticket has an `expected_context_window` field, check your file list against it before
editing - budgets come from the ticket's prose and routinely undercount. If your list is materially larger, **say so in one line and carry on**; the
user may prefer a fork.

Then, while working:

- **Read a file once.** After a file edit (Edit) succeeds the file in context is current - never re-read to
  verify. The one exception: re-read the exact range (`offset`/
  `limit`) after a file edit fails with `String to replace not found`.
- **Read the range, not the file.** For a file over ~200 lines, find the
  line with `rg -n 'symbol' path/to/file.go`, then Read with `offset`/`limit` around it. Read a long
  file whole only when the ticket changes most of it. Give `rg` a path or `--glob`, and use `-l` for
  a first pass over many files. Do not run `rg -n` over `.` and read every hit.
- **Never edit code you have not read, and copy indentation exactly from the file read.** Don't guess
  tabs or spaces. Read the exact lines you will edit, in full: a read that says "(N lines omitted)"
  over them does not count - re-read that range with `offset`/`limit`.
- **Make one Edit per contiguous region, not one per line.** Adjacent edits to one file cost extra
  calls. Where several changes sit close together in a file, group them into a single Edit that
  replaces the whole block.
- **Send file edits to one file one after another, never in parallel.** A later edit may depend on
  text an earlier one changed.
- **Never run a test in the same batch as the edits it should cover.** It can return green before
  the edits apply, so the result covers only some of them.
- **Read files with a file read (Read), never a shell command** (`cat`, `sed -n`, `head`, `tail`). If
  a read ends in "(exporter truncated)" or has lost its indentation, read it again with a file read.
- **Prefer the project's LSP tooling to grepping**. A references lookup answers in 3 lines what a
  grep returns kilobytes for.
- **Delegate any survey wider than ~3 files** to a subagent - you keep the conclusion, not the file
  dumps. After starting it, wait as
  [Skill conventions](../gx-local-tracker.md#skill-conventions) says.
- **Follow the [Shell rules](../gx-shell-rules.md)**: change files with Edit or Write (scratch files
  and ticket bodies too), never pipe `gx brief`/`gx check`, give `rg` a path. A batched refused call
  may be half-applied. Never run a bare `cat` or any command that reads stdin; in a shell loop that
  reads files, redirect with `</dev/null`.
- **A WIP commit before a long background run is allowed.** The finishing commit still needs
  `gx check` first.
- **Classifier "no verdict" error: retry the same command once.** If it fails again, report the
  blocker once and stop retrying.
- **Finish with zero background shells.** If a call was moved to the background, read its output,
  then stop it (see the Tool names table in [gx-local-tracker](../gx-local-tracker.md)) before
  reporting finished. ralph-loop will not merge a ticket while one is open.
- **One check per shell call (Bash).** A chained call (`rg ...; go test; tsc`) can return the output
  of one segment only. Run each check in its own call.
- **Never leave the worktree root with a bare `cd`.** The shell keeps the new directory, so the
  next command runs in the wrong place. Use a subshell, `(cd webui && pnpm exec vitest ...)`, or absolute
  paths. Use the same worktree root for shell calls and for Read/Edit paths (file read and file edit).
- **When a test fails, decide why before you fix anything.** If it caught a real bug, fix the
  code. If it checks behaviour the ticket changed on purpose, fix the test: a flaky test waits for
  the event (poll with a timeout), never a fixed sleep. Never weaken, skip or delete an assertion
  just to get green. For any other failing test, follow [gx-failing-tests](../gx-failing-tests.md).
- **Never report a result you did not see.** If a check's output is missing or cut off, re-run it.
  Do not claim "no remaining imports" or "gofmt is clean" from silence.

If the ticket adds or changes tests, read [gx-test-guidelines](../gx-test-guidelines/SKILL.md) before you
write the first one, and the framework skill that matches the touched files:
[gx-go-tests](../gx-go-tests/SKILL.md) for `*_test.go`, [gx-vitest-tests](../gx-vitest-tests/SKILL.md)
for `*.test.ts(x)`, [gx-playwright-tests](../gx-playwright-tests/SKILL.md) for `*.e2e.ts` or
`webui/e2e/`. Follow the `.ai/index.md` "Testing" section for the project's own test rules.

## Forking when the ticket outgrows budget

Check the live budget at every natural checkpoint — after a subagent survey returns, after each file
read above, and before starting a new seam. To check: run `gx agent context-window`, which prints
`total=<n> prefix=<n> work=<n>` for the current session without either agent needing to know the
other's transcript format. `total` is the whole context, `prefix` is the context of the first model
call, and `work` is total minus prefix. A `~` marks a prefix and work based on a fallback prefix.

- Trigger a fork at **105K** of **total** context — that leaves headroom under the 130K smart-zone
  budget for growth the check can't see (mid-turn, between checkpoints).
- gx also sends one note when total passes **105K**. It does not stop the session. Act on it as the
  105K trigger, the same as when your own check shows 105K total.
- The ticket's budget counts work only, so for the record compare **work** with the ticket's
  `expected_context_window`, never total. Work above `expected_context_window` alone is not a fork
  trigger.

If the check itself fails (the command errors or can't identify the session), treat that as
over-budget: a fork trigger fires.

Cost grows with turns as well as with context size, because the whole context is re-read on every
turn. In one sample, the tickets in the costliest decile ran about 180 turns against about 40 for a
median ticket, and most stayed under 90K. So about **100 tool calls** with work left is also a fork
trigger, even if the token check passes.

Also fork, independent of token count, on a **kind-mismatch**: if mid-implementation you discover
the ticket actually needs new plumbing/infra the original ticket didn't scope for (not just an
extension of existing logic), that's gx-to-tickets' plumbing/feature split showing up late, not a
budget problem — fork it the same way regardless of how much budget is left.

gx interrupts an implement session once, 10000 below the smart zone. A command that stop cut off
reads as if a person refused it, but no person did.

**When a trigger fires, or gx stops you, read [forking.md](forking.md) and follow it.** A tiny
remainder may be finished in this session; that file says what counts.

## When only a person can answer

Never call an interactive prompt. **Before you run `gx tickets ask` or `gx tickets block`, read
[stuck.md](stuck.md).** Most questions should not be asked.

## Premise rejected

A bug fix ticket whose bug cannot happen is finished, not paused: follow
[stuck.md](stuck.md#premise-rejected).

## Mock check

If the ticket has a `## Mock check` section, read [mock-check.md](mock-check.md) **before you write
any code**. gx refuses `finished` while a state is unsettled. A ticket without that heading reads
neither that file nor `MOCK-CHECK.md`.

## Record deliberate spec deviations

If you deliberately narrow, skip or change something the spec or ticket asked for, record it in a
`## Spec deviations` section of the ticket body (`gx tickets section <addr> "Spec deviations"
<content|->`). One bullet per deviation: what the spec said, what you did instead, and why.
[gx-code-review](../gx-code-review/SKILL.md) collects these so its reviewers don't report a known
narrowing as a bug. Only deliberate decisions belong here — not bugs or unfinished work, with
the exceptions below.

Record an entry whenever you:

- weaken or loosen an assertion (for example `toBe(0)` becomes a relative count);
- do not meet a requested shape or placement (for example "in one place" ends up in two);
- skip or substitute a ticket instruction (for example "choose a harmless item" and you pick another).

A changed test form counts: if the ticket's Decisions or seams name a form (table test,
server-level test, ...) and you write another, record it here.

An unresolved product bug you hit and did not fix also gets an entry here (or a follow-up, filed by
loading [gx-follow-up](../gx-follow-up/SKILL.md), `unattended`), with what you tried. Write the
entry, and say so before finishing. Disclose it here, never only in the final message: code review
and the collect tickets cannot see the final message.

A script your ticket ships that cannot run in this session (for example, it needs a login or a
credential you lack) also gets an entry: name the script and the reason, then finish. Do not pause
or ask.

## Comments: fewer, and no numbers in them

A comment quoting a measured value duplicates it, and duplicates drift - stale figures ship.

- **A number goes in a test, not a comment.**
- **Comment the non-obvious decision, not the code.** Why this and not the obvious alternative, what
  broke last time. Anything the identifiers already say is noise.
- **One explanation, one home**. If two declarations need the same rationale, hoist what they share
  and explain it there.

## Other notes

Use [gx-tdd](../gx-tdd/SKILL.md) where possible, at pre-agreed seams. Every declared seam needs a
real assertion; if one cannot be observed, pause the ticket with `gx tickets ask`, naming the seam, instead of finishing
(see "When only a person can answer").

**Changing a visible label (a menu item, a sidebar prefix, a button name): search the end-to-end
tests for the old text.** Fix every match and run the tests that hit it. Stale locators otherwise
surface many tickets later in code-review. In gx, the rules for the flows are in the `gx-only-e2es`
skill.

**Renaming or removing a `data-mock-part` value or a test id (`data-testid`): `rg` the old value in
`webui/e2e` and the `webui/src` tests before finishing.** Update every hit, load `gx-only-e2es` and
`gx-playwright-tests` first, and run the flows that changed. Name those flows in the finish note.

**Changing or removing a route or URL pattern: `rg` the old pattern in the web UI source, the unit
tests (vitest and Go) and `webui/e2e` before finishing.** Fix every hit, or name it in the finish
note as handed to a named later ticket. Run the tests and flows that hit it (load `gx-only-e2es`
and `gx-playwright-tests` first for flows).

**Bug fixes: confirm red on the old code first (mutation check).** Write the regression test, run
it against the unfixed code, and see it fail for the bug's reason (not a harness failure or runner timeout; see [gx-tdd](../gx-tdd/SKILL.md)).
Only then apply the fix and see it go green. A test that passes before the fix proves nothing:
rework it until it fails. If a required red cannot be shown after a reasonable attempt, do not
pause: record what the seam was, what you tried and why it stayed green under `## Spec deviations`,
keep the green work and continue.

**Every new test needs a red run, not only bug fixes.** Run each new test against the old code and
see an assertion fail for the right reason, then make the change. A compile error, a runner
timeout and a harness failure are never red, while the test's own wait that names the awaited event
is (rule: [gx-tdd](../gx-tdd/SKILL.md)). Add a stub so that an assertion fails, else record `no: <reason>`. On a ticket
with Test seams the reason must start with `premise rejected`, `interrupted` or `test-only`. Record
`yes: <the failing assertion line>` only when every new test was shown red. When only some were, finish
the red run for the rest: any other partial red is refused, not recorded. In a Go project, once the change is already written,
`gx brief go-test --against <target> -run '^TestX$' ./pkg` (`HEAD` while it is uncommitted) runs your
changed tests on the old code: exit 1 is the red run, if the output shows a failed assertion and not a
build failure. When it is only a build failure (the change adds symbols), write the test first against
a stub (signature only, wrong or empty result) so an assertion fails, run it red, then write the real
code. Exit 2 is no verdict, for example when zero tests ran. Do not revert or hand-break committed code. The one exception is the temporary
break in the red run of a test-only flow ([E2e work](e2e.md#e2e-work-one-order)).

**Run the neighbours before `finished`.** Run the test packages that import the changed package, or
that test the changed behaviour, with a scoped `-run` where the package is large. Do not extend a
shared test fixture or a shared `rows` array; use a local `setup` option.

Tests on skill text collapse whitespace (newlines too) in both the skill text and the expected
phrase, and pin only structural anchors: headings, link paths, selector names, numbers. Extend the
skill area's shared test file and reuse `normalizeSpace`; never add a second file asserting the same
phrase. See [gx-tdd](../gx-tdd/SKILL.md).

Run typechecking regularly (Go: `go build ./...`; web UI: `gx brief -C <web dir> tsc`, as a web
package may have no `typecheck` script) and single test files regularly. At the end, test only the packages you
touched plus their direct importers (see `.ai/index.md` "Testing") — not the full suite.

Run Go tests with `gx brief go-test`, not raw `go test`. While iterating, always pass
`-timeout 60s` and `-run <pattern>` to `gx brief go-test`, and run one package per call.

Run `gx check --kind guards` after each batch of edits (seconds), and always after you add lines
to a package near its size limit, or add a wait. The project's `.ai/index.md` says which guards it
runs.

### Required changed-file check

Before every commit and before `--iteration-status finished`, run the unfiltered changed-file
check. This includes a clean ticket worktree where gx selects changes from the merge base.

Start with plain `gx check`. When you already know of a red guard or test, or a run fails, read
[red-checks.md](red-checks.md).

The required changed-file check is the only package-wide run. Run it in the foreground, unpiped.
Set the shell call's time limit to 600000 ms (see the Tool names table in
[gx-local-tracker](../gx-local-tracker.md)): the default 120s moves it to the background.
Iterate with `gx brief go-test -run <Test>`, then run the required check at the end. Do not run a
slow package separately first. If the call still moves to the background, follow
[A check that outlasts the shell limit](../gx-local-tracker.md#a-check-that-outlasts-the-shell-limit).

A ticket finishes only after a green `gx check`, or with
`gx tickets set <addr> --iteration-status finished --check-failures <follow-ups>` naming one
follow-up per failing test.
Committing after a failed run and re-running `gx check` prints a skip (exit 3), which does not clear
the failure: the finish gate still sees the failed run.

Never run `gx check --full`. Ticket agents run changed-file `gx check`. The epic's verify ticket,
the proof and the person run `gx check --full` (the verify ticket runs it and the soak in the
background and polls).

A new or changed test that waits on time or concurrency gets
[repeat runs](../gx-test-guidelines/SKILL.md#repeat-runs) before commit, through `gx brief`. Run
`gx check --kind format,lint` before any repeat run (Go, vitest or Playwright). For a Playwright
flow, follow [E2e work](e2e.md#e2e-work-one-order).

Before `--iteration-status finished`, check each new or changed test against
[gx-test-guidelines](../gx-test-guidelines/SKILL.md) and the matching framework skill
([gx-go-tests](../gx-go-tests/SKILL.md), [gx-vitest-tests](../gx-vitest-tests/SKILL.md) or
[gx-playwright-tests](../gx-playwright-tests/SKILL.md)). If a test fails a per-test time limit, speed it up
first (fake clock, a test-sized wait override, shared setup, a lower test level). If it cannot get
under the limit, pause with `gx tickets ask` and the person decides. There is no exemption list, and
you never raise a limit. Suite-limit failures are not yours to fix, and you add no per-test timing to
the handoff.

When a test fails, run `gx brief failures <log> <test>` for its full text (the log path is the
last line of the output). For a check run's `guards.log`, pass the per-call brief log listed inside
it instead. Don't re-run the test to get raw output.

Claiming already writes `status: claimed` for you — never write it yourself.

## Playwright flows

Before you add or change a Playwright flow, and when one fails, read [e2e.md](e2e.md).

## Check the diff against the ticket

Before the final `gx check`, compare the diff and tests with the ticket's acceptance criteria and
Test seams, and finish any cleanup this leads to. Every criterion or seam not met as written gets an
entry under `## Spec deviations`. `Went wrong: Nothing` is allowed only when `## Spec deviations` is
empty and nothing failed. When the work is above 2x `expected_context_window`, finishing needs the
summary's `--overrun` flag: what cost the tokens. For a [rejected premise](#premise-rejected), its
one bullet covers every criterion and seam it leaves unmet.

Before you report `finished`, append your entry to `## Iteration summaries`
([format](../gx-local-tracker.md#iteration-summaries), inlined here so you need not look it up):
`gx tickets summary add <addr> --did '...' --went-wrong '...' --decisions '...' --left '...' --red-first '...'`.
The five flags are the bullets `Did`, `Went wrong`, `Decisions`, `Left`, `Red-first`
(`yes: <the failing assertion line>`, `no: <reason>` or `n/a: <reason>`; the finish is refused without
it), one line each. Single-quote the values, so the shell expands nothing in them. gx writes the
heading and keeps earlier entries.

Commit first. Report `finished` only after the commit has succeeded, in a later tool call - never in
the same parallel block as the commit. A rejected commit (a hook, a failed check) next to a
`finished` report leaves the ticket finished with nothing committed.

Once done, run `gx tickets set <addr> --iteration-status finished`. This report can only _start_ a
merge, never conclude one: gx adopts it and decides `status: done` itself from its own commit
count and cherry-pick outcome. Never write a status with `--status`, not even paired with
`--iteration-status finished`: merge status is gx's alone to set, and a forked child is already
`open` when its `add` returns. Code review runs separately, batched across the epic, not
per-ticket — do not invoke it from here.

If you conclude this ticket needs **no commit** — e.g. exploration shows the behavior already
exists, or the ticket only needed a fork with no code changes of its own — report finished plus
`commitless: true` in one call: `gx tickets set <addr> --iteration-status finished --commitless
true`, explaining why in the ticket body. Without `commitless: true`, ralph-loop treats a
zero-commit finish as a stalled agent and flags the ticket `needs-repair` for a human to check.

Commit your work to the current branch. Start every commit subject with
`{epic}/{ticket id}: `, substituting the `.scratch/<epic>/` directory name (not the branch name,
which is always namespaced under a literal `ralph-loop/` prefix regardless of epic — see
[gx-local-tracker.md](../gx-local-tracker.md)) and the ticket's frontmatter `id` (for example, if
the epic directory is `.scratch/widget-queue-fixes/`, a commit for ticket `03` starts with
`widget-queue-fixes/03: Add smart-zone observability`).
