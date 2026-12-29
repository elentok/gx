# The worktree-lock test that "started and never finished" (gx:load-test-hangs/14)

Code read at commit `6088dd98b`. Probes ran on 2026-12-29.

The test is `TestWorktreeRemoval_WaitsForTheWorktreeLockAfterTheMergeDequeuedTheRoot` in `server/merge/mergeflows`.

## Answer

| Question | Answer |
| --- | --- |
| How did the package end? | (a). Cut off by the hang kill of another test. The test had run for 32ms. |
| Which wait held it? | None. It was not stuck. |
| Fix | (c). No change in the test or in gx for this ticket. |
| Research with gx:test-health/116? | (b). This ticket is its own research. 116's hangs were cut-offs too. |

## The run

Check run `20261228T205943`. Its test step log is `~/.local/share/gx/brief/20261228T210004.519118000-go-test.log`. Times are +02:00.

| Time | Event |
| --- | --- |
| 23:00:12.322 | `server.TestJudgeQuestionNotice_RestartAndReadyResultGiveNone` leaves `pause` (`cont`) |
| 23:01:16.678 | `mergeflows` package starts |
| 23:01:17.174 | this test's `run` event |
| 23:01:17.206 | `mergeflows` fails, `0.527s` |
| 23:01:17.217 | `server` fails, `68.28s` |
| appended | `HUNG: TestJudgeQuestionNotice_... ran longer than 1m0s and was killed` |

- The test's last event is `=== RUN`. The next line in the package is its `FAIL` line. There is no panic, no memory or process-cap message and no assertion.
- The kill came 65s after the hung test's `cont`, not 60s. `hangwatch.Watch` checks every `limit/10`, so up to 6s late (`brief/hangwatch/hangwatch.go`).
- The log has no `cut off:` line. That report needs the `HangKill` field, which landed in `949544fac` (2026-12-29 10:21), after this run. Parsing the old log today still says `started and never finished`, because the old log has no such field. The three `TestGoTestParse_Hang*`/`Hung*` tests in `brief/gotest_report_test.go` pass today.
- Ticket 07 found the cause of the hung test (a test bug) and has its own fix.

So ticket 12's belief is confirmed by the logs.

## Recorded runs

Searched: `~/.local/share/gx/brief/` (`go test -json` events) and `~/.local/share/gx/check/`. The oldest log with this test's events is from 2026-12-15. The test is older (`a31da6473`, 2026-10-28). Older runs could not be checked.

- Before this research's own runs: 92 logs where the test started. 91 passed. 1 is this cut-off.
- No `fail` or `skip` event for it, no `HUNG:` for it, and no `worktree_removal_test.go:<line>:` message.
- No stack dump names `holdWorktreeLock` or `rootQueued`.
- Pass times: about 0.9s to 5.0s. Most are under 2s.
- Check logs name it only in run `20261228T205943`.

## Load runs

| Command | Result |
| --- | --- |
| `gx brief go-test ./server/merge/mergeflows -run '^TestWorktreeRemoval_WaitsForTheWorktreeLockAfterTheMergeDequeuedTheRoot$' -count=200 -failfast -timeout 500s` | PASS, 200 tests in 5m8.5s (`20261229T173846.250708000-go-test.log`) |
| `gx brief go-test ./server/merge/mergeflows -count=5 -failfast -timeout 550s` | PASS, 295 tests in 4m16.16s (`20261229T174515.972932000-go-test.log`) |

The machine's load average was about 10 to 11 during the runs (`uptime`, taken once).

## Waits with no bound

These can block with no limit of their own. None has a record of doing so.

| Wait | Where | What would have to go wrong |
| --- | --- | --- |
| `<-acquired` | `worktree_removal_test.go:35` | Another goroutine keeps `worktree.Lock`. No parallel test body runs beside this serial test, so only a goroutine left by an earlier test could. |
| `Queue.Items(context.Background())` in `rootQueued` | `mergefork_test.go:98`; `apiclient.New` sets no client timeout | The server never answers the queue read. That read does not take the worktree lock. |
| `git` through `exec.Command` | `server/servertest/schedfixture.go:117` | `git` never exits. Shared by the whole package. |
| Server stop in cleanup | `server/servertest/start.go:276` (`<-done`), `server/server.go:792` (`Shutdown(context.Background())`), `:931` (`<-w.done`) | A server loop or request never ends. Shared by every `servertest` test. |

The other waits are bounded:

