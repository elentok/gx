# Cookie rotation: client behavior (map ticket `gx:post-quantum-security-session-cookies/02`)

Question: what do the clients and the gx web UI do when the server swaps the login cookie for a new value in a response? Code facts are from the worktree at the time of the run. Browser facts are from a real run (Chromium 157.0.8103.15, Firefox 158.0, WebKit 27.2, Playwright 1.65 alpha, macOS). The iOS Home Screen app was not run (the Agent cannot drive iOS): its facts come from WebKit sources and are marked unverified by run.

## Summary

- The web UI sends the cookie on every same-origin request: `fetch` (default credentials), the `/v1/events` stream (a streaming `fetch`, not `EventSource`), one `EventSource` per chat attach, page loads, `<img>`-style file loads. Service worker skips `/v1/`.
- No gx response path removes `Set-Cookie` from `RequireLogin`. Cookie is set before the handler runs, so it is in the first header flush, including on the event stream.
- Run result: all three engines store a `Set-Cookie` once the response headers have arrived, even when the page aborts the request, the page closes an EventSource, or the server drops the socket mid-body. A request aborted before headers does not store it.
- Run result: requests already sent carry the old value. A request queued behind the HTTP/1.1 connection limit carries the old value in Chromium and Firefox, but the NEW value in WebKit (it reads the jar when the request leaves, not when it is created). This is the one engine difference.
- Home Screen app (sources only): own isolated state, server-set cookies not capped by ITP, but an open WebKit bug (272325) reports stale cookies sent after relaunch on iOS 17.x. Nothing found on responses that arrive while iOS suspends the app.

## Code: what sends the cookie, and how many at once

- Cookie attributes: `Secure; HttpOnly; SameSite=Lax; Path=/; MaxAge` (`server/webauth/webauth_routes.go:162-167`).
- `RequireLogin` looks the cookie up, then re-sends the SAME value at most once per `webLoginCookieRenewEvery` (1 minute) per login id, tracked in memory in `Gate.renewed` (`server/webauth/webauth_routes.go:42`, `:75`, `:190-204`). The Set-Cookie is written to the response header before `next.ServeHTTP`, so it goes out with the first header flush. After a server restart the first request re-sends it (map is empty).
- `RequireLogin` wraps everything except public routes: `servePublicFirst` sends `WebPublic` routes (login state, setup, login POST, root cert and profile download) straight to the mux, before the login check (`server/web/routes.go:145-164`, `server/webauth/webauth_routes.go:590-595`, `server/webtls/webroot.go:26-27`). Those responses never carry a renewal. The chain is `FileHeaders(RequireLogin(mux, Deny(mux, tokens)))` (`server/web/web.go:207`).
- Cookie is checked once per request, at the start (`webLoginFor`, `webauth_routes.go:179-186`; `LookupTLS` hashes the value, `server/webauth/webauth_store.go:646-669`). An already-open stream is never re-checked, so a stream opened with an old value keeps working after rotation (it only ends via `Track`/`CloseLogins` when the login is removed: `server/web/web.go:121-125`, `:274`).
- Web UI requests:
  - Every API call goes through `apiFetch` (`webui/src/apiFetch.ts:24-42`); 54 files call `apiFetch`/`apiFetchSide`. A 401 signs the page out (`apiFetch.ts:37`). Default `fetch` credentials mode is `same-origin`, so the cookie is sent.
  - Live link: `createConnection` fetches the snapshot, then opens `/v1/events?since=..&client=..` with a streaming `fetch` (`webui/src/connection.ts:43-59`, `:220-273`). It is NOT an `EventSource`. The server writes headers and flushes at once, then a heartbeat comment every 15 s (`server/rootroutes.go:138-140`, `:174-186`). The stream is torn down and reopened on error (backoff 1 s to 15 s, `connection.ts:6-10`, `:183-188`), on a 45 s silence watchdog, on `visibilitychange` to visible, on `pageshow` and on `online` (`connection.ts:284-300`). Each reconnect first does a snapshot fetch, then the new stream; the old stream is aborted (`teardown`, `connection.ts:153-161`).
  - Aborted streams: `connection.ts` aborts through `AbortController` (`:221-222`, `:155`). That is the "abort after headers" case measured below.
  - One real `EventSource`: per chat attach, `new EventSource('/v1/sessions/attach/events/?..')` (`webui/src/design/inputOwner.ts:39-52`, server `server/sessions/webattach/routes.go:27`, `:107`). The browser reconnects it itself.
  - Concurrency: at any time one snapshot or events stream, plus the page's own fetches. Pages poll or refetch on events (for example `webui/src/ticket/TicketPage.tsx:81-88` every `WAITING_REFETCH_MS`, `useUsageSummary.ts:69`, `useHealthReport.ts:38`). A page load fires several `apiFetch` calls at once. Detail pages can add more streams (`streams` counter, `connection.ts:24`). I did not count a fixed maximum: the code has no request limiter, so the browser's per-host limit (6 on HTTP/1.1) is the only cap.
  - Other cookie senders: `<img>`, `<video>`, raw file views use `rawUrl` (`webui/src/files/rawUrl.ts:4`) and `fetch(rawUrl(..))` (`webui/src/files/rawText.ts:9`, `FileHoverCardMedia.tsx:63`). `webPerf.ts:100`, `:122` use `fetch` and `navigator.sendBeacon`; `clientErrors.ts:14`, `brokenRules.ts:22` use `fetch`. All carry the cookie.
  - Hosted-file route: `GET /v1/files/raw` redirects 302 to `/v1/files/t/<token>/..` (`server/hostedfiles/hostedfiles_raw.go:43`). A request with a valid cookie goes through `RequireLogin` first, so the 302 can carry a renewal; with no cookie, `Deny` sends `/v1/files/t/` straight to the token handler with no login (`webauth_routes.go:212-217`). Hosted files are shown sandboxed (`FileCSP` is `sandbox allow-scripts` with no `allow-same-origin`, `server/web/filesheaders.go:50-56`), so their own subrequests are cross-site/opaque-origin and should not carry a `SameSite=Lax` cookie (inference from the CSP and the Lax attribute, not run).
