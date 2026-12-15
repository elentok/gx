# Gate hook points for a slow-Go-suite gate in `gx check`

Ticket `gx:faster-go-tests/02`. Answered from code at commit `0974fd1b3` (branch `faster-go-tests-design`). No test suite was run, so no timing number below is measured. Context: `docs/research/test-suite-size-and-guardrails.md`, section "(c) Guardrails against regrowth" (untracked in the main checkout).

## Summary

- A per-test time limit already exists: `limits.slow` in the `test` entry (`.gx/config.json:67-71`, gx values go 20s, vitest 20s, playwright 45s). It is enforced by `enforceSlow` (`check/run.go:486`), reads each test's elapsed time from the brief index, and has no allowlist by design (`docs/specs/slow-tests.md:290`, "There is no exemption list").
- A suite-time limit also exists (`limits.suite` 10m, `enforceSuite`, `check/run.go:601`), full runs only, and it only warns under high load.
- So the gap is not "a gate that reads test time". It is: (1) a lower per-test limit than 20s that needs an exemption list, (2) a per-package or summed-seconds budget (no data for it is recorded today), (3) a static "small test" rule (no size marker exists).
- Timing gates must live in the `test` kind, after the tests ran. Static gates live in the `guards` kind, which has no timing data.

## How `gx check` runs Go tests and what it sees

- Kinds are `format, lint, typecheck, guards, test` (`check/config.go:17`). In a changed or since run, `guards` runs first and a failure skips `test` (`check/run.go:256-268`, `check/run.go:394-396`). In a full run all kinds except format run in parallel (`check/run.go:269-274`), so a guard cannot read the test kind's timings there.
- Full run: `.gx/config.json:38` sets `test.full` to `GX_TEST_E2E=1 scripts/test.sh`. That script runs `gx brief go-test` for the race, go, server and burst steps (`scripts/test.sh:115-120`, `:141`) with `-count=1`.
- Changed run: no `changed` command is configured for `test`, so the gx default runs `gx brief go-test` on the changed packages (`check/defaults.go:239`), or on the affected set with `--affected` (`check/defaults.go:230-237`, `check/affected.go:53`: changed packages, their importers to a fixed point, packages whose tests import any of those, one hop). `binary-tests` and `affected-map` add packages (`.gx/config.json:39-63`).
- `gx brief go-test` adds `-json`, `-exec scripts/proc-cap`, a default `-timeout=30m`, and caps `GOMAXPROCS` to two fifths of the CPU budget (`brief/gotest.go:46-86`).
- Each test's elapsed time is seen. `GoTest.Parse` reads the `Elapsed` of every `pass` or `fail` event of a test and stores it in milliseconds in `Outcome.TestDurations` (`brief/gotest.go:216-234`, `:310`). Parents of subtests are deleted, so only leaf tests have a time (`brief/gotest.go:244-246`). The index line holds `test_durations` plus `duration_ms` of the whole call, `load_start`, `load_end`, `check_run`, `check_kind`, `args`, `failed` (`brief/brief.go:233-266`).
- The check runner finds those lines by the `GX_CHECK_RUN` and `GX_CHECK_KIND` env vars that `childEnv` sets (`check/run.go:331-340`, `brief/brief.go:214-220`). Because scripts and shell commands inherit the env, a test command that calls `gx brief go-test` anywhere is seen, also inside `scripts/test.sh`.
- Go's `testing` package keeps a parallel test's pause out of its duration (`testing.go:1936` adds the elapsed time at pause and `:1967` restarts the clock at resume, in Go 1.27.4 `src/testing/testing.go`). CPU contention with sibling tests still counts.
- Not recorded today: the package-level `pass` or `fail` event has an `Elapsed` too, but `Parse` skips it (`brief/gotest.go:219-226`, `continue`). There is no per-package time in the index. A parent test's own time (setup before its subtests) is dropped with the parent (`:244-246`).
- Unverified (no run allowed): whether a cache-replayed package (changed runs have no `-count=1`) reports the original elapsed times in its `-json` events. Gate on full runs, or pass `-count=1`, until that is checked.
- Whether CI sees any of this: `.github/workflows/ci.yml` runs `make test`, which is `scripts/test.sh` (`Makefile:47-48`). It does not run `gx check`. So `limits` is enforced only by `gx check`, not by CI. CI only uploads the `-go-test.log` files (`ci.yml:68-73`). Go test packages that are static (sleepguard and others) do run in CI, because they are ordinary packages under `./...`.

