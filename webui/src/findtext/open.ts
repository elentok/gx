import { createExternalStore } from "../shell/externalStore"
import { returnFocus } from "../shell/returnFocus"
import { registerTimerDisposer } from "../timerDisposers"

// Outside React state, so opening the window re-renders only the window, not AppShell.
const store = createExternalStore(false)

let opener: Element | null = null
let pending: ReturnType<typeof setTimeout> | undefined
registerTimerDisposer(() => clearTimeout(pending))

/** `from` is where the person was, when that is not the focused element. */
export function setFindOpen(open: boolean, from: Element | null = document.activeElement) {
  if (open) opener = from
  store.set(open)
}

/** Closes and hands focus back. A pick that opens another page uses `setFindOpen(false)`. */
export function dismissFind() {
  // The dismiss layer also calls this for a click outside while the window is closed.
  if (!store.get()) return
  setFindOpen(false)
  // Later: on a press outside, the browser moves focus after the pointerdown that closed the window.
  // A menu the press opened keeps the focus it took, or Escape would not reach it.
  pending = setTimeout(() => {
    if (!document.activeElement?.closest('[role="menu"]')) returnFocus(opener)
  }, 0)
}

export const useFindOpen = store.use
