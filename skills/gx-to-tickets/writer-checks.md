# Checking the claims in a ticket body

A ticket writer reads this file and [writer.md](writer.md), and no other part of gx-to-tickets. Read
it before you write a body.

## Check each claim

Cite `file:func` next to each claim.

- **Current behaviour** ("X shows / allows / hides / does Y"): read the function that decides it,
  not the label. If the code or an e2e flow disagrees with the spec, say so and say which wins.
- **Where a value is set**: name the function that sets a changed value, not only its readers.
- **Signature fallout**: for "do it as `other.ts` does", check the pattern fits. Say if a shared
  function must change.
- **Wire shapes**: inline the field path (e.g. `message.usage.input_tokens`).
- **Helper prerequisites**: name what each cited helper needs and returns.
- **Names a seam or hint relies on**: for a fake, helper or generated type, run the `rg` the
  implementing agent would run. A seam that finds nothing is not a seam.
- **Seam reach**: the test must be able to use the seam. Name its file and package, internal or
  external (`package x` or `package x_test`). Each hook and fixture it relies on is exported or the
  test is internal; else say what the ticket exports. Setup needs an existing helper; with none, pick
  a cheaper seam, or put the new fixture in scope and report the added `expected_context_window`.
- **Literal commands**: write the exact regenerate or test command (e.g. `go test ./schema -run
  TestSchema -update`), found by reading the real target, never "check the Makefile".
- **Seam commands are dry-run**: run each seam's command once (its compile or `-run -list` form when
  the test does not exist yet) and confirm it resolves. Your own run follows
  [Your shell calls](writer.md#your-shell-calls).
- **Reused helpers fit**: for "reuse X", read X and check it covers this need. If not, name the
  change.
- **Criteria vs must-keep-passing tests**: for a fix, read each test that must keep passing and
  check every criterion against it. If they conflict, say which wins.
- **Wiring**: name hidden registration points (route tables, allowlists, parity tests, the
  query-and-prop path of a page). For a new server route, read `.ai/index.md` "Adding a server
  route"; put the verb and tests in the criteria.
- **Changed routes**: when a ticket changes or removes a route or URL pattern, add a criterion that
  names the `rg` of the old pattern. List every hit from the real `rg` output in "Where to look",
  each fixed by this ticket or handed to a named sibling. A flow or test that uses the old pattern
  is never listed under "Should pass unchanged".
- **Migration numbers**: use the highest one in use, from the generated line or the code.

## Claim marks

Submit refuses a name that does not exist. Mark every file, test, flag, command, heading and
generated path the ticket or its blocker creates:

- Put `new`, `add`, `adds`, `added` or `adding` within five words before the name, or `(new)` after it.
- Only What to build and Acceptance criteria count. A blocker's mark covers the tickets it blocks.
- Mark a created function or `-run` pattern itself.
- Mark an unknown flag or a new command word on its line.
- Mark a new heading in a skill or doc with its heading text.
- Write a new flow as "new flow N".
- One mark covers later mentions.

### Premises

State no fact nobody ran:

- **Named flows and tests**: for a criterion that says a flow or test passes, name the flow number or
  test name. Run it on the base and see it pass.
- **Slow suites** (over 2 minutes): affected cases only, not whole before the change. Ask for the
  whole suite once, at the end, never a package.
- **Known failing flows**: for a criterion that says every flow or test passes, or needs data only a
  green run leaves (such as per-flow times), first run `gx tickets follow-up search --project <project>
  <flow number and title>` and read the follow-up titles in your input. Word it "no new failures beyond
  <flow number: its follow-up, ...>", or write "no known failing flows found by <search>". For
  green-run data, name the fallback in the criterion: when the run fails, copy the figures from the
  run that exists, list the failing flows with their follow-ups in the commit message, write the data
  gap under `## Spec deviations`, and close without asking. Never write "otherwise ask again". A
  failure outside the list is filed as a follow-up.
- **Reused setups run**: for a reused test setup or fixture, run it once for the behaviour the ticket
  needs (e.g. the spend is really recorded). Reading it is not enough. Only when running is
  impractical, write `seam not verified: <why>; check: <command>` on that bullet. `lint-claims`
  warns on that label.
- **Fixture rows exercised**: a ticket whose main work is a fixture, seeder or fake state lists one
  acceptance step per seeded row or state. Each step is a Go test assertion, a vitest case or a
  Playwright flow step that checks the value that makes the row what it is (its Waiting status or
  label) and fails when the seed is wrong. Starting the fixture does not count. This also covers fake
  host values (a per-core load) and stamped times such as `updated_at`.
- **`unverified` label**: only for a fact you could run today and did not, never for another
  unfinished ticket's change. Every `unverified` or `not verified` label is followed, on the same
  bullet, by the exact command that checks the claim.
- **Preconditions**: check what each seam and criterion needs against the tickets you know of, and
  report the missing edge (ticket, needed ticket or change, seam) in your final answer.
- **Removing an assertion**: propose it only after you found the root cause. State what it probes and
  why it fails on the base. "Fails on HEAD" is not a cause; with none, the ticket finds it and
  removes nothing.
- **Search strings, not line numbers**: give `rg 'Symbol'`.
- **Shared file ordering**: when two parallel tickets append to one file, report the missing
  `blocked_by`, or name which part each one owns.
- **Shipped scripts run**: a ticket that ships a runnable script has a criterion to run it once.
- **Timing-bound scenarios** (a grace, retry window, countdown, poll interval, fixture start): give
  - the exact knob, checked with `rg` where it is read, on the code path under test, and in the
    scenario catalog (in gx, start at the
    [timing-knob list](../../.ai/fixture-knobs.md#8-timing-knobs));
  - the estimated duration against the slow-test limit (`.gx/config.json`, under `checks`: `test.limits.slow`);
  - over the limit (count each fixture start), a planned split saying which steps go in which test.

  A ticket that asks for an e2e flow counts its fixture starts against the 60 s flow limit (about 6
  starts). When the scope needs more, the ticket says so and cuts scope or plans a split into flows
  before it is published; a split flow counts in the spec's approved new-flow count.

  A knob that does not exist is new work of the ticket.