## Existing hook: where `limits` plugs in

- Parse: `parseLimits` accepts `suite`, `hang`, `slow` (`check/config.go:90-113`). `slow` is one value or a map keyed `go`, `vitest`, `playwright` (`check/config.go:115-144`, tool aliases at `:64`).
- Enforce: in `runKind`, only for the `test` kind, after the tests and after `retryFailures`: `r.enforceSlow(&res, c.Limits.Slow)`, then `r.enforceSuite` on `ModeFull` only (`check/run.go:441-447`).
- `enforceSlow` (`check/run.go:486-536`) scans index lines of this run and kind, compares each `TestDurations` entry to the tool's limit, re-runs an offender alone only when the load per core is above `HighLoadPerCore` 1.5 (`check/load.go:8`, `rerunUnderLimit` at `check/run.go:577-597`), and otherwise fails the kind with `slow test X took N s, over the 20s limit`. A pass on the alone-run becomes a warning.
- It works in changed and full runs, but only for tests that ran in that run. A new slow test is caught on the branch that adds it. An old slow test is only caught in a full run or when its package is affected.
- `retryFailures` (`check/retry.go:22-76`) re-runs failing (not slow) tests once, alone, capped at 10 (`maxRetriedFailures`).
- The record keeps the slow list, warnings and the load averages (`check/record.go:236`).

## How the existing guards work and their allowlist patterns

All guards are ordinary Go test packages that read tracked files through `testutil/repofiles.List` (`git ls-files`; it also reads directories so the Go test cache sees new files, `testutil/repofiles/repofiles.go:15-31`). They are wired in `.gx/config.json:11-36`:

- `guards.full` lists them all: `./sleepguard ./envguard ./oldwords ./playwrightguard ./sizeguard ./setstateguard ./adrguard ./skills/skilltext` and `scripts/webtypes-check.sh`.
- `guards.changed` is only `TestNoNewSleeps`, so it runs on every non-empty changed run.
- `guards.always` entries run in changed runs, each optionally gated by `files` globs (`check/run.go:426-432`, `AlwaysEntry.appliesTo`). Examples: `sizeguard` on `**/*.go`, `playwrightguard` on `webui/**`.
- `testmainguard` is not in the guards config. It runs as a normal test package (the go step in full runs, the affected set in changed runs).
- A failing guard's messages are re-parsed from the brief log and printed in full (`check/guards.go:19-70`).

Patterns:

- `sleepguard` (`sleepguard/sleepguard_test.go`): regex `\btime\.Sleep\(` over every tracked `*_test.go`, comment lines skipped (`:19`, `:176-185`). Allowlist `allowed` is a map path to exact count, about 150 entries (`:27-172`). The count is exact in both directions: a higher count fails with "replace with a condition wait", a lower one fails with "lower the count", a gone file with "drop the entry" (`:191-213`). Only negative waits may be added, with a reason in a comment (convention, not checked). This is a ratchet that can only shrink or stay.
- `sizeguard` (`sizeguard/sizeguard_test.go`): go/parser AST, counts Test funcs, lines, files per package; defaults 50 files, 4500 source lines, 5000 test lines, 180 Test funcs per package, 1000 lines per file (`:26-33`). `exceptions` starts empty; an entry must equal the current size, must carry one of three reasons, and is dropped once the size is back under the default (`:68-80`, `:252-291`). It also checks that `.gx/config.json` `size-limits` equals its constants (`:349-366`). Note it already limits Test funcs per package, so section (c) item 4 of the context file is partly done and it fails (it does not only report).
- `testmainguard` (`testmainguard/testmainguard_test.go`): text scan, no allowlist; every package that imports `server/servertest` must have a `TestMain` with the hook (`:29-55`).
- `playwrightguard` (`playwrightguard/budget_test.go:17`, `budget_guard_test.go`): a hard cap constant `maxFlows = 129` counted over the Playwright files. The cap may rise only by the `New e2e flows: N` line of the spec the branch added, read from git history since the merge-base with `main` (`budget_guard_test.go:57-130`). This is the one existing "may only grow with approval" check that compares against git history.
- `envguard` follows the sleepguard shape: `allowed` map with exact counts and reasons (`envguard/envguard_test.go:36-50`, `:237-240`).
- A distinct fourth style: `check` config keys `size-limits` and `limits` are parsed by `check/config.go` and `check/sizelimits.go`, so a gate can be declared in `.gx/config.json` and not hard-coded in a Go test.

