# Check the premises

Step 4c companion: [gx-to-tickets](SKILL.md).

`gx tickets draft` and the lint check paths and symbols. They do not check facts you only assumed.
Do not state in a ticket body a fact nobody ran:

- **Named flows and tests**: every acceptance criterion that says a flow or test passes names the
  flow number or test name. Run it on the base and see it pass before you write the criterion.
- **Reused setups run**: when a ticket says to reuse or copy a test setup or fixture, run it once
  for the behaviour the ticket needs (e.g. the spend is really recorded). Reading it is not enough.
  Only when running is impractical, write `seam not verified: <why>; check: <command>` on that
  bullet. `lint-claims` warns on that label.
- **`unverified` label**: a premise you could not run (a menu item list, where a scenario may live, a
  fake's behaviour, a helper's path) is labelled `unverified` in the body, not stated as fact.
  Every `unverified` or `not verified` label is followed, on the same bullet, by the exact command
  that checks the claim.
- **Removing an assertion**: a ticket proposes deleting or weakening one only after you found the
  root cause. Read what the assertion probes and why it fails on the base. The body states both.
  "Fails on HEAD" alone is not a cause. If you cannot find the cause, file a ticket to find it, with
  no removal in its scope.
- **Related tickets by address**: name each one as `<project:epic>/<ID>`, never by description ("the
  remove-token ticket"). Find the address before you write the body. A later ticket of the same
  manifest has no ID yet, so the `{{slug}}` rules in [gx-to-tickets](SKILL.md) step 6 apply to it.
- **Search strings, not line numbers**: acceptance criteria give a search string (`rg 'Symbol'`), as
  paths already do.
- **Name the helper and its file**: not "the helper from 12".
- **Shared file ordering**: when two tickets that can run in parallel both append to the same file,
  serialise them with `blocked_by`, or name the split (which part each one owns).
- **Shipped scripts run**: a ticket that ships a runnable script has an acceptance criterion to run it
  once.
- **Timing-bound scenarios**: for a ticket that adds or changes a test or fixture scenario whose
  duration depends on a timer (a grace, retry window, countdown, poll interval, fixture start), the
  body gives:
  - the exact knob, checked with `rg` before filing: where it is read, and that the code path under
    test uses it. `rg` the scenario catalog too, for a scenario that already uses it. In the gx
    repo, start at the [timing-knob table](../../.ai/fixture-knobs.md#8-timing-knobs);
  - the estimated duration and the slow-test limit it runs under (`.gx/checks.json`,
    `test.limits.slow`);
  - when the estimate is over the limit (count each fixture start), a planned split: which steps go
    in which test or flow. "If it does not fit, split" is not a plan;
  - a knob that does not exist yet, named as new work of the ticket, not assumed.
