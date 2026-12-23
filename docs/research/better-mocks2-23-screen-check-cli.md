# The full screen check works as one `playwright-cli run-code` call

Research for `gx:better-mocks2/23`, 2026-12-23. Code and fixtures at `c48b24065`. `playwright-cli`
0.1.23 (its bundled `playwright-core`), macOS. Each statement is **confirmed** (probe output or
installed source) unless it says **inferred**.

## Answer

- **Yes.** One `run-code` call did all of it: a new browser context per state, touch (`hasTouch`),
  several clicks, screenshots, and states that fail after the 20 s settle limit by name.
- **No time limit stops a long call.** A call with 35 states, 31 of them failing after about 20 s,
  ran for 656.6 s (about 11 minutes) and returned all 35 results (exit 0).
- **Three traps** that the build must handle, see [How failures come back](#how-failures-come-back):
  - The session's idle timeout (1 hour by default) closes the browser in the middle of a longer call.
  - An `alert` on the session's own page ends the call with exit 0 and no result, and breaks the
    session.
  - An uncaught error loses the results of every state. Catch per state inside the script.

## The run

The probe did what `mockcapture/runner.go` does: `playwright-cli --json -s=<name> run-code <code>`
from the repo folder, so `.playwright/cli.config.json` picked the browser. It ran with the running
server's `PATH`, `TMPDIR` and `SHELL`, plus `HOME`, `USER`, `LOGNAME`. This project has no
`agents.env` rows (`gx config show`). The fixture binary was built, and the web app installed and
built, in that environment too.

Per state, inside the one call: new context (touch when width is 744 or less), cookie, open, settle,
click, settle, ..., screenshot, close. The settle rule is the spec's.

| State | Result | ms |
| --- | --- | --- |
| session, 4 clicks, 1280 | passed, 13 parts | 4030 |
| session, 4 clicks, 390 touch | passed, `(pointer: coarse)` true | 2412 |
| new session, 3 clicks, 1280 | passed | 2622 |
| new session, 2 clicks, 390 touch | passed | 2128 |
| click on a missing button | `locator.click: Timeout 20000ms exceeded.` | 21189 |
| one request never answers | `did not settle in 20s: open request /v1/sessions/models` | 20795 |

- "Never answers" was made with `page.route` and a handler that does nothing, on the new context's
  page. So request routes work inside `run-code` too.
- The click timeout of 20 s was chosen by the probe. The spec names no click limit.
- Screenshots were written by `page.screenshot({path})` to a folder outside the repo.
- The clicks of `gx:better-mocks2/16` no longer match this commit's `fork-source` fixture (its model
  list has one row). The first try failed those three states by name, and the other states still
  ran.

## Time limits

| Limit | Value | Applies to a `run-code` call? |
| --- | --- | --- |
| The CLI client waiting for the answer | none found | a call of 656.6 s returned |
| Playwright default in `run-code` (click, `waitForFunction`, `goto`) | **30 s** each | yes, per step, on the session's page and on a new context |
| The tool's `timeouts.action` 5 s and `timeouts.navigation` 60 s | not used by `run-code` | no: both measured 30 s |
| Session idle timeout (`--idle-timeout`) | **1 hour** headless | **yes, it counts from the start of the call** |
| After the function returns | 500 ms, plus up to 5 s for requests (10 s for a navigation) of the session's page | small; the new contexts' requests do not count |
| Code on the command line | the OS limit: 2 MB failed with `Argument list too long` | use `--filename` (`RunCodeFile`) |
| Result size | none found: 50 MB came back whole in 1.1 s | no |
| `outputMaxSize` | trims files in the output folder, not the reply | no |

- **Idle timeout.** The timer restarts when a call starts, not while it runs or when it ends. With
  `--idle-timeout=10000`, a 25 s call failed at 10.2 s with `Target page, context or browser has been
  closed`, and the next call said the browser is not open. At about 21 s per failing state, the
  default hour is about 170 failing states (inferred). Pass `--idle-timeout=0` on `open`, or keep
  one call per state.
- **`goto` and clicks.** Give each step its own `timeout`, or accept 30 s. The settle limit is the
  script's own loop.
