/**
 * Marks the page root with the last kind of input: `data-input="keyboard"` after a key press, `"pointer"` after a
 * pointer move or press. A menu item's focus ring needs it, because Chromium matches `:focus-visible` on a menu a
 * mouse opened.
 */
const EVENTS = { keydown: "keyboard", pointermove: "pointer", pointerdown: "pointer" } as const

/** Starts the tracking on `doc`; returns a function that stops it. */
export function installInputModality(doc: Document = document): () => void {
  const handlers = Object.entries(EVENTS).map(([type, mode]) => {
    const handler = () => doc.documentElement.setAttribute("data-input", mode)
    doc.addEventListener(type, handler, true)
    return () => doc.removeEventListener(type, handler, true)
  })
  return () => {
    for (const off of handlers) off()
  }
}
