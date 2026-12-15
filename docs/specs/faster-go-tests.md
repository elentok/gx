# Faster Go tests

## Problem Statement

The Go test steps of a full run (`gx check --full`, which runs the full test script) are too slow. A passing run on 2026-12-14 took 1,139 s for the `go` step and 1,134 s for the `server` step. That run started at load 29, so it was not a quiet run. The Design's starting figure for the Go steps of that day is about 31 min. Nothing stops the suite from growing slower again: the only timing gates are a 20 s limit per test and a 10 min limit for the suite, and the test skills give no rule on which tests to write or to delete.

The time sits in a few places. About 12,965 tests add up to about 9,400 s. Tests of 1 s or more hold 83% of that time, 22 packages hold 5,701 s, and the fixture flow packages hold the most. Most of a slow fixture test goes to fixture start, seeding and process spawns. Many tests also repeat what another test covers or assert only what a scenario seeded.

## Solution

The `go` and `server` steps of one full run finish within 900 s each, measured on a quiet machine, and stay there:

- The Agent deletes or merges duplicate and low-value Go tests, package by package, and speeds up the slow fixture tests that stay.
- The `gx check` full run fails when a package's summed test time passes its budget, and a count guard stops new test process spawns from growing.
- The three test skills get size and usefulness rules and a delete verdict, so new tests stay small and a review can ask for a cut.
- One final full run measures the result and sets the budgets.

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
8. As a gx developer, I want the 22 packages with 100 s or more of slow tests cleaned one ticket each, in order of summed seconds, so that the biggest gains come first.
9. As a gx developer, I want the other packages cleaned in groups by parent directory, so that small packages do not each need a ticket.
10. As a gx developer, I want a final sweep that removes scenarios and helpers no test uses any more, so that dead fixture code does not stay behind.
11. As a gx developer, I want nothing moved behind `-short`, so that the full suite really gets faster.
12. As a gx developer, I want the 30 tests already cut in an earlier commit left out of the ranking, so that tickets do not look for tests that are gone.

Speed-ups

13. As a gx developer, I want the limit-burn seed shapes tested at the seed layer, so that one fixture test no longer starts five fixtures.
14. As a gx developer, I want read-only fixtures shared per scenario and shape in the limits, login and design flow packages, so that repeated fixture starts disappear.
15. As a gx developer, I want a shared fixture handed out as a view that cannot stop it or write to it, so that a test cannot break its neighbours.
16. As a gx developer, I want fixture poll loops to use an in-process client instead of a spawned `gx`, so that each poll costs no process.
17. As a gx developer, I want sessions in every seeding path settled in parallel, so that seeding takes the time of one session, not the sum.
18. As a gx developer, I want the fixture ready check to dial the server socket, so that it stops spawning a status command every 200 ms.
19. As a gx developer, I want the ask flow tests to reuse the shared fixture binary directory or build in the package setup, so that no test builds `gx` itself.

Gates

20. As a gx developer, I want a full `gx check` to fail when a package's summed leaf-test seconds pass its budget, so that the suite cannot grow slow again unseen.
21. As a gx developer, I want one default budget plus a committed file of per-package overrides, so that most packages need no entry.
22. As a gx developer, I want the budget gate to warn instead of fail when the machine load is high, so that a loaded day does not block work.
23. As a gx developer, I want a budget to rise only when a spec on the branch names the new number and a reason, so that nobody raises a budget quietly.
24. As a gx developer, I want a stale override dropped when its package is back under the default, so that the overrides file stays honest.
25. As a gx developer, I want a count guard on test process spawns per test file that may only shrink, so that new tests do not add process cost.
26. As a gx developer, I want the count guard to run in changed and full checks and in CI, so that it fails near the change that caused it.

Skill rules

