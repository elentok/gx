# Test guidance sources for faster Go tests

Map ticket `gx:faster-go-tests/03`. Question: what do primary sources say about which tests to write, which not to write, and how to keep a suite from growing slow again, beyond `docs/research/test-suite-size-and-guardrails.md` (the "prior note", untracked in the main checkout)? Also: compare with `skills/gx-test-guidelines`, `skills/gx-go-tests`, `skills/gx-test-review`.

## Source reliability note

- The WebFetch tool returned only the comments for the three Google Testing Blog posts, and `web.archive.org` is blocked in this environment. The post bodies were read with `curl` and a small text extractor instead (see Probe commands). All three are now read in full from the first-party page.
- Read in full from the owner's site: the three posts, "Where do our flaky tests come from?" (2017), "Test Flakiness - One of the Main Challenges" (2020), four more Testing on the Toilet (TotT) posts, the Bazel test encyclopedia, Kubernetes flaky-test policy and testing guide, the Google code review guide, the Go wiki TestComments page, the Go watchflakes wiki, SWE at Google ch. 11 and 12 (second pass), pkg.go.dev/testing.
- Partly read: `google.github.io/styleguide/go/best-practices.html` and `decisions.html` (the fetch tool truncated them after about 100,000 characters, so the later test sections were not seen).
- Not found: a Go-project or Go-codebase page that sets a per-test time limit or a suite time budget. The Go contribution guide (`go.dev/doc/contribute`) names `all.bash` ("short test suite") and trybots but no limits. The Kubernetes testing guide gives no speed limit or `-short` rule.

## Confirm or drop: claims the prior note marked "not re-read"

- **"Just Say No to More End-to-End Tests" (2015): CONFIRMED.** "As a good first guess, Google often suggests a 70/20/10 split: 70% unit tests, 20% integration tests, and 10% end-to-end tests. The exact mix will be different for each team, but in general, it should retain that pyramid shape." It names two anti-patterns: the inverted pyramid ("ice cream cone") and the hourglass (many unit and end-to-end tests, few integration tests). New facts the prior note lacked: "one tenth of a second is considered slow for unit tests"; "A failing test does not directly benefit the user. A bug fix directly benefits the user"; a feedback loop must be fast, reliable and isolate failures; "If two units do not integrate properly, why write an end-to-end test when you can write a much smaller, more focused integration test that will detect the same bug?" Source: https://testing.googleblog.com/2015/04/just-say-no-to-more-end-to-end-tests.html
- **"Flaky Tests at Google and How We Mitigate Them" (2016): CONFIRMED, with numbers.** "about 1.5% of all test runs reporting a 'flaky' result"; "Almost 16% of our tests have some level of flakiness"; "about 84% of the transitions we observe from pass to fail involve a flaky test". Flaky = "exhibits both a passing and a failing result with the same code". The insertion rate of new flakes is "about the same as the fix rate". The "flaky" label (fail only if it fails 3 times in a row) "encourages developers to ignore flakiness in their own tests". Quarantine "removes the test from the critical path and files a bug", but "could easily mask a real race condition". Reruns: the prior note's claim (rerun only for marked tests or on request) comes from a Google reply in the comments, not the post body; the post says Google has "the ability to re-run only failing tests, and an option to re-run tests automatically when they fail". The prior note may now quote 1.5% and 16%. Source: https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html
- **"Change-Detector Tests Considered Harmful" (2015): CONFIRMED, and stronger than the prior note said.** The post is the TotT "Change-Detector Tests". A test that is "a transformation of the same information in the code under test ... breaks in response to any change to the production code, without verifying correct behavior". "Change detectors provide negative value, since the tests do not catch any defects, and the added maintenance cost slows down development. These tests should be re-written or deleted." Its worked example is a mock-order test (`verify_in_order was_called part1.process(w); was_called part2.process(w)`). The prior note's cut criterion "change-detector: delete" now has a first-party quote. Source: https://testing.googleblog.com/2015/01/testing-on-toilet-change-detector-tests.html

## What the sources say (new beyond the prior note)

### Which tests not to write

