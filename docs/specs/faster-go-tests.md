# Faster Go tests

## Problem Statement

The Go test steps of a full run (`gx check --full`, which runs the full test script) are too slow. A passing run on 2026-12-14 took 1,139 s for the `go` step and 1,134 s for the `server` step. The Design's starting figure for the Go steps of that day is about 31 min. Nothing stops the suite from growing slower again: the only timing gates are a 20 s limit per test and a 10 min limit for the suite, and the test skills give no rule on which tests to write or to delete.

The time sits in a few places. About 12,965 tests add up to about 9,400 s. Tests of 1 s or more hold 83% of that time, and the fixture flow packages hold the most. Most of a slow fixture test goes to fixture start, seeding and process spawns. Many tests also repeat what another test covers or assert only what a scenario seeded.

## Solution

The aim is that the `go` and `server` steps of a full run finish within 900 s each, and stay there. No ticket measures this aim: the Person chose to see the difference as the work goes, because the machine is rarely at low load. The work is:

- The Agent deletes or merges duplicate and low-value Go tests, package by package, and speeds up the slow fixture tests that stay.
- The `gx check` full run fails when a package's summed test time passes its budget, and a count guard stops new test process spawns from growing.
- The three test skills get size and usefulness rules and a delete verdict, so new tests stay small and a review can ask for a cut.
- A last budgets ticket writes the per-package budgets from the kept test logs of at least 3 full runs at low load after the cleanup, speed-up and sweep tickets. Until it runs, the budget gate does nothing. The machine is rarely quiet, so the gate will mostly warn.

The CPU budget of a test run does not change. Vitest and Playwright tests are not touched.

## User Stories

Cleanup pass

1. As a gx developer, I want duplicate Go tests deleted or merged into the kept test, so that the suite stops paying twice for one behavior.
2. As a gx developer, I want tests that only assert what a fixture scenario seeded deleted when a flow reading the same scenario would fail on a broken seed, so that seeding is checked once, where it matters.
3. As a gx developer, I want change-detector tests, display-text comparisons and tests of a wrapper or third-party library cut when a named test covers them, so that the suite holds only tests that can fail for a real bug.
4. As a gx developer, I want no regression test for a real incident, no security check and no only-test of a public contract ever cut, so that the cleanup never lowers real safety.
5. As a gx developer, I want each cut test listed in its commit message with its covering test and the seconds saved, so that a reviewer can check each cut without a report file.
6. As a gx developer, I want every cut backed by a verifier that read the slow test and its claimed cover, so that a name match alone never deletes a test.
7. As a gx developer, I want every covering test to still exist when its ticket ends, so that a cut is never based on a test that is gone.
8. As a gx developer, I want each package with 100 s or more of tests of 1 s or more, in the committed median ranking table of the `test-time-ranking` research ticket, cleaned in one ticket each in order of summed seconds, so that the biggest gains come first.
9. As a gx developer, I want the other packages cleaned in groups by parent directory, so that small packages do not each need a ticket.
10. As a gx developer, I want a final sweep that removes only scenarios and helpers with no caller anywhere in the module, so that dead fixture code does not stay behind and the hand-run `spendspeed` command keeps what it uses.
11. As a gx developer, I want nothing moved behind `-short`, so that the full suite really gets faster.
12. As a gx developer, I want the ranking taken by a map research ticket (`test-time-ranking`) as the median per-test time from the kept test logs of the `go` and `server` runs, before they expire, with the 30 tests already cut in an earlier commit left out, committed as a table with per-test times and per-package sums, so that the cleanup tickets and their checks all read one fixed input.

Speed-ups

