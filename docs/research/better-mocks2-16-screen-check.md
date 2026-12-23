# gx checks every saved screen itself

Research for `gx:better-mocks2/16`, 2026-12-23. Harness and fixtures ran on two checkouts:

- **build**: `aabcc7574` (`model-select-impl`, which holds `main` `eb867451f` plus the model picker).
- **prototype**: `44ea0319d` (`prototype/model-select-picker`).

Headless Chromium through `@playwright/test` 1.64.1, `playwright-cli` 0.1.23, Mac, warm Go cache.
The person's own `gx server` used about 94% of one CPU during the runs, so times include that load.
Each statement is **confirmed** (probe output, file) unless it says **inferred**.

## Short answers

- **gx can do it with no Agent.** A script opened, clicked, settled and measured 19 screens. With
  a fresh fixture per screen and endless animations held, 57 of 57 runs replayed.
- **Time.** About 1.4 s per screen in the browser (median), 6 s at worst. A fixture costs 4.4 to
  8 s to start and under 0.2 s to stop. A 13-state mock is about 2 minutes with a fresh fixture per
  state (inferred from these numbers).
- **Repeatability.** Good only with a fresh fixture per state. Clicks write data (the model switch,
  the harness tab), and ages and banners follow the clock.
- **y=8 against y=430** is explained: the side depends on whether the model list is there when the
  picker opens.
- **Settle rule.** Hold endless animations, then wait for: no open request except the event
  stream, fonts loaded, no finite animation, and the painted page unchanged for 300 ms. gx's rule
  today was wrong in 6 to 10 of 16 to 20 runs when the API was slow.
- **Clicks.** The saved list replayed 26 of 26 on its prototype. On the build, 8 of 13 states
  failed and 3 more "passed" on the wrong page.
- **Touch.** A new context costs about 165 ms more than reusing a page. It loses `sessionStorage`,
  `page.route` and `context.route` mocks, and IndexedDB unless asked.

## How it was measured

`check.mjs` (below) does per state: new context (touch when width is 744 or less), cookie, open,
settle, clicks, then samples the page every 50 ms for 3 s (6 s with a slow API). Each sample hashes
every painted element (tag, rounded box, colours, opacity, own text), and separately the elements
inside `[data-mock-part]`. A settle rule is "right" when the sample it would pick has the same part
hash as the last sample. That cannot catch a change after the window.

Real saved state lists were used:

- The 13 model picker states, saved during `gx:model-select/08` (found in an old scratchpad).
- 3 states with clicks from the `gx:better-mocks2/15` probe.

For the build, the failed selectors were corrected, and 744px, Codex, Stats and live pages
(a running ticket, a working chat, the health popover) were added: 19 states.

## Time per screen

Fresh fixture per state, 3 runs each, milliseconds, medians per state:

| Step | Range over the 19 states |
| --- | --- |
| new context | 63 to 95 |
| open the page | 75 to 171 |
| settle before the first click | 340 to 1800 |
| clicks, with a settle between them | 0 to 3600 |
| settle after the last click (not in the columns above) | median 514, max 1500 |
| screenshot | 39 to 165 |
| read the parts | under 10 |

Sum without the last settle: median 935 ms, min 612, max 5876 (57 runs). So about 1.4 s per screen.

gx's own commands cost more, because each step is one `playwright-cli` process:

| Command | Time |
| --- | --- |
| one trivial `playwright-cli run-code` | 0.81 s median of 10 |
| `gx mock look`, one state | 1.22 to 1.35 s |
| `gx mock save`, one state (capture plus the render check of all its parts) | 12 to 17 s |
| `gx mock save`, 5 states | 68 to 72 s |

Today `gx mock save` makes `4 + clicks` calls per state (`mockcapture/save.go`), so 4 to 6 s are
process cost alone (inferred). One script per state removes it.

## Fixture start and stop

3 runs each, to the first JSON line, and from SIGTERM to exit, in the build checkout:

| Scenario | `go run ./testutil/gxfixture` start | stop |
| --- | --- | --- |
| mixed | 4.5 s | 0.02 to 0.03 s |
| model-picker | 4.7 to 4.9 s | 0.07 s |
| chat-draft | 5.5 to 5.7 s | 0.02 s |
| codex-v1 | 7.1 to 7.3 s | 0.1 s |
| fork-source | 7.2 to 7.4 s (first run 11.7 s) | 0.1 s |
| model-switch | 7.2 to 7.3 s | 0.1 s |
| design-model-tiers | 7.6 to 8.2 s | 0.1 s |

- A prebuilt `gxfixture` binary changes little (fork-source 7.1 to 7.5 s).
- With a prebuilt `gx` too (`--gx`): fork-source 4.0 to 4.6 s, mixed 1.4 s. So about 3 s is the
  `gx` build step of each start.
- The web build took 6 to 9 s. A cold Go cache was not measured.

## Repeat runs and what differs

**One shared fixture per scenario, 5 runs** (the cheap way) was not repeatable:

- `draft-codex-desktop` clicks the Codex tab, which saves the draft
  (`POST /v1/agents/drafts/save`). Later, `draft-desktop` showed `GPT-6.1-Sol` instead of `Opus`.
- `session-confirm-*` clicks Switch, which switches the model (`POST /v1/sessions/switch`). The row
  is then named "Sonnet 5.5 current", so `role=radio[name="Sonnet 5.5"]` failed in 4, 4 and 5 of 5
  runs of the three states that use it.
- Sidebar ages grew (`10m` to `19m`) and moved boxes by 1px.
- A working chat grew, and after 15 minutes showed "No progress for 15 min".
- Spinners moved boxes by 1px and changed opacity between samples.

**Fresh fixture per state, animations held, 3 runs**: 57 of 57 replayed. The only difference left
in the measured parts was the header text `Chat · demo · /private/tmp/gxf<random>/repo`. The box
is the same, the text is not. `gx mock look` compares text, so this is a difference on every check
unless the path is marked `data-mock-sample` (and the check learns that mark, `gx:better-mocks2/06`).

## y=8 against y=430

`yexp.mjs` opened the New session picker at 1280x800, with the model list fast or delayed 1.5 s.

| List when the picker opens | Height cap | Result |
| --- | --- | --- |
| there (374px tall) | removed | above the button, y=8 (7 of 7) |
| not there (216px tall) | removed | below, y=430, then grows to 362 and stays below (3 of 3) |
| either | the app's 362px | below, y=430 (10 of 10) |

