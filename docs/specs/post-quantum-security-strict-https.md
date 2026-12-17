# Strict HTTPS (Milestone 1 of post-quantum-security)

Source: map tickets 01 to 10 of `gx:post-quantum-security-strict-https`.

## Problem Statement

Someone can record the Person's web UI traffic today and decrypt it later, when quantum computers
can break the key exchange. gx's web listener still accepts TLS 1.2 and any key-exchange group the
client offers, so a client may negotiate a classical-only exchange. The Person also cannot see what
each device negotiated, and cannot tell why a device failed to connect.

## Solution

gx gets a live setting, "strict mode", that is on by default. In strict mode the web listener only
accepts TLS 1.3 with a hybrid ML-KEM key exchange (the classical half stays, so a flaw in ML-KEM alone
does not expose recorded traffic). The Web logins page shows each login's negotiated TLS version and
key-exchange group, and a "Blocked connections" section shows failed handshakes with a plain reason.
The Person can turn strict mode off in Settings, or from a terminal on the gx machine. The terminal
command is the recovery path when the only device the Person has is locked out.

Every client tested negotiates TLS 1.3 and X25519MLKEM768 with gx, so strict mode locks none of them
out: Chrome, Chromium, Firefox 162, Safari on macOS and iOS, and the iOS Home Screen app. An untested
device, or an old tool such as the curl that ships with macOS, can be locked out.

## User Stories