13. As a gx developer, I want the limit-burn seed shapes tested at the seed layer, so that one fixture test no longer starts five fixtures.
14. As a gx developer, I want read-only fixtures shared per scenario and shape in the limits, login and design flow packages, so that repeated fixture starts disappear.
15. As a gx developer, I want a shared fixture handed out as a view with named read methods only (no stop, no generic `gx` call, no raw client), so that a test cannot break its neighbours.
16. As a gx developer, I want fixture poll loops to use an in-process client instead of a spawned `gx`, so that each poll costs no process.
17. As a gx developer, I want every seeding path to create sessions in list order and settle all of them in one wave, with a session going into a later wave only when its seed names another session (a fork), so that seeding takes the time of its slowest session per wave, not the sum, and nobody has to judge each scenario.
18. As a gx developer, I want the fixture ready check to dial the server socket, so that it stops spawning a status command every 200 ms.
19. As a gx developer, I want the ask flow tests to reuse the shared fixture binary directory or build in the package setup, so that no test builds `gx` itself.

Gates

20. As a gx developer, I want a full `gx check` to fail when a package's summed leaf-test seconds pass its budget, so that the suite cannot grow slow again unseen.
21. As a gx developer, I want one default budget plus a committed file of per-package overrides, so that most packages need no entry.
22. As a gx developer, I want the budget gate to warn instead of fail when the machine load is high, so that a loaded day does not block work.
23. As a gx developer, I want every rise of the budgets file after its first write (a higher number, a higher default or a new override) to need a `## Test budgets` line in a spec added on the branch that names the new number and a reason, so that nobody raises a budget quietly.
24. As a gx developer, I want the gate to fail a full run at low load when an override is stale (its package sum plus 25% is at or below the default) and to name the override to delete, so that the overrides file stays honest and a fresh override never reads as stale.
25. As a gx developer, I want a count guard on test process spawns per test file (direct command calls and the known spawn helpers) that may only shrink, so that new tests do not add process cost.
26. As a gx developer, I want the count guard to run in changed and full checks and in CI, so that it fails near the change that caused it.

Skill rules

27. As an agent writing tests, I want the test guidelines to say which tests not to write, so that I do not add change-detector tests or tests that only verify a mock call.
28. As an agent writing tests, I want the rules "one test per behavior", "state over interactions", "real fast objects over mocks", "test through the public API" and "the smallest test that can fail for the bug", so that new tests stay small.
29. As an agent writing tests, I want three size tiers with no gap (small under 0.1 s, medium under 1 s, large 1 s or more with 5 s as the aim and 20 s as the hard limit), so that I know what a test may cost.
30. As an agent writing tests, I want a one-line `// Large:` comment required on a test of 1 s or more, and added by each cleanup ticket to every slow test it keeps, so that every slow test in the tree names the bug a smaller test cannot see.
31. As an agent writing tests, I want the Go test skill to state the process spawn budget, shared read-only fixtures, seed-layer tests and how the budget gate works, so that I build cheap tests from the start.
32. As an agent writing tests, I want the skills to say that tests never retry themselves and that a flake warning from the check re-run is a bug to fix, so that I do not hide a flake.
33. As a reviewer, I want `gx-test-review` to carry a check per new rule, so that a review catches a slow or useless test.
34. As a reviewer, I want a delete verdict for change-detector, duplicate, seed-only and unused-scenario tests, so that a review can ask for a cut.
35. As a reviewer, I want the delete verdict never to apply to an incident regression, a security check or the only test of a public contract, so that a review does not push out real safety.
36. As a reviewer, I want a diff that raises the budget file with no `## Test budgets` line in a spec on the branch naming the number to be flagged, so that a quiet raise is caught twice.

Budgets ticket, spendspeed and the aim

37. As a gx developer, I want a budgets ticket, blocked by every cleanup, speed-up and sweep ticket, to write the budgets file from the median package sums of at least 3 kept full-run test logs at low load (load at start and end at or below 1.5 per core) that hold all those merges, plus 25%, and to end with no file and a follow-up when fewer such runs exist, so that the gate matches the real suite and the budgets come from the same load line the gate uses.
38. As a gx developer, I want the budget gate to ship with no default and no overrides and to do nothing until the budgets file exists, so that no full run before the budgets ticket fails on numbers nobody set.
39. As a gx developer, I want the guard to treat a budgets file that is missing at the merge-base as a first write that passes, so that the first commit of the file is not read as a rise.
40. As a gx developer, I want the default budget set 25% above the largest package sum outside the override list, and an override written only for a package whose sum plus 25% is above that default, so that the file is small and derived by one rule.
41. As a gx developer, I want the `spendspeed` smoke test deleted while its hand-run command and unit tests stay, so that the loaded run no longer pays for it and no new step is needed.
42. As a gx developer, I want the CPU budget of a test run unchanged, so that the cuts do not bring back the load that stalled verify tickets.

