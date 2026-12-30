# Tests that hang or run too slow under load

## Problem Statement

Several agents run large test suites on the same machine at the same time. A full `gx check` runs
alone, but other checks and direct `gx brief go-test` runs have no cap among themselves. Under that
load, tests hang until the 60s hang limit or pass the 20s slow limit, and agents spend time sorting
failures that their change did not cause. Many of these failures name no stuck step, so the next
agent cannot tell why it happened.

## Solution

gx lets at most two heavy test runs go at once on the machine. The next one waits, says that it
waits, and its ticket shows the waiting label.

Each chosen flaky or slow test gets a fix for its found cause, in the test, the fixture or gx. A test
whose failure could not be repeated is closed with the load runs that passed. A hang or a timeout
names the stuck step.

The 20s slow limit and the 60s hang limit stay as they are.

## User Stories

1. As the Person, I want at most two heavy test runs at once on my machine, so that runs do not slow each other into hangs.
2. As an Agent, I want a run that names tests with `-run`, or that covers no slow package, to start at once, so that my iteration runs stay fast.
3. As the Person, I want a `gx check --full` run and the disk cleaner to run alone, direct heavy runs included, so that nothing else loads the machine during them.
4. As the Person, I want a waiting run to say that it waits and its ticket to show the waiting label, so that nobody takes it for a hang.
5. As an Agent, I want the wait to stay outside the run's duration, hang limit and test timeout, so that waiting never fails a run.
6. As an Agent, I want a run that another counted run started to take no hold of its own, so that runs cannot wait on each other forever.
7. As the Person, I want a run whose lock files cannot be opened to stop with that error, so that no run goes on without the limit.
8. As the Person, I want a sandboxed Codex agent to take part in the limit, so that its checks and test runs work.
9. As an Agent, I want a killed hung test to name its stuck step, so that I can find the cause from one run.
10. As an Agent, I want a test fixture that does not start or does not stop in time to print the stuck step, so that the failure says where to look.
11. As an Agent, I want the fixture's status, agent-leave and removed-worktree waits and the hung pane test's wait to end before the hang limit with what they waited for, so that the failure is not only a hang kill.
12. As an Agent, I want the known test bugs that hang the server tests fixed, so that my check is not failed or cut off by them.
13. As the Person, I want gx to keep rescanning the ticket store while the file watch starts, so that the web page does not stall when the watch is slow.
14. As the Person, I want the web page to show the result of a Trunk sync at once, so that an epic card does not stay stale for up to 30s.
15. As an Agent, I want the Codex and Claude login fixtures to start faster and seed without a race, so that their tests stay under the slow limit.

## Implementation Decisions

### Heavy test runs

Heavy means one of these:

- a `gx check` that runs the test kind;
- a direct `gx brief go-test` run, with no `-run`, that names a `...` pattern, `./server` or a folder under it, or `./testutil/gxfixture` or a folder under it.

The folder rules judge the folder that a package argument points to from the repository root. So a
relative path under `-C`, an import path of the module, and a run with no package argument count the
same way as `./server` written out. The rules apply in every repository.

A run with `-run` never waits. `go-build`, `go-vet` and the other brief tools never wait. A plain
`go test` and `make test` are not limited. The number 2 and the list of slow packages are fixed in
gx, with no setting.

### The hold

- The limit is part of the Check lock, not a new lock. A shared hold also takes one of 2 slot files, each locked with flock, as the fixture launch slots are. The kernel frees a slot when its process dies.
- The slot files are in the `check-waiting` folder of the state dir. A sandboxed Codex session may create files there, so its run works also when the installed gx server is older and created no slot files. Their names do not end in `.json`, so the reader of waiting files skips them.
- Lock order: the intent lock, the shared check lock, a slot, then the intent lock is dropped. A waiting full run is not starved, and a holder needs no intent lock to release.
- A heavy direct run takes the same shared hold as a check. So it waits for a `gx check --full` run and the disk cleaner, and they wait for it.
- A check takes its hold at the start of the run, before format and guards. Its `--full` and fallback runs stay exclusive.
- A heavy direct command takes its hold per `go test` run. With `--repeat`, `--base` or `--against`, each run takes its own hold, so `--parallel 4` never puts more than 2 heavy runs on the machine.
- The hold is taken before the run's start time is read.
- A slot file or lock file that cannot be opened stops the run with that error.
- The server creates the slot files together with the other check lock files, and they are locked without write access, so a sandboxed Codex session can lock them.
- `brief` cannot import `check`, which imports `brief`. The command layer hands brief the hold, so there is one lock implementation.

### Nested runs

