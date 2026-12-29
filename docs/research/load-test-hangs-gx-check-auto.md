# Load-only failures in `gx check --auto` (gx:load-test-hangs/12)

Code read at commit `6088dd98b`. Probes ran on 2026-12-29.

## Answer

| Group | Cause | Proof | Fix |
| --- | --- | --- | --- |
| `TestTokenPoll_WaitsForTheMigrationsToEnd` | Test bug. It writes a ticket while its own held migration can own the project lock. | Forced, hangs | Test only |
| mergeflows, 4 `TestEpicMerge_*` | Not stuck. Cut off by the hang kill of the token-poll test. | Run log times | None |
| `TestEpicList_DesignCards`, `d-live` (line 89) | gx bug. `KeepFresh` rescans nothing while the FSEvents start blocks (up to 5s). | Forced, same message | gx |
| `TestEpicList_DesignCards`, `d-wait` (line 108) | **Not found.** | Could not repeat | Test wait and message |

## The token-poll test

- `newTypedTokenFixture` starts the server, then `f.live` calls `PauseAs` and `Nudge` (`server/limits/tokenpolltests/tokenpoll_test.go`).
- The server starts `go s.migrator.MigrateAll` (`server/server.go`). `migrateProject` takes `projectlock.Exclusive` and holds it while the step runs (`server/projects/migrate.go`). `HeldMigration` blocks in that step until `release` (`server/servertest/wait.go`).
- `PauseAs` writes through `ticketops.rewriteTicket`, which takes `projectlock.Shared` with no time limit (`ralphloop/ticketops/claim.go`, `projectlock/projectlock.go`).
- `release` comes after `f.live`. So when the migration gets the lock first, neither side can move. Under load the test goroutine is slower, so the migration wins more often.
- Forced (`<-entered` before `f.live`): it hangs, and the stack ends in `projectlock.acquire` under `PauseAs`'s write.
- It is **not** the ticket 07 pattern. There is no event subscriber and only one migration step.

Seen 3 times: check runs `20261217T131133`, `20261228T184451`, `20261229T153646`. All say `HUNG`.

## The mergeflows tests

Times from `~/.local/share/gx/brief/20261217T131152.906598000-go-test.log` (the test step of run `20261217T131133`):

| Event | Time |
| --- | --- |
| `tokenpolltests` package starts | 15:18:02.0 |
| `mergeflows` package starts | 15:18:51.0 |
| The 4 parallel tests leave `pause` (`cont`) | 15:19:03.1 to 15:19:05.1 |
| Kill: both packages fail, `HUNG: TestTokenPoll_...` | 15:19:05.4 |

The 4 tests had run for 0.3s to 2.3s. The package had run for 14.4s. They were collateral.

- No other failure of a `TestEpicMerge_*` test was found in `~/.local/share/gx/check/` (`*.jsonl`, `summary.txt`, `test.log`).
- The message already improved: today's log `20261229T153646` prints `cut off: the run was killed when ... ran longer than 1m0s`.

## DesignCards: the d-live failure

Run `20261227T195809`: `designcard_test.go:89: row "d-live" ... never matched`, with `TimeKind` and `TimeStart` empty.

- The session start writes `design_started_at` into the map's `ticket.md` before it answers (`server/sessions/sessions.go`, `StampDesignStart`).
- The card reads epics from the index (`server/projects/projects.go`, `Epics`). The index learns of the write only from a rescan.
- `KeepFresh` calls `NewStoreWatch` **before** it enters the poll loop (`server/index/watch.go`). The FSEvents start may block for `fseventsStartLimit`, 5s (`server/index/storewatch_darwin.go`). Until then there is no watch and no poll.
- `waitForEpicRow` also waits 5s (`server/epics/designcard_test.go`).
- The server log of that run (`...195918.819645000-go-test-server-944053320.log`): started 22:27:22.35, test gave up and stopped the server at 27.48, then `FSEvents store watch unavailable ... start timed out` at 27.52.
- Forced (start takes 8s, limit 7s): the same failure with the same row.

