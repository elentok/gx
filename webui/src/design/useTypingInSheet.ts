import { useEffect, useState } from "react"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import { useDevice } from "../useWide"

const inSheet = (el: EventTarget | null) =>
  el instanceof Element && !!el.closest("[data-question-sheet]")

/**
 * Scrolls only the sheet's own body, so the field clears the Prev/Next row below it. `scrollIntoView` on the
 * field would also scroll the page column around the sheet and push the sheet's title out of view.
 */
function revealField(field: Element | null) {
  const sheet = field?.closest("[data-question-sheet]")
  if (!field || !sheet) return
  const body = sheet.querySelector<HTMLElement>('[data-testid="question-body"]')
  if (body) {
    const f = field.getBoundingClientRect()
    const b = body.getBoundingClientRect()
    if (f.bottom > b.bottom) body.scrollTop += f.bottom - b.bottom
    else if (f.top < b.top) body.scrollTop -= b.top - f.top
  }
  // A sheet partly outside the visible viewport gets its top (dots row and title) back in view.
  const vv = window.visualViewport
  const top = vv?.offsetTop ?? 0
  const bottom = top + (vv?.height ?? window.innerHeight)
  const s = sheet.getBoundingClientRect()
  if (s.top < top || s.bottom > bottom) sheet.scrollIntoView?.({ block: "start" })
}

/**
 * True while a person types in a question sheet with the on-screen keyboard up. The chat hides its composer
 * then: under the sheet it would leave the answer or note only a line or two.
 */
export function useTypingInSheet(): boolean {
  const keyboardOpen = useKeyboardOpen()
  const device = useDevice()
  const [focused, setFocused] = useState(false)
  useEffect(() => {
    const onFocusIn = () => setFocused(inSheet(document.activeElement))
    // On focusout `activeElement` is already body, so the next field is read from `relatedTarget`.
    const onFocusOut = (e: FocusEvent) => setFocused(inSheet(e.relatedTarget))
    onFocusIn()
    document.addEventListener("focusin", onFocusIn)
    document.addEventListener("focusout", onFocusOut)
    return () => {
      document.removeEventListener("focusin", onFocusIn)
      document.removeEventListener("focusout", onFocusOut)
    }
  }, [])
  const typing = focused && keyboardOpen && device !== "desktop"
  useEffect(() => {
    if (!typing) return
    // After the layout has given the sheet its new height, bring the field into view.
    const frame = requestAnimationFrame(() => revealField(document.activeElement))
    return () => cancelAnimationFrame(frame)
  }, [typing])
  return typing
}
