/** Marks the window's root. */
export const SCRATCHPAD_ATTR = "data-scratchpad"

export const inScratchpad = (target: EventTarget | null) =>
  target instanceof Element && target.closest(`[${SCRATCHPAD_ATTR}]`) !== null

const held = new WeakSet<Event>()

/**
 * A page popover's `onEscapeKeyDown`. The popover library listens on the document in the capture
 * phase, so the window cannot stop the key before it gets there.
 */
export function holdScratchpadEscape(e: KeyboardEvent) {
  if (!inScratchpad(e.target)) return
  e.preventDefault()
  held.add(e)
}

/** Whether a popover held this Escape, which the vi editor then skips as default-prevented. */
export const wasHeld = (e: Event) => held.has(e)