## Implementation Decisions

### Scope and fixed rules

- Go tests only. Vitest and Playwright stay as they are.
- The CPU budget (`GX_TEST_CPUS` and the 2/5 cap in the Go test process count) stays. On the 12-core Mac each Go step runs with `GOMAXPROCS=2`.
- Cuts delete or merge tests. A test never moves behind `-short`.
- Never cut a regression test for a real incident, a security check or the only test of a public contract.
- Flaky tests are not a target. The `gx check` re-run of a failing test, alone and once, stays.
- Ranking input is the median per-test time from the kept `gx brief` go-test logs of recent passing full runs (the `go` and `server` steps), not a new benchmark run. A map research ticket, `test-time-ranking`, computes it now, before the logs expire (about 2026-12-28 for the Dec 14 logs), and commits the table on a research branch: per-test medians of tests of 1 s or more, per-package sums, and the packages at 100 s or more. Reading logs is not a heavy run. Tests removed by the earlier commit that cut 30 tests are dropped from the ranking. The cleanup split, the cleanup checks and the `// Large:` check all read that one table.
- The two real failures from the baseline run (a login flow log check and a ticket flow) are bugs and go to follow-ups, not into this work.

### Aim

- The aim is the longer of the `go` and `server` steps at 900 s or less in a full run. No ticket measures or checks it. The Person chose not to run a final measure: "skip all of the runtime tests, we'll see the difference as we go, the machine is rarely on low load". There is no final-measure run, no load rule for one and no fallback ticket.
- The rise on Dec 13 was machine load on the same tests, not a changed shared piece. About 115 s of the rise is real growth from new tests. So the cleanup targets the fixture tree tests (fixture starts and seeding) and the newer limits and env flow tests, not one helper.
- The `spendspeed` smoke test is deleted (the test that prints a median for each measure). Its hand-run command and its unit tests stay. No new step or build tag is added.
- No reorder or rebalance of the test script steps. The most it saves is about 4.5%, inside the noise.

### Cleanup pass

- Entry: every top-level test of 1 s or more in the committed ranking table, in all packages. In the 2026-12-14 capped baseline tests of 1 s or more held 2,253 tests and 83% of the summed time. Tests under 1 s stay untouched.
- Split: one ticket for each package with 100 s or more of tests of 1 s or more in that table, in order of summed seconds. The fixture tree is expected to come first: the design flows, web flows, limits flows, the fixture root package and the login flows. The other packages are grouped by parent directory in order of summed seconds. A group over about 600 s is split by sub-directory. The package list comes from the ranking table, not from the capped baseline run. The tickets are written after that research ticket is resolved.
- Each cleanup ticket adds the `// Large:` comment to every test of 1 s or more it keeps in its package.
- Pipeline per ticket: the cheapest model tier proposes, a worker-tier verifier reads the slow test and its claimed cover, and the Agent running the ticket makes the final call. In the first pass the verifier overturned about 60% of the cheap proposals, so a name match alone never deletes.
- A package ticket deletes only tests in its own package. The covering test may sit in another package but must still exist when the ticket ends.
- Duplicates are merged into the kept test (the extra assertion moves over), then deleted.
- Low value beyond duplicates: change-detector tests, display-text comparisons, tests of a wrapper or third-party library, each with a named covering test.
- Seed-only tests: a test that only asserts what a scenario seeded is deleted when a Go or Playwright flow reading the same scenario would fail on a broken seed. The Agent records the covering flow. With no such flow the test stays.
- Evidence: the commit message of each package ticket lists every deleted or merged test with its covering test and the seconds saved. No report file lands in the repo.
- Order with speed-ups: for each package, its cleanup ticket runs before its speed-up ticket. The speed-up ticket is blocked by it.
- Final sweep: one ticket, blocked by every package and group ticket, removes only scenarios and helpers with no caller anywhere in the module, tests or not (two are already unused). The `speed-small` seed shape and the spendspeed start and measure helpers stay, because the hand-run command still uses them. That command's start path then has no test, and this is accepted.

