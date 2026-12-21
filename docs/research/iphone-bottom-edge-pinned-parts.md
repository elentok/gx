# Edge-pinned parts of the web UI and their safe-area handling

Ticket: `gx:iphone-bottom/02` (edge-pinned-parts). Code read on branch `iphone-bottom-design` at `cdf8f8a99`. Method: reading code (probe commands below). No fixture was run: desktop Chromium has no iOS insets (map Notes), so a fixture would show only layout.

## Summary

- `webui/index.html:5` is `width=device-width, initial-scale=1.0`: no `viewport-fit=cover`. `webui/public/manifest.webmanifest:7` sets `"display": "standalone"`. No `apple-mobile-web-app-status-bar-style` meta exists (`rg` over `webui/index.html`, `webui/gallery.html`, `webui/public/manifest.webmanifest` found none).
- Only three places read `env(safe-area-inset-*)` (probe 1): `design/ComposerCard.tsx:17` (left/right), `ComposerCard.tsx:89` (bottom), `dev/PrototypeSwitcher.css.ts:6` (bottom). Nothing reads `safe-area-inset-top`. No `--safe-*` variable or shared helper exists.
- WebKit, "Designing Websites for iPhone X": the default `viewport-fit` is `auto`, which insets content to the safe area ("Content is automatically inset within the display's safe area so it is not obscured by the rounded corners, or the device's sensor housing"; the inset area shows the page's `background-color`). `cover` turns the automatic insetting off and lays the page out across the full screen. The article does not say what `env()` returns under `auto`; the map Notes say 0 (consistent, not stated by the article). So today the composer's `env()` padding adds nothing, and the whole app is already letterboxed inside the safe area.
- Consequence of `viewport-fit=cover`: every edge-pinned part below that has no inset handling moves under the status bar / Dynamic Island, the rounded corners, the home indicator, or (landscape) the side sensor housing. `100dvh`, `100vh`, `innerHeight` and `visualViewport.height` all grow to the full screen, so every height calculation grows by the inset amounts with no compensation.
- 47 rows in the four tables. Handled today: 3 (composer strip bottom, composer side padding, PrototypeSwitcher). Everything else that touches an edge has no inset handling (a fixed gap or nothing).
- Waiting for the Person (device check, not run): what the status bar does in the Home Screen app under `cover` with no status-bar-style meta (opaque and content below it, or content under it). This decides whether top insets matter in portrait. See "Open questions".

## Where the logic should go (clean fix, not per-part patches)

- Define the four insets once, as CSS variables on `:root` in the global styles (for example `--safe-top: env(safe-area-inset-top)`), next to the `viewport-fit=cover` change, and read them everywhere. `ComposerCard.tsx:17` and `:89` already use the `max(gap, env())` idiom; reuse it.
- Put the inset on the container that owns the edge, not on each child: the sidebar `aside` (`AppShell.tsx:241`) takes top/bottom/left padding; the `Strips` box (`AppShell.tsx:116`) takes top; `DetailPage` (`DetailPage.tsx:39`) takes top via its existing `top` offset and bottom via `PageContainer`; `Modal`'s backdrop (`Modal.tsx:117`) and `BottomSheet`'s panel take side and bottom padding, so ~12 dialogs and ~10 sheets change in one place; `toaster.tsx:15` takes top in its `offsets`.
- `useFillHeight.ts:18` and `useVisualViewportHeight.ts:41-54` need no inset logic: they size to the visual viewport, which under `cover` is the full screen; the owning containers add padding.

## Shell and navigation

| Part | File:line | Edge | Where it shows | Handling today | With `viewport-fit=cover` |
| --- | --- | --- | --- | --- | --- |
| Shell root | `shell/AppShell.tsx:230` (`minH="100dvh"`) | bottom | every page | none | grows to full screen; fine itself, children decide |
| Sidebar `aside` (slide-over) | `AppShell.tsx:241-274`: `h="100dvh"` (257), `position: fixed; top 0; left 0` (268-271), `maxW="100vw"` (256) | top, left, bottom | phone and tablet, when open | none | header row (`AppShell.tsx:282`, `pt="10px"`) sits under the status bar / island; footer (below) sits on the home indicator and bottom rounded corners; landscape left housing covers the left padding. Owner fix: padding on the `aside`. |
| Sidebar `aside` (docked) | `AppShell.tsx:261-265`: `sticky; top 0`, same `h="100dvh"` | top, bottom | desktop only (>= 62em, `useWide.ts:33`) | none | desktop has no insets; no change |
| Sidebar scrim | `AppShell.tsx:232-239`: `fixed; inset 0` | all | phone and tablet, sidebar open | none needed (a dim) | now also covers status bar and indicator area: correct |
| Sidebar header (logo, search, Hide) | `AppShell.tsx:282` `pt="10px" pb="6px" pl="3"` | top, left | sidebar | fixed gap | under the status bar (see aside) |
| Sidebar footer (+ New, Epics, Stats, trays, gear) | `shell/SidebarFooter.tsx:261-271` `p="2"` | bottom, left | sidebar, phone and tablet | fixed gap (8px) | "+ New" row sits inside the bottom rounded corners and on the home indicator: this is the screenshot problem in the map's Initial prompt. Needs bottom/left padding from the aside. |
| Sidebar select bar (replaces footer in select mode) | `shell/SidebarSelect.tsx:407-431`, slot at `:338-347` (`py="10px"`, non-sticky branch) | bottom | sidebar select mode | fixed gap | same as footer |
| Sidebar body (list) | `AppShell.tsx:310-322` (`flex 1; overflowY auto`) | bottom | sidebar | none | last row can scroll under the footer only if footer is pushed; fine once the aside is padded |
| Strips (offline, Claude, spend, disk, new version banners) | `AppShell.tsx:116` `sticky; top 0` (height published as `--shell-strips-height`, `AppShell.tsx:102`) | top | every page, only when a strip shows | none | banners render under the status bar / island; every consumer of `--shell-strips-height` (rows below) inherits the offset once `Strips` pads its top. |
| MascotToggle ("Show sidebar") | `AppShell.tsx:359-362` in flow, `px="4" pt="2"`; `shell/MascotToggle.tsx:25` 40px | top, left | pages without a header; PageHeader also embeds it (`page/PageHeader.tsx:73`) | none (in flow below the strips) | not pinned; moves only if the page top moves. Landscape: left housing. `ticket/AnswerPage.tsx:69` comment calls it "floating" but it is in flow. |
| Page header row | `page/PageHeader.tsx` (no `sticky`/`fixed`, `rg` probe 2) | top | all pages | n/a | scrolls away; not edge-pinned |
| StickyTopContainer / `--top-bar-height` | `ui/top-bar/StickyTopContainer.tsx:49-55` `sticky; top: var(--shell-strips-height)`; publishes `--top-bar-height` (`:37`) | top | gallery only: its only importer is `gallery/registry.tsx:64,606` (probe 3) | none | not used by the app. Consequence: `--top-bar-height` is never set in the app, so `belowTopBar` in `LargeEditor.tsx:129` falls back to `0px` (`useVisualViewportHeight.ts:8`). Dead or stale infrastructure; decide before spending inset work here. |

## Full-height pages (size by `100dvh` or `visualViewport`)

| Part | File:line | Edge | Where it shows | Handling today | With `viewport-fit=cover` |
| --- | --- | --- | --- | --- | --- |
| DetailPage `fill`, pinned | `page/DetailPage.tsx:39-51`: `h = var(--fill-height, 100dvh) - var(--shell-strips-height)`; phone/tablet: `position: fixed; top: strips; left 0; right 0` | top, left, right, bottom | `fill` pages: Design (`design/DesignPage.tsx:252`), Draft (`DraftPage.tsx:363`), Chat draft (`ChatDraftPage.tsx:232`), Agents session (`agents/AgentsPage.tsx:123`), Answer (`ticket/AnswerPage.tsx:54`), Diff (`diff/DiffPage.tsx:837`), Follow-ups when wide (`followups/FollowUpsPage.tsx:485`) | none (fixed to `left/right 0`) | whole page grows to the full screen. Top: header under status bar unless `top` adds `--safe-top`. Bottom: only the composer strip pads for the indicator; pages without a composer (Diff, Answer footer) end on the indicator. Landscape: left/right content under the housing. Owner fix: pad the pinned box. |
| `useFillHeight` | `page/useFillHeight.ts:12-29` sets `--fill-height = Math.round(vv.height)` (`:18`) and scrolls to 0 when the visual viewport pans | height | `fill` pages | none | `vv.height` becomes the full screen; no change needed in the hook. |
| PageContainer `fill` | `ui/PageContainer.tsx:19` `pb="1.5"` (6px) under `p="4"` | bottom | `fill` pages | fixed gap | 6px above the indicator on non-composer pages; composer pages have their own strip padding. |
| `useKeyboardOpen` / `useKeyboardCompact` | `page/useKeyboardOpen.ts:38` `innerHeight - vv.height * vv.scale >= 150` | bottom | phone/tablet with a focused text field | none | gap is still the keyboard (both measures grow together); no break expected. Needs a device check (open question 2). |
| AuthCard (login, setup, crash) | `auth/AuthCard.tsx:8` `minH="100dvh"`, `py` 8/16 | top, bottom | login screens | fixed gap | card is centred, content could sit under the status bar only on a short screen; low risk. |
| Spinner / FullScreenLoader | `ui/spinner/Spinner.tsx:14`, `ui/loader/FullScreenLoader.tsx:10` `minH="70vh"` | none | loading | none | not edge-pinned. |
| HtmlView iframe | `files/HtmlView.tsx:28` `height: calc(100dvh - 200px)` | bottom | file viewer, HTML | none | 200px magic subtraction; grows by the inset, no break. |
| ChatLog bottom area | `design/ChatLog.tsx:78` `maxH="50dvh"` | bottom | session chat | none | grows with the screen; fine. |
| Cost popover / Context badge / Model picker / Working card | `design/CostPopover.tsx:263`, `design/ContextBadge.tsx:162` (`100dvh - 2rem`), `shell/ModelPickerHost.tsx:710` (`100dvh - 160px`), `design/WorkingCard.tsx:350,506` (`60dvh`, `40dvh`) | top, bottom (caps) | popovers on phone | fixed gap | caps use the full screen, so a popover can reach under the status bar or indicator. Chakra positions them; only the cap needs the inset. |
| MoveDialog / CloseDialog | `epic/MoveDialog.tsx:68`, `followups/CloseDialog.tsx:78` `maxH="calc(100vh - 32px)"` | top, bottom | dialogs | fixed gap | `100vh` is the large viewport on iOS; with the keyboard open it already overshoots. Inside `Modal`'s `p="4"`. Low risk. |
| DiffBody virtualizer | `diff/DiffBody.tsx:313` `height: "70vh"` | none | diff, large files | none | not edge-pinned. |

## Composers and sticky bottom bars

| Part | File:line | Edge | Where it shows | Handling today | With `viewport-fit=cover` |
| --- | --- | --- | --- | --- | --- |
| ComposerCard strip | `design/ComposerCard.tsx:85-89` `sticky; bottom 0; pb = compact ? 0 : calc(12px + env(safe-area-inset-bottom))` | bottom | Design composer (`design/Composer.tsx:415`), session/chat composer (`agents/AgentComposer.tsx:271`), chat log (`design/ChatLog.tsx:133`) | `env()` bottom, plus 12px gap; the gap is dropped while the keyboard is open (`useKeyboardCompact`, `:43`) | `env()` starts returning the indicator height: the intended design starts working. Works with keyboard: compact branch drops `env()` too, correct because the keyboard covers the indicator. |
| ComposerCard side inset | `ComposerCard.tsx:16-19,99-100` `max(12px, env(safe-area-inset-left/right))` minus the clipping column's gutter | left, right | same composers, phone | `env()` | landscape inset starts applying; the strip measures its parent's gutters (`:47-77`), so the inset counts from the screen edge. Check on a device that `clipLeft` math holds with a nonzero inset (open question 3). |
| ComposerCard `above` strip (queued strip), NextPromptStrip, WorkingCard | `ComposerCard.tsx:102-112`; `design/NextPromptStrip.tsx:65`, `design/WorkingCard.tsx:405` | bottom | above the composer | inherit the strip | move with the strip; no own handling. |
| SchedulePage save bar | `schedules/SchedulePage.tsx:590-600` `sticky; bottom="4"` (16px) | bottom | Scheduled prompts editor when dirty or new | fixed gap (16px) | sits 16px above the bottom of the scroll box; the box now ends at the screen edge, so the bar overlaps the indicator zone. Needs `max(16px, safe-bottom)`. |
| RecoveryActions footer | `ticket/RecoveryActions.tsx:47` `sticky; bottom 0; py 3` | bottom | ticket page, paused tickets (footer variant) | none (12px padding) | buttons land on the indicator zone if the page scrolls to its end. |
| SelectBar (sticky variant) | `shell/SidebarSelect.tsx:422-430` `sticky; top 0; zIndex sticky` | top | Epics page (`epics/EpicsPage.tsx:318`), Archive (`archive/ArchivePage.tsx:178`) | none (`top: 0`) | sticks to the scroll root top, under the sticky Strips? It uses `top: 0`, not `--shell-strips-height`: it may already sit under a visible strip. Under `cover`, also under the status bar. Should use `var(--shell-strips-height) + safe-top`. |
| DiffFileCard path header | `diff/DiffFileCard.tsx:58-63` `sticky; top 0` inside the diff pane | top | Diff page | none | sticks to the pane (which is inside the pinned `DetailPage`); follows the page's top inset. No own change. |

## Sheets, modals, menus, toasts

| Part | File:line | Edge | Where it shows | Handling today | With `viewport-fit=cover` |
| --- | --- | --- | --- | --- | --- |
| Modal backdrop | `ui/modal/Modal.tsx:117-132` `fixed; inset 0; p="4"; centred` | all | every dialog (about 25 callers; probe 4) | `p="4"` (16px) | centred panels stay inside the 16px padding; landscape side housing can exceed it. Owner fix: backdrop padding `max(16px, env())`. |
| BottomSheet (phone) | `ui/modal/BottomSheet.tsx:90-101`: backdrop `p="0"`, `alignItems flex-end`, overlay from `useVisualViewportHeight`; panel `maxH 80%` or `h = sheetHeight` | bottom, left, right | phone sheets: `stepped/Progress.tsx:168`, `files/FileLinkSheet.tsx:34`, `history/HistoryPopup.tsx:170`, `agents/NewSessionForm.tsx:237`, `claude/SignInHost.tsx:159`, `ui/expandable-text/LargeEditor.tsx:125`, `backlog/BacklogPage.tsx:58`, `shell/RenameHost.tsx:75`, `shell/ConfirmHost.tsx:222`, `shell/InstallSheet.tsx:57` | none | sheet bottom edge is the screen bottom, so the footer buttons sit on the indicator and the panel's bottom corners are square against the screen corners. One fix in `BottomSheet`: panel `pb` (or an inner spacer) = `safe-bottom`, side padding in landscape. |
| `useVisualViewportHeight` | `ui/modal/useVisualViewportHeight.ts:23-55` | top, bottom | all BottomSheets | none; sheet height `min(0.88 * innerHeight, vv.height - 8)` (`:44`) or `min(innerHeight, vv.height) - topGap` (`:45`) | height grows by the insets; `topGap` values (HistoryPopup 90, NewSessionForm 28, LargeEditor composer 0) are measured from the visual viewport top, so with `cover` a 0 or 28 gap puts the sheet's header under the status bar. `topGap` should become `topGap + safe-top`. |
| PhoneMenu (GxMenu on phone) | `ui/menu/PhoneMenu.tsx:238-245` dim `fixed; inset 0`; `:46-54` `place()` uses `window.innerHeight`, `INSET 8` | all | every menu on phone and tablet-touch (sidebar footer menus open upward: `SidebarFooter.tsx:133,214,273`) | fixed gap (8px) | a menu opened from the sidebar footer button grows upward from the button, so it is above the indicator, but `below` placement uses `innerHeight - rect.bottom - GAP - INSET`: with `cover` this may place a panel in the indicator zone. Needs `INSET` to include `safe-bottom` and `safe-top`. |
| JumpMenu (phone) | `nav/JumpMenu.tsx:254-261` `fixed; inset 0; p="4"` | all | Search on phone | fixed gap | search field under the status bar; list's last rows under the indicator. |
| JumpMenu (floating, wide) | `nav/JumpMenu.tsx:262-273` `top: 12vh`, centred | top | tablet | none | not near an edge. |
| Toaster | `ui/toaster.tsx:11-20` `placement top-end`, `top = max(header-bottom, strips) + 1rem`, `right/left/bottom 1rem`; `:129` `insetInline smDown 4` | top, right | all pages | fixed gap, no insets | top: the toast starts below the strips or header (which already clear the top once those are padded), so it follows them; but with no header and no strip on screen, top is 16px from the screen top, under the island. Landscape right housing. Fix in the `offsets` (one place). Toasts are at the top on purpose (`toaster.tsx:9`), so the bottom edge is not used. |
| Chord box | `shell/ChordBox.tsx:60-66` `fixed; right="3"; bottom="3"` | bottom, right | chord popover after the chord key; not checked whether touch can reach it | fixed gap (12px) | would sit on the indicator zone if reachable on iPhone. Not checked. |
| RestScreen | `RestScreen.tsx:284-300` `fixed; inset 0; p="24px"`, `overflowY auto` | all | bedtime and break screens | fixed gap (24px) | content centred, 24px padding; low risk. Scrolls on a short screen. |
| FixAgentDialog | `epic/FixAgentDialog.tsx:39-48` own `fixed; inset 0; p="4"` (not `Modal`) | all | epic page | fixed gap | same as Modal, but a second place to patch. Better: move it onto `Modal`. |
| Image viewer | `design/ImageViewer.tsx:145-160` `Modal` with backdrop `p="0" bg black`, `w/h 100%`; top row `:163`; filmstrip `:254` | top, bottom, left, right | image viewer on phone | none | its back button and file name sit in the top row, under the status bar; the filmstrip sits on the indicator. A full-bleed black viewer is the one part where `cover` is wanted for the picture; the controls need the insets. |
| ViewerToast | `design/ViewerParts.tsx:155-160` `fixed` (in composer) or `absolute`, `bottom="176px"`, `left/right 3` | bottom | image viewer, after remove | fixed gap (176px) | sits above the filmstrip by a fixed number; if the filmstrip grows by `safe-bottom`, the toast overlaps it. Express as the filmstrip height. |
| ViewerHint | `design/ViewerParts.tsx:272-278` `absolute; bottom="8px"` | bottom | viewer stage | fixed gap | stage ends above the filmstrip, so not on the screen edge. |
| Menu in command menu | `ui/command-menu/useMenuRoom.ts:41-53` measures against `vv.offsetTop + vv.height` | bottom | composer command menu | none | edge is the visual viewport; with `cover` the keyboard-closed bottom is the screen bottom, so `EDGE_GAP` must cover the indicator. Same for `ConfirmHost.tsx:147-152` and `design/useTypingInSheet.ts:23-27`. |
| PrototypeSwitcher | `dev/PrototypeSwitcher.css.ts:5-6` `fixed; bottom: calc(16px + env(safe-area-inset-bottom))` | bottom | gallery mocks only (`gallery/registry.tsx:2054`) | `env()` plus 16px | starts clearing the indicator under `cover`; correct. |

## Not edge-pinned (checked, no inset need)

`position: absolute` and `relative` hits in the tables above only describe inner parts: `FooterButton`, `Tray` and `LimitsTray` bars, `SaveIndicator`, `ProgressRing`, `DayChart`, `TextBox`, `ImageStrip`, `ComposerImages`, `Switch`, `SettingsRow`, `Star` (probe 1). They sit inside a container and are unaffected by `cover`.

## Open questions (waiting for the Person)

None of these were run; they need an iPhone.

1. Status bar under `cover`: with the manifest `standalone` and no `apple-mobile-web-app-status-bar-style` meta, does the Home Screen app draw content under the status bar (and is `env(safe-area-inset-top)` nonzero), or does the status bar stay opaque? Check: after the change, open `document.documentElement` in the web inspector (Safari Develop menu, device attached) and run `getComputedStyle(document.documentElement).getPropertyValue('padding-top')` with a temporary `html{padding-top:env(safe-area-inset-top)}` rule, or place a visible `div` with `height: env(safe-area-inset-top)`. Answers: whether top insets are needed in portrait.
2. `useKeyboardOpen` threshold under `cover`: with the keyboard open, does `innerHeight - vv.height * vv.scale` stay >= 150? Check by logging it on a focused composer. Answers: whether the compact composer still triggers.
3. `ComposerCard` side math (`:47-77`) in landscape with a nonzero left inset.
4. Whether `ChordBox` can be shown on an iPhone (no hardware keyboard).

## Probe commands

Set `WT` to the worktree. No server or fixture was started.

```sh
WT=/private/tmp/claude-501/s/258726482660/scratchpad/research-iphone-bottom-02
```

Probe 1: every positioned, viewport-unit and inset use in the web source.

```sh
rg -n "position: *\"?(fixed|sticky|absolute)|position=|safe-area|100dvh|100vh|100svh|100lvh|visualViewport|bottom: *0|top: *0|insetBlock|\bpos=|position:" $WT/webui/src $WT/webui/index.html --glob '!*.test.*' --glob '!*.e2e.*'
rg -n --glob '!*.test.*' --glob '!*.e2e.*' --glob '!generated/*' "\b\d+(d|s|l)?vh\b|\bpos=|\"fixed\"|'fixed'|fixed;|sticky;|\bsticky\b.*top|bottom=\"|\bbottom: ?\"|insetX|insetInline|pb=\"env|\bminH=\"100" $WT/webui/src $WT/webui/index.html
```

Probe 2: header and page frame positions.

```sh
rg -n "overflow|sticky|position|h=|minH|pb=|pt=" $WT/webui/src/page/PageHeader.tsx $WT/webui/src/page/usePublishHeaderBottom.ts
```

Probe 3: users of the top container and sheet options.

```sh
rg -n "StickyTopContainer" $WT/webui/src --glob '!*.test.*'
rg -n "belowTopBar|fillViewport|topGap|<BottomSheet" $WT/webui/src --glob '!*.test.*' --glob '!*.testutil.*' --glob '!gallery/*' --glob '!ui/modal/*'
```

Probe 4: Modal users and fill pages.

```sh
rg -n "<Modal\b" $WT/webui/src --glob '!*.test.*' --glob '!*.testutil.*'
rg -n "<DetailPage[^>]*fill|DetailPage fill" $WT/webui/src --glob '*.tsx' --glob '!*.test.*'
```

Probe 5: WebKit primary source (viewport-fit semantics), fetched `https://webkit.org/blog/7929/designing-websites-for-iphone-x/`.
