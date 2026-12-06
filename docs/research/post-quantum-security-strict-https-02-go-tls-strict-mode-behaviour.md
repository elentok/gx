# Go crypto/tls behaviour for strict HTTPS mode

Map ticket `gx:post-quantum-security-strict-https/02`. Read at commit `dafc30efc` (gx) and Go 1.27.4 (`/opt/homebrew/Cellar/go/1.27.4/libexec/src/crypto/tls`).

Version caveat: `go.mod` says `go 1.27.3`, but the installed toolchain is 1.27.4 and both the source reading and the run used it. I did not read the 1.27.3 source separately. Re-run the probe after any toolchain bump.

The probe is `docs/research/post-quantum-security-strict-https-02-go-tls/probe.go.txt` (stored as `.txt` because the `envguard` test counts `os.Setenv` in every `.go` file; copy it to a `.go` file outside the module to build it; one loopback server, Go clients, and `openssl s_client` from OpenSSL 4.1.0 as the non-Go client). Its full output is `probe-output.txt` next to it. Scenario ids below (A1, B5, ...) refer to that output.

## 1. Default groups and GODEBUG

Source: `crypto/tls/defaults.go`.

- The fixed preference order is `X25519MLKEM768, SecP256r1MLKEM768, SecP384r1MLKEM1024, MLKEM1024, X25519, CurveP256, CurveP384, CurveP521` (`curvePreferenceOrder`, lines 38-43).
- The default-enabled set (`defaultCurveEnabled`, lines 23-34) is: `X25519MLKEM768`, `SecP256r1MLKEM768`, `SecP384r1MLKEM1024`, `X25519`, `CurveP256`, `CurveP384`, `CurveP521`. Pure `MLKEM1024` is in the order list but not enabled by default. Pure ML-KEM-768 does not exist in Go 1.27.4 at all.
- The probe saw the same default list in a default Go client's ClientHello (A1, `groups=[X25519MLKEM768,SecP256r1MLKEM768,SecP384r1MLKEM1024,X25519,CurveP256,CurveP384,CurveP521]`).
- GODEBUG: `tlsmlkem=0` removes all three hybrids from the default set. `tlssecpmlkem=0` removes only the two `SecP...` hybrids and keeps `X25519MLKEM768`. Both are in `internal/godebugs/table.go` (lines 65-66). The repo sets neither (`rg` for `godebug`/`GODEBUG` in non-doc files finds nothing).
- Probe proof: E1/E4 (a default-config server rejects a hybrid-only client once the setting is on) and E5 (`tlssecpmlkem=0` leaves `X25519MLKEM768` working).
- An explicit `CurvePreferences` ignores both settings (`supportsCurve`, `common.go:1287-1308`). Probe proof: E3, with `tlsmlkem=0` and an explicit strict list, `X25519MLKEM768` still negotiates.
- `Config.CurvePreferences` documents that the list order is ignored (`common.go:807-821`). It is a set, not a ranking.

How the server picks a group (`handshake_server_tls13.go:201-231`): take the enabled groups the client also offers, stable-sort groups that have a client key share first, then stable-sort post-quantum groups first. So a hybrid group beats a classical one even when the client's key share is classical. Among hybrids, the client's key share decides, then the fixed order. Probe proof: A5, a client offering `SecP384r1MLKEM1024` before `SecP256r1MLKEM768` gets `SecP384r1MLKEM1024`.

## 2. Strict config: TLS 1.3 and hybrid-only groups

Config used in the probe: `MinVersion: tls.VersionTLS13`, `CurvePreferences: {X25519MLKEM768, SecP256r1MLKEM768, SecP384r1MLKEM1024}`.

| Client | Result | Proof |
|---|---|---|
| Go default client | TLS 1.3, `X25519MLKEM768`, no HRR | B1 |
| First key share classical (`X25519`), hybrid also offered | Handshake succeeds with a HelloRetryRequest. Server `ConnectionState.HelloRetryRequest` is true and the group is `X25519MLKEM768`. One extra round trip. | B5 (openssl `-groups X25519:X25519MLKEM768`); same on a permissive server in A4, A8 |
| Client with no hybrid group, TLS 1.3 offered | Fails. Client sees alert `handshake_failure` (openssl: alert number 40). Server error `tls: no key exchanges supported by both client and server`. | B2, B6 |
| Client with TLS 1.2 only | Fails. Alert `protocol_version` (openssl: alert number 70). Server error `tls: client offered only unsupported versions: [303]`. | B3, B7 |
| Client offering only pure `MLKEM768` or pure `MLKEM1024` | Fails like "no hybrid group". Pure `MLKEM1024` works only if the server lists it explicitly (D1). | B8, B9, D1 |
| Client offering only `SecP384r1MLKEM1024` | Succeeds, that is the group used. | B10 |

