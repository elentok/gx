# Agents can start, use and stop a fixture with ready-made commands

## Problem Statement

An Agent that needs a throwaway gx server builds the steps by hand, in every session.

- It starts the fixture with `&` or a background shell, and writes its own wait loop. When the fixture dies, the loop runs until the shell timeout. Codex has no background shell call at all.
- It stops the fixture with a broad `pkill`, which can hit another session's fixture. `gxfixture stop` prints `requested stop` and returns while the processes still run.
- To run one gx command against the fixture, it rebuilds `HOME` and the `XDG_*` variables.
- The start output and the sourced env hold the login secrets, and they end up on screen.
- The browser that `gxfixture open` signs in is often gone at the next command. In the Codex sandbox no browser starts at all.

## Solution

`testutil/gxfixture` gets the missing commands. An Agent, in Claude and in Codex, does each job with one command from the worktree root:

- `go run ./testutil/gxfixture start <scenario>` returns when the fixture is ready, or fails at once with the reason.
- `go run ./testutil/gxfixture gx <scenario|pid> <gx arguments>` runs a gx command against it. This also reads the server log.
- `go run ./testutil/gxfixture open <scenario|pid>` signs a browser in. The browser stays open, and `playwright-cli -s=<browser_session>` drives it with no sourced env.
- `go run ./testutil/gxfixture stop <scenario|pid>` returns when the server and its agents are gone.

Normal output never shows the fixture's cookie, password or TOTP secret. The gx skills teach only these commands. There is no `gx fixture` command, and no fixture code ships in the installed gx.

## User Stories

1. As an Agent, I want `gxfixture start` to return when the fixture is ready, so that I need no `&`, background shell or wait loop.
2. As an Agent, I want a failed start to exit at once with the fixture's own reason and to leave nothing behind, so that I do not wait for a fixture that will never come.
3. As an Agent, I want `start` to rebuild the web UI when it is out of date, so that I never check an old UI.
4. As the Person, I want a started fixture to end by itself when nobody owns it any more, so that forgotten fixtures do not pile up on my machine.
5. As an Agent, I want `stop` to return only when the fixture is gone, so that my next step does not meet its processes.
6. As an Agent, I want `stop` to clean up a fixture that died or hangs, so that I never need `pkill` or `kill`.
7. As an Agent, I want to run a gx command against a fixture with one command, so that I never rebuild its environment.
8. As the Person, I want a gx command run through the fixture to leave my real server alone, so that a test never stops or replaces it.
9. As an Agent, I want to read a fixture's server log with one command, so that I can explain a failure.
10. As the Person, I want the fixture's env and start output to hold no login secrets, so that they do not end up in a transcript.
11. As an Agent, I want the browser that `open` signed in to stay usable for my next commands, so that I can drive the page without a sourced env.
12. As an Agent, I want a failed `open` to close its browser, so that a half-signed-in page does not stay behind.
13. As a Codex Agent, I want to be told at once to run a fixture command outside the sandbox, so that I do not get a browser crash log or a half-done stop.
14. As an Agent, I want the gx skills to teach only these commands, so that I do not build my own steps again.
15. As an Agent, I want the browser skills to say which browser and certificate setup works, so that I do not guess flags or paths.

## Implementation Decisions

### The `start` verb

- Form: `gxfixture start [flags] <scenario>`. It takes the flags and scenarios of the direct form, and refuses the same bad input. `--help` lists `start` and `gx`.
- It runs the fixture detached, in its own session, and returns exit 0 when the fixture is ready.
- A failed start exits 1 with the fixture's own error, and the root dir is gone. This also holds when the fixture process is killed hard before it is ready: `start` does the same cleanup as `stop`.
- Progress lines pass through to stderr, such as the wait for `--stable-root`. `start` also prints the `go run ./testutil/gxfixture stop <pid>` command to stderr.
- Stdout is the JSON of the direct form, one field per line, without `cookie`, `password` and `totp_secret`. Every other field stays. With `--env`, stdout is the export lines instead.
- It adds no time limit of its own. The server's readiness limit still applies.
- Each `start` is its own fixture. A second one of the same scenario is allowed.
- The direct form, `gxfixture [flags] <scenario>`, keeps running in the foreground with its one-line JSON, secrets included, for tests and `gx mock save`.