- Test behaviors, not methods: one test per behavior, never one test per public method. A test name that mirrors the method name "is a bad sign"; tests that verify a whole method "very often become massive and difficult to maintain". Adding a behavior should add a test, not edit one. Source: https://testing.googleblog.com/2014/04/testing-on-toilet-test-behaviors-not.html
- Prefer state over interactions. A test that only verifies that a collaborator was called "doesn't tell you whether [it] works properly". Test interactions only when how the output is produced matters (one email only, a bounded number of disk reads, a deadlock-prone call order). Source: https://testing.googleblog.com/2013/03/testing-on-toilet-testing-state-vs.html
- Do not verify calls to non-state-changing methods. It is redundant, brittle, less readable and "gives a false sense of security". Use them to set up conditions and assert on the result or on state-changing calls. Exception: no other output to assert (for example a cache that must call the RPC once). Source: https://testing.googleblog.com/2017/12/testing-on-toilet-only-verify-state.html
- Do not overuse mocks. Signs: mocking more than one or two classes, or one mock that specifies more than one or two methods. Costs: harder to understand, harder to maintain (leaks implementation details), "less assurance" (the test proves only that the code works if the mocks match reality). Source: https://testing.googleblog.com/2013/05/testing-on-toilet-dont-overuse-mocks.html. SWE ch. 12 agrees: "we tend to prefer the use of real objects in favor of mocked objects ... as long as the real objects are fast and deterministic" and "The most common reason for problematic interaction tests is an over reliance on mocking frameworks." Source: https://abseil.io/resources/swe-book/html/ch12.html
- Do not test an implementation-detail class that has one caller if its callers' tests already reach every path ("it probably doesn't need tests"). When you do test it, less depth is needed, because some inputs never reach it. Restrict its visibility. Source: https://testing.googleblog.com/2015/01/testing-on-toilet-prefer-testing-public.html
- Do not build a test of the test: "Tests do not test themselves"; keep test code straight-line ("if you feel like you need to write a test to verify your test, something has gone wrong!"). Sources: https://google.github.io/eng-practices/review/reviewer/looking-for.html and https://abseil.io/resources/swe-book/html/ch12.html
- Do not compare output that depends on a package you do not own (for example exact `json.Marshal` bytes); parse and compare meaning. Do not compare error strings or use `reflect.DeepEqual` on error types. Sources: https://go.dev/wiki/TestComments and the Google Go style guide https://google.github.io/styleguide/go/decisions.html (the "Compare stable results" section).

### Which tests to write

- Ask for "unit, integration, or end-to-end tests as appropriate for the change", added in the same change as the code. Source: https://google.github.io/eng-practices/review/reviewer/looking-for.html
- Keep the mix pyramid-shaped (70/20/10 as a first guess in the blog post; 80/15/5 in SWE ch. 11; "about 80% unit tests and 20% broader-scoped tests" in ch. 12). The prior note had the ch. 11 number; the blog's 70/20/10 is a different first-party number. Both say "exact mix differs per team".
- Use an integration test of "often two units" instead of an end-to-end test when the bug is in the seam between units (2015 post above).
- Use the real transport and a test double of the backend for integration tests, not a hand-written client. Source: https://google.github.io/styleguide/go/best-practices.html (test doubles section).

### Budgets, size labels and slow-test limits

- Unit tests: "one tenth of a second is considered slow" (2015 post). This is the only first-party per-test number found for the small tier.
- Bazel has per-target time limits tied to size: small (timeout "short") 60 s, medium (moderate) 300 s, large (long) 900 s, enormous (eternal) 3600 s. Default size is medium. The limit applies to the whole test target, not to one test. Bazel's advice: "you should generally set your timeout as tight as you can without incurring any flakiness"; `--test_verbose_timeout_warnings` lists tests whose size is too big. The `exclusive` tag runs a test with no other test at the same time. Source: https://bazel.build/reference/test-encyclopedia
- Kubernetes marks a test `[Slow]` if it "cannot pass within 5 minutes", and `[Flaky]` to quarantine a single test. Source: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/flaky-tests.md
- Test size predicts flakiness, which predicts cost: in a week 0.5% of small, 1.6% of medium and 14% of large tests at Google were flaky. Flakiness correlates with binary size (r2 0.82) and RAM (r2 0.76). Of Google's 4.2 million tests, about 63,000 had a flaky run in a week (under 2%). WebDriver tests are 20.3% of all flaky tests and Android emulator tests flake at 25.46% against 1.65% overall; size explains more than the tool. Source: https://testing.googleblog.com/2017/04/where-do-our-flaky-tests-come-from.html
- Flakiness cost threshold: "as you approach 1% flakiness, the tests begin to lose value"; Google's flake rate "hovers around 0.15%"; "A bad test suite can be worse than no test suite at all." Source: https://abseil.io/resources/swe-book/html/ch11.html (second pass; the prior note read this chapter but did not record these).
- No first-party Go source with a suite-wide time budget was found (searched Go contribute guide, Go wiki TestComments, Kubernetes testing.md, Google Go style guide). The budget idea in the prior note stays a gx design choice, not a cited rule.

