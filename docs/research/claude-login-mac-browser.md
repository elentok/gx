# logout/16: does a sign-in started by gx open a browser on the gx Mac

Ticket: `gx:logout/16`. Claude Code 2.1.333, macOS arm64, 2026-12-01.
Builds on `docs/research/claude-login-without-browser.md` (branch `research/claude-login-without-browser`).

Evidence labels:

- **Observed**: seen in a run listed below.
- **Source**: read in the minified JavaScript of `/Users/david/.local/share/claude/versions/2.1.333`
  (`strings -n 8`; called "bundle"). Search for the quoted snippet to find it.
- **Inferred**: follows from the two above, but no run showed it.

## Answers

1. **Yes.** With piped stdin, `claude auth login` runs `open <localhost-callback URL>`. A shim caught the call
   (observed). That a real tab then appears is inferred, because no run was allowed to reach `/usr/bin/open`.
2. **Yes.** Set `BROWSER=/usr/bin/true`. Claude still prints the manual URL and still reads a pasted code on stdin
   (observed with a made-up code). A `BROWSER` key in a settings file overrides the process environment, so also pass
   `--settings '{"env":{"BROWSER":"/usr/bin/true"}}'` (observed).
3. Not needed, since the browser can be stopped. If a tab did finish the sign-in, the process would save the login,
   print `Login successful.` and exit 0 by itself (source). The localhost callback path with a made-up code made it exit 1
   by itself (observed).

Recommended command:

```
BROWSER=/usr/bin/true CLAUDE_CODE_FULL_SIGN_IN_LINK=1 \
  claude --settings '{"env":{"BROWSER":"/usr/bin/true"}}' auth login
```

Run L ran this exact command and environment, with a temp `settings.json` that tried to set another browser.
`CLAUDE_CODE_FULL_SIGN_IN_LINK=1` comes from the earlier research. Every probe set it.

## How Claude opens the browser (source)

- Login flow, `startOAuthFlow`: `if(g===void 0)await e(f);else if(r?.skipBrowserOpen)await e(f,g);else await e(f),await Ed(g)`.
  `f` is the manual URL and `e` prints it with the prompt. `g` is the localhost URL and `Ed` opens it.
  The print comes first.
- The opener: `n=vf()?.browser,i=n!==void 0?n??void 0:s.BROWSER,...let a=i||"open";return await O(r,a,[o],...)`.
  It runs one executable with the URL as its only argument. It resolves `open` through `PATH`.
- `BROWSER` is the executable name. Nothing splits it into arguments, so `BROWSER="cmd --flag"` names a missing file
  (inferred).
- `vf()?.browser` comes from a client attached to a background session. `auth login` has none (inferred).
- The login ignores the opener's result (`await Ed(g)`, value unused).
- The `no_display` early return applies to Linux only (`E()==="linux"&&!s.DISPLAY&&!s.WAYLAND_DISPLAY`).

## The gx server environment (observed, read only)

- `launchctl print gui/501/com.elentok.gx.server` shows `domain = gui/501`, state running.
- `~/Library/LaunchAgents/com.elentok.gx.server.plist` sets only `PATH` in `EnvironmentVariables`.
  No directory on that `PATH` holds an `open` ahead of `/usr/bin` (checked with `test -x`).
- `~/.claude/settings.json` has no `BROWSER` string today.
- The probe shell was in an Aqua session (`launchctl managername` printed `Aqua`). The probes were children of this
  shell, not of the gx server.

## Probe safety

- Each run used `env` built from scratch: `PATH=$T/bin:/usr/bin:/bin`, `HOME` and `CLAUDE_CONFIG_DIR` and `TMPDIR`
  under a fresh `mktemp -d`, `USER`, `CLAUDE_CODE_FULL_SIGN_IN_LINK=1`, and `BROWSER` as listed.
- `$T/bin` held shims for `open`, `security`, `osascript`, `true`, `logbrowser` and `settingsbrowser`. Each only logged
  its arguments. The `security` shim exited 44 and never called the real tool.
- Each run was wrapped in `sandbox-exec` with: deny all file writes outside `$T` and `/dev`, deny exec of
  `/usr/bin/open`, `/usr/bin/security` and `/usr/bin/osascript`, and `deny lsopen`. A check before the runs showed
  `execvp() of '/usr/bin/open' failed: Operation not permitted`, and the same for `security`.
- The only keychain calls were `security find-generic-password` for `Claude Code-<8 hex>` and
  `Claude Code-credentials-<8 hex>`, the hashed names of the temp config dir. The real item has no suffix.
