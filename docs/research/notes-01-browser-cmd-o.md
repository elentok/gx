# Can a web page take Cmd+O from the browser? (gx:notes/01)

Researched 2026-12-28. gx code read at commit `7f080ecd2`. Browser source read from `main`:
Chromium `e08462fe`, Firefox `c40ac07b`, WebKit `a3f11fad`.

**Nothing here was tested with a real key press.** "Source says yes" is what the code says. No
headless probe was run: a Playwright key press skips the browser's own menu shortcuts, so it
could not prove anything.

## Answer

- Use **Cmd+O** on a Mac or iPad and **Ctrl+O** elsewhere.
- Fallback: **the Leader key, then `o`**. Add it even if Cmd+O works everywhere.
- Listen on `window` in the capture phase, and call `preventDefault()` and `stopPropagation()`.
- Chrome and Firefox sources say a page can take the key. Safari is likely. iPad is unknown.

## Browser table

| Browser and platform | Page gets the key? | `preventDefault()` stops Open File? | Source | Status |
| --- | --- | --- | --- | --- |
| Chrome, macOS | Yes | Yes | Open File is not a reserved command; page sees it before the menu | Source says yes. No key press |
| Chrome, Linux and Windows | Yes | Yes | Same reserved list | Source says yes. No key press |
| Chrome, installed app window | Yes | Yes | No keys are reserved in app windows | Source says yes. No key press |
| Firefox, macOS, Linux, Windows | Yes | Yes, unless the user blocked shortcut override | `openFileKb` has no `reserved` attribute | Source says yes. No key press |
| Safari, macOS | Likely | Likely | WebKit sends the key to the page first. Safari itself is closed source | **Not confirmed** |
| Safari, iPad with keyboard | Unknown | Unknown (Safari may have no Cmd+O action at all) | See below | **Not confirmed** |
| Home Screen web app, iPad | Unknown | No browser menu is expected | No source found | **Not confirmed** |

### Chrome