### Keeping flakes from regrowing

- Kubernetes runs a zero-flake policy: test jobs "must not automatically retry failures", and flakes are fixed "or quarantin[ed] off the critical path". An assigned flake is "more important than anything else you're doing" unless the owner gets a dispensation. Reproduce effort: "between an hour and half a day". An unreproducible flake is not closed; add logging. Close only if not reproducible and unseen for 3 months. A quarantined test needs an issue in the current milestone with an owner and a `kind/flake` label. The owner must fix and reintroduce the test, "or delete it if another test covers the functionality". Source: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/flaky-tests.md
- Kubernetes rules for writing tests: be specific about resource names so tests run in parallel with others; "Assume a resource-constrained environment: request only needed resources, and avoid overly tight deadlines"; "Do not expect actions to happen instantaneously or after a fixed delay"; do not depend on map iteration order; log enough to debug (what the test does, which check failed, why a poll fails); with fakes and watchers check for specific actions, not full content. Same source.
- Kubernetes reproduction ladder: run the test alone, then `-count=1`, then `-race`, then stress it with the `stress` tool using a `-test.timeout` of 100 times its average run time. Same source.
- Kubernetes unit tests "should be fully hermetic" ("Only access resources in the test binary"), "Concurrent unit test runs must pass", "All packages and any significant files require unit tests". Source: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/testing.md
- Reruns hide the cost: "rerunning a test is only delaying the need to address the root cause of flakiness" (SWE ch. 11). The Google flaky label "encourages developers to ignore flakiness in their own tests" (2016 post). Go's own flake handling is by triage, not retry: watchflakes matches an apparent flake to an issue in the Test Flakes project, opens a `NeedsInvestigation` issue for an unmatched one, and reopens a closed issue when the pattern matches again. It skips a failure that sits on a fully failing builder or is part of 4 or more failing commits. Source: https://go.dev/wiki/Watchflakes
- Google's own 2016 sign that flakiness is a stock: "overall the insertion rate is about the same as the fix rate". A guard is needed on insertion; a fix backlog alone will not shrink it.
- Cause groups for flakes (2020 post): the tests themselves (cleanup, data assumptions, system time, app timing, test order), the test-running framework (not enough resources, tests that "collide", insufficient system resources), the system under test, and the OS and hardware (including "resources being consumed by other tasks/services not related to the tests"). "Hermetic ... environments, in general, are less likely to be flaky." Source: https://testing.googleblog.com/2020/12/test-flakiness-one-of-main-challenges.html

### Review checklists (first-party)

- Google's reviewer checklist for tests: correct, sensible and useful; "Will the tests actually fail when the code is broken?"; "If the code changes beneath them, will they start producing false positives?"; "Does each test make simple and useful assertions?"; "Are the tests separated appropriately between different test methods?"; "tests are also code that has to be maintained"; "Don't accept complexity in tests just because they aren't part of the main binary." Over-engineering: solve "the problem [you] know needs to be solved now". Source: https://google.github.io/eng-practices/review/reviewer/looking-for.html
- Go-specific review points from the Go wiki and the Google Go style guide: no assert libraries; failure messages `YourFunc(%v) = %v, want %v`, got before want, with the function name and inputs; do not identify a case by table index; `t.Error` over `t.Fatal` unless later checks are meaningless; `t.Fatal` only from the test goroutine ("It is incorrect to call `t.FailNow`, `t.Fatal`, etc. from any goroutine but the one running the Test function"); compare whole structs with `cmp.Diff`; helpers call `t.Helper()` and are for setup, not assertion. Sources: https://go.dev/wiki/TestComments and https://google.github.io/styleguide/go/best-practices.html
- `testing` package facts relevant to hermetic parallel tests: `t.Setenv` and `t.Chdir` "cannot be used in parallel tests or tests with parallel ancestors"; `t.Context` is "canceled just before Cleanup-registered functions are called" so cleanups can wait for goroutines that stop on `Done`. Source: https://pkg.go.dev/testing

## Rules the gx skills lack

Checked by reading the three skill files and by `rg` for the keywords (`-short`, `quarantin`, `delete`, `mock`, `change-detector`, `interaction`, `public API`, `t.Context`, `Setenv`, `Chdir`, `goroutine`, `map iteration`, `budget`, `size`, `retry`, `rerun`). `gx-test-review` already judges "meaningful coverage", "duplicate coverage" and "test level", which partly covers items 1 and 8; the rest are absent.