1. As the Person, I want gx's web listener to require TLS 1.3 and a hybrid ML-KEM key exchange by default, so that recorded traffic cannot be decrypted later by a quantum attack.
2. As the Person with an existing install, I want strict mode on after I upgrade with no action, so that I am protected without finding a setting.
3. As the Person, I want strict mode to accept X25519MLKEM768, so that Chrome, Firefox and Safari keep working.
4. As the Person, I want strict mode to also accept SecP256r1MLKEM768 and SecP384r1MLKEM1024, so that other hybrid clients work.
5. As the Person, I want strict mode to refuse pure ML-KEM1024 and every classical-only group, so that no recorded session depends on one algorithm family.
6. As the Person, I want the group list fixed in the code with no setting, so that a typo cannot lock me out.
7. As the Person, I want a client whose first key share is classical but which also offers a hybrid group to still connect, so that browsers are not refused for an extra round trip.
8. As the Person, I want a "Strict HTTPS" row in Settings (Web UI, Access, Sign-in, beside the one-time code row), so that I find the setting where I find other sign-in settings.
9. As the Person, I want turning strict mode off to show a risky-when-off confirm, so that I do not weaken protection by accident.
10. As the Person, I want a change to apply to new connections at once with no restart, so that I can recover quickly.
11. As the Person, I want open connections left alone when I flip the setting, so that my current page does not break.
12. As the Person, I want to run `gx server settings-set --set server.web.strict-tls=false` on the gx machine, so that I can recover when every browser I own is locked out.
13. As the Person, I want the `gx` CLI, the TUI and the other unix-socket callers to keep working in strict mode, so that the recovery command always works.
14. As the Person, I want the web toggle to refuse turning strict mode on from a browser that strict mode would lock out, so that I do not cut the branch I am sitting on.
15. As the Person, I want that refusal to say "This browser would be locked out by strict mode.", so that I know why.
16. As the Person, I want the same refusal when I press Reset on the row (which removes the key, so strict mode is on), so that the guard cannot be bypassed by accident.
17. As the Person, I want the same refusal for a batch write that includes the key and leaves strict mode on, so that the guard holds for every web write.
18. As the Person, I want the terminal command and a hand-edited `config.json` unguarded, so that I can always set the value from the machine.
19. As the Person, I want each web login to show "TLS 1.3 · X25519MLKEM768" (its latest negotiated version and group), so that I see which devices are protected.
20. As the Person, I want a login that has not made a request since the upgrade to show no TLS line, so that gx never shows a guess.
21. As the Person, I want `gx server web-logins` to show a TLS column (version and group) in its text output and in `--json`, so that the terminal shows what the web page shows.
22. As the Person, I want a "Blocked connections" section on the Web logins page, so that I can see which clients gx refused.
23. As the Person, I want that section hidden when there are no failures, so that the page stays clean.
24. As the Person, I want one row per remote IP and reason, each showing the IP, the time, its own count and its own reason, so that I can recognise the device and one IP with two reasons shows two rows.
25. As the Person, I want each row to list the TLS versions and groups the client offered in the failure it counts, so that I see what it lacks.
26. As the Person, I want the reason "This client only supports TLS 1.2 or older. Strict mode needs TLS 1.3." when the connection handshook under the strict config, the client offered no TLS 1.3 and the error is a version mismatch, so that I know to update or replace the client.
27. As the Person, I want the reason "This client has no post-quantum key exchange (ML-KEM). Strict mode needs one." only when the connection handshook under the strict config, TLS 1.3 was offered with no accepted hybrid group and the error is a key-exchange mismatch, so that the reason is never shown for a failure strict mode did not cause.
28. As the Person, I want the reason "The client stopped the handshake and sent this alert: <alert name>." when the client sends an alert (for example it did not trust the certificate), so that I do not blame strict mode.
29. As the Person, I want the reason "The handshake failed: <Go error text>." for any other Go handshake error (including a version or group mismatch while strict mode is off), so that nothing real is hidden and nothing is mislabelled.
30. As the Person, I want a blocked-connection row to show "possibly <login name>" when its IP equals a login's last IP, so that I can guess the device without gx claiming a tie.
31. As the Person, I want that hint to name only the most recently used matching login, so that the hint stays one name.
32. As the Person, I want failures kept in a rotating file that survives a restart, so that I can read what happened before the server restarted.
33. As the Person, I want at most 100 rows (one per IP and reason) and nothing older than 7 days, so that the list stays small and recent.
34. As the Person, I want at most one recorded line per IP and reason per minute, with each written line carrying the number skipped since the last line for that IP and reason, so that a scanner cannot fill the file and the counts stay right.
35. As the Person, I want the failure file bounded to 1 MiB per file and 3 files, so that it cannot grow without limit.
36. As the Person, I want rows rebuilt from the file at server start to match the rows shown before the restart, so that a restart does not change the view.
37. As the Person, I want the Blocked connections section to link to the strict mode row in Settings and never mention the TUI, so that I can recover from the web when another device works.
38. As the Person, I want a server log line for each recorded failure with the IP, the reason and, only for the two strict-mode reasons, the exact command `gx server settings-set --set server.web.strict-tls=false`, so that the log tells me how to recover.
39. As the Person, I want the other two reasons to get a plain log line without the command, so that an untrusted-certificate failure, or any failure with strict mode off, does not point me at strict mode.
40. As the Person, I want docs that explain the setting, what a refused client sees and the command, so that I can find the answer outside the app.
41. As the Person, I want no explanation page for plain HTTP (it still only redirects), so that nothing new is served to unknown clients.
42. As a maintainer, I want the web listener to read the setting per connection, so that one listener serves both modes.
43. As a maintainer, I want a good handshake's version and group read from the request's TLS state and saved with the login's existing last-used write (at most once a minute), so that the view costs no extra writes.
44. As a maintainer, I want every web client used by gx's tests (the Go test clients and the Playwright browsers) to work under strict mode, so that the default does not break the suite. Map ticket 10 ran the Go suites and the e2e flows against a strict listener: no failure is caused by strict mode (every handshake was TLS 1.3 X25519MLKEM768), and no `GODEBUG` setting in the repo turns the hybrid group off. The tests that fail do so on the baseline too.
45. As the Person, I want a client that closes the connection mid-handshake, resets it (connection reset or broken pipe) or times out, with no refusal and no alert, not recorded, not listed and not logged as a refusal, so that a browser cancelling a preconnect never shows my working device as blocked.
46. As the Person, I want the listener's handshake bounded to 10 seconds, with a timeout closed quietly, so that a client that stalls cannot hold a socket and a goroutine forever.

## Implementation Decisions

### Setting

- Key `server.web.strict-tls`, a global boolean registry entry, default true. No stored value means on. It is one value in the global config, written by both the web Settings page and `gx server settings-set`.
- It follows the pattern of `server.web.totp` end to end: registry entry in Web UI, Access, Sign-in; a label; the config field and its raw-config parse; the live settings snapshot (stored inverted so a zero value keeps strict mode on); and the reload change table so a change applies to new connections.
- The row is risky when turned off, with a confirm text that says turning it off lets clients with weaker key exchange connect. The label and the exact confirm and description wording are the implementer's choice, in plain words; the label suggested here is "Strict HTTPS".
- The setting applies to new connections with no restart. Open connections keep what they negotiated. gx does not cut them.

