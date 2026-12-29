import type { FocusEvent, RefObject } from "react"

/**
 * The Design row closes again when the empty box loses focus to something outside the composer
 * (focus moving into its own buttons, the large editor or a menu keeps it open).
 */
export function useCloseEmptyOnBlur({
  hasContent,
  busy,
  root,
  setOpen,
}: {
  hasContent: boolean
  busy: boolean
  root: RefObject<HTMLElement | null>
  setOpen: (open: boolean) => void
}) {
  return (e: FocusEvent<HTMLElement>) => {
    const to = e.relatedTarget as HTMLElement | null
    if (hasContent || busy) return
    if (
      to &&
      (root.current?.contains(to) || to.closest('[role="dialog"],[role="menu"],[role="listbox"]'))
    )
      return
    if (e.currentTarget.contains(to)) return
    setOpen(false)
  }
}
