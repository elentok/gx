## Problem Statement

A person who works on gx changes its code and then wants the running server to use it. The web UI can restart the server, but it cannot build the new binary. The person must open a terminal and run `make install` in the Dev checkout first. That is hard from a phone, and the web UI gives no sign that the build failed or that it wrote to a binary the restart does not start.

## Solution

The Restart server dialog gets a "Dev build" card. It shows the Dev checkout path and a Build button. Build runs `make install` in the Dev checkout. The server owns the Dev build, so it goes on when the dialog closes or the page reloads.

The card shows a spinner with the elapsed time, a Cancel build button and a "Show output" section with live output. A failed build opens the output by itself and shows the exit code and the log file path. After a good build the dialog runs the restart check again, shows the new "Next version" and waits for the person to click Restart.

Build is off when `make install` would write to a different binary than the one a restart starts, or when gx cannot find out where it writes. Restart is off while a build runs. The same actions exist as `gx server build`, `gx server build status` and `gx server build cancel`.

## User Stories

### The card

1. As a person with a Dev checkout, I want a "Dev build" card in the Restart server dialog, under the restart check text and above the dialog's buttons, so that I build where I restart.
2. As a person, I want the card to show the Dev checkout path next to Build, so that I know which code gets built.
3. As a person with a release build and no Dev checkout, I want no card, so that the dialog stays as it is today.
4. As a person whose restart check is loading, failed or found a bad config, I want the card to show anyway, so that I can build a binary that fixes it.
5. As a person, I want Build to work during the first restart check and after a failed one, so that I do not wait for a check of the old binary.
6. As a person who clicked Restart, I want the card hidden in the "Restarting..." view, so that I cannot start a build then.
7. As a person with Dev mode on, I want Build to stay available, so that Dev mode does not get in the way.
8. As a person on a phone, I want the card, its buttons and its output to fit the screen, so that I can build from the phone.

### The install target

9. As a person, I want Build disabled when `make install` writes to a different binary than a restart starts, with both paths named, so that I do not build a binary that never runs.
10. As a person who installed the launchd agent, I want the comparison made against the agent's binary, so that it matches what the restart starts.
11. As a person whose paths go through symlinks, or whose binary does not exist yet, I want the two paths compared by where they really point, so that Build is not disabled for no reason.
12. As a person whose server cannot find the install target, because `go` is missing, the check fails, takes too long or prints no usable path, I want Build disabled with the reason, so that I know what to fix.
13. As a person whose earlier build failed and left Build disabled, I want the reason next to the button and the last result and its output below it, so that I can still read what went wrong.

### Running a build

14. As a person, I want Build to run `make install` in the Dev checkout with the server's environment, so that the web does what I do by hand.
15. As a person, I want a spinner and the elapsed time while a build runs, so that I know it is working.
16. As a person who closes the dialog or reloads the page, I want the build to go on, and the dialog to show it when I open it again, so that I can do other work.
17. As a person, I want the dialog's "Cancel" button to read "Close" during a build, so that I do not confuse it with "Cancel build".
18. As a person, I want Restart disabled while a build runs, also when it reads "Restart anyway", so that I do not restart into a half-built version.
19. As a person with two tabs or two devices, I want each open dialog to follow the same build, so that none of them shows an old state.
20. As a person, I want a second build refused while one runs, so that two builds never write at once.
21. As a person, I want a restart refused while a build runs, and a build refused while a restart runs, so that the two never overlap.

### Output

22. As a person, I want a "Show output" section that is closed while the build runs, so that the dialog stays short.
23. As a person who opens it, I want live output in a box of fixed height that starts at the newest line and follows new lines, so that I see what happens now.
24. As a person reading earlier output, I want scrolling up to stop the following and scrolling to the bottom to start it again, so that new lines do not move my place.
25. As a person, I want the output free of colour codes and of overwritten progress text, so that I can read it.
26. As a person, I want the log file path under the output, and the full raw output in that file, so that nothing is lost.
27. As a person, I want old build logs deleted by the log retention setting, with the latest one always kept, so that logs do not pile up.

### Results