- The picker picks its side from the height it has when it opens, and keeps the side.
- The build has a 362px cap on this picker (`webui/src/design/DraftModelPicker.tsx:118-121` at
  `aabcc7574`), so it now always opens below. The prototype has no cap and showed `y=8 h=374`.
- The old readings were 298x372 at y=8 and 298x360 at y=430. They fit these two cases (inferred).
- The list counted as "there" in 2 of the 5 delayed runs without a cap, because the request starts
  before the click.
- While the list was late, the picker stayed unchanged at 227px for 1.3 s. A rule that only looks
  for a quiet page measures that. A rule that also waits for open requests does not.

## The "page stopped changing" rule

Runs where the rule picked a page whose parts matched the end of the window (right / wrong / never):

| Rule | Shared fixtures (82) | Fresh, held (57) | Slow API (20) | Slow, fresh, held (16) |
| --- | --- | --- | --- | --- |
| gx today: element count and page height, 500 ms | 58/24/0 | 57/0/0 | 10/10/0 | 10/6/0 |
| painted page quiet 300 ms | 57/0/25 | 57/0/0 | 10/8/2 | 10/6/0 |
| painted page quiet 300 ms, plus open requests, fonts, finite animations | 57/0/25 | 57/0/0 | 18/0/2 | 16/0/0 |
| the same on the mock parts only, 300 ms | 57/0/25 | 57/0/0 | 18/0/2 | 16/0/0 |

- All "never" and the 24 "wrong" in the shared runs are live pages with endless animations (the
  hash never stops changing). They are not proof of a bad measure by gx's rule there.
- "Slow API" delays every API read by 1.5 s. The "Slow API" column did not hold animations.
- Median wait after the last click with the full rule: 514 ms (fresh), 1.1 s (slow, fresh), max 3.4 s.
- The app reads `/v1/events` with `fetch`, so it is a request that never ends. A naive "no open
  request" wait, or `networkidle`, never passes. In the first run every session page hit the 10 s
  cap for this reason. Skip responses with `content-type: text/event-stream`.

**The rule** (used before each click and before measuring):

1. Hold endless animations: pause each with an infinite end time at time 0, and for SVG call
   `pauseAnimations()` and `setCurrentTime(0)`. Do it on the mock page too (inferred: a saved mock
   keeps its CSS animations).
2. Wait until no request but an event stream is open, fonts are loaded, no finite animation runs,
   and the painted elements have not changed for 300 ms.
3. At 20 s fail the state as "did not settle" and name the open request. Do not measure anyway.

## Clicks that did not replay

The 13 saved states, unchanged except host, port and ids:

| Cause | States | Where |
| --- | --- | --- |
| Button renamed: "Chat settings" is now "Open model picker: <model>" | 5 (3 draft, 2 new session) | build |
| Role changed: rows are `radio`, the list said `option` | 3 (staged, 2 confirm) | build |
| Page reached by a prototype-only URL flag (`&dialog=codex`), no clicks to fail | 3 Codex dialogs, all "passed" with no dialog on screen | build |
| Passed | 2 | build |
| All 13 passed, 26 of 26 runs | | prototype |

More causes seen while correcting the list:

- A click that wrote data changes what a later state sees (above).
- A selector with data in it ("Open model picker: Fable") breaks when the model differs.
- `[data-model-button]` matched 2 elements on a Codex chat with a question (strict mode error).
- Ports and session ids change on every start. A saved URL is useless, a page name
  (`session_1`, `chat_draft_1`) worked in every run.

## Running it from gx with no Agent

Yes. The harness did the whole job without one. What exists and what is missing:

- Exists: gx drives `playwright-cli` from Go (`mockcapture/runner.go`), the fixture prints a JSON
  line with the cookie and page names, and `look.js` is already one in-page script.
- Missing: the mock stores no scenario, page name or clicks (`mockcapture/save.go`, `saveState`),
  no command replays one state, and nothing in `server/` or `ralphloop/` runs a browser.
- The machine needs: Go, Node and pnpm, `webui/node_modules`, a web build of the epic's branch,
  `playwright-cli` with its Chromium, and free loopback ports.
- `playwright-cli` sits here in the fnm Node folder. Whether the gx server's `PATH` finds it was
  not checked.
- The check works only in the gx repo (`testutil/gxfixture`).

## Touch contexts

| | Result |
| --- | --- |
| Create a context | 63 to 95 ms (median), touch or not |
| Open to the "Epics" heading, new context | 243 to 267 ms (10 runs) |
| Same, reused page | 82 to 122 ms (10 runs) |
| Cookies, `localStorage` | kept by `storageState` |
| `sessionStorage` | **lost** |
| `page.route` and `context.route` mocks | **lost** |
| IndexedDB | lost, kept with `storageState({ indexedDB: true })` |

- The app uses `sessionStorage` to repaint a page's last data (`webui/src/pageCache.ts`), the last
  row (`shell/useNextPrev.ts`) and the setup page (`auth/SetupPage.tsx`). A fresh context starts
  without that cache, which is good for a check.
- gx signs in with one cookie, so it needs no `storageState` at all (inferred).

## Recommendation

1. Save with each state: scenario, page name, size and clicks.
2. Per state: a fresh fixture, a new context (desktop too, one code path), one script that opens,
   clicks, settles with the rule above and measures.
3. Fail the state, by name, when a click fails, the page does not settle, or a part the state names
   is missing. The last one catches a state with no clicks on the wrong page.
4. Use the same script and rule for `gx mock save`, so both sides are read the same way.
5. Make the fixture's repo path either stable or `data-mock-sample`.

A shared fixture for states that write nothing would save about 5 s per state. It keeps clock-based
text and hidden order between states, so it is not recommended: 2 minutes at the end of an epic is
cheap.

## Not tried

- The script as one `playwright-cli run-code` call (the harness used the Playwright library).
- A cold Go build cache, states in parallel, and the gx server's own environment.
- Reaching the Codex dialogs by clicks in the build.
- Comparing with the stored mock inside the harness (`gx mock look` was timed on its own, and its
  difference counts in that timing run were not checked).
- Delays other than 1.5 s, a loaded machine on purpose, other browsers, a real device.
- A change that arrives by the event stream long after the page is quiet.

## Claims

Read at `eb867451f` unless another commit is named.

