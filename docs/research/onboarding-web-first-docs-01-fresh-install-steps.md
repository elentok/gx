# Fresh install steps: release binary to first web login

Research for ticket `gx:onboarding-web-first-docs/01`. Source tree: commit `6da3d0eec` (v0.60.0 plus 2). Each claim says how it was checked: **source** (file:line), **ran** (a command run on this machine with a scratch HOME) or **not confirmed**.

## Summary

- `gx server start` prints only the skill install lines and `started (pid N)`. It prints no web URL and no Setup code (cmd/serverctl/server.go:664-683, 564-586; ran). The person gets both from `gx server status` or `gx server web-url`.
- `claude` missing from PATH stops the server before it opens its socket. `gx server start` then waits 45 s and prints only `Error: server did not answer within 45s`. The cause is in `server.log` and `gx server logs`. Filed as `gx:follow-ups/1897`.
- `codex` missing does not stop the server while the default harness is `claude`. It only logs a warning.
- A coding agent checks installs and logins with `command -v claude`, `claude auth status --json` and `codex login status`. None of them starts a paid session.
- The `.cer` is public at `/gx-root.cer` and is offered on the setup page, the login page, and Settings, Account, Certificate.
- After the first login, "Projects" is in the Epics footer menu. With no project added, the page lists one row, `scratch`, marked `built-in`.

## Step order for a fresh install

1. Install gx: brew cask (macOS) or release tarball (Linux, also macOS). See "Install".
2. Make sure `git`, `claude` (logged in) are available. `codex` only if it is the default harness. See "Prerequisites and checks".
3. `gx server start`. See "What gx server start prints".
4. `gx server status`, or `gx server web-url`: read the web URL and the Setup code (valid 1 hour).
5. Trust the root certificate on the device, or click through the browser warning. See "Trusting the root certificate".
6. Open the URL. The page asks for the Setup code, then a password (at least 6 characters), then an authenticator code (TOTP is on by default). Source: docs/web-ui-security.md:32-39, README.md:148-150, server/webauth/webauth_setupcode.go:12-14, config/config.go:173 (`TOTP: true`), server/web/info.go:144 (password rule).
7. Open Epics footer menu, Projects, Add project. See "Projects page".
8. macOS only, optional: `gx server install` to start at login.

## What gx server start prints

- **Source.** `runServerStartCmd` runs `skillscmd.Refresh` (its lines go to stdout), then `runServerStart` (cmd/serverctl/server.go:664-683). `runServerStart` prints `already running (pid N)` or `started (pid N)` (server.go:564-576). Nothing else prints, so no URL and no Setup code.
- **Ran, first start, claude on PATH** (second run in the same scratch HOME, skills already present):

```
skills: up to date
Claude agents: up to date
started (pid 8000)
```

- **Ran, first start ever** (skills not yet installed). The skill lines were:

```
skills backups: <data dir>/gx/skills-backups/<stamp>-<n>
skills: 348 installed
skills backups: <data dir>/gx/skills-backups/<stamp>-<n>
Claude agents: 1 installed
```

  The `skills backups:` lines name a backup folder although there was nothing to back up (printed by cmd/skills/skills.go:641-648). A cosmetic point, filed in `gx:follow-ups/1897`.
- A skill install problem is a warning (`warning: skills: ...`), never a failed start (cmd/skills/skills.go:476-494, server.go:662-663).
- **Ran, `gx server status` after start:**

```
running
pid: 8000
build: v0.60.1-0.<stamp>-6da3d0eec44a
web: https://127.0.0.1:7422
setup code: JSFT-REUW (expires 16:52)
fingerprint: 65d3d4e2 a9060453 ... (8 groups of 8)
budget: $0.00 spent today, ok
warning: ticket store has no push remote configured; tickets are not backed up
```

  Source: cmd/serverctl/server.go:489-531. The `setup code:` line shows only while setup is pending (server.go:497). The "no push remote" warning shows on a fresh install (server.go:545-547).
- **Ran, `gx server web-url`** prints the setup link and the code line: `https://127.0.0.1:7422/#/setup?code=JSFT-REUW` (cmd/serverapi/webadmin/server_web.go:72-75, 77-107). `--qr` adds a QR code for a phone.
- Web UI defaults: on, `127.0.0.1:7422`, HTTPS only (config/config.go:149-151, docs/web-ui-security.md:5). The Setup code lives 1 hour and is 8 characters shown as `XXXX-XXXX` (server/webauth/webauth_setupcode.go:12-14, 31-33).
- Not done by start: `gx server start` does not need `gx server install`. It spawns a detached `gx server` child unless a launchd job already serves this state dir (server.go:591-621, 685-697).