### Strict handshake rules

- Strict mode requires TLS 1.3 and one of three key-exchange groups: X25519MLKEM768, SecP256r1MLKEM768, SecP384r1MLKEM1024. The list is fixed in code with no setting. Pure ML-KEM1024 and all classical groups are refused.
- Non-strict mode keeps today's behaviour (TLS 1.2 and up, Go's default groups).
- The web listener picks the config per connection from the live setting, using two prebuilt configs (strict and not), not a clone per hello.
- A client whose first key share is classical but which offers an accepted hybrid group gets a HelloRetryRequest and succeeds. A client with no accepted group, or with only TLS 1.2, is refused with a TLS alert.

### Capturing failures

- The listener runs the handshake itself and records, for each recorded failure, the error, the remote IP and the ClientHello the server saw (offered versions and groups) together. The Go error is an untyped string and the hello holds no key shares.
- The handshake has a bounded deadline of 10 seconds, set where the listener now clears its read deadline. A timeout is closed quietly (see below). Measured Go server texts under the strict config (ticket 10): TLS 1.2 only gives `tls: client offered only unsupported versions: [303]`; no hybrid group gives `tls: no key exchanges supported by both client and server`; a client alert gives `remote error: tls: <alert>` (a Go client sends `bad certificate`); a bare close gives `EOF` or `unexpected EOF`; a stall gives an `i/o timeout` (`*net.OpError`, `errors.Is(err, os.ErrDeadlineExceeded)`). The `unknown certificate authority` alert text was not seen on the wire, so no rule depends on it.
- The two strict-mode reasons ("no TLS 1.3" and "no hybrid group") are chosen only when the connection handshook under the strict config and the error is a version or group mismatch (the client got `protocol_version`, or the error is "no key exchanges supported"). The recorded hello then picks between the two. Any other failure uses the alert reason when the client sent an alert, and the Go error reason otherwise. With strict mode off the strict-mode reasons never appear.
- Not recorded, not listed and not logged as a refusal: a bare close, EOF, connection reset, broken pipe or timeout with no refusal and no alert. The listener tests for this set with `errors.Is`, never with the error text (reset and broken-pipe texts carry addresses): `io.EOF`, `io.ErrUnexpectedEOF`, `syscall.ECONNRESET`, `syscall.EPIPE`, `os.ErrDeadlineExceeded` and `net.ErrClosed`. Recorded: strict-mode refusals, client alerts, and other Go handshake errors.
- A row's key, and the one-line-per-minute limit, use the IP and the reason kind: one of the four fixed kinds, with the alert name added for the alert kind. The Go error text is not part of the key, because some texts change on every connection (the client port, a record length). The row shows the Go error text of its latest failure.
- The log line prints the turn-off command only under the same rule as the two strict-mode reasons.
- Beyond the 10-second deadline and the rule above, the mechanism is the implementer's choice, within the research findings.

### Failure file and rows

- A rotating file in the state dir, one line per recorded failure, bounded at 1 MiB per file and 3 files. Its name and line format are the implementer's choice.
- One line per IP and reason per minute at most. Each written line carries "N skipped since the last line" for that IP and reason. A row's count is the sum of its lines' own failure plus their skipped counts, so rows rebuilt at server start match the rows shown before. When a key's minute ends with a skipped count above 0, the server writes a "N skipped" line for it and drops the key from memory, so memory holds only keys active in the last minute. It also writes pending skipped counts on a clean shutdown. A crash can lose at most one minute of counts.
- The view groups the file into one row per IP and reason, newest first, with at most 100 rows, dropping rows older than 7 days. Rows rebuild from the file at server start. One IP can have two rows.
- A row shows the IP, the time, its own count, its own reason, and the offered versions and groups from its latest failure. If the IP equals a login's last IP, it also shows "possibly <login name>" for the most recently used matching login. A failure is never tied to a login for certain. The wire shape carries these fields per row.

### Successes on the login

- The login record stores the latest negotiated TLS version and group from the request's TLS state. They update with each lookup and persist with the login's existing last-used write (at most once a minute). Older records show no TLS line until their next request.
- The login payload carries the version and group, so the Web logins page, the single-login page's list data and `gx server web-logins --json` all see them. The generated TypeScript types are regenerated with the repo's type-generation target.

### Web logins page

