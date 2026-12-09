# Layout evidence mix test (Dec 9, 2026)

Question: gx:usage-cost-watch-verify-cost/23. Do look checks improve when a model gets the layout evidence of ticket 22, and does a code-made report that Sonnet reads do as well as a model that looks at the screens? Repo state read: `47ffce33f`. Reviewer text: `docs/research/screenshot-comparison.md` on trunk (last changed in `92c543921`), as in ticket 22. Scored by me (the agent that ran the test, Sonnet 5.5), with a pattern pass first and a read of the matched lines. No second reader.

## Scores

17 cases, each once per arm, a fresh session each time: 11 with a defect and 6 controls. All reviewers got the same evidence: whole mock and built image, diff image, up to 6 crops, and the Playwright text report. "Found" means the run named the defect that Sonnet named in the earlier part, with its place. A bare `fail` does not count. "Found*" means the numbers and the rows were named, but not the place between card and list.

| | a Haiku 5.5, high | b Terra, medium | c Haiku flags, Sonnet judges | d Sonnet 5.5, medium, evidence only |
| --- | --- | --- | --- | --- |
| Defects found, of 11 | 8 (7 plus 1 found*) | 8 (7 plus 1 found*) | 7 | 7 |
| Defects missed | 3 | 3 | 4 | 4 |
| False failures, of 6 controls | 5 | 5 | 5 | 5 |
| `unchecked`, of 17 | 0 | 0 | 0 | 0 |
| Share of units flagged | | | 17 of 17 | |
| Cost | $0.082 | $0.231 | $0.597 (Haiku $0.101, Sonnet $0.496) | $0.794 |
| Mean time per case | 30 s | 12 s | 50 s (Haiku 40, Sonnet 10) | 11 s |

- Terra's cost is the API-equivalent from `ralphloop/metrics/codex_pricing.go` (`gpt-6.1-terra`: $1 input, $0.05 cached input, $5 output per million tokens, as read at `47ffce33f`). It ran on the ChatGPT sign-in, so Codex weekly use stayed at 76% before and after.
- Total run spend $1.70 of the $10 cap. Claude weekly read 95% before every arm and after the last. `gx usage refresh` ran before each arm.
- Terra ran at `medium` effort, the effort of the earlier Terra replay (`/private/tmp/gx-terra.1jBlSRR1`, `replay.py`). Haiku ran at `high`. Sonnet ran at `medium` because arm d and the judge step of arm c are the costly part.
- The verdict word does not separate defects from controls. Every arm said `fail` on 16 of 17 cases. Only the phone Hold state (c1) passed, in all four arms, and it was the one clean control.

## Per defect: did the arm name it

"Sonnet" is the verdict of the earlier part of "Improved haiku test". The first four are the cases of ticket 22.

| case | what Sonnet named | a | b | c | d |
| --- | --- | --- | --- | --- | --- |
| d1 `hold`, `b522db0cb` | popup at x 215, mock x 8 | yes | yes | yes | yes |
| d2 `followups-empty-desktop`, `f14b3f6a5` | extra "All projects" filter row, text 32 px lower | yes | yes | yes | yes |
| d3 `epic-close-duplicate-desktop`, `f14b3f6a5` | bold reason labels (600, mock 500) | yes | yes | yes, "visibly bolder", no numbers | yes |
| d4 same state, `d6e07018f` | card to follow-up list gap 12, mock 4 | found*: "gaps 4 to 12 px" on "Ticket rows 01-03" | found*: "several member gaps increase from 4 to 12 px" | no | no (named a 68 against 28 gap and a 24 against 16 gap) |
| p12b `list-390`, `551785ec8` | each Slice row 94 px, mock 90 | yes | yes | yes | yes |
| p74 `epic-queued-desktop`, `f14b3f6a5` | extra NOT STARTED heading, "after 1, 2 and 3" for "after 01, 02 and 03" | yes | yes | yes | yes |
| p84 `followups-detail-phone`, `f14b3f6a5` | back link green not muted, Q1 paragraph missing | yes | yes | yes | yes |
| p94a17 `followups-detail-phone`, `22784fbe8` | hint text dimmer than the mock | no | no | no | no |
| p94a20 `sidebar-by-project-phone`, `22784fbe8` | waiting row gavel icon colour (180,188,200 against 107,117,132) | no | no | no | no |
| p94a28 `epic-close-duplicate-desktop`, `fc11e5e8e` | picker label "follow-ups-archived/1048", mock "follow-up 1048" | no | no | no | no |
| p29 `low`, `b522db0cb` | popup at x 215 not 8, extra "Forecast needs 3 days of data" row | yes | yes | yes | yes |

Controls: c1 passed in all arms. c2, c3, c4, p81 (`stacked-phone`, Sonnet passed) and p12a (`list-1280`, Sonnet passed) failed in all arms.

## What the runs show

