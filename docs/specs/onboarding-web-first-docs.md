# Web-first docs

## Problem Statement

A new person who opens the gx README finds a long file. About 45% of it covers the git TUI. The web UI, which is the main interface, gets about 23 lines. The README never says how to add a first project. Its Requirements section is stale (it says Go 1.21+, and the code needs Go 1.27.3). Its install steps are a list of options, with no order and no checks.

A person who wants their coding agent to install gx has no document to hand over. The agent must guess the steps, and a few steps fail in a way that hides the cause. For example, `gx server start` prints only "server did not answer within 45s" when `claude` is missing.

## Solution

Split the docs by topic.

- The README becomes short and leads with the web UI. It has a pitch, one web UI screenshot, a pointer to SETUP.md, the first steps in the web UI, and links to the other docs.
- SETUP.md is a document a person's coding agent can follow to install gx. Every step has a check. When a check fails, the agent stops and tells the person the one command to run. At the end the agent hands the person a fixed text for the browser steps.
- `docs/tui.md` holds the git TUI text, the two screenshots and the key bindings.
- `docs/cli.md` holds the server, tickets, skills and Codex commands.
- `docs/configuration.md` holds the config table.

After the install, a new person needs no terminal and no TUI docs. This is a docs-only change. No Go or web code changes.

## User Stories

