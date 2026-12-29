# Why the spend-page tests take 31s (load-test-hangs/11)

Read at `6088dd98b`. "Before the fix" means `368ab1479^`.

## Answer

- The 30s is the fixture stop wait in the test harness. It is not slow code.
- The cause is a **zombie server**. Load is not the cause.
- It is **already fixed on main** by `368ab1479` (2026-12-25 12:06, "fix server shutdown races and fixture test failures"). The ticket's sightings are all older than that commit.
- It was a real gx bug, not only a test bug: a restart followed quickly by another restart or a stop could hang.

## The chain

1. The test restarts the web server twice. Each restart runs `gx server restart --continue`, which stops the old server, starts a new one and polls it every 50ms until it answers (`cmd/serverctl/server.go`, `runServerStart`).
2. Before the fix, the helper started the server with `child.Process.Release()` (`git show 368ab1479^:cmd/serverctl/server.go`, `spawnDetached`). So it never reaped its child.
3. The test can see the new server, and end, between two polls of the helper. `Stop` sends SIGTERM to the fixture.
4. The fixture runs `gx server stop` with no time limit (`testutil/gxfixture/shutdown.go`, `if f.restarted`).
5. The server exits. Its parent, the helper, is still alive and does not reap it. It stays a zombie.
6. The helper keeps polling a dead server for `stopTimeout`. `gx server stop` waits in `waitForExit`, and `PidAlive` is true for a zombie. `stopTimeout` is `DefaultMergeStopTimeout` (30s, `server/server.go`) + 15s = 45s.
7. The test harness gives up first, after 30s (`testutil/gxfixture/fixturetest/fixturetest.go`, `WaitExit`), and prints `fixture did not stop on SIGTERM` (now `fixture did not stop`).

## Proof

With only the reap removed again at `6088dd98b` (see Probe commands), one run in 48 failed. The process list at the timeout (paths cut):

```
  PID  PPID STAT ELAPSED COMMAND
71098     1 Ss    00:31  gx server restart --continue
71106 71098 Z     00:30  <defunct>
71110 71019 S     00:30  gx server stop            (71019 = the fixture)
fixture stderr: gxfixture: stopping: received SIGTERM
```

History, from `~/.local/share/gx/brief/index/*.jsonl` (`TestSpendPageFill_SecondRestartRunsNoFill`, `go-test` runs):

| | runs | median load at start |
|---|---|---|
| failed | 70 | 4.5 |
| passed | 134 | 10.3 |

- Failed runs take about 31s, passed runs about 1.1s. There is nothing in between in the logs read.
- The last failure is 2026-12-25 10:10. The fix is 12:06 the same day. The index shows no failure from 2026-12-26 on.
- At `6088dd98b`: 58 runs of the test alone, then 30 runs each of it and the Edge test together, all passed.

Not explained: the logs show a failure rate near 1 in 3 before the fix, and the probe at HEAD showed 1 in 48. The window depends on timing, and I did not find what made it wider then.

## The ticket's options

- Slow server or holder stop: no. The server had exited. Nothing had reaped it.
- Starved under load: no. Failures happen at low load.
- Orphan child holding the pipe: no. The fixture itself had not exited.
- Spend-import loop ignoring cancel: no. No import code is in the stuck set.
- Raise the Stop timeout: would only hide it.

## Related tickets

- `gx:test-health/105` (`TestSpendPageEdge_NotOpenWindowsAndTheNewReading`): **same cause**. It also calls `restartWeb` twice, then `Stop`, and fails with the same message at `spendpageedge_test.go:63`. No such log line is newer than 2026-12-22. It can close with this proof.
- `gx:test-health/108` (`TestSpendPageFill_NewTranscriptIsReadAndOthersAreNot`): **different cause**, still present. It failed with `the new transcript has no checkpoint` (`check/20261213T063948.661764000/test.log`, line 273 then). The server stores the records first and the file checkpoints after (`migrations/claudecollect.go`, `upsertClaudeFiles`), but the test waits for the record count and then reads the checkpoint at once (`spendpagefill_test.go`, the `waitUntil` for `count+1`). Fix in the test: wait for the checkpoint, then assert the count.