| Claim | Proof |
| --- | --- |
| gx's settle watches element count and scroll height for 500 ms, gives up after 20 s | `mockcapture/save.go` (`settleScript`) |
| Save settles after the open and after all clicks, not between clicks | `mockcapture/save.go` (`captureState`) |
| A state list holds name, width, height, url, clicks, no scenario | `mockcapture/save.go` (`saveState`) |
| `look` waits for fonts and finite animations only, and ignores endless ones | `mockcapture/look.js` (`settle`) |
| Nothing in `server/` or `ralphloop/` calls `mockcapture` or `playwright-cli` | `rg` over both folders |
| Fixture start and stop times | `fxtime.py`, at `aabcc7574` |
| Replay, repeat and rule counts | `check.mjs` with `report.py`, at `aabcc7574` and `44ea0319d` |
| Picker side follows its height at open | `yexp.mjs`, at `aabcc7574` |
| New context keeps and loses | `loss.mjs`, at `aabcc7574` |
| gx command times | `gxway.py`, `clitime.py`, installed gx |

## Probe commands

`S` is an empty scratch folder. `B` and `P` are detached worktrees of `model-select-impl`
(`aabcc7574`) and `prototype/model-select-picker` (`44ea0319d`). `PW` is
`$B/webui/node_modules/@playwright/test/index.mjs`. Scripts live in `$S/bm16`. Where a script
holds `<S>`, `<B>`, `<P>` or `<PW>`, put the full path.

```sh
pnpm --dir $B/webui install --frozen-lockfile
pnpm --dir $P/webui install --frozen-lockfile
(cd $B && gx brief web-build)
(cd $P && gx brief web-build)
(cd $B && go build -o $S/bm16/gxfixture-bin ./testutil/gxfixture)
(cd $B && go build -tags gxfixture -o $S/bm16/gx-bin .)
(cd $P && go build -o $S/bm16/gxfixture-proto ./testutil/gxfixture)

# fixture times
python3 -I $S/bm16/fxtime.py $B 3 go run ./testutil/gxfixture -- fork-source model-switch model-picker chat-draft mixed codex-v1 design-model-tiers
python3 -I $S/bm16/fxtime.py $B 3 $S/bm16/gxfixture-bin -- fork-source model-switch mixed
python3 -I $S/bm16/fxtime.py $B 3 $S/bm16/gxfixture-bin --gx $S/bm16/gx-bin -- fork-source mixed

# shared fixtures, each a background call from $B, stdout to the named file
$S/bm16/gxfixture-bin fork-source > $S/bm16/fx-fork.json
$S/bm16/gxfixture-bin chat-draft > $S/bm16/fx-draft.json
$S/bm16/gxfixture-bin --hold mixed > $S/bm16/fx-mixed.json
$S/bm16/gxfixture-bin health > $S/bm16/fx-health.json
$S/bm16/gxfixture-bin agents > $S/bm16/fx-agents.json
$S/bm16/gxfixture-bin codex-v1 > $S/bm16/fx-codex.json

# runs
node $S/bm16/check.mjs $S/bm16/verbatim.json $S/bm16/out-verbatim.json
node $S/bm16/check.mjs $S/bm16/build.json $S/bm16/out-build.json
python3 -I $S/bm16/fresh.py && node $S/bm16/check.mjs $S/bm16/fresh.json $S/bm16/out-fresh.json
python3 -I $S/bm16/configs.py      # writes slow, slowfresh, proto and b15
node $S/bm16/check.mjs $S/bm16/slow.json $S/bm16/out-slow.json
node $S/bm16/check.mjs $S/bm16/slowfresh.json $S/bm16/out-slowfresh.json
node $S/bm16/check.mjs $S/bm16/proto.json $S/bm16/out-proto.json
node $S/bm16/check.mjs $S/bm16/b15.json $S/bm16/out-b15.json
python3 -I $S/bm16/report.py $S/bm16/out-<name>.json --diff

node $S/bm16/yexp.mjs $PW $S/bm16/fx-fork.json "role=button[name=/^Open model picker/]" ""
node $S/bm16/loss.mjs $PW $S/bm16/fx-draft.json

# gx's own commands: a new fork-source fixture, then its port and session_1 id into states-gx.json
(cd $B && $S/bm16/gxfixture-bin open <pid>)
(cd $B && python3 -I $S/bm16/gxway.py <browser_session>)
(cd $B && python3 -I $S/bm16/clitime.py <browser_session>)

# cleanup
(cd $B && $S/bm16/gxfixture-bin stop <pid>)     # each shared fixture
playwright-cli -s=<browser_session> close
```

### `check.mjs`

