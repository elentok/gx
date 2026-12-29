# Scratchpad

## Problem Statement

While I work in gx I have small things to write down: a line for a release note, something to ask later, a
piece of text I want to paste into a chat. gx has no place for them. A chat draft is for starting a chat,
and it takes me away from the page I am on. I also find the sidebar header buttons loose and without the
hover effect the footer buttons have.

## Solution

gx gets a **Scratchpad**: one plain-text note for the whole gx server. It is the same text on every page,
in every workspace and on every device. A new sidebar header button, Cmd+O (Ctrl+O off a Mac), the Leader
key then `n`, and a command palette row toggle it.

On desktop and tablet it floats over the page. I can drag and resize it, and the page behind it keeps
working. On a phone it fills the screen. It saves by itself like a chat draft, follows my "Vi mode"
switch, and never drops text I typed.

The sidebar header buttons sit closer together and hover like the footer buttons, from one shared button.

## User Stories

1. As a gx user, I want a Scratchpad button in the sidebar header that opens and closes the Scratchpad, so
   that it is one click away on every page.
2. As a keyboard user, I want Cmd+O (Ctrl+O off a Mac), Leader then `n` and a "Scratchpad" command palette
   row to toggle it, so that I can open it without the mouse.
3. As a gx user, I want to type plain text that saves by itself on the server, so that the same note is
   there after a reload, on every page, in every workspace and on every device.
4. As a desktop or tablet user, I want to drag and resize the Scratchpad while the page behind it keeps
   working, so that I can keep it next to what I read.
5. As a keyboard or screen reader user, I want to find, move, resize and close the Scratchpad, so that I
   can use it without a pointer.
6. As a phone user, I want the Scratchpad to fill the screen above the keyboard, so that I have room to
   write.
7. As a vi user, I want the Scratchpad to use the vi editor when "Vi mode" is on, with `ZZ` to close, so
   that I edit as I do elsewhere.
8. As a gx user, I want Escape in the Scratchpad to change nothing on the page behind it, so that a habit
   key never stops an agent or closes my note.
9. As a gx user, I want focus to move into the Scratchpad when I open it and back when I close it, so that
   I can keep typing where I was.
10. As a user with two devices or tabs, I want an open Scratchpad to show changes made elsewhere, so that I
    do not read old text.
11. As a user with two devices or tabs, I want to choose what happens when both sides have new text, so
    that no words are lost by accident.
12. As a user on a bad connection, I want unsaved text kept and saved later, so that a closed tab, a reload
    or a server restart loses nothing.
13. As a gx user, I want to see that the Scratchpad is still loading, so that I never type over text that
    has not arrived.
14. As a gx user, I want the header buttons closer together with the footer's hover tint, so that the
    sidebar looks like one design.

## Implementation Decisions

### Server store and routes

- A new server package for the Scratchpad keeps one JSON file in its own folder of the gx state dir, with
  the text and its revision. It writes under a lock with the shared private atomic write helper.
- No file means empty text at revision 0.
- A file that cannot be read or parsed (an empty file included) is an error for read and for save. A save
  then writes nothing, so a damaged file is never overwritten. The server logs the error.
- Two web-only routes, read (`POST /v1/scratchpad/read`) and save (`POST /v1/scratchpad/save`), shaped like
  the chat draft's read and save. A save with a stale revision is refused and writes nothing. A save that
  succeeds bumps the revision and publishes a `scratchpad-changed` event.
- The text is stored as typed. Chat prompt rules (such as the refusal of a leading `!`) do not apply. There
  is no size limit, and no CLI verb.
- The new routes go into the route list, the server's package list and the web allowlist test. The web wire
  types are generated, not hand-written.

### Saving and the local copy

- A save runs 800 ms after an edit. A failed save retries every 5 s. Closing the Scratchpad and leaving the
  page both flush.
- The autosave is mounted once in the app shell, outside the window. It keeps retrying while the Scratchpad
  is closed. A closed Scratchpad shows nothing about it; the icon or banner is there on the next open.
- The save indicator is the chat draft's. It takes its screen reader labels from the caller. The
  Scratchpad's are "Saving the Scratchpad", "Scratchpad saved" and "Not saved, retrying". The chat draft
  and Design draft pages keep their labels.