- gx's runner sets no timeout on the process (`mockcapture/runner.go`).
- A killed client does **not** stop the code. The client was killed 2 s into a call, and the script
  still wrote its file at 8 s. To cancel, close the session.
- A second call on the same session runs at the same time, it does not wait.

## How failures come back

| What happened | Exit | `--json` output |
| --- | --- | --- |
| success | 0 | `{"result": "<the returned value as a JSON string>"}` |
| the function returns nothing | 0 | `{}` |
| `throw`, or a step timeout that is not caught | 1 | `{"isError": true, "error": "Error: <message>"}` |
| syntax error | 1 | `{"isError": true, "error": "SyntaxError: ..."}` |
| a promise rejected and not caught | 1, at once | same shape; the code goes on running |
| idle timeout during the call | 1 | same shape, `Target page, context or browser has been closed` |
| session not open | 1 | same shape, `The browser '<name>' is not open, please run open first` |
| `alert` on the session's own page | **0** | `{}` |
| any call after that | 1 | `Tool "browser_run_code_unsafe" does not handle the modal state.` |

- Without `--json` an error is printed as `### Error` and the message, also exit 1.
- A thrown error carries only its message. Results collected before it are lost, so the script
  catches per state and returns a list.
- An `alert` in a **new** context is dismissed by Playwright and the call ends normally. Open every
  state in a new context and never load an app page in the session's own page.
- `gx`'s `RunCode` would turn the `{}` case into `playwright-cli result: unexpected end of JSON
  input` (inferred from `mockcapture/runner.go`).

## What the script can use

- It runs in a `vm` sandbox inside the tool's own process. `setTimeout`, `fetch`, `Buffer`, `URL`
  work. `require`, `process` and `import()` do not. So it cannot read files: put the state list into
  the code.
- `page.context().browser()` gives the browser. Each context the script opens must be closed by it.
  After the run one context was left, the session's own.
- `--filename` also read a file outside the repo.
- A new context got its options in the script (`ignoreHTTPSErrors`, `serviceWorkers: "block"`,
  viewport, `hasTouch`). Whether it would inherit the config file's `contextOptions` was not tested.

## Not tried

- Comparing with the stored mock, and the mock page side of the check.
- A real call longer than one hour. The idle limit was shown with a 10 s value.
- States in parallel, other browsers, Linux, a real device.
- The call as a child of the `gx server` process itself. The probe was a child of a terminal session
  with a rebuilt environment. `SSH_AUTH_SOCK` and the `XPC_*` variables were left out.
- A new context from a persistent profile (`--persistent`).

## Claims

Read at `c48b24065`. "Tool source" is the installed `@playwright/cli` 0.1.23,
`node_modules/playwright-core/lib`.

| Claim | Proof |
| --- | --- |
| One `run-code` call holds new contexts, touch, clicks, screenshots and named 20 s failures | `check.js` with `run.py` |
| The CLI client sets no timeout on a call | tool source `tools/cli-client/session.js` (`Session.run`, `SocketConnectionClient`); 656.6 s run |
| Default step timeout in `run-code` is 30 s, not the tool's 5 s or 60 s | `limits.py defaults-new defaults-daemon` |
| The idle timeout runs during a call and closes the browser | tool source `coreBundle.js` (`callTool` pokes `_idleTimer`; `defaultIdleTimeout` 1 h); `life.py` |
| A killed client leaves the code running | `life.py` |
| Errors exit 1 with `isError` | tool source `tools/cli-client/program.js` (`runInSession` result); `limits.py` |
| An `alert` on the session page gives exit 0 and `{}` and blocks later calls | tool source `coreBundle.js` (`_raceAgainstModalStates`); `limits.py dialog-daemon count` |
| No result size cap up to 50 MB | `limits.py result-50m` |
| `run-code` has no `require` or `import()` | tool source `coreBundle.js` (`exposedGlobals`); `limits.py sandbox` |
| gx's runner sets no process timeout and reads `isError`, `error`, `result` | `mockcapture/runner.go` |

## Probe commands

`S` is an empty scratch folder, `W` a worktree of the repo at `c48b24065`, `SERVER_PID` the running
`gx server` pid. The server is only read with `ps`. The four scripts below live in `$S`.

```sh
pnpm --dir $W/webui install --frozen-lockfile
(cd $W && gx brief web-build)
cd $W
bash $S/srvenv.sh $SERVER_PID scripts/proc-cap go build -o $S/gxfixture-bin ./testutil/gxfixture
bash $S/srvenv.sh $SERVER_PID pnpm --dir webui install --frozen-lockfile
bash $S/srvenv.sh $SERVER_PID gx brief web-build
bash $S/srvenv.sh $SERVER_PID playwright-cli -s=bm23a open about:blank
bash $S/srvenv.sh $SERVER_PID playwright-cli -s=bm23b open about:blank
bash $S/srvenv.sh $SERVER_PID python3 -I $S/run.py $W bm23a 1
bash $S/srvenv.sh $SERVER_PID python3 -I $S/run.py $W bm23a 30 --file
bash $S/srvenv.sh $SERVER_PID python3 -I $S/limits.py $W bm23b defaults-new defaults-daemon
bash $S/srvenv.sh $SERVER_PID python3 -I $S/limits.py $W bm23b result-1m result-50m no-return object throw text-error syntax unhandled sandbox not-open argv-2m file-outside
bash $S/srvenv.sh $SERVER_PID python3 -I $S/limits.py $W bm23b dialog-new dialog-daemon count leak count
bash $S/srvenv.sh $SERVER_PID python3 -I $S/life.py $W bm23l
playwright-cli -s=bm23a close
playwright-cli -s=bm23b close
```

`long` in `limits.py` was not run: the 30-hold run replaced it.

### `srvenv.sh`

```bash
#!/usr/bin/env bash
# Run a command with the running gx server's launch environment.
# Args: server pid, command... This project has no agents.env rows to add.
set -euo pipefail
pid="$1"
shift
line="$(ps eww -o command= -p "$pid")"
get() { rg -o " $1=[^ ]*" <<<"$line" | head -n1 | sed "s/^ $1=//"; }
exec env -i HOME="$HOME" USER="$USER" LOGNAME="$LOGNAME" PATH="$(get PATH)" \
  SHELL="$(get SHELL)" TMPDIR="$(get TMPDIR)" "$@"
