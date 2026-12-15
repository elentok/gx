# Fixture flow time (faster-go-tests/04)

Question: where does a slow `gxfixture` flow test spend its time, and which speed-ups would cut it?
Code read at commit `0974fd1b3` (branch `faster-go-tests-design`). Baseline numbers come from
`docs/research/test-suite-baseline-2026-12-14.md` (capped full run, `-p 3 -parallel 4`, contended).
Three single-test runs were made on a quiet-ish machine; see `Probe commands`.

## Summary

- A fixture test is mostly fixture start plus seeding. The test body is usually a few `gx` calls.
- Most of the baseline seconds are contention, not work. The same test alone ran 2x to 13x faster
  (table below). Fewer processes per fixture helps both the quiet and the loaded case.
- Fixed sleeps are small: about 28 s summed over the whole `gxfixture` tree (list below).
- `testing/synctest` cannot help the fixture flows. The server is a separate process, and a bubble
  covers one process. The clock seam there is an env knob (`GX_PROMPT_GRACE`, `GX_FAST_PACING`, ...).
- Sharing: the harness already shares 3 read-only fixtures in `designflows`. The same pattern fits
  a few more places. Servers cannot be shared across tests that change state.
- Best clean fixes, in order: (1) test seed shapes at the seed layer, not through a server;
  (2) share read-only fixtures per scenario+shape; (3) poll through the in-process `apiclient`, not
  a spawned `gx`; (4) replace fixed negative sleeps with a "delivery settled" signal;
  (5) add phase timing to `gxfixture` so the next round has real numbers.

## What was measured

Quiet-machine runs (one test each, `gx brief go-test -count=1 -v -run '^TestX$'`):

| Test | Baseline (capped) | Alone | Ratio | Notes |
| --- | --- | --- | --- | --- |
| `webflows` `TestDeliverCards` | 49 s | 14.8 s | 3.3x | start + seed 4.7 s, sends 8.2 s, rest stop |
| `limitsflows` `TestLimitBurnFixture_ShapesSeedTheHistory` | 71 s | 36.2 s | 2.0x | 5 sequential fixtures, 6.7-7.5 s each |
| `launchtest` `TestReclaim_DeadClaimWithWorkPauses` | 59 s | 4.6 s | 13x | 6 in-process server lifecycles, 1.0-1.6 s each |