- Every edit that is not yet saved is also written to `localStorage` with its base revision, including
  while a clash banner shows. A tab removes that copy only when the server holds the same text, or when the
  person picks "Load theirs". It never removes text that another tab wrote there and the server does not
  hold. When storage is blocked or full, the copy is skipped.
- When the app loads and finds an unsaved copy, it restores it, whether the Scratchpad is open or not. When
  the server still has the base revision, it saves. When the server has the same text, the copy is dropped.
  Otherwise the clash banner shows.
- Signing out keeps the unsaved copy, so that text is not lost. It does clear the page-cache copy, as for
  every page.
- Tabs of one browser share the copy. A tab with no unsaved edits of its own shows another tab's unsaved
  text (the `storage` event) and takes the base revision stored with it. It does not save that text on its
  own while the person has not typed in it; closing its Scratchpad or leaving the page does flush it. Every
  save of that text, a flush or one after an edit, uses that base revision, so a stale one is refused and
  raises the clash banner.

### Changes from elsewhere and clashes

- On a `scratchpad-changed` event, and on the connection's resync (the page comes back), a loaded
  Scratchpad reads the server again. The read waits behind a save in flight, so a tab never clashes with
  its own save.
- With no unsaved edits, it replaces the text and shows no notice. The caret and selection stay on the same
  text, in the textarea and in the vi editor.
- With unsaved edits, it keeps them, and the next save finds the clash.
- When a save is refused as stale and the server's text equals this tab's text, the tab takes the new
  revision and shows no banner. This covers a save whose answer was lost, for example in a server restart.
- A clash shows the banner "The Scratchpad changed on another device." under the title bar, with **Keep
  both**, **Keep mine** and **Load theirs**. While it shows, typing works and nothing is saved.
  - Keep both reads the server, puts its text first and this side's text below, with a blank line between,
    and saves. When one side is empty, the result is the other side alone.
  - Keep mine saves this side's text over the server's.
  - Load theirs replaces this side's text with the server's.
- A banner button runs once: more clicks while it runs are ignored. When its read fails, the banner stays
  and the person can click again.

### Loading

- After a reload the text repaints from the `sessionStorage` page cache, or from the unsaved local copy
  when there is one, which wins. The cached text carries its revision.
- With neither, the window shows the centered Spinner, takes no typing, saves nothing and retries the read
  every 5 s.
- The server is first read when the Scratchpad is opened, or when the app loads with it open or with an
  unsaved copy.

### Shared parts with the chat draft

- **Autosave hook.** The revision, debounce, save chain, retry, flush and banner parts move out of the chat
  draft's autosave into one hook that both use. It takes a value, a save call and a read call, and returns
  the value, the edit function, the status, the banner and the banner actions. Start, settings and pick
  history stay with the chat draft; pick history still runs behind the hook's save chain. Live text update,
  the local copy, "Keep both" and the same-text rule belong to the Scratchpad: the chat draft's behaviour
  does not change. The Design draft's autosave is not touched.
- **Editor.** One component shows the plain text box, or the lazy vi editor when "Vi mode" is on. The chat
  draft's brief adds its command menu through the component's key, cursor and scroll hooks. The Scratchpad
  passes a close action for `ZZ`, and no menu and no submit.
- Vi mode follows the "Vi mode" switch on touch devices too. Switching it with the Scratchpad open swaps
  the editor and keeps the text.
- The text box is a prose box labelled "Scratchpad" (label hidden), with the placeholder "Type anything. It
  saves by itself." In vi mode the small mode tag sits below the text at the left, only as wide as its word.

### Keys

- Cmd+O on a Mac or iPad, Ctrl+O elsewhere, with exactly that one modifier: no Shift, no Alt. It works
  on every page with the sidebar, text boxes included, and it is a plain toggle.
- It never opens the Scratchpad while a dialog or palette is open. It closes an open Scratchpad only when no
  other layer is on top of it. In both cases it still stops the browser's Open File window.