A run that holds the lock marks its child processes. A check already does this with `GX_CHECK_RUN`.
A heavy direct run marks its children too. A `gx check` or `gx brief go-test` started with either
mark takes no hold. The name of the new mark is the implementer's choice.

### A waiting run

- It prints today's line, "check: waiting for the check lock held by …", on stderr as soon as the wait starts, also for `--repeat`, `--base` and `--against` runs, and clears it when the wait ends.
- It writes a waiting file with the worktree of the caller, never the temporary base checkout. So its ticket shows today's waiting label.
- A direct run records no run id as holder. A run that waits for it reads "another run", or the run id of another holder.
- A waiting `--base` or `--against` run ends on an interrupt, as a running one does.
- `gx check --help` says that at most two runs hold the lock shared at once. `gx brief --help` says which `go-test` runs wait, and that `-run` never waits.

### Callers affected by the wait

| Caller | What it does | Effect |
| --- | --- | --- |
| Ticket agents and the gx-implement, gx-verify, gx-small-task, gx-research and gx-investigate skills | `gx check` | May wait for a slot. A foreground call past the shell limit moves to the background, which the background-task hold covers |
| gx-verify-epic | `gx check --auto` | Same |
| gx-merge | `gx check --since`, and `gx brief go-test` on whole changed packages | Both may wait |
| Daily full check, the soak script | `gx check --full` | Exclusive. Also waits for direct heavy runs. The Daily run's limit does not count the wait |
| Disk cleaner | exclusive hold | Also waits for direct heavy runs |
| Commands in a project's check config | `gx brief go-test` inside a check | Take no hold |
| `gx brief sort-failure` | `go test` with `-run` | Never waits |
| The Daily run's rerun of failing tests | gx runs `go test` itself, not through `gx brief go-test` | Takes no hold |
| The repository's test script, run as a check | `gx brief go-test` inside a check, with its own state dir | Takes no hold |
| The Person's shell | `gx check`, `gx brief go-test` | Same rules as agents |

No timer changes are needed. The smart zone counts tokens, and the background-task hold allows 120
minutes. A replay of the records from 2026-12-15 to 2026-12-29 with a limit of 2 (ticket
`gx:load-test-hangs/01`, 2026-12-29, an estimate) has 14% of 2,285 heavy runs waiting, 15 of them
over 10 minutes, the longest 46 minutes.

### Hang report

For a hang kill only. A caller's own interrupt stays `SIGINT`.

- `gx brief go-test` kills the run's process group with `SIGQUIT` and sets `GOTRACEBACK=all`.
- Under the `HUNG:` line it prints the project frames of the goroutines that run the hung test, its closures and cleanups included. The full dump stays in the log.
- The report of a cut-off package reads the new ending (`SIGQUIT: quit`, exit status 2).
- The process cap script no longer passes `QUIT` on to its child, which already gets it with the group.

### Fixture failure messages and waits

- A fixture runs with `GOTRACEBACK=all`. On a start timeout, the message prints the goroutine blocks that hold a `main.` frame. With no such block, it prints the last lines of the output.
- When a wait for a fixture to exit times out, the harness sends `SIGQUIT`, waits a short bounded time, prints the same goroutine blocks and then kills the process group.
- The fixture's status wait, its wait for an asking agent to leave and the wait for a removed worktree end inside what is left of the test's time budget. A fixture started by `TestMain` gets the full budget from the wait call.
- The reap of the server that `gx server restart --continue` starts moves into a function of its own, with a unit test. The fix itself is in the code already.

### Server test fixes

- **Hung pane test:** one state wait of 40s for one logged launch failure and one live agent replaces the event wait and the poll after it. On a timeout it prints the ticket file, the run log and the live runs.
- **Judge question test:** the server under test gets an empty migration registry, and the toast read fails on a closed channel with a message that the subscriber was dropped.
- **Token poll test:** the store gets a second project `aaa`, which migrates first, so the held migration does not own the lock of the project the test writes to.
- **Design cards test:** it waits for the card to need grilling, then for the row (Needs you, pill Question), so a failure prints the row.

### Index store watch

The index starts its store watch beside the poll loop, not before it. It reports itself ready at
once and polls while the watch starts. When the watch arrives, the index takes its events, stretches
an unset poll to the watched interval and rescans once. A watch that arrives after the index stopped
is closed.

### Trunk sync rescan

The Trunk sync of a PR epic rescans the ticket index when it returns, on every path, as other server
writes do. So the card shows a merge block or the merged state without waiting for the file watch or
the backstop poll.

### Codex and Claude login fixtures