1. As a new person, I want the README to lead with the web UI, so that I see the main interface first.
2. As a new person, I want a short README of at most 120 lines, so that I can read it to the end and know what gx is.
3. As a new person, I want one web UI screenshot of the Epics page under the pitch, so that I see what I will use.
4. As a new person, I want the screenshot to show fake data, so that no real project name or ticket text appears in a public README.
5. As a new person, I want the README to tell me to hand SETUP.md to my coding agent, so that I do not run the install by hand.
6. As a new person, I want a line to paste to my agent ("Follow SETUP.md in github.com/elentok/gx to install gx."), so that I do not have to write the request myself.
7. As a new person who prefers to install by hand, I want SETUP.md to work as a manual guide too, so that I do not depend on an agent.
8. As a new person, I want the README to list the first steps in the web UI (log in, add a project, start a first Design), so that I know what to do after the install.
9. As a new person, I want the README to say where Projects is (the Epics menu in the footer, then Add project), so that I do not search the app for it.
10. As a new person, I want the README to say that a Design ends in tickets that I queue from the Queue, so that I know where the work goes next.
11. As a new person, I want the README to link to SETUP.md, `docs/tui.md`, `docs/cli.md`, `docs/configuration.md`, `docs/web-ui-security.md` and the Changelog, so that I find every other doc from one place.
12. As a coding agent, I want SETUP.md to give the install source for each OS (brew cask on macOS, the release tarball on Linux, a source build as the fallback), so that I pick one path without guessing.
13. As a coding agent, I want a check after every step (for example `gx --version` after the install), so that I know each step worked before I go on.
14. As a coding agent, I want SETUP.md to give the free login checks (`claude auth status --json`, `codex login status`), so that I check the login without starting a paid session.
15. As a coding agent, I want SETUP.md to warn that the `claude auth status --json` output holds an email and that I read only the login fields, so that I do not print private data.
16. As a coding agent, I want SETUP.md to tell me what to do when a check fails (stop, say which check failed, give the one command the person runs), so that I never install or log in on my own.
17. As a coding agent, I want SETUP.md to tell me to run `gx server logs` when the server does not start, so that I can show the real cause.
18. As a person who uses only Codex, I want SETUP.md to set the default harness to `codex` in the config file before the first start (merged into an existing file, or a new file and folder), so that the server starts without `claude` and my other settings stay.
19. As a macOS person, I want SETUP.md to run `gx server install` first, in the shell where the default harness program (`claude` or `codex`) resolves, then `gx server start`, then `gx server status`, so that launchd starts the one server with the right PATH and no second server fights it.
20. As a Linux person, I want SETUP.md to say that gx does not start at login on Linux, so that I do not expect it.
21. As a person who builds from source, I want SETUP.md to state the real versions (Go 1.27.3 and the pinned pnpm), so that the build does not fail on a stale version.
22. As a person who installs a release binary, I want SETUP.md to say that I need neither Go nor pnpm, so that I do not install them for nothing.
23. As a person who runs `go install`, I want SETUP.md to say nothing that sends me to it, and I want the README to drop it as an install path, so that I never get a build without the web UI.
24. As a person on macOS, I want SETUP.md to give the certificate steps (Keychain Access, Always Trust), so that my browser stops warning.
25. As a person on Linux, I want SETUP.md to say I can click through the warning, and to give runnable Chrome steps (install `libnss3-tools`, download `gx-root.cer`, run `certutil` with the name `gx-root`), so that I can trust the certificate in Chrome. The agent prints these steps after the hand-off text and does not run them.
26. As a coding agent, I want the hand-off text printed as is, with every placeholder filled in from its listed source and only the bullet for the person's OS, so that the person gets the same clear steps every time.
27. As a coding agent, I want SETUP.md to tell me to take the link and setup code from `gx server web-url` and to run `gx server status` as the check, so that I print the right values.
28. As a person, I want SETUP.md never to run `gx project add`, so that I add my first project myself from the Projects page.
29. As a person who adds a folder twice, I want the docs to need no special warning, since the Projects page opens the checks step for an added folder.
30. As a person who wants the git TUI, I want its text, screenshots and key bindings in `docs/tui.md`, so that the README stays short and I still find them.
31. As a person who wants a CLI command, I want the server, tickets, skills and Codex commands in `docs/cli.md`, so that I find them by topic.
32. As a person who tunes gx, I want the config table, the `log.important-refs` section and the example config in `docs/configuration.md`, so that one file covers all keys.
33. As a person who reaches the web UI from another device, I want the access settings and the web login commands in `docs/cli.md`, so that they stay documented after the README shrinks.
34. As a maintainer, I want every fact in today's README to land in one of the new files, except the planned drops (the Disclaimer's broken link, the stale Requirements line, the README's `go install` path), so that the split loses no documentation.
35. As a maintainer, I want the broken `go-migration-plan.md` link dropped from the Disclaimer, so that the README has no dead link.
36. As a maintainer, I want the Disclaimer moved to the end after Credits, so that it no longer sits above the product text.
37. As a maintainer, I want Credits unchanged, so that the upstream authors and licenses stay named.
38. As a maintainer, I want the Development section to keep `make test` and `make run`, so that a contributor finds them.
39. As a maintainer, I want the README's `#credits` anchor to still resolve, so that the pitch bullet that links to it does not break.
40. As a maintainer, I want the moved docs to link to each other with working relative links, so that no reader meets a dead link.
41. As a person who uses only Codex, I want SETUP.md to check `codex --version` for 0.166.0 or newer, so that an old Codex does not fail later.
42. As a person who uses only Codex, I want SETUP.md to run `gx codex setup --yes`, so that the git approval rules gx relies on exist.
43. As a coding agent, I want a table with one row per check (what a failure looks like, and the command or link the person gets), so that I always name the right command when I stop.
44. As a coding agent, I want SETUP.md to name the lines that are expected on a fresh install ("ticket store has no push remote configured" in `gx server status`, a stray `skills backups:` line in `gx server start`), so that I do not treat them as a failure.
45. As a coding agent, I want the Linux install and certificate parts to say "not yet tried on a clean machine", so that I report a failure and do not improvise.
46. As a person who builds from source, I want SETUP.md to name `make install`, the folder where the binary lands and that this folder must be on the PATH, so that `gx --version` works after the build.

## Implementation Decisions

### Layout

The five files and what each holds are decided.

- README: pitch, one web UI screenshot, Install, First steps in the web UI, More docs, Development, Credits, Disclaimer.
- SETUP.md: Requirements (moved from the README), install, harness check, server start, certificate, hand-off.
- `docs/tui.md`: the "Git TUI" section, the Screenshots section (the two TUI PNGs), the TUI parts of the Usage section, and the Key bindings tables.
- `docs/cli.md`: the Agent orchestrator commands, the Web UI access settings and web login commands, the skills commands and the Codex section.
- `docs/configuration.md`: the config file path, the table, `log.important-refs`, the example config and the `project.json` schema note.

Each file starts with a one-line pointer back to the README. All moves keep the text as it is, except where a decision below changes it.

### Content that is not named in the layout

Some README text has no named home: the git CLI commands in Usage (`gx term`, `gx config`, `gx bump`, `gx doctor`, `gx version`, `gx completion`, `gx push`, `gx stashify`, `gx wt clone`). The implementer places each in `docs/tui.md` or `docs/cli.md`, whichever fits its topic better, and loses none. The same holds for the tmux note from Requirements: the implementer puts it in `docs/tui.md`, where the tmux keys are.

