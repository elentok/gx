// The unsaved text, shared by this browser's tabs. It lives in localStorage, outside the page cache,
// so a sign out keeps it. Storage can throw, and then there is no copy.

export interface LocalCopy {
  text: string
  /** The server revision the text was typed over. */
  revision: number
}

export const COPY_KEY = "gx.scratchpad.copy"

export function parseCopy(raw: string | null): LocalCopy | null {
  try {
    const { text, revision } = JSON.parse(raw ?? "")
    if (typeof text === "string" && Number.isFinite(revision)) return { text, revision }
  } catch {
    // Broken storage is the same as nothing stored.
  }
  return null
}

export function readCopy(): LocalCopy | null {
  try {
    return parseCopy(localStorage.getItem(COPY_KEY))
  } catch {
    return null
  }
}

export function writeCopy(text: string, revision: number) {
  try {
    localStorage.setItem(COPY_KEY, JSON.stringify({ text, revision }))
  } catch {
    // Saving goes on without it.
  }
}

export function removeCopy() {
  try {
    localStorage.removeItem(COPY_KEY)
  } catch {
    // A copy left behind is dropped on a later load.
  }
}

/**
 * The server holds `held`: drops the copy of it. A copy of `typed`, this tab's later text, moves to
 * the new revision. Any other text is another tab's and stays.
 */
export function settleCopy(held: string, typed: string, revision: number) {
  const copy = readCopy()
  if (copy?.text === held) removeCopy()
  else if (copy?.text === typed) writeCopy(typed, revision)
}
