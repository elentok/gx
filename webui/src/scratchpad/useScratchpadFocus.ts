import { useEffect, useRef, useState } from "react"
import type { CodeEditorHandle } from "../ui/expandable-text/types"
import { useCoarsePointer } from "../useWide"
import { takeFocusRequest } from "./openStore"

// Past any text's end; the editor clamps it.
const END = { start: Number.MAX_SAFE_INTEGER, end: Number.MAX_SAFE_INTEGER }

/**
 * Gives an opening by the person its focus: the text with the caret at the end, or the window while
 * the text is not there and on touch, where a focused text would raise the keyboard. The text is the
 * textarea in `text`, or the vi editor handed to `setEditor`, which arrives late on its first load.
 */
export function useScratchpadFocus(shown: boolean, loaded: boolean) {
  const root = useRef<HTMLDivElement>(null)
  const text = useRef<HTMLTextAreaElement>(null)
  const [editor, setEditor] = useState<CodeEditorHandle | null>(null)
  const waiting = useRef(false)
  const coarse = useCoarsePointer()
  useEffect(() => {
    if (!shown) return
    const asked = takeFocusRequest()
    // Focus that left the window while the text loaded stays where the person put it.
    const stillWaiting = waiting.current && document.activeElement === root.current
    if (!asked && !stillWaiting) return
    const field = coarse || !loaded ? null : text.current
    const vi = coarse || !loaded ? null : editor
    waiting.current = !coarse && !field && !vi
    if (vi) return vi.restore(END, false)
    if (!field) return root.current?.focus()
    field.focus()
    field.setSelectionRange(field.value.length, field.value.length)
  }, [shown, loaded, coarse, editor])
  return { root, text, editor, setEditor }
}
