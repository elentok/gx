# Codex fixture seeding with a wait for `Working` (gx:load-test-hangs/16)

Read and measured at commit 6088dd98b, on 2026-12-29, 12 cores. The load average
was 9 to 17 during the runs.

## Short answer

- **All of them still start, and every Codex chat reaches its wanted state.**
  29 scenario and shape pairs seed a Codex session with a prompt through
  `settleSession`. All 29 started with the wait added, with a normal holder and
  with a holder that reads Codex changes 1 s late.
- **No further fix is needed.** The change planned by gx:load-test-hangs/09 is
  correct as written.
- **The race is wider than ticket 09 saw.** Without the wait and with the late
  holder, 10 of the 29 failed with `never reached Unread`. Some others started
  with a wrong state: a chat that should be Unread was not.

## Which scenarios

Only a session with `Harness: "codex"` and a non-empty `Prompt` reaches the wait
(`codexTurn` in `settleSession`).

| Scenario | Shapes |
| --- | --- |
| `agents-interrupted`, `agents-promote`, `closed-chats`, `context-window`, `cost-popover`, `draft-history`, `fork-source`, `model-switch`, `spend-page-codex` | none |
| `bg-progress` | `codex`, `old-codex`, `exited`, `no-end` |
| `chat-progress` | `building`, `stopped`, `finished` |
| `claude-login` | `ok`, `logged-out`, `locked`, `ending`, `no-subscription` |
| `subagents` | `codex-starting`, `codex-child`, `codex-null-role`, `codex-compressed`, `codex-nested`, `codex-running-call`, `codex-old-call` |
| `ticket-writers` | `codex` |

Other scenarios hold Codex sessions with no prompt (for example `agents`,
`agents-blocked`, `codex-blocked`, `default-harness`). The change does not touch
them.

A scenario run with `--hide-codex`, or with no Codex on PATH, skips these
sessions (`skipUnavailable`).

## Results

| `gx` holder | seeder | started | failed |
| --- | --- | --- | --- |
| normal | unchanged | 29 | 0 |
| normal | waits for `Working` | 29 | 0 |
| reads Codex changes 1 s late | unchanged | 19 | 10 |
| reads Codex changes 1 s late | waits for `Working` | 29 | 0 |

The 10 failures: `agents-promote`, `chat-progress` `building` and `stopped`,
`claude-login` `locked` and `ending`, `cost-popover`, `draft-history`,
`fork-source`, `model-switch` and `spend-page-codex`. Which cases fail changes by
timing: `claude-login` `ok` passed here and failed in the probe of ticket 09.

Codex chat states, listed just after each start (Queue agents left out):

- With the wait, each chat had the state its spec asks for: `idle` and read for
  `Read: true`, `idle` and Unread for a prompt without `Read`, `exited` for
  `Finish` (`closed-chats`) and for `Crash` (`bg-progress` `exited`).
- With the wait, the late holder gave the same chat states as the normal holder.
- Without the wait, the late holder left chats in `bg-progress` `codex` and
  `old-codex`, `agents-interrupted` and the `subagents` shapes `idle` and **read**,
  with the name `repo` in place of `background tasks | repo` or `hello | repo`.
  The fixture reported success.

## A related gap outside this ticket

Codex **Design** sessions are not seeded by `settleSession` but by `openDesign`
(`testutil/gxfixture/serve.go`). With the late holder, with or without the wait,
`design-codex` in `chat-progress` and `context-window` had no Unread and no
`Grilling: waiting for your answers` Actionable, which it often has with a normal
holder. The fixture still started.

The cause is **inferred**, not probed: `openDesign` accepts any state other than
`Starting` and `Working`, so a late holder can show `Starting` to `Idle` here
too. The delay is artificial, and no real failure is known from it.

## Claims

All read at commit 6088dd98b.

| Claim | Proof |
| --- | --- |
| `settleSession` sends `Finish` to a Codex session with a prompt and does not wait for `Working` first. | `testutil/gxfixture/sessions.go`, `codexTurn` block |
| `seedSessions` is the only caller of `settleSession`. | `rg 'settleSession\(' testutil` |
| `Starting` to `Idle` raises no Unread. | `server/sessions/sessionwatch.go`, `raisesUnread` |
| 29 scenario and shape pairs seed a Codex session with a prompt. | probe, `List the Codex sessions` |
| All 29 start with the wait, with either holder. | probe, `Start every case` |
| 10 of 29 fail without the wait with the late holder. | probe, same |
| Chats without `Read` can end read in place of Unread without the wait. | probe, `Compare the states` |
| Design sessions are seeded by `openDesign`, which does not wait for `Working`. | `testutil/gxfixture/serve.go`, `openDesign` |

Not checked: the Go and Playwright tests that use these scenarios were not run
with the change. The probe checked the starts and the listed states only.

## Probe commands

Set these first. `WT` is a checkout of 6088dd98b that may be changed.

```sh
WT=/path/to/checkout
R=/path/to/scratch
mkdir -p "$R/bin"
```

### List the Codex sessions

`$WT/testutil/gxfixture/catalog/zz_dump_test.go` (not committed). It prints one
row per Codex session; `wait=true` marks those that reach the new wait.

