import { createExternalStore } from "./externalStore"

// Open state of the Command palette (Cmd/Ctrl+P), kept outside React state like jumpOpen.ts.
const store = createExternalStore(false)

let opener: Element | null = null

export function setCommandOpen(next: boolean | ((open: boolean) => boolean)) {
  const open = typeof next === "function" ? next(store.get()) : next
  if (open && !store.get()) opener = document.activeElement
  store.set(open)
}

/** What had focus before the palette took it, for a command that hands focus back later. */
export const commandOpener = () => opener

export const useCommandOpen = store.use
