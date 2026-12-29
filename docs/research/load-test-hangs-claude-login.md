# Claude-login fixture start under load (gx:load-test-hangs/09)

Read and measured at commit 6088dd98b, on 2026-12-29, go 1.27.5, 12 cores.
The load average was 9 to 18 during every run, from other work on the machine.
There is no idle-machine measurement.

## Short answer

- **The costliest start phase is a `go build` of the fake Codex.** It takes 2 to
  3 s of a 4.5 to 6 s start. `fixturetest` builds that binary already, but never
  passes it to the fixture.
- **The `no output line: EOF` failure has a second cause: a race in the
  fixture's Codex session seeding.** It was repeated with a probe.
- **The two 40 s failures of 2026-12-06 could not be repeated.** Their full log
  is gone. One of the two tests was deleted on 2026-12-15.
- **Fix both causes in the fixture.** No new shape, no shared fixture, no new
  cap and no timer change.

## The three reported failures

### NoSubscriptionShapeShowsNoLogin, 24.7 s, "no output line: EOF"

The fixture exited on its own. Its stderr says
`session in demo: session b3680c never reached Unread`
(`gx brief failures ~/.local/share/gx/brief/20261228T233544.969369000-go-test.log
github.com/elentok/gx/testutil/gxfixture/loginflows.TestClaudeLogin_NoSubscriptionShapeShowsNoLogin`).
The `EOF` is only the closed stdout.

- The stuck session is the Codex chat: its agent dir holds `codex-session.json`,
  which only Codex writes (`harness/codex.go`).
- The 24.7 s is the 20 s `sessionWaitTimeout` (`testutil/gxfixture/sessions.go`)
  plus the normal start.

How the race works:

1. `settleSession` waits only until the chat shows the prompt, then sends
   `ActionUsage` and `ActionFinish` (`testutil/gxfixture/sessions.go`). It does
   not wait for the server to show `Working`.
2. The chat is read from the rollout file. The status goes another way: the fake
   prints it to the terminal, the holder reads it, and the holder's watch loop
   sends it on (`nativerunner/holder/holdersock.go`, `watch`).
3. A slow holder can see `working` and the finished turn in one read. The server
   then sees `Starting` to `Idle`.
4. `raisesUnread` returns false for `Starting` to `Idle`
   (`server/sessions/sessionwatch.go`). The Codex watcher has no missed-turn
   count (only `harness/claudepid.go` has `MissedTurns`).
5. The session has `Read: true`, so the fixture waits for an Unread that never
   comes.

Probe results (see Probe commands):

| `gx` build | fixture | result |
| --- | --- | --- |
| holder never sends Codex `Working` | unchanged | failed at 21.6 s, "never reached Unread" |
| holder reads Codex changes 1 s late | unchanged | failed at 22.3 s, "never reached Unread" |
| holder reads Codex changes 1 s late | waits for `Working` before `Finish` | started in 4.9 s |

The race did not happen by chance in 114 direct starts and 96 package starts
with the session seeding unchanged. The probes show that the mechanism gives the exact
message. They do not show how often a real loaded run hits it.

### EndingShapeWarnsBeforeTheEnd (41.5 s) and BlockedShapes/logged-out (40.1 s)

Check run `20261206T160035.989727000`, head `e4a2d7a2`, load 11 at the start and
17 at the end (`~/.local/share/gx/check/gx.jsonl`). Both fixtures printed no
output line within 40 s.

- The brief log `20261206T160058.315265000-go-test.log` no longer exists. The
  check's `test.log` keeps only the last frames of one goroutine, in `os/exec`.
  **The stuck step is unknown.**
- The `go build` above was part of the start then too (no `--fakecodex` in
  `fixturetest` at `e4a2d7a2`). It does not by itself explain 40 s: the worst
  build measured here took 5.4 s.
- `EndingShapeWarnsBeforeTheEnd` was deleted in `f2e692fc7` (2026-12-15). The
  `ending` shape is still used by `webui/e2e/claude-login.e2e.ts`.
- `BlockedShapes/logged-out` passed in every run here (3 before and 3 after the
  change).

Ticket 03 already makes a start timeout print the stuck stacks, so a new case
will name its step.

## Start phases

Median and maximum per start, in ms.