```go
package catalog_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/catalog"
	"github.com/elentok/gx/testutil/gxfixture/epicwaiting"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/chatprogress"
	"github.com/elentok/gx/testutil/gxfixture/spec/epicdiff"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
	"github.com/elentok/gx/testutil/gxfixture/spec/oneoffspage"
	"github.com/elentok/gx/testutil/gxfixture/spec/slicepages"
)

func TestZZDumpCodexSessions(t *testing.T) {
	now := time.Now()
	dump := func(name, shape string, sc spec.Scenario) {
		if sc.AtSeed != nil {
			sc = sc.AtSeed(now)
		}
		for i, s := range sc.Sessions {
			if s.Harness != "codex" {
				continue
			}
			fmt.Printf("ROW\t%s\t%s\tcodexOn=%v\t#%d\twait=%v\tname=%q prompt=%q read=%v\n",
				name, shape, sc.Codex, i, s.Prompt != "", s.Name, s.Prompt, s.Read)
		}
	}
	shapes := func(name string, names []string, build func(string) (spec.Scenario, bool)) {
		for _, shape := range names {
			if sc, ok := build(shape); ok {
				dump(name, shape, sc)
			} else {
				fmt.Printf("UNBUILT\t%s\t%s\n", name, shape)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(catalog.Scenarios)) {
		sc := catalog.Scenarios[name]
		switch {
		case sc.SchedulesShaped:
			shapes(name, spec.SchedulesShapes, func(s string) (spec.Scenario, bool) { return spec.SchedulesScenario(s, now) })
		case sc.OneOffsPageShaped:
			shapes(name, oneoffspage.OneOffsPageShapes, func(s string) (spec.Scenario, bool) { return oneoffspage.OneOffsPageScenario(s, now) })
		case sc.JudgeShaped:
			shapes(name, judgeseed.Shapes, judgeseed.Scenario)
		case sc.RestShaped:
			shapes(name, spec.RestShapes, spec.RestScenario)
		case sc.ClaudeLoginShaped:
			shapes(name, spec.ClaudeLoginShapes, spec.ClaudeLoginScenario)
		case sc.AppNoticesShaped:
			shapes(name, spec.AppNoticesShapes, spec.AppNoticesScenario)
		case sc.EpicDiffShaped:
			shapes(name, epicdiff.EpicDiffShapes, epicdiff.EpicDiffScenario)
		case sc.EpicWaitingShaped:
			shapes(name, epicwaiting.Shapes, epicwaiting.Scenario)
		case sc.SlicePagesShaped:
			shapes(name, slicepages.Shapes, slicepages.Scenario)
		case sc.ChatProgressShaped:
			shapes(name, chatprogress.Shapes, chatprogress.Scenario)
		case sc.BgProgressShaped:
			shapes(name, spec.BgProgressShapes, spec.BgProgressScenario)
		case sc.SubagentsShaped:
			shapes(name, spec.SubagentsShapes, spec.SubagentsScenario)
		case sc.OptionPreviewShaped:
			shapes(name, catalog.OptionPreviewShapes, catalog.OptionPreviewScenario)
		case sc.ChatQuestionsShaped:
			shapes(name, catalog.ChatQuestionsShapes, catalog.ChatQuestionsScenario)
		case sc.ClaimCardsShaped:
			shapes(name, catalog.ClaimCardsShapes, catalog.ClaimCardsScenario)
		case sc.TicketWritersShaped:
			shapes(name, catalog.TicketWritersShapes, catalog.TicketWritersScenario)
		case sc.SpendLimit:
			shapes(name, []string{"low"}, catalog.SpendLimitScenario)
		default:
			dump(name, "", sc)
		}
	}
}
```

The `limit-burn` shape `live` is built in `package main` (`limitburn.go`,
`limitBurnLive`) and was read instead: it has no Codex session.

```sh
gx brief -C "$WT" go-test ./testutil/gxfixture/catalog -run '^TestZZDumpCodexSessions$' -v -count=1
```

### Start every case

The change under test, in `$WT/testutil/gxfixture/sessions.go`, at the top of
`if codexTurn {` in `settleSession`. Before adding it, save the unchanged file:
`git -C "$WT" show HEAD:testutil/gxfixture/sessions.go > "$R/sessions_base.go"`.

```go
		if err := f.waitFor(id, wire.SessionWorking, func(si wire.SessionInfo, _ wire.SessionChatResponse) bool { return si.Status.State == wire.SessionWorking }); err != nil {
			return err
		}
```

The late holder is a copy of `$WT/nativerunner/holder/holdersock.go`, saved as
`$R/holdersock_slow.go`, where `case <-changes:` in `watch` becomes:

```go
		case <-changes:
			// Only the Codex watcher has no MissedTurns.
			if _, counts := h.watcher.(harness.MissedTurnWatcher); !counts {
				time.Sleep(time.Second)
			}
		}
```

`$R/slow.json` and `$R/base.json` (write the real absolute paths in place of
`$WT` and `$R`):