### Speed-ups

Each speed-up ticket runs after its package's cleanup ticket.

- **Seed shapes at the seed layer.** The limit-burn shape test asserts on the seed shapes directly. One fixture test stays to prove the server loads a seeded shape. Saves about 36 s alone and 60 to 70 s in a capped run.
- **Shared read-only fixtures.** Shared per scenario and shape in the limits flows, login flows and design flows. The web flows share only where the tests are clearly read-only. The Agent checks that each test body is read-only first. The helper hands out a view with named read methods only (status, ticket show, card list and so on). The view has no stop, no generic `gx` call and no raw client, so its type cannot change tickets, sessions or the queue. A test that needs anything else takes its own server. Estimated saving 8 to 12 starts, about 120 to 250 s in a capped run.
- **In-process polling.** The fixture's running handle gets a client over the fixture socket. About 20 poll sites (ticket status, waiting for a card, waiting for a status, the card delivery test) move to it.
- **Parallel session settle.** Creation stays serial in list order. By default all sessions settle in one wave, in parallel. A session goes into a later wave only when its seed names another session (for example a fork of a parent), and the seeder works the waves out from the seed. The existing "settle together" option is removed, because all seeding paths now work this way. No scenario keeps a serial path, and no per-scenario judgment is left to the implementer.
- **Socket-dial ready check.** The ready check dials the socket instead of spawning a status command.
- **Ask flows binary.** The ask flow tests reuse the shared fixture binary directory or build once in the package setup.
- **Not done, on purpose.** The fixed negative sleeps (8 s in the web delivery scenarios, 4 s three times in the PR flow) stay as they are. No product signal for "delivery over" or "stamp poll done" exists, and a new product field for about 20 s costs more than it saves. No shorter grace or settle timer is added either. This narrows the earlier speed-up decision, which had planned a settled signal.
- Also not done: no phase timing in the fixture package, no `limit-burn` variant without a queued ticket, no synctest for fixture flows (the server is a child process).

### Slow suite gate

- A new budget check sits in the test kind of `gx check`, beside the existing suite limit, and runs on full runs only. A changed run sees a few packages and is not covered.
- It sums each package's leaf-test seconds from the data `gx check` already keeps per run. No new field and no package wall time.
- One default budget for every package, plus a committed file of per-package overrides. The names of the file and the config keys are the implementer's choice.
- Before the budgets ticket the gate ships with no default and no overrides, and it does nothing until the budgets file exists. So no full run in the cleanup Slices fails on numbers nobody set.
- The budgets ticket is blocked by every cleanup, speed-up and sweep ticket, so it is the last ticket. It reads the index of kept `gx brief` runs: full-run go-test steps whose load at start and at end are at or below 1.5 per core (the same line the gate uses) and whose branch holds all those merges. It needs at least 3 such runs. With fewer, it writes no file, the gate stays a no-op, and it files a follow-up. It may not start a full run itself. Its commit message lists each run used and each package's median sum, so the default and overrides can be recomputed from the message. The default is 25% above the largest package sum outside the override list, rounded up to a clean number. An override is written only for a package whose sum plus 25% is above that default.
- Because the machine is rarely quiet, the gate will mostly warn, not fail. That is accepted.
- Load: the gate fails only when the load per core was at or below 1.5. Above that it prints a warning with the load and exits 0. The tradeoff: a slow change can pass on a loaded day, and the next full run at low load catches it.
- Stale override: the stale rule equals the write rule. At low load the gate fails a full run when an override's package sum plus 25% is at or below the default, and names the override to delete.
- Raising a budget: after its first write, the budgets file may rise (a higher number, a higher default, or a new override key) only when a spec added on the branch has a `## Test budgets` section with one `<package>: <seconds>, <reason>` line for each raised or new override and a `default: <seconds>, <reason>` line for a raised default. A static guard checks the budgets file against the merge-base and reads the line from the commit that added the spec, like the Playwright flow budget guard. A budgets file missing at the merge-base is a first write and passes. Lowering is free. The test review skill reads the same section.
- The 20 s per-test limit stays as the per-test gate. A lower per-test limit with a shrinking allowlist is not chosen: it would reverse the earlier slow-tests spec, which rules out an exemption list.
- The budget gate does not run in CI, which runs `make test` and not `gx check`.

