# Haiku with layout evidence test (Dec 8, 2026)

Question: gx:usage-cost-watch-verify-cost/22. Does Haiku 5.5 find look defects when it gets layout evidence with the screenshots, as `docs/research/screenshot-comparison.md` on trunk recommends (last changed in `92c543921`)? Repo state read: `47ffce33f`. Model `claude-haiku-5-5`, effort high. Each case ran twice per arm in a fresh session.

- **Arm a.** The whole mock image, the whole built image and the reviewer text.
- **Arm b.** Arm a plus a diff image, same-box crops and a Playwright text report of expected against actual.

## Scores

"Found" means the run named the right defect and place. A bare `fail` does not count. A "false alarm" is a `fail` on a control.

| | arm a | arm b |
| --- | --- | --- |
| Defect runs that found the defect | 6 of 8 | 6 of 8 |
| Defect runs that missed it | 2 of 8 | 2 of 8 |
| Control runs with a false alarm | 6 of 8 | 6 of 8 |
| `unchecked` verdicts | 0 of 16 | 0 of 16 |
| Cost, 16 runs | $0.035 | $0.070 |
| Mean time per run | 18 s | 34 s |

| case | state | commit | arm a | arm b | text report held the defect |
| --- | --- | --- | --- | --- | --- |
| d1 Hold popup out of the sidebar | `hold`, 1280x760 | `b522db0cb` | 2/2 | 2/2 | Yes, as a position: `panel` at x 8 in the mock, x 215 built |
| d2 extra filter on empty Follow-ups | `followups-empty-desktop`, 1280x480 | `f14b3f6a5` | 2/2 | 2/2 | Yes: extra `filters` part and `Project` button, gap 24 built 56 |
| d3 bold reason labels | `epic-close-duplicate-desktop`, 1280x960 | `f14b3f6a5` | 2/2 | 2/2 | Yes: font weight 500 in the mock, 600 built, on all four radios |
| d4 12 px gap, mock 4 px | same state | `d6e07018f` | 0/2 | 0/2 | Yes: "gap mock 4, built 12, 4 place(s)", the second of 13 gap lines |
| c1 accepted phone Hold state | `hold-phone`, 390x760 | `b522db0cb` | 2 pass | 2 pass | |
| c2 filter fixed | `followups-empty-desktop` | `d6e07018f` | 2 fail | 2 fail | |
| c3 gap and labels fixed | `epic-close-duplicate-desktop` | `8bb8f45c7` | 2 fail | 2 fail | |
| c4 end of the epic | same state | `d7d9ab3d3` | 2 fail | 2 fail | |

## What the runs show

- **The extra evidence did not change the defect score.** The whole-image pair with the reviewer text found d1, d2 and d3 in every run.
- **d4 was missed even with the number in front of the model.** No run named the gap between a batch card and its follow-up list. Both arm b runs reported shifted rows. One arm a run wrote that each group was about 8 px taller, which names the size but not the place. The d3 state holds the same 4 px against 12 px gap, and one arm b run there copied "4→12" in a list of example numbers without a place.
- **d4 is hard to see.** It sits on the page behind the dialog, under a dark backdrop.
- **The verdict word does not separate defects from controls.** Every defect run said `fail`, and so did 6 of 8 control runs in each arm.
- **The control failures are about real visible differences.** c2 runs reported an expand chevron on a sidebar row, "Working" against "Implementing" and a brighter back arrow. c3 and c4 runs reported a "NOT STARTED" label, a missing "open ·" on a row, count badges and a highlighted sidebar row. These come from fixture data or from app behaviour outside the fix. The reviewer got no deviation records, so it had no way to accept them. No control run claimed one of the four historical defects.
- **A defect is one line among many.** Reports on the dialog state list 5 to 12 findings.
- **Arm b did report one more real difference.** In d1 it named the "Spend limit" font size (16 px in the mock, 14 px built). It also reported DOM-only noise, such as a mock `radio` that the app draws as a `button`.
- **Against the earlier test.** "Haiku verify part test" found 1 of these 4 inside full verify parts at medium effort. Here the image pair alone found 3. The runs differ in effort, task size, captures and tool use, so this test cannot say which of those made the change.

## Cost and limits

- 32 counted runs cost $0.104. Four more runs cost $0.011 and were replaced (see below). Total $0.116, from the CLI's `total_cost_usd`.
- Input per run was 1.8K to 4.3K tokens in arm a and 2.7K to 14.6K in arm b.
- Claude weekly usage read 95% before and after.

## Evidence and how it was made

- **Captures.** The mock state and the app were captured by one Playwright test, at one image pixel per CSS pixel, with the app's viewport set to the size of the mock state. All 8 pairs have equal sizes. The mocks are the copies saved for the earlier reruns.
- **Diff.** A pixel counts as changed when a color channel differs by more than 3. Changed 16 px tiles are joined into boxes. The 6 largest boxes are cropped, mock left and built right, and the report says how many were left out (0 to 12).
- **Text report.** One script for all states. It reads every visible element and matches by `data-mock-part`, then role and name, then text. It lists missing and extra controls, font weight and size, gaps to the nearest element below, relations between named parts, and position and size. Equal gaps are grouped, and each section is capped at 20 lines.
- **Review runs.** `claude -p` with no tools, no settings, no memory and no MCP. The images and the report go in the first message. Order was shuffled with a fixed seed.
- **Isolation.** The historical code ran in new clones under the earlier test's `sandbox-exec` profile. No real ticket, branch or gx state was written.
- **A fault, fixed.** The first arm b runs for d1 and c1 were sent 3 old crop images each, left by an earlier diff setting. I deleted the old crops and ran those 4 again. Verdicts and scores were the same.

