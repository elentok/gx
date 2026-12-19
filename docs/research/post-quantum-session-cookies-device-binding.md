# Device binding methods for the gx login cookie (December 2026)

Ticket: `gx:post-quantum-security-session-cookies/01`. Question: which method, if any, binds the
login cookie to the device on Chrome, Firefox, Safari on Mac and the iOS Home Screen app?

## Answer

- No method works on all four clients today.
- DBSC is Chrome only (Windows, and macOS behind a gradual rollout). Firefox is negative. WebKit has
  given no signal.
- A WebCrypto key in IndexedDB that signs each request is the only candidate that runs on all four
  clients (ECDSA P-256 everywhere, Ed25519 on current versions). But it is not a cookie binding:
  page loads, `<img>` loads and `EventSource` cannot carry the proof, so gx would need a new
  per-request signing layer and workarounds. That is a large change.
- Every method uses a classical key (ECDSA or Ed25519). Shor's algorithm breaks it. ML-DSA exists in
  WebCrypto only in one engine (Chrome), so it cannot be required.
- Recommendation for the map: ship rotation alone, move binding to a later Milestone.

## DBSC (Device Bound Session Credentials)

### Support

| Client | Support | Source |
|---|---|---|
| Chrome, Windows | Shipped; "entering public availability for Windows users on Chrome 146" (Google). Scott Helme says Chrome 145. Sources disagree on the version. | https://blog.google/security/protecting-cookies-with-device-bound-session-credentials/ , https://scotthelme.co.uk/device-bound-session-credentials-lands-in-chrome-on-macos/ |
| Chrome, macOS | Chrome 147 per Helme (11 Aug 2026), key held in the Secure Enclave. Off by default on non-Windows, switched on by a gradual Finch rollout. About 30% of Macs sit in a control group where registration silently fails. TechRepublic says 148. No official Chrome release note found. | https://scotthelme.co.uk/device-bound-session-credentials-lands-in-chrome-on-macos/ , https://techrepublic.com/article/news-google-chrome-dbsc-session-cookie-theft |
| Firefox | Not implemented. Mozilla standards-position issue #912 is closed with label "position: negative" (closed 2026-08-05). Reasons given: a window in which a stolen cookie works, and a bespoke reauthentication flow. | https://github.com/mozilla/standards-positions/issues/912 |
| Safari on Mac | Not implemented. WebKit standards-positions issue #281 is open with no position label and 4 comments; Chromium's intent-to-ship thread lists WebKit as "No signal". Concerns raised: backup/restore of device keys. | https://github.com/WebKit/standards-positions/issues/281 , https://groups.google.com/a/chromium.org/g/blink-dev/c/Y-_oBoAsWy0 |
| iOS Home Screen app | Not implemented (WebKit, same as above). Unverified whether any iOS build has it behind a flag; nothing found. | same |

- The spec is a W3C Working Draft (First Public Working Draft 21 Aug 2025): https://www.w3.org/TR/dbsc/
- Browsers without support ignore the registration header and keep an ordinary cookie session
  (Helme, link above). So DBSC is a safe, Chrome-only layer on top.
- Chrome's initial implementation requires secure key storage and falls back to plain cookies when
  there is none: https://developer.chrome.com/docs/web-platform/device-bound-session-credentials
- Edge: Microsoft folded its BPOP work into DBSC (Mozilla issue thread above). Edge is outside the
  four clients.

### How it works

- The server sends `Secure-Session-Registration: (ES256 RS256)`; the browser makes a key pair and
  POSTs the public key as a JWK in a signed JWT to a start endpoint.
- The login cookie becomes short-lived. When it expires, Chrome pauses the request, POSTs the refresh
  endpoint, gets a 403 with `Secure-Session-Challenge`, signs it, and the server returns a fresh
  short-lived cookie. Source: Chrome doc above.
- Algorithms the spec defines: ES256, ES384, RS256, "none". No post-quantum algorithm.
  Source: https://w3c.github.io/webappsec-dbsc/ (section 9.1).
- Ordinary page loads, `EventSource` and images work unchanged, because the proof is on the refresh
  call, not on each request. This is the main strength.