### The detached fixture depends on nothing of its caller

- `go run` owns the binary that `start` runs from. After `start` returns, the fixture never runs or reads that binary path again, and no printed command names it.
- After `start` returns, the fixture holds no pipe of the caller. Otherwise the caller's shell call would not end, or a later write would kill the fixture.

### Lifetime

- Until the fixture is ready, it belongs to the `start` process. When `start` is killed, or its parent dies, the fixture stops and removes its root dir. A rebuild or seeding step does not delay this past the `stop` limit.
- After that, the owner is the nearest ancestor of `start` that is a harness process, matched by the base name `claude` or `codex`. The fixture stops when that process is gone.
- With no such ancestor (a person's terminal), only the 2 hour limit is left. The 2 hour limit stays in every case.
- The direct form keeps its parent check, and watches it for the whole run, seeding included.
- The server and the agent holders watch the fixture process itself (`GX_OWNER_PID`), in both forms. So a fixture that is killed hard takes them with it, and only the root dir can stay.

### A second scenario name is refused

`gxfixture` exits 1 when it gets a second positional argument, so a mistyped or unknown verb never starts a fixture.

### The `stop` verb

- The match by scenario name or pid, the refusal to touch another worktree's fixture, the stop of every own fixture that matches, and the "no running fixture matches" error stay.
- After the stop request, `stop` waits until the fixture process has ended, no process of its root dir is left, and the root dir is removed. Then it prints `stopped <scenario> (pid N)` and exits 0.
- The fixture holds a file lock in its root dir for its whole life. A free lock means that the fixture is dead. A pid alone does not prove this.
- A dead fixture: `stop` kills the server and every process of that root dir, removes the root dir, says that the fixture had already died, and exits 0. It shares this cleanup with the `--stable-root` code that handles a killed run.
- A live fixture gets 60 seconds. After that, `stop` kills it and does the same cleanup. If a process or the root dir still survives, `stop` exits 1 and names the pids and the root dir.
- A fixture that is still seeding follows the same rules.
- Once the fixture process has ended, a process that still runs under its root dir (such as a log follower) is a leftover. `stop` kills it at once, without waiting for the limit.
- The stable root can pass to a waiting `--stable-root` run as soon as the stopped fixture ends. A root that another run now owns counts as gone: `stop` never kills or removes anything of the new run. Cleanup of a dead stable fixture happens only while `stop` holds the stable root's lock.

### The `gx` verb

- Form: `gxfixture gx <scenario|pid> <gx arguments>`. It runs the fixture's own gx build, with every argument after the target passed on unchanged.
- Stdin, stdout, stderr and the exit code are gx's. (`go run` turns any failing code into 1 and adds an `exit status N` line.)
- The command gets the environment of the fixture's server, which the fixture already saves. So a bare `gx`, `claude`, `codex` or `gh` is the fixture's own.
- It runs in the fixture's demo repo. A file argument needs an absolute path.
- It waits up to 5 minutes for a fixture that is still seeding. It refuses as `env` and `open` do: no running fixture, another worktree's fixture, several matches (it lists the pids), or a fixture that ended before it was ready.
- It refuses `server install` and `server uninstall`, wherever flags stand among the words. The launchd job has one name for the whole machine, so both would reach the Person's real server.

### A dead fixture is not a running one

`env`, `open` and `gx` skip a fixture whose lock is free, so a leftover of the same scenario does not cause "several fixtures match". When only dead ones match, they exit 1, say that the fixture died, and name `stop`.

### Logs

- No `logs` or `shell` verb. `gxfixture gx <scenario|pid> server logs` reads the server log, with `--level`, `--follow` and `--json`.
- The `log_file` field stays and keeps its path. It holds only what the server process prints, such as a crash trace. Warnings such as `disk cleanup command failed` go to the server log. Every description of the field says this.
- The log goes away with the root dir. To keep it after a crash, start with `--evidence-dir`.

### Env without secrets

- `gxfixture env <target>` and `--env` no longer export `GXF_WEB_COOKIE`.
- `gxfixture env <target> --show-secrets` adds `GXF_WEB_COOKIE` (`name=value`), `GXF_WEB_PASSWORD` and `GXF_WEB_TOTP_SECRET`. A value the fixture does not have is left out.
- `open` keeps redacting all three.

### The browser session

- The fixture env changes `HOME`, and `playwright-cli` keeps its session list under `HOME`. So the fixture env sets `PWTEST_DAEMON_SESSION_DIR` to the real home's session folder, or keeps the caller's value. Commands with and without the fixture env then see the same sessions.
- `browser_session` is the worktree folder name. When `PWTEST_DAEMON_SESSION_DIR` points at another folder than the real home's default (gx sets one for each Codex session), a short hash of that folder is added.
- Each command derives the name from its own environment, not from the one that started the fixture. The real home comes from the user account, not from `HOME`, so a command with the fixture env sourced derives the same name as one without it.
- A worktree has one browser for each session list. `open` on a second fixture replaces it, and the first fixture keeps running. When the browser is gone, run `open` again.
- `open` keeps its steps and gets no retry. When a step fails after the browser opened, `open` closes that session, ignores a close error and reports the first error.

### Codex and its sandbox

- `start`, `stop`, `open` and `gx` exit 1 when `CODEX_SANDBOX=seatbelt`, and say to run the command again with escalated permissions. The direct form is not checked.
- The skills say: in Codex, run every `gxfixture` and `playwright-cli` command escalated from the start. The check alone is not enough, because a sandboxed `go run` can fail on the Go build cache before it runs.
- No allow rule for `go run ./testutil/gxfixture` is committed, because it would run code that an Agent can edit, outside the sandbox and with no review.

### The web build

- `start` builds the web UI only when the build is missing or older than one of its inputs. The inputs are the ones the e2e global setup checks: `src`, `public`, `index.html`, `gallery.html`, `package.json`, `pnpm-lock.yaml`, `vite.config.ts` and `tsconfig.json`.
- It says on stderr whether it built or the build was current. `--web-build` still forces a build. With `--gx <binary>` it builds nothing.
- A failed build is a failed start: exit 1 with the build's output.
- When `gx mock save` refuses a stale build does not change.

### The one Go tool that stops a fixture

The spend speed tool stops its own fixture with `stop`, then waits for its child. A refused `stop` in the Codex sandbox would leave it waiting. It stops its own fixture by signal instead.

### Skills and docs

- The fixture doc and the skill of `gx-ui-check` (with the judge setups and the terminal mock check), `gx-verify-epic`, and the hand-run steps of the project's agent index teach `start`, `gx`, `open` and `stop`. None teaches a background shell call, a wait loop, a sourced env for `gx` or browser commands, stopping a background task, or a separate web build before `start`.
- The warning stays that a web build never runs in parallel with a Go test, because `start` can build.
- The fixture doc, `gx-verify-epic` and the project's agent index tell the Agent to run `start` with a shell time limit of 600000 ms (the field names are in the Tool names table of `gx-local-tracker.md`). A web build can outlast the default limit, and a killed `start` stops its fixture.
- `gx-ui-check`, preflight, in Codex: it runs escalated from the start, as every `playwright-cli` command does. That is not a retry, so the sandbox example is replaced. The rule never to retry with the sandbox disabled on your own stays for every other command and harness.
- `gx-verify-epic` (`SKILL.md` and `collect-and-lone.md`): each line that stops the fixture as a background shell teaches `gxfixture stop <pid>`. Other background shells keep their own wording.
- The fixture doc says that a tab is `<web_url>/#/<tab>`, that drafts and sessions come from `pages`, and never to widen the fixture's bind address without asking the Person.
- `env --show-secrets` is taught only inside `eval "$(...)"`, for a hand-set cookie with a copied browser config, and a sign-in by hand in the signed-out scenarios.
- The ban on `pkill -f gxfixture` stays.
- To hand-run changed gx code, the docs say to stop the fixture and start it again.
- `gx-playwright-cli`, "Open parameters": where a repo commits a `playwright-cli` config (gx does), run `open` from that repo's root. With no config, `open` uses the system Google Chrome, and on "distribution 'chrome' is not found" run `playwright-cli open --browser=chromium`. Never follow the `npx` hint in that error. On `Browser "..." is not installed`, the error prints the `playwright-cli install-browser ...` command that fixes it. The note about the `ms-playwright` cache stays.
- `gx-ui-check`, preflight: run it from the worktree root. When it asks the Person about a missing browser, the question names the printed install command.
- `gx-ui-check`, service workers: the copied config also adds `--ignore-certificate-errors` to `browser.launchOptions.args`. Without it no worker registers.
- The fixture doc says that the certificate is accepted only through the committed config, so use `gxfixture open`, or run `playwright-cli` from the worktree root.
- `gx-prototype` (the UI and mock docs) gets one line each that links to "Open parameters".
- The skill text tests change with the text they pin.

## Testing Decisions

- A good test checks what a caller sees: exit codes, output, which processes and directories are left. It does not check how the fixture detaches or how it finds its owner.
- **Seam: the `gxfixture` binary run as a process**, with prebuilt `gx` and fakes, as the fixture tests do today. It is the highest seam, and `start`, `stop` and `gx` are process behaviour. These tests use `--gx`, so they build no web UI.
- A test that runs `start`, `stop`, `open` or `gx` sets or clears `CODEX_SANDBOX` itself, because a test run inside Codex inherits it.
- The owner rule is tested with a helper process named `claude` between the test and `start`, which the test then ends.
- The refusal of `server install` and `uninstall` is tested only with an injected command runner, never with a real run.
- **Seam: the existing package functions** where a process test cannot reach the case cheaply: argument parsing, the fixture matching with injected roots, the `open` steps with a fake `playwright-cli` runner, the env export, the browser name, and the web build staleness check on a temp dir.
- The Go list of web build inputs is checked against the e2e global setup by a test, so the two cannot drift apart.
- Skill and doc text is checked by the existing skill text tests.
- Prior art: the fixture tests for env, lifetime and arguments, the `fixturectl` tests for stop, env and open, and the `stableroot` tests for a killed run.
- No new browser test. The web UI does not change.

## New e2e flows

New e2e flows: 0

## Self-decided design questions

- **What do `env`, `open` and `gx` do with a dead fixture?** They skip it, and say it died when only dead ones match. Reason: a leftover must not cause "several fixtures match" or send a command to a dead server.
- **What does `stop` do when a waiting `--stable-root` run takes the root?** It counts the target as gone and touches nothing of the new run. Reason: otherwise `stop` would wait and then kill another session's fixture.
- **Does `stop` wait 60 seconds for a leftover process after the fixture ended?** No, it kills it at once. Reason: the limit is for a live fixture.
- **Does a fixture that is still seeding get other stop rules?** No. Reason: the same cleanup covers its build and seeding processes.
- **When does a fixture watch its parent?** From the start of the run, not only once ready. Reason: the server no longer watches the fixture's parent, so a parent that dies during seeding must still end the fixture.
- **What may the detached fixture use from its caller?** No binary path and no pipe. Reason: `go run` owns the binary, and an open pipe would hang or kill.
- **Who cleans up when the fixture is killed hard during `start`?** `start` itself. Reason: a failed start leaves nothing behind.
- **Which home counts as the real one for the browser name?** The user account's. Reason: the fixture env changes `HOME`, and the name must be the same with and without it.
- **How does the spend speed tool stop its fixture?** By signal. Reason: a refused `stop` would leave it waiting, and it owns the process.
- **Where is the refusal of `server install` and `uninstall` checked?** In `gxfixture gx` only, on the command words. Reason: no code ships in the installed gx.
- **What tests the new commands?** The binary as a process, plus the existing package seams. No Playwright flow. Reason: nothing in the web UI changes.

## Verification

All commands run from the worktree root. `gxf` below stands for `go run ./testutil/gxfixture`; type the full form. Each check stops every fixture it started, and never stops one it did not start.

Start returns when ready (story 1)

- CLI: `gxf start ready > <scratch>/start.json` returns exit 0 by itself. The file has one field per line, with `web_url`, `pid` and `browser_session`.
- CLI: `rg '"(cookie|password|totp_secret)"' <scratch>/start.json` finds nothing.
- CLI: stderr names `gxfixture stop <pid>`. `ps -p <pid>` still shows the fixture in a later shell call.
- CLI: `gxf start --env ready` prints export lines only, with no `GXF_WEB_COOKIE`. Stop it with `gxf stop <pid>`, where the pid is its `GXF_PID`.
- Go tests: the start tests of the fixture package.

A failed start (story 2)

- CLI: `gxf start no-such-scenario` exits 1 and names the scenario.
- CLI: with no `ready` fixture of your own running, `gxf frobnicate ready` exits 1 and says that there is a second name. `gxf env ready >/dev/null` then reports that no running fixture matches.
- CLI: `gxf start --fakecodex /nonexistent ready` exits 1 with `not an executable file`. `gxf env ready >/dev/null` then reports that no running fixture matches.
- Go test: a fixture killed hard before it is ready leaves no root dir, and `start` exits 1.

Web build (story 3)

- CLI: touch the web UI's `index.html`, then `gxf start ready`: stderr says that it built the web UI. Stop it.
- CLI: `gxf start ready` again: stderr says that the build was current. Stop it.
- CLI: `gxf start --web-build --gx <any built gx> ready` exits 1 and says that `--web-build` cannot be used with `--gx`.

Lifetime (story 4)

- Go test: with a helper process named `claude` above `start`, the fixture stays after `start` returns, and ends with its root dir removed when the helper ends.
- Go test: `start` killed during seeding leaves no fixture process and no root dir.
- CLI: `gxf start health`, then `kill -9` the printed pid (your own fixture only). Within a few seconds `ps` shows no server or agent holder of that root dir. `gxf stop <pid>` removes the root dir.

Stop waits (story 5)

- CLI: `gxf start health`, then `gxf stop <pid>`: it prints `stopped health (pid <pid>)` and exits 0. Right after, `ps` shows no process that names the fixture's root dir (the parent of `state_dir`, two levels up), and that dir does not exist.
- Go test: `stop` of a fixture that is still seeding returns with no process and no root dir left.

Stop cleans up (story 6)

- CLI: `gxf start health`, `kill -9` the printed pid (your own fixture only), then `gxf stop <pid>`: it says that the fixture had already died, exits 0, and the root dir does not exist.
- Go tests: a hung fixture is killed after the limit (shortened in the test), a survivor gives exit 1 with its pids and the root dir, and a stable root taken by another run is left alone.

The gx command (story 7)

- CLI: `gxf start ready`, then `gxf gx <pid> server status` shows the fixture's server, not the real one. `gxf gx <pid> server queue add --help` passes `--help` to gx. `gxf gx <pid> tickets root` prints a path under the fixture's root dir.
- CLI: `gxf gx <pid> no-such-command` exits non-zero with gx's own error.
- CLI: `gxf gx no-such-scenario server status` exits 1 and says that no running fixture matches. Stop the fixture.

The real server is left alone (story 8)

- Go test: the `gx` verb, with an injected command runner, refuses `server install`, `server uninstall` and both with flags between the words, and never calls the runner. It passes `server status` and `server logs` on.
- Never run `server install` or `server uninstall` through a real fixture, also not to check the refusal: a broken refusal would stop or replace the real server.

Server log (story 9)

- CLI: `gxf start ready`, then `gxf gx <pid> server logs` prints log lines, and `gxf gx <pid> server logs --level warn --json` exits 0. Stop the fixture.
- Docs: the fixture doc of `gx-ui-check` says that `log_file` holds only what the server process prints, and names `server logs` for warnings.

No secrets (story 10)

- CLI: `gxf start ready`, then `gxf env <pid> | rg -c '^export GXF_WEB_(COOKIE|PASSWORD|TOTP_SECRET)='` finds nothing.
- CLI: `gxf env <pid> --show-secrets | rg -o '^export GXF_WEB_(COOKIE|PASSWORD|TOTP_SECRET)='` prints all three names. Print names only, never values.
- CLI: `gxf start web-setup`, then the same `--show-secrets` check prints no `COOKIE` and no `PASSWORD` name. Stop both fixtures.

The browser stays usable (story 11)

- Browser: `gxf start mixed`, `gxf open <pid>`, then `playwright-cli -s=<browser_session> eval "location.origin"` answers the `web_url` with no sourced env. The same command from a subfolder of the worktree answers too.
- Browser: in one shell, `eval "$(go run ./testutil/gxfixture env <pid>)"`, then `gxf open <pid>` prints the same `browser_session`, and `playwright-cli -s=<browser_session> eval "location.origin"` answers in that shell and in a clean one.
- Browser: with `PWTEST_DAEMON_SESSION_DIR` set to a scratch folder, `gxf open <pid>` prints a name with a hash. Close that session with the same variable, close the first one, and stop the fixture.

A failed open (story 12)

- Go test: with a fake `playwright-cli` runner that fails at the page load, `open` closes the session and reports the load error, also when the close fails.

Codex sandbox (story 13)

- CLI: `CODEX_SANDBOX=seatbelt` with `gxf start ready`, `gxf stop ready`, `gxf open ready` and `gxf gx ready server status`: each exits 1 and says to run again with escalated permissions. No fixture starts.
- Go test: the spend speed tool stops its fixture with `CODEX_SANDBOX=seatbelt` set.
- Docs: the skill and the fixture doc of `gx-ui-check`, `gx-verify-epic` and the project's agent index say that Codex runs `gxfixture` and `playwright-cli` escalated. The preflight section of `gx-ui-check` says that in Codex it runs escalated, and holds no sandbox example that contradicts this.

The skills teach the commands (story 14)

- Docs: the skill, fixture doc and terminal mock check of `gx-ui-check`, `gx-verify-epic` and the project's agent index name `start`, `gx` and `stop`. `rg` over them finds no `until [ -s`, no `source` of a fixture env and no "stop the background task".
- Docs: `gx-verify-epic`'s `SKILL.md` and `collect-and-lone.md` stop the fixture with `gxfixture stop <pid>`, and no line of theirs calls the fixture a background shell.
- Docs: the fixture doc, `gx-verify-epic` and the project's agent index name the 600000 ms time limit for `start`.
- CLI: follow the fixture doc once, from start to stop, with no other source.
- Go test: the skill text tests pass.

Browser setup (story 15)

- Docs: "Open parameters" of `gx-playwright-cli` holds the rules for the repo config, `--browser=chromium`, the `npx` hint and `install-browser`, and the two `gx-prototype` docs link to it.
- Browser: from the worktree root, copy the committed `playwright-cli` config, set `serviceWorkers` to `"allow"` and add `--ignore-certificate-errors` as the `gx-ui-check` recipe says. Against a fixture from `gxf start mixed`, `navigator.serviceWorker.ready` resolves. Close the browser and stop the fixture.

## Out of Scope

- Fixing flaky tests.
- New sample data or scenarios.

### Left out

- A stats dump command.
- A rule for a dead fixture in the other verbs that take a target (`claude`, `judge-usage`, `replace-question`, `add-*`, `append-message`). Most share the matching of `env`, `open` and `gx`, so they can get it there.
- A runner for a single Playwright flow.
- A command that lists a fixture's processes (`gxfixture ps`).
- A guard that refuses `gxfixture` started with `&`.
- A hint in the skills that stopping a session over the web needs a state token.
- A geometry check before coding a mock.
- Running a command as a seeded agent, and running a command that is not gx.
- A TLS handshake filter for the fixture log.
- `gxfixture stop` closing the worktree's browser.
- A command that kills the server in any scenario. The scenarios with server control have a script for it.
- A lock for two `start` calls that build the web UI at the same moment.
- Choosing the folder that the `gx` command runs in.
- A fixture that was started by an older build of the branch: `stop` treats it as dead, and cleans it up.
- A Codex run that cannot escalate (`approval_policy="never"`) cannot use a fixture. gx starts Codex with auto approval.
- Interactive Codex with its shared background server: only the 2 hour limit may end a started fixture. gx does not start Codex that way.
- A server that crashes after `start` returned: the fixture's own last error is kept only with `--evidence-dir`.
- A hung or hard-killed fixture that `stop` cleans up saves no evidence, because the fixture itself does the copy.
- Sourcing the env of a fixture that another session started: the derived browser name can differ from `GXF_BROWSER_SESSION`.
- A Linux Codex sandbox: the refusal checks only `CODEX_SANDBOX=seatbelt`.

## Further Notes

- `PWTEST_DAEMON_SESSION_DIR` is an internal test variable of `playwright-cli`, so an upgrade of the CLI can change it.
- The Codex behaviour was seen in sessions that gx starts, on macOS. The Codex desktop app and Linux were not tried.