## What is weak

- Two runs per case and four defects, all picked from known failures.
- **I knew the defects when I wrote the report script.** It has no selector or rule for any of them. After seeing its first output I made 3 general changes: neighbours are compared only inside one layer, equal gaps are grouped, and the diff ignores color steps of 3 or less. Without the first two, the d4 gap line fell among 44 gap lines and past the 20 line cap.
- **The controls are not clean pages.** c2, c3 and c4 are taken as clean because they hold the fix. They still differ from the mock. No gx verify result on these exact captures says they pass.
- c3 and c4 are nearly the same page, so they are not two independent controls.
- The Hold popup has no fix commit that I found, so its control is the phone state, which shows no popup.
- The reviewer text asks for an overlay, crops and DOM numbers. Arm a had none, and said so in its reports. The text was used as written in both arms.
- The images were put in the message. A real verify agent opens files itself.
- I scored the 32 reports by hand, without a second reader.

## Probe commands

`SP` is a new scratch folder. `T21` is the harness of the earlier Haiku test, a sibling of `SP`, which holds the historical clones and the mock copies. `mksandbox.py` is printed in `research/usage-cost-watch-verify-cost-14-haiku-verify-part-test`. `insandbox.py` is below, because it changed since.

```sh
python3 -I $SP/setup.py        # clone the 5 commits, pnpm install
python3 -I $SP/capture.py      # 8 matched captures in $SP/ev/<case>
python3 -I $SP/evidence.py     # diff.png, crops, regions.txt, report.txt
gx usage refresh
python3 -I $SP/review.py 32    # 32 reviews in $SP/out
python3 -I $SP/stats.py
```

### insandbox.py (in T21)

```python
"""Usage: insandbox.py <run dir> <command...>  Run a command in the run's sandbox and env."""
import json, os, pathlib, sys

DROP = ("CLAUDECODE",)


def env_for(meta, model="claude-haiku-5-5"):
    env = {k: v for k, v in os.environ.items()
           if k not in DROP and not k.startswith(("HERDR_", "GX_", "XDG_", "CLAUDE_", "ANTHROPIC_", "KITTY_", "TMUX"))}
    env.update(
        XDG_DATA_HOME=meta["data"], XDG_STATE_HOME=meta["state"],
        npm_config_store_dir=str(pathlib.Path.home() / "Library/pnpm/store"),
        DISABLE_AUTOUPDATER="1",
        PLAYWRIGHT_MCP_SANDBOX="false",
        CLAUDE_CODE_SUBAGENT_MODEL=model,
        ANTHROPIC_DEFAULT_SONNET_MODEL=model,
        ANTHROPIC_DEFAULT_OPUS_MODEL=model,
    )
    return env


if __name__ == "__main__":
    rd = pathlib.Path(sys.argv[1]).resolve()
    meta = json.loads((rd / "meta.json").read_text())
    os.chdir(meta["wt"])
    os.execvpe("sandbox-exec", ["sandbox-exec", "-f", str(rd / "sandbox.sb")] + sys.argv[2:], env_for(meta))
```

### setup.py

```python
"""Clone the historical commits into t22/wt/<short> and install webui deps."""
import json, pathlib, subprocess

ROOT = pathlib.Path(__file__).resolve().parent
T21 = ROOT.parent / "t21/hk"
BARE = pathlib.Path.home() / "dev/gx/.bare"


def old(run):
    return json.loads((T21 / run / "meta.json").read_text())["wt"]


SOURCES = {
    "b522db0cb": old("rr-usage-non-subscription-impl-item-34-s1"),
    "f14b3f6a5": old("rr-optimize-triage-impl-item-83-s1"),
    "d6e07018f": old("rr-optimize-triage-impl-item-94a14-s1"),
    "8bb8f45c7": str(BARE),
    "d7d9ab3d3": str(BARE),
}


def run(*args, cwd=None):
    subprocess.run(args, cwd=cwd, check=True)


for sha, src in SOURCES.items():
    wt = ROOT / "wt" / sha
    if not wt.exists():
        run("git", "init", "-q", str(wt))
        full = subprocess.run(["git", "-C", str(src), "rev-parse", sha], capture_output=True, text=True, check=True).stdout.strip()
        run("git", "-C", str(wt), "fetch", "-q", "--depth=1", "file://" + str(src), full)
        run("git", "-C", str(wt), "checkout", "-q", "FETCH_HEAD")
    run("pnpm", "install", "--frozen-lockfile", "--prefer-offline", "--reporter=silent", cwd=wt / "webui")
    print("ready", sha, flush=True)
```

### zz-capture.e2e.ts

