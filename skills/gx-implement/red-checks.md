# Red guards and red tests

Read this when `gx check` fails, or before the first run when you already know a guard or test is red.

## Which command to start with

- Start with `gx check --tests-on-red-guards` when evidence already identifies at least one red
  guard and shows why every known guard failure falls outside the ticket's changes. For example,
  an available epic-base check record shows the same violation and the ticket's edits leave the
  affected inputs untouched. A guard name or matching check-time HEAD alone is insufficient.
- Start with plain `gx check` when there is no known guard failure, or when any known failure is
  ticket-owned or of unknown ownership. This includes mixed failures. Use the evidence already in
  hand and go straight to the check without ownership lookups or a base rebuild.

When the `test` kind is skipped with `guards failed` or `lint failed`, the finish gate refuses the
run. Fix ticket-owned guard and lint failures and rerun. If evidence becomes available that shows
every remaining failure is outside the ticket's changes, rerun with
`gx check --tests-on-red-guards`.

## Failures that are not yours

When the failures were already red before you started (a sibling ticket pushed a size guard over its
limit, a test family red on the base), do not rebuild a baseline worktree to prove it and do not
file one follow-up per test. File one follow-up for the family (or find the open one, which the
refusal message names; file through [gx-follow-up](../gx-follow-up/SKILL.md), `unattended`, here
and for `--check-failures`) and finish with `--iteration-status finished --known-failures <addr>`;
`--check-failures` is for one follow-up per failing test of your own run. Both flags check that the
follow-ups name every failing test (full name or the subtest's parent) in their title or `## Problem`
section; a placeholder or unrelated address is refused. Both flags need a recorded failed run of the
current tree: they cannot replace running `gx check`.

The paragraphs above do not cover a failure in a file the ticket touched or a count it
raised: fix, fork or block, as [the failing-tests rule](../gx-failing-tests.md) says.

When you find a red test or guard that is not yours, load
[gx-follow-up](../gx-follow-up/SKILL.md), `unattended`: search the follow-ups
(`gx tickets follow-up search`), file one if none exists, and write its address
(`project:epic/ID`) on the "known red" line in `## Spec deviations`. `--iteration-status finished`
is refused for a "known red" line that cites no follow-up.
