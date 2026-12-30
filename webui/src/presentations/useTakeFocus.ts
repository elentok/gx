import { useLayoutEffect, type RefObject } from "react"
import { focusPrompt } from "../agents/promptFocus"
import { PROMPT_BOX_SELECTOR } from "../ui/expandable-text/look"

/** A wish to focus the column's message box, held until a box can serve it. */
export type TakeFocus = RefObject<{
  /** The chat being left, whose box must not serve the wish. */
  leaving?: string
} | null>

/** Serves `take` with the box in `column`, which shows the chat `chatId`, or "" for the draft. */
export function useTakeFocus(
  take: TakeFocus | undefined,
  column: RefObject<HTMLElement | null>,
  chatId: string | undefined,
  /** The column shows its Slides tab, so the box is hidden. */
  hidden: boolean,
) {
  useLayoutEffect(() => {
    if (!take?.current || chatId === undefined || take.current.leaving === chatId) return
    if (!hidden && !column.current?.querySelector(PROMPT_BOX_SELECTOR)) return
    take.current = null
    // The person may have moved on while the chat loaded.
    if (!hidden && document.activeElement === document.body) focusPrompt(column)
  })
}