- The fixture gets a flag that takes a prebuilt fake Codex. It is used only when the scenario needs Codex, so a scenario without Codex still looks like a host without it. The test harness passes the binary it builds.
- The session seeding waits for `Working` before it sends `Finish` to a Codex session, and its error names the session.
- The `claude-login` scenario turns on fast pacing. This also covers its Playwright flows and hand runs, in fixture builds only.

On 2026-12-29 the prebuilt fake Codex took a fixture start from about 5s to 2.4s (ticket
`gx:load-test-hangs/09`), and fast pacing took the slowest login test from 15.3s to 7.8s (ticket
`gx:load-test-hangs/10`).

### Tests closed with proof

These keep what they check and get no change of their own. Each ticket holds the load runs that
passed.

- The keep-worktree, chat-session alert and hung-pane scenarios (their only changes are the messages and waits above).
- The `summary-notes` recovery scenario start.
- The server snapshot test and the fork-hook start-failure test.
- The refused-push PR flow test, fixed before this design by fast pacing.
- The worktree removal test and the four mergeflows epic merge tests, which were cut off by another test's hang kill.
- The 40s Claude login failures of 2026-12-06.

The causes of these stay unknown: the `d-wait` design cards failure and the 2026-12-05 Judge
question hang.

## Testing Decisions

A good test here checks what a caller sees: whether a run waits or starts, what it prints, its exit
code, and what a server shows. It does not check which file descriptor holds a lock.

| Seam | Covers | Why this seam |
| --- | --- | --- |
| The check lock tests | the cap of 2, the lock order, an exclusive waiter, a killed holder, the slot files the server creates | The lock is one unit and these tests already exist |
| The `gx check` and `gx brief` command tests with a temporary state dir | which runs wait, the waiting line and file, nested runs, `--repeat` and `--base`, an unopenable slot file | The highest seam that sees the whole behaviour |
| A table test of the heavy-run rule | `-run`, `...`, folders, `-C`, import paths, no argument | A pure rule with many cases |
| The hang-kill brief test with a real `go test`, plus a case that hangs in a cleanup | the stuck function under `HUNG:`, no process left alive | Only a real run shows the dump |
| The report parser tests | the cut-off package with the new ending | A pure function |
| A unit test of the goroutine block picker | the fixture start message | A pure function |
| A test with a small process that does not stop, and a short exit limit | the exit-wait timeout: the `main.` goroutine block, no process left alive | Only a real process shows that `SIGQUIT` gives the dump |
| The fixture binary install test | the prebuilt fake Codex used or ignored | It already tests this step |
| A unit test of the reap function with a command that exits at once | the started server is reaped | It must not start the test binary as a server |
| An index test that blocks the watch constructor | polling while the watch starts, watch events after it | The stall cannot be forced from outside |
| A PR flow server test with the watch off and a one hour poll | the card shows the block, then the merged state | Proves the rescan without timing |
| The existing tests named above | the test fixes | The tests are what changes |

The Judge question test is accepted with `-count=1000` and the `./server` package with `-count=3`.
The token poll test is accepted with `-count=200`, and with a temporary forced wait in the bad order
that passes. A `-count=20` run passes on the unchanged code for both, so it proves nothing.

The Codex seeding race gets no new test: it needs a holder that is slow on purpose.

Prior art: the check lock tests, the shared-lock command tests, the hang-kill brief test, the fixture
argument tests and the PR flow merge tests.

## New e2e flows

New e2e flows: 0

The Claude login flows already exist and pass with fast pacing. The other changes show in CLI output
or in Go tests.

## Verification

Entry (story 1)

- Surface: CLI, with the gx built from the epic. In a temporary git repository with a Go module that has a `server` folder holding one test that sleeps 30s, start `gx brief go-test -count=1 ./server` three times in the background with the same temporary `XDG_STATE_HOME`. Expect two to run together, the third to print "check: waiting for the check lock", and all three to print PASS and exit 0.
- Flow-catalog flows: none. New flows: none.

Entry (story 2)

- Surface: CLI, with the gx built from the epic. In a temporary git repository with a Go module that has a `server` folder and another package, each with one test that sleeps 30s, start two `gx brief go-test -count=1 ./server` runs with one temporary `XDG_STATE_HOME`. While both run, start `gx brief go-test -count=1 -run . ./server` and `gx brief go-test -count=1 ./other` (the other package) with the same state dir. Expect neither to print a waiting line.
- Flow-catalog flows: none. New flows: none.

Entry (story 3)

- Surface: Go tests. Run `gx brief go-test ./check ./cmd/check ./cmd/brief ./server/disk` and expect PASS, with cases where a full run waits for a direct heavy run, a direct heavy run waits for a full run, and the disk cleaner waits for a direct heavy run.
- Flow-catalog flows: none. New flows: these test cases.

