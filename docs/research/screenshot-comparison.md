# Screenshot comparison for gx verification

This research covers mock-to-built verification in gx. The approved HTML mock defines the expected design. Playwright renders the fixture and captures the built state. Use code to locate pixel differences and measure selected layout relationships. Give the reviewer the whole state, same-scale detail crops, and a compact text comparison. Keep recurring Playwright snapshots for changes to an approved implementation.

## What the replays found

Haiku identified one of the four historical visual defects. Terra identified three. Both found the desktop Hold popup that crossed the sidebar edge. Terra also found the extra filter on the empty Follow-ups page and the bold reason labels in the duplicate dialog. Both missed the 12 px card gap where the mock showed 4 px. Haiku sometimes reported another difference on the same state, so a `fail` verdict alone fails to establish that the verifier found the defect. The sample was selected from known failures and the runners differed. These rates describe the replay cases. [Haiku replay](https://github.com/elentok/gx/blob/98917739cff707d05dcd2c96cfa5ad05a2b93964/docs/research/usage-cost-watch-verify-cost-14-haiku-verify-part-test.md), [Terra replay](https://mini.elentok.com:7422/#/files/private/tmp/gx-terra.1jBlSRR1/terra-verify-replay.md).

Both models also missed the three test coverage gaps from the broader verification replay. Layout evidence addresses the screenshot cases. Playwright flow execution and reading the assertions against the ticket still require their own evidence. [Verification skill](../../skills/gx-verify-epic/SKILL.md).

## Capture whole states and details

The current skill calls for part crops in implementation checks and state captures in epic verification. `gx mock shot` already captures at CSS scale, disables animations, hides carets, waits for fonts and two animation frames, and takes the state shot before the part shots. It captures the viewport for saved states and the section for hand-written states. A section crop can have a different extent from its browser viewport. `mockcheck` validates the evidence lines, selector pairing, file size and PNG headers. A valid result line leaves the image comparison to the reviewer. [Mock check instructions](../../skills/gx-ui-check/MOCK-CHECK.md), [mock capture](../../mockcapture/shoot.js), [result validator](../../testutil/mockcheck/mockcheck.go).

- Use the same browser build, OS, fonts, viewport width and height, device scale, color scheme, scroll position and interaction state on both sides. Seed comparable content. Wait for state-specific readiness and fonts, move the pointer off unintended hover targets, and take the state shot before any locator crop scrolls the page. Record the browser viewport separately from the screenshot's capture origin and extent. Playwright supports viewport or clipped page captures and locator screenshots. Rendering can vary with the environment. [Playwright screenshot guide](https://playwright.dev/docs/screenshots), [page capture options](https://playwright.dev/docs/api/class-page#page-screenshot), [visual comparisons](https://playwright.dev/docs/test-snapshots).
- Keep the entire declared state in scope for epic verification. An empty-state crop can omit the filter row above it. A popup crop has its own origin, so a translated popup can look identical in both crops. For implementation checks, use the named part to review internal detail and include the containing state or an explicit position or presence assertion when the requirement refers to nearby elements. When the mock is a saved iframe state, read metrics inside the state document and map them onto the state screenshot's coordinates. [Mock check instructions](../../skills/gx-ui-check/MOCK-CHECK.md), [Playwright frames](https://playwright.dev/docs/frames), [CSSOM View geometry](https://drafts.csswg.org/cssom-view/#dom-element-getboundingclientrect).

- Hook into the browser session gx already uses. For saved mocks, `gx mock shot` renders the extracted iframe document as a standalone page. For handwritten mocks, it captures a section. Measure from the same screenshot origin and record browser viewport separately from capture extent. Capture before part crops shift the scroll position. Prior gx research measured 126 of 130 identical screenshots from the extracted document compared with the live build, and 78 of 130 from capturing through the iframe for those cases. [Capture implementation](../../mockcapture/shoot.js), [mock-state-join measurements](https://github.com/elentok/gx/blob/999644b1a5b758fca4c4075e7cfa6cf6451ca5b0/docs/research/usage-cost-watch-review-merge-cost-mock-state-join.md#pixel-results).

## Turn a diff into review evidence

We compared five saved Terra image pairs. The widths matched in all five pairs and the heights differed. A top-left overlap diff made the extra filter and displaced empty message easy to locate. The dialog diffs also highlighted sample wording, sidebar differences, slight alignment differences and backdrop or card bands. Those changes made it harder to identify the font weight and gap defects from the diff alone. The percentages below describe different amounts of changed image content under possibly different capture geometry. They provide no basis for choosing a pass threshold. See [Probe commands](#probe-commands).

| Saved Terra pair | Image heights, mock and built | Exact pixel differences in top-left overlap |
| --- | ---: | ---: |
| Empty state with extra filter | 480 and 900 | 1.83% |
| Desktop Hold popup | 760 and 900 | 8.99% |
| Duplicate dialog with bold labels | 961 and 962 | 21.72% |
| Duplicate dialog with wider card gaps | 961 and 960 | 21.49% |
| Phone Hold popup, accepted control | 760 and 844 | 0.56% |

For a small pilot, use Go's `image/png` to decode both captures and compare the pixels on a common CSS-pixel grid. Record dimension differences up front. Compare the overlap at the same origin and highlight the unmatched borders for unequal rectangles when the origin is known. If the captures have different scopes, report that and fix the capture. Resizing or best-fit alignment would hide some of the size and placement changes gx cares about. Compare decoded pixels for exact equality. Leave that status as evidence of raster equality in the captured area. A changed pixel sends the region to review because the mock rules call for visible differences and allow approved deviations. Keep the original files and carry forward the skill's `unchecked` rule for unreadable, blank or broken evidence. [Go PNG package](https://pkg.go.dev/image/png), [Mock check verdict rules](../../skills/gx-ui-check/MOCK-CHECK.md).

Produce the original pair, an overlay or contrasting diff, and a list of image-space boxes with changed-pixel counts. Start with occupied tiles joined to neighboring tiles or connected components on the binary diff. Merge nearby glyph-sized boxes for the presentation, then add padding to show context. Count original changed pixels before merging or padding. Use the same box and magnification on both original images. Keep a full-state diff and report how many regions were omitted from the initial view if a summary is capped. A ratio across the entire screen is a poor way to rank a small label, and a single enclosing box around scattered noise can send the reviewer back to scanning the entire screen. Connected-component bounding boxes are an established technique. A tile or component pass over the existing PNGs is enough for the pilot. [OpenCV connected-component statistics](https://docs.opencv.org/4.x/d3/dc0/group__imgproc__shape.html), [Go PNG package](https://pkg.go.dev/image/png).

If repeat captures show that exact pixels produce too much review noise, test a pinned perceptual comparator on the same pairs:

- `threshold` decides how different two corresponding colors may be before the comparator counts that pixel. `maxDiffPixels` and `maxDiffPixelRatio` are Playwright's allowance for how many classified pixels may differ. A higher color threshold can erase low-contrast differences, and a global count or ratio can let a localized change through. Record the chosen settings separately. Playwright documents a default threshold of 0.2. [Playwright screenshot assertion options](https://playwright.dev/docs/api/class-pageassertions#page-assertions-to-have-screenshot-1).
- Pixelmatch takes same-size decoded images and can emit a transparent difference mask. Its upstream default threshold is 0.1 and `includeAA` defaults to false, which means it attempts to ignore antialiasing. That can matter for subtle type changes. Keep a strict view available or check font weight directly. Upstream v8 changed its color metric and added a sliding-window count and `ignoreMask`. Playwright documents its own YIQ threshold. Check and pin versions before transferring any settings. Use a local density score to prioritize review if it helps, and keep region coordinates. Install a comparator only if the pilot shows that it reduces noise while keeping the changes gx needs. [Pixelmatch docs and CLI](https://github.com/mapbox/pixelmatch), [upstream release notes](https://github.com/mapbox/pixelmatch/releases), [Playwright visual comparisons](https://playwright.dev/docs/test-snapshots#maxdiffpixels-and-threshold).

## Textual layout snapshots

Save a versioned JSON record alongside each PNG. Include mock and state identity, source revision, viewport and scroll position, screenshot scope and origin, and the measurements keyed by logical element or relationship. Keep fractional CSS pixels in the record and round only for display. Include a status and reason when a measurement is ambiguous or unavailable.

Use gx's existing `data-mock-part` as the first mapping when both sides have a unique rendered anchor. Within a part, match a unique role and accessible name or a stable fixture key. Allow an explicit mock selector and built selector when their markup differs. Use a state-wide control inventory or a closed region for missing and extra controls. A comparison restricted to successfully paired elements cannot detect everything that was added. Playwright's ARIA snapshot assertion allows extra children by default. Use scoped strict matching or an explicit count when the requirement is absence. [gx mock comparison](../../skills/gx-ui-check/MOCK-CHECK.md), [ARIA snapshot strict matching](https://playwright.dev/docs/aria-snapshots#strict-matching).

An example of the reviewer-facing output, using values observed in the synthetic test below:

```text
Property                            Mock   Built
All projects control count             0       1
Hold popup left minus sidebar left   0px   -12px
Duplicate reason font weight         400     700
Gap between consecutive cards        4px    12px
```

Compute the popup offset from the two bounds in the same viewport, including when a popup uses a portal. Compute the gap from `next.top - current.bottom` to include margins and other layout effects. Read `font-weight` on the element that bears the text. Pair each difference with its screenshot region and how each side resolved. Avoid exposing a raw DOM dump as the default reviewer input. Different wrappers can produce the same rendered layout. [CSSOM measurements](https://www.w3.org/TR/cssom-view/), [CSSOM resolved styles](https://drafts.csswg.org/cssom/#dom-window-getcomputedstyle).

## Measure the known misses

Use read-only DOM evidence alongside the screenshots. A Playwright locator can check presence or computed CSS. `getBoundingClientRect()` gives viewport-relative border-box edges. `getComputedStyle()` gives resolved CSS values. Compare matching elements and relationships in CSS pixels and keep the test focused on the design requirement. Identical markup, class names and CSS declarations are unnecessary when the rendered relationship matches. [Playwright locator assertions](https://playwright.dev/docs/api/class-locatorassertions), [CSSOM resolved styles](https://drafts.csswg.org/cssom/#dom-window-getcomputedstyle), [CSSOM View geometry](https://drafts.csswg.org/cssom-view/#dom-element-getboundingclientrect).

| Historical defect | Evidence to collect |
| --- | --- |
| Hold popup crosses the sidebar's left edge | Screenshot of the open state. Record the signed distance `popup.left - sidebar.left` in the mock and built state. |
| Empty page shows a filter row | State screenshot. Record visible filter-row count and empty-message position. Check visible UI because a hidden node can still be in the DOM. |
| Duplicate dialog reason labels are bold | Matching crops around the reason list. Read resolved `font-weight` on the text-bearing element on each side, with font family and size available for diagnosis. |
| Dialog card gap is 12px instead of 4px | Dialog crop. Calculate `next.top - current.bottom` for each pair of adjacent cards in visual order. The measured gap covers margins and other layout effects as well as CSS `gap`. |

An individual assertion can enforce a documented expectation, such as no visible filter on the empty state. A broad comparison of all computed properties would report implementation choices the design never specified. Keep screenshot review for clipping, stacking, wrapping, paint and other visible details that the selected measurements may omit. If a selector or comparable element cannot be identified, state which measurement was unavailable and use the applicable capture evidence.

## Existing tools

| Tool | What it provides | Fit for gx |
| --- | --- | --- |
| Playwright boxed ARIA snapshot | A YAML or JSON tree of accessible roles and names with viewport-relative boxes. Use `locator.ariaSnapshot({ boxes: true })` or `locator.ariaSnapshotJSON({ boxes: true })`. | Best starting point. gx already uses Playwright, and its web tests lock version 1.64.1. Supplement it with DOM reads for presentational elements and style. Confirm the separate screenshot CLI supports the methods before integrating. [Locator API](https://playwright.dev/docs/api/class-locator#locator-aria-snapshot-json), [gx lockfile](../../webui/pnpm-lock.yaml). |
| Figma MCP metadata and Code Connect | `get_metadata` returns a lightweight XML layer tree with IDs, names, types, positions and sizes. `get_design_context` adds design-to-code context. Code Connect ties a design component to its implementation snippet and property mappings. | The metadata tree is the closest analogy for the output. Code Connect is a precedent for shared IDs. Both describe the design or its intended implementation. Capture the rendered app separately. [Figma tools](https://developers.figma.com/docs/figma-mcp-server/tools-and-prompts/), [Code Connect](https://developers.figma.com/docs/code-connect/), [Figma REST node fields](https://developers.figma.com/docs/rest-api/file-node-types/). |
| Galen Framework | A layout assertion language for named objects, spatial relationships, size, and counts. `galen dump` collects measurements and `galen generate` derives specs from them. | Closest precedent for text describing layout rules. It can check another page with corresponding locators. gx can use the same idea with its existing browser tools. [Galen CLI](https://galenframework.com/docs/reference-working-in-command-line/), [JavaScript API](https://galenframework.com/docs/reference-galen-javascript-api/), [spec language](https://galenframework.com/docs/reference-galen-spec-language-guide/). |
| TestivAI | Its Playwright witness pairs PNGs with DOM and element maps containing boxes and selected computed styles. A named baseline produces a comparison report. | Closest open-source package to evaluate if gx wants the full capture and reporting workflow. Different mock and built markup still need a correspondence rule. [Capture and report schema](https://testiv.ai/docs/how-it-works/), [Playwright adapter](https://testiv.ai/docs/frameworks/playwright/), [source](https://github.com/testivai/testivai-oss). |
| Chromium DOMSnapshot | `DOMSnapshot.captureSnapshot` returns flattened DOM, layout, text boxes, a computed-style allowlist, and optional paint order. | A richer diagnostic source if browser-standard reads are insufficient. Indexed tables and node identity belong to a single capture, so a useful comparison still needs a smaller projection and matching. [CDP protocol](https://chromedevtools.github.io/devtools-protocol/tot/DOMSnapshot/). |

A future Figma adapter could map a frame's REST node tree into the same layout record. The documented files endpoint can select specific nodes and pin a file version. It uses authenticated Figma access with `file_content:read`. The HTML mocks already provide a locally renderable source for this pilot. The hosted Figma MCP and REST API have their own access and terms. [File endpoints](https://developers.figma.com/docs/rest-api/file-endpoints/), [MCP setup](https://developers.figma.com/docs/figma-mcp-server/), [Figma developer terms](https://www.figma.com/legal/developer-terms/).

## Sample wording and approved deviations

Start with matching fixture data where the mock and built UI can render it. Preserve unmodified screenshots. For `data-mock-sample`, wording may vary while placement, wrapping, clipping, style and surrounding layout remain in scope. A whole-element mask would cover some of that evidence. If wording noise obscures other regions, keep an optional secondary comparison with only a reviewed text region ignored. Report the ignored coordinates and check the original node's bounds and type separately. A moved or enlarged text region needs review before accepting a larger mask.

For an approved deviation, record the decision and apply it to the specific state, element and property or observed region it covers. Keep nearby differences visible. A Playwright `mask` paints each locator's full rectangle, and `style` or `stylePath` can alter the screenshot render. These options fit stable baseline captures of known volatile content. The current gx mock check forbids injecting styles or attributes into the built page. For the mock comparison, any optional suppression should apply to the offline diff and leave the original captures intact. [Mock check instructions](../../skills/gx-ui-check/MOCK-CHECK.md), [Playwright capture options](https://playwright.dev/docs/api/class-page#page-screenshot), [Playwright screenshot assertion options](https://playwright.dev/docs/api/class-pageassertions#page-assertions-to-have-screenshot-1).

Range rectangles and scroll dimensions can flag changes in wrapping and overflow. They describe geometry. Inspect the PNG to judge clipping, occlusion, and what actually painted. [CSSOM range rectangles](https://drafts.csswg.org/cssom-view/#dom-range-getclientrects).

## Instructions for the reviewer

Earlier gx research proposed labeled crops, a short checklist and separate questions for position, spacing, type and extra elements. Anthropic's cookbook demonstrates crop and zoom on fine chart details. In a separate experiment by the maker of Argos, Haiku 4.5 flagged 67 of 144 synthetic changes on 800×600 captures with the image pair, and 128 of 144 with an added diff. Its false alarms on 24 identical pairs increased from zero to one. The DiffSpot preprint found open-ended identification of isolated CSS changes difficult across the models it tested. These studies support testing region evidence and measuring correct explanations on gx. They tested different tasks and models from the gx replays. [Earlier gx research](https://github.com/elentok/gx/blob/98e14cb3870beabbf74227d0384177e78edff613/docs/research/usage-cost-watch-verify-cost-19-haiku-prompting-guidance.md#images-and-screenshot-comparison), [Anthropic crop tool](https://platform.claude.com/cookbook/multimodal-crop-tool), [Argos experiment](https://argos-ci.com/blog/ai-models-spot-ui-changes), [DiffSpot preprint](https://arxiv.org/abs/2605.29615).

> Confirm the state, viewport, scroll and interaction. Open the mock and built whole-state images at the same scale. Check for missing or extra controls and look at position relative to nearby elements. Use the colored overlay to find regions. Open the same padded crop on both original images to identify what changed. Check placement, spacing, type and content. Use the supplied DOM measurements for numeric claims. If a region is sample wording or covered by a documented deviation, name the element and decision. Scan the whole state for changes outside the highlighted boxes. Record each finding as state, element, expected, actual and evidence. Use `unchecked` with the reason when the required visual evidence is unavailable. A pass needs a reviewed state and an explanation for any reported candidate differences.

Keep the brief short and include the actual images, crop coordinates, measurements and decisions for this state. OpenAI documents limits on small detail and precise localization in vision models. Native-scale crops and measured geometry fit those limits. This is a proposed reviewer prompt. Its effect on gx verdicts and time needs testing with the same model and tool runner as the control. [OpenAI vision guide](https://developers.openai.com/api/docs/guides/images-vision#limitations).

## Keep design approval and regression baselines distinct

For design review, the approved mock stays the expected design and code produces evidence for the verifier. A nonzero diff can contain approved wording or visual noise. A zero diff applies only to the captured region and state. Keep the mock and the review decision as evidence of approval.

For a recurring regression check, generate a baseline from the approved implementation in the same pinned Playwright environment used in CI, with fixed fixture state and explicit screenshot scope. `expect(page).toHaveScreenshot()` and its locator counterpart wait for consecutive stable images and then compare with the stored reference. Inspect baseline updates as reviewed test changes. Since Playwright can create or update a baseline from actual output, that workflow should start after design approval. The repository already declares `@playwright/test`. [Playwright visual comparisons and snapshot updates](https://playwright.dev/docs/test-snapshots), [page screenshot assertion](https://playwright.dev/docs/api/class-pageassertions#page-assertions-to-have-screenshot-1), [gx web dependencies](../../webui/package.json).

## Pilot

1. Obtain matched full-state captures for the four historical visual failures and accepted or fixed controls. Include a repeat capture, an untagged extra control, a saved phone state, a hand-written state, and a scoped approved deviation adjacent to a true defect. Include sample wording changes with and without wrapping, and an unavailable screenshot that should produce `unchecked`.
2. With the same model, runner, images, and decision records, compare current instructions, the short reviewer prompt, then the prompt with diff and crops, and finally with text measurements. Use fresh sessions and shuffle cases. Keep old verdicts and mutation names out of reviewer inputs. Keep any comparator settings fixed on a holdout.
3. Score the right defect and location, missed defects, false alarms on accepted differences, ambiguous matches, `unchecked`, review time, and cost. Track capture and fixture errors separately. Use clean and changed cases before making any measurement a gate or changing the verifier model.

The pixel probe used five existing Terra capture pairs. The Playwright 1.64.1 Chromium probe used two synthetic pages with different markup and hand-picked elements. It confirmed extraction of the example control, offset, weight, and gap. Automatic matching on the actual gx states and the effect on Haiku or Terra's verdicts still need a replay. The existing comparison products were reviewed using primary sources.

## Probe commands

### Raw pixel comparison

These paths identify the saved local Terra artifacts. Replace the inputs with the corresponding rerun captures if the temporary directories have expired. Save the code below as `screenshot-diff-probe.go` in the scratch directory.

```zsh
scratch=/private/tmp/gx-terra.1jBlSRR1
probe="$scratch/screenshot-diff-probe.go"
filter_pair=/private/tmp/gxtr-pvqk5df9/verify83
labels_pair=/private/tmp/gxtr-yejlutv4/verify73
spacing_pair=/private/tmp/gxtr-jw9um_9z/duplicate
hold_pair="$scratch/hk/rr-usage-non-subscription-impl-item-34/hold"
phone_pair="$hold_pair-phone"

sips -g pixelWidth -g pixelHeight "$filter_pair-mock.png" "$filter_pair-built.png" "$labels_pair-mock.png" "$labels_pair-built.png" "$spacing_pair-mock.png" "$spacing_pair-built.png" "$hold_pair-mock.png" "$hold_pair-built.png" "$phone_pair-mock.png" "$phone_pair-built.png"
go run "$probe" "$spacing_pair-mock.png" "$spacing_pair-built.png" "$scratch/spacing-highlight.png"
go run "$probe" "$filter_pair-mock.png" "$filter_pair-built.png" "$scratch/filter-highlight.png"
go run "$probe" "$labels_pair-mock.png" "$labels_pair-built.png" "$scratch/bold-highlight.png"
go run "$probe" "$hold_pair-mock.png" "$hold_pair-built.png" "$scratch/popup-highlight.png"
go run "$probe" "$phone_pair-mock.png" "$phone_pair-built.png" "$scratch/phone-highlight.png"
```

```go
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
)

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

func main() {
	mock, built := load(os.Args[1]), load(os.Args[2])
	width := min(mock.Bounds().Dx(), built.Bounds().Dx())
	height := min(mock.Bounds().Dy(), built.Bounds().Dy())
	diff := image.NewNRGBA(image.Rect(0, 0, width, height))
	changed := 0
	for y := range height {
		for x := range width {
			a, b := mock.NRGBAAt(x, y), built.NRGBAAt(x, y)
			if a != b {
				changed++
				diff.SetNRGBA(x, y, color.NRGBA{R: 255, B: 100, A: 255})
				continue
			}
			shade := 170 + uint8((int(a.R)+int(a.G)+int(a.B))/9)
			diff.SetNRGBA(x, y, color.NRGBA{R: shade, G: shade, B: shade, A: 255})
		}
	}
	file, err := os.Create(os.Args[3])
	if err != nil {
		panic(err)
	}
	defer file.Close()
	if err := png.Encode(file, diff); err != nil {
		panic(err)
	}
	fmt.Printf("mock %v, built %v, top-left overlap %dx%d, %d exact mismatches (%.2f%%)\n", mock.Bounds().Size(), built.Bounds().Size(), width, height, changed, 100*float64(changed)/float64(width*height))
}
```

### Text and measurements from Playwright

Save the script below as `gx-visual-structure-probe.cjs` in a scratch directory. Point `core` to the installed Playwright Core 1.64.1 module used by the checkout. The probe launched a temporary browser with synthetic HTML and closed it at the end. The first attempt hit a macOS Mach-port restriction in the command sandbox. The same local command succeeded with an approved process launch. It reported the extra control and the popup displacement in the boxed ARIA output. Explicit DOM reads returned the expected font weights and gaps.

```sh
scratch=/private/tmp
replay=/private/tmp/gx-terra.1jBlSRR1
core=$(printf '%s\n' "$replay"/hk/rr-optimize-triage-impl-item-94a14/wt/*/webui/node_modules/.pnpm/playwright-core@1.64.1/node_modules/playwright-core)
node "$scratch/gx-visual-structure-probe.cjs" "$core"
```

```js
const { chromium } = require(process.argv[2]);

async function run() {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 640, height: 400 } });
    for (const built of [false, true]) {
      const first = '<article data-mock-part="card-one">First</article>';
      const second = '<article data-mock-part="card-two">Second</article>';
      await page.setContent(`
        <style>
          body { margin: 0; }
          section { margin-left: 20px; }
          aside { margin-left: 20px; height: 20px; }
          #popup { position: absolute; left: ${built ? 8 : 20}px; top: 20px; }
          #reason { font-weight: ${built ? 700 : 400}; }
          article + article { margin-top: ${built ? 12 : 4}px; }
        </style>
        <aside data-mock-part="sidebar" aria-label="Sidebar"></aside>
        <button id="popup">Hold options</button>
        <section aria-label="Follow-ups" style="margin-top: 40px">
          ${built ? '<button>All projects</button>' : ''}
          <p>No follow-ups yet</p>
          <button id="reason">Duplicate</button>
          ${built ? `<div>${first}${second}</div>` : `${first}${second}`}
        </section>`);
      const tree = await page.locator('body').ariaSnapshot({ boxes: true });
      const measurements = await page.evaluate(() => {
        const box = (selector) => document.querySelector(selector).getBoundingClientRect();
        return {
          popupOffset: box('#popup').left - box('[data-mock-part=sidebar]').left,
          reasonWeight: getComputedStyle(document.querySelector('#reason')).fontWeight,
          cardGap: box('[data-mock-part=card-two]').top - box('[data-mock-part=card-one]').bottom,
        };
      });
      const filters = await page.getByRole('button', { name: 'All projects' }).count();
      console.log(built ? 'BUILT' : 'MOCK', '\n' + tree, '\n', { filters, ...measurements });
    }
  } finally {
    await browser.close();
  }
}

run().catch(error => { console.error(error); process.exitCode = 1; });
```
