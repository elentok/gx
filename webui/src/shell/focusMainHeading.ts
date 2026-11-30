import { registerTimerDisposer } from "../timerDisposers"

/** Marks the page title element every landing page renders; it is focusable with tabIndex -1. */
export const MAIN_HEADING_ATTR = "data-main-heading"

/** The page the app shows. The app routes by hash, so the pathname alone never changes. */
export const locationKey = () => window.location.pathname + window.location.hash

export const mainHeading = () => document.querySelector<HTMLElement>(`[${MAIN_HEADING_ATTR}]`)

const POLL_MS = 50
const POLL_LIMIT_MS = 2000

let cancelPending: (() => void) | undefined
const cancelLandingFocus = () => cancelPending?.()
registerTimerDisposer(cancelLandingFocus)

/**
 * After an action removed the open page's entity: waits for navigation to leave `fromPath` and for a heading other
 * than `oldHeading`, then focuses it. The URL alone is not enough: the router commits the new page in a React
 * transition, so the old heading outlives the old URL. A slow page is awaited by watching the DOM.
 */
export function focusMainHeadingAfterLanding(fromPath: string, oldHeading: Element | null) {
  cancelLandingFocus()
  const land = () => {
    const heading = mainHeading()
    if (locationKey() === fromPath || !heading || heading === oldHeading) return false
    heading.focus()
    return document.activeElement === heading
  }
  const start = Date.now()
  const tick = () => {
    if (land()) return
    if (Date.now() - start < POLL_LIMIT_MS) {
      timer = setTimeout(tick, POLL_MS)
      return
    }
    const observer = new MutationObserver(() => {
      if (land()) observer.disconnect()
    })
    observer.observe(document.body, { childList: true, subtree: true })
    cancelPending = () => observer.disconnect()
  }
  let timer = setTimeout(tick, 0)
  cancelPending = () => clearTimeout(timer)
}