Entry (story 4)

- Surface: CLI and server. Run `gx brief go-test ./check ./cmd/brief ./server/sched/launchtest` and expect PASS, with cases where a waiting direct run prints "check: waiting for the check lock" on stderr, also with `--repeat` and `--base`, writes a waiting file that names the caller's worktree, and its claimed ticket shows the label "waiting for the check lock".
- Flow-catalog flows: none. New flows: these test cases.

Entry (story 5)

- Surface: CLI. Run `gx brief go-test ./cmd/brief` and expect PASS, with a case where a run waits longer than its hang limit for a slot and then passes, and the printed duration does not hold the wait.
- Flow-catalog flows: none. New flows: this test case.

Entry (story 6)

- Surface: CLI. Run `gx brief go-test ./cmd/brief ./cmd/check` and expect PASS, with cases where, while both slots are held, `gx brief go-test` on a heavy package and `gx check` start at once when `GX_CHECK_RUN` or the mark of a heavy direct run is set, and a heavy direct run sets that mark on its children.
- Flow-catalog flows: none. New flows: these test cases.

Entry (story 7)

- Surface: CLI, with the gx built from the epic. In a temporary git repository with a Go module that has a `server` package, run `gx brief go-test -count=1 ./server` once with a temporary `XDG_STATE_HOME`, remove all permissions from one slot file the run created under it, and run it again. Expect an error that names the file, exit 2, and no test run.
- Flow-catalog flows: none. New flows: none.

Entry (story 8)

- Surface: server. Run `gx brief go-test ./check ./server/projects` and expect PASS, with a case that the files the server prepares for a Codex session include the slot files and that they can be locked without write access.
- Flow-catalog flows: none. New flows: this test case.

Entry (story 9)

- Surface: CLI, with the gx built from the epic. In a temporary Go module with a test that blocks forever inside a function `stuckStep`, run `GX_CHECK_HANG=2s gx brief go-test -count=1 ./...`. Expect exit 1, a `HUNG:` line that names the test, `stuckStep` under it, and no test process left alive. Then run `gx brief go-test ./brief/... ./cmd/brief ./scripts` and expect PASS, with a case that hangs in a cleanup and a case for a cut-off package.
- Flow-catalog flows: none. New flows: these test cases.

Entry (story 10)

- Surface: Go tests. Run `gx brief go-test ./testutil/gxfixture/fixturetest ./cmd/serverctl` and expect PASS, with a unit test that picks the `main.` goroutine blocks from a dump that also holds registers, a unit test that the reap function leaves no process alive, and a test where a small Go program ignores `SIGTERM` and the exit wait, with a short limit, fails with the program's `main.` goroutine block and leaves no process alive.
- Flow-catalog flows: none. New flows: these test cases.

Entry (story 11)

- Surface: Go tests. Run `gx brief go-test ./testutil/gxfixture/fixturetest ./testutil/gxfixture/designflows ./testutil/gxfixture/webflows ./server/sched/launchtest` and expect PASS. Read in the code that `WaitStatus` and `WaitAgentGone` (`testutil/gxfixture/fixturetest/fixturetest.go`) and `waitWorktreeGone` (`testutil/gxfixture/designflows/keepworktree_test.go`) end inside what is left of the 50s test budget, that the `hungOnce` wait (`server/sched/launchtest/hung_pane_test.go`) ends after 40s, and that each prints what it waited for.
- Flow-catalog flows: none. New flows: none.

Entry (story 12)

- Surface: Go tests. Run `gx brief go-test ./server -run '^TestJudgeQuestionNotice_RestartAndReadyResultGiveNone$' -count=1000 -failfast -timeout 450s`, `gx brief go-test ./server -count=3 -timeout 500s`, `gx brief go-test ./server/limits/tokenpolltests -run '^TestTokenPoll_WaitsForTheMigrationsToEnd$' -count=200 -failfast -timeout 300s` and `gx brief go-test ./server/epics -run '^TestEpicList_DesignCards$' -count=200 -failfast -timeout 500s`. Expect PASS. Then add a temporary `<-entered` before the `f.live` call of `TestTokenPoll_WaitsForTheMigrationsToEnd` in `server/limits/tokenpolltests/tokenpoll_test.go`, run that test with `-count=1`, expect PASS, and remove the line.
- Flow-catalog flows: none. New flows: none.

Entry (story 13)

- Surface: server. Run `gx brief go-test ./server/index ./server/lifecycle` and expect PASS, with a test that blocks the watch start, writes a ticket and sees it by polling, then lets the watch start and sees a watch event.
- Flow-catalog flows: none. New flows: this test case.