28. As a person, I want a failed build to say how long it ran and its exit code, to open the output by itself and to offer "Build again", so that I can find the error and retry.
29. As a person whose build failed without an exit code, I want the reason in the same line, for example "make not found", so that I know why.
30. As a person, I want a good build to say "Build done" with the time and to run the restart check again, with Restart and Build disabled meanwhile, so that I confirm the new version.
31. As a person, I want the new "Next version" and an enabled Restart after that check, with no automatic restart, so that I decide when to restart.
32. As a person, I want an older restart check answer never to replace a newer one, so that the dialog does not show the old version after a build.
33. As a person who opens the dialog later, I want to see the last result, so that I know how the build ended while I was away.

### Cancel and cleanup

34. As a person, I want "Cancel build" to stop `make` and every process it started, so that nothing keeps running.
35. As a person, I want "Cancelled" shown with the time only after the build has really stopped, with output closed and "Build again" offered, so that I can start over safely.
36. As a person who stops or restarts the server from a terminal during a build, I want the build stopped with it, so that no build runs without a server.
37. As a person whose server crashed or was force-killed during a build, I want the next server start to stop the leftover build, so that it does not run unseen.
38. As a person who cancels a build, I want the checkout left clean, so that a cancel does not delete a file git tracks.

### A changed Dev checkout

39. As a person whose config removes or changes the Dev checkout during a build, I want the card to stay with that build's path until it ends, so that I can still cancel it.
40. As a person who changed the Dev checkout, I want no result from the other checkout, and the result back if I return to it, so that a result always belongs to the path on the card.

### CLI

41. As a terminal user, I want `gx server build` to start a build and return at once, so that a script is not blocked.
42. As a terminal user, I want `gx server build status` to show the state and the output, so that I can follow a build.
43. As a terminal user, I want `gx server build cancel` to stop the build, so that I can do from the terminal what the dialog does.
44. As a script author, I want `--json` on all three and a stable reason on every refusal, so that my script can react.

## Implementation Decisions

### The build in the server

- The server gets one Dev build module that owns the state, the process, the output and the log file. The routes, the restart route and the shutdown call it. It sits beside the other server subsystems and does not grow the root server type.
- The state is one of idle, running, done, failed and cancelled. The last result lives in server memory only. A new server starts idle.
- The command is always `make install`, run in the Dev checkout with the server's environment. `make` is found on that environment's `PATH`. There is no config key and no timeout.
- A missing `pnpm` is a failed build like any other.
- A failure without an exit code (`make` not found, the log file cannot be created, `make` killed by a signal) is a failed result with a reason in place of the exit code. The start request itself succeeds.
- `make` runs in its own process group. To stop it, gx sends SIGTERM to the group. After 5 seconds it sends SIGKILL to the group if any member is left, also when `make` has already exited. gx does not walk the process tree. It relies on pnpm to clean up the groups pnpm creates.
- The Dev build and Dev mode share this one stop. Today Dev mode sends nothing once the first process has exited, so Dev mode changes too, and its tests are updated. The system does not reuse a group ID while a member of the group is alive, so gx does not delay collecting the exit status.
- After `make` exits for any reason, gx runs the same stop on its group.
- The build ends when `make` exits. A descendant that keeps the output open does not keep the build running.
- A cancel accepted while `make` runs gives a cancelled result, whatever exit code `make` then returns. The state turns to cancelled only after `make` has exited and its group is empty or got SIGKILL. The cancel request returns at once. A second cancel during that time succeeds and changes nothing.
- A server stop or restart stops the build the same way. It waits until `make` has exited and its group is empty or got SIGKILL.
- gx records `make`'s process ID and process start time on disk while a build runs. At the next start, before it serves requests, the server stops that process group only if both still match. If `make` is gone, gx signals nothing. The stopped leftover leaves no result.
- gx adds no protection against a half-written binary. Build again replaces a bad copy.
- A build does not take an agent slot.

### Install target

- The server asks `go list -find` for the install target of the main package in the Dev checkout, with the server's environment and a time limit. The check runs when the build state is read and again at start. While a build runs, a read reuses the target found at start. When no build runs, reads that arrive together share one check.
- The target is unknown when `go` is missing, the check fails or times out, or it prints no path or a relative path. The state then carries the reason, with the text `go` gave when there is one.
- The target is compared with the binary the restart check names. With the launchd agent installed that is the binary in the agent definition, else the server's own binary. The restart module stays the one place that names this binary. If it cannot name one, the target counts as unknown.
- Symlinks are resolved on both paths. For a path whose file does not exist yet, the folder is resolved.

### Routes and CLI