```js
// Usage: node check.mjs <config.json> <out.json>
import { readFileSync, writeFileSync } from "node:fs"

const cfg = JSON.parse(readFileSync(process.argv[2], "utf8"))
const out = process.argv[3]
const { chromium } = await import(cfg.playwright)
const { spawn } = await import("node:child_process")
const { createInterface } = await import("node:readline")

// cfg.fresh: a new fixture for every state and rep, and infinite animations held still.
const fx = cfg.fresh ? {} : Object.fromEntries(
  Object.entries(cfg.fixtures).map(([name, file]) => [name, JSON.parse(readFileSync(file, "utf8"))]),
)

async function startFixture(name) {
  const [scenario, ...flags] = cfg.scenarios[name]
  const child = spawn(cfg.fixtureBin, [...flags, scenario], { cwd: cfg.fixtureCwd, stdio: ["ignore", "pipe", "ignore"] })
  const exited = new Promise((done) => child.on("exit", done))
  const line = await new Promise((done, fail) => {
    createInterface({ input: child.stdout }).once("line", done)
    exited.then(() => fail(new Error("fixture did not start")))
  })
  const info = JSON.parse(line)
  info.stop = async () => { child.kill("SIGTERM"); await exited }
  return info
}

// Holds every endless animation at its first frame, so a spinner does not move boxes.
function freeze() {
  for (const a of document.getAnimations()) {
    if (a.effect?.getComputedTiming().endTime === Infinity) { a.pause(); a.currentTime = 0 }
  }
  for (const svg of document.querySelectorAll("svg")) {
    if (svg.ownerSVGElement) continue
    svg.pauseAnimations()
    svg.setCurrentTime(0)
  }
}

// Runs in the page: hashes of what is painted, for the whole page and for the mock parts.
function sample() {
  const hash = (s) => {
    let h = 2166136261
    for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619)
    return (h >>> 0).toString(16)
  }
  const read = (el, list) => {
    const r = el.getBoundingClientRect()
    if (!r.width && !r.height) return
    const st = getComputedStyle(el)
    if (st.visibility !== "visible") return
    let text = ""
    for (const n of el.childNodes) if (n.nodeType === 3) text += n.textContent
    list.push(
      [el.tagName, Math.round(r.x), Math.round(r.y), Math.round(r.width), Math.round(r.height),
        st.color, st.backgroundColor, st.opacity, text.trim()].join(","),
    )
  }
  const all = []
  for (const el of document.querySelectorAll("body *")) read(el, all)
  const parts = []
  const names = []
  for (const part of document.querySelectorAll("[data-mock-part]")) {
    names.push(part.getAttribute("data-mock-part"))
    read(part, parts)
    for (const el of part.querySelectorAll("*")) read(el, parts)
  }
  const pop = document.querySelector('[data-scope="popover"][data-part="content"]')
  const pr = pop?.getBoundingClientRect()
  const anims = document.getAnimations()
  return {
    sig: hash(all.join(";")),
    partSig: parts.length ? hash(parts.join(";")) : hash(all.join(";")),
    parts: names.sort().join(" "),
    count: document.getElementsByTagName("*").length + ":" + document.documentElement.scrollHeight,
    finite: anims.filter((a) => a.playState === "running" && a.timeline === document.timeline &&
      a.effect?.getComputedTiming().endTime !== Infinity).length,
    infinite: anims.filter((a) => a.playState === "running" &&
      a.effect?.getComputedTiming().endTime === Infinity).length,
    fonts: document.fonts.status,
    pop: pr ? `${Math.round(pr.x)},${Math.round(pr.y)} ${Math.round(pr.width)}x${Math.round(pr.height)}` : "",
    lines: parts.length ? parts : all,
  }
}

const browserStart = Date.now()
const browser = await chromium.launch({ channel: "chromium" })
const launchMs = Date.now() - browserStart

function fill(url, f) {
  return url.replace(/\{(\w+)\}/g, (_, k) => (k === "web" ? f.web_url : f.pages[k]))
}

function watchNetwork(page, net) {
  const open = new Set()
  const skip = (r) => ["eventsource", "websocket"].includes(r.resourceType())
  page.on("request", (r) => { if (!skip(r)) open.add(r) })
  // The app reads its live stream with fetch, so it looks like a load that never ends.
  page.on("response", (res) => {
    if ((res.headers()["content-type"] ?? "").includes("text/event-stream")) open.delete(res.request())
  })
  page.on("requestfinished", (r) => open.delete(r))
  page.on("requestfailed", (r) => open.delete(r))
  net.size = () => open.size
  net.names = () => [...open].map((r) => new URL(r.url()).pathname)
}

async function newContext(state, f) {
  const touch = state.width <= 744
  const context = await browser.newContext({
    viewport: { width: state.width, height: state.height }, hasTouch: touch,
    ignoreHTTPSErrors: true, serviceWorkers: "block",
  })
  if (f.cookie) {
    await context.addCookies([{ name: f.cookie_name, value: f.cookie, url: f.web_url, secure: true }])
  }
  return context
}

// Sample every ~50ms for ms; t is measured from the call.
async function timeline(page, net, ms) {
  const t0 = Date.now()
  const rows = []
  let last
  while (Date.now() - t0 < ms) {
    if (cfg.fresh) await page.evaluate(freeze).catch(() => {})
    const s = await page.evaluate(sample).catch(() => null)
    const t = Date.now() - t0
    if (s) {
      last = s
      const { lines, ...rest } = s
      rows.push({ t, inflight: net.size(), ...rest })
    } else rows.push({ t, sig: "gone" })
    await page.waitForTimeout(50)
  }
  return { rows, lines: last?.lines ?? [] }
}

// The candidate rule used before each click and before the measurement.
async function settle(page, net, quiet = 300, cap = 10000, key = "sig") {
  const t0 = Date.now()
  let last, since = Date.now()
  while (Date.now() - t0 < cap) {
    if (cfg.fresh) await page.evaluate(freeze).catch(() => {})
    const s = await page.evaluate(sample).catch(() => null)
    const busy = !s || net.size() > 0 || s.finite > 0 || s.fonts !== "loaded"
    if (busy || s[key] !== last) { last = s?.[key]; since = Date.now() }
    else if (Date.now() - since >= quiet) return { ms: Date.now() - t0, capped: false }
    await page.waitForTimeout(50)
  }
  return { ms: Date.now() - t0, capped: true, inflight: net.names() }
}

const results = []
const states = cfg.only ? cfg.states.filter((s) => cfg.only.includes(s.name)) : cfg.states
let shared
for (let rep = 0; rep < cfg.reps; rep++) {
  for (const state of states) {
    const r = { name: state.name, rep, ms: {}, writes: [] }
    results.push(r)
    let mark = Date.now()
    const lap = (k) => { r.ms[k] = Date.now() - mark; mark = Date.now() }
    let context, page
    const net = {}
    let f
    try {
      f = cfg.fresh ? await startFixture(state.fixture) : fx[state.fixture]
      if (cfg.fresh) lap("fixtureStart")
      if (cfg.mode === "page" && shared?.fixture === state.fixture) {
        ;({ context, page } = shared)
        Object.assign(net, shared.net)
        await page.setViewportSize({ width: state.width, height: state.height })
        await page.goto("about:blank")
      } else {
        await shared?.context.close()
        context = await newContext(state, f)
        page = await context.newPage()
        // cfg.delayMs: a slow machine. Every read of the API but the live stream answers late.
        if (cfg.delayMs) {
          await page.route("**/v1/**", async (route) => {
            const q = route.request()
            if (q.method() === "GET" && !new URL(q.url()).pathname.endsWith("/events")) {
              await new Promise((d) => setTimeout(d, cfg.delayMs))
            }
            await route.continue().catch(() => {})
          })
        }
        watchNetwork(page, net)
        if (cfg.mode === "page") shared = { context, page, net, fixture: state.fixture }
      }
      lap("context")
      await page.goto(fill(state.url, f), { waitUntil: "domcontentloaded" })
      await page.mouse.move(0, 0)
      lap("goto")
      const pre = await settle(page, net)
      r.preCapped = pre.capped ? pre.inflight : undefined
      lap("settleBefore")
      // A write during the clicks changes what the next state of this fixture sees.
      page.on("request", (q) => {
        const path = new URL(q.url()).pathname
        if (q.method() !== "GET" && path !== "/v1/web-performance") r.writes.push(q.method() + " " + path)
      })
      for (const [i, selector] of state.clicks.entries()) {
        try {
          await page.locator(selector).click({ timeout: 5000 })
        } catch (e) {
          r.failedClick = { index: i, selector, error: e.message.split("\n").slice(0, 12).join(" | ") }
          break
        }
        if (cfg.settleBetween !== false && i < state.clicks.length - 1) await settle(page, net)
      }
      lap("clicks")
      if (!r.failedClick) {
        const tl = await timeline(page, net, cfg.timelineMs)
        r.timeline = tl.rows
        r.lines = tl.lines
        const final = tl.rows.at(-1)
        r.final = { sig: final.sig, partSig: final.partSig, parts: final.parts, pop: final.pop, infinite: final.infinite }
        mark = Date.now()
        await page.screenshot({ scale: "css" })
        lap("screenshot")
        await page.evaluate(sample)
        lap("measure")
      }
    } catch (e) {
      r.error = e.message.split("\n")[0]
    }
    if (cfg.mode !== "page") {
      await context?.close()
      lap("close")
    }
    if (cfg.fresh && f) {
      await f.stop()
      lap("fixtureStop")
    }
  }
}
await shared?.context.close()
await browser.close()
writeFileSync(out, JSON.stringify({ launchMs, results }))
console.log("launch ms", launchMs, "states", states.length, "runs", results.length)
```

