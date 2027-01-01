---
name: gx-small-task
description: Run a small task from one idea to a merge or a PR, started by the Person.
disable-model-invocation: true
---

# Small task

Take the Person's idea (the text after the command) from grilling to a merged branch or a PR. Change
files with a file edit or file write only. Shell rules: [gx-shell-rules.md](../gx-shell-rules.md).

Order: start check, delivery choice and step list, grilling, worktree, plan (only for a multi-step
task), build, check, delivery, removal.

## Questions

Write every question to the Person, in any step, as a chat card in the round format of
[gx-grilling](../gx-grilling/SKILL.md). Never use AskUserQuestion: gx web shows its whole question as
one huge title. Keep the bold title to a few words and put the context in the body after it, which
may run over several lines. After the cards, end the turn. The answer arrives as the next message.

## Start check

Before the first grilling card, read the Agent's own row from `gx agents list --json`. Find it
through `GX_AGENT_SESSION`, never from a branch name. The project for every later command comes
from that row.

With no row (the variable is unset, or the server does not list the id) or a row that is not a plain
chat (a Design, Triage or Fix session), stop with one line, "run it in a plain gx chat", and make
nothing. A refused start check declares no step list.

## Delivery choice and step list

Right after the start check, read `gx server settings --project <p> --json`. An unset value means
merge. `--pr` or `--merge` on the call overrides it for one task. Never ask which one.

Then declare the steps, where `<last>` is `Merge` for a merge or `"Open PR"` for a PR, and
`<delivery>` is `merge` for `Merge` and `pr` for `"Open PR"`:

`gx agent progress start Grilling Worktree Plan Build Check <last> --small-task <delivery> --replace`

The commands are described in [gx-progress](../gx-progress/SKILL.md). Report each step when it
starts, with the `step` command its section gives.

When the run ends early, stop the list with a one-line reason:
`gx agent progress stop "<reason>"`. That is: the task is too big, a worktree is refused, `gx check`
cannot run, the merge stops, the push or PR creation fails, or the Person calls the task off. Waiting
for an answer is not a stop. When work goes on, the next `step` resumes the list.

## Grilling

Start with `gx agent progress step Grilling`.

Follow [gx-grilling](../gx-grilling/SKILL.md). Ask one round of at most 3 cards, each with a
recommended answer. Put low-risk questions under "Decided unless you object". Run a second round only
when an answer raises a new question. When nothing is open, give a 3-line summary of what will be
built.

A stop after the grilling makes no worktree, branch or link.

## Worktree

Start with `gx agent progress step Worktree`. Choose after the grilling and before the plan, without
asking.

- **Reuse** the row's `own_worktree` when that worktree is clean and has no commit ahead of trunk.
  If the chat has an earlier link, clear it with `gx agents link-worktree --clear`.
- **Otherwise make a new one**: `gx worktrees add <name> --project <p> --json`, where `<name>` is a
  short kebab-case slug of the task. Retry with `-2`, then `-3`, only when the refusal reason is
  `worktree-exists`. On any other refusal, stop and report. Then link the chat with
  `gx agents link-worktree <path>`.

A chat in trunk, a Design worktree, a Queue agent's folder or another chat's worktree gets a new
worktree. So does a chat whose own worktree is dirty or ahead of trunk.

## Plan

Only when the task has more than one step. A one-step task has no plan and no card: run
`gx agent progress skip Plan`.

Otherwise start with `gx agent progress step Plan`. Write `docs/plans/<task-slug>.md` in the task
worktree: one-line steps with checkboxes. Ask the Person a "Start the build with this plan?" yes/no
card whose body lists the plan steps as a numbered list, and start no subagent before the answer.
Plan stays the current step until the Person approves the plan.

The plan file is deleted in a last commit before the merge or PR, so trunk gets no plan file.

## Too big

Only after the grilling or after the plan: when the work is too big for one reviewable PR, stop and
offer a Design with the same idea.

- After the grilling, nothing was made.
- After the plan, delete the uncommitted plan file first, as a dirty worktree is refused. Remove the
  worktree and branch the Agent made in this run with
  `gx server cleanup-remove --project <p> --branch <branch>`, with the project from the Agent's own
  row, and clear the link with `gx agents link-worktree --clear`. Never pass `--force`: on a refusal,
  report the reason and leave the worktree and branch, with no raw git fallback. Remove nothing of a
  reused own worktree.

Never stop for size once the build has started.

## Build

Start with `gx agent progress step Build`. With a plan, run it again for each plan step, with a
detail such as `--detail "2 of 4: Add the settings page"`.

Follow [gx-subagent-build.md](../gx-subagent-build.md): one subagent for a one-step task, one per
plan step in order for a plan.

- A subagent starts only after the Agent reviewed and committed the previous step.
- Subagents never commit. The Agent reviews the diff and commits once per step. A review fix goes
  into the same commit, and the plan checkbox is ticked in that commit.
- Each subagent runs only the smallest checks for its step.

## Check

After the last step, run `gx agent progress step Check`, then `gx check --since <trunk>` in the task
worktree, never `--full`. A check fix stays on Check: run the `step` command again with a detail such
as `--detail "Fix 1 of 2"`.

- Exit 3 (no applicable checks): run `gx agent progress skip Check`, tell the Person and go on.
- Exit 2 (gx could not run): stop with a report. Nothing is merged or pushed.
- A failed check goes to a build subagent through step 3 of
  [gx-subagent-build.md](../gx-subagent-build.md), for at most 2 fix rounds. Then ask the
  Person.
- Sort a failing test with [gx-failing-tests.md](../gx-failing-tests.md) first, so a flaky test is
  not treated as a branch fault.
- Never weaken, skip or delete an assertion to get green. Ask the Person when a fix needs a design
  choice, a raised limit or a guard exemption.

## Delivery

Use the delivery choice read after the start check. Delete the plan file in a last commit first.

### Merge

Start with `gx agent progress step Merge`. The clean-up in [Removal](#removal) is part of this step.

Follow [gx-merge](../gx-merge/SKILL.md) in manual mode on the task branch (rebase,
`gx check --since <trunk>`, a second merge when needed). A stop inside gx-merge (a conflict it
cannot resolve, a design choice) is reported to the Person with the branch untouched. Merge nothing
by guess.

### PR

Start with `gx agent progress step "Open PR"`. Run `git push origin <branch>`, never a bare push.
Then run `gh pr create` with a title and body the Agent writes from the task summary and the diff.
Report the PR link, run `gx agent progress finish` and end the run.

The last message gives the PR as a markdown link, so it has a label: `[PR #<number> <title>](<url>)`.
It names the Cleanup page as the place that removes the worktree and branch after the merge, and
says local trunk must contain the merge first. The Cleanup page lists a merged worktree after 7
quiet days. No PR watcher: the Person starts review and CI fixes by hand in a normal chat.

## Removal

Right after a successful merge, run `gx agents link-worktree --clear` and then
`gx server cleanup-remove --project <p> --branch <branch>`, with the project from the Agent's own
row. A linked worktree of a live chat is refused.

- Never remove a worktree that is the chat's own. Tell the Person to remove it from the Cleanup page
  after the chat ends.
- Never pass `--force`. A dirty worktree is refused: report why and leave it.
- Never delete a remote branch.
- Leave a built but unmerged task (a PR run, a stopped merge) alone.

After the clean-up, run `gx agent progress finish`. A refused clean-up, or a worktree that is the
chat's own, is said in the chat and the list still finishes.