### README outline

Section order is decided at the readme-outline ticket. The README is at most 120 lines (`wc -l README.md`).

1. Logo, CI badge and the pitch bullets. The bullets stay as they are. The "Git TUI" bullet and the "Web UI and terminal UI" bullet link to `docs/tui.md`. Under the pitch is one web UI screenshot of the Epics page, a new PNG in `docs/`. The implementing Agent takes it from a gxfixture scenario with fake data, with the existing fixture server and the gx-ui-check skill. The implementer picks a scenario whose Epics page shows several epics in a fake project, and uses fake data only. No new tooling.
2. Install. One short paragraph. Hand SETUP.md to the coding agent, or follow it by hand. It gives the paste line "Follow SETUP.md in github.com/elentok/gx to install gx."
3. First steps in the web UI. It starts after SETUP.md is done and the certificate is trusted. Log in (setup code, a password of 6+ characters, an authenticator code). Open Projects from the Epics menu in the footer, choose Add project and answer the checks dialog. Start work with "+ New", then "New design". One closing line says that a Design ends in tickets the person queues from the Queue.
4. More docs. Links to SETUP.md, `docs/tui.md`, `docs/cli.md`, `docs/configuration.md`, `docs/web-ui-security.md` and the Changelog.
5. Development. `make test` and `make run`. Source build steps live in SETUP.md.
6. Credits. Unchanged.
7. Disclaimer. After Credits. The link to `go-migration-plan.md` is dropped. The link to `convert-to-go.md` stays.

The README no longer mentions `go install` as an install path. The "go install has no web UI" note moves into SETUP.md as one line in the source build part, so a reader who finds the command elsewhere learns why it is not offered.

### SETUP.md steps

macOS and Linux share the order. Each step has a check.

1. Install gx.
   - macOS uses the brew cask (`brew tap elentok/stuff`, then `brew install --cask gx`).
   - Linux downloads the release tarball for its CPU (`gx_Linux_x86_64.tar.gz` or `gx_Linux_arm64.tar.gz`) and the release checksums file (`gx_<version>_checksums.txt`, the goreleaser default name, because `.goreleaser.yaml` has no `checksum:` block). It runs `sha256sum -c --ignore-missing` against the checksums file, creates `~/.local/bin` if missing, puts the `gx` binary there, and checks that `~/.local/bin` is on the PATH.
   - The fallback is a source build: `make install` runs the web build, then `go install`. The binary lands in `$(go env GOBIN)`, or `$(go env GOPATH)/bin` when GOBIN is empty (usually `~/go/bin`). That folder must be on the PATH.
   - Check: `gx --version` runs.
2. Check the harness. `command -v claude`, then `claude auth status --json` (read only `loggedIn` and `authMethod`). When `claude` is missing and `command -v codex` works, this is a Codex-only person: run `codex --version` (0.166.0 or newer), then `codex login status`. The agent reads both the printed text and the exit code (0 is logged in, 1 is not). When the text is unclear, it stops and asks the person to run `codex login`.
3. For a Codex-only person, before the first start, set `"agents": {"default-harness": "codex"}` in `~/.config/gx/config.json`. The agent merges the key into an existing file, or creates the file and its folder when missing, and never overwrites other keys. Check: read the key back. Then run `gx codex setup --yes`, which writes the git approval rules gx relies on. Check: `$CODEX_HOME/rules/allow-git-commands.rules` exists (`~/.codex/rules/allow-git-commands.rules` by default). `gx server default-harness-set` needs a running server, and the server does not start without the default harness on the PATH.
4. Start the server.
   - macOS: run `gx server install` first, in the shell where the default harness program (`claude` or `codex`) resolves, because it stores that shell's PATH in the launchd job and launchd starts the server (`RunAtLoad`). Then run `gx server start`, which prints `started` or `already running` (either is fine) and refreshes the skill bundle. Then run `gx server status`. `gx server start` must not come first: its detached server would hold the state-dir lock, and the launchd job would fail on "already running" and restart again and again (`KeepAlive` with `SuccessfulExit` false).
   - Linux: run `gx server start`, then `gx server status`. gx does not start at login on Linux.
   - Check: `gx server status` prints `running`. That word alone passes the check.
