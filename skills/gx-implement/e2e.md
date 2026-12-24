# Playwright flows

Read this before you add or change a Playwright flow, and when one fails.

## A flow fails

- **A Playwright flow fails outside your own steps: rerun the flow once, then file it and stop.**
  File it by loading [gx-follow-up](../gx-follow-up/SKILL.md), `unattended`. No `--repeat-each`
  loops and no baseline worktree. A flow file you touched is the exception: you own that failure, so
  fix, fork or block ([What to do](../gx-failing-tests.md#what-to-do)). See
  [gx-playwright-tests](../gx-playwright-tests/SKILL.md) and the `.ai/index.md` "Testing" section.
- **A Playwright flow fails: read its `error-context.md` first.** Do this before reproducing on a
  clean tree and before any `gx tickets ask`. See [gx-playwright-tests](../gx-playwright-tests/SKILL.md)
  and the `.ai/index.md` "Testing" section.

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
3. **Diff review.** [Check the diff against the ticket](SKILL.md#check-the-diff-against-the-ticket), and
   finish any cleanup or refactor you still want, so the product code is settled.
4. **Format and lint.** Run `gx check --kind format,lint,guards` and fix what it reports. Exit 3 (no
   applicable checks) is not a failure. In a changed-file run the format kind rewrites files. This
   run does not replace the final `gx check`.
5. **Repeat runs.** `--repeat-each 20`, on new or rewritten flows only
   ([repeat runs](../gx-test-guidelines/SKILL.md#repeat-runs)). Run other flow files, as neighbours,
   at this step or later.
6. **`gx check`.** Choose the command for the final run using the
   [first-run rule](SKILL.md#required-changed-file-check).
7. **Commit.**