- Service worker (`webui/src/pwa/workerCore.ts:141-155`): returns for every `/v1/*` path (`:146`), so API calls and the event stream never go through it. It handles only GET navigations, `/assets/*` and a few static files. The shell is network-first with a 1.5 s timeout and a cache fallback (`:98-117`); the network fetch continues under `event.waitUntil` even when the cached shell is returned. `/assets/*` is cache-first (`:119-126`) and never hits the server after the first load, so it carries no renewal. The push renew call from the worker uses `credentials: "same-origin"` (`:317-325`).

### Does any response path drop `Set-Cookie`?

- gx code: none found. `rg` for `Header().Del("Set-Cookie")`, response writer replacement, `Hijack`: no hit; the only `httputil` use is the Vite dev proxy (`server/web/assets.go:52`), which forwards headers. `DefaultHeaders` is documented as not wrapping the writer so the stream keeps `http.Flusher` (`server/web/filesheaders.go:22-32`).
- 304: `serveIndex` uses `http.ServeContent` with an ETag, so `/` can answer 304 (`server/web/assets.go:106-117`). It runs inside `RequireLogin`, so the Set-Cookie header is on the response before ServeContent writes 304. Go's 304 writer only drops body headers (not tested in Go by me). The browsers store a Set-Cookie on a 304 (run T4 below).
- Event stream: header is flushed first (`rootroutes.go:174-179`) so the cookie header is in it. The cookie is renewed only on a stream's connect request, never mid-stream.
- Service worker: a worker `fetch` stores the cookie in the browser jar (run T5a, T5b). A response served from the cache carries no new header, and nothing hit the server, so there is nothing to lose.
- Gap that is not a drop: assets (immutable, cache-first) and public routes never carry renewals, so a client that only loads those gets no new value. Renewals ride only on gated requests.

## Browser run (Playwright, real engines)

Setup: a Node HTTPS server (HTTP/1.1, self-signed cert, `Set-Cookie: sid=..; Secure; HttpOnly; SameSite=Lax`, like gx) and a plain-http one for the service worker. The page runs `fetch` and `EventSource` through `page.evaluate`; the cookie is read from the browser jar with `context.cookies()`. Seed value `old0`; every test reseeds. Full script in `Probe commands`.

Result table (output lines; `old0` = not stored, anything else = stored):