5. Run `gx server web-url` for the setup link and the setup code, then print the hand-off text.

Two lines are expected on a fresh install and are not failures. `gx server status` warns "ticket store has no push remote configured", and `gx server start` prints a stray `skills backups:` line. SETUP.md names both.

A failed check stops the agent. The agent says which check failed and gives the person the command or link from this table. It never installs or logs in on its own. When the server did not start, it runs `gx server logs`, shows the last lines and stops. `gx server start` alone prints only "server did not answer within 45s" (filed as follow-up gx:follow-ups/1897).

| Check | What a failure looks like | What the person gets |
| --- | --- | --- |
| `brew` missing (macOS) | `command -v brew` prints nothing | The install link on brew.sh |
| Linux CPU is not x86_64 or arm64 | `uname -m` prints another value | Build from source (`make install`) |
| Linux checksum mismatch | `sha256sum -c --ignore-missing` reports FAILED | Stop and download the tarball and checksums file again |
| `gx --version` | "command not found" | Put the install folder on the PATH (`~/.local/bin`, `go env GOBIN`, or `go env GOPATH`/bin) |
| `claude` and `codex` missing | `command -v claude` prints nothing and `command -v codex` prints nothing | The Claude Code install page, or the Codex install page |
| `claude` not logged in | `claude auth status --json` shows `loggedIn` false (exit 1) | `claude auth login` |
| `codex` too old | `codex --version` is below 0.166.0 | Update Codex |
| `codex` not logged in | `codex login status` exits 1, or its text is unclear | `codex login` |
| Config key not read back (Codex-only) | Reading `~/.config/gx/config.json` does not show `"default-harness": "codex"` under `agents` | The agent shows the file and stops |
| `allow-git-commands.rules` missing (Codex-only) | `$CODEX_HOME/rules/allow-git-commands.rules` does not exist after `gx codex setup --yes` | `gx codex setup --yes` |
| `gx server install` fails (macOS) | The command prints an error (for example, a launchd job that serves another state dir) | `gx server logs` and the printed error |
| Server not running | `gx server status` does not print `running` | `gx server logs`, then `gx server start` after the cause is fixed |

The source build part states Go 1.27.3 and the pnpm version pinned in `webui/package.json`, says the release binary needs neither, and says that a plain `go install` build has no web UI (one line). The Requirements list moves here: Git, a coding agent (Claude Code, or Codex 0.166.0 or newer), macOS or Linux.

The Linux install and certificate parts say "not yet tried on a clean machine" in SETUP.md itself, so an agent that hits a failure reports it and does not improvise. The macOS cask quarantine step (assumption C23) is also untried.

The certificate part gives, for macOS, an import of `gx-root.cer` in Keychain Access with Always Trust. For Linux it says to click through the warning, and gives these Chrome steps. The agent prints them after the hand-off text, with `<link base>` filled in, and does not run them, because `libnss3-tools` needs sudo and the agent never installs on its own.

1. Install `libnss3-tools` (it provides `certutil`).
2. Download the file: `curl -k -o gx-root.cer <link base>/gx-root.cer`.
3. Create the folder if missing: `mkdir -p $HOME/.local/share/pki/nssdb`. Run `certutil -d sql:$HOME/.local/share/pki/nssdb -N --empty-password` if the folder has no database.
4. Run `certutil -d sql:$HOME/.local/share/pki/nssdb -A -t "C,," -n gx-root -i gx-root.cer`.

SETUP.md has no Firefox steps, because they are unconfirmed.

### Hand-off text

The agent prints this text as is, with the placeholders filled in. The wording is final, except for the phrase in step 3 and the Linux bullet in step 2, which review findings changed (see below).

```
gx is running. Do these steps in your browser:

1. Open: <link from gx server web-url>
   Your setup code is <code>. It works for 1 hour.
2. Your browser warns about the certificate, because gx makes its own.
   - macOS: open Keychain Access, import the file from <link base>/gx-root.cer, and set it to Always Trust.
   - Linux (Chrome): click through the warning, or run the certificate commands printed below this text.
3. Check the setup code and continue, choose a password (6+ characters), and enter the code from your authenticator app.
4. Open the menu at the bottom of the Epics page, choose Projects, then Add project, and pick your first folder.
```

Placeholders and their sources.

