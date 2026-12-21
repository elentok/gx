---
name: gx-implement
description:
  Implement a piece of work against gx's local ticket tracker, unattended under ralph-loop. Use to
  claim and implement the next ticket from a directory of tickets.
disable-model-invocation: true
---

# gx Implement

Implement a ticket from gx's local markdown tracker (see [gx-local-tracker.md](../gx-local-tracker.md)).

Use DRY, KISS & YAGNI principles.

If given a directory of tickets rather than a single ticket, work the **frontier**: the
lowest-numbered ticket that is unblocked (every ticket in its `blocked_by` is `done`) and unclaimed.
Implement exactly that one ticket, then stop — do not continue on to the next ticket in the same
run, even if it's now unblocked.

Under ralph-loop, a frontier ticket with `type: code-review` never reaches this skill: the
scheduler launches the iteration with `/gx-code-review` directly instead of `/gx-implement`
(see `ralphloop.codeReviewSkill`), since [gx-code-review](../gx-code-review/SKILL.md) sets
`disable-model-invocation: true` and can only be entered via an explicit `/command`, not a
skill-loading call from inside a running session. If you're reading this document against a
`type: code-review` ticket anyway (e.g. invoked by hand), stop — don't implement it and don't
try to invoke gx-code-review yourself; ask the user to run
`/gx-code-review <addr>` instead.

Before starting work on the ticket you're about to claim, run
`gx tickets validate <addr> --allow-file-overlap` on it. If it fails, stop and fix the ticket's
frontmatter (or hand it back) before doing anything else — do not begin implementation against a
ticket that fails validation. The flag skips the authoring-time file-overlap check, which a claimed
ticket cannot fix.

## Tickets made from follow-ups

A ticket made from judged follow-ups has a `## Follow-ups` section with one `### From <address>`
block per follow-up. Each block lists `Judged commit:` and `Files:` (the files the judge cited).
Before building:

1. Read the commit and the cited files from each block.
2. Check the changes made to those files since that commit (`git log <commit>..HEAD -- <files>`).
   A block with no `Judged commit:` line (a project without git) skips this check.
3. If a part is already fixed, do not build it. Report it as already fixed, with evidence: the
   commit or the test that shows it.

Make at least one commit per follow-up. The commit subject rule at the end of this skill still
holds. If every part is already fixed, end with the commitless finish at the end of this skill.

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
   touch**. Skipping this turns a plan into a sequence of rediscoveries.
3. Every new test needs a red run on the old code before the change is written (or committed). On a
   ticket with Test seams a `Red-first: no:` reason must start with `premise rejected`, `interrupted`
   or `test-only`; gx refuses any other at `summary add`. Detail: [red run](#other-notes).
4. Read exactly those files, once each.

If the ticket has an `expected_context_window` field, check your file list against it before
editing - budgets come from the ticket's prose and routinely undercount (one 40K/two-file estimate
became 19 files, ~500K). If your list is materially larger, **say so in one line and carry on**; the
user may prefer a fork.

Then, while working:

- **Read a file once.** After a file edit (Edit) succeeds the file in context is current - never re-read to
  verify. Repeat reads are the largest leak. The one exception: re-read the exact range (`offset`/
  `limit`) after a file edit fails with `String to replace not found`.
