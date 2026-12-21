---
name: gx-verify
description:
  Verify changed files after completing a task or before commit using cheap targeted checks. Use for
  staged, commit-all, or working-changes verification when handing work back or when another skill
  needs changed-file checks.
---

Run cheap, targeted verification for changed files. `gx check` does the work.
Follow the [Shell rules](../gx-shell-rules.md).

Change files with a file edit (Edit) or file write (Write) only, never `sed -i`, `cat >`, `cat >>` or a heredoc. Write the file first, then use it (for section text, write a file and pipe it with `gx tickets section ... -`). Run one command per call, because a blocked call runs nothing.

## Workflow

1. Select the mode. The caller names it:
   - `staged`: verify only what is staged for the commit. Run `gx check --staged`.
   - `commit-all`: verify every changed and new file, because the caller will commit all of them.
     Run `gx check`.
   - `working-changes`: verify every changed and new file after completing a task, without staging.
     Run `gx check`.
2. Run it in the foreground, unpiped, with a shell call time limit of 600000 ms (Bash `timeout: 600000`): the default 120s moves it to the
   background, and `./server` tests alone take about 4 minutes. Do not run the package separately
   first. Report the exit code:
   - `0`: pass
   - `1`: fail
   - `2`: could not run
   - `3`: no applicable checks

   For a failing test, follow [gx-failing-tests](../gx-failing-tests.md).

   If the call still moves to the background, follow
   [A check that outlasts the shell limit](../gx-local-tracker.md#a-check-that-outlasts-the-shell-limit).

## One e2e flow

Run it with `gx brief -C <web dir> playwright <file> <flow numbers>` (`--all` runs the whole suite).
Do not run the `pnpm` e2e script (`pnpm e2e`, `pnpm run e2e`): pnpm can drop the filter, and then
every flow runs. `gx agent guard-bash` refuses it.

## Boundaries

- Do not run whole-repo build, lint, format, or test commands unless the user explicitly asks.
- Do not perform secret scanning or semantic review; those belong to the caller.