Source for the HRR path: `handshake_server_tls13.go:240-246` (`doHelloRetryRequest`). The failure text is at line 215, the version failure at `handshake_server.go:194`.

A narrower list changes who gets in. With `{X25519MLKEM768}` only, a client offering `SecP256r1MLKEM768` plus `X25519` fails (C2), while a client offering `SecP256r1MLKEM768:X25519MLKEM768` succeeds through a HRR (C3). Which groups strict mode lists is a held question; the probe shows listing all three is accepted and Go clients choose among them.

Go's TLS 1.2 path: `supportsCurve` drops the hybrids for versions below 1.3 (`isTLS13OnlyKeyExchange`). Setting `MinVersion: TLS13` is the clear way to refuse 1.2. I did not run a TLS 1.2-allowed, hybrid-only config.

## 3. What the server reads on a good handshake

- `tls.ConnectionState.Version` (uint16) and `ConnectionState.CurveID` (`common.go:253-270`). Names: `tls.VersionName(v)` gives `"TLS 1.3"`; `CurveID` has a `String()` giving `X25519MLKEM768`, `SecP256r1MLKEM768`, `SecP384r1MLKEM1024`, `MLKEM1024`, `X25519`, `CurveP256`, and so on. An unknown id prints `CurveID(30)`. Probe proof: A1, B1, B4, B10 (server-side "OK version=... curve=...").
- `ConnectionState.HelloRetryRequest` is true when the server sent a HRR (A4, B5).
- Under net/http the handler reads the same two fields from `r.TLS` per request (probe G1: `version=TLS 1.3 curve=X25519MLKEM768`). That joins to the login cookie, so successful connections can be shown per signed-in client.
- On a TLS 1.2 handshake `Version` is 1.2 and `CurveID` holds the classical curve (A3: `X25519`).

## 4. What the server reads on a failed handshake

Where the failure surfaces:

- `tls.Conn.Handshake()` returns a plain error. Server-side failures are `*errors.errorString`/`fmt` errors, not a typed error. `tls.AlertError` is only for an alert the peer sent (`alert.go:13`); `tls.RecordHeaderError` is only for a non-TLS record. No sentinel or type separates "no hybrid group" from "no TLS 1.3". The only discriminator is the text. Probe proof: every FAIL line in `probe-output.txt` prints the type.
- `http.Server` logs it as `http: TLS handshake error from <ip:port>: <text>` to `http.Server.ErrorLog`, or to the std logger when `ErrorLog` is nil (`net/http/server.go:1997-2009`). gx's `http.Server` at `server/web/web.go:178` sets no `ErrorLog`. Probe proof: G2.
- gx's `sniffListener` wraps `tls.Server` around each conn (`server/webtls/webtlslistener.go:213`) and leaves the handshake to `http.Server`, so today gx sees the error only through that log line. A listener that calls `HandshakeContext` itself in `sniff` would get the error value directly.
- `GetConfigForClient` (`handshake_server.go:168-170`) is the only hook that sees the hello. It is called once per connection, before version and group selection, and it is not called again after a HRR (probe: `calls=1` in A4, B5, `hrr=false` inside the callback). It does not see the error.

What `ClientHelloInfo` holds (`common.go:444-504`), confirmed by the probe's hello lines (A1, B2, B3, B7):