```json
{"Replace": {"$WT/nativerunner/holder/holdersock.go": "$R/holdersock_slow.go"}}
```

```json
{"Replace": {"$WT/testutil/gxfixture/sessions.go": "$R/sessions_base.go"}}
```

`$R/build.sh`:

```bash
#!/usr/bin/env bash
# usage: build.sh WORKTREE BINDIR
set -euo pipefail
cd "$1"
mkdir -p "$2"
for pair in gx:. gxfixture:./testutil/gxfixture claude:./testutil/agentfake/cmd/fakeclaude \
	codex:./testutil/agentfake/cmd/fakecodex gh:./testutil/ghfake/cmd/gh \
	security:./testutil/claudefake/cmd/security; do
	go build -tags gxfixture -o "$2/${pair%%:*}" "${pair#*:}"
done
```

`$R/cases.txt`:

```text
agents-interrupted -
agents-promote -
bg-progress codex
bg-progress old-codex
bg-progress exited
bg-progress no-end
chat-progress building
chat-progress stopped
chat-progress finished
claude-login ok
claude-login logged-out
claude-login locked
claude-login ending
claude-login no-subscription
closed-chats -
context-window -
cost-popover -
draft-history -
fork-source -
model-switch -
spend-page-codex -
subagents codex-starting
subagents codex-child
subagents codex-null-role
subagents codex-compressed
subagents codex-nested
subagents codex-running-call
subagents codex-old-call
ticket-writers codex
```

`$R/run.sh`:

```bash
#!/usr/bin/env bash
# Start each case once, list its Codex sessions, stop it.
# usage: run.sh BINDIR OUTDIR CASES [GX] [FIXTURE]
set -uo pipefail
bin=$1 out=$2 cases=$3
gx=${4:-$bin/gx}
fixture=${5:-$bin/gxfixture}
mkdir -p "$out"
while read -r scenario shape; do
	name=$scenario
	args=()
	if [ "$shape" != - ]; then
		name=$scenario-$shape
		args=(--shape "$shape")
	fi
	fifo=$out/$name.fifo
	rm -f "$fifo"
	mkfifo "$fifo"
	t0=$(date +%s%3N)
	"$fixture" --gx "$gx" --fakeclaude "$bin/claude" --fakegh "$bin/gh" \
		--fakesecurity "$bin/security" --fakecodex "$bin/codex" "${args[@]}" "$scenario" \
		>"$fifo" 2>"$out/$name.err" </dev/null &
	pid=$!
	line=
	IFS= read -r line <"$fifo" || true
	t1=$(date +%s%3N)
	if [ -n "$line" ]; then
		echo "$name ok $((t1 - t0))ms"
		printf '%s\n' "$line" >"$out/$name.out"
		"$fixture" gx "$pid" agents list --json >"$out/$name.list.json" 2>"$out/$name.list.err" </dev/null ||
			echo "$name LIST-FAILED"
	else
		echo "$name FAIL $((t1 - t0))ms"
		rg -m3 'gxfixture:' "$out/$name.err"
	fi
	kill -TERM "$pid" 2>/dev/null || true
	wait "$pid" 2>/dev/null || true
	rm -f "$fifo"
done <"$cases"
uptime
```

Run, with the change applied:

```sh
bash "$R/build.sh" "$WT" "$R/bin"
go build -C "$WT" -overlay "$R/slow.json" -tags gxfixture -o "$R/bin/gx-slow" .
go build -C "$WT" -overlay "$R/base.json" -tags gxfixture -o "$R/bin/gxfixture-base" ./testutil/gxfixture
"$WT/scripts/proc-cap" bash "$R/run.sh" "$R/bin" "$R/fixed" "$R/cases.txt"
"$WT/scripts/proc-cap" bash "$R/run.sh" "$R/bin" "$R/slow-fixed" "$R/cases.txt" "$R/bin/gx-slow"
"$WT/scripts/proc-cap" bash "$R/run.sh" "$R/bin" "$R/slow-base" "$R/cases.txt" "$R/bin/gx-slow" "$R/bin/gxfixture-base"
"$WT/scripts/proc-cap" bash "$R/run.sh" "$R/bin" "$R/base" "$R/cases.txt" "$R/bin/gx" "$R/bin/gxfixture-base"
```

### Compare the states

`$R/states.sh`:

```bash
#!/usr/bin/env bash
# Print one line per Codex chat (not a Queue agent) of each case in OUTDIR.
# usage: states.sh OUTDIR
set -euo pipefail
cd "$1"
for f in *.list.json; do
	jq -r --arg case "${f%.list.json}" '.[] | select(.harness == "codex" and (.queue | not)) |
		[$case, .name, .status.state, (if .unread.unread then "unread" else "read" end),
		(.failure.kind // "-"), (.actionable.reason // "-")] | @tsv' "$f" | sort
done
```

```sh
for d in base fixed slow-fixed slow-base; do bash "$R/states.sh" "$R/$d" >"$R/$d.tsv"; done
diff "$R/base.tsv" "$R/fixed.tsv"
diff "$R/fixed.tsv" "$R/slow-fixed.tsv"
```

The only differences in these two diffs were `design-codex` rows.
