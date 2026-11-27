---
name: gx-merge
description:
  Merge a branch/worktree onto the repo's trunk. Tries gx's deterministic
  ff-only merge, and on non-fast-forward, rebases, resolves conflicts, runs
  the repo's checks (one fixer pass, flaky-test triage), then retries the
  merge. With `--ticket <addr>` it runs as a merge ticket, never runs
  `gx merge`, and leaves the ff to the server. It never pauses for confirmation.
disable-model-invocation: true
---

# gx Merge

Owns the judgment half of merging a branch onto the repo's trunk
(`project.json`'s `trunk`, else the detected default) — `gx merge <branch>`
(see ADR 0015) handles the deterministic half (resolve trunk and the branch,
attempt `git merge --ff-only`) and stops the moment it needs a decision only a
human/agent should make. Always read the branch it merged onto from `target`;
never assume "main".

Run every step without asking the person anything. Each stop condition below
reports and ends the run; none waits for a reply.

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
- **`"needs_rebase"`** — continue to Step 2.
- anything else (a plain command error, e.g. trunk is missing) — **stop:
  `gx merge failed: <error>`**.

### Ticket

Don't run `gx merge`. Instead:

1. Read `target` from the ticket: `gx tickets show <addr>`. Its title reads
   `Merge <branch> onto <target>`. If no target is there, **stop: `merge
   ticket names no target`**.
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
  `<branch> has no worktree, so gx-merge can't rebase it`.** The caller (e.g.
  `gx-cleanup`) needs to check out the branch in its own worktree first. In
  ticket mode the server recreates the feature worktree before launch, so
  this should not happen there; if the current worktree is not on `branch`
  (`git branch --show-current`), stop with the same reason.
- **`git status --porcelain` in `worktree_path` is non-empty** — **stop:
  `feature worktree <worktree_path> is dirty: <files>`**. Never commit,
  stash or discard someone else's changes.
- Otherwise continue.

## Step 3: rebase

Run `git rebase <target>` in `worktree_path`.

If it reports conflicts, resolve them **inline** with the
[gx-resolving-merge-conflicts](../gx-resolving-merge-conflicts/SKILL.md)
skill — same conversation/context, not a detached sub-agent, matching
`gx-cleanup`'s Step 7 convention for this same step. Two overrides:

- Skip its checks step; Step 4 below runs them once the rebase is done.
- When a hunk can't be resolved without inventing behaviour, don't force it:
  note the conflicting files (`git diff --name-only --diff-filter=U`), run
  `git rebase --abort` **first** so the worktree is clean on the pre-rebase
  branch, then **stop: `unresolvable rebase conflict in <files>`**.

## Step 4: run checks

Once the rebase is clean, go straight to the checks. Don't pause to show the
rebased diff.

Run `gx check --since <target>`. Each failure kind in its output has its own
path; all paths run in both modes.

While you fix a failure, run `gx check --kind guards` after each batch of edits
(seconds), before the full `gx check --since <target>`. A `test` kind skipped
with `guards failed` has run no tests: fix the guards first, then rerun.

A relaunched merge (ticket mode, a previous `## Handoff` that lists failing
tests) reruns those tests before it reports `finished`.

### Format, lint or typecheck failure: one fixer

The first time a format, lint or typecheck kind fails in this run, launch **one**
fixer subagent in `worktree_path` with the failing output. It fixes only what
the output names, without changing behaviour, and commits on the rebased
branch with the subject
`<branch>: Fix typecheck/lint after rebase onto <target>`. The commit goes
with the branch, so a merge ticket stays commitless.

Then rerun **all** checks from the start. The fixer runs once per run: if
typecheck or lint/format fails again, **stop: `checks still fail after the
fixer: <check>`** with the output. Keep the rebased branch and the fixer
commit.

### Test failure: flaky-test triage

Launch a triage subagent in `worktree_path` with the failing tests and their
output. It sorts each failing test with
[the failing-tests rule](../gx-failing-tests.md) and returns one verdict per
test, with the rerun results and the evidence.

- **Branch-fault test that asserts behaviour the branch removed on purpose**
  (the diff or the ticket shows the removal) — update or delete it under
  "Fixing a failing test" below, without pausing. Treat the rest as below.
- **Branch-fault test whose expected value or list is stale, with a small fix** — see "Small
  test drift" below. Fix it without pausing.
- **Any other branch-fault test** — keep the rebased branch and **stop: `tests
  fail after rebase onto <target>: <tests>`** with the check output. If any
  of them fails on trunk too, the reason says so: `… (fails on trunk too)`.
- **All flaky** — continue with the remaining checks. File one follow-up per
  flaky test through [gx-follow-up](../gx-follow-up/SKILL.md) (it dedupes):
  the finding is the test, its rerun results and output; Source names the
  branch and, in ticket mode, `<addr>`; pass `unattended` and `category: bug`.
  Note the address it returns for each.

### Fixing a failing test

When a person's answer tells you to fix failing tests, or a failing test asserts behaviour the
branch removed on purpose, first decide why each one fails:

- **It caught a real bug** in the branch — fix the code, not the test.
- **It is flaky, or checks behaviour the branch changed or removed on purpose** — fix the test, or
  delete it when nothing is left to assert. Do this without asking. A flaky test waits for the
  event (poll with a timeout), never a fixed sleep.

Never weaken, skip or delete an assertion just to get green. If you can't tell which case it is,
stop and say so. Commit on the rebased branch as `<branch>: Fix <test> after rebase onto <target>`,
then rerun **all** checks from the start.

### Small test drift

Fix a failing test yourself, without `gx tickets ask`, when the fix only updates an expected value
or list to match behaviour the diff shows on purpose, and it changes 10 lines or fewer. Fix it as
in "Fixing a failing test". In ticket mode, log it under `## Spec deviations`
(`gx tickets section <addr> "Spec deviations" -`): one bullet with the test, the old and new
expectation, and why.

Ask only when the fix means choosing between two test designs (for example, exempting a case
versus adding cases). That is a product choice.

### All checks pass

Continue to Step 5.

## Step 5: finish

- **Manual** — re-invoke `gx merge <branch>` (the original arg, not the
  resolved `target`/`branch` pair) for the final ff-only merge now that the
  rebase brought it up to date. Report the outcome and any flaky-test
  follow-ups.
- **Ticket** — skip `gx merge`. If any flaky-test follow-ups were filed, list
  their addresses with `gx tickets section <addr> Resolution -`. Then run
  `gx tickets set <addr> --iteration-status finished`; the server checks the
  rebase finished and `<target>` is an ancestor of the branch, then does the
  ff.

In ticket mode, before you report `finished`, append your entry to `## Iteration summaries`
([format](../gx-local-tracker.md#iteration-summaries), inlined here so you need not look it up):
`gx tickets summary add <addr> --did '...' --went-wrong '...' --decisions '...' --left '...' --red-first '...'`.
The five flags are the bullets `Did`, `Went wrong`, `Decisions`, `Left`, `Red-first` (`yes`, or
`n/a: <reason>`), one line each. Single-quote the values, so the shell expands nothing in them. gx
writes the heading and keeps earlier entries.

Finish with zero background shells: read and stop (TaskStop) any background shell that is
still open before reporting.
