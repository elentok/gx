import { createExternalStore } from "../shell/externalStore"
import { mainHeading } from "../shell/focusMainHeading"
import { inScratchpad } from "./mark"

// Per tab, and outside the page cache's prefix, so a sign out keeps it.
const KEY = "gx.scratchpad.open"

// Storage is read when the first component subscribes, not at import. With storage blocked the
// flag lives in memory only.
function restore() {
  try {
    store.set(sessionStorage.getItem(KEY) === "1")
  } catch {
    // Keep what memory has.
  }
  return () => {}
}

// Outside React, so plain key handlers and the command palette can toggle the window.
const store = createExternalStore(false, restore)

// The element that had focus before the person opened the window, and whether that opening still
// waits to be given focus. A restore after a reload sets neither.
let opener: Element | null = null
let wantsFocus = false

/** True once per opening by the person. */
export function takeFocusRequest() {
  const wanted = wantsFocus
  wantsFocus = false
  return wanted
}

function returnFocus() {
  // A browser refuses focus on a removed or hidden element.
  if (opener instanceof HTMLElement && opener !== document.body) opener.focus()
  if (!opener || opener === document.body || document.activeElement !== opener)
    mainHeading()?.focus()
}

/** `from` is where the person was, when that is not the focused element. */
export function setScratchpadOpen(
  next: boolean | ((open: boolean) => boolean),
  from: Element | null = document.activeElement,
) {
  const open = typeof next === "function" ? next(store.get()) : next
  if (open !== store.get()) {
    wantsFocus = open
    if (open) opener = from
    else if (inScratchpad(from)) returnFocus()
  }
  store.set(open)
  try {
    sessionStorage.setItem(KEY, open ? "1" : "0")
  } catch {
    // Not worth failing the page over.
  }
}

export const toggleScratchpad = (from?: Element | null) => setScratchpadOpen((was) => !was, from)

export const useScratchpadOpen = store.use