### Quantum attacker

- Key type is ECDSA P-256 or RSA. Shor's algorithm recovers the private key from the public key.
- The public key travels once, in the registration POST. If that POST was recorded and decrypted, the
  attacker can forge refresh proofs. If the key was registered over hybrid ML-KEM TLS (gx since
  Milestone 1, per the map Notes), the public key is not in any decryptable recording, so the forging
  path is closed for keys made after Milestone 1.
- Before the cookie expires, a stolen cookie still works (spec leaves the window to the server).
  Mozilla's objection is the same window.

### gx change size (my estimate, unverified by a prototype)

- Server only: registration and refresh endpoints, JWT verify (ES256), a stored public key and
  challenge state on the web login record, short cookie lifetime. Files: `server/webauth/webauth_routes.go`,
  `server/webauth/webauth_store.go`, one new file for DBSC, plus tests. About 3 to 4 files.
- `webui/src/`: none.
- It protects Chrome only, and only when the rollout flag is on. Three of four clients get no
  binding, so it fails the Destination test ("works on Chrome, Firefox, Safari and the Home Screen
  app").

## WebCrypto key in IndexedDB that signs each request

### Support

| Item | Chrome | Firefox | Safari Mac | iOS Safari / Home Screen |
|---|---|---|---|---|
| ECDSA P-256 `generateKey` | 37 | 34 | 7 | 7 |
| Ed25519 (`generateKey`, `sign`) | 137 | 129 | 17 | 17 |
| ML-DSA in `crypto.subtle` | shipped in "a single browser engine" (Chrome guide); Chromium has ML-DSA-44/65/87 | not found | not found | not found |

Sources: MDN compat data https://github.com/mdn/browser-compat-data/blob/main/api/SubtleCrypto.json ;
Chrome guide https://developer.chrome.com/docs/modern-web-guidance/guides/security/digital-signatures ;
ML-DSA spec text (WICG draft, not a standard) https://wicg.github.io/webcrypto-modern-algos/ ;
Chromium source https://chromium.googlesource.com/chromium/src.git/+/main/components/webcrypto/algorithms/ml_dsa.h .

- ML-DSA status in Firefox and Safari: unverified. MDN data shows Safari has no entry for the
  modern-algorithms methods and Firefox only "preview" for encapsulate/decapsulate. I found no
  Firefox or Safari ML-DSA signal either way.
- Non-extractable key stored in IndexedDB: the Web Crypto spec makes `CryptoKey` serializable; the MDN
  CryptoKey page I read does not say so (it only documents `extractable`). Marked unverified for
  Safari; needs a by-hand test.
- iOS Home Screen app storage: it does not share storage with Safari, and WebKit says IndexedDB data
  in Home Screen apps should not be deleted by the 7-day cap, and treats deletion as a serious bug
  (https://webkit.org/blog/10218/full-third-party-cookie-blocking-and-more/ ). The earlier gx note
  `docs/research/webui-security-ios-cookie-loss.md` covers the same. So the key survives by design,
  but only on the web login that created it (browser and Home Screen app each need their own key,
  which matches the GLOSSARY: separate web logins). The sign-in recovery path covers a lost key.
  Whether a non-extractable key survives iOS storage eviction under low disk: unverified.

### How the proof rides on each request

- `fetch`: gx has one wrapper, `webui/src/apiFetch.ts` (the only `fetch(` in app code outside the
  service worker, `clientErrors.ts`, `brokenRules.ts`, `webPerf.ts`, `FileHoverCardMedia.tsx`). A
  signed header is feasible there.
- `EventSource`: no custom headers. One site, `webui/src/design/inputOwner.ts:42` (no `EventSource`
  or `WebSocket` found in `webui/src/connection.ts` by `rg`; how it carries live events is not
  checked). Options: a short-lived signed URL parameter, or replace with `fetch` stream reading (a
  rewrite).
- Page loads and `<img src>`: cannot carry the proof (about 7 `<img>` sites in `webui/src`). gx's
  HTML shell and assets are served without login already (`Gate.Deny`), so only API and image
  routes need it. Images would need blob loads through the signed `fetch`.
- Service worker (`webui/src/pwa/workerCore.ts`, 5 `fetch(` calls; `serviceWorkerPlugin.ts`, 3):
  can open IndexedDB, so it can sign, but each call site needs the signer. Push-related requests
  go through here.
- Replay inside the window: the signature must cover method, path, time and a server nonce, or a
  recorder can replay it. That needs server challenge state.

### Quantum attacker

- ECDSA P-256 and Ed25519 are both broken by Shor's algorithm from the public key.
- The public key goes to the server once, at registration. Same argument as DBSC: if registration was
  over hybrid ML-KEM TLS, a recording does not hold it. A recording from before Milestone 1 cannot
  contain a key made after it.
- With ML-DSA the proof would be quantum-safe, but only Chrome has it, so a "works on all four"
  design cannot rely on it. It could be an optional upgrade: unverified feasibility.

### gx change size (my estimate)

- Server: key column on the web login record and a registration route (`webauth_store.go`,
  `webauth_routes.go`), a verify step with nonce and replay window in `RequireLogin`, an exemption
  or signed-URL path for `EventSource` and images, new tests. About 4 to 6 files.
- Web: a key module (generate, store, sign), changes to `apiFetch.ts`, `connection.ts`,
  `inputOwner.ts`, the service worker (`workerCore.ts`), and the `<img>` call sites or a blob
  loader. About 8 to 12 files.
- This is a new authentication layer, larger than rotation. It is unlikely to fit one reviewable PR
  next to rotation.

## Other methods

- **Token Binding (RFC 8471):** Chrome removed it in Chrome 71 (Intent to Remove), Edge removed it
  from Edge 130, Firefox never shipped it. Dead.
  https://groups.google.com/a/chromium.org/g/blink-dev/c/OkdLUyYmY1E ,
  https://www.rfc-editor.org/rfc/rfc8471
- **TLS client certificates (mTLS):** The proof is a TLS handshake signature with a certificate key,
  so classical signatures again unless the TLS stack uses PQ signatures. Client support on iOS Home
  Screen apps: unverified. Search found only old forum reports (iOS 9 double prompt from the Home
  Screen icon, WebSocket bugs) and no current source. Needs a certificate install on every phone,
  which is a heavy setup. Not a candidate without a by-hand test.
  https://discussions.apple.com/thread/7219891
- **DPoP (RFC 9449):** This is the WebCrypto signed-request method for OAuth tokens. Same
  constraints, same algorithms, header-based, so no cookie/`EventSource` fit.
  (Named by a secondary source; I did not read the RFC.)
- **Source-IP binding:** not a device binding, and the map Notes say the server has no IP check.
  Phones change networks. Not researched further.
- **WebAuthn / passkeys per session:** not researched. Unverified. It binds sign-in, not each
  cookie, and its signatures are classical today.

## Not found

- No official Chrome release note for DBSC on macOS (version taken from Helme and TechRepublic).
- Current WebKit position beyond issue #281 labels and 4 comments (I read the labels and comment
  headers via `gh api`, and saw no WebKit-team verdict in them).
- No source for ML-DSA in Firefox or Safari WebCrypto.
- No test of a non-extractable key surviving in Safari or the Home Screen app. I did not run one.

## Probe commands

```sh
gh api repos/WebKit/standards-positions/issues/281 --jq '{state,title,labels:[.labels[].name],comments}'
gh api repos/WebKit/standards-positions/issues/281/comments --jq '.[] | .user.login + " " + .created_at + ": " + (.body[0:700])'
gh api repos/mozilla/standards-positions/issues/912 --jq '{state,title,labels:[.labels[].name],comments}'
gh api repos/mozilla/standards-positions/issues/912 --jq '.closed_at, .updated_at'
```

Other facts came from reading the cited web pages. Code counts:

```sh
rg -c "\bfetch\(" webui/src --glob '!*.test.*' --glob '!*.spec.*'
rg -n "new EventSource|new WebSocket|<img|\.src ?=" webui/src --glob '!*.test.*' --glob '!*.spec.*'
```