This also affects real servers: a slow FSEvents start delays start-up and all rescans by up to 5s.

A trial change that arms the watch beside the poll loop passed 3 of 3 forced runs. `./server/index`, `./server/lifecycle` and `tokenpolltests` passed with it (126 tests).

The trial needed one more step than expected: `armed()` must close at once. `Startup.Run` waits for it (`server/lifecycle/startup.go`), and the poll loop is held until start-up ends (`Hold`). With `armed()` closing only when the watch arrived, the forced run still failed.

## DesignCards: the d-wait failure

Run `20261217T131133`: `d-wait` was in Designing with an Open button, not in Needs you with a Question.

What is known:

- The line before the failing read waits for `Actionable.Reason != ""`, not for `Actionable.Grilling`. The card needs `Grilling` (`server/epics/mappicker.go`).
- The server log shows the grilling question was raised 28ms after the session was made. The whole server lived 100ms.
- It is not the d-live stall: the row had its design start time.
- A stale card-list cache does not explain it by reading: a meta write publishes its event after the write (`server/sessions/sessions.go`, `UpdateSessionMeta`; `server/epics/epiclist.go`, `cardList`).

What is not known: which state the first wait matched, or what cleared the question.

Load runs on 2026-12-29 with no `d-wait` failure (see Probe commands):

- `./server/epics -count=10`: 2580 tests.
- `TestEpicList_DesignCards -cpu 1 -count=200`.
- `TestEpicList_DesignCards -count=500`, beside the next run.
- `./server/epics -run ^TestEpicList_ -race -count=60`: **did not finish.** The whole package passed the `-timeout` of 550s. `TestEpicList_DesignCards` passed 47 times before that, and no test reported a failed assertion.

## Ticket 14

