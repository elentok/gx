import { mainHeading } from "./focusMainHeading"

/** Hands focus back to `opener`, or to the page's main heading when it can no longer take it. */
export function returnFocus(opener: Element | null) {
  // A browser refuses focus on a removed or hidden element.
  if (opener instanceof HTMLElement && opener !== document.body) opener.focus()
  if (!opener || opener === document.body || document.activeElement !== opener)
    mainHeading()?.focus()
}