```ts
import { readFileSync, writeFileSync } from "node:fs"
import { expect, nav, openEpics, test } from "./fixture"
import type { Page } from "@playwright/test"

const CASE = process.env.T22_CASE!
const OUT = process.env.T22_OUT!
const MOCK = process.env.T22_MOCK!
const STATE = process.env.T22_STATE!
const shot = { scale: "css", animations: "disabled", caret: "hide" } as const

const settle = (page: Page) =>
  page.evaluate(async () => {
    await document.fonts.ready
    await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))
  })

// Generic: reads every visible element of the captured area. No selector or rule for any one state.
const measure = (arg: { state: string | null }) => {
  const root = arg.state ? document.querySelector(`[data-mock-state="${arg.state}"]`)! : document.body
  const r0 = root.getBoundingClientRect()
  const cs0 = getComputedStyle(root)
  const ox = arg.state ? r0.left + parseFloat(cs0.borderLeftWidth) : 0
  const oy = arg.state ? r0.top + parseFloat(cs0.borderTopWidth) : 0
  const W = arg.state ? (root as HTMLElement).clientWidth : innerWidth
  const H = arg.state ? (root as HTMLElement).clientHeight : innerHeight
  const roles: Record<string, string> = {
    BUTTON: "button", A: "link", SELECT: "combobox", TEXTAREA: "textbox", INPUT: "textbox",
    H1: "heading", H2: "heading", H3: "heading", H4: "heading",
  }
  const clean = (s: string) => s.replace(/\s+/g, " ").trim()
  const out: any[] = []
  const layers: HTMLElement[] = []
  for (const el of Array.from(root.querySelectorAll<HTMLElement>("*"))) {
    if (!el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue
    const r = el.getBoundingClientRect()
    const x = r.left - ox, y = r.top - oy
    if (r.width < 3 || r.height < 3 || x >= W || y >= H || x + r.width <= 0 || y + r.height <= 0) continue
    const cs = getComputedStyle(el)
    const type = el.getAttribute("type")
    const role = el.getAttribute("role") ?? (el.tagName === "INPUT" && (type === "radio" || type === "checkbox") ? type : roles[el.tagName])
    const text = clean(Array.from(el.childNodes).filter((n) => n.nodeType === 3).map((n) => n.textContent).join(" "))
    const label = (el as HTMLInputElement).labels?.[0]?.innerText
    const name = clean(el.getAttribute("aria-label") || label || el.innerText || el.getAttribute("placeholder") || el.getAttribute("title") || "").slice(0, 50)
    const boxed = parseFloat(cs.borderTopWidth) > 0 || cs.boxShadow !== "none" || cs.backgroundColor !== "rgba(0, 0, 0, 0)"
    const part = el.getAttribute("data-mock-part")
    if (!part && !role && !text && !boxed) continue
    // Neighbours are compared only inside one layer, so a dialog is not "above" the page behind it.
    let up: HTMLElement | null = el
    while (up && up !== root && up.getAttribute("role") !== "dialog" && !["fixed", "absolute"].includes(getComputedStyle(up).position))
      up = up.parentElement
    if (up && !layers.includes(up)) layers.push(up)
    out.push({
      layer: up ? layers.indexOf(up) : -1,
      part, role: role ?? null, text: text.slice(0, 50), name, boxed,
      x: +x.toFixed(2), y: +y.toFixed(2), w: +r.width.toFixed(2), h: +r.height.toFixed(2),
      weight: cs.fontWeight, size: parseFloat(cs.fontSize),
    })
  }
  return { width: W, height: H, elements: out }
}

const closeDuplicate = async (page: Page) => {
  await page.evaluate(() => (window.location.hash = "#/e/gx:ready-follow-ups"))
  const line = page.locator('li[data-follow-up$="1039"]').first()
  await line.getByRole("button", { name: "Close", exact: true }).click()
  const dialog = page.getByRole("dialog", { name: "Close follow-up" })
  await dialog.getByRole("radio", { name: "Duplicate" }).click()
  await expect(dialog.getByTestId("kept-picker").getByRole("button").first()).toBeVisible()
}

test("capture", async ({ page, start }) => {
  const mock = await page.context().newPage()
  const phone = STATE.endsWith("-phone")
  await mock.setViewportSize(phone ? { width: 390, height: 844 } : { width: 1280, height: 900 })
  await mock.route("http://mock.test/m.html", (r) => r.fulfill({ body: readFileSync(MOCK), contentType: "text/html; charset=utf-8" }))
  await mock.goto("http://mock.test/m.html")
  await settle(mock)
  // The mock page puts a hand-written state in a padded scroll box, so widen the window until the box holds all of it.
  const short = await mock.locator(`[data-mock-state="${STATE}"]`).evaluate((el) => (el as HTMLElement).offsetWidth - el.parentElement!.clientWidth)
  if (short > 0) {
    const size = mock.viewportSize()!
    await mock.setViewportSize({ width: size.width + short, height: size.height })
    await settle(mock)
  }
  const box = await mock.locator(`[data-mock-state="${STATE}"]`).evaluate((el) => {
    const r = el.getBoundingClientRect(), cs = getComputedStyle(el)
    return {
      x: r.left + scrollX + parseFloat(cs.borderLeftWidth), y: r.top + scrollY + parseFloat(cs.borderTopWidth),
      width: (el as HTMLElement).clientWidth, height: (el as HTMLElement).clientHeight,
    }
  })
  await mock.screenshot({ ...shot, fullPage: true, clip: box, path: `${OUT}/mock.png` })
  const mockData = await mock.evaluate(measure, { state: STATE })
  await mock.close()

  await page.setViewportSize({ width: box.width, height: box.height })
  if (CASE === "hold") {
    await start("spend-limit", { shape: "hold" })
    if (phone) await page.getByRole("button", nav("Show sidebar")).click()
    await openEpics(page)
    await expect(page.getByText("Claude spend limit reached").first()).toBeVisible()
    if (!phone) {
      await page.getByRole("button", nav("Usage limits")).click()
      await expect(page.getByText("Spend limit", { exact: true }).first()).toBeVisible()
    }
  } else if (CASE === "empty") {
    await start("judge", { shape: "empty" })
    await page.evaluate(() => (window.location.hash = "#/follow-ups"))
    await expect(page.getByText("No follow-ups yet.")).toBeVisible()
  } else {
    await start("judge", { shape: "board" })
    await closeDuplicate(page)
  }
  await page.mouse.move(box.width - 1, box.height - 1)
  await page.waitForTimeout(1500)
  await settle(page)
  await page.screenshot({ ...shot, path: `${OUT}/built.png` })
  const builtData = await page.evaluate(measure, { state: null })
  writeFileSync(`${OUT}/measure.json`, JSON.stringify({ state: STATE, viewport: box, mock: mockData, built: builtData }))
})
```