- Each login row gets a line such as "TLS 1.3 · X25519MLKEM768" when known.
- A "Blocked connections" section under the list shows the rows. It appears only when there are failures. It links to the Strict HTTPS row in Settings and does not copy the control. No new page and no new Settings link.
- No web copy mentions the TUI.

### Web guard

- The settings write route refuses a web write that leaves strict mode on when the request's own connection (negotiated version and group) strict mode would refuse. That covers writing true, Reset (removing the key, which means on), and a batch write that includes the key. The refusal text is "This browser would be locked out by strict mode."
- A request on the unix socket has no TLS state and is never guarded. A hand-edited `config.json` is never guarded. A write that leaves strict mode off is never guarded.

### Recovery and messages

- Recovery for a Person with no working browser: run `gx server settings-set --set server.web.strict-tls=false` on the gx machine. No dedicated recovery command. The unix socket is untouched by strict mode.
- A locked-out client sees only the TLS alert and the browser's own error (Chrome and Chromium: ERR_SSL_VERSION_OR_CIPHER_MISMATCH; Firefox: an "old software" page with SSL_ERROR_NO_CYPHER_OVERLAP; WebKit: a generic TLS error). gx cannot show it anything. The plain-HTTP redirect to HTTPS has no explanation page.
- Each recorded failure writes one server log line (within the one-per-IP-and-reason-per-minute limit). For the two strict-mode reasons it carries the IP, the reason and the exact turn-off command. For the other two reasons it is a plain line with no command. Unrecorded closes write no refusal line.

### CLI

- `gx server web-logins` text output gets a TLS column (version and group), and `--json` carries the same data. No new terminal command lists blocked connections. `gx server status` and `gx server web-url` are unchanged.

### Docs

- The web UI security doc documents the setting, what a refused client sees and the command. The README config table gets a row for the key.

### Decided by default

- Open connections are not closed on a flip.
- No push or Telegram notification on a refusal (a scanner would trigger it).
- Group list not settable.

## Testing Decisions

A good test checks behaviour a person or a client can observe: what handshake succeeds or fails, what a page or command shows, what a write returns. It does not check which internal function ran.

Seams, highest first:

- **The real web listener with real TLS clients (Go).** Start the web server with the in-process harness and connect with Go clients configured for TLS 1.2 only, classical groups only, and the default (hybrid). This covers the strict rules, the per-connection live flip, failed-handshake capture and the four reasons, with the file and its limits. Reason: this is where every network behaviour is observable, and the harness already starts real listeners. Prior art: the existing web server tests that dial the listener and the web client helper in the server test harness. The helper's client uses the default curves. Map ticket 10 settled story 44: the existing suites and e2e flows pass under a strict listener, with only baseline failures. `testutil/gxfixture/env.go` passes the caller's `GODEBUG` through to the server, so a shell with `GODEBUG=tlsmlkem=0` would fail every strict test; a test that runs under strict mode must not set it.
- **The settings write route.** A web-style request (with TLS state) and a socket-style request (without) against the settings route, covering the guard for true, Reset and a batch, and the unguarded paths. Prior art: settings route and writer tests.
- **The settings registry and reload.** The entry's default, label, risky-off behaviour and the live reload. Prior art: the registry tests and the tests for the one-time code setting.
- **The login store.** Version and group saved with a lookup and persisted with the throttled write. Prior art: web auth store tests.
- **The web UI components (vitest).** The login rows with and without a TLS line, and the Blocked connections section (hidden when empty, the four reason texts, "possibly" hint, the Settings link, no TUI wording). Prior art: the Settings and Web logins component tests.
- **The terminal command.** `web-logins` text and JSON with the TLS column. Prior art: the web-logins command tests.

Existing flows that touch the changed screens are updated where they assert the Access group's contents or the Web logins rows. No new Playwright flow is added.

## New e2e flows

New e2e flows: 0

Vitest component tests and Go listener tests cover the new rows, the section and the guard. A Playwright flow adds a real browser only to see the same rows, and a failed handshake cannot be made by a browser the fixture drives, so a flow would add cost and no coverage.

## Verification

Strict handshake rules and the live flip (stories 1 to 7, 10, 11, 42)

