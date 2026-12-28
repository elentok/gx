// The chat header registers while mounted; the Leader key lives outside it, so they meet here.
let current: (() => void) | null = null

export function registerLinksOpener(open: () => void): () => void {
  current = open
  return () => {
    if (current === open) current = null
  }
}

/** True while a "Links" button is mounted. */
export const hasLinksOpener = () => current !== null

/** Opens the mounted button's link list. */
export function openLinks(): void {
  current?.()
}
