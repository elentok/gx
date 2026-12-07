# Can a gx command save a whole page with playwright-cli and check it?

Research for `usage-cost-watch-review-merge-cost/13`. Run on 2026-12-07, repo at `b146da488`,
`playwright-cli` 0.1.23 (`playwright-core` 1.65.0-alpha-2026-10-30), macOS, headless Chromium. The
page was the Epics page of the gx `mixed` fixture. A throwaway Go program drove every step.

## Answer

All three work by command.

| Question | Answer |
| --- | --- |
| Does `--raw run-code` print the whole saved page? | Yes, byte for byte, as one JSON string literal and a newline. |
| Can `run-code` screenshot one `data-mock-part` at a width into a file? | Yes. The command must wait for the layout after a resize. |
| Can the saved file be served to the same browser on a routed made-up URL? | Yes. The viewport screenshots matched the live page with 0 different pixels at 1280, 900 and 390. |

The save script is the weak part. It drops open menus, it only fits an app with `#root`, and one
saved file is right at one width only. See [Limits of the save script](#limits-of-the-save-script).

## Output of run-code

### Size and form

- The saved Epics page was 236,882 bytes (236,873 UTF-16 units) at 1280 wide. It was 336,006 bytes
  at 900 and 335,005 at 390.
- Stdout of `--raw` was 238,250 bytes. It is `JSON.stringify(<returned value>)` plus one newline.
  Stderr was empty.
- SHA-256 of the Go-decoded string was `b02a6796...ad62bc5`. The page computed the same hash and
  length from the string the script returned.
- The file held 5 `@font-face` rules, all 5 fonts as `data:font/woff2`, no other `url()` target,
  the one image as `data:image/png`, and no `<script`. The served copy loaded the same fonts as the
  live page.
- Source: `playwright-core/lib/coreBundle.js`. The `browser_run_code_unsafe` handler calls
  `JSON.stringify(result)`. `Response.serialize` keeps only the `Error`, `Result`, `Snapshot` and
  `WebMCP tools` sections in raw mode.

### Size limit

A page script returned strings of 1, 16, 48, 64, 96 and 128 MiB. Each one reached Go with the same
SHA-256 as in the page. The largest took 3.7 s and printed 201 MB. No truncation showed. The real
page is about 400 times smaller than the largest test.

One earlier probe passed a 75 MiB string back from `run-code` into `page.evaluate` as an argument.
The browser closed. A save command has no need to do that, because `route.fulfill` takes a file
path.

### How a Go caller decodes it

`testutil/gxfixture/fixturectl/open.go` runs `playwright-cli` but decodes nothing. It uses
`CombinedOutput`, which is risky for data because stderr would mix into the page.

Use `cmd.Output()` and the global `--json` flag:

```go
var out struct {
	IsError bool   `json:"isError"`
	Error   string `json:"error"`
	Result  string `json:"result"` // the JSON encoding of what the script returned
}
if err := json.Unmarshal(stdout, &out); err != nil { ... }
var html string
if err := json.Unmarshal([]byte(out.Result), &html); err != nil { ... }
```

`--json` keeps each section under its own key. With `--raw`, `json.Unmarshal(stdout, &html)` also
worked in every run, but an extra raw section (`Snapshot`, `WebMCP tools`) would follow the value
and break it. The `--json` form was checked on a short string and on a thrown error. The large and
whole-page runs used `--raw`.

Behaviour the caller must handle:

| Case | Exit | Stdout |
| --- | --- | --- |
| Script throws (`--raw`) | 1 | `### Error` and the message |
| Script throws (`--json`) | 1 | `{"isError": true, "error": "Error: boom"}` |
| Script returns nothing (`--raw`) | 0 | one empty line |
| Session not open | 1 | plain text "is not open", on stdout |
| Lone surrogate in the string | 0 | `\ud800`, which Go decodes to U+FFFD |

Non-ASCII text, an emoji, U+2028 and NUL came through unchanged. Source: `cli-client/program.js`
sets `process.exitCode = 1` when the result is an error. `Response.serialize` also replaces any
configured `secrets` value in the output (`redactSecrets`).

### Other interfaces

- `eval --filename=<file>` writes the result to a file. The file holds the same JSON string literal,
  with no newline, so the caller still decodes it.
- `screenshot <selector> --filename=<file>` also shoots one element into a file (390x3000 PNG in the
  test). It takes no width, so a `resize` call must come first.
- `--help` and the bundled `references/running-code.md` do not describe the output form. The
  source does.
- `playwright-cli` and `playwright-core` are Apache-2.0 and run locally (`package.json`). No
  provider terms govern this use.

## Part screenshots

`page.setViewportSize`, then `locator('[data-mock-part="x"]').screenshot({ path, scale: 'css' })`
wrote the PNG. `scale: 'css'` gives one image pixel per CSS pixel. The path may be absolute and
outside the workspace. A 3000 px tall element in an 800 px viewport was captured whole.

| Case | Result |
| --- | --- |
| `page-head` on the live page at 1280, 900, 390 | 968x48, 868x48, 358x96 |
| Part not visible at this width (the sidebar at 900 and 390) | fails after the timeout, "element is not visible" |
| Element with no size | same timeout error |
| Two elements with one name | fails at once, "strict mode violation" |
| Name that does not exist | `boundingBox` waits 30 s, then fails |
| Element with a size and no content | succeeds, a blank PNG |

So the command should check `locator.count()` first and set a short timeout. A blank part passes the
screenshot call, so someone or something must still look at the PNG.

**Wait after a resize.** On the live app, the header box read right after `setViewportSize(390)` was
101.3 px tall. Two animation frames later it was 95.8 px and stayed there. Wait for
`document.fonts.ready` and two `requestAnimationFrame` callbacks before reading or shooting.

## Serving the saved file

- One `run-code` call set `page.route('https://sandbox.invalid/page.html', ...)` with
  `route.fulfill({ path, contentType, headers })`, as `skills/gx-prototype/MOCK.md` shows. The route
  stayed for later, separate `goto` and `run-code` commands, until `page.unroute`.
- The file may sit outside the workspace.
- The served page had origin `https://sandbox.invalid`, 143 CSS rules, the same loaded fonts and no
  console error, under `sandbox allow-scripts; connect-src 'none'`.
- Saved and served at the same width, the viewport screenshots had 0 different pixels at 1280x800,
  900x800 and 390x800.

## Limits of the save script

`skills/gx-prototype/gx/save-route-to-html.js`, as run here.

- **Open menus are lost.** The gx gear menu renders outside `#root`. The script copies only `#root`,
  so the saved file had none of the 7 menu items. Dialogs and popovers that use a portal would be
  lost the same way (read from the code, only the menu was run).
- **One save is right at one width.** The file saved at 1280 and then shown at 390 kept the desktop
  sidebar (280 px) and squeezed the page to 78 px. The app picks its layout in JavaScript, and the
  script drops all scripts. Each state needs its own save at its own width.
- **The `<html>` attributes are lost.** The live page had `data-input` and a `style` with shell
  variables. The script writes a fixed `<html lang="en">`.
- **Another project's app fails.** With no `#root` element the script throws
  `Cannot read properties of null`.
- **Fonts and images in another build break.** On a made-up app with CSS in `/assets/`:
  `url(a.woff2)` was fetched from `/a.woff2`, and the 404 body was inlined as the font with no
  error. A `.ttf` font and a CSS background image stayed as external URLs.
- **Typed input values are lost.** The saved `<input>` had no value.

## What this means for the mock command

- The transport is fine. Run the page script, decode with `--json`, write the file from Go.
- Run every call from one fixed directory. A session belongs to the nearest directory with
  `.playwright/`, and all directories without one share a single space
  (`cli-client/registry.js`). The same `-s` name from a directory outside the repo said "not
  open". The gx fixture serves its own certificate, and the repo's `.playwright/cli.config.json`
  sets `ignoreHTTPSErrors`.
- Fix the save script rather than patching saved files: take portal content and `<html>`
  attributes, resolve each `url()` against its stylesheet, check `response.ok`, and let the project
  name its root element. For other projects the command should compare the live and served
  screenshots, which is cheap and catches these losses.

## Not probed

- Joining several saved states into one file with `data-mock-state` sections, as
  `skills/gx-prototype/UI.md` asks. The script returns a whole document per state, each with its own
  CSS. This needs a design choice.
- Headed mode, Firefox, WebKit and other `playwright-cli` versions.
- A project with its own dev server and no gx config.

The gx web UI already has `data-mock-part` attributes (`rg data-mock-part webui/src`), so the saved
Epics page carried parts such as `nav-buttons` and `list-card`.

## Probe commands

Variables used below:

```
REPO=<gx worktree at b146da488>
P=<empty scratch directory>
S=<browser session, the worktree directory name>
```

Setup. Run the fixture as a background shell call and wait for its JSON line.

```
cd $REPO && playwright-cli --version
cd $REPO && gx brief web-build
cd $REPO && go run ./testutil/gxfixture mixed > $P/fx.json
until [ -s $P/fx.json ]; do sleep 2; done
cd $REPO && go run ./testutil/gxfixture open mixed
```

`$P/go.mod` is `module probe` and `go 1.24`. Runs, from `$P`:

```
go run . save $REPO $S $P
go run . shot $REPO $S $P
go run . serve $REPO $S $P
LIVE_URL='<web_url>/#/epics' go run . roundtrip $REPO $S $P
SIZES='1 16 48 64 96 128' go run . big $REPO $S $P
cd $REPO && playwright-cli --raw -s=$S run-code --filename=$P/settle.js
cd $REPO && playwright-cli --json -s=$S run-code "async page => { throw new Error('boom') }"
cd $REPO && playwright-cli --raw -s=$S run-code --filename=$P/menu.js
bash $P/menu-save.sh $REPO $S $P/menu-saved.json
rg -o "Settings|Schedules|One-offs|Restart" $P/menu-saved.json
```

Another project, from `$P/other` (no `.playwright` directory above it):

```
playwright-cli -s=mockprobe-other open about:blank
playwright-cli --raw -s=mockprobe-other run-code --filename=$P/other/setup.js
playwright-cli --raw -s=mockprobe-other run-code --filename=$REPO/skills/gx-prototype/gx/save-route-to-html.js
playwright-cli --raw -s=mockprobe-other run-code --filename=$P/other/rename.js
playwright-cli --raw -s=mockprobe-other run-code --filename=$REPO/skills/gx-prototype/gx/save-route-to-html.js
playwright-cli --raw -s=mockprobe-other eval "() => 'a\"b' + String.fromCharCode(10) + 'é'" --filename=$P/other/eval.out
playwright-cli -s=mockprobe-other close
```

Cleanup:

```
cd $REPO && playwright-cli -s=$S close
cd $REPO && go run ./testutil/gxfixture stop <pid>
```

`$P/main.go`:

```go
// Probe: drive playwright-cli the way a gx command (a Go process) would.
// Usage: go run . <save|shot|serve|big|roundtrip> <repo> <session> <outdir>
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var repo, session, outdir string

// cli runs one playwright-cli command with stdout and stderr kept apart.
func cli(args ...string) (stdout, stderr []byte, code int) {
	cmd := exec.Command("playwright-cli", args...)
	cmd.Dir = repo
	cmd.WaitDelay = 5 * time.Second
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		code = -1
	}
	return o.Bytes(), e.Bytes(), code
}

func run(code string) ([]byte, []byte, int) {
	return cli("--raw", "-s="+session, "run-code", code)
}

func must(code string) []byte {
	o, e, c := run(code)
	if c != 0 {
		panic(fmt.Sprintf("exit %d: %.800s %.800s", c, o, e))
	}
	return o
}

func sha(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

const hashFn = `async h => {
  const b = new TextEncoder().encode(h);
  const d = await crypto.subtle.digest('SHA-256', b);
  window.__probe = { units: h.length, bytes: b.length, sha256: [...new Uint8Array(d)].map(x => x.toString(16).padStart(2, '0')).join('') };
}`

func readProbe() {
	o, _, c := cli("--raw", "-s="+session, "eval", "() => window.__probe")
	fmt.Printf("browser side (exit %d): %s\n", c, strings.Join(strings.Fields(string(o)), " "))
}

// decode reads the first JSON value of stdout and reports what follows it.
func decode(o []byte) string {
	dec := json.NewDecoder(bytes.NewReader(o))
	var s string
	if err := dec.Decode(&s); err != nil {
		panic(fmt.Sprintf("decode: %v: %.300s", err, o))
	}
	rest := o[dec.InputOffset():]
	var whole string
	err := json.Unmarshal(o, &whole)
	fmt.Printf("stdout bytes=%d first=%q last=%q\n", len(o), o[:min(30, len(o))], o[max(0, len(o)-30):])
	fmt.Printf("after first JSON value (len %d): %.40q\n", len(o)-int(dec.InputOffset()), rest)
	fmt.Printf("json.Unmarshal(whole stdout) err=%v same=%v\n", err, whole == s)
	fmt.Printf("go decoded: bytes=%d sha256=%s\n", len(s), sha([]byte(s)))
	return s
}

func save() {
	// Mark two parts on the live page, so the saved copy carries them.
	must(`async page => { await page.setViewportSize({ width: 1280, height: 800 }); await page.evaluate(() => {
	  document.querySelector('aside, [aria-label="Sidebar"]').setAttribute('data-mock-part', 'sidebar');
	  document.querySelector('h1').parentElement.parentElement.setAttribute('data-mock-part', 'page-head');
	}) }`)
	script, err := os.ReadFile(filepath.Join(repo, "skills/gx-prototype/gx/save-route-to-html.js"))
	check(err)
	wrapper := "async page => { const save = " + strings.TrimSpace(string(script)) + ";\n" +
		"const html = await save(page); await page.evaluate(" + hashFn + ", html); return html; }"
	file := filepath.Join(outdir, "wrapper.js")
	check(os.WriteFile(file, []byte(wrapper), 0o600))
	start := time.Now()
	o, e, c := cli("--raw", "-s="+session, "run-code", "--filename="+file)
	fmt.Printf("--raw exit=%d took=%s stderr=%q\n", c, time.Since(start).Round(time.Millisecond), e)
	html := decode(o)
	readProbe()
	check(os.WriteFile(filepath.Join(outdir, "saved.html"), []byte(html), 0o600))

	fmt.Printf("data:font/woff2=%d data-mock-inlined=%d <script=%d data-mock-part=%d @font-face=%d\n",
		strings.Count(html, "data:font/woff2"), strings.Count(html, "data-mock-inlined"),
		strings.Count(html, "<script"), strings.Count(html, "data-mock-part="), strings.Count(html, "@font-face"))
	kinds := map[string]int{}
	for _, m := range regexp.MustCompile(`url\((?:"|&quot;)?([^)]{0,30})`).FindAllStringSubmatch(html, -1) {
		k := m[1]
		if i := strings.IndexAny(k, ";,"); i > 0 {
			k = k[:i]
		}
		kinds[k]++
	}
	fmt.Println("url() targets:", js(kinds))
	for _, m := range regexp.MustCompile(`(?:src|href)="([^"]{0,40})`).FindAllStringSubmatch(html, 40) {
		if !strings.HasPrefix(m[1], "#") {
			fmt.Println("ref:", m[1])
		}
	}
	o2 := must(`async page => await page.evaluate(() => ({ sheets: [...document.styleSheets].map(s => ({ href: s.href, rules: (() => { try { return s.cssRules.length } catch (e) { return String(e) } })() })), fonts: [...document.fonts].map(f => f.family + ' ' + f.weight + ' ' + f.status) }))`)
	fmt.Println("live page:", string(o2))

	for _, flags := range [][]string{{"--json"}, {}} {
		args := append(append([]string{}, flags...), "-s="+session, "run-code", `async page => 'a"b<c>'`)
		o, _, c := cli(args...)
		fmt.Printf("flags=%v exit=%d stdout=%q\n", flags, c, o)
	}
	for name, code := range map[string]string{
		"throws":    `async page => { throw new Error('boom') }`,
		"undefined": `async page => {}`,
		"object":    `async page => ({ a: 1 })`,
		"unicode":   `async page => 'é 😀 ' + String.fromCharCode(0x2028, 0, 0xd800) + '|'`,
	} {
		o, e, c := run(code)
		fmt.Printf("%s: exit=%d stdout=%.300q stderr=%q\n", name, c, o, e)
		if name == "unicode" {
			var s string
			check(json.Unmarshal(o, &s))
			fmt.Printf("unicode decoded=%+q\n", s)
		}
	}
	// The form fixturectl uses: CombinedOutput.
	cmd := exec.Command("playwright-cli", "--raw", "-s="+session, "run-code", `async page => 'x'`)
	cmd.Dir = repo
	co, err := cmd.CombinedOutput()
	fmt.Printf("CombinedOutput err=%v out=%q\n", err, co)
}

func pngSize(path string) (image.Config, int) {
	f, err := os.Open(path)
	check(err)
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	check(err)
	st, err := f.Stat()
	check(err)
	return cfg, int(st.Size())
}

func shoot(tag string, width int, part string) {
	path := filepath.Join(outdir, fmt.Sprintf("%s-%s-%d.png", tag, part, width))
	code := fmt.Sprintf(`async page => { await page.setViewportSize({ width: %d, height: 800 }); await page.evaluate(() => document.fonts.ready.then(() => 1));
	  const el = page.locator(%s); const box = await el.boundingBox();
	  await el.screenshot({ path: %s, scale: 'css', animations: 'disabled', caret: 'hide', timeout: 5000 });
	  return JSON.stringify({ box, inner: await page.evaluate(() => [innerWidth, devicePixelRatio]) }) }`,
		width, js(`[data-mock-part="`+part+`"]`), js(path))
	o, e, c := run(code)
	if c != 0 {
		fmt.Printf("%s %s @%d: exit=%d out=%.600q err=%q\n", tag, part, width, c, o, e)
		return
	}
	var s string
	check(json.Unmarshal(o, &s))
	cfg, n := pngSize(path)
	fmt.Printf("%s %s @%d: png=%dx%d (%d bytes) %s\n", tag, part, width, cfg.Width, cfg.Height, n, s)
}

func shot() {
	for _, w := range []int{1280, 900, 390} {
		shoot("live", w, "page-head")
		shoot("live", w, "sidebar")
	}
}

const mockURL = "https://sandbox.invalid/page.html"

func route(file string) {
	must(fmt.Sprintf(`async page => { await page.unroute(%[1]s); await page.route(%[1]s, route => route.fulfill({ path: %[2]s, contentType: 'text/html', headers: { 'content-security-policy': "sandbox allow-scripts; connect-src 'none'" } })) }`, js(mockURL), js(file)))
}

func diff(a, b string) {
	load := func(p string) image.Image {
		f, err := os.Open(p)
		check(err)
		defer f.Close()
		img, err := png.Decode(f)
		check(err)
		return img
	}
	x, y := load(filepath.Join(outdir, a)), load(filepath.Join(outdir, b))
	if x.Bounds() != y.Bounds() {
		fmt.Printf("diff %s %s: bounds %v vs %v\n", a, b, x.Bounds(), y.Bounds())
		return
	}
	n := 0
	for py := x.Bounds().Min.Y; py < x.Bounds().Max.Y; py++ {
		for px := x.Bounds().Min.X; px < x.Bounds().Max.X; px++ {
			r1, g1, b1, a1 := x.At(px, py).RGBA()
			r2, g2, b2, a2 := y.At(px, py).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				n++
			}
		}
	}
	fmt.Printf("diff %s %s: %d of %d pixels differ\n", a, b, n, x.Bounds().Dx()*x.Bounds().Dy())
}