## claude or codex missing

- **Source.** The server checks the Default harness on PATH before it starts (`preflightAgentRunner`, cmd/serverctl/server_preflight.go:40-62; `agentrunner.Select`, agentrunner/select.go:61-77). The harness is `claude` unless config sets `agents.default-harness` to `codex`.
- **claude missing: ran.** PATH held only gx, `/usr/bin` and `/bin`. The output was:

```
skills backups: ...
skills: 348 installed
skills backups: ...
Claude agents: 1 installed
Error: server did not answer within 45s
```

  Exit code 1. `gx server status` then said `not running`. `server.log` (also `gx server logs`) held: `agent-runner preflight failed err=claude is not on PATH` and `Error: gx server cannot start: claude is not on PATH`. Source for why only the log shows it: the detached child's stderr goes to server.log (server.go:615-620), and `runServerStart` only names a cause for a launchd service (server.go:580-585). Follow-up: `gx:follow-ups/1897`.
- **codex missing, default harness claude: ran.** The server starts. `gx server logs` showed one warning: `model list refresh failed err=start codex app-server: exec: "codex": executable file not found in $PATH harness=codex`. `gx server start` printed nothing about it.
- **default harness codex, codex missing: source only.** The start fails with `the default harness "codex" is not on PATH. Install codex or set the default to claude in ~/.config/gx/config.json.` (agentrunner/select.go:52-54). Not run.
- **claude present but logged out: ran.** The server starts. The server watches the login every 5 minutes (server/claudelogin/login.go:59-61) and shows it on the web as Settings, Account, "Claude login" (webui/src/settings/SettingsShell.tsx:271, 285; server/claudelogin/block.go:18-34). The log showed `WARN Claude login err=keychain check: exit status 50` on this machine, because the scratch HOME has no login keychain. That warning is a macOS keychain read on a scratch HOME and says nothing about a normal install (server/claudelogin/programs.go:56-87).
- **PATH for a macOS login job.** `gx server install` writes the installing shell's `PATH` into the launchd plist (cmd/serverctl/server_launchd.go:57-59, 49). Run it from a shell where `claude` (and `codex`) resolve.

## Prerequisites and checks

A coding agent can check these without a paid session.

| Need | Command | Result |
| --- | --- | --- |
| claude installed | `command -v claude` | path, or exit 1 (same test gx uses: `exec.LookPath`, cmd/serverctl/server_preflight.go:21-22) |
| claude logged in | `claude auth status --json` | JSON with `loggedIn`, `authMethod`, `subscriptionType`. Ran: logged in gives `"loggedIn": true`, `"authMethod": "claude.ai"`, exit 0. Scratch `CLAUDE_CONFIG_DIR`, logged out: `"loggedIn": false`, `"authMethod": "none"`, exit 1, JSON still printed. |
| codex installed | `command -v codex` | path, or exit 1 |
| codex logged in | `codex login status` | Ran: logged in prints `Logged in using ChatGPT`, exit 0. Scratch `CODEX_HOME`: `Not logged in`, exit 1. |
| git installed | `command -v git` | gx has no startup check for git (no `LookPath("git")` in non-test Go code; `rg` found none) |

- gx itself runs `claude auth status --json` and reads stdout whatever the exit code (server/claudelogin/programs.go:36-43, 89-98). Only `authMethod` values `claude.ai` and `none` count for gx's login watch; an API-key login is "not applicable" (server/claudelogin/login.go:548-551).
- gx does not call `codex login status`. It reads Codex's `auth.json` only in judges and doctor code (codexdoctor/session.go:392, server/judges/records.go:208). The `codex login status` command is from the installed CLI's own `--help` ("Show login status"), codex-cli 0.177.4. Not confirmed against OpenAI's published docs.
- Claude's own docs for `auth status` were not fetched. The flags (`--json`, `--text`) come from `claude auth status --help` (claude 2.1.339).
- The checks above read local state only. Treat `claude auth status` output as personal (it prints an email and an org id). The agent should read only `loggedIn` and `authMethod`.
- On macOS a locked login keychain makes Claude look logged out. gx checks that with `security show-keychain-info` (server/claudelogin/programs.go:15-21, 56-87). A person sees the state "keychain locked" in Settings.
- `gx claude doctor` and `gx codex doctor` exist (cmd/claude/claude_doctor.go:34, cmd/codex/codex_doctor.go:27) but check runner features, not a first login. They were not run: the Codex one has a live part (codexdoctor/live.go) and might start a session. Not confirmed whether they are free.

## Install

