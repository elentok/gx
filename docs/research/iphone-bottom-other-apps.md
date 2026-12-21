# iPhone bottom edge: platform facts, other apps, options for gx

Map ticket `gx:iphone-bottom/01` (other-apps-edge-research). Checked 2026-12-21.
Question: how do other apps and the platform keep edge-pinned controls clear of the rounded corners, the home indicator, the status bar and the notch, and what options does that give gx's web UI?

Legend: **[verified]** = read in the cited source. **[secondary]** = found through a search result or a forum or bug thread I did not read in full. **[unverified]** = my inference or memory, no source read. **[waiting for the Person]** = needs a device probe I cannot run (see `Probe commands`).

## Short answer

- The two screenshots show the cause: the Home Screen app's page runs to the bottom screen edge, and gx puts a 12px-padded rectangle with a small radius into a corner that curves more than that. The card's bottom corners and the "+ New" button sit inside the screen's rounded corner.
- The map Note "insets are 0 without `viewport-fit=cover`" is **not confirmed by any primary source I could read**. WebKit says the default `auto` makes the browser inset the page itself, which is consistent with 0 but never says "0". In a Home Screen app the screenshots show the page already reaches the bottom edge, so the real inset value there is **[waiting for the Person]**.
- Recommended: add `viewport-fit=cover` and make the inset real (after a device probe), then use a **floating card lifted by `max(margin, inset)` with bottom radius concentric to the screen corner** for the composer (option B), and a **full-bleed footer bar with inset-padded content** for the sidebar's "+ New" row (option A). Raising the constant padding without the inset (option D) is the quick workaround, not the correct fix.

## Platform facts

### `viewport-fit`