- `GET /v1/dev-build`, `POST /v1/dev-build/start` and `POST /v1/dev-build/cancel`, on both the web and the CLI socket. They use the existing web read and web write checks, so any logged-in web session can build.
- The matching verbs are `gx server build status`, `gx server build` and `gx server build cancel`, all with `--json` (ADR 0028). Start returns at once. A refusal without `--json` follows the other server write verbs.
- Refusals are results. Start refuses with `no-checkout`, `in_progress` (a restart is already running), `build-running`, `target-unknown` or `target-mismatch`, in that order of precedence. Cancel refuses only with `no-build`, so it works also after the Dev checkout is gone.
- The read answers with the state, the checkout it belongs to, the elapsed or final time, the exit code or failure reason, the last 500 output lines, the log file path, the install target, the restart binary and why Build is off. The elapsed time does not depend on the browser's clock. The read also tells two builds apart, so a dialog can see that a new one ended.
- While a build runs, the read reports that build and its checkout, whatever the current Dev checkout setting says. When no build runs, it reports the last result only if it belongs to the current Dev checkout, and idle otherwise. The result stays in memory, so it comes back if the setting returns to that checkout. The web and the CLI therefore agree.
- The server sends a `dev-build-changed` event when the state changes, and, rate limited, while output arrives. A client reads the route again. Build output stays out of the snapshot. There is no new stream route.
- The restart route (web and `gx server restart-now`) refuses with `build-running` while a build runs, before it runs the restart check. Start and restart share one guard, so the two can never start together. A refused or failed restart request releases it. `gx server restart` and `gx server stop` still work and stop the build.

### Output and logs

- The full raw output of each build goes to its own file under the state directory's `logs/build/`.
- The read route removes colour codes and keeps only the last carriage-return segment of each line.
- Build logs follow the existing log retention setting and are pruned at the same times as the agent logs. The latest build log is always kept.

### Web UI

- The Dev build card is its own component inside the Restart server dialog. The approved mock is `$(gx tickets root)/build-from-webui/mocks/01-mock-dev-build-states.html`. The mock wins on look and the decisions here win on behaviour. The built parts carry the mock's part names.
- The dialog reads the build state when it opens, and again on `dev-build-changed`, on `dev-changed` and after the event stream reconnects. The card shows when there is a Dev checkout or a build is running. Before the first read answers, the card shows only when the snapshot's `dev.has_checkout` is true. After that, the read decides. It is hidden in the "Restarting..." view.
- Until the first read answers, Build is disabled. If the read fails, the card shows the error and Build stays disabled.
- Build is disabled only when the install target is unknown or differs, during the second restart check, and before the first read answers. While a build runs the button reads "Cancel build". After a failed or cancelled build it reads "Build again".
- The mismatch text reads "Build is off. `make install` writes to <target>, but a restart starts <binary>." The unknown case reads "Build is off." and the reason. Both show as errors next to the disabled button. An earlier result and its output stay below.
- A refused start shows the refusal message in the card, and the card reads the state again. No message sends the person to the TUI or to a terminal.
- The status lines are "Building... m:ss", "Build done in m:ss.", "Build failed after m:ss (exit code N).", the same line with the reason in the brackets, and "Build cancelled after m:ss.". Minutes keep counting past 59.
- "Show output" is closed by default. It opens by itself when a build failed and has output, also when the dialog opens on that result. gx never closes what the person opened during the same build. A new build starts closed. The toggle shows when there is output or a log file.
- The output box has a fixed height. It opens at the newest line and follows new lines. Scrolling up stops the following, and scrolling back to the bottom starts it again. The chat already does this, and both use one shared piece of logic.
- The checkout and log paths show as the server reports them.
- When the dialog learns of a good build that ended after its latest restart check started, it runs the check again. During that second check "Next version: ..." shows, the card says "Checking the new version...", and Restart and Build are disabled. An older check answer never replaces a newer one. A check that fails then shows the existing restart check error, and Build works again.
- During a build the dialog's "Cancel" reads "Close". Closing the dialog never stops a build.

### Web build step

- The web build never deletes `webui/dist/.gitkeep`. The Vite config turns off `emptyOutDir` and adds a build-only plugin whose `renderStart` hook, ordered first, removes every entry of the output folder except `.gitkeep`. The Makefile's `touch` of that file goes away.

### Pauses and schema