### `report.py`

```python
"""Usage: python3 -I report.py <out.json> [--diff]"""
import collections
import difflib
import json
import statistics
import sys

data = json.load(open(sys.argv[1]))
runs = data["results"]
by = collections.OrderedDict()
for r in runs:
    by.setdefault(r["name"], []).append(r)


def med(values):
    return int(statistics.median(values)) if values else None


# A rule: the key stays the same for quiet ms while the gate holds. Returns the sample it picks.
def decide(rows, key, quiet, gate):
    last, since = None, None
    for row in rows:
        ok = gate is None or gate(row)
        if not ok or row.get(key) != last or since is None:
            last, since = row.get(key), row["t"]
        elif row["t"] - since >= quiet:
            return row
    return None


def idle(row):
    return row.get("inflight") == 0 and row.get("finite") == 0 and row.get("fonts") == "loaded"


RULES = {
    "count500 (gx today)": ("count", 500, None),
    "paint300": ("sig", 300, None),
    "paint500": ("sig", 500, None),
    "paint200+idle": ("sig", 200, idle),
    "paint300+idle": ("sig", 300, idle),
    "paint500+idle": ("sig", 500, idle),
    "parts300+idle": ("partSig", 300, idle),
    "parts500+idle": ("partSig", 500, idle),
}

print("browser launch ms", data["launchMs"])
print("\n== replay, timing, repeat")
for name, rs in by.items():
    failed = [r for r in rs if "failedClick" in r or "error" in r]
    ok = [r for r in rs if r not in failed]
    line = f"{name}: runs={len(rs)} failed={len(failed)}"
    if ok:
        phases = ("fixtureStart", "fixtureStop", "context", "goto", "settleBefore", "clicks", "screenshot", "measure", "close")
        line += " | " + " ".join(f"{p}={med([r['ms'].get(p, 0) for r in ok])}" for p in phases)
        line += f" | distinct full={len({r['final']['sig'] for r in ok})} parts={len({r['final']['partSig'] for r in ok})}"
        line += f" | pop={sorted({r['final']['pop'] for r in ok})} infinite={ok[0]['final']['infinite']}"
        line += f" | parts=[{ok[0]['final']['parts']}]"
        capped = [r for r in ok if r.get("preCapped") is not None]
        if capped:
            line += f" | pre-settle capped x{len(capped)} {capped[0]['preCapped']}"
    writes = sorted({w for r in rs for w in r.get("writes", [])})
    if writes:
        line += f" | WRITES {writes}"
    print(line)
    if failed:
        print("    FAIL", failed[0].get("failedClick") or failed[0].get("error"))

print("\n== settle rules: share of runs where the picked sample had the final parts, and median ms after the last click")
for label, (key, quiet, gate) in RULES.items():
    good = bad = never = 0
    times = []
    wrong = collections.Counter()
    for r in runs:
        rows = r.get("timeline")
        if not rows:
            continue
        pick = decide(rows, key, quiet, gate)
        if pick is None:
            never += 1
            wrong[r["name"] + " never"] += 1
        elif pick.get("partSig") == rows[-1].get("partSig"):
            good += 1
            times.append(pick["t"])
        else:
            bad += 1
            wrong[r["name"]] += 1
    print(f"{label}: right={good} wrong={bad} never={never} medianMs={med(times)} maxMs={max(times) if times else None} {dict(wrong)}")

print("\n== last change of the parts and of the full page after the last click (ms, per run)")
for name, rs in by.items():
    out = []
    for key in ("partSig", "sig"):
        lasts = []
        for r in rs:
            rows = r.get("timeline")
            if rows:
                final = rows[-1].get(key)
                t = 0
                for i, row in enumerate(rows):
                    if row.get(key) != final:
                        t = rows[i + 1]["t"] if i + 1 < len(rows) else row["t"]
                lasts.append(t)
        out.append(f"{key}={lasts}")
    print(name, *out)

if "--diff" in sys.argv:
    print("\n== what differs between runs (parts, or whole page when no part)")
    for name, rs in by.items():
        ok = [r for r in rs if "lines" in r]
        seen = set()
        for r in ok[1:]:
            if r["final"]["partSig"] != ok[0]["final"]["partSig"] and r["final"]["partSig"] not in seen:
                seen.add(r["final"]["partSig"])
                changed = [l for l in difflib.unified_diff(ok[0]["lines"], r["lines"], n=0, lineterm="")
                           if l[:1] in "+-" and l[:3] not in ("+++", "---")]
                print(name, f"run {r['rep']}: {len(changed)} changed lines", *changed[:8], sep="\n    ")
```

### `fxtime.py`

```python
"""Usage: python3 -I fxtime.py <worktree> <runs> <command...> -- <scenario>..."""
import json
import os
import signal
import subprocess
import sys
import time

worktree, runs = sys.argv[1], int(sys.argv[2])
cut = sys.argv.index("--")
command, scenarios = sys.argv[3:cut], sys.argv[cut + 1:]

for scenario in scenarios:
    for run in range(runs):
        t0 = time.monotonic()
        p = subprocess.Popen(command + [scenario], cwd=worktree, stdout=subprocess.PIPE,
                             stderr=subprocess.DEVNULL, text=True)
        line = p.stdout.readline()
        started = time.monotonic() - t0
        if not line:
            print(scenario, "failed to start, exit", p.wait())
            break
        info = json.loads(line)
        t1 = time.monotonic()
        os.kill(info["pid"], signal.SIGTERM)
        p.wait(timeout=120)
        stopped = time.monotonic() - t1
        print(f"{scenario} run={run + 1} start={started:.2f}s stop={stopped:.2f}s pages={len(info.get('pages', {}))}", flush=True)
```