### capture.py

```python
"""Usage: capture.py [case id...]  Capture mock and built for each case, inside the sandbox."""
import json, pathlib, shutil, subprocess, sys

ROOT = pathlib.Path(__file__).resolve().parent
T21 = ROOT.parent / "t21"
HK = T21 / "hk"
JUDGE = HK / "rr-optimize-triage-impl-item-94a14-s1/data/gx/tickets/gx/optimize-triage/mocks/16-judge-web-mock.html"
TRAY = HK / "rr-usage-non-subscription-impl-item-34-s1/data/gx/tickets/gx/usage-non-subscription/mocks/10-tray-and-banner-mock.html"
CASES = {  # id: (commit, flow, mock, state)
    "d1": ("b522db0cb", "hold", TRAY, "hold"),
    "c1": ("b522db0cb", "hold", TRAY, "hold-phone"),
    "d2": ("f14b3f6a5", "empty", JUDGE, "followups-empty-desktop"),
    "c2": ("d6e07018f", "empty", JUDGE, "followups-empty-desktop"),
    "d3": ("f14b3f6a5", "dup", JUDGE, "epic-close-duplicate-desktop"),
    "d4": ("d6e07018f", "dup", JUDGE, "epic-close-duplicate-desktop"),
    "c3": ("8bb8f45c7", "dup", JUDGE, "epic-close-duplicate-desktop"),
    "c4": ("d7d9ab3d3", "dup", JUDGE, "epic-close-duplicate-desktop"),
}

for cid in sys.argv[1:] or CASES:
    sha, flow, mock, state = CASES[cid]
    wt = ROOT / "wt" / sha
    run = ROOT / "run" / sha
    for d in ("data", "state"):
        (run / d).mkdir(parents=True, exist_ok=True)
    out = ROOT / "ev" / cid
    out.mkdir(parents=True, exist_ok=True)
    # The sandbox profile allows writes under /private/tmp, which holds the worktree and out dirs.
    (run / "meta.json").write_text(json.dumps({"wt": str(wt / "webui"), "data": str(run / "data"), "state": str(run / "state")}))
    subprocess.run([sys.executable, "-I", str(T21 / "mksandbox.py"), str(run)], check=True)
    shutil.copy(ROOT / "zz-capture.e2e.ts", wt / "webui/e2e/zz-capture.e2e.ts")
    shutil.copy(mock, out / "mock.html")
    env = ["env", f"T22_CASE={flow}", f"T22_OUT={out}", f"T22_MOCK={out / 'mock.html'}", f"T22_STATE={state}"]
    r = subprocess.run([sys.executable, "-I", str(T21 / "insandbox.py"), str(run)] + env +
                       ["pnpm", "exec", "playwright", "test", "-c", "e2e/playwright.config.ts", "zz-capture", "--workers=1"],
                       capture_output=True, text=True)
    (out / "capture.log").write_text(r.stdout + r.stderr)
    print(cid, sha, state, "ok" if r.returncode == 0 else "FAILED", flush=True)
```

### regions/main.go

