# Existing Go test timing data (faster-go-tests/01)

Answered from code and files on disk on 2026-12-15. No test suite was run. Repo commit `0974fd1b3`.
Companion to `docs/research/test-suite-baseline-2026-12-14.md` (untracked in the main checkout).

## Answer in short

- Yes. Every `gx check --full` Go step keeps the raw `go test -json` stream as a `.log` file, and a per-test
  millisecond map in a daily JSONL index. Both stay 14 days.
- Yes. The 2026-12-14 capped run JSON is still on disk, but in a volatile scratchpad (see below).
- At least 13 full-run rounds with Go step wall times sit in the index (Dec 8-14), and the per-round step times
  also sit in `check/<run>/test.log` for 30 days. A ranking needs no new benchmark run.

## Where the data is kept

The Go steps of `scripts/test.sh` run through `gx brief go-test`
(`scripts/test.sh:101-107`: `race`, `go`, `server`, then `burst` alone). `gx brief go-test` adds `-json`
(`brief/gotest.go:52-53`) and writes everything to a log.

### 1. Raw `go test -json` stream: `~/.local/share/gx/brief/<UTC start>-go-test.log`

- Shape: one JSON event per line (`Time`, `Action`, `Package`, `Test`, `Output`, `Elapsed`). Example:
  `~/.local/share/gx/brief/20261214T140154.400688000-go-test.log` starts with `{"Time":...,"Action":"start","Package":"github.com/elentok/gx"}`.
  The file is created in `brief/brief.go:355` (`createLog`), named by `brief/brief.go:727`.
- It is the plain `-json` stream, so `Elapsed` has 10 ms resolution and holds subtests, package-level pass/fail
  events (package wall time) and all `output` lines.
- Size: about 14.7 MB for the `go` step of a full run. 18,417 `*-go-test.log` files and 3.4 GB are in `brief/` now.
- Retention: `brief.Retention = 14 * 24h` (`brief/sweep.go:11`), by file mtime, for `.log` and `.json` files
  (`brief/sweep.go:36`). Oldest log today is `20261201T012515...`.
- One full run writes several logs (separate processes, `scripts/test.sh:101-107`):
  - `go` step: all packages except `./server/...`, the race packages and the burst test. The `-skip` pattern in its args marks it.
  - `server` step: args are exactly `-timeout=10m -count=1 ./server/...`.
  - `race` step: five PTY-runner packages under `-race`.
  - `burst` step: `TestProcessBurstUnderDefaultLimitsIsNotKilledAndTheTicketFinishes` alone.
  - `kind=test-rerun` entries: one failing test re-run alone (1 unit each).
  To rank the whole suite, read the `go` log and the `server` log of the same `check_run`.
- Example numbers for run `20261214T140126` (clean pass, branch `spend-stats-gateway-period-impl-item-19`),
  `go` step log only: 8,290 top-level tests, 2,369 s summed test time, 435 tests of 1 s or more. Slowest:
  `webflows TestDeliverCards` 47.1 s, `cmd/tickets TestExecute_TicketsSet_FinishGuard` 37.2 s,
  `loginflows TestClaudeLogin_AgentFailFailsOnlyTheAgentsTurns` 25.8 s. Slowest package times:
  `designflows` 253 s, `limitsflows` 244 s, `webflows` 239 s, `gxfixture` 152 s.

### 2. Per-test durations in the index: `~/.local/share/gx/brief/index/<YYYY-MM-DD>.jsonl`

- `IndexEntry.TestDurations` (`brief/brief.go:262-263`), key `"<package>.<Test>"` to milliseconds, for example
  `github.com/elentok/gx/testutil/gxfixture.TestBgProgress_NoEnd: 20340`. Built in `brief/gotest.go:227-246` from
  each `pass`/`fail` event's `Elapsed`, rounded to ms.
- Parents of subtests are deleted from the map (`brief/gotest.go:244-246`), so it holds leaf subtests plus
  tests without subtests. This differs from the baseline note, which used top-level tests only. Sum per
  package from the index will not equal the baseline numbers.
- Other entry fields: `time`, `tool`, `args`, `exit`, `units`, `duration_ms` (the step's wall time), `log` (path of
  the raw stream), `branch`, `check_run`, `check_kind` (`test` or `test-rerun`), `failed`, `load_start/end`,
  `procs_start/end` (`brief/brief.go:236-265`). Old lines lack `test_durations`.