- `SupportedVersions` (offered versions; for TLS 1.2-only clients it is extrapolated, e.g. `[1.2,1.1,1.0]` for openssl `-tls1_2`, B7).
- `SupportedCurves` (the offered groups, in the client's order, hybrids included).
- `ServerName` (SNI; empty when the client dialed an IP, as the Go test clients do).
- `CipherSuites`, `SignatureSchemes`, `SupportedProtos` (ALPN), `SupportedPoints`, `Extensions` (extension ids only, e.g. 11 for the Go client, 8 for `openssl -tls1_2`).
- `Conn` (a `net.Conn`; `RemoteAddr()` gives ip:port), `HelloRetryRequest`.
- **Key shares are not exposed.** The server cannot tell which group the client sent a key share for, so it cannot tell "classical first key share, hybrid also offered" from "hybrid key share" before the handshake finishes. After a successful handshake only `ConnectionState.HelloRetryRequest` tells.

`hello.Conn` is the conn passed to `tls.Server`. With gx that is the `bufferedConn` (webtlslistener.go:211), so `GetConfigForClient` can write the hello into a field on that wrapper. Probe proof: `recConn` in probe G and the A/B scenarios.

`ConnectionState` after a failed handshake is partial and not useful. After a failed group selection `Version` is TLS 1.3 and `CurveID` is 0. After a failed version selection `Version` is 0. `ServerName` is empty in both. Probe proof: the `state{...}` field on the FAIL lines.

Tying a failure to a client seen before:

- Before HTTP starts gx knows the remote ip:port and the ClientHello. There is no cookie, no User-Agent and no path.
- `ip:port` is unique per connection, so it is a sound join key between the `ErrorLog` line and the hello record. Probe proof: G3 recovered the offered groups `[X25519]` and versions for the failing connection from the `ErrorLog` address.
- Across connections the only stable keys are the remote IP (the port changes) and the hello shape (extension id list, group list, cipher suites, signature schemes, ALPN). A shared NAT, a Tailscale or VPN address, or IPv6 privacy rotation breaks "the same client". A phone's Safari and its Home Screen app share an IP and are hard to tell apart.
- A failed handshake therefore cannot be tied to a signed-in client or to the per-client view keyed by login. It can be shown per remote IP with the offered versions and groups. A successful connection can be tied to the cookie session in the HTTP layer (item 3).
- The failure reason is better derived from the recorded hello than from the error text. If `SupportedVersions` lacks TLS 1.3, the reason is "no TLS 1.3"; if the groups lack every hybrid in the strict list, it is "no hybrid group". That does not depend on Go's error strings, which are untyped and may change between releases.

A locked-out client sees only a TLS alert, so it never loads any gx page. Whatever recovery the later tickets pick cannot be a web page for that client. The `gx` CLI and TUI use a unix socket (`apiclient/client.go:125`) and are unaffected by strict mode. The same port also serves plain HTTP: `sniffListener` hands non-TLS first bytes to `RedirectPlainHTTP` (webtlslistener.go:212, 242), which always redirects to https. That path is a possible place for an explanation, but I did not evaluate it.

## 5. Per-connection config, no listener restart

Yes. `Config.GetConfigForClient` returns the `*tls.Config` for that one connection (`common.go:642-658`). Probe F1-F4 on one listener and one process:

- Permissive: a classical-only client connects (F1).
- Flip to strict (an atomic bool read in the callback): the same client's next connection fails (F2).
- An already-open connection keeps working after the flip (F3, write and read both succeeded).
- Flip back: the classical client connects again (F4).

Notes for the design:

- `web.go:158` passes a fixed `tls.Config` with no `GetConfigForClient`. `web.go:143` already reads a live setting through `w.host.Settings()` (allowed hosts), so reading a strict-mode setting the same way is consistent.
- The returned config may not be modified later (`common.go:646`). Build the permissive and strict configs once and return one of them, instead of calling `Clone()` per hello as the probe does. Each returned config must keep `GetCertificate` (or `Certificates`).
- If the returned config sets no session ticket keys, the parent's keys are used, so a ticket issued under one mode can resume under the other (`common.go:651-657`). In TLS 1.3 the version and group checks run before the resumption check (`handshake_server_tls13.go:70-76`: `processClientHello` then `checkForResumption`), so a resumed connection still has to meet the new policy. This is from reading, not a run.
- Turning strict on does not close connections that are already open (F3). Keep-alive HTTP connections and the event stream stay on their old negotiation until they close. If the setting must take effect at once, gx has to close the open connections itself. This is a design question for the setting ticket.

## 6. Clients of the web listener in this repo

Evidence for "negotiates under strict mode" is the default Go client run (B1) plus reading each config. I did not run each test. None of the Go clients or scripts sets `MinVersion`, `MaxVersion`, `CurvePreferences` or GODEBUG (`rg` for those across `*.go`, `*.ts`, `*.sh` finds only `server/web/web.go:158`).

| Client | Where | Under strict (TLS 1.3, hybrid groups) |
|---|---|---|
| Go test HTTP client with root pool check in `VerifyConnection` | `server/servertest/webclient.go:42-65` (`WebHTTPClient`, `WebTransport`), used by `cmd/cmdtest/web.go:33` and the server tests | Default config. Negotiates TLS 1.3 and `X25519MLKEM768`. Passes. |
| `tls.Dial` with `InsecureSkipVerify` | `server/web/web_leaf_test.go:28` | Default config, same as above. |
| Go HTTP clients in the web-admin tests | `cmd/serverapi/webadmin/server_web_test.go:313, 329` (and the sibling `_test.go` files) | Default config, same. |
| Fixture test client and sign-in client | `testutil/gxfixture/fixturetest/fixturetest.go:503`, `testutil/gxfixture/websignin/websignin.go:47` (`RootCAs` only) | Default config, same. |
| Plain HTTP | `server/web/web_tls_test.go:14` (`plainNoRedirect`), `testutil/gxfixture/webflows/hostfiles_test.go:113` (the other origin is plain HTTP on loopback, `hostfileseed.go:31`) | Not TLS. The sniff listener treats a non-`0x16` first byte as plain HTTP and redirects, so strict mode does not touch it. |
| `gx` CLI, TUI, `apiclient` | `apiclient/client.go:125`, `server/servertest/servertest.go:33` | Unix socket, not the web listener. Unaffected. |
| Playwright e2e | `webui/e2e/playwright.config.ts:16, 23` (Chromium, `ignoreHTTPSErrors: true`), `@playwright/test ^1.64.1` | Not measured here. The bundled Chromium version decides whether it offers a hybrid group; ticket 03 owns browser probes. A Chromium that offers no hybrid group would fail every e2e flow under strict mode, so check this before the default-on decision. |
| `playwright-cli` through `fixturectl open` | `testutil/gxfixture/fixturectl/open.go:36`, `skills/gx-ui-check/SKILL.md` | Not measured here, same reason (whatever browser it launches). |
| Real browsers and the iOS Home Screen app | person's devices | Not measured here. Tickets 03 and 04. |

Not clients of the listener: Telegram, Slack and push senders (`ralphloop/notify/telegram_transport.go`, `slack_transport.go`, `server/pushwire.go`) go out to other servers. `scripts/run-tests-inside-docker-ubuntu.sh` uses `curl` only for the Go download.

## Recommendations for the held questions

- Use `GetConfigForClient` with two prebuilt configs and a live setting. It needs no restart (item 5). Set `MinVersion: TLS13` and an explicit hybrid-only `CurvePreferences` so GODEBUG cannot change the strict set (E3).
- Record the hello in `GetConfigForClient` on the conn wrapper, and have `sniff` run `HandshakeContext` itself. Then the error value, the hello and the remote IP sit in one place, without parsing `http.Server`'s log text. Derive the failure reason from the hello (item 4), and keep the Go error text only as a detail.
- Keep the per-client view of failures keyed by remote IP plus the offered versions and groups. Keep the per-client view of successes keyed by the login session, using `r.TLS.Version` and `r.TLS.CurveID`.
- Do not rely on a web page for recovery of a locked-out client. The unix socket CLI works regardless of strict mode, and the setting must be settable there. Whether a plain-HTTP explanation page helps is open.
- Before choosing opt-in or default, check that the Playwright Chromium and the e2e flows pass under strict mode (item 6).

## Claims and proofs

| Claim | Proof | Read at |
|---|---|---|
| Default enabled groups and their fixed order | `defaults.go:23-43` plus A1 hello | Go 1.27.4, gx `dafc30efc` |
| `tlsmlkem=0` and `tlssecpmlkem=0` effect, and explicit list overrides them | `defaults.go:16-34`, `common.go:1287-1308`, probe E1-E5 | same |
| Classical-first key share with hybrid offered gives a HRR and a hybrid group | `handshake_server_tls13.go:225-246`, probe A4, A8, B5, C3 | same |
| No hybrid offered gives `handshake_failure`; TLS 1.2 only gives `protocol_version` | `handshake_server_tls13.go:213-215`, `handshake_server.go:191-194`, probe B2, B3, B6, B7 | same |
| `ConnectionState.Version` and `CurveID` names | `common.go:253-270`, probe server "OK" lines, G1 | same |
| Server errors are untyped strings | `rg "^type .*Error"` in `crypto/tls`, probe FAIL lines | same |
| `ClientHelloInfo` holds no key shares | `common.go:444-504`, probe hello lines | same |
| `GetConfigForClient` runs once per connection, not after a HRR | `handshake_server.go:168-170`, probe `calls=1` with `hrr=true` | same |
| `http.Server` logs the failure text and ip:port, and the ip:port joins the hello | `net/http/server.go:1997-2009`, probe G2, G3 | same |
| Per-connection config flip works with no restart; open connections are unaffected | `common.go:642-658`, probe F1-F4 | same |
| gx's `http.Server` has no `ErrorLog` and `web.go:158` has no `GetConfigForClient` | `server/web/web.go:158, 178` | gx `dafc30efc` |
| `gx` CLI and `apiclient` use a unix socket | `apiclient/client.go:125` | gx `dafc30efc` |
| Resume checks run after version and group selection | `handshake_server_tls13.go:70-76` (read, not run) | Go 1.27.4 |
| Go test clients use default TLS config | `webclient.go:49`, `web_leaf_test.go:28`, `fixturetest.go:503`, `websignin.go:47` (read; B1 run on a default client; the tests themselves not run) | gx `dafc30efc` |
| Browser behaviour under strict mode | not measured here | tickets 03 and 04 |
