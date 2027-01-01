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

Given a directory of tickets, implement only the first of the **frontier** (lowest number, every
`blocked_by` ticket `done`, unclaimed), then stop.

Before work, run `gx tickets validate <addr> --allow-file-overlap`. If it fails, fix the ticket's
frontmatter or hand it back first. On a mock problem, ask the Person with `gx tickets ask`
([stuck.md](stuck.md)): for a state that is not in the mock, add a `unit: "<state>"` key in the
`gx-question` block; for a missing or empty mock file, name the file.

## Tickets made from follow-ups

A ticket with a `## Follow-ups` section: read [follow-up-tickets.md](follow-up-tickets.md) before you build.

## Plan the reading before you read

A ticket should fit the smart zone. Reading overflows it, not writing.

Before the first edit:

1. Read the ticket with `gx tickets show <addr>`, never by file path, and **only** the ticket. Read
   the spec or map by named section, never in full. The output ends with a **Blockers** block: take
   what it states as given. Where it contradicts the body, the blocker's recorded state wins; record
   that under `## Spec deviations`. If it holds only a hint, run its `Spec deviations` command, and
   `Iteration summaries` only if needed.
2. Write the seams down ([gx-tdd](../gx-tdd/SKILL.md)) and, from them, **list the files you will
   touch**.