- `QueueEpic`, `WaitForEvent` and `EpicMerge` use the test's 30s context.
- `<-done` in `release` returns once `stop` is closed, which the line before does.
- `settle` gives up after 10s.

If a change made the merge take the worktree lock itself, `EpicMerge` would fail at 30s. The cleanups run last-in first-out, so `release` runs before the server stops. Today the merge puts both lock users on the settle group (`server/merge/epicmerge_root.go:247-248`, `:410`). This is by reading; it was not forced.

The ticket's option (b), `rootQueued` blocked while the lock is held, has no path: `worktree.Lock` is taken only by `PrepareFeature`, `RemoveIterationWorktree`, `commitless.go`, `server/cleanup/write.go` and the merged-worktree removal.

## Recommended fix

**No change.** Close the ticket with the proof above.

- The failure was collateral. Ticket 07's fix removes that kill.
- The message problem is already solved: today's gx reports such a package as `cut off:` and names the hung test (`949544fac`).
- A named timeout on `<-acquired` is not added. It never blocked, and ticket 08's decided change (stacks under `HUNG:`) would name the line if it did.
- Test seam: none needed.

Accept with the two load runs above.

### The commands, run once

| Command | Output |
| --- | --- |
| The two `gx brief go-test` load runs | see [Load runs](#load-runs) |
| `gx brief go-test --help` | `FAIL go-test: exit 2` with the `go test` usage line (it has no help of its own) |
| `gx brief failures <the run's log>` | `2 failed (go-test)`: the hung test, and `started and never finished` for this one (exit 1) |
| `gx brief go-test ./brief -run '^TestGoTestParse_HangKill\|^TestGoTestParse_HungPackage' -count=1` | `PASS go-test: 3 tests in 1 packages in 6.48s` |

## Related: another test holds the same lock in parallel

`TestEpicMerge_RecreatesARemovedFeatureWorktree` (`epicmerge_test.go:360-372`) is `t.Parallel()` and calls `holdWorktreeLock`. The comment on this ticket's test says holding the lock stalls every parallel test that merges or prepares an iteration. The hold there lasts until that test's cleanup, so it is short. No failure was traced to it. It is not this ticket's cause.

## Choices made by the researcher

- No change, not a defensive timeout: the goal asks for a fix of a found cause, and the cause is in another test.
- "gx:test-health/116" no longer exists under that address. It is read as ticket 12 of this map, from the order of the map's chosen list and ticket 12's subject. This is an inference.
- 200 runs of the test and 5 runs of the package were taken as enough proof.
- The unbounded waits shared by all `servertest` tests are listed but not changed here.
- No follow-up was filed: no gx tool misbehaved.

## Probe commands

```sh
R=<worktree of the research branch at 6088dd98b>
B=$HOME/.local/share/gx/brief
C=$HOME/.local/share/gx/check
RUN=$B/20261228T210004.519118000-go-test.log
T=TestWorktreeRemoval_WaitsForTheWorktreeLockAfterTheMergeDequeuedTheRoot
```

The cut-off run:

```sh
rg -n "cut off|HUNG|mergeflows|$T" $C/20261228T205943.074334000/test.log
rg -n '"Time":"2026-12-28T23:01:1[67]' $RUN
rg -n 'JudgeQuestionNotice_RestartAndReadyResultGiveNone"' $RUN
gx brief failures $RUN
```

History (run before the load runs, which add to the counts):

```sh
rg -l '"Action":"run","Package":"github.com/elentok/gx/server/merge/mergeflows","Test":"'$T $B
rg -l '"Action":"pass","Package":"github.com/elentok/gx/server/merge/mergeflows","Test":"'$T $B
rg --no-filename -o '"Action":"pass","Package":"github.com/elentok/gx/server/merge/mergeflows","Test":"'$T'","Elapsed":([0-9.]+)' -r '$1' $B
rg -c "HUNG: TestWorktreeRemoval|worktree_removal_test.go:[0-9]+:" $B $C
rg -l "holdWorktreeLock|mergeflows_test\.\(\*schedFixture\)\.rootQueued" $B $C
```

Load runs:

```sh
gx brief -C $R go-test ./server/merge/mergeflows -run "^$T\$" -count=200 -failfast -timeout 500s
gx brief -C $R go-test ./server/merge/mergeflows -count=5 -failfast -timeout 550s
gx brief -C $R go-test ./brief -run '^TestGoTestParse_HangKill|^TestGoTestParse_HungPackage' -count=1
```