| Test | Chromium | Firefox | WebKit |
| --- | --- | --- | --- |
| T1a fetch aborted after headers and first chunk, body still streaming | T1a (stored) | T1a (stored) | T1a (stored) |
| T1b fetch aborted before headers (server waits 1.5 s, abort at 0.3 s) | old0 (not stored) | old0 | old0 |
| T1c server drops socket mid-body, `res.text()` throws TypeError | T1c (stored) | T1c (stored) | T1c (stored) |
| T2a EventSource closed in `onopen` | T2a (stored) | T2a (stored) | T2a (stored) |
| T2b EventSource closed before headers | old0 (not stored) | old0 | old0 |
| T2c EventSource, server drops after headers | T2c (stored) | T2c (stored) | T2c (stored) |
| T2c reconnect carried | `["old0","T2c"]` | `["old0"]` (no retry within 3.8 s) | `["old0","T2c"]` |
| T3a A sets NEWA after 300 ms; B, C sent at t0; D sent after A | `A=old0 B=old0 C=old0 D=NEWA` | same | same |
| T3b request queued behind 6 busy HTTP/1.1 connections while A sets NEWQ | `Bq=old0` | `Bq=old0` | `Bq=NEWQ` |
| T4 304 with Set-Cookie (manual `If-None-Match`, page sees 304) | T4 (stored) | T4 (stored) | T4 (stored) |
| T5a service worker `respondWith(fetch(req))` | T5a (stored) | T5a (stored) | T5a (stored) |
| T5b worker answers from cache, its `waitUntil` fetch sets cookie | T5b (stored) | T5b (stored) | T5b (stored) |

Exact output lines, for example: `webkit | T3b queued request: server rows | ["A@25469=old0","Bq@25677=NEWQ"]` and `chromium | T3b queued request: server rows | ["A@39389=old0","Bq@39593=old0"]`. T3b ran twice in WebKit (`Bq=NEWQ` both times) and twice in Chromium and Firefox (`Bq=old0` both times).

Answers:

1. Is a `Set-Cookie` on a fetch or EventSource connect response stored when the page aborts or the connection drops before the body ends? Yes, as long as the response headers arrived (T1a, T1c, T2a, T2c, all three engines). No if the abort comes before the headers (T1b, T2b). The Fetch spec agrees: Set-Cookie is processed in HTTP-network fetch "If includeCredentials is true, then the user agent should parse and store response Set-Cookie headers" (step 17 in the segment read; https://fetch.spec.whatwg.org/ section HTTP-network fetch), i.e. when the response headers come back, not after the body. RFC 6265bis 5.3/5.6: a user agent processes Set-Cookie "when a user agent receives a Set-Cookie header field in an HTTP response" and SHOULD process it, 400/500 included (https://httpwg.org/http-extensions/draft-ietf-httpbis-rfc6265bis.html); it says nothing about aborts.
2. With two requests in flight and the first response sets a new value, does the second still carry the old one? A request already sent: yes, old (T3a, all engines). A request created earlier but not yet sent (queued behind the connection limit): Chromium and Firefox keep the old value; WebKit sends the new one (T3b). The Fetch spec step "Append a request `Cookie` header for httpRequest" (HTTP-network-or-cache fetch, `includeCredentials` branch) leaves the timing to the engine. So a rotation rule must accept the old value for requests that left before the switch, and may see the new value from WebKit even on a "queued" request. HTTP/2 was not tested (the probe server is HTTP/1.1) and I did not check which HTTP versions gx's TLS listener negotiates.
3. iOS Home Screen app: see below.

Other findings: Set-Cookie on a 304 is stored in all three engines (T4); a service worker fetch stores it (T5a), also when the worker answers the page from the cache (T5b). Not tested: the browser's own conditional revalidation (Playwright's browsers did not revalidate a cached 200 on their own here, so the 304 was triggered with a manual `If-None-Match`), navigation requests, HTTP/2, Safari on Mac itself (WebKit here is Playwright's build, not Safari).

## iOS Home Screen app (sources only, not run)

- Own jar: WebKit says Home Screen apps are "created as isolated entities without shared state with the browser" (Brent Fulgham, 2022-02-01, https://bugs.webkit.org/show_bug.cgi?id=181849; status NEW). So the browser and the Home Screen app hold separate cookie jars, matching the GLOSSARY "Web login" note.
- Kept across app kills and restarts: server-set cookies are not capped. John Wilander (WebKit), 2022-03-08: "In shipping software, there's no cap on the expiry of server-set first-party cookies." Script-set cookies are capped at 7 days (https://bugs.webkit.org/show_bug.cgi?id=237350). The gx cookie is server-set `HttpOnly`, so the cap does not apply. WebKit's ITP post says Home Screen apps have their own counter of days of use and "We do not expect the first-party in such a web application to have its website data deleted" (https://webkit.org/blog/10218/full-third-party-cookie-blocking-and-more/). Cookie persistence over a phone restart is not stated in any source I read; unverified by run.
- Known fault: WebKit bug 272325, "REGRESSION (iOS 17.x): Session cookies being reset randomly in a Home Screen web app" (reported 2024-04-08, severity Critical, status NEW, last change 2024-11-21, https://bugs.webkit.org/show_bug.cgi?id=272325). Reporters see an OUTDATED cookie value sent in the request header after relaunch, while `document.cookie` shows the right one; iOS 17.2 to 17.4.1, also seen on iOS 17.5 and 18.1 by other reporters; Brady Eidson (2024-06-25) could reproduce on 17.5.x but not on an iOS 18 beta 2, with low confidence. No fix is recorded. This is the relevant risk for rotation: a stale pre-rotation value could be sent by the app, so the server may need to accept the previous value for a grace time, or the sign-in-again recovery fires.
- Response that arrives while iOS suspends the app: no primary source found. I searched WebKit Bugzilla and Apple developer forums. The related reports are WKWebView threads where a network process restart or suspension lost cookies (https://developer.apple.com/forums/thread/745912, https://developer.apple.com/forums/thread/782064 (429 on fetch, unread)). Treat as unknown; the safe design assumption is that a rotated value can be lost, the old value can come back, and the recovery is sign in again. Needs a by-hand check by the Person on a real device.

## Implications for the rotation rule (facts only, no decision)

- The server cannot know whether a client stored a new value. The only proof is a later request that carries it.
- A rule needs to accept the old value for a short grace window (requests in flight at the switch, a queued WebKit request, an EventSource or stream reconnect that was opened before). Open streams are unaffected because the check runs at connect only.
- Renewal already rides only on gated responses, at most once a minute per login; the first request after the interval, concurrent with others, can race (a second request that left earlier still carries the old value).
- WebKit-based clients may send the new value on a request created before the switch; Chromium and Firefox send the old one. Both must authenticate.

## Probe commands

Set `PROBE` to an empty directory. Node 24 and Playwright 1.65 (the `@playwright/cli` install) were used; browsers under `~/Library/Caches/ms-playwright`.

```sh
PROBE=/path/to/empty/dir
cd "$PROBE"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -keyout key.pem -out cert.pem -days 2 -subj "/CN=localhost" -addext "subjectAltName=DNS:localhost,IP:127.0.0.1"
# save server.mjs and probe.mjs (below) into $PROBE, then:
node server.mjs "$PROBE" 8443 &      # https 8443, http 8444
echo $! > server.pid
for b in chromium firefox webkit; do node probe.mjs $b 8443; done
kill $(cat server.pid)
```

`server.mjs`:

```js
import https from "node:https"
import http from "node:http"
import fs from "node:fs"
const dir = process.argv[2]
const port = Number(process.argv[3] || 8443)
let log = []
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
function sid(req) {
  const m = /(?:^|;\s*)sid=([^;]*)/.exec(req.headers.cookie || "")
  return m ? m[1] : null
}
function setCookie(res, v) {
  const secure = res.req.socket.encrypted ? "Secure; " : ""
  res.setHeader("Set-Cookie", `sid=${v}; Path=/; ${secure}HttpOnly; SameSite=Lax; Max-Age=3600`)
}
const handler = async (req, res) => {
  const u = new URL(req.url, "https://localhost")
  const q = Object.fromEntries(u.searchParams)
  const p = u.pathname
  if (p === "/__log") { res.setHeader("Content-Type", "application/json"); return res.end(JSON.stringify(log)) }
  if (p === "/__reset") { log = []; return res.end("ok") }
  log.push({ t: Date.now(), path: p, tag: q.tag || q.set || "", sid: sid(req) })
  if (p === "/page") { res.setHeader("Content-Type", "text/html"); return res.end("<!doctype html><title>probe</title>") }
  if (p === "/sw.js") {
    res.setHeader("Content-Type", "text/javascript")
    return res.end(`
self.addEventListener("install", () => self.skipWaiting())
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()))
self.addEventListener("fetch", (e) => {
  const u = new URL(e.request.url)
  if (u.pathname === "/swpass") e.respondWith(fetch(e.request))
  if (u.pathname === "/swbg") {
    e.waitUntil(fetch(e.request.url).catch(() => {}))
    e.respondWith(new Response("from-cache"))
  }
})`)
  }
  if (q.delay) await sleep(Number(q.delay))
  if (p === "/rot" || p === "/swpass" || p === "/swbg") {
    if (q.set) setCookie(res, q.set)
    res.writeHead(200, { "Content-Type": "text/plain" })
    res.flushHeaders()
    const body = Number(q.body || 0)
    if (!body) return res.end("ok")
    const stop = Date.now() + body
    while (Date.now() < stop && !res.destroyed) { res.write("chunk\n"); await sleep(100) }
    return res.end()
  }
  if (p === "/sse") {
    if (q.set) setCookie(res, q.set)
    res.writeHead(200, { "Content-Type": "text/event-stream", "Cache-Control": "no-cache" })
    res.write("data: hi\n\n")
    res.flushHeaders()
    if (q.drop) setTimeout(() => req.socket.destroy(), Number(q.drop))
    const iv = setInterval(() => res.write(": hb\n\n"), 200)
    res.on("close", () => clearInterval(iv))
    return
  }
  if (p === "/cut") {
    if (q.set) setCookie(res, q.set)
    res.writeHead(200, { "Content-Type": "text/plain", "Content-Length": "1000" })
    res.write("0123456789")
    res.flushHeaders()
    return setTimeout(() => req.socket.destroy(), 300)
  }
  if (p === "/hang") { await sleep(1500); return res.end("hung") }
  if (p === "/nm") {
    if (req.headers["if-none-match"]) {
      setCookie(res, "T4")
      res.writeHead(304, { ETag: '"v1"', "Cache-Control": "no-cache" })
      return res.end()
    }
    res.writeHead(200, { ETag: '"v1"', "Cache-Control": "no-cache", "Content-Type": "text/plain" })
    return res.end("body")
  }
  if (p === "/echo") return res.end(String(sid(req)))
  res.statusCode = 404
  res.end("nf")
}
https.createServer({ key: fs.readFileSync(`${dir}/key.pem`), cert: fs.readFileSync(`${dir}/cert.pem`) }, handler)
  .listen(port, "127.0.0.1", () => console.log("https listening", port))
http.createServer(handler).listen(port + 1, "127.0.0.1", () => console.log("http listening", port + 1))
```

`probe.mjs` (set the import path to your `playwright-core/index.mjs`):

```js
import { chromium, firefox, webkit } from "PLAYWRIGHT_CORE_INDEX_MJS"
const name = process.argv[2]
const port = process.argv[3] || "8443"
const base = `https://localhost:${port}`
const type = { chromium, firefox, webkit }[name]
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const out = (k, v) => console.log(`${name} | ${k} | ${v}`)
const browser = await type.launch()
const ctx = await browser.newContext({ ignoreHTTPSErrors: true })
const page = await ctx.newPage()
await page.goto(`${base}/page`)
const sid = async () => (await ctx.cookies(base)).find((c) => c.name === "sid")?.value ?? "(none)"
const seed = async (v = "old0") => {
  await ctx.clearCookies()
  await ctx.addCookies([{ name: "sid", value: v, url: base, secure: true, httpOnly: true, sameSite: "Lax" }])
}
const reset = () => page.evaluate(() => fetch("/__reset").then((r) => r.text()))
const logRows = async () => page.evaluate(() => fetch("/__log").then((r) => r.json()))

await seed()
await page.evaluate(async () => {
  const c = new AbortController()
  const res = await fetch("/rot?set=T1a&body=4000", { signal: c.signal })
  await res.body.getReader().read()
  c.abort()
})
await sleep(300)
out("T1a fetch aborted after headers+first chunk, Set-Cookie stored?", await sid())

await seed()
await page.evaluate(async () => {
  const c = new AbortController()
  const p = fetch("/rot?set=T1b&delay=1500", { signal: c.signal }).catch(() => {})
  await new Promise((r) => setTimeout(r, 300))
  c.abort()
  await p
})
await sleep(1800)
out("T1b fetch aborted before headers, Set-Cookie stored?", await sid())

await seed()
const cutErr = await page.evaluate(async () => {
  try { const res = await fetch("/cut?set=T1c"); await res.text(); return "no error" } catch (e) { return "body error: " + e.name }
})
await sleep(200)
out("T1c server drops socket mid-body (" + cutErr + "), Set-Cookie stored?", await sid())

await seed()
await page.evaluate(() => new Promise((resolve) => {
  const es = new EventSource("/sse?set=T2a")
  es.onopen = () => { es.close(); resolve() }
  es.onerror = () => resolve()
}))
await sleep(300)
out("T2a EventSource closed in onopen, Set-Cookie stored?", await sid())

await seed()
await page.evaluate(async () => {
  const es = new EventSource("/sse?set=T2b&delay=1500")
  await new Promise((r) => setTimeout(r, 300))
  es.close()
})
await sleep(1800)
out("T2b EventSource closed before headers, Set-Cookie stored?", await sid())

await seed()
await reset()
await page.evaluate(() => new Promise((resolve) => {
  window.__es = new EventSource("/sse?set=T2c&drop=400")
  window.__es.onerror = () => resolve()
}))
await sleep(3800)
const afterDrop = await sid()
await page.evaluate(() => window.__es.close())
const rowsC = (await logRows()).filter((r) => r.path === "/sse")
out("T2c EventSource server-dropped, Set-Cookie stored?", afterDrop)
out("T2c EventSource reconnect request carried sid", JSON.stringify(rowsC.map((r) => r.sid)))

await seed()
await reset()
await page.evaluate(async () => {
  const A = fetch("/rot?set=NEWA&delay=300&tag=A")
  const B = fetch("/echo?tag=B")
  const C = fetch("/echo?tag=C&delay=50")
  await Promise.all([A, B, C])
  await new Promise((r) => setTimeout(r, 600))
  await fetch("/echo?tag=D")
})
const rows3 = await logRows()
out("T3a sid seen by server", JSON.stringify(rows3.filter((r) => ["A", "B", "C", "D"].includes(r.tag)).map((r) => `${r.tag}=${r.sid}`)))

await seed()
await reset()
await page.evaluate(async () => {
  const hangs = Array.from({ length: 5 }, (_, i) => fetch(`/hang?tag=H${i}`))
  await new Promise((r) => setTimeout(r, 100))
  const A = fetch("/rot?set=NEWQ&delay=200&tag=A")
  const B = fetch("/echo?tag=Bq")
  await Promise.all([A, B, ...hangs])
})
const rows3b = await logRows()
out("T3b queued request: server rows", JSON.stringify(rows3b.filter((r) => ["A", "Bq"].includes(r.tag)).map((r) => `${r.tag}@${r.t % 100000}=${r.sid}`)))

await seed()
await page.evaluate(() => fetch("/nm").then((r) => r.text()))
const st304 = await page.evaluate(() => fetch("/nm", { headers: { "If-None-Match": '"v1"' } }).then((r) => r.status))
await sleep(200)
out(`T4 304 (page sees status ${st304}), Set-Cookie stored?`, await sid())

const hbase = `http://localhost:${Number(port) + 1}`
const seedH = async () => {
  await ctx.clearCookies()
  await ctx.addCookies([{ name: "sid", value: "old0", url: hbase, httpOnly: true, sameSite: "Lax" }])
}
const sidH = async () => (await ctx.cookies(hbase)).find((c) => c.name === "sid")?.value ?? "(none)"
await page.goto(`${hbase}/page`)
await seedH()
const swOk = await page.evaluate(async () => {
  try {
    await navigator.serviceWorker.register("/sw.js")
    await navigator.serviceWorker.ready
    if (!navigator.serviceWorker.controller) {
      await new Promise((r) => { navigator.serviceWorker.addEventListener("controllerchange", r); setTimeout(r, 2000) })
    }
    return "controlled=" + !!navigator.serviceWorker.controller
  } catch (e) { return "sw failed: " + e.message }
})
out("T5 service worker", swOk)
if (swOk.includes("true")) {
  await seedH()
  await page.evaluate(() => fetch("/swpass?set=T5a").then((r) => r.text()))
  await sleep(200)
  out("T5a SW respondWith(fetch(req)) passes Set-Cookie to jar?", await sidH())
  await seedH()
  const body = await page.evaluate(() => fetch("/swbg?set=T5b").then((r) => r.text()))
  await sleep(600)
  out(`T5b SW answers '${body}' from cache, waitUntil fetch sets cookie, stored?`, await sidH())
}
await browser.close()
```

The self-signed cert blocks service worker registration on HTTPS (first run: `An SSL certificate error occurred when fetching the script`), so T5 runs on the plain-http listener at `localhost`.