- MDN: `auto` "Doesn't affect the initial layout viewport, and the whole web page is viewable."; `contain` "The viewport is scaled to fit the largest rectangle inscribed within the display."; `cover` "The viewport is scaled to fill the device display. It's highly recommended to use the safe area inset variables to ensure that important content doesn't end up outside the display." [verified] https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/meta/name/viewport
- WebKit, "Designing Websites for iPhone X": the default `auto` gives automatic insetting, with the page's background colour filling the safe-area insets; `cover` turns that automatic inset off so the page lays out across the full screen. [verified] https://webkit.org/blog/7929/designing-websites-for-iphone-x/
- Same post: `env(safe-area-inset-top|right|bottom|left)` return the current safe-area inset on each side; add `env(safe-area-inset-bottom)` padding to elements with important content so the Home indicator does not obscure them; combine with `max()` to keep a minimum margin as well; `env()` replaced `constant()`. [verified]
- The post does **not** say that the insets are 0 without `viewport-fit=cover`. Only "in portrait, `env(safe-area-inset-left)` resolves to 0px" is stated. So the map Note's claim is an inference from "auto = the UA already insets the page". [verified that the claim is absent from the source]
- MDN `env()`: the `safe-area-inset-*` values are "0 if the viewport is a rectangle and no features — such as toolbars or dynamic keyboards — are occupying viewport space; otherwise, it is a px value greater than 0." Its sticky-footer example is `padding: 1em 1em calc(1em + env(safe-area-inset-bottom))`. [verified] https://developer.mozilla.org/en-US/docs/Web/CSS/env
- Home Screen app (`"display": "standalone"`), portrait and landscape, iPhone and iPad: no primary source I read gives the inset values per mode. A WebKit bug from a Flutter app in a Home Screen app with `viewport-fit=cover` and `black-translucent` reports `env(safe-area-inset-top) = 62px`, `env(safe-area-inset-bottom) = 34px` on an iPhone 16 Pro, iOS 26.3.1, and later reports of a letterboxed or shortened viewport on iOS 27 betas and iOS 27.3 (a strip below the page that CSS cannot paint, depending on when the icon was added and on `black-translucent`). It is NEW and unresolved. [secondary, read in full] https://bugs.webkit.org/show_bug.cgi?id=313800
- iPad: **[unverified]**. No source read. The inset is expected to be small or 0 at the bottom (the iPad's home indicator is a thin bar, corners are smaller), but this was not checked.
- Today's gx: `webui/index.html:5` has no `viewport-fit=cover`. Whether `env(safe-area-inset-bottom)` is 0 in gx's Home Screen app today is **[waiting for the Person]**. The screenshots show the page background continuing to the bottom screen edge, which suggests the view is full height at the bottom even without `cover`; the top is different (see below).

### Top edge: status bar and `theme-color`

- Apple, Safari HTML reference: `apple-mobile-web-app-status-bar-style` has no effect unless `apple-mobile-web-app-capable` is `yes`. `default`: "the status bar appears normal", content below the status bar. `black`: black status bar, content below it. `black-translucent`: the status bar is "black and translucent", content "is displayed on the entire screen, partially obscured by the status bar". [verified] https://developer.apple.com/library/archive/documentation/AppleApplications/Reference/SafariHTMLRef/Articles/MetaTags.html
- The screenshots: the web view starts about 60pt down, under the status bar; the status-bar strip is painted in the page's dark colour (screenshot 2) or black (screenshot 1, behind the status text). That fits the `default` style (content below the bar), not `black-translucent`. [unverified; read from the pixels]
- What `theme-color` does in a Home Screen app on current iOS: **[unverified]**. I found no primary source that says so. Do not rely on it for the top strip.

### Safari's bottom toolbar (iOS 26) and the keyboard

gx runs as a Home Screen app, where Safari's toolbar does not exist, so this matters only if gx is also opened in a Safari tab.

- A WebKit bug, "REGRESSION (iOS 26): Dialog backdrop looks weird, as it doesn't extend below address bar": reporters expected `viewport-fit=cover` to make the viewport the entire screen; a WebKit engineer wrote "we believe that this obvious solution would break more websites than it would fix"; marked RESOLVED FIXED 2025-11-30 and disputed by the reporter. [secondary, read] https://bugs.webkit.org/show_bug.cgi?id=300965
- Developer-forum threads say iOS 26 Safari will not render `position: fixed` or `sticky` content below the browser controls at the bottom; a 26.1 beta release note lists a fix for a bottom gap on layouts with viewport-sized fixed containers. [secondary, from search snippets only] https://developer.apple.com/forums/thread/800798, https://webkit.org/?p=17541
- A spike by a third party reports that `env(safe-area-inset-bottom)` does not describe the Safari UI and a bottom sheet must sit within about 3px of the viewport bottom to cover the toolbar area. [secondary, read] https://stevenocchipinti.github.io/liquid-glass-spike
- Keyboard: a WebKit comment says `safe-area-inset-bottom` does not update while the keyboard is visible. [secondary, from a search snippet, not read; no URL I could open] Practical rule: pad with `max(margin, env(safe-area-inset-bottom))` only when the keyboard is closed; with the keyboard open the home-indicator gap is gone, so a constant inset would leave a wasted gap. How gx's composer behaves with the keyboard open in the Home Screen app is **[waiting for the Person]**.
- `interactive-widget=resizes-content` is in the viewport meta of ChatGPT web and Slack web (see below). Whether iOS Safari honours it: **[unverified]**.

### Apple's design guidance

- HIG Layout: "A safe area defines the area within a window that isn't covered on the edge by a hardware feature or another view within the window, like a toolbar, tab bar, or status bar. Respecting the safe area is essential..."; "For full-screen background content, be sure to extend it underneath sidebars, toolbars, and tab bars to fit the entire screen or window." The page does not mention the home indicator or rounded corners. [verified] https://developer.apple.com/design/human-interface-guidelines/layout (read through its JSON: https://developer.apple.com/tutorials/data/design/human-interface-guidelines/layout.json)
- HIG Tab bars (iOS): "A tab bar floats above content at the bottom of the screen. Its items rest on a Liquid Glass background that allows content beneath to peek through." [verified] https://developer.apple.com/design/human-interface-guidelines/tab-bars
- WWDC25 session 356 "Get to know the new design system": three shape types, fixed, capsule (radius = half the height) and concentric (radius = parent radius minus padding); "For phone layouts, use a capsule with extra margin to create space near the screen edge."; "For iPad and Mac, use a concentric shape that aligns with the window edge for better balance."; Apple's hardware "consistent bezel ... curvature, size, and proportion aligning". The transcript gives no hardware corner radius value. [verified] https://developer.apple.com/videos/play/wwdc2025/356/
- A forum post says the same session advises that the outermost view's radius should match the iPhone's corners. [secondary] https://developer.apple.com/forums/thread/787691
- The iPhone screen corner radius value (for example 55pt on an iPhone 16 Pro): **[unverified]**, no Apple source read. It differs by model.

## How other apps do it

Method: web apps were probed by fetching the page with an iPhone user agent and reading the viewport meta and the linked CSS (commands below); native apps from vendor text. I could not look at any app's rendered screen, so the "floating card or full width" verdict is **[unverified]** unless stated.

| App | What I could verify | Composer shape | Sidebar or bottom row |
|---|---|---|---|
| Slack iOS 26 | Slack's blog: "A redesigned composer with a new glass-capsule design"; "Floating search moved to the bottom navigation with a consistent glass treatment"; content extends to the top and bottom vertical edges. [verified] https://slack.com/blog/news/redesigning-slack-ios26 | Floating capsule (from the blog wording) | Bottom tab bar, floating glass |
| Slack web | Viewport meta is `width=device-width, initial-scale=1, viewport-fit=cover, interactive-widget=resizes-content`. [verified, probe 3] | Not seen. [unverified] | Not seen. [unverified] |
| ChatGPT web | Viewport meta is `width=device-width, initial-scale=1, maximum-scale=1, viewport-fit=cover, interactive-widget=resizes-content`. [verified, probe 1] Its CSS has many `env(safe-area-inset-bottom)` rules, in these forms: `padding-bottom: max(env(safe-area-inset-bottom), 12px)` and `16px`; `padding-bottom: calc(1.5rem + env(safe-area-inset-bottom))`; a mobile dialog with `bottom: max(var(--spacing)*2, env(safe-area-inset-bottom)); border-radius: 36px` (a floating card lifted by the inset, with a large radius); a mobile sheet with `border-radius: 40px 40px 0 0; padding-bottom: env(safe-area-inset-bottom); bottom: 0` (a full-bleed sheet whose content is padded). [verified, probe 2] These are utility and dialog classes; which one is the composer I did not trace. | Unknown which rule is the composer. [unverified] | Unknown |
| Discord web | The `/app` shell has `width=device-width, initial-scale=1.0, maximum-scale=3.0`, no `viewport-fit=cover`, and no `safe-area-inset` text in the HTML. [verified, probe 4] The app CSS is not read. | Not seen. [unverified] | Not seen. [unverified] |
| Claude web | `claude.ai` answered HTTP 403 to the probe; nothing read. [unverified] | | |
| Apple Messages (iOS 26) | Apple and MacRumors coverage describe the Liquid Glass redesign but not the input bar's placement. [verified that they are silent] | Unknown. [unverified] | |
| WhatsApp, native ChatGPT, native Claude | Nothing found. [unverified] | | |
| Apple Music, News, Podcasts (iOS 26) | HIG: the tab bar "floats above content at the bottom of the screen" on Liquid Glass. [verified] | | Floating bar, not a full-width one |

What the verified facts show together:

- Two big web chat apps (ChatGPT, Slack) opt in to `viewport-fit=cover`, so they use the inset values; Discord's shell does not.
- ChatGPT's CSS uses the `max(env(safe-area-inset-bottom), N)` pattern the WebKit post recommends, in both the "padded content" and the "floating, lifted by the inset" form, with large radii (36px to 40px) on mobile cards and sheets.
- Apple's guidance for phones is a capsule with extra margin near the screen edge, and a floating bar on glass, not a rectangle with a 12px margin.
- A sidebar footer row with its own corner-aware layout: no source found for any app. The Apple rule that fits is "extend the background to the edge, keep controls inside the safe area".

## Options for gx

Common to all: the composer is `webui/src/design/ComposerCard.tsx` (bottom padding at line 89, side insets at line 17) and the sidebar footer holds the "+ New" row. Every option that uses the inset needs `viewport-fit=cover` in `webui/index.html:5` (or a device probe that proves the inset is already non-zero).

### A. Full-bleed bottom bar, padded content

- Changes: the composer's (and the sidebar footer's) container background and top border run to the bottom and side screen edges. The card or the row inside gets `padding-bottom: max(12px, env(safe-area-inset-bottom))` and side padding `max(12px, env(safe-area-inset-left|right))`. No card shape changes.
- Drawbacks: it loses the floating-card look (the composer would be a bar); on a screen whose corner is rounded, the bar's own corners are cut by the hardware, which is invisible if its background matches the page. Content near the corner still needs enough side padding, so the "+ New" button must be at least about 20pt from the edge.
- Used by: sheets in ChatGPT web (`border-radius:40px 40px 0 0`, padded by the inset) [verified]; classic iOS toolbars and the HIG's "extend background under bars" rule [verified]. Best fit for the sidebar footer, because it already runs full width (screenshot 2).