```

### `check.js`

```js
async (page) => {
  const CFG = __CFG__
  const browser = page.context().browser()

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

  function sample() {
    const lines = []
    const parts = new Set()
    for (const el of document.querySelectorAll("body *")) {
      const part = el.getAttribute("data-mock-part")
      if (part) parts.add(part)
      const r = el.getBoundingClientRect()
      if (!r.width && !r.height) continue
      const st = getComputedStyle(el)
      if (st.visibility !== "visible") continue
      let text = ""
      for (const n of el.childNodes) if (n.nodeType === 3) text += n.textContent
      lines.push([el.tagName, Math.round(r.x), Math.round(r.y), Math.round(r.width), Math.round(r.height),
        st.color, st.backgroundColor, st.opacity, text.trim()].join(","))
    }
    const finite = document.getAnimations().filter((a) => a.playState === "running" &&
      a.timeline === document.timeline && a.effect?.getComputedTiming().endTime !== Infinity).length
    return { sig: lines.join(";"), finite, fonts: document.fonts.status, parts: [...parts].sort(),
      touch: matchMedia("(pointer: coarse)").matches }
  }

  function watch(p) {
    const open = new Set()
    const skip = (r) => ["eventsource", "websocket"].includes(r.resourceType())
    p.on("request", (r) => { if (!skip(r)) open.add(r) })
    p.on("response", (res) => {
      if ((res.headers()["content-type"] ?? "").includes("text/event-stream")) open.delete(res.request())
    })
    p.on("requestfinished", (r) => open.delete(r))
    p.on("requestfailed", (r) => open.delete(r))
    return { size: () => open.size, names: () => [...open].map((r) => new URL(r.url()).pathname) }
  }

  async function settle(p, net) {
    const t0 = Date.now()
    let last, since = Date.now(), why = ""
    while (Date.now() - t0 < 20000) {
      await p.evaluate(freeze).catch(() => {})
      const s = await p.evaluate(sample).catch(() => null)
      const busy = !s || net.size() > 0 || s.finite > 0 || s.fonts !== "loaded"
      if (busy || s.sig !== last) { last = s?.sig; since = Date.now() }
      else if (Date.now() - since >= 300) return s
      why = !s ? "page gone" : net.size() ? "open request " + net.names().join(" ") :
        s.finite ? "finite animation" : s.fonts !== "loaded" ? "fonts" : "painted page changes"
      await p.waitForTimeout(50)
    }
    throw new Error("did not settle in 20s: " + why)
  }

  const results = []
  const began = Date.now()
  for (const state of CFG.states) {
    const t0 = Date.now()
    const r = { name: state.name, ok: false }
    results.push(r)
    let context, step = "context"
    try {
      const touch = state.width <= 744
      context = await browser.newContext({ viewport: { width: state.width, height: state.height },
        hasTouch: touch, ignoreHTTPSErrors: true, serviceWorkers: "block" })
      await context.addCookies([{ name: CFG.cookie.name, value: CFG.cookie.value, url: CFG.web, secure: true }])
      const p = await context.newPage()
      const net = watch(p)
      if (state.hold) await p.route(state.hold, () => {})
      step = "open"
      await p.goto(state.url, { waitUntil: "domcontentloaded" })
      await p.mouse.move(0, 0)
      step = "settle after open"
      let s = await settle(p, net)
      for (const [i, selector] of state.clicks.entries()) {
        step = "click " + i + " " + selector
        await p.locator(selector).click({ timeout: 20000 })
        step = "settle after click " + i
        s = await settle(p, net)
      }
      step = "screenshot"
      const shot = await p.screenshot({ scale: "css", path: CFG.shots + "/" + state.name + ".png" })
      r.ok = true
      r.parts = s.parts
      r.touch = s.touch
      r.shotBytes = shot.length
    } catch (e) {
      r.step = step
      r.error = e.message.split("\n")[0]
    } finally {
      await context?.close()
    }
    r.ms = Date.now() - t0
  }
  return { totalMs: Date.now() - began, daemonContexts: browser.contexts().length, results }
}
```

### `run.py`

```python
"""Usage: python3 -I run.py <workdir> <session> <holds> [--file]

Starts a fork-source fixture, runs check.js as ONE run-code call, the way
mockcapture/runner.go does it, and stops the fixture. <holds> is how many extra
states never settle. Run under srvenv.sh. --file passes the code by --filename.
"""
import json
import os
import subprocess
import sys
import time

