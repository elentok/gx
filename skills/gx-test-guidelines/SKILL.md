---
name: gx-test-guidelines
description: Rules for tests that stay fast and stay green, in any language or framework. Use when writing, changing or reviewing a test, or when a test is flaky or slow.
---

# Test guidelines

Common rules for tests that stay fast and stay green. Each rule has a name, why the test flakes or
slows, and the fix. A flake counts as a failure. Language rules live in the language's own skill,
for example [gx-go-tests](../gx-go-tests/SKILL.md). Project-specific rules live in that project's
own docs.

## Timer-count assertions

- **Why:** the test asserts how many events a short timer produced (a 50 ms coalescing window, a
  9 ms gap), and under load the count changes. A state that lasts about a scheduling delay (a 1 s
  countdown) is the same trap: polling cannot see it reliably.
- **Fix:** assert the final state, never the number of events. If a window must be asserted, make
  it a test-controlled clock or a window far wider than the work. For a short state, hold the timer
  in the test, or observe an event instead of polling.

## Product waits with no test override

- **Why:** the product has a long default wait (30 s ready signal, 45 s server start). A test whose
  fake never meets the condition sits out the whole wait, and the suite takes minutes.
- **Fix:** every test that reaches such a wait sets a short override. A wait that can only be met
  by a real dependency gets a fake that meets it.

## State reads without a wait

- **Why:** the test reads state (a screen value, a style, a file) right after the action that
  changes it. The read wins the race on a fast machine and loses it under load.
- **Fix:** wait on the condition with a timeout, then read. Never a fixed sleep.

## Waiting on the wrong signal

- **Why:** the first thing to appear is not "ready for this action". A listening socket is not a
  program reading input, an existing file is not a finished write, and a terminal echo comes before
  the program reads. Early input is lost. Likewise, "no change for 500 ms" does not prove async work
  finished: under load it pauses longer.
- **Fix:** name the readiness point (an acknowledgement, a status event) and wait for it. Check the
  surface under test after that acknowledgement. For completion, wait for the work's id or final
  state.

## Counters and baselines that miss the event

- **Why:** the success signal is a counter ("a turn started") that the fake moves on startup, not on
  the event, so the test passes by accident. Or the baseline is taken at the wrong time: before and
  after the first read differ by exactly what the test waits for, so the wait is met at once, or
  never.
- **Fix:** make the fake do the work, check what really moves the counter, and assert that the event
  happened. Take the baseline after the state is stable, relative to the first observation, and
  assert its value.

## Nested waits that outgrow the limit

- **Why:** a start timeout, a slot wait and a poll add up to more than the limit that kills a hung
  test. The kill comes first, so the diagnostic never prints.
- **Fix:** make the inner waits fit inside the outer limit, with room to print the state.

## Cleanups that fail on "already gone"

- **Why:** a cleanup that raises an error for a missing file or process ends the whole test run
  when something else already removed it. Every test still running fails with it.
- **Fix:** a cleanup tolerates "already gone" and never aborts for a missing fixture.

## Races proved by luck

- **Why:** repeating the run cannot show that a rare failure (1 in 100) is fixed: 0 of 80 against
  0 of 80 proves nothing.
- **Fix:** force the race first: inject the delay at the seam (a pause before the baseline, a stall
  before the read), so the test goes from failing to passing in a few runs. Repeats under load find
  the shape of a failure. They are the proof only when the race cannot be forced.

## What not to test

- **Why:** these tests cost run time and edit time and catch no bug: a change-detector test (it
  repeats the code, so it fails on every refactor), a test that only verifies a mock was called, and
  a helper with one caller that its caller's tests already reach.
- **Fix:** do not write them. Assert the observable result and let the caller's test cover the helper.

## One test per behavior

- **Why:** a test per method mirrors the code layout, so a refactor breaks tests and a behavior can
  be half covered.
- **Fix:** write one test per behavior, named for it. Several methods may take part in one test.

## State over interactions

- **Why:** a test of calls made breaks when the way changes and the result does not.
- **Fix:** assert the resulting state or output. Assert a call only when the call is the behavior.

## Real fast objects over mocks

- **Why:** a mock tests the mock, and it drifts from the real thing.
- **Fix:** use the real object when it is small tier (see Size tiers). Fake only a slow or
  external edge.

## Test through the public API

- **Why:** a test of private parts pins the layout and breaks on a safe refactor.
- **Fix:** call what a user of the package calls.

## The smallest test that can fail for the bug