### State lists

`verbatim.json`, the saved list with port and ids replaced by page names:

```json
{
  "playwright": "<PW>", "reps": 2, "mode": "context", "timelineMs": 3000,
  "fixtures": {"fork": "<S>/bm16/fx-fork.json", "draft": "<S>/bm16/fx-draft.json"},
  "states": [
    {"name": "draft-desktop", "fixture": "draft", "width": 1280, "height": 800, "url": "{chat_draft_1}?proto=D", "clicks": ["role=button[name=\"Chat settings\"]"]},
    {"name": "draft-more-models-desktop", "fixture": "draft", "width": 1280, "height": 800, "url": "{chat_draft_1}?proto=D", "clicks": ["role=button[name=\"Chat settings\"]", "text=More models"]},
    {"name": "draft-phone", "fixture": "draft", "width": 390, "height": 844, "url": "{chat_draft_1}?proto=D", "clicks": ["role=button[name=\"Chat settings\"]"]},
    {"name": "new-session-desktop", "fixture": "fork", "width": 1280, "height": 800, "url": "{web}/#/epics?proto=D", "clicks": ["text=+ New", "text=\"New chat\"", "role=button[name=\"Chat settings\"]"]},
    {"name": "new-session-phone", "fixture": "fork", "width": 390, "height": 844, "url": "{web}/#/agents?proto=D", "clicks": ["role=button[name=\"New chat\"]", "role=button[name=\"Chat settings\"]"]},
    {"name": "session-desktop", "fixture": "fork", "width": 1280, "height": 800, "url": "{session_1}?proto=D", "clicks": ["[data-testid=model-name-button]"]},
    {"name": "session-staged-desktop", "fixture": "fork", "width": 1280, "height": 800, "url": "{session_1}?proto=D", "clicks": ["[data-testid=model-name-button]", "role=option[name=\"Sonnet 5.5\"]"]},
    {"name": "session-confirm-desktop", "fixture": "fork", "width": 1280, "height": 800, "url": "{session_1}?proto=D", "clicks": ["[data-testid=model-name-button]", "role=option[name=\"Sonnet 5.5\"]", "[data-mock-part=switch-bar] >> text=Switch"]},
    {"name": "session-phone", "fixture": "fork", "width": 390, "height": 844, "url": "{session_1}?proto=D", "clicks": ["[data-testid=model-name-button]"]},
    {"name": "session-confirm-phone", "fixture": "fork", "width": 390, "height": 844, "url": "{session_1}?proto=D", "clicks": ["[data-testid=model-name-button]", "role=option[name=\"Sonnet 5.5\"]", "[data-mock-part=switch-bar] >> text=Switch"]},
    {"name": "codex-dialog-desktop", "fixture": "fork", "width": 1280, "height": 800, "url": "{session_1}?proto=D&dialog=codex", "clicks": []},
    {"name": "codex-dialog-refused-desktop", "fixture": "fork", "width": 1280, "height": 800, "url": "{session_1}?proto=D&dialog=codex-refused", "clicks": []},
    {"name": "codex-dialog-phone", "fixture": "fork", "width": 390, "height": 844, "url": "{session_1}?proto=D&dialog=codex", "clicks": []}
  ]
}
```

`build.json`, the corrected list:

```json
{
  "playwright": "<PW>", "reps": 5, "mode": "context", "timelineMs": 3000,
  "fixtures": {"fork": "<S>/bm16/fx-fork.json", "draft": "<S>/bm16/fx-draft.json", "codex": "<S>/bm16/fx-codex.json",
    "health": "<S>/bm16/fx-health.json", "agents": "<S>/bm16/fx-agents.json", "mixed": "<S>/bm16/fx-mixed.json"},
  "states": [
    {"name": "draft-desktop", "fixture": "draft", "width": 1280, "height": 800, "url": "{chat_draft_1}", "clicks": ["role=button[name=/^Open model picker/]"]},
    {"name": "draft-codex-desktop", "fixture": "draft", "width": 1280, "height": 800, "url": "{chat_draft_1}", "clicks": ["role=button[name=/^Open model picker/]", "role=tab[name=\"Codex\"]"]},
    {"name": "draft-phone", "fixture": "draft", "width": 390, "height": 844, "url": "{chat_draft_1}", "clicks": ["role=button[name=/^Open model picker/]"]},
    {"name": "new-session-desktop", "fixture": "fork", "width": 1280, "height": 800, "url": "{web}/#/epics", "clicks": ["text=+ New", "text=\"New chat\"", "role=button[name=/^Open model picker/]"]},
    {"name": "new-session-phone", "fixture": "fork", "width": 390, "height": 844, "url": "{web}/#/agents", "clicks": ["role=button[name=\"New chat\"]", "role=button[name=/^Open model picker/]"]},
    {"name": "session-desktop", "fixture": "fork", "width": 1280, "height": 800, "url": "{session_1}", "clicks": ["[data-model-button]"]},
    {"name": "session-staged-desktop", "fixture": "fork", "width": 1280, "height": 800, "url": "{session_1}", "clicks": ["[data-model-button]", "role=radio[name=\"Sonnet 5.5\"]"]},
    {"name": "session-confirm-desktop", "fixture": "fork", "width": 1280, "height": 800, "url": "{session_1}", "clicks": ["[data-model-button]", "role=radio[name=\"Sonnet 5.5\"]", "role=button[name=\"Switch\"]"]},
    {"name": "session-phone", "fixture": "fork", "width": 390, "height": 844, "url": "{session_1}", "clicks": ["[data-model-button]"]},
    {"name": "session-confirm-phone", "fixture": "fork", "width": 390, "height": 844, "url": "{session_1}", "clicks": ["[data-model-button]", "role=radio[name=\"Sonnet 5.5\"]", "role=button[name=\"Switch\"]"]},
    {"name": "session-ipad", "fixture": "fork", "width": 744, "height": 1133, "url": "{session_1}", "clicks": ["[data-model-button]"]},
    {"name": "codex-session-desktop", "fixture": "codex", "width": 1280, "height": 800, "url": "{session_2}", "clicks": ["[data-model-button] >> nth=0"]},
    {"name": "live-epic-running-desktop", "fixture": "health", "width": 1280, "height": 800, "url": "{web}/#/e/demo:health-epic", "clicks": []},
    {"name": "live-epics-phone", "fixture": "health", "width": 390, "height": 844, "url": "{web}/#/epics", "clicks": []},
    {"name": "live-working-chat-desktop", "fixture": "agents", "width": 1280, "height": 800, "url": "{web}/#/agents/<session_2 id>", "clicks": []},
    {"name": "live-working-chat-phone", "fixture": "agents", "width": 390, "height": 844, "url": "{web}/#/agents/<session_2 id>", "clicks": []},
    {"name": "live-health-popover", "fixture": "health", "width": 1280, "height": 800, "url": "{web}/#/epics", "clicks": ["role=button[name=/^System health/]"]},
    {"name": "stats-desktop", "fixture": "mixed", "width": 1280, "height": 800, "url": "{web}/#/stats", "clicks": []},
    {"name": "epics-menu-ipad", "fixture": "mixed", "width": 744, "height": 1133, "url": "{web}/#/epics", "clicks": ["button[aria-label='More actions'] >> visible=true >> nth=0"]}
  ]
}
```

