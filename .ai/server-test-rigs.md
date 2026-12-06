# Server test rigs: traps

Facts checked in code. Bare file names are under `server/servertest/`. A path marked "repo path" starts at the
repo root.

## Fake agents

- `servertest.Start` and `StartWithStore` with no runner option already run runner-launched agents on fake Claude.
  How to drive it, and what else needs a rig: [agentfake.md](agentfake.md).

## Import cycle

- `servertest` imports `server`. A `package server` test file cannot import it ("import cycle not allowed in
  test"). A `package server_test` file in the same directory can.
- A helper that in-package tests need must live in a package that imports no server package, as repo path
  `server/judges/judgestest` does.

## Rescan and migrations

- Until the start-up migrations end, which only `Serve` does, the ticket index's rescan returns at once having
  read nothing (`rescanTree`, repo path `server/index/watch.go`).
- `Server.Rescan` waits for the migrations first, so on a server that was built and never served it blocks.
- An in-package test that builds a server with `New` must run `Serve` in a goroutine before it rescans. Example:
  `judgeQuestionNotes`, repo path `server/server_notify_test.go`.

## Fixtures

- `WriteTicketWith` and `WriteTicketFile` (`store.go`) go through `WriteEpic`, which creates
  `project.json` when it is missing. A test for an unregistered project must remove the file after
  the write.
- `SetProjectRepo` and `SetProjectRepoNoAutoMerge` (`projects.go`): a One-off web test needs one of
  them. A cancelled One-off moves to `one-offs-archived` (repo path `server/queue/oneoffsweep.go`).
- `StartWithStore` and `Harness.Restart` (`start.go`): use them to restart on the same store. Web
  sign-in survives a restart: `WebDo` keeps working with the same cookie (`web.go`).
- Some rig writers replace `project.json` and drop the repo. `WriteEpicFiles` and `WriteProjectEpic`
  (`rigs/epics.go`) write a name-only body, so a repo written earlier is lost: set the repo after
  them. `WriteProjectAgents` (`rigs/projectagents.go`) replaces the whole file with the repo it is
  passed, `auto-ff-merge` on and the given agents JSON, so earlier settings such as `trunk` are
  lost. `WriteEpic` keeps an existing file.
- `"repo":""` (an empty repo passed to `SetProjectRepo` or `WriteProjectRepo`) is not "no repo": the
  "project has no repo" check rejects only a missing key, and the empty path resolves to the process
  working directory. In a Go test that is the package folder inside the gx checkout, so git work
  can act on the checkout. Pass a temporary repo, or leave the key out for no repo.

## Turn hooks

- `Harness.OnTurn` and `RegisterTurn` (`turn.go`) need the PTY runner (`runner.go`).
  Without it, the test fails with "Harness.OnTurn needs the PTY runner".

## Rigs (`rigs/`)

- `WithSchedulesClock` (`schedules.go`) puts the scheduler on a fake clock with a short interval.
- `StartPromptSessionWith` starts the fixture's own chat. `StartPromptSessionAs` (`designs.go`)
  seeds a named chat from a `wire.CreateSessionRequest`. The prompt and rename helpers target the
  fixture's own session id.
- A Schedule test with Monday-only days has nothing due, so it waits out its timeout. Use
  every-day schedules.
- List the queue with `rigs.QueueAddresses` (`queue.go`, addresses in order) or `rigs.QueueRows`
  (`queueagents.go`, Queue rows of the session list).
- Claude login tests use `claudelogin.go` (`WatchLogin`, `HangTests`, `EndTurnWith`, `WaitHolds`).
  Login hold flows live in `server/sched/loginflows`.

## Seam text

A mutation check in a gx-to-tickets seam must fail for the stated reason, not for a harness error
or a timeout.