- Retention: one file per UTC day, "old lines go away by deleting files" (`brief/index.go:17`), swept by
  `sweepIndex(logDir, cutoff)` with the same 14 days (`brief/sweep.go:43`). Today the index holds Dec 7 to Dec 15
  (about 310 MB), not Dec 1, so a manual or earlier cleanup removed the first week; do not count on exactly 14 days.
- The index is read line by line with `brief.ScanIndex(dataDir, contains, fn)` (`brief/index.go:120`).
  Lines are large (the `args` field lists every package), so `jq` over a 80 MB day file is slow-ish but fine.

### 3. Per-round step wall times: `~/.local/share/gx/check/<run id>/test.log`

- Each `gx check` run has a directory (`summary.txt`, `test.log`, ...). The `test.log` of a `--full` run ends with the
  `scripts/test.sh` summary: `PASS|FAIL <step> <seconds>s` for `race`, `go`, `server`, `web`, `e2e`, `burst`.
  `summary.txt` has the check wall time (`test 1593.18s`) and the "slow test ... took Ns, over the 20s limit" warnings.
- Retention: `check.Retention = 30 * 24h` (`check/record.go:22`, `sweepRunDirs` at `check/record.go:300`). The oldest
  directory is `20261114T231805`, 4,767 directories exist.
- The run id equals the index `check_run`, so the directory links to the `go-test.log` files.
- No per-test times here, only step times and slow-test warnings. Use it for wall times and to find the `check_run`.

### 4. Not kept

- CI uploads no Go `-json` output (`docs/research/test-failure-data.md:130`, row at line 251).
- `scheduled full test runs` code paths: only `check/run.go` mentions the term (line 361 `fallback`, line 599
  `enforceSuite`). No separate store of per-test times exists. `~/.local/state/gx/schedules/state.json` holds only
  schedule on/off state and baselines. `gx check` records are the store.

## Is the 2026-12-14 capped-run JSON still on disk?

Yes, with a caveat.

- `/private/tmp/claude-501/s/500964183788/scratchpad/gotest.json`, 25,686,693 bytes, mtime Dec 14 17:47. Beside it:
  `rerun-._cmd_ticketsflow.json`, `rerun-._server_limits_tokenpolltests.json`, `rerun-._server_sched_loginflows.json`,
  `rerun-._server_sessions_askflows.json`, `rerun-._testutil_gxfixture.json`, `gotest.err` (empty) and `extracts/`.
- A `jq` over it gives 12,965 top-level tests, 9,437 s summed, 2,253 tests of 1 s or more. This matches the
  baseline note (12,965 / about 9,400 s / 2,253).
- Chat `504b8d` (`~/.local/share/gx/sessions/504b8d/`) holds `raw.log`, `meta.json`, `holder.log` only, not the JSON.
  The JSON is not in the repo and not in the brief index (it was started by hand, not by `gx brief`).
- Risk: `/private/tmp` is cleared by routine cleanup and reboot. The brief sweep does not cover it. Copy the file
  to a durable place before the cleanup starts (the file is 25 MB, too big to commit on this branch).

## Recent full runs and their Go step wall times

Index entries with more than 5,000 test durations. A round has up to three parallel entries; the table gives `go`
(all packages except `./server/...`) and `server` (`./server/...`) step wall time in seconds, from `duration_ms` in the
index and the `PASS/FAIL` lines of `check/<run>/test.log`. Times are index `time` (end of run, local UTC+2). Log
start times are two hours earlier in the log file name. `exit 1` often means one flaky test, not a hang.

| Round (`check_run` or branch) | go s | server s | Result |
| --- | --- | --- | --- |
| Dec 14 `20261214T205240` cost-popover item 20 | 1996 | 2048 | fail (load, 35 min) |
| Dec 14 `20261214T185437` scheduled-full-test-runs item 23 | 1895 | 2000 | fail |
| Dec 14 `20261214T140126` spend-stats-gateway-period item 19 | 1139 | 1134 | pass |
| Dec 14 `20261214T130934` scheduled-full-test-runs item 16 | 1101 | 1127 | pass (e2e failed) |
| Dec 14 main, log `20261214T074404` | 1176 | 1197 | fail |
| Dec 13 `20261213T182429` env-vars item 30 | 1123 | 1209 | pass |
| Dec 13 `20261213T175438` stats-sections item 14b | 963 | 1070 | server failed |
| Dec 13 `20261213T155539` stats-sections item 14 | 1109 | 1160 | pass |
| Dec 13 main, log `20261213T114543` | 749 | 720 | pass |
| Dec 13 `20261213T073240` hourly-spend item 16 | 848 | 914 | pass |
| Dec 12 `20261212T195614` hourly-spend impl-1 | 899 | 951 | pass |
| Dec 8-12 (about 14 rounds) | 726-899 | 757-951 | mixed |

