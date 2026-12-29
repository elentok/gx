# summary-notes fixture printed no output line within 40s

Research for gx:load-test-hangs/06. Code read at commit 6088dd98b unless another commit is named.
Probes ran on 2026-12-29 on a 12-core Mac, load average 6 to 15, go 1.27.5.

## Answer

- **Which step hung:** unknown, and the evidence that could tell is gone.
- **Shared state or load:** no shared state was found. "Load only" is not proven either.
- **Should the fixture report the step:** yes, and ticket 03's message fix already does it.
- **Recommendation:** close 06 with no change of its own. No new wait, no higher limit, no progress
  line per step.

## The failure

- One failed subtest in the whole run: `summary-notes`, 40.01s. Commit baff90a14, go 1.27.4, load
  13.56 at the start of the check and 2.21 at the end. Sources:
  `~/.local/share/gx/check/20261202T065204.783740000/test.log` (lines 9 to 18 and 408) and the run's
  record in `~/.local/share/gx/check/gx.jsonl`.
- The check log keeps only the first 3 lines of the 40-line stderr tail. They are runtime garbage
  collector frames and name no fixture step (`test.log` lines 13 to 15).
- The full dump was in `~/.local/share/gx/brief/20261202T065220.813565000-go-test.log`. That file no
  longer exists (`fd -H -I '20261202T0' ~/.local/share/gx/brief` printed nothing).
- The message says the fixture had the full 40s. `startupWait` cuts the 40s when the slot wait was
  longer than 10s (`fixturetest.go`, the same at baff90a14), so the launch-slot wait is not what
  stalled.

## What did not reproduce it

| Run | Result | `summary-notes` time | Brief log (`~/.local/share/gx/brief/`) |
| --- | --- | --- | --- |
| Acceptance run, `-count=20` | passed, 50s | 0.29s to 2.06s | `20261229T142359.929305000-go-test.log` |
| Parent test, all 15 scenarios, `-count=10` | passed, 1m25s | 0.33s to 0.50s | `20261229T142457.378063000-go-test.log` |
| Whole `designflows` package, `-count=3` | 1 other test failed, 7m59s | 0.40s to 1.18s | `20261229T142649.615284000-go-test.log` |

- The kept brief logs held at least 156 passing results for this subtest and no `"Action":"fail"`
  line for it.
- The whole subtest, start and stop, takes 0.3s to 2s. So 40s is far outside normal slowness.

## Package run

`summary-notes` passed all three times. One other test failed once:
`TestKeepCleanupScenario_MergingTheEpicRemovesALeftoverIterationWorktree`, at
`keepworktree_test.go:102`, with `git worktree list: exit status 128` and
`fatal: failed to read .git/worktrees/keep-epic-item-01/commondir`. It is not part of ticket 06.
Likely cause, read from code and not probed: the test helper `worktrees` runs `git worktree list` once,
while the fixture's own `git` helper retries on this half-written entry (`seed.go`,
`halfWrittenWorktree`).

## Shared state checked

- **Launch slots** (`$TMPDIR/gx-fixture-launch`): shared by all test binaries, but waited for before
  the fixture process starts (`launchBy`). Not the stall, see "The failure".
- **`freePort` race:** real in code. The port is picked before seeding and bound later by the server
  (`main.go`, `scenarios.go`, `server/web/web.go` `Bind`). A lost race does not hang: the probe with
  a taken port ended after 31s with `server gave no web URL and Setup code within 30s`. It would
  look like this failure only if seeding plus cleanup added more than 9s. The message does not say
  that the bind failed.
- **Git config:** the fixture sets `GIT_CONFIG_GLOBAL` to the null device (`env.go`). The system
  config holds only `credential.helper=osxkeychain` (`git config --system --list --show-origin`).
- **Files and sockets:** each fixture has its own root, `HOME`, XDG dirs, store and server socket
  (`env.go`, `main.go`).

## Where a silent stall is still possible

These steps of `summary-notes` have no time limit of their own:

- the git commands that build the repo and the store (`seed.go` `git`, `migrate.go` `commitStore`);
- `gx server queue add` (`serve.go` `queueAdd`, `coreseed.RunGx`);
- API reads over the server socket: `Handshake`, `Web.Info` and `output.LivePages`.
  `apiclient.New` sets no client timeout, and the fixture's context has no deadline. So the 30s
  `readyLimit` does not end a request that the server accepts and never answers.

So a stall inside this fixture's own server is possible. Nothing shows that it happened.

## Start path since baff90a14

- `git diff baff90a14 6088dd98b -- testutil/gxfixture/serve.go testutil/gxfixture/startup.go` shows
  refactors (`cli` to `coreseed.RunGx`, `binary` to `fakebin.Build`) and new steps for other
  scenarios.
- New for every scenario: a fake `security` on `PATH` and `serverenv.Write`.
- No change was found that targets this stall. The 40s start limit and the 50s budget were already
  there at baff90a14.
- Go moved from 1.27.4 to 1.27.5 (stack paths in the logs).

## Is ticket 03's message enough

Yes, for naming the step. Probe: a fake `gx` that stalls on `server queue add`, then SIGQUIT with
`GOTRACEBACK=all`, as 03 decided.