- No valid code was sent. No `.credentials.json` appeared in the config dirs.
- `login.keychain-db` had the same modification time and size before the first probe batch and after the second.
- After the runs, `ps` showed no `auth login`, `sandbox-exec` or probe process. The temp dirs were removed.

## Runs (observed)

Every run printed this before anything else (`state` and `code_challenge` masked):

```
Opening browser to sign in…
If the browser didn't open, visit:
https://claude.com/cai/oauth/authorize?code=true&client_id=9d1c250a-...&redirect_uri=https%3A%2F%2Fplatform.claude.com%2Foauth%2Fcode%2Fcallback&...&state=<43>
Paste code here if prompted >
```

"Rejected" means that after `abc#def` plus newline on stdin, the process printed
`Couldn't log in: That code wasn't accepted. It may be incomplete, expired, already used, or from an earlier sign-in attempt. Sign in again to get a new code.`
and exited 1. Each process was still alive 4 s after the prompt.

| Run | stdin | `BROWSER` | Opener the shim logged | Result |
| --- | --- | --- | --- | --- |
| A | pipe | unset | `open <localhost URL>` | rejected |
| B | pipe | `$T/bin/logbrowser` | `logbrowser <localhost URL>`, no `open` | rejected |
| C | pipe | `/usr/bin/true` | none | rejected |
| D | pipe | `true` | the `true` shim, found through `PATH` | rejected |
| E | pipe | empty string | `open <localhost URL>` | rejected |
| F | pipe | `/nonexistent/browser` | none | rejected, no error shown |
| G | PTY | `/usr/bin/true` | none | rejected |
| H | PTY | unset | `open <localhost URL>` | rejected |
| I | pipe, then closed | `/usr/bin/true` | none | still running 10 s after EOF, then killed |
| J | pipe | `$T/bin/logbrowser` | localhost URL | callback with wrong state, see below |
| J2 | pipe | `$T/bin/logbrowser` | localhost URL | callback with right state, see below |
| K | pipe | `/usr/bin/true`, plus `settings.json` `env.BROWSER=$T/bin/settingsbrowser` | `settingsbrowser` | rejected |
| L | pipe | as K, plus `--settings '{"env":{"BROWSER":"/usr/bin/true"}}'` | none | rejected |

The `security` shim lines in the raw log were interleaved because two calls ran at once.

### What stops the browser

- Use `/usr/bin/true`. It is absolute, so `PATH` cannot change it, and it exits 0.
- `true` also works. An empty value does **not**: it falls back to `open`.
- A settings file wins over the process environment (run K). The `--settings` flag wins over the user settings file
  (run L). Managed settings and project settings were not tested.

## PTY compared with a pipe

The browser answer is the same (runs G and H). The differences:

- A PTY wraps the URL in an OSC 8 link, so the URL text appears twice with escape codes. A pipe prints it once, plain.
- A PTY echoes the pasted code and prints `Signing in…`. The probe sent `\r` there.
- **Closing a pipe does not end the process** (run I). It keeps waiting for the localhost callback, so gx must kill it
  to cancel. Source: stdin close rejects only `if((h||R)&&!O.hasReceivedAuthorizationCode())`, where `R` means both
  stdin and stdout are TTYs and `h` is set only with a TTY stdin. This corrects the earlier research, which said that
  ended input gives exit 130 without naming that condition.

## Item 3: the localhost callback

The listener binds `127.0.0.1:<random port>` (observed with `lsof`; source `this.localServer.listen(e??0,"127.0.0.1",...)`).
The port and `state` of the localhost URL go to the opener. The printed URL does not contain the port.

- Right state, made-up code (J2): the request got HTTP 200 `Sign-in was canceled or failed. You can close this window.`
  The process printed `Couldn't log in: Request failed with status code 400` and exited 1 by itself.
- Wrong state (J): HTTP 400 `Invalid state parameter`. The process printed `Couldn't log in: Invalid state parameter`
  and exited 1. One bad request to the port ends the whole sign-in.
- Success (source, not run): the callback resolves the same wait as a pasted code. After the exchange and the save, the
  command writes `Login successful.` and calls `process.exit(0)`. The tab gets a 302 to the success page
  (`handleSuccessRedirect`). stdin lines are ignored once a code has arrived
  (`if(O.hasReceivedAuthorizationCode())return`).

## Not settled

- No run showed a real tab, because `/usr/bin/open` was blocked on purpose.
- No run started from the gx server process itself. The plist shows it adds no `BROWSER`.
- A successful sign-in, through either path, was never run.
- Managed or project settings that set `BROWSER`, and Claude Code versions after 2.1.333.
- Runs used a temp `HOME` with no existing login. A sign-in over an expired real login was not tried.