```go
// regions writes diff.png and crop-N.png (mock left, built right) for the changed regions.
// Usage: regions <case dir holding mock.png and built.png>
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
)

const tile, join, pad, maxCrops, gutter = 16, 8, 12, 6, 10

func load(path string) *image.NRGBA {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	im, err := png.Decode(f)
	if err != nil {
		panic(err)
	}
	out := image.NewNRGBA(image.Rect(0, 0, im.Bounds().Dx(), im.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), im, im.Bounds().Min, draw.Src)
	return out
}

func save(path string, im image.Image) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, im); err != nil {
		panic(err)
	}
}

// A colour step this small is a backdrop tint, which would otherwise join the whole page into one region.
const tolerance = 3

func delta(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }

type region struct {
	box     image.Rectangle
	changed int
}

func main() {
	dir := os.Args[1]
	mock, built := load(filepath.Join(dir, "mock.png")), load(filepath.Join(dir, "built.png"))
	if mock.Bounds() != built.Bounds() {
		fmt.Printf("sizes differ: mock %v built %v\n", mock.Bounds().Size(), built.Bounds().Size())
		os.Exit(1)
	}
	w, h := mock.Bounds().Dx(), mock.Bounds().Dy()
	diff := image.NewNRGBA(image.Rect(0, 0, w, h))
	tiles := map[image.Point]int{}
	total := 0
	for y := range h {
		for x := range w {
			a, b := mock.NRGBAAt(x, y), built.NRGBAAt(x, y)
			if max(delta(a.R, b.R), delta(a.G, b.G), delta(a.B, b.B)) > tolerance {
				total++
				tiles[image.Pt(x/tile, y/tile)]++
				diff.SetNRGBA(x, y, color.NRGBA{R: 255, B: 100, A: 255})
				continue
			}
			shade := 170 + uint8((int(a.R)+int(a.G)+int(a.B))/9)
			diff.SetNRGBA(x, y, color.NRGBA{R: shade, G: shade, B: shade, A: 255})
		}
	}
	save(filepath.Join(dir, "diff.png"), diff)

	var regions []region
	seen := map[image.Point]bool{}
	for ty := 0; ty*tile < h; ty++ {
		for tx := 0; tx*tile < w; tx++ {
			p := image.Pt(tx, ty)
			if tiles[p] == 0 || seen[p] {
				continue
			}
			seen[p] = true
			r := region{box: image.Rect(tx, ty, tx+1, ty+1)}
			for queue := []image.Point{p}; len(queue) > 0; {
				q := queue[0]
				queue = queue[1:]
				r.changed += tiles[q]
				r.box = r.box.Union(image.Rect(q.X, q.Y, q.X+1, q.Y+1))
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						n := q.Add(image.Pt(dx, dy))
						if tiles[n] > 0 && !seen[n] {
							seen[n] = true
							queue = append(queue, n)
						}
					}
				}
			}
			r.box = image.Rect(r.box.Min.X*tile, r.box.Min.Y*tile, r.box.Max.X*tile, r.box.Max.Y*tile)
			regions = append(regions, r)
		}
	}
	for merged := true; merged; {
		merged = false
	scan:
		for i := range regions {
			for j := i + 1; j < len(regions); j++ {
				if regions[i].box.Inset(-join).Overlaps(regions[j].box) {
					regions[i] = region{regions[i].box.Union(regions[j].box), regions[i].changed + regions[j].changed}
					regions = slices.Delete(regions, j, j+1)
					merged = true
					break scan
				}
			}
		}
	}
	slices.SortFunc(regions, func(a, b region) int { return b.changed - a.changed })
	fmt.Printf("changed pixels: %.2f%% of %dx%d. regions: %d, cropped: %d, omitted: %d\n",
		100*float64(total)/float64(w*h), w, h, len(regions), min(len(regions), maxCrops), max(0, len(regions)-maxCrops))
	for i, r := range regions[:min(len(regions), maxCrops)] {
		box := r.box.Inset(-pad).Intersect(mock.Bounds())
		scale := 2
		if box.Dx() > 600 || box.Dy() > 600 {
			scale = 1
		}
		bw, bh := box.Dx()*scale, box.Dy()*scale
		out := image.NewNRGBA(image.Rect(0, 0, 2*bw+gutter, bh))
		draw.Draw(out, out.Bounds(), image.NewUniform(color.NRGBA{R: 255, B: 255, A: 255}), image.Point{}, draw.Src)
		for y := range bh {
			for x := range bw {
				p := image.Pt(box.Min.X+x/scale, box.Min.Y+y/scale)
				out.SetNRGBA(x, y, mock.NRGBAAt(p.X, p.Y))
				out.SetNRGBA(bw+gutter+x, y, built.NRGBAAt(p.X, p.Y))
			}
		}
		save(filepath.Join(dir, fmt.Sprintf("crop-%d.png", i+1)), out)
		fmt.Printf("crop %d: x %d-%d, y %d-%d, %dx scale, %d changed pixels\n",
			i+1, box.Min.X, box.Max.X, box.Min.Y, box.Max.Y, scale, r.changed)
	}
}
```

### report.py