### Process spawn count guard

- A guard cloned from the sleep guard: an exact count of process-spawn calls per test file, found from the syntax tree, that may only shrink. It counts `exec.Command`, `exec.CommandContext` and the known spawn helpers: the running fixture's `gx` call and the test utility git and `gx` runners. It is seeded with today's counts.
- It runs in the changed and full guard sets and in CI as a package under the full test pattern.

### Skill rules

Size and usefulness rules only. Each rule lives once, and the other skills link to it. The pinned rule text is checked by the existing skill text test, which the implementation extends.

- **Test guidelines (language-free):**
  - What not to test: change-detector tests, tests that only verify a mock call, and a helper with one caller that its caller's tests already reach.
  - One test per behavior, not per method. State over interactions. Real fast objects over mocks. Test through the public API. The smallest test that can fail for the bug.
  - Size tiers (a gx choice, not a cited rule): small is under 0.1 s with no process spawn and no fixture; medium is under 1 s; large is anything of 1 s or more, with 5 s as the aim and 20 s as the hard limit (over 20 s stays a gate failure). No size has no tier.
  - A test of 1 s or more carries a one-line comment above it, `// Large: <the bug a smaller test cannot see>`. No static guard checks the comment, because the per-package budget gate is the hard stop.
  - Flake position: tests never retry themselves (no retry loops, no skip on failure). The `gx check` re-run stays, because it prints a flake warning and does not hide it. A flake warning is a bug to fix, not a pass.
- **Go test skill (cost rules):** the process spawn budget and its guard, shared read-only fixtures, seed-layer tests, and what the per-package budget gate measures and how a budget may rise.
- **Test review skill:** one check per rule above, and a **delete verdict**. It flags a new test of 1 s or more with no `// Large:` comment, or whose reason an existing test already covers. It flags a diff that raises the budgets file with no `## Test budgets` line in a spec on the branch naming the number.
- **Delete verdict causes:** change-detector, duplicate of a named test, seed-only test, test of an unused scenario. It never applies to an incident regression, a security check or the only test of a public contract.
- **Left out:** the `-short` rule (the map forbids moving tests behind it), and the quarantine policy, flake budget and reproduction ladder (flaky tests are out of scope). Go style rules (failure message form, `t.Fatal` goroutine rule, no error-string compares, straight-line test code) are filed as follow-up `gx:follow-ups/1751`.

### No final measure, no fallback

- No ticket runs a final measure, and no fallback ticket exists (no second cleanup round, no fast-tests pass, no "accept the result" question and no pause). The Person decided that the runtime tests are skipped.
- The CPU budget stays fixed.
- The budgets ticket (see the slow suite gate) is the last ticket.

## Testing Decisions

- A good test checks external behavior: what the gate prints and returns, what the guard reports, what the skill text says. It does not check how the code is written.
- Seams, one per area, each the highest existing one:
  - The budget gate: the `gx check` runner test seam, which feeds a run's recorded test durations and load and checks the result and the warning. Reason: the gate is a runner decision and this seam already tests the suite and slow limits.
  - The budget file rise rule and the spawn count guard: the package-level guard tests, run as ordinary Go tests. Reason: the sleep guard and the Playwright budget guard already work this way, and CI runs them.
  - The skill rules: the existing skill text test. Reason: it already pins rule headings and wiring of these three skills.
  - Speed-ups: the existing flow tests of each package, which must stay green. A speed-up adds a test only for a new helper's contract (the read-only view offers named read methods only; the socket-dial ready check; the in-process client; the seed waves).
  - Cleanup: no new test. The evidence is the commit message and that each covering test passes.