Other facts:

- Wall times drift up as the suite grows: 726-900 s on Dec 8-12, 750-1,100 s on Dec 13, 1,100-1,200 s on Dec 14,
  and double that when the machine is loaded (Dec 14 evening, with the capped baseline run on the same machine).
  Test counts per `go` entry rose from 11,581 to 12,166.
- A full round has more than the Go steps: web (vitest) 1,081-2,814 s and e2e 1,017-1,535 s on Dec 13-14, so the
  Go steps are not always the longest step of the round. `web` was longer than `go` in 6 of 7 recorded rounds above.
- The prune commit `1a3c2f0af` (30 duplicate slow fixture tests) and `0974fd1b3` landed after most of these
  rounds. Rounds from Dec 14 afternoon and later have a different test set than a fresh run. The 2026-12-14 baseline
  was made at `d922b9b3`, before the prune.
- Dec 15 `20261214T231928` (starred-sidebar item 08): only a partial `go` entry (214 args, 11,389 durations,
  2,618 s). Many `test-rerun` entries (1 unit) of 340-420 s each follow it. A rerun entry's `duration_ms` is
  wall time of the single re-run, not the test's own elapsed time; use `test_durations` for the test time.

## What this means for ranking slow tests

- The best ready source is the set of `go-test.log` files of clean full runs (not failed or loaded ones), for
  example the Dec 14 `20261214T140126` `go` and `server` logs. They carry `Elapsed` for every test and package, so
  ranking by test and by package needs no new run.
- To avoid load noise, take the minimum (or median) of a test's `Elapsed` across several passing full runs. The
  index `test_durations` is cheaper to read than the raw logs for this and gives each run in one line.
- The baseline JSON adds two things the brief logs lack: a capped `-p 3 -parallel 4` run and the five alone-reruns.
- Known gaps: the index drops parent tests of subtests, so top-level time of a test that has subtests is
  not in the index (read the raw log for it); load makes a single run's times unreliable (the same test took 21 s
  loaded and under 20 s alone); the index and logs are a 14-day window.

## Probe commands

```sh
S=<scratchpad dir>            # any writable temp dir
B=$HOME/.local/share/gx/brief
C=$HOME/.local/share/gx/check

# 1. Full-run entries (more than 5,000 durations) with wall time, in seconds, and the log path
jq -c 'select(.tool=="go-test" and (.test_durations|length)>5000) | [.time, .exit, (.duration_ms/1000|floor), (.test_durations|length), .check_kind, .branch, (.args|length), .log]' \
  $B/index/2026-12-13.jsonl $B/index/2026-12-14.jsonl

# 2. Step wall times of chosen full runs
rg -N --with-filename "^(PASS|FAIL) +(go|server|race|burst|e2e|web) " $C/20261214T140126.367172000/test.log

# 3. Verify the capped-run JSON still exists and matches the baseline (read-only)
jq -s '[.[]|select((.Action=="pass" or .Action=="fail") and .Test!=null and (.Test|contains("/")|not))] | {n:length, sum:(map(.Elapsed)|add), ge1:(map(select(.Elapsed>=1))|length)}' \
  /private/tmp/claude-501/s/500964183788/scratchpad/gotest.json

# 4. Slowest tests and packages of one raw log
LOG=$B/20261214T140154.400688000-go-test.log
jq -s '[.[]|select((.Action=="pass" or .Action=="fail") and .Test!=null and (.Test|contains("/")|not))] | {n:length, sum:(map(.Elapsed)|add), ge1:(map(select(.Elapsed>=1))|length), top:(sort_by(-.Elapsed)|.[0:5]|map([.Elapsed,.Package,.Test]))}' $LOG
jq -s '[.[]|select((.Action=="pass" or .Action=="fail") and .Test==null and .Elapsed!=null)]|{pk:length, top:(sort_by(-.Elapsed)|.[0:6]|map([.Elapsed,.Package]))}' $LOG

# 5. Index key shape and top durations of one entry
jq -c 'select(.tool=="go-test" and (.test_durations|length)>5000) | .test_durations | to_entries | sort_by(-.value) | .[0:3]' $B/index/2026-12-14.jsonl | head -2

# 6. Retention facts
ls $B/index; ls $B | rg -c "go-test.log$"; ls $C | head -1
```