- **Why:** a larger test is slower, flakes more and points less at the cause.
- **Fix:** write the lowest test that fails for the bug. Go up a tier only when the lower one cannot
  see it.

## Size tiers

- **Why:** without tiers, slow tests grow unseen. These are a chosen default, not a cited rule.
- **Fix:** put each test in one tier, with no gap:
  - small: under 0.1 s, with no process spawn and no fixture.
  - medium: under 1 s.
  - large: 1 s or more. Aim for 5 s. The project's own check limit decides the hard limit, 20 s when
    it sets none. A test over it is a gate failure.
- A large test carries one comment above it: `// Large: <the bug a smaller test cannot see>`. No
  static guard checks it. The per-package budget gate is the hard stop.

## Tests never retry themselves

- **Why:** a retry loop or a skip on failure hides a flake, and nobody sees the bug.
- **Fix:** no retry loops and no skip on failure inside a test. The check run's own re-run stays: it
  prints a flake warning and does not hide it. A flake warning is a bug to fix, not a pass. For
  proving a fix, see Repeat runs.

## Repeat runs

- **Why:** one green run of a time or concurrency test can be luck. Each hand-made way to repeat
  it differs, and a repeat can hide behind a cached or partial run.
- **Fix:** run a new or changed test that waits on time or concurrency 20 times before commit, with
  the runner's own repeat flag:
  - Go: `-count=20`.
  - Vitest: `--repeat 20`. Add `--parallel M` (at most 4) to show failures that happen only under
    load.
  - Playwright, for new or rewritten flows: `--repeat-each 20`.
  - Never build a shell loop around the runner.

## A long timeout for a missed event

- **Why:** a wait that fails after a long pause means the condition never became true, usually
  because an event was lost or can no longer happen. A longer timeout only hides the lost event.
- **Fix:** find the event that did not arrive. Look at what the code under test reads, and wait on
  that state.

## Classifying failures by signature

- **Why:** reading code first sends the search in the wrong direction. A family of failures can look
  like one cause and be another.
- **Fix:** group the failure logs by their message first. Count each signature. Then read code for
  the largest group, and rule out a cause when no log carries its message.

## Host binary assumed

- **Why:** the test needs a tool on the search path (an agent CLI, a version-control config) that a
  clean machine or CI lacks, or that behaves differently locally.
- **Fix:** inject a fake binary that fails loudly on an unknown call, or pin the code path that does
  not need it. Run one CI job with a stripped search path to find the rest.

## Shared ids and state

- **Why:** parallel tests, or test processes, share one constant (a conversation id, a temp
  template, a port). They overwrite each other's state.
- **Fix:** derive ids and paths from the test's own name or its own private directory. Keep no
  mutable state shared between tests.

## CI setup that hides failures

- **Why:** the setup reports a failure late, far from its cause, or not at all.
- **Fix:** by case:
  - Exact-count ratchets (exactly N sleeps, env reads or old words passes on each branch and fails
    after two merge): run the guards in the default check, not only full runs, and keep the
    allowlist sorted so merges conflict early.
  - Generated-file drift (only CI sees a stale checked-in file): run the generator check in the
    local check, and name the regenerate command in the failure message.
  - Fail-fast hiding a platform (a cancelled platform is unknown, not green): turn fail-fast off for
    test matrices, so every platform reports on every run.

## Hidden failure causes

- **Why:** a helper drops a child's stderr or its reason (`no output line: EOF`, `not cancelled:`
  with no state). Nobody can tell a flake from a bug, so the fix is a guess.
- **Fix:** a helper that ends a test must print why: the child's exit status and stderr, or the
  state it saw. Never truncate names or reasons in failure output.

## Presentation text as a comparison key

- **Why:** a check compares display text (a card title, a label), so a wording change breaks it in
  an untouched package, maybe unseen for days.
- **Fix:** compare a raw, machine-meaningful field kept beside the display text. Build the expected
  value with the product's own builder and the input from an independent fake. Never edit the fake
  to match new wording.

## Wall clock

- **Why:** the test uses day math, the time zone or the current hour. It passes at 14:00 and fails
  near midnight or in another zone.
- **Fix:** inject a clock and seed fixed instants. Pin the time zone in the test.

## Stale assertions

- **Why:** the product change was decided and merged, but a test still asserts the old value. It
  fails on every run, and a follow-up marked done hides it.
- **Fix:** change the assertion in the same commit as the behavior. When closing a fix, check that
  the fix is on the main branch.