Entry (story 14)

- Surface: server. Run `gx brief go-test ./server/prflow ./server/merge/...` and expect PASS, with a test, with the file watch off and a one hour poll (both set through `PRFlowOpts.Server`), where the epic row shows the Trunk block and, after `gx server epics merge`, shows `merged_at`. The test reads the row once after each step, with no retry and no rescan of its own, so a missing rescan fails it at once.
- Flow-catalog flows: none. New flows: this test case.

Entry (story 15)

- Surface: fixtures and web. Run `gx brief go-test ./testutil/gxfixture ./testutil/gxfixture/loginflows` and expect PASS with no test over 20s. Run `gx brief -C webui playwright claude-login.e2e.ts` and expect every flow to pass (catalog flows 245, 246 and "Claude locked keychain and early warning").
- Flow-catalog flows: 245, 246, "Claude locked keychain and early warning". New flows: none.

## Out of Scope

- Load-aware scheduling, where the queue starts no new agent while the machine is overloaded: the Person chose the smaller version.
- A per-epic agent limit stored on the epic: the Person chose the smaller version.
- A limit on a plain `go test` or `make test`.
- A change to the 20s slow limit, the 60s hang limit or any test timer.
- The other flaky spend-page and limits tests that are not on the map's ticket list.

### Left out

- A setting for the number of heavy test runs or for the list of slow packages.
- A list of known flakes. It is a separate follow-up.
- A list of slow packages measured from past run times.
- Printing a fixture's start error before its cleanup runs. When cleanup is slow, the timeout message names the cleanup, not the first error.
- Waiting for `Working` in the Codex Design session seeding. Only an artificial 1s delay showed it, and the fixture still starts.
- A special case for a heavy-looking run that runs no test, such as `-list`: it waits like any other.
- A Schedule shell action whose own command waits for a slot: the wait counts against its run limit.
- The cut-off label of a run that was killed before this change, when its log is read again.
- Cleanup for a fixture that a lifetime test starts inside the run's process group. A hang kill there leaves its temp folder, and its web build runs until it ends.
- The other fixture and server test waits that no chosen ticket names, those of 60s or more included.
- A slot for a heavy `gx brief go-test` started inside `gx check --kind guards` or `--kind lint`. That check takes no hold but still marks its children.
- A `gx check --full` started inside a heavy direct run: it takes no hold, so it does not run alone.
- An interrupt that ends a `--repeat --parallel` run without `--base` while it waits for a slot and a sibling run is active.
- One time budget for all the waits of one test. Each wait on a `TestMain` fixture gets a full 50s, so several can still pass the 60s hang limit.

## Further Notes

- Inside a gx checkout, `gx check` and `gx brief` run the build of that checkout. A worktree without this change takes no slot and does not count towards the limit until it has the change.
- The chosen backlog tickets are listed in the map's Notes.

## Self-decided design questions

| Question | Choice | Reason |
| --- | --- | --- |
| Can a heavy direct run deadlock with a `gx brief` call inside it? | A heavy direct run marks its children, and a marked `gx brief go-test` takes no slot | As `GX_CHECK_RUN` does for checks, so runs cannot wait on each other forever |
| What happens when a lock or slot file cannot be opened? | The run stops with that error | It never runs without the limit |
| Does stopping a waiting run or restarting the gx server need handling? | No | The kernel frees the locks, and a dead waiter's file is already dropped and removed |
| Does a `gx check` started inside a counted run take a hold? | No | With a cap of 2, a nested check could wait on its own parent |
| One hold per command, or per `go test` run? | Per run | `--repeat --parallel 4` under one hold would break the cap |
| Do the slow-package folders count in other repositories? | Yes | gx already applies its `./server` parallel rule in every repository |
| Does an import path or a path under `-C` count? | Yes, the folder it points to decides | The same run must not wait on one day's spelling and not on another's |
| Which worktree does a waiting `--base` run name? | The caller's | The waiting label matches by the ticket's worktree |
| Can a waiting `--base` or `--against` run be interrupted? | Yes, the wait ends | These runs catch the interrupt, so a blocked lock call would ignore it |
| Where does the waiting line go? | stderr, at once | As `gx check` does; the `--repeat` and `--base` reports are held until the end |
| What does a direct run record as holder? | Nothing | It has no check run id, and "another run" is already the fallback |
| Do the help texts change? | `gx check --help` and `gx brief --help` state the limit | The help must match the behaviour |
| New e2e flows? | None | The changes show in CLI output and Go tests |