- Prior art: the sleep guard, the environment guard, the Playwright budget guard that compares against the merge-base, the runner's suite-limit tests, the skill text test.
- Tests that run under `gx brief go-test` run capped, one package at a time. Nothing runs the full suite.

## New e2e flows

New e2e flows: 0

The Design is Go tests only.

## Verification

No Verification entry times a run against a baseline. No check below runs a full suite or a full `gx check`, so none needs a load window: each is one package run through `gx brief go-test` (capped, one package at a time) or a read of the tree. Each entry is checked by its own behavior. All of them run on the epic branch after the tickets merge.

Cleanup pass (stories 1 to 3, 5)

- Flow-catalog flows: none (no web behavior changes).
- CLI checks: `gx brief go-test` on one cleaned package passes with exit code 0. `git log` over the cleanup commits on the epic branch shows, in each message, every deleted or merged test with its covering test and the seconds saved.
- New flows or scenarios: none.

Story 4 (no incident, security or only-contract test cut)

- Flow-catalog flows: none.
- CLI checks: for every cleanup commit message on the epic branch, each listed cut test is not a regression test of a real incident, a security check or the only test of a public contract. Check by reading the deleted test's doc comment in `git show` of the commit and the covering test named in the message. Expected: none of the cut tests names an incident, security or contract reason, and each has a named covering test.
- New flows or scenarios: none.

Story 6 (the verifier read every cut)

- Flow-catalog flows: none.
- CLI checks: every cleanup commit message on the epic branch lists, for each cut test, a covering test written as `file:TestName`. Expected: no listed cut without one. A name-matched cut with no read cover is a finding.
- New flows or scenarios: none.

Story 7 (every covering test still exists)

- Flow-catalog flows: none.
- CLI checks: for every cleanup commit message on the epic branch (all of them, not a sample), `rg -n "func <TestName>" <file>` finds each named covering test in the tree at the end of the epic. Expected: every covering test is found.
- New flows or scenarios: none.

Stories 8 and 9 (one ticket per big package, tail grouped by parent directory)

- Flow-catalog flows: none.
- CLI checks: `gx tickets show` of the cleanup Slice epic lists one cleanup ticket for each package with 100 s or more of tests of 1 s or more in the committed ranking table of the `test-time-ranking` research ticket (read the table from its research branch), and the other packages grouped under parent directory names. Expected: every package in the table at 100 s or more has its own ticket, and no group is above about 600 s.
- New flows or scenarios: none.

Story 10 (final sweep)

- Flow-catalog flows: none.
- CLI checks: the final sweep ticket is done, and `rg -n "cache-gate-custom|vim-launch"` over the fixture test utilities finds no scenario definition. Expected: empty output. Also `rg -n "speed-small"` over the Go files still finds the shape and the hand-run spendspeed command still builds (`go build` of the spendspeed command exits 0), because the sweep removes only code with no caller in the module.
- New flows or scenarios: none.

Story 11 (no `-short`)

- Flow-catalog flows: none.
- CLI checks: `rg -c "testing.Short" --glob '*_test.go' .` on the epic branch prints a count not higher than the same command at the merge-base.
- New flows or scenarios: none.

Story 12 (ranking input)

- Flow-catalog flows: none.
- CLI checks: the `test-time-ranking` research ticket is resolved and its table is on its research branch (`git show <branch>:<path>` prints it). The table names the runs it used, its commit date is before 2026-12-28, the 30 tests cut in the earlier commit are absent from its test list, and it holds per-package sums and the packages at 100 s or more. Expected: all four hold.
- New flows or scenarios: none.

Speed-ups: seed shapes, shared fixtures and polling (stories 13, 14, 16)