func serve() {
	// The route is set by one command and used by later, separate commands.
	route(filepath.Join(outdir, "saved.html"))
	o, e, c := cli("--raw", "-s="+session, "goto", mockURL)
	fmt.Printf("goto exit=%d out=%.200q err=%q\n", c, o, e)
	o = must(`async page => await page.evaluate(async () => { await document.fonts.ready; return { url: location.href, origin: location.origin, rules: document.styleSheets[0].cssRules.length, fonts: [...document.fonts].map(f => f.family + ' ' + f.weight + ' ' + f.status), parts: [...document.querySelectorAll('[data-mock-part]')].map(e => e.dataset.mockPart + ' ' + Math.round(e.getBoundingClientRect().width) + 'x' + Math.round(e.getBoundingClientRect().height)) } })`)
	fmt.Println("served page:", string(o))
	for _, w := range []int{1280, 900, 390} {
		shoot("served", w, "page-head")
		shoot("served", w, "sidebar")
	}
	for _, p := range []string{"page-head-1280.png", "sidebar-1280.png", "page-head-900.png", "page-head-390.png"} {
		if _, err := os.Stat(filepath.Join(outdir, "live-"+p)); err == nil {
			if _, err := os.Stat(filepath.Join(outdir, "served-"+p)); err == nil {
				diff("live-"+p, "served-"+p)
			}
		}
	}
	o, _, c = cli("--raw", "-s="+session, "console", "error")
	fmt.Printf("console errors exit=%d: %.600s\n", c, o)

	// Failure and edge cases of one-part screenshots.
	edge := filepath.Join(outdir, "edge.html")
	check(os.WriteFile(edge, []byte(`<!doctype html><body style="margin:0"><div data-mock-part="tall" style="height:3000px;background:linear-gradient(red,blue)">t</div><div data-mock-part="empty"></div><div data-mock-part="twice">1</div><div data-mock-part="twice">2</div><div data-mock-part="blank" style="height:20px"></div>`), 0o600))
	route(edge)
	_, _, c = cli("--raw", "-s="+session, "goto", mockURL)
	fmt.Println("goto edge exit", c)
	for _, part := range []string{"tall", "empty", "twice", "blank", "missing"} {
		shoot("edge", 390, part)
	}
	// The plain CLI verb, for comparison.
	path := filepath.Join(outdir, "verb-tall.png")
	o, e, c = cli("--raw", "-s="+session, "screenshot", `[data-mock-part="tall"]`, "--filename="+path)
	fmt.Printf("screenshot verb exit=%d out=%.200q err=%q\n", c, o, e)
	cfg, _ := pngSize(path)
	fmt.Printf("screenshot verb png=%dx%d\n", cfg.Width, cfg.Height)
	must(fmt.Sprintf(`async page => { await page.unroute(%s) }`, js(mockURL)))
}

