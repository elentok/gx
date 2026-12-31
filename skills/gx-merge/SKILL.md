---
name: gx-merge
description:
  Merge a branch/worktree onto the repo's trunk. Tries gx's deterministic
  ff-only merge, and on non-fast-forward, rebases, runs the repo's checks,
  then retries the merge. Subagents resolve the conflicts and fix the failed
  checks (the branch's own guard and test failures and mechanical guard
  failures from the target, one fixer pass, flaky-test triage). With
  `--ticket <addr>` it runs as a merge ticket, never runs `gx merge`, and
  leaves the ff to the server. It never pauses for confirmation.
disable-model-invocation: true
---

# gx Merge

Owns the judgment half of merging a branch onto the repo's trunk
(`project.json`'s `trunk`, else the detected default) — `gx merge <branch>`
(see ADR 0015) handles the deterministic half (resolve trunk and the branch,
attempt `git merge --ff-only`) and stops the moment it needs a decision only a
human/agent should make. Always read the branch it merged onto from `target`;
never assume "main".

Run every step without asking for confirmation. Only a stop condition below
ends the run early (see "Stopping").

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.

## Modes

- **Manual** — `/gx-merge <branch>`. Runs Steps 1–5, including the final
  `gx merge`.
- **Ticket** — `/gx-merge --ticket <addr>`, launched by the server for a
  `type: merge` ticket. The branch is the epic named in the address
  (`<project>:<epic>/<id>` → `<epic>`); don't look for it anywhere else. Same
  steps, but Step 1 is an ancestry check instead of `gx merge`, and Step 5 is
  reporting `finished`. Ticket mode never runs `gx merge`: the server owns
  trunk, so it does the ff under its own per-trunk lock and dirty-trunk check.
  Never edit the ticket's `status`; report through `--iteration-status` only.

## Subagents

Keep the main session small. It runs the commands, reads short reports, files and closes follow-ups,
writes to the ticket, asks the person and finishes. Subagents resolve conflicts and fix failed
checks.

For every subagent of this skill, the triage one included:

- Start a subagent on the worker tier: pass the output of `gx agent model worker` as the call's
  model; a second word is its `reasoning_effort`. Passing the effort and waiting for the report
  follow [Skill conventions](../gx-local-tracker.md#skill-conventions).
- Run one subagent at a time in `worktree_path`, so two never write to it together.
- Its prompt tells it to run Go tests with `gx brief go-test` (`gx brief sort-failure` when sorting
  a failure), never a raw `go test`.

## Stopping

Every stop below says **stop: `<reason>`**. How to stop depends on the mode:

- **Manual** — report the reason (with any output it names) and end the run.
- **Ticket** — follow [gx-local-tracker.md](../gx-local-tracker.md)'s
  announce-and-stop rule:
  1. `gx tickets ask <addr> --body -` — the `## Question` opens with the
     reason as a one-line summary, then the detail (check output, file list)
     and what a person can do about it.
  2. The `## Handoff` in the same body states the feature worktree (rebase
     aborted, or rebased branch kept and at which commit), any fixer commit,
     and any follow-ups already filed.
  3. End your turn.

Leave trunk untouched at every stop. Never push to a remote at any point in
this flow — pushing stays an explicit, separate action for the user.

## Step 1: attempt the deterministic merge

### Manual

Run:

```
gx merge <branch> --json
```

Branch it three ways on `status`:

- **`"merged"`** — done. Report it (`target` names the branch it merged into)
  and stop.
- **`"needs_rebase"`** — continue to Step 2. A `starting_point` in the JSON is
  the point Step 3 rebases from.
- anything else (a plain command error, e.g. trunk is missing) — **stop:
  `gx merge failed: <error>`**.

### Ticket

Don't run `gx merge`. Instead:

1. Read `target` from the ticket: `gx tickets show <addr>`. Its title reads
   `Merge <branch> onto <target>`. If no target is there, **stop: `merge
   ticket names no target`**. A `Starting point:` line in the ticket names the
   point Step 3 rebases from.
2. `worktree_path` is the current worktree (`git rev-parse --show-toplevel`);
   the server launches the agent in the feature worktree.
3. Run `git merge-base --is-ancestor <target> <branch>`:
   - **exit 0** — the branch already holds `target`, so the server can ff it.
     Go to Step 5.
   - **exit 1** — continue to Step 2.
   - anything else (e.g. an unknown ref) — **stop: `ancestry check failed:
     <error>`**.

## Step 2: check the worktree

Manual: the result carries `branch`, `target`, and `worktree_path`. Ticket:
Step 1 set them. `git rebase` requires a working tree, so the rest of the flow
only runs when one is checked out for `branch`:

- **`worktree_path` is empty** — no worktree is checked out for `branch`, and
  none may be created or checked out to run the rebase in: doing so risks
  running the rebase in trunk's own worktree, checking `branch` out there and
  leaving trunk's checkout off trunk (violating ADR 0015's guarantee that this
  flow never touches a worktree's current branch out from under it). **Stop:
  `<branch> has no worktree, so gx-merge can't rebase it`.** The caller
  needs to check out the branch in its own worktree first. In
  ticket mode the server recreates the feature worktree before launch, so
  this should not happen there; if the current worktree is not on `branch`
  (`git branch --show-current`), stop with the same reason.
- **`git status --porcelain` in `worktree_path` is non-empty** — **stop:
  `feature worktree <worktree_path> is dirty: <files>`**. Never commit,
  stash or discard someone else's changes.
- Otherwise continue.

## Step 3: rebase

In `worktree_path`, when Step 1 named a point and
`git merge-base --is-ancestor <point> HEAD` exits 0, run
`git rebase --onto <target> <point>`. The branch is stacked, and this leaves out
the other epic's old commits. Otherwise run `git rebase <target>`: a point that
is no longer on the branch means an earlier run already rebased it.

Each time the rebase stops on a conflict, start a new subagent per conflict stop to resolve that
stop's files, however small the conflict is. Its prompt says:

- Follow the [gx-resolving-merge-conflicts](../gx-resolving-merge-conflicts/SKILL.md) skill in
  `worktree_path`.
- Resolve the files. Run `gx brief conflicts --check` before staging, stage them, then stop. This
  overrides the skill: do not commit, do not continue the rebase and do not run the checks. Step 4
  runs them once the rebase is done.
- This also overrides "Always resolve": when a hunk can't be resolved without inventing behaviour,
  do not force it. Report it back.
- Report in a few lines.
- Paste the short block of [gx-shell-rules.md](../gx-shell-rules.md) into the prompt.

Then run `git rebase --continue` yourself. The next stop gets another new subagent.

When a subagent reports a hunk it can't resolve, note the conflicting files
(`git diff --name-only --diff-filter=U`), run `git rebase --abort` **first** so the worktree is
clean on the pre-rebase branch, then **stop: `unresolvable rebase conflict in <files>`**.
In ticket mode, when the ticket's body says what to do with a conflict you cannot resolve, do that
instead of stopping.

## Step 4: run checks

Once the rebase is clean, go straight to the checks. Don't pause to show the
rebased diff.

Run `gx check --since <target>`. Each failure kind in its output has its own
path; all paths run in both modes.

Subagents make every fix for a failed check: guard failures (those also on `<target>` included),
test failures and flake fixes, format, lint and typecheck failures, a regenerate command, and a fix
a person picked in an answer. The sections below say what each fix is. Each fix subagent gets:

- the failing output
- the short block of [gx-shell-rules.md](../gx-shell-rules.md), pasted as is
- [gx-simple-code.md](../gx-simple-code.md), pasted whole
- the commit subject for its kind, to commit on the rebased branch
- the "When to ask" rules and "Never weaken, skip or delete an assertion to get green"
- the text of the section below for its failure kind (Guard failure, Format, lint or typecheck
  failure, Test failure with "Fixing a failing test", Regenerate command, as they apply)
- the commit rule: it commits only after the checks it ran for the fix exited green. It runs each
  check as its own call and reads the result, never joins a check and `git commit` with `;`, never
  pipes a check through `tail`, and runs `git add` and `git commit` as separate calls. On red it
  does not commit and reports the output back
- the rename rule: for a many-file mechanical rename it uses `gopls rename` (`-w` applies it, see
  [gx-gopls](../gx-gopls/SKILL.md)) or one Edit per file, never `perl -pi`, `sed -i` or a script

A fix subagent never asks. It reports a "When to ask" case back, and you stop with that reason. It
also reports what you have to log, such as a changed test expectation or a regenerate command it ran.

A fix subagent runs `gx check --since <target> --kind guards` after each batch of edits (seconds),
before it commits; put the real target name in place of `<target>` in its prompt.
Then you [rerun](#rerun-after-a-fix-commit). A `test` kind skipped with `guards failed` has run no
tests: have the guards fixed first, then rerun. For guards that are red for a reason the ticket does
not own, run `gx check --since <target> --tests-on-red-guards`.

A relaunched merge (ticket mode, a previous `## Handoff` that lists failing
tests) reruns those tests before it reports `finished`.

Every guard failure and every test failure that the branch causes is fixed without asking (by a fix
subagent), whatever the size. The only exceptions are under "When to ask".

### Guard failure

Fix the code, for example move or split code for a size limit, or replace an added sleep. A
mechanical move is not a design choice. Commit on the rebased branch as
`<branch>: Fix guards after rebase onto <target>`, then follow
[Rerun after a fix commit](#rerun-after-a-fix-commit).

A guard that also fails on `<target>` is fixed too, by a fix subagent, when the fix is mechanical
(moving or splitting code counts). Don't ask; "When to ask" lists the only exceptions. The subagent
does step 1 and reports the commit; you do steps 2 and 3 from its report, then step 4:

1. Commit it on the rebased branch as a separate commit, not mixed with other fixes:
   `<branch>: Fix guards also failing on <target>`.
2. Log it under `## Spec deviations` (`gx tickets section --append <addr> "Spec deviations" -`)
   in ticket mode, or in the Step 5 report in manual mode.
3. Find the open follow-up that tracks the failure with `gx tickets follow-up search` and append the
   fix to it with `gx tickets section --append <addr> Evidence -`. With none, file it through
   [gx-follow-up](../gx-follow-up/SKILL.md), `unattended`.
4. Follow [Rerun after a fix commit](#rerun-after-a-fix-commit).

### Format, lint or typecheck failure: one fixer

The first time a format, lint or typecheck kind fails in this run, launch **one**
fixer subagent in `worktree_path` with the failing output. It fixes only what
the output names, without changing behaviour, and commits on the rebased
branch with the subject
`<branch>: Fix typecheck/lint after rebase onto <target>`. The commit goes
with the branch, so a merge ticket stays commitless.

Then follow [Rerun after a fix commit](#rerun-after-a-fix-commit). The fixer
runs once per run: if typecheck or lint/format fails again, **stop: `checks
still fail after the fixer: <check>`** with the output. Keep the rebased branch
and the fixer commit.

### Test failure: flaky-test triage

Run `gx tickets follow-up search <test name>` for each failing test. Launch a
triage subagent in `worktree_path` with the failing tests, their output and the
open follow-ups found (addresses and titles). It sorts each failing test with
[the failing-tests rule](../gx-failing-tests.md). That verdict is final: no more
repeat runs (`-count`, `--repeat`), no root-cause work (no `-overlay`, no
bisecting). It returns at once with one verdict per test: the verdict line as
printed, with its pass counts (for example `branch 3/3 passed`), the evidence
log and the open follow-ups it printed. Three runs can miss a branch that made a
flaky test fail more often. That is accepted. The parent does not repeat the
triage runs after the verdict.

- **Branch fault** — fix it under "Fixing a failing test" below.
- **Pre-existing failure** — not the branch's. Keep the rebased branch and
  **stop: `tests fail after rebase onto <target>: <tests> (fails on trunk
  too)`** with the check output. Fix the branch faults first.
- **Flaky** — one rule. Fix the flake only when the branch changed that test
  file (`git diff <target>...HEAD --name-only`); how to fix it is under
  "Fixing a failing test". Otherwise continue with the remaining checks and
  file one follow-up per flaky test through
  [gx-follow-up](../gx-follow-up/SKILL.md) (it dedupes): the finding is the
  test, its verdict's pass counts (such as `branch 3/3 passed`) and output; Source names the branch and, in ticket
  mode, `<addr>`; pass `unattended` and `category: bug`. Note the address it
  returns for each.
  After a flake fix, once [all checks pass](#all-checks-pass), find its follow-up with
  `gx tickets follow-up search` and run
  `gx tickets close <addr> --reason fixed --note <note>`, where the note names
  the fix commit and the branch. Close it before the fix is on <target>.

### Fixing a failing test

First decide why each one fails:

- **It caught a real bug** in the branch — fix the code, not the test.
- **It checks behaviour the branch changed or removed on purpose** — fix the test, or
  delete it when nothing is left to assert.
- **It is flaky** — apply the flake rule in "Test failure: flaky-test triage". When it applies, the
  test waits for the event (poll with a timeout), never a fixed sleep.

Commit on the rebased branch as `<branch>: Fix <test> after rebase onto <target>`, then follow
[Rerun after a fix commit](#rerun-after-a-fix-commit). In ticket mode, log every fix that changes a
test expectation under `## Spec deviations` (`gx tickets section --append <addr> "Spec deviations" -`): one bullet with
the test, the old and new expectation, and why.

### Regenerate command

When a failing test's own output names a command that regenerates an artifact (for example a schema
snapshot) and the change is mechanical, run it without asking. A step the same output tells you to
add first (for example a named schema step) is part of that change, as long as the output leaves
nothing to decide about it. Commit as under "Fixing a failing test", and list each command in the
report: `## Spec deviations` in ticket mode, the Step 5 report in manual mode. A guard exemption or
an allowlist entry is not a regeneration: see "When to ask".

### Rerun after a fix commit

A fix is **Markdown-only** when every file changed since the commit that the last check run covered
is a Markdown file (extension `md`). This counts all fix commits made since that run. Confirm it
with `git diff --name-only <commit> HEAD`, not from memory.

A fix is **test-only** when every file changed since that commit is a Go test file (name ends in
`_test.go`) or a Markdown file, and at least one is a Go test file. Count and confirm it the same
way.

A fix is **package-scoped** when every file changed since that commit is a Go file (test or not),
confirmed with `git diff --name-only <commit> HEAD`, and the earlier full run's failures were all in
the changed packages or in packages that import them. Testdata, fixtures, web files and any other
non-Go file keep the full rerun.

Any other fix reruns all checks from the start with `gx check --since <target>`. That includes
testdata and fixture files, and web test files.

After a Markdown-only fix, run these and nothing else:

1. **Guards:** `gx check --since <target> --kind guards`. Keep `--since`: after the commit, a bare
   `gx check` selects only uncommitted files, so it finds none.
2. **The tests that failed**, through `gx brief`.
3. **The tests that read the changed files.** Search the test files for each changed file name and
   for its directory names, since a test can walk or embed a directory instead of naming the file.
   Run each matching package or test file whole. When unsure whether a test reads a file, run it. A
   `format` or `lint` command that checks Markdown counts too, so rerun that kind.
4. **Anything not yet passed:** a kind that was skipped (for example `test` skipped with
   `guards failed`), a kind or test step that never ran, and a kind that failed without naming its
   tests. Rerun each such kind whole with `gx check --since <target> --kind <kinds>`.

A failure in these reruns takes the same Step 4 failure path. After the next fix, judge again
which case applies.

After a test-only fix, run these and nothing else:

1. **Guards, format, lint and typecheck:** `gx check --since <target> --kind guards,format,lint,typecheck`.
   The format kind can rewrite files. When `git status --porcelain` is not empty after this step,
   commit the rewrite on the rebased branch and judge the rerun again.
2. **Each changed package, whole:** for the directory of every added, edited, renamed or deleted Go
   test file, run `gx brief go-test` on that directory. A directory with no Go files left runs
   nothing.
3. **The tests that failed**, through `gx brief`.
4. **The tests that read the changed files**, found as in the Markdown-only step 3. For a Go test
   file, only a test that opens, walks, parses or embeds files counts. A match on a Go import path
   or an identifier does not.
5. **Anything not yet passed:** as in the Markdown-only step 4, rerun each such kind whole with
   `gx check --since <target> --kind <kinds>`.

A failure in these reruns takes the same Step 4 failure path, and the next fix is judged again.

After a package-scoped fix, run these and nothing else:

1. `gx check --since <target> --kind guards,format,lint,typecheck` (commit a format rewrite as in
   the test-only case).
2. `gx brief go-test` on each changed package, whole, plus each in-repo package that imports one of
   them. A non-test fix can break an importer.
3. **The tests that failed**, through `gx brief`.
4. **Anything not yet passed:** as in the Markdown-only step 4.

Run the full `gx check --since <target>` at most once more, at the end, and only when the earlier
full run was red outside the changed packages and their importers. The parent does not repeat a
rerun that a fix subagent already ran on the same commit. It accepts the subagent's report of those
results.

### When to ask

For a guard or test failure the branch causes, and for a guard failure that is also on `<target>`,
stop only in these two cases:

- **The fix means choosing between two designs**, including two test designs (for example,
  exempting a case versus adding cases), or you cannot tell whether the branch or the test is
  wrong. **Stop: `design choice needed: <failure>`**.
- **The fix means raising any limit, or adding an exemption or allowlist entry to a guard.** Ask
  before you do it. **Stop: `<guard> needs a raised limit or an exemption`**.

Never weaken, skip or delete an assertion to get green.

When the stop is about a guard that also fails on `<target>`, keep the rebased branch. In ticket
mode, end the `## Question` with a `gx-question` block (format:
[gx-tracker-questions.md](../gx-tracker-questions.md) "The question block"). List the fixes the
person can pick, plus this option, so a relaunch does not ask again while `<target>` is unchanged:

```gx-question
type: options
options:
  - id: wait
    label: "Wait: answer only after the fix is on the target"
  - id: here
    label: "<the fix to make on this branch>"
```

On `wait`, run `git rebase <target>` again and rerun all checks. A fix picked for this branch
follows the steps under "Guard failure".

### All checks pass

All checks pass when each check passed, either in an earlier run of this rebase or in a rerun. An
earlier pass counts only when the later fixes were
[Markdown-only, test-only or package-scoped](#rerun-after-a-fix-commit). Continue to Step 5.

## Step 5: finish

- **Manual** — re-invoke `gx merge <branch>` (the original arg, not the
  resolved `target`/`branch` pair) for the final ff-only merge now that the
  rebase brought it up to date. Report the outcome, any flaky-test
  follow-ups filed, any follow-ups closed, and any fix for a guard that also
  failed on the target.
- **Ticket** — skip `gx merge`. If any flaky-test follow-ups were filed or
  closed, list their addresses with `gx tickets section <addr> Resolution -`. Then run
  `gx tickets set <addr> --iteration-status finished`; the server checks the
  rebase finished and `<target>` is an ancestor of the branch, then does the
  ff.

In ticket mode, before you report `finished`, append your entry to `## Iteration summaries`
([format](../gx-local-tracker.md#iteration-summaries), inlined here so you need not look it up):
`gx tickets summary add <addr> --did '...' --went-wrong '...' --decisions '...' --left '...' --red-first '...'`.
The five flags are the bullets `Did`, `Went wrong`, `Decisions`, `Left`, `Red-first`
(`yes: <the failing assertion line>`, `no: <reason>` or `n/a: <reason>`), one line each. Single-quote
the values, so the shell expands nothing in them. gx writes the heading and keeps earlier entries.

Finish with zero background shells: read and stop (TaskStop) any background shell that is
still open before reporting.