- **The three misses are small colour and text differences.** Dim against muted text, a grey level on an icon and a label wording. The text report has no line for a colour, and the diff boxes for these did not mark them. p94a28 arm d saw the picker list and wrote "sample wording, not counted". No arm named any of the three. Colour and text content are not in the generator, so nothing in the evidence points at them.
- **The extra model steps did not add finds.** Arm a (cheapest Haiku run) found 8 and arm d (Sonnet, $0.79) found 7. Arm d missed d4, which both Haiku-based arms named. The d4 line in the report is one of 13 gap lines, as in ticket 22.
- **Arm c flagged every unit.** Haiku wrote 3 to 7 `FLAG:` lines on each of the 17 cases, the clean control c1 included. So Sonnet judged all 17, and arm c cost the sum of Haiku and Sonnet. A flag rule of "any doubt or unquoted claim" does not narrow the work with this evidence.
- **Terra matched Haiku on the score, at 2.8 times Haiku's cost and 0.4 times its time.** Both found the same 8, missed the same 3 and failed the same 5 controls.
- **Evidence-only Sonnet did not do better than Haiku with the same evidence.** Arm d held the same evidence as arm a and found one fewer. Against the earlier tickets (Sonnet in full verify parts: 11 of 11 by definition, since its notes are the reference; Haiku in full verify parts at medium: 3 of 11; Terra in the replay: 5 of 11), 7 or 8 of 11 sits between them. The runs differ in task size, tools, captures and effort, so this test cannot say which of those made the change.
- **False failures come from real differences with no record.** The controls fail on fixture data, count badges, an expand chevron and the "Move" arrows that the spec lists as a deviation for p12a. The reviewers got no deviation records. As in ticket 22, no run claimed a defect that was not on the page.
- **The Sonnet verdicts are not clean either.** Where an arm named a difference that Sonnet did not (for example the missing Q1 paragraph on p94a17, the extra orange dot by the header logo on the phone states), I did not score it as a defect or a false alarm.

## Cases and how they were captured