| Phase | 6 starts, one at a time | 24 starts, 4 at once | 30 starts, 10 at once | package run (48 starts) |
| --- | --- | --- | --- | --- |
| install binaries (`go build` of fake Codex) | 2272 / 3809 | 2705 / 4677 | 2982 / 3729 | 2153 / 5366 |
| chat capture and push service | 14 / 29 | 11 / 93 | 14 / 21 | under 100 |
| write the store | 175 / 1168 | 173 / 631 | 176 / 357 | 143 / 1285 |
| server ready and web login | 195 / 244 | 198 / 507 | 243 / 525 | 192 / 260 |
| create 3 sessions | 130 / 351 | 174 / 260 | 292 / 514 | 163 / 306 |
| settle 3 sessions | 729 / 825 | 832 / 847 | 835 / 964 | 830 / 1038 |
| queue | 42 / 61 | 60 / 95 | 64 / 307 | 50 / 225 |
| design session | 754 / 928 | 824 / 992 | 998 / 1155 | 856 / 1146 |
| **whole start** | **4414 / 7861** | **4966 / 7084** | **5773 / 6731** | **4534 / 7450** |

"Whole start" is the time to the output line. In the package run it is measured
inside the fixture, without the launch-slot wait.

## Effect of passing the prebuilt fake Codex

| Run | before (median / max) | after (median / max) |
| --- | --- | --- |
| 24 starts, 4 at once | 4966 / 7084 ms | 2394 / 2573 ms |
| 30 starts, 10 at once | 5773 / 6731 ms | 2692 / 2986 ms |
| fixture starts in the package run | 4534 / 7450 ms | 1990 / 3215 ms |
| package, `-count=3`, 54 tests | 3m32s | 2m12s |
| slowest test: AgentFail | 16.0 s | 14.4 s |
| TurnUnderALogout | 16.1 s | 13.7 s |
| TurnUnderAPIOK | 9.1 s | 5.4 s |

Both package runs passed all 54 tests.

## Who else pays

- Every test in `loginflows` that starts `claude-login`, in every shape: the
  scenario sets `Codex: true` (`testutil/gxfixture/spec/claudelogin.go`).
- Every other fixture test whose scenario sets `Codex: true` (`rg 'Codex:\s+true|\.Codex = true' testutil/gxfixture`
  finds them in `spec`, `catalog` and `bgtx`). The exceptions are the tests in
  `webflows` that pass `--fakecodex` themselves.
- Playwright passes `--fakecodex` or `--hide-codex` (`webui/e2e/fixture.ts`).
  With `--hide-codex`, a Codex scenario still builds.
- The Codex race can hit any scenario with a seeded Codex session that has a
  prompt, and `Read: true` or another wait for Unread.
- `loginflows` tests `AgentFailFailsOnlyTheAgentsTurns` (7 slow failures since
  2026-12-15) and `TurnUnderALogoutEndsOnALoginError` (5) are the usual slow
  ones (`gx.jsonl`). They are ticket 10's subject. This fix saves them 1.6 to
  2.4 s each, which may not be enough under a full `gx check`.

## Recommendation

1. **Pass the prebuilt fake Codex.** Add a `gxfixture` flag that names a fake
   Codex to use only when the scenario needs Codex (for example
   `--prebuilt-fakecodex`), and pass `FakeCodexBin` in it from
   `fixturetest.launchProc`. In `installBinaries` (`startup.go`) it replaces the
   build. About 5 lines, plus usage text.
   - Do not just pass `--fakecodex` always: it puts `codex` on PATH in every
     scenario, so "host without Codex" scenarios would change
     (`startup.go`, `webflows/defaultharness_test.go`).
2. **Wait for `Working` before `Finish`** in `settleSession` (`sessions.go`),
   with the existing `waitFor`. About 5 lines. This is the change the third
   probe ran.
3. **Name the session** in the seeding error: `seedSessions` says only
   `session in demo`. Add the session's name (`codex-chat`).

The 20 s and 60 s limits, `startTimeout` and `TestBudget` stay. Nothing here
asks for a higher value.

The options of the ticket, after fix 1:

- **(a) A light shape.** Sessions and design are about 1.7 s of a 2.4 s start,
  so it could save that much. It needs a second scenario body to keep in step,
  and `BlockedShapes` still needs the queue and a Codex agent. Not now.
- **(b) Share one fixture per shape.** Saves nothing for `no-subscription` or
  `locked`: one test uses each. The `ok` tests change the fixture's state.
