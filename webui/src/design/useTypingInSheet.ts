import { useEffect, useState } from "react"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import { useDevice } from "../useWide"

const inSheet = (el: EventTarget | null) =>
  el instanceof Element && !!el.closest("[data-question-sheet]")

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
    const frame = requestAnimationFrame(() =>
      document.activeElement?.scrollIntoView?.({ block: "nearest" }),
    )
    return () => cancelAnimationFrame(frame)
  }, [typing])
  return typing
}