- Flows to run: the Settings global journey (flow 200) and the web login flow (102), to show the app still works over strict TLS.
- Checks against a temporary gx server with the web listener on and strict mode on (OpenSSL 3.5 or newer for the group names): `openssl s_client -connect <host:port> -tls1_2` fails with a protocol alert; `openssl s_client -connect <host:port> -tls1_3 -groups X25519` fails with a handshake failure; `openssl s_client -connect <host:port> -tls1_3 -groups X25519MLKEM768` connects and prints TLS 1.3 and the group (story 3). `-groups SecP256r1MLKEM768` and `-groups SecP384r1MLKEM1024` each connect (story 4). `-groups MLKEM1024` fails with a handshake failure, and so does `-groups X25519` (story 5). `-groups X25519:X25519MLKEM768` (a classical first key share, a hybrid group also offered) connects, and the same Go client run with a trace shows one HelloRetryRequest (story 7). `curl` from macOS (LibreSSL) exits 35. After `gx server settings-set --set server.web.strict-tls=false` the classical commands connect with no restart, and after `--set server.web.strict-tls=true` they fail again (story 10).
- Open connection survives a flip (story 11): a Go client with keep-alive opens a connection with `-groups X25519` while strict mode is off, then strict mode is turned on, then the same client reuses the open connection for a request, which succeeds; a new connection from it is refused.
- New flows or scenarios: none. If the server's `openssl` is older than 3.5 and lacks the hybrid group names, use a Go client for the hybrid checks.

The suite under strict mode (story 44)

- Settled by the result of the research map ticket that runs the Go suite and the e2e flows against a strict listener. No check here, and the spec does not claim they pass. Playwright Chromium and WebKit were measured in ticket 03 and negotiate X25519MLKEM768.
- New flows or scenarios: none.

Default and Settings row (stories 2, 8, 9, 40)

- Flows to run: flow 200 (Settings global journey, Access group).
- Checks: with no `server.web.strict-tls` key in `config.json`, `gx server settings` shows strict mode on; the Strict HTTPS row sits in Web UI, Access, Sign-in; turning it off in the browser shows the confirm; the web UI security doc and the README config table name the key.
- New flows or scenarios: none.

Recovery, log lines and what is recorded (stories 12, 13, 18, 38, 39, 45, 46)

- Flows to run: none.
- Checks: with strict mode on, `openssl s_client -tls1_2` against the listener, then the server log has one line with the IP, the reason and `gx server settings-set --set server.web.strict-tls=false` (story 38). A client that negotiates the hybrid group but rejects the certificate (a Go client with the default groups and without the root, which sends the `bad certificate` alert; do not use `openssl s_client` for this check, because it sends its alert as a plain record and Go reports `bad record MAC`, a Go error reason, not an alert) writes a plain line with the alert reason and no command (story 39). Do not use macOS curl for this check: it has no hybrid group, so strict mode refuses it first. Repeating the failing client within a minute writes no second log line. `gx server settings-set --set server.web.strict-tls=false` exits 0 (story 12).
- Strict mode off (stories 27, 29, 39): with strict mode off, a Go client limited to X25519 and without the root (it sends the `bad certificate` alert) writes a plain line with the alert reason and no command, and no line says "no post-quantum key exchange" or prints the command. A TLS 1.2 client that connects fine writes no line.
- Unrecorded closes (story 45): a small Go client (or `nc -N`) that opens a TCP connection, writes `16 03 01` and closes at once, and a Go client that sets `SetLinger(0)` and closes to send a reset, leave no new log line, no file line and no new row. Each must finish well under 10 seconds. Do not use macOS `nc` without `-N`: it keeps the socket open and tests the 10-second timeout of story 46 instead.
- Stalled handshake (story 46): a client that sends `\x16\x03\x01` and then sends nothing is dropped by the server after about 10 seconds (`nc` shows the connection closed), with no file line and no row. One run takes about 10 s; 3 runs in parallel fit a 30 s window.
- Socket callers (story 13): while strict mode is on, `gx server status` and `gx server web-logins` work.
- Hand edit (story 18): with strict mode off and a classical-only client connected, hand-edit `config.json` to set `server.web.strict-tls` to true (the file is watched), and a new classical-only connection is then refused. No guard stops the edit.
- New flows or scenarios: none. Runs: the log-line checks make at most 3 failing connections, each under 1 s, inside the minute-long limit window.

Web guard (stories 14 to 17)