3. Every new test needs a red run on the old code before the change is written (or committed). With
   Test seams, a `Red-first: no:` reason must start with `premise rejected`, `interrupted`
   or `test-only`; gx refuses any other at `summary add`. Detail: [red run](#other-notes).

Then, while working:

- **Read each listed file once.** Read every file with a file read (Read), not a shell command. An
  edit that succeeds leaves it current. Re-read, with `offset`/`limit`, only a range an edit failed on, the
  read left out ("(N lines omitted)") or cut ("(exporter truncated)", lost indentation). Edit only
  code you have read, copying its indentation exactly.
- **Read the range, not the file.** Over 150 lines, find the line with `rg -n 'symbol' <file>` and
  Read around it; read the whole only if the ticket changes most of it. Give `rg` a path or
  `--glob`; use `-l` for a first pass over many files. Do not run `rg -n` over `.` and read every
  hit.
- **Make one Edit per contiguous region, not one per line.** Group close changes into one Edit.
  **Send file edits to one file one after another, never in parallel.** Run a test only after the
  edits it covers have applied, not in the same batch.
- **A change with many callers:** for a pure rename, run one `gopls rename -w` (preview with `-d`,
  see [gx-gopls](../gx-gopls/SKILL.md)). For a signature change, list the callers once with gopls
  references or `rg -n -A3`, so multi-line calls show. Read each call before its Edit, edit file by
  file, and never use `replace_all` on a text a multi-line call can share. `sed -i`, `perl -pi` and
  ad-hoc scripts stay banned.
- **Prefer the project's LSP tooling to grepping**. A references lookup answers in 3 lines what a
  grep returns kilobytes for.
- **Delegate any survey wider than ~3 files** to a subagent - you keep the conclusion, not the file
  dumps. After starting it, wait as
  [Skill conventions](../gx-local-tracker.md#skill-conventions) says.
- **Follow the [Shell rules](../gx-shell-rules.md)**: give `rg` a path, never run a bare `cat` or
  any command that reads stdin, and in a shell loop that reads files redirect with `</dev/null`.
- **A WIP commit before a long background run is allowed.** The finishing commit still needs
  `gx check` first.
- **Classifier "no verdict" error: retry the same command once.** If it fails again, report the
  blocker once and stop retrying.
- **Finish with zero background shells**, or ralph-loop will not merge. Read the output of a call
  moved to the background, then stop it (Tool names table in
  [gx-local-tracker](../gx-local-tracker.md)).
- **Never leave the worktree root with a bare `cd`**, which persists. Use a subshell,
  `(cd webui && <command>)`, or absolute paths, under the same root for shell and Read/Edit paths.
- **When a test fails, decide why first.** A real bug: fix the code. Behaviour changed on purpose:
  fix the test. A flaky test polls for the event with a timeout, never a fixed sleep. Never weaken,
  skip or delete an assertion to get green. Otherwise follow
  [gx-failing-tests](../gx-failing-tests.md).
- **Never report a result you did not see.** If a check's output is missing or cut off, re-run it.
  Do not claim "no remaining imports" or "gofmt is clean" from silence.

If the ticket adds or changes tests, read [gx-test-guidelines](../gx-test-guidelines/SKILL.md) and
the matching framework skill before you write the first one:
[gx-go-tests](../gx-go-tests/SKILL.md) (`*_test.go`), [gx-vitest-tests](../gx-vitest-tests/SKILL.md)
(`*.test.ts(x)`), [gx-playwright-tests](../gx-playwright-tests/SKILL.md) (`*.e2e.ts`, `webui/e2e/`).
Follow `.ai/index.md` "Testing" too.

## Forking when the ticket outgrows budget

Check the live budget at every natural checkpoint — after a subagent survey returns, after each file
read above, and before starting a new seam. To check: run `gx agent context-window`, which prints
`total=<n> prefix=<n> work=<n> fork=<yes|no>` for the current session without either agent needing to
know the other's transcript format. `total` is the whole context, `prefix` is the context of the
first model call, and `work` is total minus prefix. A `~` marks a prefix and work based on a fallback
prefix.

- Trigger a fork on `fork=yes`. It judges **total** context, and leaves headroom under the smart-zone
  budget for growth the check can't see (mid-turn, between checkpoints).
- gx also sends one fork note when total context reaches the same point. It does not stop the
  session. Act on it as `fork=yes`, the same as when your own check prints it.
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

**Never call an interactive prompt.** Read [stuck.md](stuck.md) before `gx tickets ask` or
`gx tickets block`.

## Premise rejected

A bug fix ticket whose bug cannot happen is finished, not paused: follow
[stuck.md](stuck.md#premise-rejected).

## Mock check

If the ticket has a `## Mock check` section, read [mock-check.md](mock-check.md) **before you write
any code**. gx refuses `finished` while a state is unsettled. A ticket without that heading reads
neither that file nor `MOCK-CHECK.md`.

## Record deliberate spec deviations

Record each deliberate departure from the spec or ticket in the ticket's `## Spec deviations`
section (`gx tickets section <addr> "Spec deviations" <content|->`), one bullet each: what was
asked, what you did, why. [gx-code-review](../gx-code-review/SKILL.md) reviewers then skip it as a
known narrowing. Other bugs and unfinished work do not belong here. Record one when you:

- weaken or loosen an assertion (`toBe(0)` becomes a relative count);
- miss a requested shape or placement ("in one place" ends up in two);
- skip or substitute a ticket instruction;
- write another test form than the ticket's Decisions or seams name (table test, server-level test);
- leave an unresolved product bug you hit (see below);
- have a script your ticket ships that cannot run in this session (say, a login you lack): name it
  and the reason, then finish. Do not pause or ask.

An unresolved product bug you hit and did not fix must be filed as a follow-up: load
[gx-follow-up](../gx-follow-up/SKILL.md), `unattended`. It also gets an entry, with what you tried.
The entry gives that follow-up's address.

Write the entry and say so before finishing, never only in the final message, which code review
and collect tickets cannot see.

## Comments: fewer, and no numbers in them

- **A number goes in a test, not a comment**, where it would drift.
- **Comment only the non-obvious decision**: why this and not the obvious alternative, what broke
  last time.
- **One explanation, one home**: hoist what two declarations share and explain it there.

## Other notes

Use [gx-tdd](../gx-tdd/SKILL.md) at pre-agreed seams. Every declared seam needs a real assertion;
if one cannot be observed, pause with `gx tickets ask`, naming the seam.

**Changing or removing a route or URL pattern, a visible label (a menu item, a button name), a
`data-mock-part` value or a test id (`data-testid`): search the end-to-end tests for the old text.**
`rg` it in `webui/e2e` and the `webui/src` tests; for a route, `rg` the old pattern in the web UI
source and Go tests too. Fix every match, or name a route match in the finish note as handed to a
named later ticket. Load the `gx-only-e2es` skill and `gx-playwright-tests`, run the tests and flows
that hit it, and name those flows in the finish note.

**Every new test needs a red run, bug fixes included.** On the old code, each must fail an assertion
for the right reason (a bug fix: the bug's); then make the change and see it pass. A compile error,
a runner timeout and a harness failure are never red; the test's own wait that names the awaited
event is ([gx-tdd](../gx-tdd/SKILL.md)). Add a stub so an assertion fails, else record
`no: <reason>`, which with Test seams starts with `premise rejected`, `interrupted` or `test-only`.
Record `yes: <the failing assertion line>` only when every new test was shown red: finish the rest,
as any other partial red is refused.

In Go, with the change already written, `gx brief go-test --against <target> -run '^TestX$' ./pkg`
(`HEAD` while uncommitted) runs your changed tests on the old code: exit 1 is the red run if an
assertion failed. If it is only a build failure (the change adds symbols), write the test first
against a stub (signature only, wrong or empty result), run it red, then write the real code. Exit 2
is no verdict (e.g. zero tests ran). Do not revert or hand-break committed code, except the temporary
break in a test-only flow's red run ([E2e work](e2e.md#e2e-work-one-order)).

**A red that cannot be shown** after a reasonable attempt, because of a race or a bug the seam cannot
reproduce, does not pause you. Record the seam, what you tried and why it stayed green under
`## Spec deviations`, keep the green work, and write
`Red-first: n/a: red cannot be shown, see Spec deviations`. Tests written after the code are not such
a case: do their red run.

**Run the neighbours before `finished`.** Run the test packages that import the changed package, or
that test the changed behaviour, each with a scoped `-run`. Do not extend a shared test fixture or a
shared `rows` array; use a local `setup` option.

While working, typecheck (Go: `go build ./...`; web: `gx brief -C <web dir> tsc`) and run single
test files (web: `gx brief -C <web dir> vitest <path>`). When the ticket adds a server route and the
project's `.ai/index.md` has an "Adding a server route" section, read it first and run the tests it
names.

Run Go tests with `gx brief go-test`, not raw `go test`. While iterating, always pass
`-timeout 60s` and `-run <pattern>` to `gx brief go-test`, and run one package per call.

**Slow suite.** A suite or package is slow when the project's docs say so or one run takes more than
2 minutes, by the ticket's own figure or by the first run you see. A whole slow package follows the
rule in [Required changed-file check](#required-changed-file-check), not this list.

- While working, and for any check before the change or red run, run only the new or affected cases
  or subtests. A `-run` pattern that matches the whole suite is not narrow.
- Run the whole suite once, at the end, on the finished diff, even when the ticket says to run the
  same command before the change.
- When that run fails, fix, rerun only the failing cases until green, then run the whole suite once
  more.
- After a later edit, rerun the affected cases. Rerun the whole suite only when the edit can change
  the result of other cases.
- The full run does not use the 60s `-timeout`. Give the shell call 600000 ms; if it still moves to
  the background, follow
  [A check that outlasts the shell limit](../gx-local-tracker.md#a-check-that-outlasts-the-shell-limit).

Run `gx check --kind format,lint,guards` after each batch of edits and before running tests
(seconds), and always after you add lines to a package near its size limit, or add a wait. It rewrites
files when it formats, so re-read a rewritten file before you edit it. Exit 3 (no applicable checks) is
not a failure. This run does not replace the required changed-file `gx check`. `.ai/index.md` lists
the guards.

A red-first run names one test (one `-t` name or `-run` pattern), not all new tests.

### Required changed-file check

Before every commit and before `--iteration-status finished`, run the unfiltered changed-file
check. This includes a clean ticket worktree where gx selects changes from the merge base.

Start with plain `gx check`. When you already know of a red guard or test, or a run fails, read
[red-checks.md](red-checks.md).

After a typecheck or lint failure, fix it and rerun `gx check --kind typecheck,lint` until it passes,
then run the full changed-file check once. Run both kinds, because a fix for one can break the other.
The narrow run does not replace the full check, and test or guard failures of the same run keep their
rules. In TypeScript, prefix a parameter that must stay but is unused with `_`.

`gx check` is the only whole-package run, so run no slow package first. Run it in the foreground,
unpiped, with a 600000 ms time limit (Tool names table in
[gx-local-tracker](../gx-local-tracker.md)). If it still moves to the background, follow
[A check that outlasts the shell limit](../gx-local-tracker.md#a-check-that-outlasts-the-shell-limit).
For any background `gx check`, `--full` included, end your turn and wait for the completion notice:
no Monitor and no polling.

This holds even when the ticket text asks for the whole package. When `gx check` runs that package
(its log names the packages it tested), its green run meets the criterion. When it does not, run
only the tests of the changed behaviour with `-run`, and record the narrower run under
`## Spec deviations` without asking. A slow suite that is smaller than a package, which the check
skips and the ticket names, still gets its one full run.

A ticket finishes only after a green `gx check`, or with
`gx tickets set <addr> --iteration-status finished --check-failures <follow-ups>` naming one
follow-up per failing test.
Committing after a failed run and re-running `gx check` prints a skip (exit 3), which does not clear
the failure: the finish gate still sees the failed run.

Never run `gx check --full`; ticket agents run changed-file `gx check`. The full run belongs to the
epic's verify ticket, the proof and the person.

A new or changed test that waits on time or concurrency gets
[repeat runs](../gx-test-guidelines/SKILL.md#repeat-runs) before commit, through `gx brief`.
Playwright flows follow [E2e work](e2e.md#e2e-work-one-order).

Before `--iteration-status finished`, check each new or changed test against
[gx-test-guidelines](../gx-test-guidelines/SKILL.md) and its framework skill. Speed up one that
fails a per-test time limit (fake clock, test-sized wait override, shared setup, lower test level).
If it still does, pause with `gx tickets ask`. There is no exemption list, and you never raise a
limit. Suite-limit failures are not yours, and the handoff gets no per-test timing.

For a failed test's full text, run `gx brief failures <log> <test>` (the log path ends the output),
not the test again. For a check run's `guards.log`, pass the per-call brief log it lists.

## Playwright flows

Before you add or change a Playwright flow, and when one fails, read [e2e.md](e2e.md).

## Check the diff against the ticket

Before the final `gx check`, compare the diff and tests with the acceptance criteria and Test seams, and
finish any cleanup. Each one not met as written gets a `## Spec deviations` entry (one bullet covers
all a [rejected premise](#premise-rejected) leaves unmet). `Went wrong: Nothing` is allowed only when
`## Spec deviations` is empty and nothing failed. Work above 2x `expected_context_window` needs the
summary's `--overrun` flag: what cost the tokens.

Before `finished`, add your entry to `## Iteration summaries`
([format](../gx-local-tracker.md#iteration-summaries)):
`gx tickets summary add <addr> --did '...' --went-wrong '...' --decisions '...' --left '...' --red-first '...'`.
The flags are the bullets `Did`, `Went wrong`, `Decisions`, `Left`, `Red-first`
(`yes: <the failing assertion line>`, `no: <reason>` or `n/a: <reason>`; required), one
single-quoted line each.

Commit first. Report `finished` in a later tool call, after the commit succeeded, or a rejected
commit leaves the ticket finished with nothing committed.

Then run `gx tickets set <addr> --iteration-status finished`. It only starts the merge: gx decides
`status: done`, so never pass `--status`. Do not invoke code review; it runs per epic.

A ticket that needs **no commit** (behaviour already exists, or a fork with no code of its own):
explain why in the ticket body and run
`gx tickets set <addr> --iteration-status finished --commitless true`. Without it, ralph-loop pauses
a zero-commit finish as stalled.

Commit to the current branch. Start every commit subject with `<epic>/<ticket id>: `, from the
ticket address, not the branch name (ticket `gx:widget-queue-fixes/03` gives
`widget-queue-fixes/03: Add smart-zone observability`).