here = os.path.dirname(os.path.abspath(__file__))
work, session, holds = sys.argv[1], sys.argv[2], int(sys.argv[3])
by_file = "--file" in sys.argv
shots = os.path.join(here, "shots")
os.makedirs(shots, exist_ok=True)

fx = subprocess.Popen([os.path.join(here, "gxfixture-bin"), "fork-source"], cwd=work,
                      stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
print("fixture pid", fx.pid, flush=True)
try:
    info = json.loads(fx.stdout.readline())
    web, page1 = info["web_url"], info["pages"]["session_1"]
    picker = "[data-model-button]"
    sonnet = 'role=radio[name="Claude Sonnet current"]'
    cancel = 'role=button[name="Cancel"]'
    settings = 'role=button[name="Chat settings"]'

    def state(name, width, height, url, clicks, hold=None):
        return {"name": name, "width": width, "height": height, "url": url, "clicks": clicks, "hold": hold}

    states = [
        state("session-reopen-desktop", 1280, 800, page1, [picker, sonnet, cancel, picker]),
        state("session-reopen-phone-touch", 390, 844, page1, [picker, sonnet, cancel, picker]),
        state("new-session-desktop", 1280, 800, web + "/#/epics",
              ["text=+ New", 'text="New chat"', settings]),
        state("new-session-phone-touch", 390, 844, web + "/#/agents",
              ['role=button[name="New chat"]', settings]),
        state("bad-click-phone-touch", 390, 844, page1, [picker, "role=button[name=\"No such button\"]"]),
    ]
    states += [state(f"held-request-{i}", 390, 844, page1, [picker], "**/v1/sessions/models**")
               for i in range(holds)]
    cfg = {"web": web, "cookie": {"name": info["cookie_name"], "value": info["cookie"]},
           "shots": shots, "states": states}
    code = open(os.path.join(here, "check.js")).read().replace("__CFG__", json.dumps(cfg))
    arg = code
    if by_file:
        path = os.path.join(here, "filled.js")
        with open(path, "w") as out:
            out.write(code)
        arg = "--filename=" + path
    print("code bytes", len(code), flush=True)
    start = time.monotonic()
    p = subprocess.run(["playwright-cli", "--json", "-s=" + session, "run-code", arg],
                       cwd=work, capture_output=True, text=True)
    print(f"exit={p.returncode} wall={time.monotonic() - start:.1f}s stdout={len(p.stdout)}B stderr={len(p.stderr)}B")
    reply = json.loads(p.stdout)
    print("reply keys", list(reply), "isError", reply.get("isError"), reply.get("error"))
    if "result" in reply:
        result = json.loads(reply["result"])
        print("totalMs", result["totalMs"], "contexts left", result["daemonContexts"])
        for row in result["results"]:
            print(json.dumps(row))
finally:
    fx.terminate()
    fx.wait(timeout=120)
    print("fixture stopped", fx.returncode)
```

### `limits.py`

```python
"""Usage: python3 -I limits.py <workdir> <session> <case>...

Each case is one `playwright-cli run-code` call against self-made pages. Prints
exit code, wall time, output sizes and the start of stdout. Run under srvenv.sh.
"""
import os
import subprocess
import sys
import time

here = os.path.dirname(os.path.abspath(__file__))
work, session = sys.argv[1], sys.argv[2]

NEW = "const c = await page.context().browser().newContext({hasTouch: true}); const p = await c.newPage();"
TIMED = """const t = async (label, f) => { const s = Date.now(); try { await f(); return [label, "ok", Date.now() - s] }
  catch (e) { return [label, e.message.split("\\n")[0], Date.now() - s] } };"""
HANG = "await p.route('https://hang.invalid/**', () => {});"

CASES = {
    "defaults-new": "async page => { %s %s %s const out = []; await p.setContent('<p>x</p>');"
    " out.push(await t('click', () => p.locator('#none').click()));"
    " out.push(await t('waitForFunction', () => p.waitForFunction(() => false)));"
    " out.push(await t('goto', () => p.goto('https://hang.invalid/a')));"
    " await c.close(); return out }" % (NEW, TIMED, HANG),
    "defaults-daemon": "async page => { const p = page; %s %s const out = []; await p.setContent('<p>x</p>');"
    " out.push(await t('click', () => p.locator('#none').click()));"
    " out.push(await t('waitForFunction', () => p.waitForFunction(() => false)));"
    " out.push(await t('goto', () => p.goto('https://hang.invalid/a')));"
    " await p.unrouteAll({behavior: 'ignoreErrors'}); await p.goto('about:blank'); return out }" % (TIMED, HANG),
    "long": "async page => { %s const s = Date.now(); await p.setContent('<p>x</p>'); let n = 0;"
    " for (let i = 0; i < 30; i++) { try { await p.locator('#none').click({timeout: 20000}) } catch { n++ } }"
    " await c.close(); return {timeouts: n, ms: Date.now() - s} }" % NEW,
    "result-1m": "async page => 'x'.repeat(1e6)",
    "result-50m": "async page => 'x'.repeat(5e7)",
    "no-return": "async page => {}",
    "object": "async page => ({a: 1, f: () => 1, u: undefined})",
    "throw": "async page => { const done = ['state-1 ok']; throw new Error('state-2 failed\\nsecond line ' + done) }",
    "syntax": "async page => { const = }",
    "unhandled": "async page => { Promise.reject(new Error('stray rejection')); await page.waitForTimeout(3000); return 'finished' }",
    "dialog-daemon": "async page => { await page.setContent('<button onclick=\"alert(1)\">b</button>');"
    " await page.click('button', {timeout: 3000}).catch(() => {}); await page.waitForTimeout(3000); return 'finished' }",
    "dialog-new": "async page => { %s await p.setContent('<button onclick=\"alert(1)\">b</button>');"
    " await p.click('button'); await p.waitForTimeout(1000); await c.close(); return 'finished' }" % NEW,
    "sandbox": "async page => { const has = {require: typeof require, process: typeof process, fetch: typeof fetch,"
    " Buffer: typeof Buffer, setTimeout: typeof setTimeout};"
    " try { await import('fs'); has.import = 'ok' } catch (e) { has.import = e.message.split('\\n')[0] } return has }",
    "leak": "async page => { %s return page.context().browser().contexts().length }" % NEW,
    "count": "async page => page.context().browser().contexts().length",
}


def run(label, args):
    start = time.monotonic()
    p = subprocess.run(["playwright-cli", *args], cwd=work, capture_output=True, text=True)
    print(f"== {label}: exit={p.returncode} wall={time.monotonic() - start:.1f}s "
          f"stdout={len(p.stdout)}B stderr={len(p.stderr)}B")
    print(p.stdout[:700].rstrip())
    if p.stderr:
        print("STDERR", p.stderr[:400])
    sys.stdout.flush()


for case in sys.argv[3:]:
    code = CASES.get(case)
    if case == "not-open":
        run(case, ["--json", "-s=" + session + "-none", "run-code", "async page => 1"])
    elif case == "text-error":
        run(case, ["-s=" + session, "run-code", CASES["throw"]])
    elif case.startswith("file-outside"):
        path = os.path.join(here, "outside.js")
        with open(path, "w") as out:
            out.write("async page => 'read from outside the workspace'")
        run(case, ["--json", "-s=" + session, "run-code", "--filename=" + path])
    elif case == "argv-2m":
        try:
            run(case, ["--json", "-s=" + session, "run-code", "async page => 1 /*" + "x" * 2_000_000 + "*/"])
        except OSError as e:
            print("== argv-2m:", e)
    else:
        run(case, ["--json", "-s=" + session, "run-code", code])
```

### `life.py`

```python
"""Usage: python3 -I life.py <workdir> <session>

1. Does the code keep running when the playwright-cli client is killed?
2. Does the session's idle timeout close the browser during a long call?
Opens and closes its own sessions <session>-k and <session>-i. Run under srvenv.sh.
"""
import json
import os
import subprocess
import sys
import time

here = os.path.dirname(os.path.abspath(__file__))
work, session = sys.argv[1], sys.argv[2]


def cli(*args):
    start = time.monotonic()
    p = subprocess.run(["playwright-cli", *args], cwd=work, capture_output=True, text=True)
    print(f"{' '.join(args)[:60]!r}: exit={p.returncode} wall={time.monotonic() - start:.1f}s", flush=True)
    return p.stdout.strip()


kill, idle = session + "-k", session + "-i"
marker = os.path.join(here, "after-kill.png")
if os.path.exists(marker):
    os.remove(marker)
cli("-s=" + kill, "open", "about:blank")
try:
    code = "async page => { await page.waitForTimeout(8000); await page.screenshot({path: %s}) }" % json.dumps(marker)
    child = subprocess.Popen(["playwright-cli", "--json", "-s=" + kill, "run-code", code], cwd=work,
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    time.sleep(2)
    print("second call while the first runs:", cli("--json", "-s=" + kill, "run-code", "async page => 'second'"))
    child.kill()
    child.wait()
    print("client killed, marker exists now:", os.path.exists(marker))
    time.sleep(9)
    print("9s later, marker exists:", os.path.exists(marker))
finally:
    cli("-s=" + kill, "close")

cli("-s=" + idle, "open", "about:blank", "--idle-timeout=10000")
try:
    print(cli("--json", "-s=" + idle, "run-code",
              "async page => { for (let i = 0; i < 25; i++) await page.waitForTimeout(1000); return 'finished' }")[:300])
    print(cli("--json", "-s=" + idle, "run-code", "async page => 'next'")[:300])
finally:
    cli("-s=" + idle, "close")
```