- The reserved commands, which a page can never take, are close tab/window, new tab/window,
  incognito, restore tab, next/previous tab and exit. `IDC_OPEN_FILE` is not in the list.
  [accelerator_table.cc, lines 350-363](https://github.com/chromium/chromium/blob/e08462fe3e08f7c8cfa91772f9857828ab2ba432/chrome/browser/ui/accelerator_table.cc#L350-L363)
- Open File is Ctrl+O off a Mac (same file, line 70) and Cmd+O on a Mac
  ([accelerators_cocoa.mm, line 68](https://github.com/chromium/chromium/blob/e08462fe3e08f7c8cfa91772f9857828ab2ba432/chrome/browser/ui/cocoa/accelerators_cocoa.mm#L68)).
- App windows reserve no keys, and in full screen most keys go to the page.
  [browser_command_controller.cc, lines 380-438](https://github.com/chromium/chromium/blob/e08462fe3e08f7c8cfa91772f9857828ab2ba432/chrome/browser/ui/browser_command_controller.cc#L380-L438)
- On a Mac the key goes to the renderer first and is sent again to the menu only if the page
  did not handle it.
  [command_dispatcher.mm, lines 93-135](https://github.com/chromium/chromium/blob/e08462fe3e08f7c8cfa91772f9857828ab2ba432/ui/base/cocoa/command_dispatcher.mm#L93-L135)
- [Chrome's help page](https://support.google.com/chrome/answer/157179) lists Ctrl/Cmd+O as Open File.

### Firefox

- `<key id="openFileKb" ... command="Browser:OpenFile" modifiers="accel"/>` has no
  `reserved="true"`, unlike New tab or Close.
  [browser-sets.inc.xhtml, lines 146-199](https://github.com/mozilla-firefox/firefox/blob/c40ac07be4d15317a2368cc052d136a8ff44e2e9/browser/base/content/browser-sets.inc.xhtml#L146-L199)
- A key without the attribute is reserved only when the site permission says so
  (`ShouldBlockReservedKeys`).
  [GlobalKeyListener.cpp, lines 466-492](https://github.com/mozilla-firefox/firefox/blob/c40ac07be4d15317a2368cc052d136a8ff44e2e9/dom/events/GlobalKeyListener.cpp#L466-L492)
- A user can set "Override Keyboard Shortcuts" to Block (Page Info, Permissions, or
  `permissions.default.shortcuts`). Then Ctrl/Cmd+O stays with Firefox. Source for the setting
  name: [Mozilla support forum](https://support.mozilla.org/en-US/questions/1259029?page=1)
  answers, not official docs.

### Safari and iPad

- macOS WebKit passes key equivalents to the page first, and re-sends them to the app menu only
  when the page did not handle them.
  [WebViewImpl.mm, lines 7117-7125 and 6183-6202](https://github.com/WebKit/WebKit/blob/a3f11fad6fd9c6f75aad69da34066bc1d1349a4c/Source/WebKit/UIProcess/mac/WebViewImpl.mm#L7117-L7125)
- Apple's [Safari shortcut page](https://support.apple.com/guide/safari/keyboard-shortcuts-and-gestures-cpsh003/mac)
  does not list Cmd+O. The [Mac shortcut page](https://support.apple.com/en-us/102650) lists it
  as the general "open" key.
- iOS is different for keys that have an app action. WebKit
  [bug 191768](https://bugs.webkit.org/show_bug.cgi?id=191768) (Cmd+F could not be stopped in
  `keydown`) was closed as a duplicate of
  [bug 192897](https://bugs.webkit.org/show_bug.cgi?id=192897), fixed in 2019: text key
  commands are handled at `keydown`, app key commands at `keypress`. So **if** iPad Safari binds
  Cmd+O, `preventDefault()` on `keydown` may not be enough.
- I found no document that says iPad Safari binds Cmd+O. I searched WebKit Bugzilla (through web
  search) and Apple's pages. I did not find an iPad-specific shortcut list that settles it.

## Vim editor

The editor is CodeMirror 6 with `@replit/codemirror-vim` 6.4.0, which uses
`@replit/codemirror-vim-core` 0.1.0 (`webui/pnpm-lock.yaml`). `node_modules` was not installed in
the worktree, so the published npm packages were read.

What vim does with the key (`vim.js` in the core package):

| Key | Mode | Vim action |
| --- | --- | --- |
| Ctrl+O | normal | Jump back in the jump list (line 203) |
| Ctrl+O | insert | Run one normal command, then return to insert (line 238, action at 3426) |
| Cmd+O | any | Nothing. It becomes `<M-o>`, which has no binding, so it is not handled (lines 1227-1256, 1031-1036) |

- When vim handles a key, the plugin calls `preventDefault()` and `stopPropagation()`
  (`dist/index.js`, lines 1499-1503). A normal bubble listener on `window`, like the ones in
  `JumpPalette.tsx` and `CommandPalette.tsx`, would not see Ctrl+O from inside the editor.
- **A capture listener on `window` wins.** It runs before any listener on the editor. CodeMirror
  also skips events that are already `defaultPrevented`
  (`@codemirror/view` 6.43.15, `dist/index.js`, lines 4605-4607 and 4924-4925).
- gx already does this: the Leader key uses a capture listener
  (`webui/src/shell/ChordHost.tsx` lines 75-77 and 98), so Ctrl+E never reaches vim off a Mac.
- Without vi mode on a Mac, CodeMirror binds Ctrl+O to "split line" (`@codemirror/commands`
  6.11.1, `dist/index.js` line 1706). Check the modifier strictly, so a Mac takes Cmd only.

**Tradeoff to decide:** off a Mac, taking Ctrl+O removes both vim actions above in every gx
editor. On a Mac nothing is lost.

## Keys gx already takes

| Key | Where |
| --- | --- |
| Cmd or Ctrl+K | `webui/src/shell/JumpPalette.tsx` line 324 |
| Cmd (Mac) or Ctrl+P | `webui/src/shell/CommandPalette.tsx` lines 99-100 |
| Cmd (Mac) or Ctrl+G | `webui/src/ui/expandable-text/PromptBox.tsx` lines 237-246; `CodeEditor.tsx` line 339 |
| Cmd or Ctrl+Enter | `PromptBox.tsx` lines 52-55; `CodeEditor.tsx` line 327 |
| Leader (`cmd+e`, `ctrl+e`) | `webui/src/shell/ChordHost.tsx`; values from `gx config show` |
| Alt+1..9, Alt+Shift+1..9 | `webui/src/shell/useShortcuts.ts` lines 47-60 |

`webui/src/shell/chords.ts` uses these letters after the Leader key: app chords `c C d b B u h`,
`,`, `.`, `j`, `k` (lines 196-234). Entity chords come from `webui/src/actions/registry.ts`:
`r w s m a y x`. **`o` is free.** No direct Cmd/Ctrl+O binding was found.

## Recommendation

1. **Cmd+O / Ctrl+O**, with exactly one modifier: no Shift and no Alt. Use the strict test in
   `CommandPalette.tsx` line 99, not the loose `metaKey || ctrlKey` of `JumpPalette.tsx`.
   Ctrl+Shift+O is Chrome's bookmark manager on Linux and Windows.
2. **Leader, then `o`** as the fallback. It has no browser clash on any platform, because the
   second key is a plain letter. It also works if Firefox blocks the override or iPad keeps
   Cmd+O. It needs a Leader key (an empty setting turns chords off). The sidebar button is the
   way in without a keyboard.

Why not a second direct key: none is needed until a real press fails, and the Cmd/Ctrl letters
are crowded with browser and editor actions.

Two limits for the design session:

- **Frames.** With focus inside the sandboxed HTML file view
  (`webui/src/files/HtmlView.tsx` lines 24-29), the gx page does not get the key. The browser's
  Open File dialog opens. This is standard frame behavior and was not tested.
- **Layers.** The Leader key does nothing while a layer is open (`ChordHost.tsx` line 75,
  `hasLayer()`). If the Scratchpad counts as a layer, Leader then `o` cannot close it.

## Not confirmed: checks for a person

Test listener. Paste it into the console of any page, click the page, then press the key. On a
Mac or iPad:

```js
addEventListener("keydown", (e) => {
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "o") {
    e.preventDefault()
    alert("page got it")
  }
}, true)
```

**Pass** means the alert shows and no Open File dialog or other browser action appears.

| # | Fact | Check |
| --- | --- | --- |
| 1 | Safari on macOS gives up Cmd+O | Run the listener in Safari's console, press Cmd+O |
| 2 | Chrome on macOS gives up Cmd+O | Same in Chrome |
| 3 | Firefox on macOS gives up Cmd+O | Same in Firefox |
| 4 | Safari on iPad gives up Cmd+O | Save the code as a bookmarklet (`javascript:` plus the code on one line), tap it on a page, press Cmd+O on the hardware keyboard |
| 5 | Installed Home Screen app on iPad gets Cmd+O | It has no console or bookmarks. Press Cmd+O in the app after the shortcut is built |
| 6 | Chrome and Firefox on Linux or Windows give up Ctrl+O | Same listener in the console, press Ctrl+O (only if those platforms are in use) |
| 7 | The key still works with a non-Latin keyboard layout | Switch layout and repeat check 1. If it fails, match `e.code === "KeyO"` too |