- **Read the range, not the file.** Reads and `rg` output are most of what a ticket puts into
  context (a typical ticket does 11 reads and 7 `rg` runs). For a file over ~200 lines, find the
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
- **Never read source through a shell command** (`cat`, `sed -n`, `head`, `tail`). Same tokens as a
  direct file read, no benefit.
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
- **A Playwright flow fails outside your own steps: rerun the flow once, then file it and stop.**
  File it by loading [gx-follow-up](../gx-follow-up/SKILL.md), `unattended`. No `--repeat-each`
  loops and no baseline worktree. A flow file you touched is the exception: you own that failure, so
  fix, fork or block ([What to do](../gx-failing-tests.md#what-to-do)). See
  [gx-playwright-tests](../gx-playwright-tests/SKILL.md) and the `.ai/index.md` "Testing" section.
- **A Playwright flow fails: read its `error-context.md` first.** Do this before reproducing on a
  clean tree and before any `gx tickets ask`. See [gx-playwright-tests](../gx-playwright-tests/SKILL.md)
  and the `.ai/index.md` "Testing" section.
- **Never report a result you did not see.** If a check's output is missing or cut off, re-run it.
  Do not claim "no remaining imports" or "gofmt is clean" from silence.
- **Read files with a file read (Read), not a shell command.** If a read ends in "(exporter
  truncated)" or has lost its indentation, read it again with a file read.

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

- Trigger a fork at **90K** of **total** context — that leaves headroom under the 130K smart-zone
  budget for growth the check can't see (mid-turn, between checkpoints).
- gx also sends one note when total passes **90K**. It does not stop the session. Act on it as the
  90K trigger, the same as when your own check shows 90K total.
- The ticket's budget counts work only, so for the record compare **work** with the ticket's
  `expected_context_window`, never total. Work above `expected_context_window` alone is not a fork
  trigger.

If the check itself fails (the command errors or can't identify the session), treat that as
over-budget: a fork trigger fires.

As a backstop, gx interrupts an implement session once, 20000 below the smart zone, and tells it not
to compact: restore any temporary break you made in product code for a red run (with a file edit),
commit what passes, then finish a tiny remainder or fork the rest. If that stop cut off
`gx check`, see [When the fork guard rejects `gx check`](#when-the-fork-guard-rejects-gx-check). For
any other command it cut off, see [Commands a gx stop interrupted](#commands-a-gx-stop-interrupted).

Cost grows with turns as well as with context size, because the whole context is re-read on every
turn. In one sample, the tickets in the costliest decile ran about 180 turns against about 40 for a
median ticket, and most stayed under 90K. So about **100 tool calls** with work left is also a fork
trigger, even if the token check passes.

Also fork, independent of token count, on a **kind-mismatch**: if mid-implementation you discover
the ticket actually needs new plumbing/infra the original ticket didn't scope for (not just an
extension of existing logic), that's gx-to-tickets' plumbing/feature split showing up late, not a
budget problem — fork it the same way regardless of how much budget is left.

**Finish a tiny remainder.** A new session costs much start-up context. So when a fork trigger
fires (90K total, about 100 tool calls, a failed budget check or the fork guard), finish in this
session if what is left is only finishing steps, or named edits of about **10K** of work or less.

- Finishing steps are: the final `gx check` and fixes for failures your own diff causes, repeat
  runs, the diff review, the commit, the iteration summary, spec deviations and the finished report.
- A named edit is one whose file and change you can state now, with no more exploration. The 10K
  covers all of them together, with their tests.
- An unrun Mock check and unwritten tests are not finishing steps. They count toward the 10K.
- The 10K is counted once, from the first time a trigger fires. A later checkpoint does not reset
  it. If the remainder grows past it, fork.
- A kind-mismatch is still forked, whatever its size.

Otherwise, and for a kind-mismatch, fork:

1. **Finish the current thread to green.** Get to the nearest point where tests pass and the code
   compiles/typechecks — don't fork off a broken half-edit. If nothing's been coded yet (the
   trigger fired during exploration/design), there's nothing to make green; skip to step 2 and carry
   the design reasoning forward as notes instead of a diff.

   **A red part too big to finish.** If getting the thread to green does not fit the tiny-remainder
   allowance (named edits of about 10K or less), stop working on it. Do not carry on to look for a
   green point. Save the unfinished part as a diff, then revert it:
   - Stage the files you changed or created, and run `git stash create`. It prints a snapshot commit
     and changes nothing, so the shared stash stack stays untouched.
   - Take the unfinished code out of the worktree with file edits and `git restore`. A temporary
     red-run break is restored, never carried into the patch.
   - Run `gx check` and commit what passes (step 2). Then `git diff --binary HEAD <snapshot>` is
     exactly the unfinished diff, with new files and binary changes. When nothing passes, the diff is
     the whole change and the tree is back at HEAD.
2. **Commit.**
3. **Create the follow-up ticket(s)**, each with one command, from a body file you wrote once with a
   file write:
   `gx tickets add <epic> --parent <original-id> --slug <descriptive-slug> --expected-context-window <tokens> --body - < <file>`.
   The body starts with a `# <title>` line. For an unfinished diff, the child body says in its own
   words what the patch does, what is still red (the failing assertion or compile error line) and how
   to apply it: `gx tickets show <child> --section "Unfinished diff"` piped into `git apply --3way`
   (git skips the fence lines; if it does not apply, use the diff as a reference and write the change
   again). Its last section is `## Unfinished diff`, holding the whole diff in a four-backtick `diff`
   fence. Never retype or shorten the diff: write the body file with the fence opening line last,
   then pipe the body file, the closing fence and the git output into `gx tickets add ... --body -`
   (for example `{ cat <body-file>; git diff --binary HEAD <snapshot>; printf '%s\n' '````'; } | gx tickets add ... --body -`).
   The diff goes in at add time, because the original never writes to a child after the add. Fence
   lines inside a diff can make the claim lint report a false miss; pass `--allow-claim-misses` only
   when every reported miss comes from the diff. Follow
   [gx-tracker-forking.md](../gx-tracker-forking.md#mid-flight-forking) for the rest of the body
   rules and for a refused add. Estimate by gx-to-tickets' method. `parent` is the
   only edge a fork produces: give the new ticket no `blocked_by` naming the original. You write
   nothing else on the original; gx copies its unsettled mock states into the child
   ([gx-tracker-forking.md](../gx-tracker-forking.md#mid-flight-forking) has the progress rule).
   Move any not-yet-finished acceptance criteria off the original
   ticket onto the new one(s) word for word: never reword, merge or write new criteria on your own
   ticket. This chain is uncapped; for non-mock work each fork narrows what's left, so it's
   self-limiting. Do this **autonomously** — no pause for user approval; this exists to keep the
   outer loop unattended.

   **Size the child from what you measured.** Start at your own `expected_context_window`. Raise it
   by what you measured: take **work** from your last `gx agent context-window` check, count again
   the exploration and design reading the child must redo in its fresh context, then add its edits,
   tests and checks. Go below your estimate only when the remaining work is clearly smaller, and
   say why in one line in the child's body. gx warns on a lower estimate and still opens the ticket.
4. **Close the original**, with `gx tickets set <addr> --iteration-status finished`. gx stamps
   `actual_context_window` and `prefix_tokens` itself, so write no token count into the ticket. gx
   also does the merge that sets `status: done`: the report can only start a merge, never conclude
   one, gx's own commit count decides that. Nothing about the
   new tickets is recorded on the original; their own `parent` is the whole edge. If step 1 had
   nothing to commit (design/exploration only, or the whole change was red and went into the child as
   an `## Unfinished diff`), also pass `--commitless true`:
   `gx tickets set <addr> --iteration-status finished --commitless true`. Without it, ralph-loop's
   stalled-agent detection flags the forked original `needs-repair` instead of adopting it as done.

## When the fork guard rejects `gx check`

The fork guard's interrupt can reject a `gx check` that is running, and the tool result then reads
as if a person refused it. gx interrupted it, and `gx check` is still required:

1. Say so: gx interrupted `gx check` automatically, and it is still required.
2. Rerun the interrupted changed-file check, then finish.
3. If the rerun is denied, run `gx tickets ask`
   (see [When only a person can answer](#when-only-a-person-can-answer)).

Skip `gx check` only when the ticket has no commit of its own and `git status` is clean. A clean
tree alone is not enough: after "commit what passes" the tree is often clean while the ticket has
commits, and those still need `gx check`.

## Commands a gx stop interrupted

A gx stop at a context limit can cut off any running command, and its result then reads as if a
person refused it.

- A rejected edit or write may already be applied. Run `git status` and `git diff` before you
  decide what is built.
- An interrupted command is neither done nor refused until you check. Check its effect before you
  report it. For example, after an interrupted `gx tickets add`, run
  `gx tickets show <epic> --brief` and do not open the same ticket twice.
- Redo an interrupted red run. If it cannot be redone, record `Red-first: no: <reason>`, and say in
  the reason that the run was not done. On a ticket with Test seams, a `no:` reason must start with
  `premise rejected`, `interrupted` or `test-only` (see [gx-tdd](../gx-tdd/SKILL.md)); gx refuses any
  other, so do the red run first.
- `gx check` has its own steps: [When the fork guard rejects `gx check`](#when-the-fork-guard-rejects-gx-check).

## When only a person can answer

Follow [gx-local-tracker.md](../gx-local-tracker.md)'s announce-and-stop rule: never call an
interactive prompt. Commit whatever is green first, then run `gx tickets ask` (wording and syntax
are in the tracker) and end your turn. This is not a fork — the same ticket resumes once a person
answers.

**A sibling's work has not merged yet, and you have committed nothing?** If the ticket cannot be built
without it, do not ask. Revert uncommitted changes first, run
`gx tickets block <addr> --on <addr>` (your ticket, then the blocker) and end your turn. gx adds the
blocker to `blocked_by`, reopens your ticket and claims it again once the blocker is done. Never
report a commitless finish for it: that marks the ticket done unbuilt. With commits already made,
ask or fork instead. A bug that cannot happen is not unbuilt work: see
[Premise rejected](#premise-rejected).

**Do not ask to confirm your own in-scope recommendation.** When the action you would recommend is
to file a follow-up for work you could not reach (and it is in scope), file it and finish, and say so
in the final message. To file it, load [gx-follow-up](../gx-follow-up/SKILL.md), `unattended`. A
rubber-stamp question stalls the ticket while the wait counts into its elapsed time.

The same applies when:

- **the ticket itself allows a fallback**: take it, record it under `## Spec deviations`, and
  finish (a fallback never covers a mock state);
- **the question could be answered with "agree"**: act on your recommendation;
- **a guard or test failure your own diff causes** needs a fix: fix it.

Ask only for a real fork, where the right answer is not obvious or the cost is irreversible, and
before raising a limit. gx refuses `finished` while a [Mock check](#mock-check) state is unsettled,
whatever fallback the ticket allows.

## Premise rejected

A bug fix ticket whose bug cannot happen does not pause you: do not ask, finish it. This needs
evidence, such as the gate that blocks the call path or a test that shows the claimed behaviour does
not occur. A red run you could not produce is not proof by itself.

1. Revert uncommitted changes.
2. Record a `Premise rejected` bullet, with the evidence, under `## Spec deviations`.
3. For any side defect you saw, load [gx-follow-up](../gx-follow-up/SKILL.md), `unattended`.
4. Add the iteration summary (`Red-first`: `n/a: premise rejected`).
5. Run `gx tickets set <addr> --iteration-status finished --commitless true --premise-rejected "<reason>"`.
   With unsettled mock states, gx then asks the Person in one question.
   In that question's `gx-question` block, each option carries one key: `difference: "<state> | <part> | <property>"`
   approves that difference, and `unit: "<state> | <part>"` removes that unit. gx applies the answer with
   `gx tickets mock-approve <addr> --question N [--remove-unit]`.

If the ticket bundles other work whose premise holds, build that, keep the bullet, and finish with a
normal commit instead.

## Mock check

If the ticket has a `## Mock check` section, run it before you report finished. Find it by that
heading. It lists the mock file, the states with their widths, the parts and the fixture scenario.
A ticket without that heading does not read `MOCK-CHECK.md`, even if it cites mock styling or says a
later ticket runs the look check.

- Read the mock HTML styling for the parts you build before you write any code: colours, casing,
  placement and token names. Code against those facts, so styling gaps do not show up after the
  build.
- While building, put `data-mock-part="<p>"` (the mock's own name) on each listed part, in source
  code. The check finds the built part by it. Never inject it at check time.
- Run the mock check before the final `gx check`, not after it. Fixes from the mock check then
  go in before the one `gx check` run.

- The map's mock directory is `$(gx tickets root)/<map-slug>/mocks/`. `<map-slug>` is the map's bare
  epic slug, with no `project:` part: the output of `gx tickets epic design <ticket's epic address>`.
- Run the steps in [gx-ui-check/MOCK-CHECK.md](../gx-ui-check/MOCK-CHECK.md) for each listed state and
  width, part by part, by the part selector. Do not copy the steps here.
- Check only the parts the ticket built.
- Record each result with `gx tickets mock add <addr> --mock <file> --state <s> --width <w> --part <p> --verdict pass|fail|unchecked`:
  one call per mock, state, width and part. A `pass` takes `--png` twice (the mock shot, then the
  built shot). A `fail` takes `--note` with one `<part> <property>` line per difference. An
  `unchecked` takes `--note` with the reason. Add `--terminal` for a terminal mock. A result binds
  to the web source tree id: after a web edit, record it again.
- gx refuses `finished` while a state is unsettled; an `unchecked` state is unsettled, never
  accepted. Settle it by one of: fix it and record a `pass`; get an approval of the `fail` note
  lines through `gx tickets ask`; fork (see below); `gx tickets mock hand-over <from> <to> --mock <file> --state <s>`
  to a later open implement ticket blocked by this one; or have the Person remove the unit.
- A `pass` needs a PNG read that returned an image. After the first empty read, record `unchecked`
  for that state and stop checking it; computed styles are never a substitute.
- Skipping the check is never a question to ask a person: "OK to finish without it?" has one
  answer, run it. Only a tool failure you cannot get past (after the MOCK-CHECK.md setup steps)
  justifies "When only a person can answer", and then you ask about that failure.
- Fix each look difference. A difference kept on purpose needs an approval through
  `gx tickets ask`; gx matches approvals to the `fail` note lines.
- **A state you cannot settle in this ticket is a fork, not a question.** This covers a fixture too
  thin to reach the state (for example one model and no effort levels, so the parts that need more
  never render) and look fixes that outgrow your budget. Commit what is green, then
  [fork](#forking-when-the-ticket-outgrows-budget) and finish without asking. gx copies the
  unsettled states into the child. The child's body lists the fixture change first (it makes the
  unreachable states reachable), then each look fix from your `fail` notes, then the re-run of the
  check. Never ask "accept the fails, or add a richer fixture?": approving a `fail` is only for a
  difference kept on purpose, and a partial check on a thin fixture is not a pass.
- Not the gx repo (no `testutil/gxfixture`)? The fixture-based check cannot run, and that is not a
  question for a person. Follow "Projects without the gx fixture" in MOCK-CHECK.md (drive the
  project's dev server), report each state `skipped: no gx fixture` plus what you saw, and finish.
- A named mock file that is missing is a check that cannot run. Follow "When only a person can
  answer": commit what is green, run `gx tickets ask` naming the missing file, end your turn. Never
  report a check that did not run.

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
break in the red run of a test-only flow ([E2e work](#e2e-work-one-order)).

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

- Start with `gx check --tests-on-red-guards` when evidence already identifies at least one red
  guard and shows why every known guard failure falls outside the ticket's changes. For example,
  an available epic-base check record shows the same violation and the ticket's edits leave the
  affected inputs untouched. A guard name or matching check-time HEAD alone is insufficient.
- Start with plain `gx check` when there is no known guard failure, or when any known failure is
  ticket-owned or of unknown ownership. This includes mixed failures. Use the evidence already in
  hand and go straight to the check without ownership lookups or a base rebuild.

When the `test` kind is skipped with `guards failed`, the finish gate refuses the run. Fix
ticket-owned guard failures and rerun. If evidence becomes available that shows every remaining
guard failure is outside the ticket's changes, rerun with `gx check --tests-on-red-guards`.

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

When the failures were already red before you started (a sibling ticket pushed a size guard over its
limit, a test family red on the base), do not rebuild a baseline worktree to prove it and do not
file one follow-up per test. File one follow-up for the family (or find the open one, which the
refusal message names; file through [gx-follow-up](../gx-follow-up/SKILL.md), `unattended`, here
and for `--check-failures`) and finish with `--iteration-status finished --known-failures <addr>`;
`--check-failures` is for one follow-up per failing test of your own run. Both flags check that the
follow-ups name every failing test (full name or the subtest's parent) in their title or `## Problem`
section; a placeholder or unrelated address is refused. Both flags need a recorded failed run of the
current tree: they cannot replace running `gx check`.

The paragraphs above and below do not cover a failure in a file the ticket touched or a count it
raised: fix, fork or block, as [the failing-tests rule](../gx-failing-tests.md) says.

When you find a red test or guard that is not yours, load
[gx-follow-up](../gx-follow-up/SKILL.md), `unattended`: search the follow-ups
(`gx tickets follow-up search`), file one if none exists, and write its address
(`project:epic/ID`) on the "known red" line in `## Spec deviations`. `--iteration-status finished`
is refused for a "known red" line that cites no follow-up.

Never run `gx check --full`. Ticket agents run changed-file `gx check`. The epic's verify ticket,
the proof and the person run `gx check --full` (the verify ticket runs it and the soak in the
background and polls).

A new or changed test that waits on time or concurrency gets
[repeat runs](../gx-test-guidelines/SKILL.md#repeat-runs) before commit, through `gx brief`. Run
`gx check --kind format,lint` before any repeat run (Go, vitest or Playwright). For a Playwright
flow, follow [E2e work](#e2e-work-one-order).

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

## New e2e flows

- Try vitest or a Go test first.
- Need a flow the spec did not approve? Leave `maxFlows` unchanged and pause the ticket with
  `gx tickets ask`. Name the flow title, the scenario and the reason. The Person ends the pause with
  Answer or Resume. No flow is added inside a running Design; it waits for the next Design.
- A flow split only for the 45 s limit counts as a new flow.
- A fix ticket with no Design raises the cap by 0.
- The guard counts only the approved N in the spec's `New e2e flows: N` line. Edits of N on the
  branch count for nothing.

## E2e work: one order

For a new or changed Playwright flow, do these steps in this order. Run a step again only when a
later step made you change the flow or the product code. In gx, the commands and the flow detail are
in the `gx-only-e2es` skill.

1. **Red run.** See the flow fail on the old product code, at the steps you added. A test-only flow
   already passes there: temporarily break the product line it asserts, run the flow, and restore
   the line with a file edit (Edit). When that is impractical, record `Red-first: n/a: <reason>`.
2. **Green.** Make the change, or restore the broken line, and see the flow pass.
3. **Diff review.** [Check the diff against the ticket](#check-the-diff-against-the-ticket), and
   finish any cleanup or refactor you still want, so the product code is settled.
4. **Format and lint.** Run `gx check --kind format,lint,guards` and fix what it reports. Exit 3 (no
   applicable checks) is not a failure. In a changed-file run the format kind rewrites files. This
   run does not replace the final `gx check`.
5. **Repeat runs.** `--repeat-each 20`, on new or rewritten flows only
   ([repeat runs](../gx-test-guidelines/SKILL.md#repeat-runs)). Run other flow files, as neighbours,
   at this step or later.
6. **`gx check`.** Choose the command for the final run using the
   [first-run rule](#required-changed-file-check).
7. **Commit.**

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