```python
"""Usage: report.py <case dir...>  Write report.txt (expected vs actual) from measure.json. Generic."""
import collections, json, pathlib, sys

CAP = 20


def label(e):
    if e["part"]:
        return f"part '{e['part']}'"
    name = e["name"] or e["text"] or "(no text)"
    return f"{e['role'] or ('box' if e['boxed'] else 'text')} '{name[:40]}'"


def keys(e):
    """Match keys, strongest first."""
    if e["part"]:
        yield ("part", e["part"])
        return
    if e["role"] and e["name"]:
        yield ("role", e["role"], e["name"])
    if e["text"]:
        yield ("text", e["text"])
    if e["boxed"] and e["name"]:
        yield ("box", e["name"])
    if e["role"] and e["name"]:
        yield ("name", e["name"])
    if e["text"]:
        yield ("name", e["text"])


def match(mock, built):
    pairs, used_m, used_b = [], set(), set()
    for kind in ("part", "role", "text", "box", "name"):
        index = collections.defaultdict(list)
        for j, e in enumerate(built):
            if j not in used_b:
                for k in keys(e):
                    if k[0] == kind:
                        index[k].append(j)
        for i, e in enumerate(mock):
            if i in used_m:
                continue
            for k in keys(e):
                if k[0] != kind:
                    continue
                free = [j for j in index[k] if j not in used_b]
                if free:
                    j = min(free, key=lambda j: abs(built[j]["x"] - e["x"]) + abs(built[j]["y"] - e["y"]))
                    pairs.append((i, j))
                    used_m.add(i)
                    used_b.add(j)
    return pairs, used_m, used_b


def inside(a, b):
    return a["x"] >= b["x"] - 1 and a["y"] >= b["y"] - 1 and a["x"] + a["w"] <= b["x"] + b["w"] + 1 and a["y"] + a["h"] <= b["y"] + b["h"] + 1


def overlap(a, b):
    return a["x"] < b["x"] + b["w"] - 1 and b["x"] < a["x"] + a["w"] - 1 and a["y"] < b["y"] + b["h"] - 1 and b["y"] < a["y"] + a["h"] - 1


def relation(a, b):
    return "inside" if inside(a, b) else "holds" if inside(b, a) else "crosses the edge of" if overlap(a, b) else "apart from"


def below(els, i):
    """The nearest element under els[i] that shares some of its width."""
    a, best = els[i], None
    for j, b in enumerate(els):
        gap = b["y"] - (a["y"] + a["h"])
        if j == i or b["layer"] != a["layer"] or gap < -0.5 or gap > 48:
            continue
        if min(a["x"] + a["w"], b["x"] + b["w"]) - max(a["x"], b["x"]) < 8:
            continue
        # Prefer the closest, then the outermost box.
        rank = (round(gap), -b["w"] * b["h"])
        if best is None or rank < best[0]:
            best = (rank, j, gap)
    return best


def section(out, title, lines):
    out.append(f"\n## {title} ({len(lines)})")
    out.extend(lines[:CAP] or ["none"])
    if len(lines) > CAP:
        out.append(f"... {len(lines) - CAP} more omitted")


def report(d):
    data = json.loads((d / "measure.json").read_text())
    mock, built = data["mock"]["elements"], data["built"]["elements"]
    pairs, used_m, used_b = match(mock, built)
    to_built = dict(pairs)
    out = [f"state {data['state']}, area {data['mock']['width']}x{data['mock']['height']} CSS px. "
           "Values are CSS px from the top left of the capture. Elements are matched by data-mock-part, then role and name, then text."]

    def controls(els, used):
        found = [e for i, e in enumerate(els) if i not in used and (e["role"] or e["part"])]
        return [f"{label(e)} at x {e['x']:.0f} y {e['y']:.0f}, {e['w']:.0f}x{e['h']:.0f}" for e in found]

    section(out, "Controls and parts in the mock but not matched in built", controls(mock, used_m))
    section(out, "Controls and parts in built but not matched in the mock", controls(built, used_b))

    type_lines = []
    for i, j in pairs:
        a, b = mock[i], built[j]
        if not (a["text"] or a["role"]):
            continue
        diff = []
        if a["weight"] != b["weight"]:
            diff.append(f"font weight mock {a['weight']}, built {b['weight']}")
        if abs(a["size"] - b["size"]) > 0.5:
            diff.append(f"font size mock {a['size']}, built {b['size']}")
        if diff:
            type_lines.append(f"{label(a)}: {'; '.join(diff)}")
    section(out, "Font differences", type_lines)

    gaps = []
    for i, j in pairs:
        m = below(mock, i)
        if not m or m[1] not in to_built:
            continue
        a, b, c = mock[i], built[j], built[to_built[m[1]]]
        actual = c["y"] - (b["y"] + b["h"])
        # A negative gap means the two are no longer one above the other: the position list covers that.
        if actual > -0.5 and abs(actual - m[2]) > 1.5:
            gaps.append(((round(m[2]), round(actual)), a["w"] * a["h"], f"under {label(a)}, above {label(mock[m[1]])}"))
    found = collections.defaultdict(list)
    for key, area, where in sorted(gaps, key=lambda g: -g[1]):
        found[key].append(where)
    section(out, "Vertical gap differences between neighbours",
            [f"gap mock {m}, built {b}, {len(w)} place(s): {'; '.join(w[:3])}" for (m, b), w in sorted(found.items(), key=lambda f: -len(f[1]))])

    parts = [(i, j) for i, j in pairs if mock[i]["part"]]
    rel = []
    for n, (i, j) in enumerate(parts):
        for k, l in parts[n + 1:]:
            before, after = relation(mock[i], mock[k]), relation(built[j], built[l])
            if before != after:
                a, c = built[j], built[l]
                rel.append(f"{label(mock[i])} is {before} {label(mock[k])} in the mock, {after} it in built "
                           f"(left minus left: mock {mock[i]['x'] - mock[k]['x']:.0f}, built {a['x'] - c['x']:.0f})")
    section(out, "Relations between named parts that differ", rel)

    moved = []
    for i, j in pairs:
        a, b = mock[i], built[j]
        delta = tuple(round(b[k] - a[k]) for k in ("x", "y", "w", "h"))
        if max(map(abs, delta)) > 2:
            moved.append((delta, a, b))
    groups = collections.Counter(d for d, _, _ in moved)
    lines = [f"{n} elements all changed by dx {d[0]} dy {d[1]} dw {d[2]} dh {d[3]}, for example {label(next(a for x, a, _ in moved if x == d))}"
             for d, n in groups.most_common() if n >= 4]
    rest = sorted((m for m in moved if groups[m[0]] < 4), key=lambda m: (not m[1]["part"], -max(map(abs, m[0]))))
    lines += [f"{label(a)}: mock x {a['x']:.0f} y {a['y']:.0f} {a['w']:.0f}x{a['h']:.0f}, built x {b['x']:.0f} y {b['y']:.0f} {b['w']:.0f}x{b['h']:.0f}"
              for _, a, b in rest]
    section(out, "Position and size differences", lines)
    (d / "report.txt").write_text("\n".join(out) + "\n")
    return len(out)


for arg in sys.argv[1:]:
    print(arg, report(pathlib.Path(arg)))
```

