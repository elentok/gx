# Slice steps (steps 7 and 8)

Part of [gx-design](SKILL.md). SKILL.md's detection list sends you here; its rules (the
worktree rule, "Asking questions", "After every run") still apply.

## Step 7: create the tickets

First set
`--design-step create-tickets`, before any planning, so the page shows that tickets are being
planned. For a `draft` first Slice epic, finish only the publishing steps that are left, as
"Published but not opened" in [retry-and-resume.md](../gx-to-tickets/retry-and-resume.md) says,
then continue to step 8. Otherwise follow [gx-to-tickets](../gx-to-tickets/SKILL.md) inline on the amended
spec (no separate explore or draft subagent: the main agent writes the plan and the writers
explore; `gx-to-tickets` names the draft command). After the draft and before any ticket body or
writer, run the [Final review](final-review.md). The publish address is `<epic>-impl`,
whatever the Slices are named. Never publish into the map epic: its tickets are
hand-resolved decisions, and implementation tickets belong to ralph-loop. Then read the Slices
again (item 1 of "Detecting the next step" in SKILL.md) and continue to step 8 in the same run.

## Step 8: create the first Slice branch

Put the design branch into a new `<first-branch>`, so that implementation agents see the design
docs in their worktrees. The server adopts a branch that already exists, so creating it here is safe.
Create only this branch: gx creates a later Slice's branch from trunk when its first ticket starts.

- Commit pending edits in `<worktree>` on `<epic>-design` first.
- **Split Design:** the base is trunk (the repo's default branch), and never ask which branch to
  start from. When the first Slice needs another epic that is not merged yet (it sets `base:` or
  is blocked by that epic), ask the Person to merge that epic first, as a
  [question card](SKILL.md#asking-questions). Create the branch from trunk after the merge.
- **One-Slice Design:** start from trunk, or from the base the person names. If the first Slice
  epic sets `base:` or is blocked by another epic, stop and ask which branch to start from.
- Create it in a temporary worktree: `git -C <worktree> worktree add -b <first-branch> <tmp-dir> <base>`.
- With trunk as base, merge `<epic>-design` there: `git -C <tmp-dir> merge <epic>-design`.
- With another base, rebase a detached copy of the design tip and merge that copy. Never rewrite
  `<epic>-design`, and never detach the design worktree. Run the rebase in the temporary worktree:
  `git -C <tmp-dir> rebase --onto <base> <trunk> <design-tip-sha>` (this detaches `<tmp-dir>` only),
  then `git -C <tmp-dir> merge <the rebased sha>`.
- On a conflict, follow [gx-resolving-merge-conflicts](../gx-resolving-merge-conflicts/SKILL.md).
- Then `git -C <worktree> worktree remove <tmp-dir>` and set `--design-step branch`.
- Step 8 removes neither the design worktree nor the `<epic>-design` branch: the server does,
  once it sees the Design is past Branch.