The other configs are made from these two. `fresh.py`:

```python
import json
base = "<S>"
cfg = json.load(open(f"{base}/bm16/build.json"))
cfg["fresh"] = True
cfg["reps"] = 3
cfg["fixtureBin"] = f"{base}/bm16/gxfixture-bin"
cfg["fixtureCwd"] = "<B>"
cfg["scenarios"] = {
    "fork": ["fork-source"], "draft": ["chat-draft"], "codex": ["codex-v1"],
    "health": ["health"], "agents": ["agents"], "mixed": ["mixed", "--hold"],
}
for state in cfg["states"]:
    if state["name"].startswith("live-working-chat"):
        state["url"] = "{session_2}"
json.dump(cfg, open(f"{base}/bm16/fresh.json", "w"), indent=1)
```

`configs.py` (in the run these were four short files with the same content):

```python
import json
base = "<S>"
load = lambda name: json.load(open(f"{base}/bm16/{name}.json"))
save = lambda name, cfg: json.dump(cfg, open(f"{base}/bm16/{name}.json", "w"), indent=1)

# slow
cfg = load("build")
keep = {"draft-desktop", "draft-phone", "new-session-desktop", "new-session-phone", "session-desktop",
        "session-phone", "codex-session-desktop", "stats-desktop", "epics-menu-ipad", "live-epics-phone"}
cfg["states"] = [s for s in cfg["states"] if s["name"] in keep]
cfg.update(reps=2, delayMs=1500, timelineMs=6000)
save("slow", cfg)

# slowfresh
cfg = load("fresh")
keep = {"new-session-phone", "session-desktop", "session-confirm-phone", "codex-session-desktop",
        "live-epic-running-desktop", "live-epics-phone", "live-working-chat-desktop", "live-working-chat-phone"}
cfg["states"] = [s for s in cfg["states"] if s["name"] in keep]
cfg.update(reps=2, delayMs=1500, timelineMs=6000)
save("slowfresh", cfg)

# proto
cfg = load("verbatim")
cfg.update(fresh=True, reps=2, fixtureBin=f"{base}/bm16/gxfixture-proto", fixtureCwd="<P>",
           scenarios={"fork": ["fork-source"], "draft": ["chat-draft"]})
save("proto", cfg)

# b15
cfg = load("verbatim")
cfg.update(fresh=True, reps=2, fixtureBin=f"{base}/bm16/gxfixture-bin", fixtureCwd="<B>",
           scenarios={"fork": ["fork-source"]})
cfg["states"] = [
    {"name": "b15-session", "fixture": "fork", "width": 1280, "height": 800, "url": "{session_1}", "clicks": ["[data-model-button] >> nth=0"]},
    {"name": "b15-newchat", "fixture": "fork", "width": 1280, "height": 800, "url": "{web}/#/stats", "clicks": ["role=button[name=/New$/] >> nth=0", "role=menuitem[name='New chat']", "[role=dialog] [data-mock-part=session-header] button >> nth=0"]},
    {"name": "b15-phone", "fixture": "fork", "width": 390, "height": 844, "url": "{session_1}", "clicks": ["[data-model-button] >> nth=0"]},
]
save("b15", cfg)
```

### `yexp.mjs`

```js
// Usage: node yexp.mjs <playwright index.mjs> <fixture json> <buttonSelector> <urlSuffix>
import { readFileSync } from "node:fs"

const [playwright, fxFile, button, suffix] = process.argv.slice(2)
const f = JSON.parse(readFileSync(fxFile, "utf8"))
const { chromium } = await import(playwright)
const browser = await chromium.launch({ channel: "chromium" })

const read = () => {
  const el = document.querySelector('[data-scope="popover"][data-part="content"]')
  if (!el) return null
  const r = el.getBoundingClientRect()
  const side = el.closest("[data-placement]")?.getAttribute("data-placement") ?? el.getAttribute("data-placement")
  return `y=${Math.round(r.y)} h=${Math.round(r.height)} w=${Math.round(r.width)} ${side ?? ""}`
}

for (const [label, delay] of [["list fast", 0], ["list slow 1500ms", 1500]]) {
  for (const cap of [true, false]) {
    for (let rep = 0; rep < 5; rep++) {
      const context = await browser.newContext({
        viewport: { width: 1280, height: 800 }, ignoreHTTPSErrors: true, serviceWorkers: "block",
      })
      await context.addCookies([{ name: f.cookie_name, value: f.cookie, url: f.web_url, secure: true }])
      const page = await context.newPage()
      let asked = 0
      await page.route("**/v1/sessions/models?**", async (route) => {
        asked++
        await new Promise((d) => setTimeout(d, delay))
        await route.continue()
      })
      await page.goto(f.web_url + "/#/epics" + suffix, { waitUntil: "domcontentloaded" })
      await page.locator("text=+ New").click()
      await page.locator('text="New chat"').click()
      await page.locator(button).waitFor()
      await page.waitForTimeout(1000)
      // Without cap: the app as it was before the 362px cap, so the open order decides the side.
      if (!cap) {
        await page.addStyleTag({ content: '[data-scope="popover"][data-part="content"]{max-height:var(--available-height)!important}' })
      }
      const before = asked
      await page.locator(button).click()
      const seen = []
      const t0 = Date.now()
      while (Date.now() - t0 < 3000) {
        const s = await page.evaluate(read)
        if (s && seen.at(-1)?.s !== s) seen.push({ t: Date.now() - t0, s })
        await page.waitForTimeout(30)
      }
      console.log(label, cap ? "app cap" : "no cap", "rep", rep, "asked-before-click", before,
        seen.map((x) => `${x.t}:${x.s}`).join(" -> "))
      await context.close()
    }
  }
}
await browser.close()
```