1. **No change-detector tests.** Delete or rewrite a test that mirrors the code under test (call order, call counts, copied expressions). Source: https://testing.googleblog.com/2015/01/testing-on-toilet-change-detector-tests.html. Closest present rule: `gx-test-review` "assertions the behaviour a person ... sees, not how the fix is written".
2. **One test per behavior, not per method.** Source: https://testing.googleblog.com/2014/04/testing-on-toilet-test-behaviors-not.html
3. **Test state, not interactions; verify only state-changing calls.** Source: https://testing.googleblog.com/2013/03/testing-on-toilet-testing-state-vs.html and https://testing.googleblog.com/2017/12/testing-on-toilet-only-verify-state.html
4. **Prefer real, fast and deterministic objects over mocks; mock limits (more than one or two mocked classes is a smell).** Sources: https://testing.googleblog.com/2013/05/testing-on-toilet-dont-overuse-mocks.html and https://abseil.io/resources/swe-book/html/ch12.html
5. **Do not test an implementation-detail class that its one caller already covers; test through the public API.** Source: https://testing.googleblog.com/2015/01/testing-on-toilet-prefer-testing-public.html
6. **Test size tiers and a pyramid-shaped mix (70/20/10 or 80/15/5), with the anti-patterns inverted pyramid and hourglass.** Sources: https://testing.googleblog.com/2015/04/just-say-no-to-more-end-to-end-tests.html and https://abseil.io/resources/swe-book/html/ch11.html
7. **Per-tier time limits: a unit test over 0.1 s is slow; Bazel targets 60 s small / 300 s medium / 900 s large / 3600 s enormous; set the limit "as tight as you can without incurring any flakiness"; size labels must be re-checked.** Sources: https://testing.googleblog.com/2015/04/just-say-no-to-more-end-to-end-tests.html and https://bazel.build/reference/test-encyclopedia
8. **Prefer the smallest test that can fail for this bug (integration of two units before end-to-end), and justify a larger test.** Source: https://testing.googleblog.com/2015/04/just-say-no-to-more-end-to-end-tests.html. Partly present as `gx-test-review` "Test level".
9. **No automatic retries; zero-flake policy; a rerun only delays the fix.** Sources: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/flaky-tests.md and https://abseil.io/resources/swe-book/html/ch11.html. Present only in a narrow form (gx-go-tests: never rerun "in the hope that it passes", never retry for fork errors). Note for the design ticket: the commit at HEAD of this branch makes `gx check` re-run each failing test once; this rule and that behavior need a stated decision (a rerun that is reported as a flake finding, not a silent pass, is the compatible form).
10. **Quarantine policy: owner, tracked issue, deadline; fix and reintroduce, or delete if another test covers it.** Sources: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/flaky-tests.md and https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html (quarantine "could easily mask a real race condition").
11. **A flake budget and its stock/flow rule: about 1% flakiness makes tests lose value; guard the insertion rate, because fixing alone does not shrink the stock.** Sources: https://abseil.io/resources/swe-book/html/ch11.html and https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html
12. **Large and resource-heavy tests flake more; measure flake rate per size, not per tool.** Source: https://testing.googleblog.com/2017/04/where-do-our-flaky-tests-come-from.html
13. **Hermetic unit tests, and concurrent runs of the unit tests must pass.** Source: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/testing.md. Partly present: gx rules on real machine state and shared ids.
14. **Mark slow tests and keep them off the default loop (`[Slow]` over 5 minutes; `-short`/`testing.Short`).** Sources: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/flaky-tests.md and https://pkg.go.dev/testing (`testing.Short`). The `-short` rule is absent from all three skills.
15. **Reproduction ladder for a flake: alone, `-count=1`, `-race`, then stress with a timeout of 100 times the average run time.** Source: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/flaky-tests.md. gx has `-count=20` but not the ladder or `-race`.
16. **Do not assume a resource-rich machine: ask only for needed resources and avoid tight deadlines.** Source: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/flaky-tests.md. Present in part (nested waits, process limits).
17. **Tests with `t.Parallel` may not use `t.Setenv` or `t.Chdir`; use `t.Context` so goroutines stop before cleanups.** Source: https://pkg.go.dev/testing
18. **`t.Fatal`/`t.FailNow` only from the test goroutine; prefer `t.Error` so one run reports all failures.** Sources: https://google.github.io/styleguide/go/best-practices.html and https://go.dev/wiki/TestComments
19. **Failure message form `Func(input) = got, want want`; no table-index case names; no assertion libraries.** Sources: https://go.dev/wiki/TestComments and https://google.github.io/styleguide/go/decisions.html. gx has "Hidden failure causes" but not the message form.
20. **Do not compare error strings, serialized bytes of a package you do not own, or `reflect.DeepEqual` on errors.** Sources: https://go.dev/wiki/TestComments and https://google.github.io/styleguide/go/decisions.html. gx has "Presentation text as a comparison key" for display text only.
21. **Map iteration order is not stable.** Source: https://github.com/kubernetes/community/blob/master/contributors/devel/sig-testing/flaky-tests.md
22. **Reviewer questions for tests: will the test fail when the code is broken; will it give false positives when code changes beneath it; are assertions simple; are tests split by behavior; do not accept complexity in tests.** Source: https://google.github.io/eng-practices/review/reviewer/looking-for.html. `gx-test-review` covers "assertions that pass early" but has no "does it fail when the code is broken" question.
23. **Straight-line test code; no logic; DAMP over DRY.** Source: https://abseil.io/resources/swe-book/html/ch12.html
24. **Test review has no deletion or pruning verdict.** Every source above that names a bad test (change-detector, redundant, unowned flake) ends in "re-write or delete". `gx-test-review` reports findings but never recommends removing a test. Source: https://testing.googleblog.com/2015/01/testing-on-toilet-change-detector-tests.html