- **The 8 cases of ticket 22**, recaptured in this run with the same flows. c2, c3, c4, d2, d3 and d4 built images are byte-identical to ticket 22. d1 and c1 differ in a few pixels (c1: 0.09% changed against 0.10% earlier; d1's built image differs at the byte level), most likely from dates in the popup and banner.
- **9 more states** from the 14 Mock states units of the 20 parts. 5 of the 14 are cases above (d1, c1, d2, d3, d4: the same commit and state, with the earlier `f14b3f6a5` part 73 matching d3, part 83 matching d2, `94a14` matching d4, and 34 matching d1 and c1). New: `stacked-phone` (`9c4ab9a1d`, part logout-impl/81), `list-1280` and `list-390` (`551785ec8`, multi-impl-slice-pages-impl-1/12), `epic-queued-desktop` (`f14b3f6a5`, optimize-triage-impl/74), `followups-detail-phone` (`f14b3f6a5`, 84, and `22784fbe8`, 94a17), `sidebar-by-project-phone` (`22784fbe8`, 94a20), `epic-close-duplicate-desktop` (`fc11e5e8e`, 94a28) and `low` (`b522db0cb`, 29). Of the 14 units, Sonnet failed 11 and passed 3 (`stacked-phone`, `list-1280`, `hold-phone`).
- **All 17 states were captured.** No state was dropped and no synthetic page was used. Each pair has equal sizes (the mock state's own size, one image pixel per CSS pixel).
- **How the states were reached** (new capture flows, all on the real fixture and the historical code): the low-limit popup opens like Hold; `epic-queued-desktop` opens `#/e/gx:ready-follow-ups` on the `judge` shape `queued`; the detail states open `#/follow-ups` at 390 px and click the first "Needs you" item; the by-project state sets the workspace sort with `gx server workspaces sort "Default workspace" project`, opens `#/epics` and then the sidebar; the Slice states open `#/d/demo:big` on the `slice-pages` shape `list` (at 1000 px the sidebar is hidden, because the mock state is the page area only); `stacked-phone` starts `app-notices` shape `stacked`, blocks the event stream and reloads (the Offline strip), then writes a build name to the fixture's build file (the new version strip).

## Changes since the earlier test

- **Evidence generator unchanged.** `regions/main.go` and `report.py` are byte-identical to the files of ticket 22 (compared with `cmp`); `evidence.py` is the same file. The measuring function inside the capture test (`measure`) is unchanged.
- **Changed, outside the generator:** the capture test and `capture.py` (env names `T22_` to `T23_`; flows for the new states; the phone test also matches `-390`; the test also writes the mock's text to `mock.txt`; the mock text file is not given to reviewers); the review script; a new Terra runner. The 5 old commit clones were re-cloned from the ticket 22 clones, the 4 new ones from the folders of "Improved haiku test".
- The prompt of arm a is the arm b prompt of ticket 22, plus new state descriptions for the 7 new states. Arm c adds one paragraph that asks for `FLAG:` lines and `flags: none|n`.

## What arm d needs from Haiku (not tested)

Arm d stands in for "Haiku drives Playwright, code makes the report, Sonnet verifies". The driving step must, per state:

- Read the unit line of the part: mock file, state, width, scenario and shape.
- Set the window to the mock state's width and height, and reach the state by user steps. 8 of the 17 states needed more than opening a URL: a dialog (close, then pick Duplicate), a popup (open Usage limits), a click on the first "Needs you" item, a sidebar sort set through the CLI, a hidden sidebar, and for `stacked-phone` a blocked event stream, a reload and a build-file write.
- Save the built screenshot at one pixel per CSS pixel, then run the generator.
- Know a few fixture facts the ticket does not state: `reloads: 1` for a reload, the build file path, and that a mock state of the page area only needs the sidebar hidden. I wrote these flows by hand from the e2e flows of each commit; I did not test whether Haiku can write them.
- Hand over the deviations the spec lists, or the reviewers fail the controls (see above).

## What is weak

- **The reference is Sonnet's own earlier verdict.** For the 9 new cases it is what Sonnet wrote in its note, not an independent check. It can hold fixture noise or a missed defect. I used it as written, so a run that found a real difference that Sonnet did not name counts as neither a find nor a false alarm.
- **One run per case and arm, 11 defects.** A single miss or find moves a column by 9 points. The three misses are the same in every arm, so I cannot tell which arm is better at them.
- **The defects cluster on few pages.** Three are the Duplicate dialog (d3, d4, p94a28), two the usage popup (d1, p29) and two the phone detail state (p84, p94a17). The controls c3 and c4 are nearly the same page.
- **Found\* for d4 is a judgement.** Both runs gave the 4 to 12 numbers and "rows 01-03" or "member rows", not "between a card and its list". Under the stricter reading of ticket 22 they are misses, and the scores would be 7, 7, 7, 7 of 11.
- **Only 1 of 6 controls is clean.** The five failing controls hold real differences (fixture data, badges, the move arrows). A better reference needs a deviation record per state. The score of false failures says nothing about the verdict word once reviewers lack those.
- **The pattern pass.** I wrote the defect patterns from Sonnet's notes before the runs and read each match. A defect worded in an unusual way could be missed by the patterns. I searched the three missed cases by hand for the key words ("gavel", "1048", "dim", "muted", "archived") and found none.
- **Terra ran a different way.** Codex has no way to interleave images with text. Terra got the images as an attached list, with a line that names them in order, and the same text. Two items of type `error` came back on some of its runs; I did not keep their text, and its reports cite the crops, so the images were read.
- **The Haiku and Sonnet efforts differ** (`high` and `medium`), so arm d against arm a mixes model and effort.
- **The Codex and Claude prices are different kinds.** Terra's cost is an API-equivalent figure.
- **No re-run of the flaky parts.** The Hold popup states differ by a few pixels between two captures.

## Claims

Each claim was read at repo state `47ffce33f` and the commits named. Proof is the file under `$SP/out` (one JSON per run) and the scripts below.

1. Arms a and b found 8 of 11 defects (one weak), arms c and d found 7. Proof: `score.py` output and `grep.py` on each case. Read at `47ffce33f`.
2. All four arms failed 5 of the 6 controls and passed c1 only. Proof: `stats23.py`. Read at `47ffce33f`.
3. Arm c flagged 17 of 17 units. Proof: `stats23.py` flagged count; every `*-c1.json` holds `flags: n` with n above 0. Read at `47ffce33f`.
4. No arm returned `unchecked`. Proof: `stats23.py`. Read at `47ffce33f`.
5. Run spend was $1.704 (arm a $0.082, b $0.231, c1 $0.101, c2 $0.496, d $0.794). Proof: the `cost` field of each run JSON; Terra's from the token counts and `ralphloop/metrics/codex_pricing.go` at `47ffce33f`.
6. The evidence generator is unchanged. Proof: `cmp` of `regions/main.go` and `report.py` against the ticket 22 files, and the capture-test `measure` function. Ticket 22 was read at `47ffce33f`; the doc `docs/research/usage-cost-watch-verify-cost-22-haiku-layout-evidence-test.md` on its branch.
7. The three missed defects (p94a17, p94a20, p94a28) were named by no arm. Proof: `grep.py` over the final texts for the key words. Commits `22784fbe8` and `fc11e5e8e`.
8. Sonnet's original verdicts for the 14 Mock states units are 11 fail, 3 pass. Proof: the Verified and Results sections of the tickets under `$T21/hk/*/meta.json` `orig_ticket`. Commits `9c4ab9a1d`, `551785ec8`, `f14b3f6a5`, `d6e07018f`, `22784fbe8`, `fc11e5e8e`, `b522db0cb`.

## Probe commands

`SP` is a new scratch folder (`.../scratchpad/t23`). `T21` is the folder of "Improved haiku test", `T22` the folder of ticket 22, both siblings of `SP`. `mksandbox.py` and `insandbox.py` (in `T21`) are printed in `research/usage-cost-watch-verify-cost-14-haiku-verify-part-test` and in the ticket 22 doc. The generator files `regions/main.go`, `report.py` and `evidence.py` are copied unchanged from `T22` and printed in the ticket 22 doc.

```sh
SP=<scratchpad>/t23; T22=<scratchpad>/t22
mkdir -p $SP/regions && cp $T22/regions/main.go $SP/regions/ && cp $T22/report.py $T22/evidence.py $SP/
python3 -I $SP/setup.py                 # 9 clones, pnpm install
python3 -I $SP/capture.py               # 17 matched captures in $SP/ev/<case>
python3 -I $SP/evidence.py              # diff.png, crops, regions.txt, report.txt
gx usage refresh
python3 -I $SP/review.py a 17           # arm a
python3 -I $SP/terra.py 17              # arm b
python3 -I $SP/review.py d 17           # arm d
python3 -I $SP/review.py c1 17          # arm c, Haiku step
python3 -I $SP/review.py c2 17          # arm c, Sonnet step on the flagged units
python3 -I $SP/stats23.py && python3 -I $SP/score.py
python3 -I $SP/grep.py d4 "\b12\b|gap|between"   # confirm a cell by reading the lines
```

Run `gx usage refresh` before each review command.

### setup.py

```python
"""Clone the commits into t23/wt/<short> and install webui deps. Sources are the earlier test folders."""
import pathlib, subprocess

ROOT = pathlib.Path(__file__).resolve().parent
SP = ROOT.parent
HK = SP / "t21/hk"
T22 = SP / "t22/wt"

SOURCES = {
    "b522db0cb": T22 / "b522db0cb",
    "f14b3f6a5": T22 / "f14b3f6a5",
    "d6e07018f": T22 / "d6e07018f",
    "8bb8f45c7": T22 / "8bb8f45c7",
    "d7d9ab3d3": T22 / "d7d9ab3d3",
    "9c4ab9a1d": HK / "rr-logout-impl-item-81-s1/wt/rr-logout-impl-item-81-s1",
    "551785ec8": HK / "rr-multi-impl-slice-pages-impl-1-item-12-s1/wt/rr-multi-impl-slice-pages-impl-1-item-12-s1",
    "22784fbe8": HK / "rr-optimize-triage-impl-item-94a17-s1/wt/rr-optimize-triage-impl-item-94a17-s1",
    "fc11e5e8e": HK / "rr-optimize-triage-impl-item-94a28-s1/wt/rr-optimize-triage-impl-item-94a28-s1",
}


def run(*args, cwd=None):
    subprocess.run(args, cwd=cwd, check=True)


(ROOT / "wt").mkdir(exist_ok=True)
for sha, src in SOURCES.items():
    wt = ROOT / "wt" / sha
    if not wt.exists():
        run("git", "init", "-q", str(wt))
        full = subprocess.run(["git", "-C", str(src), "rev-parse", "HEAD"], capture_output=True, text=True, check=True).stdout.strip()
        assert full.startswith(sha), (sha, full)
        run("git", "-C", str(wt), "fetch", "-q", "--depth=1", "file://" + str(src), full)
        run("git", "-C", str(wt), "checkout", "-q", "FETCH_HEAD")
    run("pnpm", "install", "--frozen-lockfile", "--prefer-offline", "--reporter=silent", cwd=wt / "webui")
    print("ready", sha, flush=True)
```

### capture.py

```python
"""Usage: capture.py [--mock-only] [case id...]  Capture mock and built for each case, inside the sandbox."""
import json, pathlib, shutil, subprocess, sys

ROOT = pathlib.Path(__file__).resolve().parent
T21 = ROOT.parent / "t21"
HK = T21 / "hk"
JUDGE = HK / "rr-optimize-triage-impl-item-94a14-s1/data/gx/tickets/gx/optimize-triage/mocks/16-judge-web-mock.html"
TRAY = HK / "rr-usage-non-subscription-impl-item-34-s1/data/gx/tickets/gx/usage-non-subscription/mocks/10-tray-and-banner-mock.html"
LOGOUT = HK / "rr-logout-impl-item-81-s1/data/gx/tickets/gx/logout/mocks/04-shared-app-strip.html"
SLICE = HK / "rr-multi-impl-slice-pages-impl-1-item-12-s1/data/gx/tickets/gx/multi-impl-slice-pages/mocks/02-slice-list-look.html"
CASES = {  # id: (commit, flow, mock, state)
    "d1": ("b522db0cb", "hold", TRAY, "hold"),
    "c1": ("b522db0cb", "hold", TRAY, "hold-phone"),
    "d2": ("f14b3f6a5", "empty", JUDGE, "followups-empty-desktop"),
    "c2": ("d6e07018f", "empty", JUDGE, "followups-empty-desktop"),
    "d3": ("f14b3f6a5", "dup", JUDGE, "epic-close-duplicate-desktop"),
    "d4": ("d6e07018f", "dup", JUDGE, "epic-close-duplicate-desktop"),
    "c3": ("8bb8f45c7", "dup", JUDGE, "epic-close-duplicate-desktop"),
    "c4": ("d7d9ab3d3", "dup", JUDGE, "epic-close-duplicate-desktop"),
    # Mock states units of the 20 parts of the Improved haiku test not already above
    "p81": ("9c4ab9a1d", "stacked", LOGOUT, "stacked-phone"),
    "p12a": ("551785ec8", "slices", SLICE, "list-1280"),
    "p12b": ("551785ec8", "slices", SLICE, "list-390"),
    "p74": ("f14b3f6a5", "queued", JUDGE, "epic-queued-desktop"),
    "p84": ("f14b3f6a5", "detail", JUDGE, "followups-detail-phone"),
    "p94a17": ("22784fbe8", "detail", JUDGE, "followups-detail-phone"),
    "p94a20": ("22784fbe8", "byproject", JUDGE, "sidebar-by-project-phone"),
    "p94a28": ("fc11e5e8e", "dup", JUDGE, "epic-close-duplicate-desktop"),
    "p29": ("b522db0cb", "low", TRAY, "low"),
}

args = sys.argv[1:]
mock_only = "--mock-only" in args
ids = [a for a in args if a != "--mock-only"] or list(CASES)
for cid in ids:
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
    env = ["env", f"T23_CASE={flow}", f"T23_OUT={out}", f"T23_MOCK={out / 'mock.html'}", f"T23_STATE={state}",
           f"T23_MOCK_ONLY={'1' if mock_only else '0'}"]
    r = subprocess.run([sys.executable, "-I", str(T21 / "insandbox.py"), str(run)] + env +
                       ["pnpm", "exec", "playwright", "test", "-c", "e2e/playwright.config.ts", "zz-capture", "--workers=1"],
                       capture_output=True, text=True)
    (out / "capture.log").write_text(r.stdout + r.stderr)
    print(cid, sha, state, "ok" if r.returncode == 0 else "FAILED", flush=True)
```

### zz-capture.e2e.ts

The `measure` function is the one printed in the ticket 22 doc, unchanged; it is marked below.

```ts
import { readFileSync, writeFileSync } from "node:fs"
import { resolve } from "node:path"
import { blockEvents, expect, nav, openEpics, test } from "./fixture"
import type { Page } from "@playwright/test"

const CASE = process.env.T23_CASE!
const OUT = process.env.T23_OUT!
const MOCK = process.env.T23_MOCK!
const STATE = process.env.T23_STATE!
const MOCK_ONLY = process.env.T23_MOCK_ONLY === "1"
const shot = { scale: "css", animations: "disabled", caret: "hide" } as const

const settle = (page: Page) =>
  page.evaluate(async () => {
    await document.fonts.ready
    await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))
  })

// const measure = ... (unchanged from ticket 22: see its doc, section zz-capture.e2e.ts)

const closeDuplicate = async (page: Page) => {
  await page.evaluate(() => (window.location.hash = "#/e/gx:ready-follow-ups"))
  const line = page.locator('li[data-follow-up$="1039"]').first()
  await line.getByRole("button", { name: "Close", exact: true }).click()
  const dialog = page.getByRole("dialog", { name: "Close follow-up" })
  await dialog.getByRole("radio", { name: "Duplicate" }).click()
  await expect(dialog.getByTestId("kept-picker").getByRole("button").first()).toBeVisible()
}

const hash = (page: Page, h: string) => page.evaluate((v) => (window.location.hash = v), h)

test("capture", async ({ page, start }) => {
  const mock = await page.context().newPage()
  const phone = /-phone$|-390$/.test(STATE)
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
  writeFileSync(`${OUT}/mock.txt`, await mock.locator(`[data-mock-state="${STATE}"]`).innerText())
  await mock.close()
  if (MOCK_ONLY) return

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
  } else if (CASE === "low") {
    await start("spend-limit", { shape: "low" })
    await openEpics(page)
    await page.getByRole("button", nav("Usage limits")).click()
    await expect(page.getByText("Spend limit", { exact: true }).first()).toBeVisible()
  } else if (CASE === "empty") {
    await start("judge", { shape: "empty" })
    await hash(page, "#/follow-ups")
    await expect(page.getByText("No follow-ups yet.")).toBeVisible()
  } else if (CASE === "queued") {
    await start("judge", { shape: "queued" })
    await hash(page, "#/e/gx:ready-follow-ups")
    await expect(page.getByRole("heading", { name: /ready-follow-ups/ })).toBeVisible()
  } else if (CASE === "detail") {
    await start("judge", { shape: "board" })
    await hash(page, "#/follow-ups")
    await expect(page.getByRole("heading", { name: "Follow-ups", level: 1 })).toBeVisible()
    await page.getByRole("region", { name: process.env.T23_GROUP ?? "Needs you", exact: true }).getByRole("button").first().click()
    await expect(page.locator('[data-mock-part="detail"]')).toBeVisible()
  } else if (CASE === "byproject") {
    const fx = await start("judge", { shape: "board" })
    await fx.cli("server", "workspaces", "sort", "Default workspace", "project")
    await hash(page, "#/epics")
    await expect(page.getByRole("heading", { name: "Epics", level: 1 })).toBeVisible()
    await page.getByRole("button", nav("Show sidebar")).click()
    await expect(page.getByRole("complementary", { name: "Sidebar" })).toBeVisible()
  } else if (CASE === "stacked") {
    const fx = await start("app-notices", { shape: "stacked", reloads: 1 })
    await expect(page.getByText("Claude is logged out")).toBeVisible()
    // The event stream is cut and the page reloaded, so the Offline strip shows; then the new build is announced.
    await blockEvents(page)
    await page.reload()
    await expect(page.getByText(/Offline, reconnecting/)).toBeVisible({ timeout: 30_000 })
    writeFileSync(resolve(fx.draftDir("x"), "../../../../app-notices/build"), "fixture-next\n")
    await expect(page.getByText("New version, reload")).toBeVisible({ timeout: 60_000 })
  } else if (CASE === "slices") {
    await start("slice-pages", { shape: "list" })
    await hash(page, "#/d/demo:big")
    await expect(page.getByRole("list", { name: "Slices" }).getByRole("listitem")).toHaveCount(6)
    // This mock state is the page area only, with no sidebar, so a window as wide as the state hides the sidebar.
    if (!phone) await page.getByRole("button", nav("Hide sidebar")).click()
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

### review.py

```python
"""Usage: review.py <arm> <count>   arm a = Haiku with evidence, d = Sonnet with the same evidence,
c1 = Haiku that also flags doubts, c2 = Sonnet that judges the flagged units on the whole state.
One fresh session per case and arm, no tools, images inline. Resumable."""
import base64, json, os, pathlib, random, re, subprocess, sys

ROOT = pathlib.Path(__file__).resolve().parent
OUT = ROOT / "out"
CWD = ROOT / "empty"
MODELS = {"a": "claude-haiku-5-5", "c1": "claude-haiku-5-5", "d": "claude-sonnet-5-5", "c2": "claude-sonnet-5-5"}
EFFORT = {"a": "high", "c1": "high", "d": "medium", "c2": "medium"}
CASES = ["d1", "d2", "d3", "d4", "c1", "c2", "c3", "c4",
         "p81", "p12a", "p12b", "p74", "p84", "p94a17", "p94a20", "p94a28", "p29"]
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
    "stacked-phone": "the notice strips at the top of the app on a phone: offline, Claude logged out, low disk and a new version, stacked",
    "list-1280": "the Design page area (no sidebar) of a split Design that lists its six Slices, in a wide window",
    "list-390": "the Design page of a split Design that lists its six Slices, on a phone",
    "epic-queued-desktop": "the Ready follow-ups epic page while the epic is queued",
    "followups-detail-phone": "Follow-ups page on a phone showing the detail of one question",
    "sidebar-by-project-phone": "Epics page on a phone with the sidebar open, grouped by project",
    "low": "Epics page with the Claude spend limit low (86% used) and the usage popup open",
}
FLAG = (
    "\n\nBesides your verdict, flag your doubts. List one line `FLAG: <what>` for every doubt you have about "
    "the verdict, and for every claim you make that is not backed by a line quoted from the DOM report or by "
    "something you can point at in a crop. If you have none, write `flags: none`. Before the verdict line, end "
    "with `flags: none` or `flags: <number>`."
)


def image(path):
    return {"type": "image", "source": {"type": "base64", "media_type": "image/png",
                                        "data": base64.b64encode(path.read_bytes()).decode()}}


def text(value):
    return {"type": "text", "text": value}


def head(case, extra=""):
    d = ROOT / "ev" / case
    m = json.loads((d / "measure.json").read_text())
    size = f"{m['mock']['width']}x{m['mock']['height']}"
    return text(
        f"You check a built web page against its approved mock. The mock is the expected design.\n\n{REVIEWER}\n\n"
        f"State: {m['state']} ({STATES[m['state']]}). Viewport {size} CSS px, one image pixel per CSS pixel, scroll at the top.\n"
        "The mock holds sample data and the app shows fixture data. No documented deviations are supplied.\n"
        "You have no tools: all the evidence is attached below. Keep the report short. "
        "End with one line: `verdict: pass`, `verdict: fail` or `verdict: unchecked`." + extra)


def evidence(case):
    d = ROOT / "ev" / case
    blocks = [text("Mock, whole state:"), image(d / "mock.png"), text("Built, whole state:"), image(d / "built.png")]
    regions = (d / "regions.txt").read_text()
    blocks += [text("Diff overlay (changed pixels in colour):"), image(d / "diff.png"),
               text("Changed regions. Each crop shows the same box, mock left and built right, split by a magenta bar.\n" + regions)]
    for p in sorted(d.glob("crop-*.png")):
        blocks += [text(p.stem + ":"), image(p)]
    blocks.append(text("DOM measurements from Playwright, expected (mock) against actual (built):\n" + (d / "report.txt").read_text()))
    return blocks


def content(case, arm):
    d = ROOT / "ev" / case
    if arm in ("a", "d"):
        return [head(case)] + evidence(case)
    if arm == "c1":
        return [head(case, FLAG)] + evidence(case)
    first = json.loads((OUT / f"{case}-c1.json").read_text())["text"]
    return [text(
        f"You judge flagged claims about a built web page against its approved mock. The mock is the expected design.\n\n"
        f"{REVIEWER}\n\nState: {json.loads((d / 'measure.json').read_text())['state']} "
        f"({STATES[json.loads((d / 'measure.json').read_text())['state']]}). One image pixel per CSS pixel.\n"
        "The mock holds sample data and the app shows fixture data. No documented deviations are supplied.\n"
        "A first reviewer (a small model) checked the state and flagged doubts. Its report is below. "
        "You have the whole mock and the whole built image only, no tools. Judge each flagged item on the whole state: "
        "confirm it, reject it, or say you cannot tell. Add any defect it missed that you can see. "
        "Keep the report short. End with one line: `verdict: pass`, `verdict: fail` or `verdict: unchecked`."),
        text("Mock, whole state:"), image(d / "mock.png"), text("Built, whole state:"), image(d / "built.png"),
        text("First reviewer's report:\n" + first)]


def env():
    e = {k: v for k, v in os.environ.items()
         if k != "CLAUDECODE" and not k.startswith(("HERDR_", "GX_", "XDG_", "CLAUDE_", "ANTHROPIC_", "KITTY_", "TMUX"))}
    e.update(DISABLE_AUTOUPDATER="1", CLAUDE_CODE_DISABLE_AUTO_MEMORY="1")
    return e


def run(case, arm):
    argv = ["claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
            "--model", MODELS[arm], "--effort", EFFORT[arm], "--tools", "", "--setting-sources", "", "--strict-mcp-config",
            "--disable-slash-commands", "--no-session-persistence", "--max-budget-usd", "0.60",
            "--system-prompt", "You are a careful visual reviewer."]
    msg = json.dumps({"type": "user", "message": {"role": "user", "content": content(case, arm)}}) + "\n"
    r = subprocess.run(argv, input=msg, capture_output=True, text=True, cwd=CWD, env=env(), timeout=900)
    events = [json.loads(x) for x in r.stdout.splitlines() if x.startswith("{")]
    init = next((e for e in events if e.get("subtype") == "init"), {})
    res = next((e for e in events if e.get("type") == "result"), None)
    if not res or res.get("is_error"):
        print(f"{case} {arm} failed: {r.stderr[-500:]} {str(res)[:500]}", flush=True)
        return
    out = {"case": case, "arm": arm, "cost": res["total_cost_usd"], "ms": res["duration_ms"],
           "models": list(res.get("modelUsage", {})), "tools": init.get("tools"), "usage": res.get("usage"),
           "text": res["result"]}
    (OUT / f"{case}-{arm}.json").write_text(json.dumps(out, indent=1))
    print(case, arm, f"${out['cost']:.4f} {out['ms'] / 1000:.0f}s", out["models"], out["tools"],
          out["text"].strip().splitlines()[-1][:60], flush=True)


def flagged(case):
    t = json.loads((OUT / f"{case}-c1.json").read_text())["text"]
    m = re.findall(r"flags: (\w+)", t)
    return not (m and m[-1] == "none") or "FLAG:" in t


if __name__ == "__main__":
    arm = sys.argv[1]
    OUT.mkdir(exist_ok=True)
    CWD.mkdir(exist_ok=True)
    cases = list(CASES)
    if arm == "c2":
        cases = [c for c in cases if (OUT / f"{c}-c1.json").exists() and flagged(c)]
    random.Random(23).shuffle(cases)
    todo = [c for c in cases if not (OUT / f"{c}-{arm}.json").exists()]
    for case in todo[: int(sys.argv[2])]:
        run(case, arm)
    print(f"arm {arm}: {len(cases) - len(todo[int(sys.argv[2]):])}/{len(cases)} done")
```

### terra.py

It needs `auth.json` copied into its own `CODEX_HOME` (`$SP/codex-home`); the copy was deleted after the run and is not part of this record.

```python
"""Usage: terra.py <count>  Arm b: Terra (gpt-6.1-terra, Codex, medium effort) with the same evidence as arm a.
A fresh `codex exec` per case, an empty working folder, read-only sandbox, own CODEX_HOME. Resumable."""
import json, os, pathlib, random, shutil, subprocess, sys, time

ROOT = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
import review  # same prompt text, states and case list as the Claude arms

OUT = ROOT / "out"
HOME = ROOT / "codex-home"
CWD = ROOT / "empty-terra"
CONFIG = '''approval_policy = "never"
web_search = "disabled"
model_reasoning_effort = "medium"
service_tier = "default"

[features]
apps = false
plugins = false
computer_use = false
browser_use = false
image_generation = false
multi_agent = false
multi_agent_v2 = false
goals = false
'''


def prompt(case):
    """The text of arm a, with the images named by their order in the attachment list."""
    d = ROOT / "ev" / case
    images = [d / "mock.png", d / "built.png", d / "diff.png"] + sorted(d.glob("crop-*.png"))
    names = ["mock whole state", "built whole state", "diff overlay (changed pixels in colour)"] + [
        p.stem + " (same box, mock left and built right, split by a magenta bar)" for p in sorted(d.glob("crop-*.png"))]
    blocks = review.content(case, "a")
    parts = []
    for b in blocks:
        if b["type"] == "text":
            parts.append(b["text"])
    parts.insert(1, "Attached images, in order: " + "; ".join(f"{i + 1} = {n}" for i, n in enumerate(names)) + ".")
    parts[0] = parts[0].replace("You have no tools", "Run no commands. You have no tools")
    return "\n\n".join(parts), images


def cost(usage):
    cached = usage.get("cached_input_tokens", 0)
    written = usage.get("cache_write_input_tokens", 0)
    fresh = max(usage["input_tokens"] - cached - written, 0)
    big = usage["input_tokens"] > 272000
    return ((fresh + 0.05 * cached + 1.25 * written) * (2 if big else 1) + usage.get("output_tokens", 0) * (7.5 if big else 5)) / 1e6


def run(case):
    text, images = prompt(case)
    argv = ["codex", "exec", "--json", "--color", "never", "-m", "gpt-6.1-terra", "-s", "read-only",
            "--skip-git-repo-check", "--ephemeral", "-C", str(CWD)]
    for p in images:
        argv += ["-i", str(p)]
    argv += ["--", "-"]
    env = {k: v for k, v in os.environ.items() if not k.startswith(("HERDR_", "GX_", "CLAUDE", "ANTHROPIC_", "KITTY_", "TMUX"))}
    env["CODEX_HOME"] = str(HOME)
    start = time.time()
    r = subprocess.run(argv, input=text, capture_output=True, text=True, cwd=CWD, env=env, timeout=900)
    secs = time.time() - start
    events = [json.loads(x) for x in r.stdout.splitlines() if x.startswith("{")]
    usage = next((e["usage"] for e in reversed(events) if e.get("type") == "turn.completed"), None)
    msgs = [e["item"]["text"] for e in events if e.get("type") == "item.completed" and e.get("item", {}).get("type") == "agent_message"]
    cmds = [e["item"] for e in events if e.get("type") == "item.completed" and e.get("item", {}).get("type") not in ("agent_message", "reasoning")]
    if r.returncode or not usage or not msgs:
        print(f"{case} failed rc={r.returncode}: {r.stderr[-400:]} {r.stdout[-400:]}", flush=True)
        return
    out = {"case": case, "arm": "b", "cost": cost(usage), "ms": secs * 1000, "usage": usage, "text": msgs[-1],
           "other_items": [c.get("type") for c in cmds]}
    (OUT / f"{case}-b.json").write_text(json.dumps(out, indent=1))
    print(case, "b", f"${out['cost']:.4f} {secs:.0f}s", out["other_items"], msgs[-1].strip().splitlines()[-1][:60], flush=True)


if __name__ == "__main__":
    HOME.mkdir(exist_ok=True)
    CWD.mkdir(exist_ok=True)
    (HOME / "config.toml").write_text(CONFIG)
    if not (HOME / "auth.json").exists():
        shutil.copyfile(pathlib.Path.home() / ".codex/auth.json", HOME / "auth.json")
        (HOME / "auth.json").chmod(0o600)
    cases = list(review.CASES)
    random.Random(23).shuffle(cases)
    todo = [c for c in cases if not (OUT / f"{c}-b.json").exists()]
    for case in todo[: int(sys.argv[1])]:
        run(case)
    print(f"arm b: {len(cases) - len(todo[int(sys.argv[1]):])}/{len(cases)} done")
```

### stats23.py

```python
"""Cost, time and verdicts per arm; arm c combines c1 (Haiku flags) with c2 (Sonnet on flagged units)."""
import json, pathlib, re

ROOT = pathlib.Path(__file__).resolve().parent
OUT = ROOT / "out"
CASES = ["d1", "d2", "d3", "d4", "c1", "c2", "c3", "c4", "p81", "p12a", "p12b", "p74", "p84", "p94a17", "p94a20", "p94a28", "p29"]
CONTROLS = {"c1", "c2", "c3", "c4", "p81", "p12a"}


def load(case, arm):
    p = OUT / f"{case}-{arm}.json"
    return json.loads(p.read_text()) if p.exists() else None


def verdict(t):
    m = re.findall(r"verdict:\W*(pass|fail|unchecked)", t, re.I)
    return m[-1].lower() if m else "none"


def flagged(t):
    m = re.findall(r"flags: (\w+)", t)
    return not (m and m[-1] == "none") or "FLAG:" in t


def final(case, arm):
    """(verdict, text) that stands for the arm."""
    if arm != "c":
        r = load(case, arm)
        return (verdict(r["text"]), r["text"]) if r else (None, None)
    c1 = load(case, "c1")
    if not c1:
        return None, None
    if flagged(c1["text"]):
        c2 = load(case, "c2")
        return (verdict(c2["text"]), c2["text"]) if c2 else (None, None)
    return verdict(c1["text"]), c1["text"]


if __name__ == "__main__":
    for arm in ("a", "b", "c", "d"):
        runs = [x for case in CASES for a in (("c1", "c2") if arm == "c" else (arm,)) if (x := load(case, a))]
        cost = sum(x["cost"] for x in runs)
        secs = {}
        for x in runs:
            secs[x["case"]] = secs.get(x["case"], 0) + x["ms"] / 1000
        vs = {c: final(c, arm)[0] for c in CASES}
        ctrl_fail = [c for c in CASES if c in CONTROLS and vs[c] == "fail"]
        unchecked = [c for c in CASES if vs[c] == "unchecked"]
        extra = ""
        if arm == "c":
            fl = [c for c in CASES if load(c, "c1") and flagged(load(c, "c1")["text"])]
            extra = f" flagged {len(fl)}/{len(CASES)}"
        print(arm, "cases", sum(1 for v in vs.values() if v), f"cost ${cost:.3f}", f"mean time per case {sum(secs.values()) / max(len(secs), 1):.0f}s",
              "control false fails", len(ctrl_fail), ctrl_fail, "unchecked", unchecked, extra)
        print("   verdicts", vs)
```

### score.py (first pass) and grep.py (confirm by reading)

The patterns were written from Sonnet's notes before the runs; the matched lines were then read. A second script of patterns over-matched on two cases and was dropped; every cell of the per-defect table was confirmed with `grep.py`.

```python
"""Usage: score.py [arm...]  First-pass scoring: per case and arm, the verdict and the report lines that match the
defect's pattern (written from Sonnet's notes before the runs). A person confirms the matched lines by reading.
Controls have no pattern: a `fail` is a false failure."""
import json, pathlib, re, sys

ROOT = pathlib.Path(__file__).resolve().parent
OUT = ROOT / "out"
I = re.I
DEFECTS = {
    "d1": [(r"popup|panel|tray|usage|limits", r"215|x\W{0,3}8\b|position|left|offset|anchor|sidebar|moved|shifted")],
    "d2": [(r"filter|all projects|project", r"extra|not in the mock|missing|shift|lower|gap|added|present|appears|only in|absent|no filter")],
    "d3": [(r"bold|weight|600|500", r"radio|label|reason|duplicate|option")],
    "d4": [(r"\b12\b", r"\b4\b", r"gap|spacing|margin|space|between|apart|taller|padding")],
    "p12b": [(r"row|slice|status|badge|pill", r"taller|height|94|\b90\b|\b4 ?px|\b24\b|\b20\b|line.?height|spacing|gap|space")],
    "p74": [(r"not started|waiting for a slot|wider|left rule|left border|accent|after 1|after 01|card width|width", r".")],
    "p84": [(r"back|all follow-ups|money was spent|paragraph|body|description|q1", r"green|colou?r|tone|muted|ghost|14 ?px|missing|absent|not shown|no paragraph|not present")],
    "p94a17": [(r"hint|a note, or an answer|helper|caption", r"dim|colou?r|muted|contrast|opacity|lighter|darker|grey|gray|tone|text\.")],
    "p94a20": [(r"gavel|icon|waiting|3 follow-ups", r"colou?r|dim|bright|grey|gray|tone|180|107|lighter|contrast")],
    "p94a28": [(r"follow-ups-archived|1048|picker|label", r"follow-up 1048|archived|wording|text|reads|long")],
    "p29": [(r"popup|panel|tray|usage|limits|forecast", r"215|x\W{0,3}8\b|position|left|offset|anchor|sidebar|forecast|extra row|moved|shifted")],
}
CONTROLS = ["c1", "c2", "c3", "c4", "p81", "p12a"]


def verdict(text):
    m = re.findall(r"verdict:\W*(pass|fail|unchecked)", text, I)
    return m[-1].lower() if m else "none"


def hits(case, text):
    pats = DEFECTS.get(case, [])
    out = []
    for line in text.splitlines():
        for p in pats:
            if all(re.search(x, line, I) for x in p):
                out.append(line.strip()[:230])
                break
    return out


if __name__ == "__main__":
    arms = sys.argv[1:] or ["a", "b", "c1", "c2", "d"]
    for p in sorted(OUT.glob("*.json")):
        r = json.loads(p.read_text())
        if r["arm"] not in arms:
            continue
        v = verdict(r["text"])
        kind = "control" if r["case"] in CONTROLS else "defect"
        print(f"== {r['case']} {r['arm']} {kind} verdict={v}")
        if kind == "defect":
            for h in hits(r["case"], r["text"])[:3]:
                print("   ", h)
```

```python
"""Usage: grep.py <case> <regex> [arms]  Print the lines of each arm's final text that match."""
import re, sys, pathlib

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
from stats23 import final

case, pat = sys.argv[1], sys.argv[2]
for arm in (sys.argv[3] if len(sys.argv) > 3 else "abcd"):
    v, t = final(case, arm)
    print(f"-- {case} {arm} {v}")
    for line in (t or "").splitlines():
        if re.search(pat, line, re.I):
            print("   ", line.strip()[:260])
```