27. As an agent writing tests, I want the test guidelines to say which tests not to write, so that I do not add change-detector tests or tests that only verify a mock call.
28. As an agent writing tests, I want the rules "one test per behavior", "state over interactions", "real fast objects over mocks", "test through the public API" and "the smallest test that can fail for the bug", so that new tests stay small.
29. As an agent writing tests, I want three size tiers with time limits, so that I know what a small, medium or large test may cost.
30. As an agent writing tests, I want a one-line `// Large:` comment required on a test of 1 s or more, so that every slow test names the bug a smaller test cannot see.
31. As an agent writing tests, I want the Go test skill to state the process spawn budget, shared read-only fixtures, seed-layer tests and how the budget gate works, so that I build cheap tests from the start.
32. As an agent writing tests, I want the skills to say that tests never retry themselves and that a flake warning from the check re-run is a bug to fix, so that I do not hide a flake.
33. As a reviewer, I want `gx-test-review` to carry a check per new rule, so that a review catches a slow or useless test.
34. As a reviewer, I want a delete verdict for change-detector, duplicate, seed-only and unused-scenario tests, so that a review can ask for a cut.
35. As a reviewer, I want the delete verdict never to apply to an incident regression, a security check or the only test of a public contract, so that a review does not push out real safety.
36. As a reviewer, I want a diff that raises the budget file with no spec naming the number to be flagged, so that a quiet raise is caught twice.

Final measure and fallback

37. As a gx developer, I want one full `gx check --full` at load per core 1.5 or lower as the final measure, so that the result is compared on a quiet machine.
38. As a gx developer, I want the goal to be the longer of the `go` and `server` steps at 900 s or less, so that the target is exact.
39. As a gx developer, I want a measure run that fails the load check not to count and to be repeated once, so that machine load never decides the result.
40. As a gx developer, I want the package budgets set from that run, so that gates match the real suite.
41. As a gx developer, I want a second cleanup round, then a fast-tests pass, started by the Agent when the measure misses 900 s, so that the goal is reached without waiting for a person.
42. As a gx developer, I want the Person asked only whether to accept the result when both fallbacks fail, so that only that choice needs a human.
43. As a gx developer, I want the CPU budget unchanged in every step and fallback, so that the cuts do not bring back the load that stalled verify tickets.

## Implementation Decisions

### Scope and fixed rules

- Go tests only. Vitest and Playwright stay as they are.
- The CPU budget (`GX_TEST_CPUS` and the 2/5 cap in the Go test process count) stays. On the 12-core Mac each Go step runs with `GOMAXPROCS=2`.
- Cuts delete or merge tests. A test never moves behind `-short`.
- Never cut a regression test for a real incident, a security check or the only test of a public contract.
- Flaky tests are not a target. The `gx check` re-run of a failing test, alone and once, stays.
- Ranking input is the median per-test time from the kept `gx brief` go-test logs of recent clean full runs, not a new benchmark run. The logs expire after 14 days. Tests removed by the earlier commit that cut 30 tests are dropped from the ranking.
- The two real failures from the baseline run (a login flow log check and a ticket flow) are bugs and go to follow-ups, not into this work.

### Goal and baseline

- Goal: the longer of the `go` and `server` steps at 900 s or less in one `gx check --full` at load per core 1.5 or lower.
- Baselines: a passing 2026-12-14 run took 1,139 s (`go`) and 1,134 s (`server`), but it started at load 29, so it is not a quiet-machine baseline. The "about 31 min" starting figure comes from the Design's goal statement and has no run log of its own. The 900 s goal is therefore a fixed target for the final measure, not a fixed share of either figure.
- The rise on Dec 13 was machine load on the same tests, not a changed shared piece. About 115 s of the rise is real growth from new tests. So the cleanup targets the fixture tree tests (fixture starts and seeding) and the newer limits and env flow tests, not one helper. The `spendspeed` check moves out of the loaded run.
- No reorder or rebalance of the test script steps. The most it saves is about 4.5%, inside the noise. Moving a fixture package to the `server` step also loses the shared fixture binary directory, which only the `go` step and the burst step set.

### Cleanup pass