- `<link from gx server web-url>`: the setup link that `gx server web-url` prints (it ends in `/#/setup?code=...`).
- `<code>`: the code on the `setup code:` line of `gx server web-url`.
- `<link base>`: the scheme, host and port of that same link (for example `https://host:port`, with no path and no `#`). It also fills the `curl` line in the four Linux certificate commands.

The agent prints only the bullet for the person's OS in step 2, and drops the other one. On Linux, SETUP.md tells the agent to print the four Linux certificate commands (from the certificate decision, with `<link base>` filled in) after the hand-off text, and not to run them. On macOS the person clicks through the warning first to reach the page and download `gx-root.cer`, or opens the setup page's "Browser warns about this page?" fold-out, which offers the file. SETUP.md tells the agent to say this in one line after the printed text, so the printed text stays word for word.

Review finding decision: the setup link fills in the setup code (`webui/src/auth/SetupPage.tsx:164-172`), so the person does not type it. Step 3 therefore says "Check the setup code and continue". The Linux bullet in step 2 is the other change: it no longer points to SETUP.md, because the `certutil` block there holds a `<link base>` placeholder that only the agent can fill. These are the only changes to the text that ticket 04 marked final.

The text says nothing about an expired code. SETUP.md never runs `gx project add`, and has no line about adding a folder twice.

### Release timing

The docs do not wait for a release. They may merge before a release has the Projects page, and no merge gate checks tags. The cost is a known gap: until the next release, SETUP.md installs a build that may lack the Projects menu item, so hand-off step 4 and the README first steps can point to a missing item. The Person accepted this.

### Text style

All new and moved text follows the gx-unslop rules: short sentences, plain words, no em dashes, sentence-case headings. Moved text may keep its wording where it already reads plainly.

### Link rules

After the split, every relative link in the five files resolves. The README keeps a `## Credits` heading, so the `#credits` link from the pitch resolves. No product code or other doc links into a README section (checked with ripgrep), so moving sections breaks no outside link.

## Testing Decisions

This epic changes only Markdown and one PNG. No Go, web or e2e code changes, so no test is written.

- Seam: the doc text itself, read against the code it describes. This is the highest seam, and the only one. A good check compares a doc claim (a command name, a version, a file name, a menu label) with the code or a command that decides it.
- Prior art: the verify checks of earlier docs-only changes read the claim lists against the code.
- No new tooling. A link check is done by reading the links and checking each target with `fd`.

## New e2e flows

New e2e flows: 0

## Verification

The epic has user-visible behaviour only as docs. The checks compare the docs with the code and with command output. A verify ticket runs them against a temporary gx server where a step needs one.

README shape (stories 1 to 6, 8 to 11, 35 to 39)

- Flow-catalog flows: none.
- `wc -l README.md` prints 120 or less (the old file has 538 lines).
- Read `README.md`. Its sections come in the order of the README outline. The web UI text comes before any TUI text, and no TUI key table is left.
- `rg -n "go install|Go 1.21" README.md` finds nothing. `rg -n "go-migration-plan" README.md` finds nothing. `rg -n "convert-to-go" README.md` finds one link, and `fd convert-to-go.md docs/prompts` finds its target.
- `rg -n "^## Credits" README.md` finds one heading, and the pitch bullet links to `#credits`.
- `rg -n "Follow SETUP.md in github.com/elentok/gx to install gx." README.md` finds the paste line.
- The README names the menu path (Epics menu in the footer, Projects, Add project) and "+ New", then "New design". These match the labels in the web UI footer (`Projects`, `+ New`, `New design`).
- The screenshot file exists in `docs/`, the README links it, and the image shows the Epics page with several epics in a fake project and fake data only (open it with Read). The implementer names the gxfixture scenario in the ticket.
- The Disclaimer is the last section, after Credits. The More docs section links SETUP.md, `docs/tui.md`, `docs/cli.md`, `docs/configuration.md`, `docs/web-ui-security.md` and `CHANGELOG.md`, and each target exists.
- New e2e flows or scenarios to write: none.

SETUP.md steps and checks (stories 5, 7, 12 to 29, 41 to 46)

