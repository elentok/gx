import type { DiffView } from "./DiffBody"

const KEY = "gx.diff.view"

// Storage is a convenience; the page works without it.
export function readView(): DiffView {
  try {
    return localStorage.getItem(KEY) === "split" ? "split" : "unified"
  } catch {
    return "unified"
  }
}

const WRAP_KEY = "gx.diff.wrap"

export function readWrap(): boolean {
  try {
    return localStorage.getItem(WRAP_KEY) === "1"
  } catch {
    return false
  }
}

export function writeWrap(on: boolean) {
  try {
    localStorage.setItem(WRAP_KEY, on ? "1" : "0")
  } catch {
    // See above.
  }
}

export function writeView(v: DiffView) {
  try {
    localStorage.setItem(KEY, v)
  } catch {
    // See above.
  }
}