func big() {
	// SIZES is a list of string sizes in MiB. The string is hashed and returned by one page script.
	for _, f := range strings.Fields(os.Getenv("SIZES")) {
		var mib int
		fmt.Sscan(f, &mib)
		code := fmt.Sprintf(`async page => await page.evaluate(async n => { const html = '<"\nx'.repeat(n); await (%s)(html); return html }, %d)`, hashFn, mib<<20/4)
		start := time.Now()
		o, e, c := run(code)
		fmt.Printf("== %d MiB: exit=%d took=%s stdout=%d stderr=%.200q\n", mib, c, time.Since(start).Round(time.Millisecond), len(o), e)
		if c != 0 || len(o) == 0 || o[0] != '"' {
			fmt.Printf("head=%.600q\n", o)
			continue
		}
		var s string
		if err := json.Unmarshal(o, &s); err != nil {
			fmt.Printf("decode error: %v tail=%q\n", err, o[max(0, len(o)-80):])
			continue
		}
		fmt.Printf("go decoded: bytes=%d sha256=%s\n", len(s), sha([]byte(s)))
		readProbe()
	}
}

// roundtrip saves the live page at each width and compares viewport screenshots of live and served.
func roundtrip() {
	live := os.Getenv("LIVE_URL")
	script, err := os.ReadFile(filepath.Join(repo, "skills/gx-prototype/gx/save-route-to-html.js"))
	check(err)
	settle := `await page.evaluate(() => document.fonts.ready.then(() => new Promise(ok => requestAnimationFrame(() => requestAnimationFrame(ok)))));`
	snap := func(name string) {
		must(fmt.Sprintf(`async page => { %s await page.mouse.move(0, 0); await page.screenshot({ path: %s, scale: 'css', animations: 'disabled', caret: 'hide' }) }`, settle, js(filepath.Join(outdir, name))))
	}
	for _, w := range []int{1280, 900, 390} {
		must(fmt.Sprintf(`async page => { await page.setViewportSize({ width: %d, height: 800 }); await page.goto(%s); await page.getByRole('heading').first().waitFor(); %s }`, w, js(live), settle))
		snap(fmt.Sprintf("rt-live-%d.png", w))
		html := decode(must(strings.TrimSpace(string(script))))
		file := filepath.Join(outdir, fmt.Sprintf("saved-%d.html", w))
		check(os.WriteFile(file, []byte(html), 0o600))
		route(file)
		must(fmt.Sprintf(`async page => { await page.goto(%s); %s }`, js(mockURL), settle))
		snap(fmt.Sprintf("rt-served-%d.png", w))
		fmt.Printf("width %d: saved %d bytes\n", w, len(html))
		diff(fmt.Sprintf("rt-live-%d.png", w), fmt.Sprintf("rt-served-%d.png", w))
	}
	must(fmt.Sprintf(`async page => { await page.unroute(%s) }`, js(mockURL)))
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	repo, session, outdir = os.Args[2], os.Args[3], os.Args[4]
	map[string]func(){"save": save, "shot": shot, "serve": serve, "big": big, "roundtrip": roundtrip}[os.Args[1]]()
}
```

`$P/settle.js`:

```js
async page => {
  const el = page.locator('[data-mock-part="page-head"]');
  const log = [];
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 800 });
    const atOnce = (await el.boundingBox()).height;
    await page.evaluate(() => new Promise(ok => requestAnimationFrame(() => requestAnimationFrame(ok))));
    const twoFrames = (await el.boundingBox()).height;
    await page.waitForTimeout(1000);
    log.push({ width, atOnce, twoFrames, afterOneSecond: (await el.boundingBox()).height });
  }
  return log;
}
```

`$P/menu.js`:

```js
// Open the gear menu, then count what is outside #root, which the save script does not copy.
async page => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.getByRole('button', { name: 'Menu', exact: true }).click();
  await page.getByRole('menu').waitFor();
  return await page.evaluate(() => {
    const menu = document.querySelector('[role="menu"]');
    return { menuInsideRoot: document.getElementById('root').contains(menu), items: menu.querySelectorAll('[role="menuitem"]').length, htmlAttrs: [...document.documentElement.attributes].map(a => a.name + '=' + a.value) };
  });
}
```

`$P/menu-save.sh` (its `role="menu"` count is 3, all CSS selectors, the same as with the menu
closed; the `rg` for menu item names finds nothing):

```bash
#!/usr/bin/env bash
# Usage: menu-save.sh <repo> <session> <out>. Saves the page with the menu open and counts role="menu".
set -euo pipefail
cd "$1"
playwright-cli --raw -s="$2" run-code --filename="$1/skills/gx-prototype/gx/save-route-to-html.js" >"$3"
rg -o 'role=\\"menu\\"' "$3" | wc -l
```

`$P/other/setup.js`:

```js
// A made-up app of another project: no #root, CSS in a subdirectory, a ttf and a relative woff2 font.
async page => {
  const files = {
    '/': ['text/html', '<!doctype html><link rel="stylesheet" href="/assets/app.css"><main id="app"><input id="i"><canvas width="20" height="20"></canvas><p>x</p></main>'],
    '/assets/app.css': ['text/css', '@font-face{font-family:A;src:url(a.woff2)} @font-face{font-family:B;src:url(/assets/b.ttf)} p{font-family:A,B;background:url(bg.png)} @media (max-width:500px){p{color:red}}'],
  };
  const seen = [];
  await page.route('https://app.invalid/**', route => {
    const path = new URL(route.request().url()).pathname;
    seen.push(path);
    const hit = files[path];
    return hit ? route.fulfill({ contentType: hit[0], body: hit[1] }) : route.fulfill({ status: 404, contentType: 'text/plain', body: 'NOT-A-FONT' });
  });
  await page.goto('https://app.invalid/');
  await page.locator('#i').fill('typed');
  return seen;
}
```

`$P/other/rename.js`:

```js
async page => await page.evaluate(() => { document.getElementById('app').id = 'root'; return 'ok' })
```
