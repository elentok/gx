# `TestChatSessionsScenario_EachSessionStateAlertLandsInTheCaptureFile` hangs 60s in the full run

Research for `gx:load-test-hangs/03`. Read at commit 6088dd98b on 2026-12-29.

## Answer

- **The hang does not happen any more.** It could not be repeated in 20 runs under a load average of about 20.
- **The cause of the old hang is partly known.** On 2026-11-10 the test could wait 40s to start, plus an unbounded wait for a launch slot, plus 60s for the alerts. That is more than the 60s hang limit. Which of the three was slow is unknown: no log from that run is left.
- **Today all three share one 50s budget.** A slow slot wait or a slow poll prints its own message.
- **One message is still weak.** A slow fixture start prints 40 lines of CPU registers, not the step it was in. Fix that in `testutil/gxfixture/fixturetest`.

## Waits in this test path

The test calls `start` (`webflows/harness_test.go`) and then `waitForParts` (`webflows/chattickets_test.go`).

| wait | limit | inside the 50s budget | message names the step |
| ---- | ----- | --------------------- | ---------------------- |
| launch slot (`acquireLaunchSlot`) | the deadline | yes | yes: "all 4 launch slots stayed busy for …" |
| fixture start (`launchProc`) | min(40s, time left) | yes | **no**: the tail is the register dump |
| alerts (`waitForParts`) | `BudgetLeft()` | yes | yes: missing parts, capture lines, start time |
| cleanup (`Running.Kill`) | 30s, then SIGKILL | no | the failure message is already printed |

- The fixture seeds everything before it prints its output line: `gx afk on`, four sessions, and their settle waits (`sessionWaitTimeout`, 20s each). The 40s start timer bounds all of it.
- `WaitStatus` (90s), `WaitAgentGone` (30s) and `waitWorktreeGone` from ticket 02 are **not** called by this test. Ticket 02 changes nothing here.
- Cleanup is outside the budget. A poll that ends near 50s followed by a slow cleanup (over 10s) would still be marked HUNG. No run shows this: the whole test takes about 2.5s. No change proposed.

## Past failures

- The only report is `gx:chat-interrupt-impl/19` (2026-11-10): HUNG at 60s, then 3 reruns passed in 10 to 11s. It became `gx:follow-ups/224`.
- Fixes since then: `54b13cd72` (2026-11-17, shared budget for the poll) and `0a9e052c4` (2026-11-27, one deadline over slot wait and startup).
- `~/.local/share/gx/check/*.jsonl` never names this test. The records start on 2026-11-29, after the report.
- `~/.local/share/gx/brief/*-go-test.log` holds 139 finished runs of this test from 2026-12-15: 0 failed, median 2.3s, slowest 5.7s.
- One log (`20261228T055724.922130000-go-test.log`) shows the test in the goroutine dump of a package that passed its 9m `-timeout`. That run of the test had a `pause` event and no `cont`, so it was still waiting for a parallel slot. This is not the 60s hang.

## The weak start message

`launchProc` sends SIGQUIT and returns `r.StderrTail(40)`. A Go SIGQUIT dump ends with the register list, so the last 40 lines are almost only registers. Seen in `20261227T203818.038868000-go-test.log`, lines 8 to 48: the message goes from `signal.go:304` straight to `r0 … fault`.

The full dump is logged too (`fixture stderr:`), so the stack can be found by hand several hundred lines further down.

## Recommended fix

In `testutil/gxfixture/fixturetest/fixturetest.go` only:

1. Add `GOTRACEBACK=all` to the fixture's environment in `launchProc`. Without it, a signal that lands in a running goroutine dumps only that goroutine.
2. On a start timeout, put in the message the goroutine blocks of the dump that hold a `main.` frame, in place of the 40-line tail. Fall back to the tail when there is none.

This names the step for every fixture test, with no progress lines to keep up to date in the seeding code.

Test seam: a unit test of the pure function that picks the blocks. Input: a short dump with goroutine blocks and a register list. It must return the `main.` blocks and no register line.

Do not change the 20s or 60s limits, the budget, or the test.

### Proof for closing the test itself

See the runs below. The ticket's acceptance run (`-count=20` under load) passes.

## Load runs

| run | load average (before, after) | result | log |
| --- | ---------------------------- | ------ | --- |
| this test, `-count=20` | 22.2, 21.2 | PASS, 20 tests, 1m17.74s, slowest 2.5s | `~/.local/share/gx/brief/20261229T132423.544641000-go-test.log` |
| whole package, `-count=3` | 19.9, 20.1 | PASS, 381 tests, 8m4.5s; this test 2.5s, 2.3s, 2.4s; slowest in the package 16.5s | `~/.local/share/gx/brief/20261229T132601.812168000-go-test.log` |

The machine has 12 cores. The other load came from work already running on it.

## Claims

| claim | proof |
| ----- | ----- |
| Slot wait and startup end by `began + TestBudget` (50s) | `fixturetest.go`: `Launch`, `launchBy`, `startupWait` |
| `waitForParts` polls only `BudgetLeft()` | `webflows/chattickets_test.go`: `waitForParts`, `pollParts` |
| The hang clock starts at `run` or `cont`, so the `t.Parallel` wait does not count | `brief/hangwatch/hangwatch.go`: `event` |
| The test calls no other wait | `webflows/chattickets_test.go:116-125`, `harness_test.go`: `start` |
| The fixture prints no progress while seeding | `rg 'Fprint(ln\|f)\(os.Stderr'` over `main.go`, `serve.go`, `sessions.go`, `startup.go`: 3 lines, none per step |
| The fixture does not catch SIGQUIT | `gxfixture/lifetime/lifetime.go`: `SignalContext` notifies `os.Interrupt` and `SIGTERM` only |
| `GOTRACEBACK=single` prints one goroutine unless there is no current one | Go 1.27.5 `runtime/extern.go`, the `GOTRACEBACK` comment |
| `gx check` records start 2026-11-29 | first `time` in `~/.local/share/gx/check/gx.jsonl` |

## Probe commands

Run from the worktree root.

```sh
gx brief go-test ./testutil/gxfixture/webflows -run '^TestChatSessionsScenario_EachSessionStateAlertLandsInTheCaptureFile$' -count=20 -v -timeout 600s
gx brief go-test ./testutil/gxfixture/webflows -v -count=3 -timeout 1500s
gx brief go-test ./testutil/gxfixture/fixturetest -run '^TestStderr_' -count=1 -v
rg -m1 -o '"time":"[^"]+"' ~/.local/share/gx/check/gx.jsonl
```

Run times of this test in the brief logs (`elapsed.py`, run with `python3 -I elapsed.py`):

```python
import glob
import json
import os

NAME = "TestChatSessionsScenario_EachSessionStateAlertLandsInTheCaptureFile"

runs = []
for path in glob.glob(os.path.expanduser("~/.local/share/gx/brief/*-go-test.log")):
    with open(path, errors="replace") as f:
        for line in f:
            if NAME not in line:
                continue
            try:
                ev = json.loads(line)
            except ValueError:
                continue
            if ev.get("Test") == NAME and ev.get("Action") in ("pass", "fail"):
                runs.append((ev.get("Elapsed", 0), ev["Action"], os.path.basename(path)))

runs.sort(reverse=True)
print("runs:", len(runs))
print("fails:", [r for r in runs if r[1] == "fail"])
print("over 20s:", sum(1 for r in runs if r[0] > 20))
print("slowest 5:", runs[:5])
if runs:
    print("median:", runs[len(runs) // 2][0])
    print("oldest log:", min(r[2] for r in runs))
```