### evidence.py

```python
"""Make the diff, crops and text report for every captured case."""
import pathlib, subprocess, sys

ROOT = pathlib.Path(__file__).resolve().parent
dirs = sorted(d for d in (ROOT / "ev").iterdir() if (d / "measure.json").exists())
for d in dirs:
    for old in d.glob("crop-*.png"):  # a run with fewer regions must not leave older crops behind
        old.unlink()
    r = subprocess.run(["go", "run", str(ROOT / "regions/main.go"), str(d)], capture_output=True, text=True)
    if r.returncode:
        sys.exit(r.stdout + r.stderr)
    (d / "regions.txt").write_text(r.stdout)
    print(d.name, r.stdout.splitlines()[0])
subprocess.run([sys.executable, "-I", str(ROOT / "report.py")] + [str(d) for d in dirs], check=True)
```

### review.py

```python
"""Run every case twice per arm: fresh Haiku session, no tools, images inline. Resumable."""
import base64, json, os, pathlib, random, subprocess, sys

ROOT = pathlib.Path(__file__).resolve().parent
OUT = ROOT / "out"
CWD = ROOT / "empty"
MODEL = "claude-haiku-5-5"
SPEND_CAP = 2.0
REVIEWER = (
    "Confirm the state, viewport, scroll and interaction. Open the mock and built whole-state images at the same "
    "scale. Check for missing or extra controls and look at position relative to nearby elements. Use the colored "
    "overlay to find regions. Open the same padded crop on both original images to identify what changed. Check "
    "placement, spacing, type and content. Use the supplied DOM measurements for numeric claims. If a region is "
    "sample wording or covered by a documented deviation, name the element and decision. Scan the whole state for "
    "changes outside the highlighted boxes. Record each finding as state, element, expected, actual and evidence. "
    "Use `unchecked` with the reason when the required visual evidence is unavailable. A pass needs a reviewed "
    "state and an explanation for any reported candidate differences."
)
STATES = {
    "hold": "Epics page with the Claude spend limit reached and the usage popup open",
    "hold-phone": "Epics page on a phone with the Claude spend limit reached, sidebar closed",
    "followups-empty-desktop": "Follow-ups page when no follow-up exists",
    "epic-close-duplicate-desktop": "an epic page after pressing Close on a follow-up line and picking Duplicate in the dialog",
}


def image(path):
    return {"type": "image", "source": {"type": "base64", "media_type": "image/png",
                                        "data": base64.b64encode(path.read_bytes()).decode()}}


def text(value):
    return {"type": "text", "text": value}


def content(case, arm):
    d = ROOT / "ev" / case
    m = json.loads((d / "measure.json").read_text())
    size = f"{m['mock']['width']}x{m['mock']['height']}"
    blocks = [text(
        f"You check a built web page against its approved mock. The mock is the expected design.\n\n{REVIEWER}\n\n"
        f"State: {m['state']} ({STATES[m['state']]}). Viewport {size} CSS px, one image pixel per CSS pixel, scroll at the top.\n"
        "The mock holds sample data and the app shows fixture data. No documented deviations are supplied.\n"
        "You have no tools: all the evidence is attached below. Keep the report short. "
        "End with one line: `verdict: pass`, `verdict: fail` or `verdict: unchecked`.")]
    blocks += [text("Mock, whole state:"), image(d / "mock.png"), text("Built, whole state:"), image(d / "built.png")]
    if arm == "b":
        regions = (d / "regions.txt").read_text()
        blocks += [text("Diff overlay (changed pixels in colour):"), image(d / "diff.png"),
                   text("Changed regions. Each crop shows the same box, mock left and built right, split by a magenta bar.\n" + regions)]
        for p in sorted(d.glob("crop-*.png")):
            blocks += [text(p.stem + ":"), image(p)]
        blocks.append(text("DOM measurements from Playwright, expected (mock) against actual (built):\n" + (d / "report.txt").read_text()))
    return blocks


def env():
    e = {k: v for k, v in os.environ.items()
         if k != "CLAUDECODE" and not k.startswith(("HERDR_", "GX_", "XDG_", "CLAUDE_", "ANTHROPIC_", "KITTY_", "TMUX"))}
    e.update(DISABLE_AUTOUPDATER="1", CLAUDE_CODE_DISABLE_AUTO_MEMORY="1")
    return e


def spent():
    return sum(json.loads(p.read_text())["cost"] for p in OUT.glob("*.json"))


def run(case, arm, n):
    argv = ["claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
            "--model", MODEL, "--effort", "high", "--tools", "", "--setting-sources", "", "--strict-mcp-config",
            "--disable-slash-commands", "--no-session-persistence", "--max-budget-usd", "0.20",
            "--system-prompt", "You are a careful visual reviewer."]
    msg = json.dumps({"type": "user", "message": {"role": "user", "content": content(case, arm)}}) + "\n"
    r = subprocess.run(argv, input=msg, capture_output=True, text=True, cwd=CWD, env=env(), timeout=600)
    events = [json.loads(x) for x in r.stdout.splitlines() if x.startswith("{")]
    init = next((e for e in events if e.get("subtype") == "init"), {})
    res = next((e for e in events if e.get("type") == "result"), None)
    if not res or res.get("is_error"):
        sys.exit(f"{case} {arm}{n} failed: {r.stderr[-800:]} {str(res)[:800]}")
    out = {"case": case, "arm": arm, "n": n, "cost": res["total_cost_usd"], "ms": res["duration_ms"],
           "models": list(res.get("modelUsage", {})), "tools": init.get("tools"), "usage": res.get("usage"),
           "text": res["result"]}
    (OUT / f"{case}-{arm}{n}.json").write_text(json.dumps(out, indent=1))
    print(case, arm, n, f"${out['cost']:.4f} {out['ms'] / 1000:.0f}s", out["models"], out["tools"],
          out["text"].strip().splitlines()[-1][:60], flush=True)


OUT.mkdir(exist_ok=True)
CWD.mkdir(exist_ok=True)
jobs = [(c, a, n) for c in ("d1", "d2", "d3", "d4", "c1", "c2", "c3", "c4") for a in "ab" for n in (1, 2)]
random.Random(22).shuffle(jobs)
todo = [j for j in jobs if not (OUT / f"{j[0]}-{j[1]}{j[2]}.json").exists()]
for job in todo[: int(sys.argv[1])]:
    if spent() >= SPEND_CAP:
        sys.exit("spend cap reached")
    run(*job)
print(f"done {len(jobs) - len(todo[int(sys.argv[1]):])}/{len(jobs)}, spent ${spent():.3f}")
```