- Entry: every top-level test of 1 s or more, in all packages. In the 2026-12-14 capped baseline that is 2,253 tests, 7,813 s, 83% of the summed time, in 137 packages. Tests under 1 s stay untouched.
- Split: one ticket for each of the 22 packages with 100 s or more at 1 s or more (1,236 tests, 5,701 s), in order of summed seconds. The fixture tree comes first by that order: the design flows, web flows, limits flows, the fixture root package and the login flows. The other 115 packages (1,017 tests, 2,112 s) are grouped by parent directory in order of summed seconds. A group over about 600 s is split by sub-directory.
- Pipeline per ticket: the cheapest model tier proposes, a worker-tier verifier reads the slow test and its claimed cover, and the Agent running the ticket makes the final call. In the first pass the verifier overturned about 60% of the cheap proposals, so a name match alone never deletes.
- A package ticket deletes only tests in its own package. The covering test may sit in another package but must still exist when the ticket ends.
- Duplicates are merged into the kept test (the extra assertion moves over), then deleted.
- Low value beyond duplicates: change-detector tests, display-text comparisons, tests of a wrapper or third-party library, each with a named covering test.
- Seed-only tests: a test that only asserts what a scenario seeded is deleted when a Go or Playwright flow reading the same scenario would fail on a broken seed. The Agent records the covering flow. With no such flow the test stays.
- Evidence: the commit message of each package ticket lists every deleted or merged test with its covering test and the seconds saved. No report file lands in the repo.
- Order with speed-ups: for each package, its cleanup ticket runs before its speed-up ticket. The speed-up ticket is blocked by it.
- Final sweep: one ticket, blocked by every package and group ticket, removes scenarios and helpers that no test uses any more (two are already unused).

### Speed-ups

Each speed-up ticket runs after its package's cleanup ticket.

- **Seed shapes at the seed layer.** The limit-burn shape test asserts on the seed shapes directly. One fixture test stays to prove the server loads a seeded shape. Saves about 36 s alone and 60 to 70 s in a capped run.
- **Shared read-only fixtures.** Shared per scenario and shape in the limits flows, login flows and design flows. The web flows share only where the tests are clearly read-only. The Agent checks that each test body is read-only first. The helper hands out a view with no stop and no write methods. Tests that change tickets, sessions or the queue, or restart the server, keep their own server. Estimated saving 8 to 12 starts, about 120 to 250 s in a capped run.
- **In-process polling.** The fixture's running handle gets a client over the fixture socket. About 20 poll sites (ticket status, waiting for a card, waiting for a status, the card delivery test) move to it.
- **Parallel session settle.** Sessions are settled in parallel in every seeding path, after a check of each scenario for a creation-order dependency.
- **Socket-dial ready check.** The ready check dials the socket instead of spawning a status command.
- **Ask flows binary.** The ask flow tests reuse the shared fixture binary directory or build once in the package setup.
- **Not done, on purpose.** The fixed negative sleeps (8 s in the web delivery scenarios, 4 s three times in the PR flow) stay as they are. No product signal for "delivery over" or "stamp poll done" exists, and a new product field for about 20 s costs more than it saves. No shorter grace or settle timer is added either. This narrows the earlier speed-up decision, which had planned a settled signal.
- Also not done: no phase timing in the fixture package, no `limit-burn` variant without a queued ticket, no synctest for fixture flows (the server is a child process).

### Slow suite gate

- A new budget check sits in the test kind of `gx check`, beside the existing suite limit, and runs on full runs only. A changed run sees a few packages and is not covered.
- It sums each package's leaf-test seconds from the data `gx check` already keeps per run. No new field and no package wall time.
- One default budget for every package, plus a committed file of per-package overrides. The Agent sets the default and the overrides from the final measure, each about 25% above the measured sum, rounded up to a clean number. The names of the file and the config keys are the implementer's choice.
- Load: the gate fails only when the load per core was at or below 1.5. Above that it prints a warning with the load. The tradeoff: a slow change can pass on a loaded day, and the next clean full run catches it.
- Raising a budget: a budget may rise only when a spec on the branch names the new number and a reason. A static guard checks the budget file against the merge-base, like the Playwright flow budget guard. Lowering is free. A stale override must be dropped.
- The 20 s per-test limit stays as the per-test gate. A lower per-test limit with a shrinking allowlist is not chosen: it would reverse the earlier slow-tests spec, which rules out an exemption list.
- The budget gate does not run in CI, which runs `make test` and not `gx check`.