### B. Floating card lifted by `max(margin, inset)`, concentric bottom radius

- Changes: keep the card; set `bottom: max(12px, env(safe-area-inset-bottom))` plus a side margin of about 12px to 16px; raise the card radius (for example 24px to 28px) so it is concentric with the corner (outer radius minus margin). Needs `viewport-fit=cover` so the inset is real.
- Drawbacks: the page below the card shows through (a strip of page background under the card), so scrolled content can appear in it; a larger radius takes room from the text field; the right radius depends on the device (the corner radius is **[unverified]** and model-specific). With the keyboard open the inset may be stale (**[secondary]**).
- Used by: Slack iOS 26 glass-capsule composer [verified, by Slack's blog]; ChatGPT web's mobile dialog `bottom:max(8px, env(safe-area-inset-bottom)); border-radius:36px` [verified for that dialog, not traced to the composer]; Apple's "capsule with extra margin" [verified].

### C. Card with a bigger bottom radius that follows the screen curve

- Changes: asymmetric radii, for example `border-radius: 16px 16px 28px 28px`, with the bottom corners sized to the hardware corner minus the margin; the lift is still the inset.
- Drawbacks: asymmetric, so it looks odd on iPad and on desktop (needs a media query); the number is guesswork without a device radius, and a wrong number looks worse than a plain card; the sidebar "+ New" row cannot use it.
- Used by: no source found for an app doing exactly this. It is the "concentric shape" idea from WWDC25 applied by hand. [unverified as an app pattern]

### D. Quick workaround: larger constant padding, no `viewport-fit`

- Changes: replace `calc(12px + env(...))` with a constant (about 24px).
- Drawbacks: not the correct fix. It ignores the actual inset and the device, wastes space on iPad and home-button iPhones, and stays wrong when the keyboard opens. Keep it only if the device probe shows `viewport-fit=cover` misbehaves in the Home Screen app (see the WebKit bug above).
- Used by: no app evidence.

### Recommendation

- Composer: option B. It matches Apple's phone guidance and the ChatGPT and Slack evidence, and it is the only option that fixes the corner clearance for every device through the inset.
- Sidebar footer: option A. The row is already full width; add inset-aware padding so "+ New" clears the corner.
- Before the spec: run the device probe below (inset values in the Home Screen app, with and without `viewport-fit=cover`, keyboard open and closed), because the WebKit bug 313800 shows `viewport-fit=cover` plus `black-translucent` is risky in Home Screen apps on iOS 26 and 27 betas. If `cover` breaks the layout, fall back to option D until the platform is fixed, and say so in the spec.

## Probe commands

The four probes below fetched public pages with an iPhone user agent. Each ran once, in this order. `claude.ai` returned HTTP 403, so the same command for it is not listed as a result.

```sh
SCRATCH=/private/tmp/claude-501/s/258726482660/scratchpad
UA='Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1'
curl -sL -m 20 -A "$UA" https://chatgpt.com/ -o $SCRATCH/chatgpt.html -w "%{http_code}\n"
curl -sL -m 20 -A "$UA" https://discord.com/app -o $SCRATCH/discord.html -w "%{http_code}\n"
curl -sL -m 20 -A "$UA" https://app.slack.com/client -o $SCRATCH/slack.html -w "%{http_code}\n"
rg -o -i "<meta[^>]*viewport[^>]*>" $SCRATCH/chatgpt.html $SCRATCH/discord.html $SCRATCH/slack.html
```

ChatGPT's linked CSS (the file names change with every deploy, so read them from the HTML first):

```sh
rg -o 'href="[^"]+\.css"' $SCRATCH/chatgpt.html
curl -sL -m 30 https://chatgpt.com<path from the line above> -o $SCRATCH/chatgpt1.css
rg -o ".{0,140}safe-area-inset-bottom.{0,100}" $SCRATCH/chatgpt1.css -m 12
```

### Device probe: waiting for the Person

I cannot run this: it needs the Person's iPhone Home Screen app. It answers: what `env(safe-area-inset-*)` returns in gx's Home Screen app today (without `viewport-fit=cover`), what it returns with it, with the keyboard open and closed, and how tall the visual viewport is compared with the screen.

Needed output: the printed numbers for each case (no secrets are in it). Cases: gx's current `index.html`, then the same page with `viewport-fit=cover` added, each opened from the Home Screen icon, in portrait, with the keyboard closed and open.

Run it as a throwaway page served like gx's mocks (a `gx files url` link), added to the Home Screen, with this body script:

```html
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<div id="out" style="font:14px monospace;white-space:pre"></div>
<input placeholder="focus me to open the keyboard">
<div id="probe" style="position:fixed;visibility:hidden;
  padding:env(safe-area-inset-top) env(safe-area-inset-right) env(safe-area-inset-bottom) env(safe-area-inset-left)"></div>
<script>
  function show() {
    const s = getComputedStyle(document.getElementById('probe'));
    document.getElementById('out').textContent =
      'inset t/r/b/l = ' + [s.paddingTop, s.paddingRight, s.paddingBottom, s.paddingLeft].join(' / ') +
      '\nscreen.height = ' + screen.height +
      '\ninnerHeight = ' + innerHeight +
      '\nvisualViewport.height = ' + visualViewport.height +
      '\nstandalone = ' + navigator.standalone;
  }
  show();
  setInterval(show, 500);
</script>
```

Run it twice: once as written, once with `, viewport-fit=cover` added to the viewport content. The questions it settles: is the inset 0 today, does `cover` give about 34px at the bottom, does the visual viewport stay full height, and does the inset change with the keyboard open.