### `loss.mjs`

```js
// Usage: node loss.mjs <playwright> <fixture json>
import { readFileSync } from "node:fs"

const [playwright, fxFile] = process.argv.slice(2)
const f = JSON.parse(readFileSync(fxFile, "utf8"))
const { chromium } = await import(playwright)
const browser = await chromium.launch({ channel: "chromium" })
const opts = { viewport: { width: 1280, height: 800 }, ignoreHTTPSErrors: true, serviceWorkers: "block" }

const first = await browser.newContext(opts)
await first.addCookies([{ name: f.cookie_name, value: f.cookie, url: f.web_url, secure: true }])
const page = await first.newPage()
await first.route("**/v1/context-route-probe", (r) => r.fulfill({ body: "mocked" }))
await page.route("**/v1/page-route-probe", (r) => r.fulfill({ body: "mocked" }))
await page.goto(f.web_url + "/#/epics", { waitUntil: "domcontentloaded" })
await page.waitForTimeout(1500)
await page.evaluate(async () => {
  localStorage.setItem("probe", "1")
  sessionStorage.setItem("probe", "1")
  await new Promise((done, fail) => {
    const open = indexedDB.open("probe", 1)
    open.onupgradeneeded = () => open.result.createObjectStore("s").put("1", "k")
    open.onsuccess = () => { open.result.close(); done() }
    open.onerror = fail
  })
})

const read = (p) => p.evaluate(async () => ({
  local: localStorage.getItem("probe"),
  session: sessionStorage.getItem("probe"),
  sessionKeys: Object.keys(sessionStorage).length,
  localKeys: Object.keys(localStorage).join(" "),
  idb: (await indexedDB.databases()).map((d) => d.name).join(" "),
  pageRoute: await fetch("/v1/page-route-probe").then(async (r) => `${r.status} ${(await r.text()).slice(0, 10)}`),
  contextRoute: await fetch("/v1/context-route-probe").then(async (r) => `${r.status} ${(await r.text()).slice(0, 10)}`),
}))

console.log("source page", JSON.stringify(await read(page)))
for (const indexed of [false, true]) {
  const state = await first.storageState({ indexedDB: indexed })
  const second = await browser.newContext({ ...opts, hasTouch: true, storageState: state })
  const p = await second.newPage()
  await p.goto(f.web_url + "/#/epics", { waitUntil: "domcontentloaded" })
  await p.getByRole("heading", { name: "Epics" }).waitFor()
  console.log("new context indexedDB=" + indexed, JSON.stringify(await read(p)))
  await second.close()
}

const times = { newContext: [], reuse: [] }
const state = await first.storageState()
for (let i = 0; i < 10; i++) {
  let t = Date.now()
  const c = await browser.newContext({ ...opts, storageState: state })
  const p = await c.newPage()
  await p.goto(f.web_url + "/#/epics", { waitUntil: "domcontentloaded" })
  await p.getByRole("heading", { name: "Epics" }).waitFor()
  times.newContext.push(Date.now() - t)
  await c.close()
  t = Date.now()
  await page.goto("about:blank")
  await page.goto(f.web_url + "/#/epics", { waitUntil: "domcontentloaded" })
  await page.getByRole("heading", { name: "Epics" }).waitFor()
  times.reuse.push(Date.now() - t)
}
console.log("ms to the Epics heading", JSON.stringify(times))
await browser.close()
```

### `gxway.py`, `clitime.py`, `states-gx.json`

```python
"""gxway.py. Usage: python3 -I gxway.py <session>"""
import json
import subprocess
import sys
import time

base = "<S>/bm16"
session = sys.argv[1]
mock = "<gx tickets root>/model-select/mocks/08-picker-mock-review-update.html"


def run(label, args):
    start = time.monotonic()
    p = subprocess.run(args, capture_output=True, text=True)
    took = time.monotonic() - start
    tail = (p.stdout + p.stderr).strip().splitlines()[-3:]
    print(f"{label}: exit={p.returncode} {took:.2f}s", *tail, sep="\n    ", flush=True)


states = json.load(open(f"{base}/states-gx.json"))
for rep in range(2):
    run(f"gx mock save, {len(states)} states, run {rep + 1}",
        ["gx", "mock", "save", f"{base}/states-gx.json", "--out", f"{base}/gx-saved.html",
         "--shots", f"{base}/gx-shots", "-s", session])
    for state in states:
        one = f"{base}/one.json"
        json.dump([state], open(one, "w"))
        run(f"  save 1 state {state['name']}",
            ["gx", "mock", "save", one, "--out", f"{base}/gx-one.html", "--shots", f"{base}/gx-shots", "-s", session])
        run(f"  look {state['name']} against the stored mock",
            ["gx", "mock", "look", mock, "--out", f"{base}/gx-look", "-s", session, "--state", state["name"],
             "--part", "model-picker", "--part", "composer"])
```

```python
"""clitime.py. Usage: python3 -I clitime.py <session>"""
import statistics
import subprocess
import sys
import time

times = []
for _ in range(10):
    start = time.monotonic()
    subprocess.run(["playwright-cli", "--json", "-s=" + sys.argv[1], "run-code", "async page => 1"],
                   capture_output=True, check=True)
    times.append(time.monotonic() - start)
print(f"median {statistics.median(times):.2f}s min {min(times):.2f}s max {max(times):.2f}s")
```

```json
[
  {"name": "session-desktop", "width": 1280, "height": 800, "url": "https://127.0.0.1:PORT#/agents/ID", "clicks": ["[data-model-button]"]},
  {"name": "session-staged-desktop", "width": 1280, "height": 800, "url": "https://127.0.0.1:PORT#/agents/ID", "clicks": ["[data-model-button]", "role=radio[name=\"Sonnet 5.5\"]"]},
  {"name": "session-phone", "width": 390, "height": 844, "url": "https://127.0.0.1:PORT#/agents/ID", "clicks": ["[data-model-button]"]},
  {"name": "new-session-desktop", "width": 1280, "height": 800, "url": "https://127.0.0.1:PORT#/epics", "clicks": ["text=+ New", "text=\"New chat\"", "role=button[name=/^Open model picker/]"]},
  {"name": "new-session-phone", "width": 390, "height": 844, "url": "https://127.0.0.1:PORT#/agents", "clicks": ["role=button[name=\"New chat\"]", "role=button[name=/^Open model picker/]"]}
]
```