- **macOS, brew cask.** README.md:79-84: `brew tap elentok/stuff`, then `brew install --cask gx`. The published cask (`elentok/homebrew-stuff`, Casks/gx.rb, read with `gh api`) has `binary "gx"`, so brew links `gx` into its bin folder, which is on PATH when brew's shell setup is on. Its `postflight` runs `xattr -dr com.apple.quarantine <staged>/gx`, so there is no quarantine step (source: .goreleaser.yaml:68-75). No extra step is needed for PATH or quarantine. Not run on a real Mac install: the cask file and goreleaser hook were read, not executed.
- **Archive names.** `.goreleaser.yaml:37-43`: `{{ .ProjectName }}_{{ title .Os }}_{{ x86_64 or arm64 }}`, format `tar.gz`. The v0.60.0 release (ran `gh release view v0.60.0 --repo elentok/git-helpers`) holds:
  - `gx_Linux_x86_64.tar.gz`
  - `gx_Linux_arm64.tar.gz`
  - `gx_Darwin_x86_64.tar.gz`
  - `gx_Darwin_arm64.tar.gz`
  - `gx_0.60.0_checksums.txt`
- **Tarball content** (ran, `tar -tzvf` of `gx_Linux_x86_64.tar.gz`): `CHANGELOG.md`, `LICENSE`, `README.md` and the `gx` binary (about 72 MB). Linux builds use `CGO_ENABLED=0`, so no libc is needed (.goreleaser.yaml:11-22). Darwin builds use cgo (lines 24-35).
- **Linux install.** Download the file for `uname -m` (`x86_64` or `aarch64` maps to arm64), check it against the checksums file, `tar -xzf`, and put `gx` on PATH (for example `~/.local/bin`). The download URL pattern is `https://github.com/elentok/git-helpers/releases/download/<tag>/<file>` (.goreleaser.yaml:62, and the cask's `url`). The sha256 line format of the checksums file was not read. These shell steps are a plan, not a tested script.
- **macOS tarball without brew.** The quarantine fix is the same as the cask hook: `xattr -dr com.apple.quarantine gx`. Not tested; it is the command the cask runs.
- `go install` builds have no web UI (README.md:92-93).
- **Linux has no login service.** `gx server install` refuses off macOS with `gx server install is only supported on macOS` (cmd/serverctl/server_launchd.go:25-26, 73-75). A Linux person runs `gx server start` after each reboot. The code comment says a systemd unit would be a second implementation (server_launchd.go:28-29).
- Other needs: README.md:68-75 lists Git and "a coding agent". `tmux` is optional and only for TUI keys.

## Trusting the root certificate

- **What gx serves.** One root, `CN=gx web root`, 10 years, CA:TRUE pathlen 0, name constraints limited to `localhost` and private IP ranges (ran: `curl -sk https://127.0.0.1:7422/gx-root.cer`, then `openssl x509 -inform DER ... -ext basicConstraints,nameConstraints`). The `.cer` is DER, `Content-Type: application/pkix-cert` (server/webtls/webroot.go:99-106). The same page serves a `.mobileconfig` for Apple devices (webroot.go:86-97).
- **Both downloads are public.** `GET /gx-root.cer` and `GET /gx-root.mobileconfig` are `WebPublic` (server/webtls/webroot.go:24-28), so they work before login.
- **Where the web offers the `.cer`:**
  - Setup page and login page: a "Browser warns about this page?" fold-out with the links "iPhone or iPad profile" and "Mac certificate", and the fingerprint to compare with `gx server status` (webui/src/auth/cert.tsx:55-87; used in webui/src/auth/SetupPage.tsx:34, 86, 135 and LoginPage.tsx:38, 65).
  - Settings, Account section, "Certificate" (`/settings/certificate`): rows "iPhone or iPad profile" and "Mac certificate (.cer)", plus the SHA-256 fingerprint (webui/src/settings/SettingsShell.tsx:284, SettingsPage.tsx:403-422, routeNames.ts:34).
  - The gear menu shows "Install the certificate" when the browser does not trust gx (webui/src/shell/GearMenu.tsx:148-158).
- **Click through instead.** The first visit shows a browser warning. The person can continue once to reach the setup page, and install the `.cer` after that. docs/research/webui-security-ios-root-trust.md:60 says the first download is open to a man in the middle, so compare the fingerprint.
- **macOS, Safari and Chrome (both use the system keychain).**
  - Verified by Apple docs, quoted from docs/research/webui-security-ios-root-trust.md:55: in Keychain Access, double-click the certificate, open Trust, and set it to "Always Trust" for SSL.
  - Verified from `man security` on this Mac: `security add-trusted-cert [-d] [-r trustRoot] [-k keychain] certFile` adds a certificate "in DER or PEM format" to per-user trust settings (user authentication dialog), or with `-d` to admin trust settings (needs root). Example shape for the person: `security add-trusted-cert -r trustRoot -k ~/Library/Keychains/login.keychain-db gx-root.cer`. Not run (it changes real trust settings).
  - Inference, not tested (from docs/research/webui-security-ios-root-trust.md:56): a profile install may already count as trusted.
  - That Chrome on macOS uses the system trust store is not confirmed from a primary source here.
- **Linux, Chrome and Chromium.**
  - Chromium's `docs/linux/cert_management.md` (fetched): trusted CAs live in the NSS shared db at `$HOME/.local/share/pki/nssdb` since M146, or `$HOME/.pki/nssdb` when that folder already exists. Command: `certutil -d sql:$HOME/.local/share/pki/nssdb -A -t "C,," -n <nickname> -i <certificate file>`. `certutil` comes from `libnss3-tools` (Debian and Ubuntu) or `nss-tools` (Fedora). The page names `chrome://settings/certificates`, "Manage Certificates", as the GUI route but gives no import steps. `certutil -i` takes DER or PEM; that detail is not stated on the fetched page and was not tested.
  - Restart Chrome after the import. Not confirmed from a source.
- **Linux, Firefox.**
  - Firefox keeps its own certificate store. Mozilla's policy-templates page (fetched) says `ImportEnterpriseRoots` (pref `security.enterprise_roots.enabled`) "only works on Windows and macOS", so on Linux the system store does not help Firefox.
  - On macOS, the same policy lets Firefox use the system keychain. Without it Firefox on macOS needs its own import too.
  - **Not confirmed:** the Firefox settings steps (Settings, Privacy and Security, Certificates, View Certificates, Authorities, Import, tick "Trust this CA to identify websites"). Mozilla's support page (support.mozilla.org/kb/setting-certificate-authorities-firefox) did not load for the fetch tool in three tries. The steps are from memory and must be checked before they go into SETUP.md.
- **Linux system store (curl, git, other tools; not browsers).** Debian's `update-ca-certificates(8)` (fetched): put the file in `/usr/local/share/ca-certificates`, it must end in `.crt`, then run `update-ca-certificates`. The man page does not state the encoding. gx's file is DER. The usual tool needs PEM, so convert first: `openssl x509 -inform DER -in gx-root.cer -out gx-root.crt` (a standard openssl form, untested here against `update-ca-certificates`). The Fedora path (`/etc/pki/ca-trust/source/anchors/` and `update-ca-trust`) was not checked in a primary source.
- **Remote devices.** The root only covers names in `server.web.allowed-hosts` and private IPs. A name outside it is left out of the certificate and `gx server status` prints a warning (cmd/serverctl/server.go:447-449; docs/research/webui-security-ios-root-trust.md:159). The default listener is loopback only, so a second device needs `server.web.listen` changed and a restart (README.md:144-146).

## Projects page

- **Entry.** The Epics footer button opens a menu: Epics, Archive, Backlog, One-offs, Initiatives, **Projects**, a separator, Scheduled prompts (webui/src/shell/SidebarFooter.tsx:145-161; "Projects" is line 157, path `/projects`).
- **Page.** webui/src/projects/ProjectsPage.tsx. Header "Projects" with an "Add project" button (lines 155-164). Rows come from `GET /v1/projects` (the spec says so: docs/specs/onboarding-projects-page.md:61).
- **With no project added.** The server always registers `scratch` (server/projects/scratch.go:61, "EnsureScratchProject registers the built-in scratch project (idempotent)"). Ran, `gx project list --json` on the fresh scratch install returned exactly one entry: `scratch`, `vcs: none`, `built_in: true`. The row shows the name, the path of the scratch folder and a "built-in" chip, and no "checks missing" mark (ProjectsPage.tsx:36-69; `missing` is false for built-in). The spec says no empty state is needed for this reason (docs/specs/onboarding-projects-page.md:66).
- **Add project dialog.** Folder field starts at the server's home folder, completes folders under home as the person types, and accepts any absolute path or `~/...`. Name is optional. A non-git folder is refused inline with `not-a-repo`. When the new project has no check config, the checks setup dialog opens on its own (docs/specs/onboarding-projects-page.md:70-78, 99-104; ProjectsPage.tsx:133-146).
- **Not run in a browser.** The page was read from source only. No `gx-ui-check` run was done.
- **Epics page before any project.** The Epics page shows `EmptyState title="No epics yet."` with the new-design action (webui/src/epics/EpicsPage.tsx:339). That is the likely landing page after login; the default landing route was not checked.

## Other things a fresh install needs

- **git.** The project add needs a git repo and gx shells out to `git` everywhere. No startup check was found, so a missing `git` shows up only when an action fails. Not run without git.
- **macOS login job.** `gx server install` is optional, macOS only, and uses the installing shell's PATH (see above). With `XDG_STATE_HOME` set differently it refuses (README.md:113-114).
- **Ticket store backup.** A fresh install prints `warning: ticket store has no push remote configured; tickets are not backed up` in `gx server status` (cmd/serverctl/server.go:545-547; ran).
- **Skill bundle.** `gx server start` and `gx server restart` install the skill bundle into the person's agent folders (`skills: N installed`, `Claude agents: 1 installed`). It touches `~/.claude` and, for Codex, `~/.agents`-style roots (cmd/skills/skills.go:471-494; the roots were not listed).
- **Telemetry for the spend meter.** The server also starts a Claude usage read on its own (`limits reading failed ... no spend line in usage text` in the log on a logged-out scratch HOME). It is a `/usage` read, not a prompt; not confirmed to be free.
- **Upgrade.** After upgrading gx, `gx server restart` (README.md:108).

## Open items (waiting for the Person or unconfirmed)

- Firefox import steps on Linux and macOS: Mozilla's page would not load. Needs a human with a browser, or another fetch.
- Chrome on macOS using the system keychain, and the macOS profile-trust inference: need a real Mac with a second browser, not run.
- `command -v git` absence behaviour: not run without git.
- `gx claude doctor` / `gx codex doctor` cost: not run.

Follow-up filed for the gx tool fault found on the way: `gx:follow-ups/1897` (start with claude missing gives no cause; fresh install prints a backup folder with nothing in it).

## Probe commands

All probes used a scratch HOME and state, never the live server. `gx` is the build of this checkout.

```sh
# setup
S=/path/to/scratchpad                       # any empty scratch folder
mkdir -p $S/fi/home $S/fi/state $S/fi/data $S/fi/bin $S/lo/claude $S/lo/codex $S/lo/home
go build -C <repo checkout> -o $S/bin/gx .
ln -sf $S/bin/gx $S/fi/bin/gx
FI="env -i HOME=$S/fi/home CLAUDE_CONFIG_DIR=$S/fi/home/.claude XDG_STATE_HOME=$S/fi/state XDG_DATA_HOME=$S/fi/data PATH=$S/fi/bin:/usr/bin:/bin"
```

```sh
# 1. claude missing (nothing named claude in $S/fi/bin): waits 45 s, then fails
$FI $S/fi/bin/gx server start
$FI $S/fi/bin/gx server status        # not running
$FI $S/fi/bin/gx server logs          # shows "claude is not on PATH"
```

```sh
# 2. claude present, codex missing: starts
ln -sf "$(command -v claude)" $S/fi/bin/claude
$FI $S/fi/bin/gx server start
$FI $S/fi/bin/gx server status
$FI $S/fi/bin/gx server web-url
$FI $S/fi/bin/gx project list --json  # only "scratch", built_in true
$FI $S/fi/bin/gx server logs          # codex warning
curl -sk -o $S/gx-root.cer https://127.0.0.1:7422/gx-root.cer
openssl x509 -inform DER -in $S/gx-root.cer -noout -subject -dates -ext basicConstraints,nameConstraints
```

```sh
# 3. stop only the probe server: take its pid from "gx server status", check it with ps, then
ps -o pid,command -p <pid>
kill <pid>
```

```sh
# 4. login checks, logged out (scratch config dirs) and logged in (real ones, output is personal: read loggedIn only)
env HOME=$S/lo/home CLAUDE_CONFIG_DIR=$S/lo/claude claude auth status --json; echo "exit=$?"
env HOME=$S/lo/home CODEX_HOME=$S/lo/codex codex login status; echo "exit=$?"
claude auth status --json
codex login status
```

```sh
# 5. release assets and cask
gh release view v0.60.0 --repo elentok/git-helpers --json assets,tagName --jq '.tagName, (.assets[].name)'
gh api repos/elentok/homebrew-stuff/contents/Casks/gx.rb --jq .content | base64 -d
gh release download v0.60.0 --repo elentok/git-helpers --pattern 'gx_Linux_x86_64.tar.gz' --dir $S/rel
tar -tzvf $S/rel/gx_Linux_x86_64.tar.gz
```

`gx server status` showed no bind warning when the probe ran, so port 7422 was free. If a real gx server holds it, `gx server status` prints a bind warning and the web steps cannot be repeated.