- Flow-catalog flows: none.
- Read `SETUP.md`. The steps come in the order of the SETUP.md steps decision, and each has a check.
- macOS order (story 19): in SETUP.md, `gx server install` comes before `gx server start`, and `gx server status` comes last. The Linux part runs `gx server start`, then `gx server status`. Only the macOS part names "the shell where the default harness program (`claude` or `codex`) resolves". The macOS part says `gx server start` prints `started` or `already running` and that either is fine. `rg -n "RunAtLoad" cmd/serverctl/server_launchd.go` and `rg -n "already running" server/lifecycle/lock.go` still match.
- Codex-only (stories 41 and 42): SETUP.md checks `codex --version` for 0.166.0 or newer, and `rg -n "MinCodexVersion = " nativerunner/nativerunner.go` shows the same number. SETUP.md runs `gx codex setup --yes` after the config step. `gx codex setup --help` lists `--yes`, and the check names `rules/allow-git-commands.rules` as in `cmd/codex/codex_setup.go`.
- Failure table (story 43): SETUP.md has a table with one row per check in the decision (`brew` missing, Linux CPU not x86_64 or arm64, Linux checksum mismatch, `gx --version`, `claude` and `codex` missing, `claude` not logged in, `codex` too old, `codex` not logged in, config key not read back, `allow-git-commands.rules` missing, `gx server install` fails, server not running). There is no separate `codex` missing row. The `gx --version` row says "`go env GOBIN`, or `go env GOPATH`/bin". Each row has a failure sign and a command or link. Read each row: the command exists (`claude auth login`, `codex login`, `gx codex setup --yes`, `gx server logs`, `make install`), and the link is a real page. `rg -n "refuseOtherStateDir" cmd/serverctl/server_launchd.go` finds the install refusal.
- Expected lines (story 44): `rg -n "no push remote configured" SETUP.md` and `rg -n "skills backups" SETUP.md` each find a line that calls it expected on a fresh install. `rg -n "no push remote configured" cmd/serverctl/server.go` and `rg -n "skills backups: " cmd/skills/skills.go` find the same strings in the code. SETUP.md says the status check passes on `running`.
- Linux untried (story 45): `rg -n "not yet tried on a clean machine" SETUP.md` finds the line in the Linux install part and in the certificate part.
- Source build (story 46): SETUP.md names `make install`, the folder `go env GOBIN` or `go env GOPATH`/bin, and that this folder is on the PATH. `rg -n "^install:" Makefile` finds the target.
- Linux install steps: SETUP.md names `~/.local/bin`, creates it if missing, and runs `sha256sum -c` against `gx_<version>_checksums.txt`. `.goreleaser.yaml` has no `checksum:` block (so the default name applies), and `gh release view v0.60.0 --repo elentok/gx` lists `gx_0.60.0_checksums.txt`, `gx_Linux_x86_64.tar.gz` and `gx_Linux_arm64.tar.gz`.
- Config merge (story 18): SETUP.md says to merge the key into an existing `~/.config/gx/config.json` or create the file and folder, and to read the key back.
- Login checks (stories 14 to 17): `rg -n "claude auth status --json" SETUP.md` and `rg -n "codex login status" SETUP.md` find the free login commands. SETUP.md has a line that the `claude` output holds an email and that only `loggedIn` and `authMethod` are read. It has the stop rule (stop, name the failed check, give one command) and a line that runs `gx server logs` when the server does not start. SETUP.md reads the `codex login status` text as well as the exit code.
- Story 20: `rg -n "does not start at login" SETUP.md` finds the Linux line.
- Story 22: SETUP.md says the release binary needs neither Go nor pnpm (`rg -n "neither Go nor pnpm|needs neither" SETUP.md`).
- Story 23: `rg -n "go install" SETUP.md` finds exactly the one line that says a plain `go install` build has no web UI, and `rg -n "go install" README.md` finds nothing.
- Certificate stories 24 and 25: the macOS part of SETUP.md names Keychain Access, the `gx-root.cer` import and Always Trust (`rg -n "Keychain Access" SETUP.md`, `rg -n "Always Trust" SETUP.md`). The Linux part names `libnss3-tools`, `curl -k -o gx-root.cer`, `mkdir -p` for `nssdb`, and `certutil ... -n gx-root -i gx-root.cer`. It tells the agent to print the four commands after the hand-off text, with `<link base>` filled in, and not to run them.
- Commands named in SETUP.md exist and match. `gx --version` prints a version. `gx server --help` lists `start`, `status`, `install`, `web-url`, `logs` and `default-harness-set`.
- Versions match the code. `rg -n "^go " go.mod` shows the Go version SETUP.md names, and `rg -n "packageManager" webui/package.json` shows the pnpm version it names.
- Linux file names match `archives` in `.goreleaser.yaml` (`gx_Linux_x86_64.tar.gz`, `gx_Linux_arm64.tar.gz`). The brew commands match the `homebrew_casks` entry (tap `elentok/stuff`, cask `gx`).
- The config key example matches `docs/config-schema.json` (`agents.default-harness`, values `claude` or `codex`).
- With a temporary gx server, `gx server status` prints `running`, and `gx server web-url` prints a link that ends in `/#/setup?code=` and a `setup code:` line while setup is pending.
- The hand-off text in SETUP.md equals the text in the hand-off decision, word for word (step 3 reads "Check the setup code and continue, choose a password ..."). The Linux bullet reads "click through the warning, or run the certificate commands printed below this text", and no line says "run the certutil command in SETUP.md". SETUP.md lists the same placeholders as the decision (`<link from gx server web-url>`, `<code>`, `<link base>`, which also fills the Linux `curl` line), each with its source, says the agent prints only the bullet for the person's OS, and has the macOS click-through or "Browser warns about this page?" line (`rg -n "Browser warns about this page" webui/src/auth/cert.tsx` finds the label).
- `rg -n "gx project add" SETUP.md` finds nothing. SETUP.md has no Firefox steps and no line about adding a folder twice.
- The certutil command matches the one in the certificate decision (name `gx-root`, no `<name>` placeholder left in SETUP.md). The `.cer` path `/gx-root.cer` is served by the server (`rg -n "gx-root.cer" server/webtls/webroot.go`).
- New e2e flows or scenarios to write: none.