`TestWorktreeRemoval_WaitsForTheWorktreeLockAfterTheMergeDequeuedTheRoot` (run `20261228T205943`) was cut off too. `test.log` shows `HUNG: TestJudgeQuestionNotice_RestartAndReadyResultGiveNone` (ticket 07's test) and the mergeflows package failed after 0.527s. Its option (a) holds. Ticket 07's fix removes that kill. This ticket was not resolved here.

## Recommended fix

### Token poll (test only)

Hold the migration on **another** project. Projects migrate one after another in name order, so a project `aaa` makes the held step own only `aaa`'s lock. Writes to `proj` then go through, and polling still waits for the migrations.

```go
// Projects migrate in name order, so the held step owns this one's lock.
first := func(c *server.Config) {
	if err := os.MkdirAll(filepath.Join(c.TicketStore, "aaa"), 0o755); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, c.TicketStore, "aaa", t.TempDir())
}
f := newTokenFixture(t, "epic-a", first, hold, func(c *server.Config) { c.TokenPollInterval = 10 * time.Millisecond })
```

- Seam: the existing test.
- Accept: a temporary `<-entered` before `f.live` passes (it hangs today), and `-count=200` passes. Both passed in the trial.

### mergeflows

No change. Fixing the token-poll test removes the kill.

### DesignCards, d-live (gx)

In `Index.KeepFresh`, start the store watch on its own goroutine:

- Close `Armed` at once. Poll while the watch starts.
- When the watch arrives: take its events, set `rewatch`, stretch the unset poll to 15s, and rescan once. The rescan covers edits made while it was starting.
- On stop, close a watch that arrives late. The trial did **not** do this.
- Update the `Armed` comments in `watch.go` and `lifecycle/startup.go`.

Test seam: an unexported watch-constructor field on `Index`, like its `scan` field. A new `server/index` test blocks the constructor, writes a ticket and expects the index to see it by polling, then releases it and expects watch events.

Accept: that test, the forced `TestEpicList_DesignCards` run, and `./server/index ./server/lifecycle`. No wait gets longer.

### DesignCards, d-wait (test)

- Wait for `s.Actionable.Grilling`, not `Reason != ""`.
- Then wait for the row with `waitForEpicRow` (section Needs you, pill Question). A failure then prints the whole row and the server log.
- Close with the load runs above as proof. This is a guess at a weak wait, not a proven fix.

## Choices made by the researcher

- The d-live stall is fixed in gx, not by turning the watch off in the test harness: real servers have the same stall, and ticket 08 kept the watch on in tests.
- A second project for the token-poll test, not a change to the lock: writes that wait for a migration are wanted behaviour.
- The d-wait failure was left unexplained after reading and load runs.
- No follow-up was filed: every fault found is in the repo under research.

## Probe commands

```sh
R=<worktree of the research branch at 6088dd98b>
B=$HOME/.local/share/gx/brief
```

Read old runs:

```sh
gx brief failures $B/20261217T131152.906598000-go-test.log
gx brief failures $B/20261227T195918.819645000-go-test.log github.com/elentok/gx/server/epics.TestEpicList_DesignCards
rg -N '"Action":"(start|cont|fail)".*(mergeflows|tokenpolltests)' $B/20261217T131152.906598000-go-test.log
```

Token poll, forced hang. Edit `server/limits/tokenpolltests/tokenpoll_test.go`:

```go
// package level
var probeEntered <-chan struct{}

// in newTypedTokenFixture, before f.live(t)
if probeEntered != nil {
	<-probeEntered
}

// in the test, after HeldMigration
probeEntered = entered
```

```sh
gx brief -C $R go-test ./server/limits/tokenpolltests -run "^TestTokenPoll_WaitsForTheMigrationsToEnd$" -count=1 -timeout 30s
# add the "aaa" project from Recommended fix, then:
gx brief -C $R go-test ./server/limits/tokenpolltests -run "^TestTokenPoll_WaitsForTheMigrationsToEnd$" -count=200 -failfast -timeout 300s
```

DesignCards, forced stall. Edit `server/index/storewatch_darwin.go` (import `os`), at the top of `startBounded`:

```go
if start := c.start; os.Getenv("GX_PROBE_SLOW_FSEVENTS") == "1" {
	c.start = func(es *fsevents.EventStream) error { time.Sleep(8 * time.Second); return start(es) }
	c.limit = 7 * time.Second
}
```

```sh
env GX_PROBE_SLOW_FSEVENTS=1 gx brief -C $R go-test ./server/epics -run "^TestEpicList_DesignCards$" -count=1 -timeout 100s
```

Trial change in `KeepFresh` (`server/index/watch.go`), replacing the watch block and `armed()`:

```go
var events <-chan fsnotify.Event
var started chan *StoreWatch
if !cfg.DisableWatch {
	started = make(chan *StoreWatch, 1)
	go func() {
		w, err := NewStoreWatch(i.storePath)
		if err != nil {
			i.log.Warn("store watch unavailable, polling only", "err", err)
		}
		started <- w
	}()
}
armed()
var w *StoreWatch
defer func() {
	if w != nil {
		i.rewatch.Store(nil)
		w.Close()
	}
}()
// ... Hold and ticker as before, then this case in the loop:
case w = <-started:
	if w != nil {
		events = w.Events
		rewatch := w.Rewatch
		i.rewatch.Store(&rewatch)
		if pollUnset {
			ticker.Reset(watchedPollInterval)
		}
		i.Rescan()
	}
```

```sh
env GX_PROBE_SLOW_FSEVENTS=1 gx brief -C $R go-test ./server/epics -run "^TestEpicList_DesignCards$" -count=3 -timeout 200s
gx brief -C $R go-test ./server/index ./server/lifecycle ./server/limits/tokenpolltests -count=1 -timeout 300s
```

Load runs (unchanged code):

```sh
gx brief -C $R go-test ./server/epics -count=10 -failfast -timeout 500s
gx brief -C $R go-test ./server/epics -run "^TestEpicList_DesignCards$" -count=200 -failfast -cpu 1 -timeout 500s
# these two at the same time
gx brief -C $R go-test ./server/epics -run "^TestEpicList_" -count=60 -race -timeout 550s
gx brief -C $R go-test ./server/epics -run "^TestEpicList_DesignCards$" -count=500 -parallel 1 -timeout 550s
```