Rules the skills already hold that these sources support (no change needed): readiness waits instead of sleeps (Kubernetes: "Do not expect actions to happen instantaneously or after a fixed delay"), cleanups tolerating missing fixtures, unique names per test (Kubernetes parallel-naming rule), hermetic state, `-count=20` repeats, and `Fault injection` for rare races.

## What this changes for the prior note

- Quote the 1.5% and 16% figures and the 84% pass-to-fail figure; they are confirmed (2016 post).
- Replace "(not re-read)" on the change-detector claim with the quote "negative value ... re-written or deleted".
- Add the 70/20/10 first-guess split from the 2015 post next to the 80/15/5 from ch. 11.
- Add the ch. 11 flake threshold (about 1% loses value; Google at about 0.15%) as the target a gx flake budget can cite.
- There is still no first-party number for a suite-wide time budget in Go. Say so; do not cite one.

## Probe commands

All commands were read-only. No test suite was run. Scratch directory variable:

```sh
SCRATCH=/tmp/gx-guidance-scratch
mkdir -p "$SCRATCH/dl"
```

Fetch the post HTML (a browser user agent is needed; `web.archive.org` was blocked for the fetch tool):

```sh
curl -sL -A "Mozilla/5.0" -o "$SCRATCH/dl/e2e.html" https://testing.googleblog.com/2015/04/just-say-no-to-more-end-to-end-tests.html
curl -sL -A "Mozilla/5.0" -o "$SCRATCH/dl/flaky.html" https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html
curl -sL -A "Mozilla/5.0" -o "$SCRATCH/dl/cd.html" https://testing.googleblog.com/2015/01/testing-on-toilet-change-detector-tests.html
curl -sL -A "Mozilla/5.0" -o "$SCRATCH/dl/flaky2017.html" https://testing.googleblog.com/2017/04/where-do-our-flaky-tests-come-from.html
curl -sL -A "Mozilla/5.0" -o "$SCRATCH/dl/flaky2020.html" https://testing.googleblog.com/2020/12/test-flakiness-one-of-main-challenges.html
```

Extractor, saved as `$SCRATCH/extract.py` (it keeps the text inside the `post-body` div):

```python
import re, sys, html
s = open(sys.argv[1], encoding="utf-8").read()
m = re.search(r"<div class='post-body[^>]*>(.*?)<div class='post-footer", s, re.S)
b = m.group(1) if m else s
b = re.sub(r"<(script|style).*?</\1>", "", b, flags=re.S)
b = re.sub(r"<(br|/p|/li|/h\d|/div)[^>]*>", "\n", b)
b = re.sub(r"<[^>]+>", "", b)
b = html.unescape(b)
b = re.sub(r"\n\s*\n+", "\n", b)
print(b)
```

```sh
python3 -I "$SCRATCH/extract.py" "$SCRATCH/dl/flaky.html" | head -80
```

Skill-gap check, run in the repo root:

```sh
rg -n -i "t\.Context|Setenv|Chdir|goroutine|map iteration|-short|testing\.Short|quarantin|delete|mock|change-detector|interaction|public API|behaviou?r per|retry|rerun|re-run|Slow\]|budget|size" skills/gx-test-guidelines skills/gx-go-tests skills/gx-test-review
```