Per-package prep before the first test (alone, outside every test's time):

- `limitsflows`: 30.5 s from package start to the first `=== RUN`.
- `webflows`: 67.6 s. This is test-binary compile plus six `go build` calls in `prepareBinaries`
  (`testutil/gxfixture/fixturetest/fixturetest.go:108-120`).
- `scripts/test.sh:58-64,104,123` builds the six binaries once and sets `GX_TEST_FIXTURE_BIN_DIR`,
  so a full run skips this. A standalone `go test` of one fixture package pays it each time.
  I did not check whether the `gx check` partial runs set the variable.

Contention is the biggest single factor. In the baseline run all `-parallel 4` tests of a package,
3 packages, and two other `go test` runs share 12 cores and one process table.

## Where a slow fixture test spends its time

No phase timing exists, so the split below is from code plus the three runs. Numbers marked
(est.) are estimates, not measurements.

Fixture life (`testutil/gxfixture/main.go:197-298`, `startup.go`, `serve.go`, `seed.go`):

1. Temp root, pid file, binaries. `installBinaries` (`startup.go:46-106`) only symlinks when the
   test passes the prebuilt binaries. With none given it runs `go build` per fixture
   (`fakebin/fakebin.go:12-21`). Test harness always passes them, so about 0 s here.
2. Git setup. `seed.go:147-151` runs `git init/add/commit` (3 spawns) for `repo`; `initRepo`
   (`seed.go:352-366`) does 3 more per own repo; `commitStore` (`migrate.go:33-43`) 3 more. About
   6-9 git spawns, roughly 0.1-0.3 s (est.). Not a bottleneck on its own.
3. Seed files. Ticket store, config, `servertest.WriteTicketFile` and similar are plain file writes.
   Small.
4. Server start. `exec gx server`, then `waitReady` (`main.go:372-397`) sleeps 200 ms, then polls
   every 200 ms by spawning `gx server status --json`. Then `websignin.Setup` does the real setup
   routes over TLS (argon2id, 19 MiB, 2 passes: `webauth_store.go:30-32`, tens of ms (est.)).
   The 200 ms poll adds 0.1-0.3 s of overshoot per fixture (est.).
5. Seeding that needs the running server. This is the large part for scenarios with sessions or a
   queue. `seedSessions` (`sessions.go:40-58`) creates sessions one at a time, each settled
   before the next: `gx agents create` (spawn) then a 100 ms poll of the API until the fake agent
   reaches Idle (`sessions.go:545-565`). Each session starts a real pty holder process and a fake
   agent. I estimate about 1 s per session on a quiet machine (est.). `TestDeliverCards` has 3
   sessions and its start+seed took 4.7 s, which fits. `seedSessionsTogether` (`sessions.go:63-90`)
   already settles in parallel for `SettleSessionsTogether` scenarios; the others stay serial.
   A queued ticket (`Queue:`) makes the server create a worktree and launch a held agent
   (`limit-burn`: `catalog/scenarios.go:92-99`, one queued codex ticket, `Hold: true`). That alone
   explains about 7 s per `limit-burn` fixture, although the `ShapesSeedTheHistory` check never
   reads the run.
6. `LivePages` and `buildOutput` (`main.go:278-279`): two API reads. Small.
7. Stop. `Running.Stop` SIGTERM and wait; the fixture `stopHolders` walks the whole root
   (`shutdown.go:40-89`) and `removeAll` removes it. Typically 0.1-0.5 s (est.).

Test bodies:

- `r.Gx(t, ...)` spawns the `gx` binary each time: 218 call sites in `gxfixture` tests; only 13 use
  the in-process `apiclient`. Poll loops spawn per tick: `TicketStatus` (`fixturetest.go:449-461`,
  1 s tick), `waitCard` (`:614-627`, 500 ms tick), `TestDeliverCards` (`cardscenario_test.go:45-56`,
  200 ms tick, 3 in parallel, so about 120 spawns in 8 s). `sessions.go:545-548` already says a
  spawned `gx` per poll "dominated the scenario's start-up" and uses `apiclient` for that reason.
  Cost per spawn is not measured.
- Product timers behind env knobs. `TestDeliverCards` "send-failed" took 8.2 s: the grace is 2 s
  (`catalog/deliverscenarios.go:24`, `GX_PROMPT_GRACE`) and the nudge loop runs it up to
  1 + 3 nudges (`agentrunner/deliver/nudge.go:29`, `NudgeCaps{Nudges: 3}`), about 8 s. That is real
  product time, not harness overhead.
- Fixed sleeps inside gxfixture test bodies (all of them over 1 s):

| Sleep | Where | Why | Summed |
| --- | --- | --- | --- |
| 8 s | `webflows/deliverscenarios_test.go:38` | absence of a card, "4x the 2 s grace" | 8 s |
| 4 s x 3 | `webflows/prflow_test.go:80` (`assertNotStamped`) | open PR epic must stay unmerged | 12 s |
| 3 s | `limitsflows/limitburn_test.go:291` | let a usage poll see the baseline line | 3 s |
| 1 s | `designflows/ready_test.go:29`, `limitsflows/disk_test.go:71`, `deadsessions_test.go:216` | misc | about 3 s |
| 2 s | `storm_test.go:111` | storm | 2 s |

These total about 28 s summed, against about 2,400 s for the five fixture packages. They run in
`t.Parallel()` tests, so wall time is less. Polls are the other waits: 100-500 ms ticks with 30-90 s
caps (`fixturetest.go:465,616`); these cost only the tick overshoot.

Other fixed costs in `fixturetest`:

- `maxParallelTests = 4` (`:128`) and `maxParallelLaunches = 4` (`:243`) with a 20 ms slot poll
  (`:246`). A launch slot wait is real queue time under `-parallel 4` across 3 packages.
- `TestBudget = 50 s` (`:158`). It is a cap, not a cost.

## Sharing one fixture server or one seeded repo

What already exists: `designflows/harness_test.go:58-86` starts 3 fixtures in `TestMain` and
`sharedBlocked`, `sharedWorkspaces`, `sharedProjectNames` hand them to parallel read-only tests
(`commandsscenarios_test.go:59-68`, `workspaces_test.go:44-53`, `projectnames_test.go:14-24`). A
`-run` that skips them skips the start (`fixturetest.RunMatches`, `fixturetest.go:43-46`). No other
fixture package does this.

Same scenario and same shape started many times, by package (from `start(...)` calls):

- `limitsflows`: `spend-page` x9 (mostly different `--shape`), `stats-page` x8 (same default shape),
  `limit-burn` x4, `spend` x3, `restart-projects` x3, `migrate-pending` x3.
- `loginflows`: `claude-login` x13 (default shape x8, others `--shape`).
- `webflows`: `judge` x14, `epic-diff` x7, `epic-waiting` x6, `dev-build` x6 (shapes vary).
- `designflows`: `paused` x3, `design` x3.

What blocks sharing, from the code:

- State a test changes. Ticket status and queue (`gx tickets set`, `server queue add`), sessions
  (`agents prompt/create`), the held-agent file (`Hold`, `r.HoldFile`), fake-agent control FIFOs, the
  disk and health control dirs (`SetDisk`), server restarts (`/v1/restart`, `limitsflows/statspage_test.go:239`,
  `DataSurvivesWebRestart`), `Stop`. A test that does any of these needs its own server.
- Seed shape. `--shape` and scenario flags decide the seed and the server env at start
  (`startup.go:121-193`, `seedBeforeStart`). Different shapes are different servers.
- Per-server env that tests flip: `GX_PROMPT_GRACE`, `GX_STALL_THRESHOLD`, `GX_FAST_PACING`,
  `GX_AUTO_ADVANCE_DELAY`, `GX_COMMAND_LIST_AGE` (`startup.go:122-170`, `:417`).
- Ports. Not a blocker: each fixture takes a free port by `freePort()` (`scenarios.go:33-40`; a
  small bind race between free and listen, noted not fixed) and each uses a Unix socket under its
  own state dir (`server.SocketPath(f.stateD)`).
- HOME. Not a blocker: `isolatedEnv` (`env.go:28-76`) gives every fixture its own `HOME`, `XDG_*`,
  `GIT_CONFIG_GLOBAL=/dev/null`, and PATH bin dir. Sharing one fixture shares those too, which is
  the point. Two servers on one HOME is what must never happen.
- One seeded git repo across fixtures is not needed: the repo is created under each fixture's root
  and costs about 0.2 s (est.). A template copy would save little and would break "worktrees
  inherit the fake worker config" (`seed.go:144-146`).

Candidates that need no new design (read-only, same scenario+shape): `stats-page` default shape
(`statspage_test.go:32`, `:143` read; `:247` restarts so it stays separate; `statspage_claude_test.go`
has 5 more starts, 2 of which restart), the read-only `claude-login` default-shape tests
(`claudelogin_test.go:28` and similar; those that `Turn`/`Die`/log out change state and stay
separate), `paused` x3 and `design` x3 in `designflows` if they only read. I did not read every
test body; each needs a read-only check first.

The ordering risk is a flake: a shared fixture that a test mutates breaks its siblings. The
existing 3 shared fixtures state "read-only" in the doc comment; keep that rule and make the
helper hand out a view that has no `Stop` (today the `designflows` helpers return the full
`*running`, so nothing prevents a test from calling `Stop` or a write).

## Waits: synctest or an injected clock

- Fixture flows: not applicable. `synctest.Test` makes a bubble inside one process. The fixture
  runs `gx server` as a child process with real sockets, ptys and exec'd fake agents, and the test
  talks to it over a Unix socket and HTTPS. Time in a bubble does not advance while goroutines are
  in network I/O or a syscall, and a child process has its own clock. The right seam for these is
  the env knob already used: `GX_PROMPT_GRACE=2s` (`cmd/serverctl/server.go:304`), `GX_FAST_PACING`,
  `GX_STALL_THRESHOLD`, `GX_AUTO_ADVANCE_DELAY`.
- `servertest` in-process tests (`server/merge`, `askflows`, `launchtest`): partly. The harness
  already scales the server's sleep: `h.cfg.Sleep` runs `d/100` with a 300 ms floor for waits of
  1 s or more (`server/servertest/start.go:104-115`), and shortens polls to 100-200 ms
  (`:130-136`). These tests still use real unix sockets, real git, and real pty holder processes
  (`ptyrunner.go:167-186`), so a whole server in a bubble is not workable. A `synctest` bubble fits
  only the pure timer logic around a fake (see below).
- Already clock-injected: `deliver.PromptWithNudge(p, text, caps, deadline, now, report)`
  (`agentrunner/deliver/nudge.go:215`) takes `now`, and its tests drive a fake clock
  (`agentrunner/deliver/nudge_test.go:451-479`). So the 45 s/2 s grace logic is already tested
  without real time. `TestDeliverCards` repeats that logic through a full fixture and checks only
  the card Kind mapping. That check could be a server-level in-process test (no child process).
- One real `synctest` use today: `server/sessions/agentlogs/agentlogs_test.go:6,13`. It shows the
  Go 1.27 feature is available here.
- Negative waits (fixed 8 s, 4 s x3): the right fix is a positive signal, not a clock. The test
  needs "delivery is over" (the server logs/state when `PromptWithNudge` returns). Then assert
  absence once. Lowering the grace to cut the sleep risks a false pass on a loaded machine, which
  `gx-go-tests` warns against ("Quiet windows", "Short timers").

## Speed-ups, ranked

Estimates are seconds of summed baseline test time (contended) unless noted. "Alone" is measured
or scaled from the three runs.

1. Test seed shapes at the seed layer. `TestLimitBurnFixture_ShapesSeedTheHistory` starts 5 full
   fixtures (each queues a codex ticket and launches a held agent) to check numbers that
   `limitseed.Shapes[shape](now)` produces (`limitburn.go:106-110`). Assert on the seed output
   directly (milliseconds), and keep one fixture test to prove the server loads a seeded shape.
   Saves about 36 s alone, about 60-70 s in a capped run. Clean and correct: it tests the seed
   where the seed lives, and the load path once.
2. Share read-only fixtures per scenario+shape, as `designflows` does for three. Each removed start
   saves one start (about 5-7 s alone, 10-20 s contended). A rough count of the clear cases
   (`stats-page` x2-3, `claude-login` default x3-4, `paused`/`design`, `host-files`, `dev-mode`)
   is 8-12 starts: about 60-80 s alone, 120-250 s contended. Needs a read-only check per test.
3. Poll through an in-process client, not a spawned `gx`. Add `Running.Client()` over `r.Socket`
   (`apiclient.New(r.Socket)`, already used in 13 tests and by the fixture's own seeding) and
   switch the poll loops (`TicketStatus`, `waitCard`, `WaitStatus`, `TestDeliverCards`). About 20
   poll sites. The saving is spawn count times spawn cost; the spawn cost is not measured. Lower
   CPU also cuts contention, which is the 2x-13x factor above.
4. Settle sessions in parallel in every seeding path. `seedSessionsTogether` exists but only
   `SettleSessionsTogether` scenarios use it. For a scenario with N sessions the start drops from
   about N to about 1 session start-ups. `TestDeliverCards` has 3 sessions: about 2 s alone. Check
   each scenario for a creation-order dependency first (the comment at `sessions.go:60-62` says
   creation is still serial, which keeps list order).
5. Drop the queued launch from scenarios whose tests never read it (`limit-burn` default shape:
   a variant with `Queue: nil`). About 3-5 s per fixture (est.). Better done by splitting the
   scenario than by adding a flag to `limit-burn` that tests can forget.
6. Replace the fixed negative sleeps (8 s + 3 x 4 s + 3 s) with a settled signal; saves about 20 s
   summed, about 8 s of wall in the slowest of those tests.
7. Exchange `waitReady`'s spawn-per-poll (`main.go:382`) for a dial-or-HTTP probe of the socket in
   the fixture process (it already links `apiclient`). Saves about 0.1-0.3 s per fixture (est.),
   times about 550 start calls in the five fixture packages (68 designflows, 91 webflows, 53
   limitsflows, 25 loginflows, 315 in the root package) is about 100 s of summed time (est.).
8. Do not rely on lower grace/settle values to shorten flows: the code comments record that a
   tighter grace failed under load (`agentrunner/deliver/nudge.go:26-28`).
9. `askflows` builds `gx` once per package inside the first test that needs it
   (`server/sessions/askflows/askhook_test.go:29-50`, a `go build` of the whole module charged to
   one test) and does not use `GX_TEST_FIXTURE_BIN_DIR`. Reuse the shared binary dir for it, or
   build it in `TestMain`. That removes the build seconds from the test's time (the build time was
   not measured here).
10. Add phase timing to `gxfixture` (one stderr line per phase: root, binaries, git, server ready,
    web setup, each seeded session, output). With it, the next round can measure rather than
    estimate. Not done here: this ticket reads code and does not edit it.

## Not checked

- Per-phase seconds inside the fixture: no instrumentation exists, no run was spent on a probe
  binary.
- Cost of one `gx` spawn.
- `server/merge`, `mergeflows`, `askflows` bodies beyond the harness: they use the in-process
  `servertest` harness. From the one `launchtest` run, a server lifecycle is about 1-1.6 s alone,
  so the 445 s of `server/merge` is likely contention for the most part. Not measured for `merge`.
- Whether the `gx check` partial runs set `GX_TEST_FIXTURE_BIN_DIR`.
- Which `claude-login`, `paused`, `design` tests are read-only (not read in full).

## Probe commands

```sh
S=<scratchpad dir>
cd <repo>/testutil/gxfixture/webflows
gx brief go-test -count=1 -v -run '^TestDeliverCards$' .
cd <repo>/server/sched/launchtest
gx brief go-test -count=1 -v -run '^TestReclaim_DeadClaimWithWorkPauses$' .
cd <repo>/testutil/gxfixture/limitsflows
gx brief go-test -count=1 -v -run '^TestLimitBurnFixture_ShapesSeedTheHistory$' .
# per-test timeline: the brief log path is the last line of each run. Read the
# "run" and "pass" events and their Time/Elapsed fields:
rg -o '"Time":"[^"]+","Action":"(run|pass|start)","Package":"[^"]+"(,"Test":"[^"]+")?(,"Elapsed":[0-9.]+)?' <brief log path>
```