- **(c) Cap `claude-login` starts.** `fixturetest` already allows 4 starts
  machine-wide, and the wait counts against the 50 s budget. A lower cap makes
  that wait longer.

Not checked: fix 2 was run only on the `claude-login` `ok` shape. The
implementer should run the other Codex scenarios.

## Claims

- `launchProc` passes `--gx`, `--fakeclaude`, `--fakegh` and `--fakesecurity`,
  not `--fakecodex`, though `prepareBinaries` builds `FakeCodexBin`
  (`testutil/gxfixture/fixturetest/fixturetest.go`).
- With no `--fakecodex`, a Codex scenario runs `go build` for it during the
  start (`testutil/gxfixture/startup.go`, `installBinaries`;
  `fakebin/fakebin.go`, `Build`).
- That build is the costliest phase, median 2.2 to 3.0 s (probe, table above).
- Passing the binary halves the start and cuts the package run from 3m32s to
  2m12s (probe).
- The EOF failure is the fixture exiting on `never reached Unread` for a Codex
  session (brief log of run `20261228T233514.277966000`).
- `settleSession` sends `Finish` without waiting for `Working`
  (`sessions.go`), and `Starting` to `Idle` raises no Unread
  (`server/sessions/sessionwatch.go`).
- A late holder read reproduces that failure, and waiting for `Working` removes
  it (probe).
- The 2026-12-06 failures: cause unknown, log gone, `logged-out` not repeated,
  `ending` test deleted in `f2e692fc7`.
- Since 2026-12-15, `gx.jsonl` records one failure of
  `NoSubscriptionShapeShowsNoLogin` and none of the other two named tests.

## Probe commands

Set these first. `WT` is a checkout of 6088dd98b that may be changed.

```sh
WT=/path/to/checkout
R=/path/to/scratch
mkdir -p "$R/bin" "$R/overlay"
```

### Temporary timing in the fixture (not committed)

`$WT/testutil/gxfixture/zz_timing.go`:

```go
package main

import (
	"fmt"
	"os"
	"sync"
	"time"
)

var (
	timingStart = time.Now()
	timingMu    sync.Mutex
	timingLast  = time.Now()
)

// phase appends "pid name step_ms total_ms" to $GXF_TIMING.
func phase(format string, args ...any) {
	path := os.Getenv("GXF_TIMING")
	if path == "" {
		return
	}
	timingMu.Lock()
	defer timingMu.Unlock()
	now := time.Now()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%d %s %d %d\n", os.Getpid(), fmt.Sprintf(format, args...), now.Sub(timingLast).Milliseconds(), now.Sub(timingStart).Milliseconds())
	timingLast = now
}
```

Call `phase(name)` after each of these steps:

- `main.go`, `run`: `claim-root:<shape>` (before `installBinaries`),
  `install-binaries`, `capture-and-push-services`, `prepare-store`,
  `seed-before-start`, `server-ready-and-web-login`, `printing-output`.
- `serve.go`, `seedAfterStart`: `pre-session-seeding`, `sessions-done`,
  `queue-after-sessions`, `designs`, `block-login`, `queue-after-block`.
- `sessions.go`, `seedSessions`: `create:<name>` and `settled:<name>`.

### Direct starts

`$R/build.sh`:

```bash
#!/usr/bin/env bash
# usage: build.sh WORKTREE BINDIR
set -euo pipefail
cd "$1"
for pair in gx:. gxfixture:./testutil/gxfixture claude:./testutil/agentfake/cmd/fakeclaude \
	codex:./testutil/agentfake/cmd/fakecodex gh:./testutil/ghfake/cmd/gh \
	security:./testutil/claudefake/cmd/security; do
	go build -tags gxfixture -o "$2/${pair%%:*}" "${pair#*:}"
done
```

`$R/start.sh`:

```bash
#!/usr/bin/env bash
# Start the claude-login fixture N times, PAR at once; stop each one as soon as
# it prints its output line. usage: start.sh BINDIR OUTDIR SHAPE N PAR
set -euo pipefail
bin=$1 out=$2 shape=$3 n=$4 par=$5
mkdir -p "$out"
one() {
	local i=$1 fifo="$out/$shape-$1.fifo" t0 t1 line pid
	mkfifo "$fifo"
	t0=$(date +%s%3N)
	GXF_TIMING="$out/timing.txt" "$bin/gxfixture" --gx "$bin/gx" --fakeclaude "$bin/claude" \
		--fakegh "$bin/gh" --fakesecurity "$bin/security" ${EXTRA:-} --shape "$shape" claude-login \
		>"$fifo" 2>"$out/$shape-$i.err" &
	pid=$!
	line=
	IFS= read -r line <"$fifo" || true
	t1=$(date +%s%3N)
	if [ -n "$line" ]; then
		echo "$shape $i ok $((t1 - t0))" >>"$out/starts.txt"
	else
		echo "$shape $i FAIL $((t1 - t0))" >>"$out/starts.txt"
	fi
	kill -TERM "$pid" 2>/dev/null || true
	wait "$pid" || true
	rm -f "$fifo"
}
i=0
while [ "$i" -lt "$n" ]; do
	for _ in $(seq "$par"); do
		[ "$i" -lt "$n" ] || break
		i=$((i + 1))
		one "$i" &
	done
	wait
done
uptime >>"$out/starts.txt"
```

`$R/summary.py`:

```python
#!/usr/bin/env python3
"""usage: summary.py OUTDIR... : start times and per-phase median/max in ms."""
import collections
import statistics
import sys

for d in sys.argv[1:]:
    starts = [l.split() for l in open(d + "/starts.txt")]
    ok = [int(s[3]) for s in starts if len(s) == 4 and s[2] == "ok"]
    bad = [s for s in starts if len(s) == 4 and s[2] == "FAIL"]
    print(f"== {d.rsplit('/', 1)[-1]}: n={len(ok)} fail={len(bad)} "
          f"start median={statistics.median(ok):.0f} max={max(ok)}")
    print("  " + " ".join(starts[-1]))
    phases = collections.OrderedDict()
    for line in open(d + "/timing.txt"):
        f = line.split()
        phases.setdefault(f[1].split(":")[0], {}).setdefault(f[0], 0)
        phases[f[1].split(":")[0]][f[0]] += int(f[-2])
    for name, by_pid in phases.items():
        v = list(by_pid.values())
        print(f"  {name:28} median={statistics.median(v):6.0f} max={max(v):6}")
```

`$R/pkg.py`:

```python
#!/usr/bin/env python3
"""usage: pkg.py TIMING...: per fixture start totals and phases, in ms."""
import collections
import statistics
import sys

for path in sys.argv[1:]:
    total, phases = {}, collections.defaultdict(lambda: collections.defaultdict(int))
    for line in open(path):
        f = line.split()
        name = f[1].split(":")[0]
        phases[name][f[0]] += int(f[-2])
        if name == "printing-output":
            total[f[0]] = int(f[-1])
    v = sorted(total.values())
    print(f"== {path.rsplit('/', 1)[-1]}: starts={len(v)} median={statistics.median(v):.0f} "
          f"p90={v[int(len(v) * 0.9)]} max={v[-1]}")
    for name, by in phases.items():
        x = [by[p] for p in by if p in total]
        if x and max(x) > 100:
            print(f"  {name:28} median={statistics.median(x):6.0f} max={max(x):6}")
```

Run:

```sh
bash "$R/build.sh" "$WT" "$R/bin"
"$WT/scripts/proc-cap" bash "$R/start.sh" "$R/bin" "$R/seq" ok 6 1
"$WT/scripts/proc-cap" bash "$R/start.sh" "$R/bin" "$R/par4" ok 24 4
env EXTRA="--fakecodex $R/bin/codex" "$WT/scripts/proc-cap" bash "$R/start.sh" "$R/bin" "$R/par4-fc" ok 24 4
env GX_PROC_HEADROOM=1500 "$WT/scripts/proc-cap" bash "$R/start.sh" "$R/bin" "$R/par10" ok 30 10
env GX_PROC_HEADROOM=1500 EXTRA="--fakecodex $R/bin/codex" "$WT/scripts/proc-cap" bash "$R/start.sh" "$R/bin" "$R/par10-fc" ok 30 10
python3 -I "$R/summary.py" "$R/seq" "$R/par4" "$R/par4-fc" "$R/par10" "$R/par10-fc"
```

### Package runs

The second run has one temporary change in `fixturetest.go`, `launchProc`: add
`"--fakecodex", FakeCodexBin` to `args`.