- Flow-catalog flows: none.
- CLI checks: `gx brief go-test` on the limits flows package passes with exit code 0, and the seed-shape test asserts on the seed layer directly (read it: it starts at most one fixture). The login flows and design flows packages pass the same way. `rg -n "r.Gx\(|TicketStatus|waitCard|WaitStatus"` over the moved poll sites shows they call the in-process client, not a spawned `gx`.
- New flows or scenarios: none.

Story 15 (the shared view)

- Flow-catalog flows: none.
- CLI checks: `go doc` on the shared fixture view type lists only named read methods, with no stop, `Gx` or client method. Read its fields: it embeds no running handle and no client. Expected: no such method or embedded field.
- New flows or scenarios: none.

Story 17 (seed waves)

- Flow-catalog flows: none.
- New flows or scenarios: the wave test above.
- CLI checks: `gx brief go-test` on the fixture root package passes with exit code 0, and `rg -n "SettleSessionsTogether"` over the Go files prints nothing (the option is removed). `rg -n "settle"` over the fixture session seeding file shows creation in list order and one settle step per wave, with no per-session serial settle. A test in the fixture root package covers: sessions with no named parent settle in one wave; a session that names another session settles in a later wave.
- New flows or scenarios: none.

Story 18 (ready check dials)

- Flow-catalog flows: none.
- CLI checks: `rg -n "\"server\", \"status\""` over the fixture start file prints nothing. `gx brief go-test` on the fixture root package passes with exit code 0.
- New flows or scenarios: none.

Story 19 (no gx build in an ask flow test)

- Flow-catalog flows: none.
- CLI checks: `rg -n "go build|\"build\""` over the ask flow test files prints nothing outside the package setup file. `gx brief go-test` on the ask flows package passes with exit code 0.
- New flows or scenarios: none.

Gate: fail path and no-op path (stories 20, 21, 38)