### Process spawn count guard

- A guard cloned from the sleep guard: an exact count of process-spawn calls per test file, found from the syntax tree, that may only shrink. It is seeded with today's counts (171 files).
- It runs in the changed and full guard sets and in CI as a package under the full test pattern.

### Skill rules

Size and usefulness rules only. Each rule lives once, and the other skills link to it. The pinned rule text is checked by the existing skill text test, which the implementation extends.

- **Test guidelines (language-free):**
  - What not to test: change-detector tests, tests that only verify a mock call, and a helper with one caller that its caller's tests already reach.
  - One test per behavior, not per method. State over interactions. Real fast objects over mocks. Test through the public API. The smallest test that can fail for the bug.
  - Size tiers (a gx choice, not a cited rule): small is under 0.1 s with no process spawn and no fixture; medium is under 1 s; large is a fixture flow, up to 5 s. Over 20 s stays a gate failure.
  - A test of 1 s or more carries a one-line comment above it, `// Large: <the bug a smaller test cannot see>`. No static guard checks the comment, because the per-package budget gate is the hard stop.
  - Flake position: tests never retry themselves (no retry loops, no skip on failure). The `gx check` re-run stays, because it prints a flake warning and does not hide it. A flake warning is a bug to fix, not a pass.
- **Go test skill (cost rules):** the process spawn budget and its guard, shared read-only fixtures, seed-layer tests, and what the per-package budget gate measures and how a budget may rise.
- **Test review skill:** one check per rule above, and a **delete verdict**. It flags a new test of 1 s or more with no `// Large:` comment, or whose reason an existing test already covers. It flags a diff that raises the budget file with no spec on the branch naming the number.
- **Delete verdict causes:** change-detector, duplicate of a named test, seed-only test, test of an unused scenario. It never applies to an incident regression, a security check or the only test of a public contract.
- **Left out:** the `-short` rule (the map forbids moving tests behind it), and the quarantine policy, flake budget and reproduction ladder (flaky tests are out of scope). Go style rules (failure message form, `t.Fatal` goroutine rule, no error-string compares, straight-line test code) are filed as follow-up `gx:follow-ups/1751`.

### Final measure and fallback

- The Agent starts one `gx check --full` as the last ticket of the last Slice, with other tickets still allowed to run. CPU budget unchanged.
- It counts only when the start load per core is at or below 1.5. Above that, the ticket repeats the run once and records the load of both. A run that fails the load check does not count and starts no fallback.
- The number: the longer of the `go` and `server` steps, against the 900 s goal.
- The package budgets are set from this run in the ticket that follows the measure.
- Fallback above 900 s, in this order, each ending with a new measure under the same load rule: (1) a second cleanup round on tests of 1 s or more, estimated 10 to 17 min of wall time from a 30 to 50% cut of the slow tail; (2) a fast-tests pass scoped to the 0.5 to 1 s band, with shared fixture setup first (the git clone, fetch and per-name worktree steps that the bare-repo test helpers run after their template copy), then dedupe, estimated 2.3 to 3.7 min; (3) if both miss, the Agent asks the Person whether to accept the result. Only the Person decides this.
- The Agent files each fallback as a new ticket in the last Slice epic, without asking. Each fallback keeps the cut rules above and the fixed CPU budget.
- The fast-tests pass is skipped now: sub-1 s tests hold 17% of the summed time and the spread is flat, so a pass would be many small edits for little.

## Testing Decisions

