import { useEffect, useState, type KeyboardEvent } from "react"

/**
 * The keyboard cursor of a list under a text box: arrows move it and wrap, Enter picks, and the row
 * under it stays in view. The caller resets the cursor when the rows are replaced.
 */
export function useListKeys({
  count,
  rowId,
  onEnter,
}: {
  count: number
  /** The DOM id of the row at `index`. */
  rowId: (index: number) => string
  onEnter: (index: number) => void
}) {
  const [cursor, setCursor] = useState(0)
  const activeId = cursor < count ? rowId(cursor) : undefined

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault()
      if (count === 0) return
      setCursor((c) => (c + (e.key === "ArrowDown" ? 1 : count - 1)) % count)
    } else if (e.key === "Enter") {
      e.preventDefault()
      if (cursor < count) onEnter(cursor)
    }
  }

  useEffect(() => {
    document.getElementById(activeId ?? "")?.scrollIntoView?.({ block: "nearest" })
  }, [activeId])

  return { cursor, setCursor, activeId, onKeyDown }
}