- Flow-catalog flows: none.
- CLI checks: `gx brief go-test` on the `check` package with a `-run` pattern for the budget gate tests. Expected exit code 0, and the tests cover: with a test budgets file whose override is below a package's recorded sum, at low load, a full run fails and names the package; with no budgets file the gate does nothing and the run passes. The implementer names the tests. This is a single-package run, not a full `gx check`.
- New flows or scenarios: the gate tests above (they are the implementation tickets' tests).

Gate: warn path (story 22)

- Flow-catalog flows: none.
- CLI checks: the same `check` package run covers: with the same over-budget override and the load forced above 1.5 per core, the gate prints a warning with the load and the run passes (exit code 0).
- New flows or scenarios: the gate warn test.

Gate: budget-raise guard (stories 23, 39)

- Flow-catalog flows: none.
- CLI checks: `gx brief go-test` on the budgets guard package passes with exit code 0, and the guard tests cover: a branch that raises an override with no `## Test budgets` line in a spec on the branch fails; the same branch with a `<package>: <seconds>, <reason>` line passes; a new override key above the default with no line fails; a budgets file missing at the merge-base passes as a first write; lowering a number passes. The line is read from the commit that added the spec on the branch.
- New flows or scenarios: the guard tests above.

Story 36 (review skill flags a quiet raise)

- Flow-catalog flows: none.
- CLI checks: read the test review skill: it holds the check that flags a diff raising the budgets file with no `## Test budgets` line in a spec added on the branch. `gx brief go-test` on the skill text package passes with exit code 0, and the skill text test for the test review skill pins that rule text. Expected: both hold.
- New flows or scenarios: none.

Gate: stale override (story 24)

- Flow-catalog flows: none.
- CLI checks: the `check` package run covers: at low load, an override whose package sum plus 25% is at or below the default makes a full run fail and the failure names the override to delete; an override whose sum plus 25% is above the default does not fail.
- New flows or scenarios: the stale override test.

Spawn guard (stories 25, 26)

- Flow-catalog flows: none.
- CLI checks: `gx brief go-test` on the spawn guard package passes with exit code 0, and the guard tests cover: a test file whose count rises fails; a count that drops passes; `exec.CommandContext` and the fixture's `gx` call are counted. The guard's name (the implementer picks it) is found with `rg` in both the changed and the full guard lists of the repo check config, and the CI test command runs all packages, so it runs the guard package.
- New flows or scenarios: the guard tests above.

Skill rules (stories 27 to 29, 31)

- Flow-catalog flows: none.
- CLI checks: `gx brief go-test` on the skill text package passes with exit code 0. Read the test guidelines and Go test skills: the not-to-test list, the five public-behavior rules, the three size tiers with no gap (large is 1 s or more, aim 5 s, hard limit 20 s), the process spawn budget, shared read-only fixtures, seed-layer tests and the budget gate rule each appear once, and the other skills link to them.
- New flows or scenarios: none.

Story 30 (`// Large:` comment)

- Flow-catalog flows: none.
- CLI checks: for each cleaned package, take its tests of 1 s or more from the committed ranking table, minus the cut ones. For that package, `rg -B1 "^func (TestA|TestB|...)\("` (the names from the table) shows a `// Large:` line directly above each one. Expected: no kept slow test without the comment. The test guidelines skill states the comment rule.
- New flows or scenarios: none.

Stories 32 to 35 (flake position, review checks, delete verdict)

- Flow-catalog flows: none.
- CLI checks: `gx brief go-test` on the skill text package passes with exit code 0. Read the test guidelines skill for the "tests never retry themselves" rule and the flake warning rule (story 32). Read the test review skill: it has one check per new rule (story 33), a delete verdict with four causes (story 34) and the three exclusions (story 35).
- New flows or scenarios: none.

Budgets ticket and spendspeed (stories 37, 40, 41, 42, including the gate's mostly-warn behavior)

- Flow-catalog flows: none.
- CLI checks: story 37: the budgets ticket is blocked by every cleanup, speed-up and sweep ticket (`gx tickets show` of it lists them). Its commit message lists each run used (at least 3, each with load at start and end at or below 1.5 per core, from the index) and each package's median sum. With fewer than 3 such runs, no budgets file exists on the branch and a follow-up is filed, which is also a pass. `gx brief go-test` on the `check` package passes with exit code 0 with the file in place. Story 40: from the sums in the commit message, the default in the file equals 25% above the largest non-override package sum (rounded up to a clean number), and each override's sum plus 25% is above the default. Story 41: `rg -n "func TestSmallSeed_PrintsAMedianForEachMeasure" --glob '*.go' .` prints nothing, and `gx brief go-test` on the spendspeed package passes with exit code 0. Story 42: `git diff` against the merge-base of the CPU budget code (the 2/5 cap and `GX_TEST_CPUS` handling) is empty.
- New flows or scenarios: none.

## Out of Scope

- Vitest and Playwright tests.
- Raising the CPU budget of a test run: it brings back the load that stalled verify tickets.
- A `-short` fast loop: it does not make the full suite faster.
- Fixing flaky tests as such: `gx check` re-runs failures alone.
- The two real failures from the baseline run: bugs, not suite size. They go to follow-ups.
- Go test style rules (follow-up `gx:follow-ups/1751`).
- A lower per-test time limit with an exemption list, and a CI step for the budget gate.
- Reorder or rebalance of the test script steps.
- A final measure run, a load rule for one, and any fallback ticket (second cleanup round, fast-tests pass, "accept the result" question). The 900 s aim is not checked by any ticket.
- A new step or build tag for the `spendspeed` check.
- A settled signal or shorter timer to replace the fixed negative sleeps.
- Phase timing in the fixture package, and a no-queue `limit-burn` variant.

## Further Notes

- The ticket research and findings live on the branches `research/faster-go-tests-timing-data`, `research/faster-go-tests-gate-hooks`, `research/faster-go-tests-guidance`, `research/faster-go-tests-fixture-time`, `research/faster-go-tests-suite-time-jump`, `research/faster-go-tests-12` and `research/step-balance`.
- The kept test logs expire after 14 days (about Dec 28 for the Dec 14 logs), so the cleanup tickets should rank early.
- The 900 s aim stays as the goal of the Design, but no ticket checks it. The Person will see the change in normal full runs as the Slices merge.