## Candidate gates

Each row says what it needs, where it hooks and which run sees it.

### 1. Per-test time limit with an allowlist that may only shrink

- Needs: per-test ms (exists), a lower limit, a list of exempt tests, a check that the list never grows.
- Hook for the time check: extend `enforceSlow` (`check/run.go:486`) with a second, lower tier, for example `limits.slow` for the new low limit and a new key for the hard limit, or keep 20s as the hard limit. Exempt names come from a committed file read by the runner (the config schema and parser are `check/config.go:90-144`, schema `check/schema.go`, `docs/checks-schema.json`).
- Hook for "may only shrink": a static Go guard in `guards`, like `playwrightguard` (compare the file against the merge-base version, fail when an entry is added) plus a check that a name no longer present or now under the low limit is dropped. The stale-entry check needs the timing, so it belongs in the full run only (a changed run does not run every test, so an entry whose test did not run proves nothing).
- Runs in: the time check in changed (for the tests that ran) and full; the growth check in changed (`always` entry gated by the allowlist file glob) and in `guards.full`.
- Cost: the design in `docs/specs/slow-tests.md:290` says "no exemption list" for the 20s limit. A low-limit allowlist is a new decision, to confirm with the person.
- Weakness: leaf-only times (`brief/gotest.go:244`): a parent with slow setup and many fast subtests has no time and escapes. Gate 2 covers it.

### 2. Summed seconds per package or per suite

- Needs: the package `Elapsed` or a sum of leaf `TestDurations`. A sum of leaves is available today from the index with no change (`l.TestDurations` of each `gx brief go-test` line, key is `pkg.Test`, split by `GoTest.SplitTestName`, `brief/gotest.go:526-530`). It misses parent-only time and counts parallel tests as if serial, which makes it a CPU-ish metric and fairly load-stable. Package wall time needs a new `IndexEntry` field filled from the package event in `Parse` (`brief/gotest.go:219-226`).
- Hook: a new `enforceBudget` beside `enforceSuite`, called only when `r.mode == ModeFull` (`check/run.go:444-446`), with the budgets in the `limits` object of `.gx/config.json` or a committed baseline file.
- Runs in: full only. A changed run sees a few packages, so a per-package budget could apply there but a suite budget cannot (`enforceSuite` is full-only for the same reason).
- Ratchet: store the baseline in a file changed in a reviewed commit and let a guard fail when the baseline rises (same merge-base trick as `playwrightguard`). Do not make the stored number exact (timings are noisy); store a rounded budget with headroom.

### 3. Rule on new `time.Sleep`, `exec.Command`, `net.Listen` in small tests

- `time.Sleep`: already done by `sleepguard`, no change needed, runs in changed (`guards.changed`) and full (`guards.full`) runs and in CI (it is a package under `./...`).
- `exec.Command`, `net.Listen`, `httptest.NewServer`: no "small" or "medium" marker exists in the repo (no `*integration*_test.go` file by `fd`; only 5 test files carry a `//go:build` line, all for OS or race reasons; `testing.Short()` appears in 3 files). Current spread by file, from `rg -l` over `*_test.go`: `exec.Command` in 171 files; `time.Sleep(`, `net.Listen` and `httptest.NewServer` together in 178 files. A rule "no exec in small tests" needs a marker first, or its seed allowlist is about every file that does it today.
- Cheapest correct design: clone `sleepguard` (exact count per file, can only shrink) for `exec.Command` with the current counts as the seed, and use the Go AST as `sizeguard` does so a helper outside a `Test` func does not count wrongly. Hook: `guards.always` with `files: ["**/*_test.go"]`, and a line in `guards.full`.
- Runs in: changed and full runs and CI. It reads text only, so it needs no timing data.