- Flows to run: flow 200 (Settings global journey).
- Checks: sign in from a browser with strict mode off, then open `https://<host>/` with a client the guard would refuse (a Go or `openssl` TLS 1.3 client with X25519 only: it can POST `/v1/settings` once signed in, so use the fixture's cookie) and send `{"changes":[{"key":"server.web.strict-tls","value":true}]}`; the answer is refused with "This browser would be locked out by strict mode.". Repeat with `{"changes":[{"key":"server.web.strict-tls","remove":true}]}` (Reset) and with a batch that includes another key beside the strict-tls key. The same writes from a hybrid client succeed. `gx server settings-set --set server.web.strict-tls=true` succeeds.
- New flows or scenarios: none.

Success view (stories 19 to 21, 43)

- Flows to run: flow 106 (sign out another device, which opens the Web logins page).
- Checks: sign in from a hybrid client, open Settings, Web logins: the login row shows "TLS 1.3 · X25519MLKEM768". `gx server web-logins` shows a TLS column with the same text, and `gx server web-logins --json` has the version and group.
- New flows or scenarios: none.

Blocked connections (stories 22 to 37)

- Flows to run: flow 106 for the Web logins page.
- Checks: with strict mode on, run one TLS 1.2 client and one classical-only client from the same machine (so one IP). The Web logins page shows the Blocked connections section with two rows for that IP (one per reason), each with IP, time, count 1, its own reason text and its own offered versions and groups, and a link to the Strict HTTPS row (stories 22 to 27). Running the TLS 1.2 client a second time gives one row with count 2, not a third row. With no failures the section is absent. Restarting the server shows the same rows and counts as before the restart (story 36).
- Row key (stories 24, 29, 33, 34): two failures from one IP with the same reason kind but different Go error texts (for example two different oversized-record lengths) give one row with count 2 and the latest text.
- Pending counts (stories 34, 36): three failures of one reason from one IP in one minute, then a wait past the minute and a server restart, still show row count 3.
- Alert reason (story 28): a client that negotiates the hybrid group and rejects the certificate (the Go client of the log-line check) adds a row whose reason starts "The client stopped the handshake and sent this alert:" and names the alert.
- Possibly hint (stories 30, 31): two logins signed in from the same machine share one last IP; the row for that IP shows "possibly <name>" with the name of the login used most recently, and using the other login last changes the name.
- Count and skipped lines (story 34): three failing connections of one reason from one IP inside a minute write one file line and one log line; after the minute, a fourth failure writes a line carrying "2 skipped" and the row count is 4, before and after a restart.
- 100 rows and 7 days (story 33): a failure file seeded (copy the line format from a real failure line) with 120 distinct IPs, one of them with only lines older than 7 days, shows at most 100 rows and no row from the old IP. The row is dropped when its last line is older than 7 days.
- Rotation (story 35): a live failure file padded to just under 1 MiB, then one real failure, leaves a new live file and a `.1` file; repeating this twice more leaves exactly the live file, `.1` and `.2`, never a `.3`.
- No TUI wording (story 37): save the Web logins page text with a Blocked connections row on screen (`playwright-cli` snapshot) and run `rg -i tui` over it: no match.
- New flows or scenarios: none (the Playwright suite adds none).

Plain HTTP (story 41)

- Flows to run: none.
- Checks: `curl -i http://<host:port>/` answers a redirect to `https://` with no body page about strict mode.
- New flows or scenarios: none.

## Out of Scope

- Login cookie replay and device binding, Slack transport, secrets in `config.json` at 0644, and a recovery path that is not a terminal command: the crypto audit found these, and the Initiative's Gate decides their Milestone. This Milestone's goal limits the PR to the setting, the per-client view and the recovery path.
- Push payload encryption, VAPID, Telegram, stored-secret encryption and post-quantum certificates (later Milestones).
- A settable group list, a dedicated recovery command, an explanation page for refused clients, closing open connections on a flip, and push or Telegram notifications on a refusal.
- A terminal list of blocked connections, and changes to `gx server status` and `gx server web-url`.
- Apple refusal screens (not measured) and whether newer browsers upgrade `http://` before gx sees it (not measured).

## Further Notes

- Existing installs get strict mode on at upgrade, with no marker. The Person chose this over opt-in because every client tested works. An untested device can be locked out after the upgrade, which is why the terminal recovery command is documented and logged.
- Firefox's `security.tls.enable_kyber` set to false produces a refused client for manual checks. Chrome has no working switch.
- The changelog entry is drafted at release time and should state that strict HTTPS is on by default and how to turn it off.