```sh
env GXF_TIMING="$R/pkg-base-timing.txt" gx brief -C "$WT" go-test ./testutil/gxfixture/loginflows -v -count=3 -timeout 500s
env GXF_TIMING="$R/pkg-fix-timing.txt" gx brief -C "$WT" go-test ./testutil/gxfixture/loginflows -v -count=3 -timeout 500s
python3 -I "$R/pkg.py" "$R/pkg-base-timing.txt" "$R/pkg-fix-timing.txt"
```

### Race probes

`$R/overlay/holdersock.go` is a copy of `$WT/nativerunner/holder/holdersock.go`
with one change in `watch`. Before the `if last == nil || cur != *last` line:

```go
		// Only the Codex watcher has no MissedTurns.
		_, counts := h.watcher.(harness.MissedTurnWatcher)
```

First probe (never send `Working`):

```go
		drop := cur.State == harness.Working && !counts
		if !drop && (last == nil || cur != *last) {
```

Second probe (read late), in place of the first probe's `drop`:

```go
		case <-changes:
			if !counts {
				time.Sleep(time.Second)
			}
		}
```

`$R/overlay/sessions.go` is a copy of `$WT/testutil/gxfixture/sessions.go` with
this at the top of `if codexTurn {` in `settleSession`:

```go
		if err := f.waitFor(id, wire.SessionWorking, func(si wire.SessionInfo, _ wire.SessionChatResponse) bool { return si.Status.State == wire.SessionWorking }); err != nil {
			return err
		}
```

`$R/overlay/overlay.json` and `$R/overlay/fix.json` (write the real absolute
paths in place of `$WT` and `$R`):

```json
{"Replace": {"$WT/nativerunner/holder/holdersock.go": "$R/overlay/holdersock.go"}}
```

```json
{"Replace": {"$WT/testutil/gxfixture/sessions.go": "$R/overlay/sessions.go"}}
```

`$R/race.sh`:

```bash
#!/usr/bin/env bash
# usage: race.sh R09DIR LABEL GX: start claude-login once with GX and print the
# time and the error, if any.
set -euo pipefail
r=$1 label=$2 gx=$3
out=$r/race-$label
mkdir -p "$out"
fifo=$out/fifo
mkfifo "$fifo"
t0=$(date +%s%3N)
"${FIXTURE:-$r/bin/gxfixture}" --gx "$gx" --fakeclaude "$r/bin/claude" --fakegh "$r/bin/gh" \
	--fakesecurity "$r/bin/security" --fakecodex "$r/bin/codex" claude-login >"$fifo" 2>"$out/err" &
pid=$!
line=
IFS= read -r line <"$fifo" || true
t1=$(date +%s%3N)
kill -TERM "$pid" 2>/dev/null || true
wait "$pid" || true
rm -f "$fifo"
if [ -n "$line" ]; then echo "$label started in $((t1 - t0))ms"; else
	echo "$label FAILED after $((t1 - t0))ms"
	rg -m3 'gxfixture:|holder pid|load' "$out/err"
fi
```

Run (`gx` is the first probe's build, `gx-slow` the second's):

```sh
go build -C "$WT" -overlay "$R/overlay/overlay.json" -tags gxfixture -o "$R/overlay/gx" .
"$WT/scripts/proc-cap" bash "$R/race.sh" "$R" nofix "$R/overlay/gx"
# change holdersock.go to the second probe
go build -C "$WT" -overlay "$R/overlay/overlay.json" -tags gxfixture -o "$R/overlay/gx-slow" .
"$WT/scripts/proc-cap" bash "$R/race.sh" "$R" slow-nofix "$R/overlay/gx-slow"
go build -C "$WT" -overlay "$R/overlay/fix.json" -tags gxfixture -o "$R/overlay/gxfixture-fixed" ./testutil/gxfixture
env FIXTURE="$R/overlay/gxfixture-fixed" "$WT/scripts/proc-cap" bash "$R/race.sh" "$R" slow-fixed "$R/overlay/gx-slow"
```

### History

`$R/history.jq`:

```jq
select(.time >= "2026-12-15")
| .kinds[]? | select(.kind == "test")
| {f: [.failed[]? | select(test("gxfixture/loginflows"))], s: [.slow[]? | select(test("gxfixture/loginflows"))]}
| (.f[] | "FAIL " + .), (.s[] | "SLOW " + .)
```

```sh
jq -r -f "$R/history.jq" ~/.local/share/gx/check/gx.jsonl | sort | uniq -c
rg -l 'never reached Unread' ~/.local/share/gx/brief -g '*go-test.log'
```