Moved docs (stories 30 to 34, 40)

- Flow-catalog flows: none.
- `docs/tui.md` holds the git TUI section, both screenshots (`docs/screenshot-status.png`, `docs/screenshot-wt.png`, each file exists and each link resolves) and the key binding tables. `docs/cli.md` holds the server, tickets, skills and Codex text, the web UI access settings and the web login commands. `docs/configuration.md` holds the config table, `log.important-refs`, the example config and the `project.json` note.
- Nothing is lost. For each H2 and H3 heading in the old README (`git show HEAD:README.md`), the same heading, or its text, appears in one of the five files. Three planned drops are exceptions: the Disclaimer's broken `go-migration-plan.md` link, the stale Requirements line (Go 1.21+, which becomes Go 1.27.3 in SETUP.md), and the README's `go install` path (one line in SETUP.md).
- Release timing: no check looks at release tags. The docs may merge before a release has the Projects page, and the Further Notes name the gap.
- Every relative link in `README.md`, `SETUP.md`, `docs/tui.md`, `docs/cli.md` and `docs/configuration.md` points to a file that exists (`fd` each target). Every `#anchor` link points to a heading that exists in its target.
- New e2e flows or scenarios to write: none.

## Out of Scope

- Linux start at login (a systemd service from `gx server install`). Deferred to unplaced, see the Initiative.
- An install trial on a clean machine. Assumptions A1 and A3 stay unknown until a real new person tries it.
- Firefox certificate steps on Linux. They are unconfirmed.
- Any Go or web code change, including the hidden cause in `gx server start` (follow-up gx:follow-ups/1897) and a checks dialog line that says the project already existed.
- A `go install` install path.

## Further Notes

- No release has the Projects page yet (no tag contains commit 190a63b5f, checked 2026-12-17). The README and SETUP.md describe it as it is on main. The docs match the product at the next release. This is a known gap, decided on purpose (see Implementation Decisions, Release timing): until the next release, the first-steps text may point to a menu item that the installed build lacks.
- The goreleaser cask and release URLs still name the old repo `elentok/git-helpers`. GitHub redirects it. SETUP.md names the release page under `github.com/elentok/gx`, where the README already points.
- The Linux install steps are a plan, not a tested script. The Linux tarball is a static binary. SETUP.md says so.
- The `codex login status` exit codes (claim C22) come only from its `--help`, and no ticket probes them. SETUP.md has the agent read the printed text as well as the exit code, and ask the person to run `codex login` when the text is unclear.
- Re-adding an added repo that still has missing checks shows a toast, "already added", and opens the checks dialog. This is intended, so the docs carry no warning.