- Off a Mac, inside a vi editor (the Scratchpad's own included), Ctrl+O is vim's and toggles nothing. gx
  still stops the browser's Open File window.
- Behind the rest screen the direct key toggles nothing, and still stops the browser's Open File window.
  The direct key needs its own guard for this: the rest screen registers no layer, and a key pressed with
  focus inside it (its normal state) still reaches the window's listeners. The rest screen carries a mark,
  and the direct key toggles nothing while that mark is in the page.
- Leader then `n` toggles it. The Leader list shows it as "Scratchpad".
- The command palette has a "Scratchpad" row that toggles it, also matched by "note" and "notes".

### Escape

- Escape never closes the Scratchpad. With vi mode on it only leaves insert or visual mode.
- Escape pressed with focus inside the Scratchpad never acts on the page: no Stop confirm on a chat, and no
  page popover, selection or full-screen view reacts. The Interrupt rule, which listens before the key
  reaches the Scratchpad, ignores a key that comes from it.
- Escape with focus on the page acts as it does without the Scratchpad. An open dialog, menu or palette over
  the Scratchpad takes Escape first.

### Focus

- Opening with a mouse or keyboard puts focus in the text, with the caret at the end. When the text is not
  loaded yet, focus waits on the window and moves into the text when it arrives, unless the person moved
  focus elsewhere.
- Opening on a touch device focuses the window, not the text, so the on-screen keyboard stays closed until
  the person taps the text. This holds for the vi editor too.
- When the Scratchpad comes back after a reload, it does not take focus.
- Closing it while focus is inside returns focus to the element that had it before it opened. When that
  element is gone or hidden (for example a button in a closed sliding sidebar), focus goes to the page's
  main heading. Closing it while focus is on the page moves nothing.
- A page change on desktop or tablet leaves focus handling to the page; the Scratchpad does not take focus
  back.

### Window

- It is mounted once in the app shell, so it is on every page that has the sidebar, and it stays through
  page changes. The sign-in, setup and rest screens have no sidebar and show no Scratchpad.
- On desktop and tablet it is not a layer: page shortcuts, the Leader key and dialogs work while it is open.
- A touch that starts anywhere in the window (title bar, vi editor, banner or resize corner included)
  never opens the sliding sidebar: the whole window is marked as a surface that owns its swipes. The
  sidebar swipe's own field check does not cover the vi editor.
- It is above the page, its strips and its sticky headers. It is below the sliding sidebar and its dim,
  menus, dialogs, palettes, full-screen views and toasts.
- It is a region named "Scratchpad", not a dialog. Code that looks for an open dialog must not find it.
- Surface: a raised surface with a `surface` title bar, a border, the box radius and a drop shadow. The
  title bar holds "Scratchpad", the save indicator and the close button ("Close Scratchpad", 28px on desktop,
  34px on a tablet or phone).
- No button in the Scratchpad is ever disabled.
- A header button click that opens or closes it also closes the sliding sidebar, and so does the palette
  row.

### Position and size

- First size 400 x 440px, 16px from the bottom right corner of the page area. Smallest 280 x 200px. Largest:
  the page area.
- The page area is the visible part of the window (above an on-screen keyboard) without the docked desktop
  sidebar. The window always stays fully inside it.
- The title bar drags it (not its buttons), and the bottom right corner resizes it. Both use pointer
  capture, work with a finger on a tablet without scrolling the page or swiping the sidebar, and add no
  library. A cancelled pointer keeps the last position.
- The move control is a focusable button named "Move Scratchpad" that fills the title area of the bar, so
  the look is that of the mock. The resize control is a focusable button named "Resize Scratchpad". Arrow
  keys move or resize by 16px, and do not scroll the page.
- Position and size are kept per device in `localStorage`, saved when a drag or key step ends. The position
  is kept as the distance from the page area's bottom right corner, so a bigger window keeps it at the same
  corner.
- When the page area shrinks, the window moves in first and shrinks second. The saved values do not change,
  so it goes back when there is room. When the page area is smaller than the smallest size, it fills it.
- Open or closed is kept per browser tab in `sessionStorage`. A new tab starts closed. When storage is
  blocked, it opens at the first position and size.

### Phone

- Below 640px the Scratchpad fills the screen and is a modal layer: the page behind it cannot be used or
  reached by Tab or a screen reader. The text area stays above the on-screen keyboard. There is no drag or
  resize.
- The close button, Cmd+O or Ctrl+O, and `ZZ` close it. Leader then `n` can open it but not close it,
  because the Leader key stops under a layer.
- It adds no browser history entry. A change of page path closes it (the first render after a reload does
  not count), and the text is kept.
- When a window crosses 640px while it is open, it stays open and changes its form.

### Sidebar header and the shared button

- The header's buttons are, in order: Scratchpad, Search, Hide sidebar, Back, Forward. They sit 2px apart.
- The Scratchpad button uses the sticky note icon (`LuStickyNote`), is named "Scratchpad", reports its open
  state as a pressed state, and keeps the hover tint while the Scratchpad is open. Its tooltip is
  "Scratchpad (⌘O)" on a Mac and "Scratchpad (Ctrl+O)" elsewhere, as for Search.
- One shared icon button with a size replaces the separate header and footer buttons. The header stays
  34px. The footer stays 25px on desktop and 34px on touch, and looks as before. Badges stay a footer
  feature. Header buttons hover with the footer's tint (`tone.muted.bg`). A greyed Back or Forward shows no
  hover tint.
- The Scratchpad's close button is the same shared button.

## Testing Decisions

- Good tests check what the person sees or what the server answers: text, revision, refusal, focus,
  position, which keys do what. They do not check hook internals.
- **Seam 1, Go tests on the server package through its web routes.** The highest seam for storage rules:
  empty first read, save and read back, stale revision writes nothing, damaged or empty file is an error and
  stays untouched, the event is published, text is stored as typed, the web allowlist.
- **Seam 2, vitest at the app shell level (the main web seam), with a fake Scratchpad client and fake
  connection.** It covers keys, layers, palette and chord rows, Escape, focus, loading, autosave, retry,
  local copy, tabs, live update, clash actions, window position rules, phone behaviour and header order.
  Prior art: the app shell, command palette, chord host and chat draft page tests.
- The chat draft page's existing tests stay unchanged and pass: they guard the moved autosave hook and
  editor.
- Existing tests of the save indicator, the Interrupt Escape rule, the chord table and the gallery grow with
  the new cases.
- **Seam 3, one Playwright flow** for what needs a real server and a real browser.

## New e2e flows

New e2e flows: 1

- **Scratchpad** (scenario `ready`). Open it with the header button and type; the save reaches the server and
  the text is there after a reload. Drag it and resize it with the pointer, shrink the window and see it
  stay inside the page area. Change the text from a second context and see it update with no reload. At
  390px it fills the screen and a page change closes it. vitest cannot cover this: it needs a real server
  round trip with the live stream, a reload, and real browser layout, pointer capture and viewport
  behaviour. No existing flow has this journey.

## Verification

Stories 1 and 14 (stories 1, 14)

- Surfaces: the web sidebar header and footer at 1280px, 744px and 390px.
- Flows: "Nav buttons" (the header reads Scratchpad, Search, Hide sidebar, Back, Forward), and the new
  "Scratchpad" flow on scenario `ready`.
- Check: the button opens and closes the Scratchpad, is tinted and pressed while open, shows its tooltip on
  hover, and on a sliding sidebar closes the sidebar. All five buttons fit at 280px, 330px and 344px, 2px
  apart, with the footer's hover tint. A greyed Back shows no tint. Footer buttons keep their size, hover,
  open tint and badges. vitest covers header order and sizes.

Story 2 (story 2)

- Surfaces: the web keyboard, the Chord box and the command palette.
- Flows: "Chords" (scenario `workspaces`) for no change in the other chords; the new "Scratchpad" flow on
  scenario `ready`.
- Tests: vitest for Cmd+O with a Mac platform and Ctrl+O otherwise; no toggle with Shift or Alt; works from
  a text box; does not open over a dialog or palette and still prevents the default; does not close under
  another layer; off a Mac does nothing inside a vi editor and prevents the default; Leader then `n` toggles
  and reads "Scratchpad"; the palette row is found by "note" and "notes"; with the rest screen up and focus
  inside it, the direct key leaves the Scratchpad's open state as it was and prevents the default.

Story 3 (story 3)

- Surfaces: the web Scratchpad, the read and save web routes, the chat draft page.
- Flows: the new "Scratchpad" flow on scenario `ready`; "209. Chat draft page" (unchanged behaviour of the
  shared autosave and editor).
- Server checks: Go web tests for first read (empty, revision 0), save, read back, stale save refused with
  nothing written, damaged and empty file, text with a leading `!`, a 1 MB text accepted, the event, and the
  allowlist. No CLI verb to check.
- Check: type, wait, reload: the text is there, and on another page, in another workspace and in a second
  browser context. The save icon shows only for a slow or failed save, with the Scratchpad labels.

Story 4 (story 4)

- Surfaces: the web Scratchpad at 1280px and 744px.
- Flows: the new "Scratchpad" flow on scenario `ready`.
- Check: first size 400 x 440px, 16px from the bottom right. Drag by the title bar and resize by the corner;
  it stops at the docked sidebar and the window edges, and not below 280 x 200px. Links and buttons on the
  page work while it is open, and a menu and a dialog show above it. After a smaller window and back, it
  returns to the saved place. After a reload it keeps place and size and is still open; a new tab starts
  closed. vitest covers blocked storage, the move-then-shrink rule, a page area smaller than the smallest
  size, an on-screen keyboard shrinking the page area, and, at 744px, that a rightward swipe starting on the
  title bar or in the vi editor does not open the sliding sidebar (the swipe starts more than 30px from the
  left edge, since a swipe from nearer never opens it).

Story 5 (story 5)

- Surfaces: the web Scratchpad with the keyboard and accessibility tree.
- Flows: the new "Scratchpad" flow on scenario `ready`.
- Tests: vitest that it is a region named "Scratchpad" and not a dialog; Tab reaches "Move Scratchpad",
  "Close Scratchpad", the text and "Resize Scratchpad"; arrows move and resize by 16px without scrolling; no
  button is disabled.

Story 6 (story 6)

- Surfaces: the web Scratchpad at 390px with touch.
- Flows: the new "Scratchpad" flow on scenario `ready`.
- Check: full screen, no drag or resize, the page behind cannot be tapped or reached by Tab, the close
  button closes it, a page change closes it and the text is kept, Back shows the previous page. vitest
  covers the text area following the visual viewport, a reload keeping it open, crossing 640px both ways,
  and Leader then `n` not closing it.

Story 7 (story 7)

- Surfaces: the web Scratchpad with Settings "Vi mode" on, at 1280px and 390px.
- Flows: "209. Chat draft page" (the shared editor's vi mode and command menu).
- Tests: vitest that the vi editor shows with its tag below the text, `ZZ` closes, the switch swaps editors
  live with the text kept, and a touch device gets the vi editor too.

Story 8 (story 8)

- Surfaces: the web Scratchpad over a chat page with a Working agent, and over a page popover.
- Flows: none in the catalog; vitest covers it.
- Tests: Escape in the Scratchpad (vi off, vi NORMAL, vi INSERT) opens no Stop confirm, closes nothing on
  the page and leaves the Scratchpad open; in INSERT it goes to NORMAL; Escape with focus on the page still
  opens the Stop confirm while the Scratchpad is open.

Story 9 (story 9)

- Surfaces: the web Scratchpad with mouse, keyboard and touch.
- Flows: the new "Scratchpad" flow on scenario `ready`.
- Tests: vitest for focus on open (mouse, key, palette, chord), focus moving in after loading, no text focus
  on touch, no focus after a reload, focus back to the opener, to the main heading when the opener is gone or
  hidden, and no move when focus is on the page.

Story 10 (story 10)

- Surfaces: two web browser contexts.
- Flows: the new "Scratchpad" flow on scenario `ready`.
- Tests: vitest that a clean Scratchpad takes the new text on the event and on resync with the caret kept in
  both editors and no notice; with unsaved edits the text stays; a read waits behind a save in flight.

Story 11 (story 11)

- Surfaces: the web Scratchpad clash banner at 1280px and 390px.
- Flows: none in the catalog; vitest covers it.
- Tests: the banner appears on a stale save with different text and not with equal text; typing while it
  shows saves nothing; Keep both gives theirs, a blank line, mine (one side alone when the other is empty);
  Keep mine and Load theirs do as named; a second click while running does nothing; a failed read keeps the
  banner; a second change between Keep mine's read and save shows the banner again.

Story 12 (story 12)

- Surfaces: the web Scratchpad with the save route failing, two tabs, and a server restart.
- Flows: the new "Scratchpad" flow on scenario `ready`.
- Tests: vitest that a failed save shows "Not saved, retrying" and retries every 5 s, also while closed;
  close and page leave flush; the unsaved copy is restored after a reload with the Scratchpad open or closed,
  saves on an unchanged revision, shows the banner on a changed one and is dropped on equal text; a save in
  one tab never removes another tab's newer unsaved copy; a tab showing another tab's text does not save it
  on its own; a tab that already loaded newer server text, then shows another tab's text with an older base
  revision, saves with that older revision on flush and after an edit, writes nothing and shows the banner;
  blocked storage does not break typing; sign-out keeps the copy.

Story 13 (story 13)

- Surfaces: the web Scratchpad on a first open.
- Flows: none in the catalog; vitest covers it.
- Tests: with no cached text it shows the Spinner, takes no typing, sends no save and retries the read every
  5 s; with a cached or unsaved copy it shows that text at once.

**Mock states**

The mock is `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`; every line below names it in
full. All states are on the Epics page. They use fixture scenario `ready`, except `text`, `tablet-window` and
`phone-full-screen`, which use `scratchpad`: `ready` plus the mock's text saved on the server. The mock's
hidden screen reader label while saving reads "Saving the draft"; the product's is "Saving the Scratchpad".

The mock check can only click, so it opens `text`, `empty`, `tablet-window`, `tablet-header`,
`phone-full-screen` and `phone-header`. The other states need typing, keys or a held request, and vitest
covers their behaviour.

- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `text`, 1280x800, `scratchpad`. Parts:
  sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card, scratchpad,
  scratch-titlebar, scratch-close, scratch-text, scratch-resize. Reach: save the mock's text through the
  save route, then click the Scratchpad header button.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `empty`, 1280x800, `ready`. Parts:
  sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card, scratchpad,
  scratch-titlebar, scratch-close, scratch-text, scratch-resize. Reach: click the Scratchpad button on a
  fresh server.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `long`, 1280x800, `ready`. Parts:
  sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card, scratchpad,
  scratch-titlebar, scratch-close, scratch-text, scratch-resize. Reach: save 30 long lines, then open.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `vi-mode`, 1280x800, `ready`. Parts:
  sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card, scratchpad,
  scratch-titlebar, scratch-close, scratch-text, scratch-resize. Reach: switch "Vi mode" on in Settings,
  save the mock's text, open.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `saving`, 1280x800, `ready`. Parts:
  sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card, scratchpad,
  scratch-titlebar, scratch-close, scratch-text, scratch-resize. Reach: open, hold the save request, type.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `save-failed`, 1280x800, `ready`.
  Parts: sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card, scratchpad,
  scratch-titlebar, scratch-close, scratch-text, scratch-resize. Reach: open, make the save request fail,
  type.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `changed-elsewhere`, 1280x800,
  `ready`. Parts: sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card, scratchpad,
  scratch-titlebar, scratch-close, scratch-banner, scratch-text, scratch-resize. Reach: open, hold the save
  request, type, save other text from a second context, release the held request.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `loading`, 1280x800, `ready`. Parts:
  sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card, scratchpad,
  scratch-titlebar, scratch-close, scratch-resize. Reach: hold the read request and open in a fresh
  context.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `dragged-to-edge`, 1280x800, `ready`.
  Parts: sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card, scratchpad,
  scratch-titlebar, scratch-close, scratch-text, scratch-resize. Reach: open, focus "Move Scratchpad",
  press ArrowLeft and ArrowUp until it stops.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `smallest`, 1280x800, `ready`. Parts:
  sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card, scratchpad,
  scratch-titlebar, scratch-close, scratch-text, scratch-resize. Reach: open, focus "Resize Scratchpad",
  press the arrows until it stops shrinking, then focus "Move Scratchpad", press ArrowRight and ArrowDown
  until it stops at both edges, then ArrowLeft once and ArrowUp once.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `closed-header-hover`, 1280x800,
  `ready`. Parts: sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card. Reach: with
  the Scratchpad closed, hover the Scratchpad button.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `tablet-window`, 744x1133, `scratchpad`.
  Parts: page, card, scratchpad, scratch-titlebar, scratch-close, scratch-text, scratch-resize. Reach: save
  the mock's text, open the sidebar, click the Scratchpad button.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `tablet-header`, 744x1133, `ready`.
  Parts: sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card. Reach: click "Show
  sidebar".
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `phone-full-screen`, 390x844,
  `scratchpad`. Parts: page, card, scratchpad, scratch-titlebar, scratch-close, scratch-text. Reach: save the
  mock's text, open the sidebar, tap the Scratchpad button.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `phone-changed-elsewhere`, 390x844,
  `ready`. Parts: page, card, scratchpad, scratch-titlebar, scratch-close, scratch-banner, scratch-text.
  Reach: open, hold the save request, type, save other text from a second context, release the held request.
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `phone-header`, 390x844, `ready`.
  Parts: sidebar, scratch-button, nav-buttons, row-demo-ready-epic, tray, page, card. Reach: tap "Show
  sidebar".
- `$(gx tickets root)/notes/mocks/04-scratchpad-and-header-look-2.html`, `phone-vi-mode`, 390x844, `ready`.
  Parts: page, card, scratchpad, scratch-titlebar, scratch-close, scratch-text. Reach: switch "Vi mode" on,
  save the mock's text, open.

## Out of Scope

- Several notes.
- A Scratchpad on the sign-in, setup or rest screens.
- Changes to the Design draft's autosave.

### Left out

- Extra: images in the Scratchpad.
- Extra: a formatted Markdown view of the Scratchpad.
- Extra: a `gx` CLI verb to read or write the Scratchpad.
- Rare case: with focus inside a sandboxed HTML file, the direct key does not reach gx. The person clicks
  outside the frame first.
- Rare case: a damaged store file shows only the Spinner (or "Not saved, retrying" over an unsaved copy).
  The server log holds the reason.
- Rare case: two tabs that both have unsaved text share one local copy, so only the last one written
  survives if both die before saving.
- Rare case: Leader then `n` pressed behind the rest screen toggles the hidden Scratchpad, as other chords
  act there.
- Rare case: on the Diff page, ArrowUp or ArrowDown on "Move Scratchpad" or "Resize Scratchpad" can also
  move the diff cursor.
- Rare case: closing the Scratchpad in one tab just after typing in another tab can show the clash banner
  there, although no other device changed the text. No text is lost.
- Rare case: when a window shrinks below 640px with focus on the page, the Scratchpad becomes full screen
  and focus is not moved on purpose.

## Self-decided design questions

- Which screens show it, given "the same on every page"? Every page with the sidebar, which is every signed-in
  page. Signed-out screens cannot read the server, and the rest screen blocks work on purpose.
- What does a damaged store file do? Read and save fail and nothing is written; no new message. It keeps the
  text safe with the simplest behaviour.
- Does the chat draft get the live update, local copy or same-text rule? No. Its behaviour stays as it is.
- What if a save is refused but both texts are equal? Take the revision, no banner. A lost answer or a
  server restart must not raise a false clash.
- When may a tab remove the unsaved copy? Only when the server holds that text, or on "Load theirs". It
  prevents one tab from deleting another tab's words.
- Does a tab save text it took over from another tab? Not on its own. Saving it would raise a clash in the
  tab where the person is typing.
- Does sign-out clear the unsaved copy? No. Losing text is worse than keeping it in the person's own browser.
- What does Keep both do with an empty side? Keeps the other side alone.
- A second click on a banner button? Ignored while it runs, so text is not doubled.
- Where is the caret on open? At the end, as in the chat draft brief.
- How is the position stored? From the bottom right corner, so the window stays in its corner.
- Does an on-screen keyboard on a tablet count? Yes, the page area is the visible part, so the text is not
  hidden under the keyboard.
- How is the move button drawn? It fills the title area, so it is focusable and the approved look does not
  change.
- Ctrl+O in vi visual mode off a Mac? vim's side: no toggle, and no Open File window.
- The key behind the rest screen? Toggles nothing.
- Does the header button close the sliding sidebar? Yes, or the sidebar would cover the window.
- What are the header tooltip and pressed state? As for Search, plus a pressed state for screen readers.
- What are the screen reader labels? "Saving the Scratchpad", "Scratchpad saved", "Not saved, retrying".
- Which e2e flows? One new flow, "Scratchpad" (see New e2e flows).

## Further Notes

- "Scratchpad" is already in the glossary.
- Cmd+O was tried with real key presses on a test page and passed in every browser the person uses.
