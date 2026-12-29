# Sorting a failing test

Use this for every failing test you did not expect. Sort it before you fix anything.

**More than 10 failing tests in one run?** Skip the steps below and use
[Many failures at once](#many-failures-at-once). With 10 or fewer, use these steps.

To repeat a test beyond the steps below (for example to check a fix), use the
[repeat runs](gx-test-guidelines/SKILL.md#repeat-runs) forms through `gx brief`.

To read one failure in full, run `gx brief failures <log> <test>`. It cannot parse a check run's
`guards.log`: pass the per-call brief log listed inside it.

**A Go test:** run `gx brief sort-failure TestName ./pkg` (add `--base <target>` when the target
is not the repo's trunk). The package is passed to `go test` as it is, relative to the run
directory (`-C` changes it); `./pkg` and a full import path both work. The test is a name such
as `TestX` or `TestX/sub`, with no package prefix. When zero tests ran it exits 1 and the line
says why: no package matched, it did not build, the test only skipped, or no test matched the
name. It prints the open follow-ups that name the test, does both steps below and prints one verdict:

- `flake` or `flake on base`: a **flake**.
- `slow`: no run failed, but the test took longer than the slow-test limit. It is too slow, not a
  flake: speed it up. The base is not run.
- `fails on base too`: a **pre-existing failure**, if the base log shows the same failure.
- `fails on branch only`: a **branch fault**.
- `not on base`: a **branch fault**, unless its log shows the base failed for another reason.
- Exit 1 (zero tests ran) or 2: there is no verdict. Fix that before you sort the test.

**Any other test:**

**Exception: a Playwright flow in an implement ticket** that the ticket does not own
([What to do](#what-to-do)): rerun it once, with no base run, and file it as for a flake below,
whether the rerun passes or fails. A passing rerun makes it a flake: put the logs of the failing run
and of the rerun in the follow-up. Skip the two steps.

1. Rerun **only that test** 3 times through `gx brief`. Any pass makes it a **flake**.
2. If it failed all 3 times, run it on the base: `gx brief <tool> --base <target> ...` (`vitest`
   and `playwright`). It first prints the open follow-ups that name the test, then runs at
   `git merge-base <target> HEAD` in a temporary worktree that it removes. Do not build one by hand.
   - It fails the same way there: a **pre-existing failure**.
   - It passes there: a **branch fault**.
   - `the test does not exist on the base`: a **branch fault**.
   - `new on the branch, not run on the base: <package>`: its tests did not run there. A test in
     that package never passes on the base: it is a **branch fault**.
   - Exit 2: the base run did not happen. Fix that before you sort the test.

## What to do

**Check first, in a ticket that changes files: does this ticket own the failure?** It does when it
**touches** it: the failing test or guard covers a file in this ticket's diff, or its failing count
is higher than before this ticket's change. Whatever the size, and also when it was already red on
the base, do the first of these that you can:

- Fix it in this ticket.
- It is too big: fork it into one or several child tickets
  ([gx-implement](gx-implement/SKILL.md#forking-when-the-ticket-outgrows-budget)). They then own
  it, so each failing test goes in a child's title or `## Problem` section.
- You can do neither: block with `gx tickets ask`, naming the failure.

This overrides every outcome below, the small-fix limit and
[Many failures at once](#many-failures-at-once). While this ticket owns a failure, never pass it
with `--check-failures` or `--known-failures`.

A red caused by an earlier ticket on this branch, in files this ticket did not touch and with no
count it raised, is not yours: file it as a follow-up, as for a flake below, and carry on. It stays
open until the verify ticket.

A follow-up for a failing test, filed from here or from
[Many failures at once](#many-failures-at-once), cites the date and time of the failing run in its
`## Evidence`.

For every failure this ticket does not own:

- **Flake or pre-existing failure:** file it with [gx-follow-up](gx-follow-up/SKILL.md), with the
  exact test or check name in the title. Expect a `duplicate-follow-up` refusal when an open one
  already has that title: it prints the existing address, so add "seen again" there instead. Then carry on with your ticket, and finish with
  `gx tickets set --check-failures` (one ticket per failing test).
- **Small fix:** a fix of 30 changed lines or fewer in at most 2 files may go inside your ticket.
  Record it under `## Spec deviations` in the ticket body, and file the follow-up as fixed.
- **Branch fault:** fix it, or report it as the branch's problem. Do not file it as a follow-up,
  except for an earlier ticket's red (above).

## Many failures at once

For a run with more than 10 failing tests. No per-test reruns. The ownership check in
[What to do](#what-to-do) comes first here too: owned failures leave the grouped follow-up.

1. Run the whole failing set once on the base: `gx brief <tool> --base <target> ...`. It searches
   the follow-ups first and runs at `git merge-base <target> HEAD`.
2. Tests that also fail on the base are **pre-existing failures**. File one grouped follow-up with
   [gx-follow-up](gx-follow-up/SKILL.md) that names the set.
   A test in a package the run names as `new on the branch` did not run on the base. It never
   counts as passing there: it is a **branch fault**, not load-only, and a handover does not list it
   as passing on base.
3. Tests that pass on the base: rerun that set once at low workers (for example `--workers=2`).
   - Now pass: **load-only** failures. Note them in one grouped follow-up.
   - Still fail: **branch faults**. Fix them or report them as the branch's problem.
4. Finish with `gx tickets set --known-failures` naming the grouped follow-up(s). Together they must
   name every failing test in their title or `## Problem` section.
