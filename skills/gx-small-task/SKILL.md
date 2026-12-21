---
name: gx-small-task
description: Run a small task from one idea to a merge or a PR, started by the Person.
disable-model-invocation: true
---

# Small task

Take the Person's idea (the text after the command) from grilling to a merged branch or a PR. Change
files with a file edit or file write only. Shell rules: [gx-shell-rules.md](../gx-shell-rules.md).

Order: start check, grilling, worktree, plan (only for a multi-step task), build, check, delivery,
removal.

## Start check

Before the first grilling card, read the Agent's own row from `gx agents list --json`. Find it
through `GX_AGENT_SESSION`, never from a branch name. The project for every later command comes
from that row.

With no row (the variable is unset, or the server does not list the id) or a row that is not a plain
chat (a Design, Triage or Fix session), stop with one line, "run it in a plain gx chat", and make
nothing.

## Grilling

Follow [gx-grilling](../gx-grilling/SKILL.md). Ask one round of at most 3 cards, each with a
recommended answer. Put low-risk questions under "Decided unless you object". Run a second round only
when an answer raises a new question. When nothing is open, give a 3-line summary of what will be
built.

A stop after the grilling makes no worktree, branch or link.

## Worktree

Choose after the grilling and before the plan, without asking.

- **Reuse** the row's `own_worktree` when that worktree is clean and has no commit ahead of trunk.
  If the chat has an earlier link, clear it with `gx agents link-worktree --clear`.
- **Otherwise make a new one**: `gx worktrees add <name> --project <p> --json`, where `<name>` is a
  short kebab-case slug of the task. Retry with `-2`, then `-3`, only when the refusal reason is
  `worktree-exists`. On any other refusal, stop and report. Then link the chat with
  `gx agents link-worktree <path>`.

A chat in trunk, a Design worktree, a Queue agent's folder or another chat's worktree gets a new
worktree. So does a chat whose own worktree is dirty or ahead of trunk.

## Plan

Only when the task has more than one step. Write `docs/plans/<task-slug>.md` in the task worktree:
one-line steps with checkboxes. Ask the Person a "Start the build with this plan?" yes/no card, and
start no subagent before the answer. A one-step task has no plan and no card.

The plan file is deleted in a last commit before the merge or PR, so trunk gets no plan file.

## Too big

Only after the grilling or after the plan: when the work is too big for one reviewable PR, stop and
offer a Design with the same idea.

- After the grilling, nothing was made.
- After the plan, delete the uncommitted plan file. Remove the worktree, branch and link the Agent
  made in this run (clear the link with `gx agents link-worktree --clear`). Remove nothing of a
  reused own worktree.

Never stop for size once the build has started.

## Build

Use [gx-implement-subagent](../gx-implement-subagent/SKILL.md) unchanged: one subagent for a
one-step task, one per plan step in order for a plan.

- A subagent starts only after the Agent reviewed and committed the previous step.
- Subagents never commit. The Agent reviews the diff and commits once per step. A review fix goes
  into the same commit, and the plan checkbox is ticked in that commit.
- Each subagent runs only the smallest checks for its step.

## Check

After the last step, run `gx check --since <trunk>` in the task worktree, never `--full`.

- Exit 3 (no applicable checks): tell the Person and go on.
- Exit 2 (gx could not run): stop with a report. Nothing is merged or pushed.
- A failed check goes to a build subagent through step 3 of
  [gx-implement-subagent](../gx-implement-subagent/SKILL.md), for at most 2 fix rounds. Then ask the
  Person.
- Sort a failing test with [gx-failing-tests.md](../gx-failing-tests.md) first, so a flaky test is
  not treated as a branch fault.
- Never weaken, skip or delete an assertion to get green. Ask the Person when a fix needs a design
  choice, a raised limit or a guard exemption.

## Delivery

Read `gx server settings --project <p> --json`. An unset value means merge. `--pr` or `--merge` on
the call overrides it for one task. Never ask which one.

Delete the plan file in a last commit first.

### Merge

Follow [gx-merge](../gx-merge/SKILL.md) in manual mode on the task branch (rebase,
`gx check --since <trunk>`, a second merge when needed). A stop inside gx-merge (a conflict it
cannot resolve, a design choice) is reported to the Person with the branch untouched. Merge nothing
by guess.

### PR

Run `git push origin <branch>`, never a bare push. Then run `gh pr create` with a title and body
the Agent writes from the task summary and the diff. Report the PR link and end the run.

The last message names the Cleanup page as the place that removes the worktree and branch after the
merge, and says local trunk must contain the merge first. No PR watcher: the Person starts review
and CI fixes by hand in a normal chat.

## Removal

Right after a successful merge, run
`gx server cleanup-remove --project <p> --branch <branch>`, with the project from the Agent's own
row.

- Never remove a worktree that is the chat's own. Tell the Person to remove it from the Cleanup page
  after the chat ends.
- Never pass `--force`. A dirty worktree is refused: report why and leave it.
- Never delete a remote branch.
- Leave a built but unmerged task (a PR run, a stopped merge) alone.
