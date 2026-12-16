# Ticket 03: browser TLS negotiation probe

Isolated `gxfixture empty` instances, probe patch at `server/webtls/probe.go` (commit 36e384b9c, based on gx dafc30efc). "Default" is the server as shipped (TLS 1.2 minimum, Go default groups). "Strict" is TLS 1.3 only with hybrid groups only. The group is `ConnectionState.CurveID` read on the server. Firefox was run by the Person on 2026-12-16 (the agent's own Firefox probe was denied, see the end).

## Results

| Client | Default | Strict |
|---|---|---|
| Google Chrome 158.0.8127.108 (installed, headless, temp profile) | TLS 1.3, X25519MLKEM768 | TLS 1.3, X25519MLKEM768 |
| Playwright Chromium 156.0.8078.4 | TLS 1.3, X25519MLKEM768 | TLS 1.3, X25519MLKEM768 |
| Playwright WebKit 27.2 (macOS 27.2 system TLS stack) | TLS 1.3, X25519MLKEM768 | TLS 1.3, X25519MLKEM768 |
| curl 8.7.1 (LibreSSL/3.3.6) | TLS 1.3, X25519 | Refused (exit 35, `sslv3 alert handshake failure`) |
| Go client, go1.27.4 (`go.mod` says 1.27.3) | TLS 1.3, X25519MLKEM768 | TLS 1.3, X25519MLKEM768 |
| Firefox 162.0.1 (macOS app, fresh profile, run by the Person) | TLS 1.3, X25519MLKEM768 | TLS 1.3, X25519MLKEM768 |
| Safari / `safaridriver` | not tried | not tried |

Go client, forced cases:

- Capped at TLS 1.2 against the default server: TLS 1.2, X25519. The default server accepts TLS 1.2.
- Groups `{X25519, P-256}` against the default server: TLS 1.3, X25519.
- Capped at TLS 1.2 against the strict server: `protocol version not supported`. Server log: `tls: client offered only unsupported versions: [303]`.
- No hybrid groups against the strict server: `handshake failure`. Server log: `tls: no key exchanges supported by both client and server`.

What each client offers (logged ClientHello):

- Chrome and Chromium: `X25519MLKEM768, X25519, P-256, P-384`.
- WebKit: the same plus P-521.
- curl: `X25519, P-256, P-384, P-521`.
- No browser offers `SecP256r1MLKEM768` or `SecP384r1MLKEM1024`. A strict list holding only those two would lock out every browser tested.

## What a refused client shows

"Client without hybrid" was simulated by making the server accept only `SecP256r1MLKEM768`, which no browser offers.

- Chrome and Chromium: `net::ERR_SSL_VERSION_OR_CIPHER_MISMATCH`. The error names "version or cipher", not key exchange.
- WebKit: "A TLS error caused the secure connection to fail."
- Server log: `http: TLS handshake error from <ip:port>: tls: no key exchanges supported by both client and server`.
- The refused client's ClientHello is visible through `GetConfigForClient`, so gx can name the offered versions and groups. There is no User-Agent, because the failure happens before HTTP.

## Hybrid turned off

- Chrome and Chromium: no switch found. The policy `PostQuantumKeyAgreementEnabled` is `deprecated: true`, `supported_on: chrome.*:116-146` (chromium `main`, `components/policy/resources/templates/policy_definitions/Miscellaneous/PostQuantumKeyAgreementEnabled.yaml`, fetched 2026-12-06). `net/base/features.cc` on `main` has no matching feature. On Chrome 158, `--disable-features=PostQuantumKyber,PostQuantumKeyAgreement,PostQuantumMlkem` did not change the ClientHello (guessed names, so not proof). No managed policy file was tried: it changes settings on the Person's Mac.
- Firefox 162.0.1 with `security.tls.enable_kyber` set to false: in `about:config` the pref exists. `security.tls.enable_mlkem` does not exist; only `security.tls.enable_mlkem1024` does (false). The ClientHello then offers `X25519, P-256, P-384, P-521` and no hybrid group. In strict mode the server log has `http: TLS handshake error from <ip:port>: tls: no key exchanges supported by both client and server`, once per connection, and the `tlsprobe hello` line shows the offered versions and groups. The browser page reads "Be careful. Something doesn't look right." / "It looks like this site is using old software with known security issues." with `Error Code: SSL_ERROR_NO_CYPHER_OVERLAP`. The text blames old software, not the server's strict setting. Default mode with the pref off was not run.
- Firefox default ClientHello (pref on): `X25519MLKEM768, X25519, P-256, P-384, P-521`, versions TLS 1.3 and 1.2. It offers no `SecP256r1MLKEM768`, no `SecP384r1MLKEM1024` and no pure ML-KEM group, so a strict list of only those groups would lock Firefox out too.
- With hybrid on, Firefox shows `SEC_ERROR_BAD_SIGNATURE` ("Peer's certificate has an invalid signature") for the fixture's untrusted root, in default and strict mode alike. The `negotiated` line is logged before that, so the key exchange had worked. The cause of that message (untrusted fixture root, or something about the certificate) was not investigated.
- Substitute: the Go and curl rows are clients without hybrid. They show the server log and client error, not browser UI.

## Safari

`safaridriver` is present (Safari 27.2). It needs `safaridriver --enable`, a setting change on the Person's Mac, so it was not tried. It stays with the checklist ticket 04. Playwright WebKit uses the macOS system TLS stack, so its result applies to macOS 27.2. It is not proof for Safari on iOS or the iOS Home Screen app.

## Probe steps (for the checklist ticket)

1. Check out the branch in a throwaway worktree. Read the patch with `git show research/pq-strict-https-03-browser-probe:server/webtls/probe.go`.
2. Run `gx brief web-build` once, because the fixture embeds `webui/dist`.
3. Start `go run ./testutil/gxfixture --env empty > fx.env` as a background call. The first build takes about 5 minutes. Wait until `fx.env` is not empty, then read `GXF_WEB_URL`, `GXF_STATE_DIR` and `GXF_PID`. The fixture does not pass `GX_PROBE_*` environment variables to the server, so a file switch is used.
4. Default mode needs nothing else.
5. Strict mode: create the file `$GXF_STATE_DIR/probe-strict`. It is checked on every connection, so no restart is needed. Remove it to go back to default. If it contains `p256only`, strict mode accepts only `SecP256r1MLKEM768`, which simulates a client without hybrid.
6. Read the log: `jq -r 'select(.msg|test("tlsprobe|handshake")) | [.time[11:19], .msg, .mode, .version, .group, .client_versions, .client_groups] | @tsv' "$GXF_STATE_DIR/server.log"`. `tlsprobe hello` is the ClientHello (GREASE values show as `0x?a?a`). `tlsprobe negotiated` is the result. `http: TLS handshake error` is a failure. `remote error: tls: unknown certificate` means the client does not trust the fixture root, not a version problem; read the `negotiated` line, which is logged before the client accepts or rejects the certificate.
7. Helper clients: `WEBUI_DIR=<repo>/webui node docs/research/pq-strict-https-03/browser-probe.mjs <url> <chromium|chrome|firefox|webkit> [json]` and `go run ./docs/research/pq-strict-https-03/goclient <host:port> [tls12|nohybrid]`.
8. Stop the fixture with `go run ./testutil/gxfixture stop "$GXF_PID"`.

## Caveats

- `VerifyConnection` runs before the client's Finished message is checked. A `negotiated` line means the key exchange worked, not that the page loaded.
- One page load makes several parallel connections, so the log has many lines per client.
- Chromium and Chrome send `unknown certificate` alerts first, because the fixture root is not trusted. Playwright then retries with certificate errors ignored.
- The logs of the first two fixture instances were deleted with the instances. The results were read live. The final instance's log showed the `p256only` refusals.

## Denied probe: Firefox

Playwright Firefox 157.0 (builds 1555 and 1569) will not start here: even `firefox -CreateProfile` fails with `Could not find profile folder.`. Redirecting `HOME` and turning the sandbox off did not help. Release Firefox was downloaded from `download.mozilla.org` into scratch. Running its `--version` was denied by the classifier. The probe was not retried or reworded, and no other source was used.

Resolved: the Person ran Firefox 162.0.1 by hand against a probe instance (not headless and without `--screenshot`, because headless did nothing) and pasted screenshots. The agent read the server log from `$GXF_STATE_DIR/server.log`. Runs: a fresh profile in default mode, the same profile in strict mode, and a profile with `user.js` `security.tls.enable_kyber=false` in strict mode. The original request was:

```
mkdir -p /tmp/ff-pq-probe-profile
echo 'user_pref("security.tls.enable_kyber", false);' > /tmp/ff-pq-probe-profile/user.js
/Applications/Firefox.app/Contents/MacOS/firefox --headless --no-remote --profile /tmp/ff-pq-probe-profile --screenshot /tmp/ff-pq.png https://127.0.0.1:<port>/
```

The `user.js` line is for the hybrid-off case only. Run it once in default mode, once in strict mode and once with the pref off. Paste back: `firefox --version`, the server-log lines from step 6, what the screenshot shows, and which pref exists (`security.tls.enable_kyber` or `security.tls.enable_mlkem`).
