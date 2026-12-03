const KEY = "gx.claude.warningHidden"
const HIDE_MS = 24 * 60 * 60 * 1000

/** A hidden early warning: when the hide expires, and the login end it was made for. */
export type WarningHide = { until: number; end: string }

// Storage is a convenience; the page works without it.
export function readHide(): WarningHide | null {
  try {
    const hide = JSON.parse(localStorage.getItem(KEY) ?? "null") as WarningHide | null
    return typeof hide?.until === "number" && hide.until > Date.now() ? hide : null
  } catch {
    return null
  }
}

export function writeHide(end: string): WarningHide {
  const hide = { until: Date.now() + HIDE_MS, end }
  try {
    localStorage.setItem(KEY, JSON.stringify(hide))
  } catch {
    // See above.
  }
  return hide
}