- The dump was 573 lines. Its last 40 lines, which the message prints today, are registers only.
- The `goroutine 1` block held `coreseed.RunGx`, `main.(*fixture).queueAdd`, `queueAll`,
  `seedAfterStart` and `main.run`. So a filter on `main.` blocks names the stuck step.
- It names the fixture's step, not why the server did not answer. The server is not dumped, and the
  fixture's root is removed when it exits cleanly. A SIGQUIT kill skips that removal.

One limit, seen in a real log: the start error is printed only after the deferred cleanup ends
(`main.go`: `run` returns, then `main` prints). In
`~/.local/share/gx/brief/20261227T203818.038868000-go-test.log` (lines 96 to 107,
`TestComposerStates_CoreStates`) the fixture was in `main.removeAll` under `runtime.deferreturn` when
the 40s ran out. So the start had already failed, and its error never reached the log.

Optional small addition, not needed to close 06: print the start error before the cleanup runs. The
full `fixture stderr:` log would then hold the cause even when cleanup is slow. 03's `main.` filter
would drop that line from the short message, unless it also keeps `gxfixture:` lines.

## Choices made by the researcher

- The stall step in the probe is `server queue add`, chosen because it is the only step after server
  start that `summary-notes` asks for.
- No extra CPU load was added. The machine's load was already 6 to 15 and the package run adds its
  own.
- No follow-up was filed: nothing showed a gx tool misbehaving.

## Probe commands

Setup, from the repo root of the research worktree. `$S` is any scratch directory.

```sh
S=<scratch dir>
scripts/proc-cap go build -tags gxfixture -o $S/lth06-bin/ . ./testutil/gxfixture \
  ./testutil/agentfake/cmd/fakeclaude ./testutil/ghfake/cmd/gh ./testutil/claudefake/cmd/security
```

Test runs:

```sh
gx brief go-test ./testutil/gxfixture/designflows -run '^TestRecoveryScenarios_EachStartsAndPrintsItsJSON$/^summary-notes$' -count=20
gx brief go-test ./testutil/gxfixture/designflows -run '^TestRecoveryScenarios_EachStartsAndPrintsItsJSON$' -count=10
gx brief go-test ./testutil/gxfixture/designflows -count=3 -timeout 1200s
gx brief go-test ./testutil/gxfixture/fixturetest -run '^TestStderr_' -count=1 -v
```

The last one printed `PASS go-test: 4 tests in 1 packages in 27.84s`.

`$S/lth06-probe/holdport.py`:

```python
"""Hold one loopback port for at most 100 seconds, then exit."""
import socket
import sys
import time

s = socket.socket()
s.bind(("127.0.0.1", int(sys.argv[1])))
s.listen()
print("holding", sys.argv[1], flush=True)
time.sleep(100)
```

`$S/lth06-probe/portrace.sh`:

```bash
#!/usr/bin/env bash
# Usage: portrace.sh SCRATCH
# Occupies the fixture's web port, starts summary-notes on it and prints what
# the fixture reports and how long it took.
set -uo pipefail
s=$1
bin=$s/lth06-bin
port=47931
python3 -I "$s/lth06-probe/holdport.py" "$port" &
holder=$!
sleep 1
start=$(date +%s)
timeout 70 "$bin/gxfixture" --gx "$bin/gx" --fakeclaude "$bin/fakeclaude" --fakegh "$bin/gh" \
	--fakesecurity "$bin/security" --config "server.web.listen=127.0.0.1:$port" summary-notes >"$s/lth06-probe/portrace.out" 2>"$s/lth06-probe/portrace.err"
echo "exit $? after $(($(date +%s) - start))s"
kill "$holder"
```

`$S/lth06-probe/slowgx.sh`:

```bash
#!/usr/bin/env bash
# A gx that stalls on `server queue add`, to stand for a stuck start step.
# PROBE_REAL_GX names the real binary (the fixture drops GX_ variables).
if [ "${1:-} ${2:-} ${3:-}" = "server queue add" ]; then
	exec sleep 20
fi
exec "$PROBE_REAL_GX" "$@"
```

`$S/lth06-probe/stall.sh`:

```bash
#!/usr/bin/env bash
# Usage: stall.sh SCRATCH
# Stalls summary-notes at the queue step, sends SIGQUIT as fixturetest does and
# leaves the dump in stall.err.
set -uo pipefail
s=$1
bin=$s/lth06-bin
export PROBE_REAL_GX=$bin/gx
chmod +x "$s/lth06-probe/slowgx.sh"
GOTRACEBACK=all "$bin/gxfixture" --gx "$s/lth06-probe/slowgx.sh" --fakeclaude "$bin/fakeclaude" --fakegh "$bin/gh" \
	--fakesecurity "$bin/security" summary-notes >"$s/lth06-probe/stall.out" 2>"$s/lth06-probe/stall.err" &
fixture=$!
sleep 12
kill -QUIT "$fixture"
wait "$fixture"
echo "exit $?"
```

Run them:

```sh
scripts/proc-cap bash $S/lth06-probe/portrace.sh $S   # printed: exit 1 after 31s
scripts/proc-cap bash $S/lth06-probe/stall.sh $S      # printed: exit 2
rg -n 'main\.' $S/lth06-probe/stall.err
```