- A good test checks external behavior: what the gate prints and returns, what the guard reports, what the skill text says. It does not check how the code is written.
- Seams, one per area, each the highest existing one:
  - The budget gate: the `gx check` runner test seam, which feeds a run's recorded test durations and load and checks the result and the warning. Reason: the gate is a runner decision and this seam already tests the suite and slow limits.
  - The budget file rise rule and the spawn count guard: the package-level guard tests, run as ordinary Go tests. Reason: the sleep guard and the Playwright budget guard already work this way, and CI runs them.
  - The skill rules: the existing skill text test. Reason: it already pins rule headings and wiring of these three skills.
  - Speed-ups: the existing flow tests of each package, which must stay green. A speed-up adds a test only for a new helper's contract (the read-only view has no stop and no write methods; the socket-dial ready check; the in-process client).
  - Cleanup: no new test. The evidence is the commit message and that each covering test passes.
- Prior art: the sleep guard, the environment guard, the Playwright budget guard that compares against the merge-base, the runner's suite-limit tests, the skill text test.
- Tests that run under `gx brief go-test` run capped, one package at a time. Nothing runs the full suite before the final measure.

## New e2e flows

New e2e flows: 0

The Design is Go tests only.

## Verification

Load rule for every measured check below: it runs only when the load per core is at or below 1.5.

Cleanup pass (stories 1 to 12)

- Flow-catalog flows: none (no web behavior changes).
- CLI checks: after the cleanup tickets, `gx brief go-test` on one cleaned package, capped, one package at a time, passes. Expect exit code 0. Each cleanup commit message lists every cut test with its covering test and seconds saved. Spot-check: read three commit messages and confirm each named covering test still exists in the tree.
- New flows or scenarios: none.

Speed-ups (stories 13 to 19)

- Flow-catalog flows: none.
- CLI checks: `gx brief go-test` on each of the limits flows, login flows, design flows, web flows and ask flows packages, one at a time, passes with exit code 0. The summed seconds of each, from the next full run, are below their value in the 2026-12-14 baseline.
- New flows or scenarios: none.

Slow suite gate and spawn guard (stories 20 to 26)

- Flow-catalog flows: none.
- CLI checks: `gx check` on a changed run with the guard set, exit code 0, shows the spawn count guard passing. The budget gate is checked in the final measure run below: the `gx check --full` record shows a pass, with no budget warning at load per core 1.5 or lower. The failing and rising paths are covered by the runner and guard tests (stories 20 to 24).
- Duration: one guard-only changed check is a short run and does not need a load window.
- New flows or scenarios: none.

Skill rules (stories 27 to 36)

- Flow-catalog flows: none.
- CLI checks: the skill text test package passes with `gx brief go-test` on that package, exit code 0. Read the three skills and confirm each rule is present once, the delete verdict lists its four causes and its three exclusions, and the other skills link to the rule.
- New flows or scenarios: none.

Final measure and fallback (stories 37 to 43)

- Flow-catalog flows: none.
- CLI checks: one `gx check --full` started with load per core at or below 1.5. Expected: the check record shows the longer of the `go` and `server` steps at 900 s or less, and the budget gate passes. Measured durations: one passing run of a Go step took 1,139 s (`go`) and 1,134 s (`server`) on 2026-12-14, at a start load of 29, so one run is expected at 900 s or less, and the whole `gx check --full` is at most the longest step plus the other steps that run beside them. Run count: 1. If the start load check fails, repeat once, so at most 2 runs. This run is itself the load source, so no other check runs inside its window.
- If the result is above 900 s, expect a new fallback ticket in the last Slice epic and, after both fallbacks fail, an ask to the Person.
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
- A settled signal or shorter timer to replace the fixed negative sleeps.
- Phase timing in the fixture package, and a no-queue `limit-burn` variant.

## Further Notes

- The ticket research and findings live on the branches `research/faster-go-tests-timing-data`, `research/faster-go-tests-gate-hooks`, `research/faster-go-tests-guidance`, `research/faster-go-tests-fixture-time`, `research/faster-go-tests-suite-time-jump`, `research/faster-go-tests-12` and `research/step-balance`.
- The kept test logs expire after 14 days (about Dec 28 for the Dec 14 logs), so the cleanup tickets should rank early.
- The Dec 14 passing run started at load 29, above the 1.5 per core line, so its 1,139 s and 1,134 s are not a quiet-machine baseline. The final measure at load per core 1.5 or lower may land lower by itself.