## Recommended fix

No product change is needed. Ticket 11 closes with the proof above, plus two small things:

1. **Regression test.** Nothing tests the reap. The flow test catches it rarely. Move the start-and-reap lines of `spawnDetached` into a function that takes the `*exec.Cmd`, and unit test it with `exec.Command("true")`: the channel closes, and `syshealth.PidAlive(pid)` is false. Do not call `spawnDetached` from a test: it re-runs the test binary with `server`, which `servertest.RunSessionProcesses` does not handle.
2. **Better message** (the map's Destination asks for it). In `WaitExit`, on the 30s timeout, send `SIGQUIT` to the fixture and wait for it before killing the group, as `launchProc` already does for a slow start. The stderr cleanup then prints the goroutine stacks, which name the stuck step (`gx server stop` in `shutdown`).

## Probe commands

`W` is a gx worktree at `6088dd98b`.

Clean runs:

```
cd "$W"
gx brief go-test ./testutil/gxfixture/limitsflows -run 'TestSpendPageFill_SecondRestartRunsNoFill$' -count=8
gx brief go-test ./testutil/gxfixture/limitsflows -run 'TestSpendPageFill_SecondRestartRunsNoFill$' -count=50
gx brief go-test ./testutil/gxfixture/limitsflows -run '^(TestSpendPageFill_SecondRestartRunsNoFill|TestSpendPageEdge_NotOpenWindowsAndTheNewReading)$' -count=30
```

Probe edit 1, `cmd/serverctl/server.go`, `spawnDetached`: replace the lines from `exited := make(chan struct{})` to `return exited, nil` with:

```go
return nil, child.Process.Release() // PROBE
```

Probe edit 2, `testutil/gxfixture/fixturetest/fixturetest.go`, `WaitExit`, first lines of the timeout case:

```go
ps, _ := exec.Command("ps", "-axo", "pid,ppid,stat,etime,command").Output() // PROBE
var mine []string
for _, l := range strings.Split(string(ps), "\n") {
	f := strings.Fields(l)
	if strings.Contains(l, r.Root()) || (len(f) > 1 && (f[1] == strconv.Itoa(r.cmd.Process.Pid) || strings.Contains(f[2], "Z"))) || strings.Contains(l, "server stop") || strings.Contains(l, "restart --continue") {
		mine = append(mine, l)
	}
}
t.Logf("PROBE fixture pid %d:\n%s", r.cmd.Process.Pid, strings.Join(mine, "\n"))
```

Then (8 runs passed, the next 40 had the failure), and revert both edits:

```
gx brief go-test ./testutil/gxfixture/limitsflows -run 'TestSpendPageFill_SecondRestartRunsNoFill$' -count=8
gx brief go-test ./testutil/gxfixture/limitsflows -run 'TestSpendPageFill_SecondRestartRunsNoFill$' -count=40
gx brief failures <the run's log> github.com/elentok/gx/testutil/gxfixture/limitsflows.TestSpendPageFill_SecondRestartRunsNoFill
```

History table, run as `python3 -I stats.py`:

```python
import glob, json, os

T = "github.com/elentok/gx/testutil/gxfixture/limitsflows.TestSpendPageFill_SecondRestartRunsNoFill"
rows = {True: [], False: []}
for path in sorted(glob.glob(os.path.expanduser("~/.local/share/gx/brief/index/*.jsonl"))):
    for line in open(path):
        r = json.loads(line)
        if r.get("tool") == "go-test" and T in r.get("tests", []):
            rows[T in r.get("failed", [])].append((r["time"], r.get("load_start", 0)))
for failed, got in rows.items():
    loads = sorted(x[1] for x in got)
    print("fail" if failed else "pass", len(got), "median load", loads[len(loads) // 2], "last", got[-1][0])
```

Log search:

```
rg -o "spendpageedge_test.go:[0-9]+: fixture did not stop on SIGTERM" ~/.local/share/gx/brief ~/.local/share/gx/check --glob '*.log' --sort path
```