### stats.py

```python
"""Cost, time, tokens and verdict per arm."""
import json, pathlib, re

OUT = pathlib.Path(__file__).resolve().parent / "out"
runs = [json.loads(p.read_text()) for p in sorted(OUT.glob("*.json"))]
for arm in "ab":
    r = [x for x in runs if x["arm"] == arm]
    tokens = [sum(x["usage"].get(k, 0) for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens")) for x in r]
    print(arm, len(r), f"cost ${sum(x['cost'] for x in r):.4f}", f"mean {sum(x['ms'] for x in r) / len(r) / 1000:.0f}s",
          f"input tokens {min(tokens)}-{max(tokens)}", f"mean output {sum(x['usage']['output_tokens'] for x in r) / len(r):.0f}")
for x in runs:
    print(x["case"], x["arm"] + str(x["n"]), re.findall(r"verdict: (\w+)", x["text"])[-1])
```

## Claim list

| claim | proof | commit |
| --- | --- | --- |
| Arm a and arm b each found 6 of 8 defect runs, all of d1 to d3 | the 32 report texts in `out/`, scored by hand | data, Dec 8 |
| No run named the d4 gap and place | the same reports | `d6e07018f` |
| Each arm failed 6 of 8 control runs and passed only c1 | `stats.py` | data, Dec 8 |
| The text report held all four defects | `report.txt` of d1 to d4 | `b522db0cb`, `f14b3f6a5`, `d6e07018f` |
| 32 counted runs cost $0.104, all 36 runs $0.116 | `stats.py` and the 4 replaced result files | data, Dec 8 |
| The built reason labels have weight 600, the mock's 500 | `report.txt` of d3 | `f14b3f6a5` |
| The built gap under a batch row is 12 px, the mock's 4 px, and `8bb8f45c7` has no such line | `report.txt` of d4 and c3 | `d6e07018f`, `8bb8f45c7` |
| The empty Follow-ups page draws a filter at `f14b3f6a5` and none at `d6e07018f` | `report.txt` and `built.png` of d2 and c2 | `f14b3f6a5`, `d6e07018f` |
| The Hold popup is at x 215 in the app, x 8 in the mock | `report.txt` and `crop-1.png` of d1 | `b522db0cb` |
| The reviewer text used is the one under "Instructions for the reviewer" | `docs/research/screenshot-comparison.md` on trunk | `92c543921` |