- A Dev build adds no pause kind and no new way into one, so ADR 0042 does not apply. A failed or cancelled build blocks nothing. A running build only refuses a restart, and "Cancel build" in the dialog ends that.
- No ticket or epic schema changes, so there is no migration step. There is no new config key.

## Testing Decisions

- A good test drives what a person or script can see: the dialog, the HTTP responses, the CLI output and exit codes, the log file and the processes left running. It does not check which internal function ran.
- The first seam is the server route tests, with a fake `make` and a fake `go` first on `PATH`. The fakes can hold, succeed, fail, print lines and start child processes that ignore SIGTERM. These tests cover the states, the refusals and their order, the install target cases, the output cleaning, the log files and their pruning, the restart refusal, cancel, server stop, the leftover build and the changed checkout. The CLI parity test covers the three verbs.
- The second seam is the web e2e suite on a new gxfixture scenario, `dev-build`. It is built like `dev-mode` (a temporary Dev checkout and fake binaries on `PATH`) plus the control files of the `restart` scenarios. Flows steer the fake `make`, the fake `go` and the restart check through control files. The scenario also lets a person stop, start and restart its server. The shape `mismatch` makes the install target differ from the restart binary, and the shape `no-checkout` has no Dev checkout.
- Tests wait on states and events, never on fixed sleeps. The 5 second kill wait is shortened or injected where a test needs it.
- No test runs the real `make install`.
- Prior art: the restart dialog flows and the restart scenarios, the `dev-mode` scenario and its fake pnpm, the Dev mode server flow tests, and the restart check tests.

## Verification

New flows run on the new `dev-build` scenario and become implementation tickets. The new flows are:

- **A. Dev build card.** Card place, path, labels, phone width, first check slow and failed, Dev mode on, no checkout.
- **B. Dev build runs.** Build, spinner, Close label, Restart disabled, close, reload and second page, output toggle and follow.
- **C. Dev build succeeds.** Second check, new version, Restart, later reopen, older check answer.
- **D. Dev build fails.** Exit code, no `make`, output opens, log path, Build again, 390 px.
- **E. Dev build cancel.** Cancel build, cancelled state, Build again.
- **F. Dev build off.** Mismatch, unknown target, earlier failed result under a disabled Build.
- **G. Dev build changed checkout.** Remove and change the checkout during and after a build.

CLI checks run against the temporary server of the `dev-build` scenario.