### 4. Reading the data for a report (not a gate)

- `gx brief health` and `suitehealth` already print durations from the index (`suitehealth/health.go:226-287`). Useful for the nightly slowest-100 list of context item 8 and to pick the low limit; no check hook needed.

## Stability of a timing gate under machine load

What the code does today:

- Limit with large headroom: 20s go, which is far above typical test times, so noise rarely reaches it.
- Load-conditioned re-run: an offender is re-run alone only when `load_avg / NumCPU > 1.5` at the end of the kind (`check/run.go:577-580`, `check/load.go:8-12`), and a pass on re-run turns the failure into a warning. The suite limit only warns under high load (`check/run.go:606`).
- The record keeps `load_start` and `load_end` of the run (`brief/brief.go:251-252`) so a slow run can be told from a loaded one afterwards.
- Self-inflicted load: `gx brief go-test` caps `GOMAXPROCS` and adds `-parallel` only for `./server` (`brief/gotest.go:61-69`), and `scripts/test.sh` runs about 8 steps side by side (`scripts/test.sh:7-9`). Per-test times in a full run are therefore inflated by sibling steps, not only by outside load. The doc note at `docs/specs/slow-tests.md:533` says `./server` takes about twice as long under high machine load.

For a tighter limit (about 2s instead of 20s) the headroom shrinks, so these options fit, in order of preference:

1. Re-run every offender alone, not only under high load, and fail only when the alone-run is still over. The offender list is short, so it is cheap; cap it like `maxRetriedFailures` (10, `check/retry.go:14`) and say so in a warning when the cap is hit. The alone-run is the closest the code gets to the test's own cost. This changes one condition in `rerunUnderLimit` (`check/run.go:578`), and the machinery (narrow args, `Attempt`, `-rerun` kind suffix) is there.
2. Fail only a test far over the limit without the re-run (for example 2x), warn between 1x and 2x. A simple second tier, no extra runs.
3. Use the sum of leaves per package (gate 2) as the tight number, and keep the per-test limit loose. Sums average out the noise of single tests.

A limit "with headroom" alone is not enough at 2s, because a loaded laptop slows a 1s test past 2s (`docs/specs/slow-tests.md:533`).

## Recommendation

- Put timing gates in the `test` kind next to `enforceSlow` and `enforceSuite`, because only there is the index data of the run complete. Put static gates (allowlist can only shrink) in `guards`.
- Pick gate 1 with option 1 above: a lower per-test limit, an exemption file that the guard lets only shrink (merge-base compare like `playwrightguard`), and re-run of every offender alone. Get the person's decision on the exemption list, because the earlier spec ruled it out.
- Add gate 2 only after `Parse` records the package time, and run it in full runs only.
- Do gate 3 for `exec.Command` as a sleepguard clone (AST, exact count per file). Skip the "small or medium" marker unless the person wants it, because it costs a rename or a tag across about 170 files.
- None of this reaches CI, because CI runs `scripts/test.sh` and not `gx check`. If a CI gate is wanted, it needs a step that reads the `-go-test.log` files CI already uploads, or running the same check command in CI.

## Open items

- No timing distribution was measured (no suite run allowed), so the right low limit and the number of tests over it are unknown. Source for that data when a run is allowed: `gx brief health` or the `test_durations` field of the index.
- Cache replay of elapsed times in changed runs is unverified.

## Probe commands

Read-only, no test run. `$WT` is the research worktree.

```sh
WT=/path/to/worktree   # any checkout of commit 0974fd1b3
cd "$WT"
```

```sh
rg -n "enforceSlow|enforceSuite|rerunUnderLimit|retryFailures" check --glob '!*_test.go'
```

```sh
rg -l "exec\.Command" --glob '*_test.go' . --stats -q
```

```sh
rg -l "net\.Listen|httptest\.NewServer|time\.Sleep\(" --glob '*_test.go' . --stats -q
```

```sh
rg -n "t\.start = |t\.duration" "$(go env GOROOT)/src/testing/testing.go"
```