1. Flow A. Run restart flows 129 and 130 so the dialog still works. Mock state `idle`.
2. Flow A checks the path text. Mock state `idle`.
3. Flow A on shape `no-checkout`: no card. `gx server build --json` answers `refused: true`, reason `no-checkout`.
4. Flow A with a slow check, a failing check and a bad config: the card shows in each.
5. Flow A with a slow first check: Build is enabled and starts a build. It also starts one after a failed check.
6. Flow C clicks Restart after a build: the "Restarting..." view has no card.
7. Flow A holds the fake `pnpm` in its install step (control `Install: hold`) and turns Dev mode on with `gx server settings-set --set server.web.dev-frontend=true`, so Dev mode is on and the built gx UI still serves; server test: start succeeds with Dev mode on. Run the `dev-mode` flow.
8. Flows A and D at 390 px with no sideways scroll. Mock state `failed-phone`.
9. Flow F on shape `mismatch`: Build disabled, both paths shown. CLI: `gx server build --json` answers reason `target-mismatch`. Mock state `mismatch`.
10. Server test: an injected restart binary that stands in for the launchd agent's binary and differs from the server's own gives `target-mismatch`, and one equal to the target allows a start. `cmd/serverctl` test: with the agent installed, `restartBinary` returns the program in the agent definition.
11. Server test: a symlinked target, a symlinked restart binary and a target file that does not exist yet all match; two different files do not.
12. Server test: `go` missing, a failing check, a slow check, empty output and a relative path each give `target-unknown` with a reason. Flow F shows the reason with Build disabled.
13. Flow F: fail a build, then break the fake `go`: the reason, the failed line and the output all show.
14. Server test: the fake `make` records its argument `install`, its folder and an environment variable of the server. A missing `pnpm` from the fake gives a failed result. Flow B starts a build.
15. Flow B. Mock state `running`.
16. Flow B closes the dialog, reopens it and reloads the page (one declared reload): the same build shows with its elapsed time. `gx server build status --json` reports running.
17. Flow B: the button reads "Close" during the build and "Cancel" after it. Mock state `running`.
18. Flow B, once with a passing check and once with a failing dry run: Restart is disabled during the build.
19. Flow B with a second page: both change state without a reload.
20. Server test and CLI: a second `gx server build --json` answers reason `build-running`.
21. Server test: `POST /v1/restart` during a build answers `build-running` and runs no check; `gx server restart-now` during a build exits non-zero with that reason; a start during a restart answers `in_progress`; after a refused restart a build starts.
22. Flow B. Mock state `running`.
23. Flow B opens the output, sees the last line, appends lines and sees the newest one. Mock state `running-output`.
24. Flow B scrolls up, appends lines and sees the same position, then scrolls to the bottom and sees following start again.
25. Server test: colour codes are gone and only the last carriage-return segment of a line is returned.
26. Server test: the log file holds the raw output, more than 500 lines, and the read returns the last 500. Flow D checks the shown path against `gx server build status --json`. Mock state `running-output`.
27. Server test: with a short `server.log-retention`, old build logs are removed at start and on a settings change, and the latest stays.
28. Flow D. Mock states `failed` and `failed-phone`.
29. Server test: no `make` on `PATH`, an unwritable log folder and a `make` killed by a signal each give a failed result with a reason. Flow D shows "make not found" in the line.
30. Flow C. Mock state `checking`.
31. Flow C: after the check the new version shows, Restart is enabled, and the server instance is unchanged until the click. Mock state `done`.
32. Flow C: hold the first check slow, finish a build, and release both checks; the dialog shows the new version.
33. Flow C closes the dialog after a build and reopens it: the done line shows. Flow D does the same for a failed result with output open.
34. Server test: cancel a fake `make` with children, one of which ignores SIGTERM; no process of the group is left, also when `make` exits at once on SIGTERM. Dev mode test: stopping a fake `pnpm` that exits at once and leaves a child that ignores SIGTERM leaves no process. Flow E. `gx server build cancel` exits 0, and a second run after the end answers reason `no-build`.
35. Server test: the state stays running until `make` has exited and its group is empty or got SIGKILL, and a `make` that exits 0 after a cancel is cancelled. Flow E. Mock state `cancelled`.
36. Server test: a server stop during a build leaves no build process. CLI: start a build, run `gx server restart`, and find no build process and an idle status.
37. Server test: start a server with a record of a live process group and it is stopped; with a wrong start time, or with the recorded process gone, nothing is signalled.
38. CLI check in the built worktree: add a stale file to `webui/dist`, run `make web-build`, then the stale file is gone, `.gitkeep` and the public files are there, and `git status --porcelain` is empty. Run `make web-build` again, interrupt it during the Vite step, and `git status --porcelain` is still empty.
39. Flow G: remove, then change, `server.web.dev-dir` during a build: the card keeps the build's path and Cancel works. Server test: cancel succeeds with no checkout.
40. Flow G: after a build, change the checkout and see no result; change it back and see the result. Server test for the same through the read route.
41. CLI: `gx server build` exits 0 while the fake `make` still holds.
42. CLI: `gx server build status` shows idle before any build, then running with output, then the result.
43. CLI: `gx server build cancel` during a build exits 0 and the status turns cancelled.
44. CLI: each of the three verbs with `--json` prints parseable JSON; each refusal carries `refused: true` and its reason. The parity test passes.

**Mock states**

- `$(gx tickets root)/build-from-webui/mocks/01-mock-dev-build-states.html`, state `idle`, width 560, scenario `dev-build`, parts `next-version`, `build-card`, `build-button`, `restart-button`, `close-button`.
- `$(gx tickets root)/build-from-webui/mocks/01-mock-dev-build-states.html`, state `mismatch`, width 560, scenario `dev-build` shape `mismatch`, parts `next-version`, `build-card`, `build-button`, `status`, `restart-button`, `close-button`.
- `$(gx tickets root)/build-from-webui/mocks/01-mock-dev-build-states.html`, state `running`, width 560, scenario `dev-build`, parts `next-version`, `build-card`, `build-button`, `status`, `restart-button`, `close-button`.
- `$(gx tickets root)/build-from-webui/mocks/01-mock-dev-build-states.html`, state `running-output`, width 560, scenario `dev-build`, parts `next-version`, `build-card`, `build-button`, `status`, `output`, `restart-button`, `close-button`.
- `$(gx tickets root)/build-from-webui/mocks/01-mock-dev-build-states.html`, state `failed`, width 560, scenario `dev-build`, parts `next-version`, `build-card`, `build-button`, `status`, `output`, `restart-button`, `close-button`.
- `$(gx tickets root)/build-from-webui/mocks/01-mock-dev-build-states.html`, state `cancelled`, width 560, scenario `dev-build`, parts `next-version`, `build-card`, `build-button`, `status`, `restart-button`, `close-button`.
- `$(gx tickets root)/build-from-webui/mocks/01-mock-dev-build-states.html`, state `checking`, width 560, scenario `dev-build`, parts `next-version`, `build-card`, `build-button`, `status`, `restart-button`, `close-button`.
- `$(gx tickets root)/build-from-webui/mocks/01-mock-dev-build-states.html`, state `done`, width 560, scenario `dev-build`, parts `next-version`, `build-card`, `build-button`, `status`, `restart-button`, `close-button`.
- `$(gx tickets root)/build-from-webui/mocks/01-mock-dev-build-states.html`, state `failed-phone`, width 390, scenario `dev-build`, parts `next-version`, `build-card`, `build-button`, `status`, `output`, `restart-button`, `close-button`.

## Out of Scope

- A "Build and restart" button or any automatic restart after a build.
- A separate gear menu item for the build.
- A config key for the build command, and a build timeout.
- A lock or a refusal between the Dev build and Dev mode.
- Protection against a half-written `gx` binary.
- A page reload or warning after a build that changes web dependencies.
- Keeping the last result across a server restart.
- A progress percentage.
- Any TUI change.
- A notification when a build ends.

## Self-decided design questions

| Question | Choice | Reason |
| --- | --- | --- |
| Which start refusal wins when several apply? | `no-checkout`, `in_progress`, `build-running`, `target-unknown`, `target-mismatch`. | The cheap and most basic causes come first, and no `go` run is needed for them. |
| Can cancel refuse with `no-checkout`? | No, only `no-build`. | A running build must stay cancellable after the checkout is gone. |
| What if `make` exits 0 after an accepted cancel, or cancel comes twice? | The result is cancelled. The second cancel succeeds and changes nothing. | The person asked to stop, and the build still runs at that moment. |
| Does a child that holds the output open keep the build running? | No. The build ends when `make` exits. | A stray process must not block Restart. |
| When does the next start stop a leftover build? | Before it serves requests. | No new build or restart can race the leftover. The delay is at most about 5 seconds. |
| What if the restart binary does not exist, or none can be named? | A missing file is compared through its folder. No name counts as unknown. | A build that restores a deleted binary must stay possible. |
| Does the CLI also hide a result from another checkout? | Yes, the read route applies the rule. | The web and the CLI show the same state (ADR 0028). |
| What does the card show before the first read, or when the read or a start fails? | Build disabled until the read answers. The error or refusal message shows in the card. | The restart dialog already shows its errors in place. |
| Does the output stay open when the build ends? | gx never closes what the person opened. A new build starts closed. | Closing it would take away text the person is reading. |
| Is the output toggle shown with no output? | It shows when there is output or a log file. It opens by itself only with output. | The log path sits under the output, so it must stay reachable. |
| Are paths shortened with `~`, as the mock's sample text shows? | No, they show as the server reports them. | The restart log path shows the same way. |
| When are old build logs pruned? | At the same times as agent logs. | One retention setting behaves in one way. |
| Is there a notification when a build ends, or a TUI view? | Neither. | The map asks only for the dialog and the CLI. |

## Further Notes

- Findings from real runs on macOS with go1.27.4, pnpm 12.8.1 and Vite 7.3.7 stand behind the install target check, the stop method, the web build step and the choice to add no Dev mode lock. Linux, other pnpm versions and a cut-off copy of the binary were not covered.
- A run in a temporary folder with go1.27.4 showed that `go list -find` exits 1 with a conflict marker above the package line or with a broken `go.mod`, and still prints the target with a syntax error inside a function body. A bad merge can therefore fail a build and also disable Build. Story 13 covers that.
- With an empty module cache `go list -find` can download modules, which is why the check has a time limit.
- The implementer picks: the names of Go types, components, wire fields and the process record file; the build log file name; the time limit of the install target check; the output event rate; the wording of refusal messages and of CLI text output; and the names of the fixture control files.
