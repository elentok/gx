import { useEffect, type RefObject } from "react"
import { hasLayer, useIsTopLayer } from "../ui/modal/layers"

/**
 * Escape and click-outside dismissal for a palette popover. Escape closes only while this palette is
 * the topmost layer; a press outside `root` closes it unless `phone` (full screen). Returns the
 * layer guard so the caller's open shortcut can stand down while another modal is open.
 */
export function useDismissLayer({
  open,
  close,
  root,
  phone,
}: {
  open: boolean
  close: () => void
  root: RefObject<HTMLElement | null>
  phone: boolean
}) {
  const isTop = useIsTopLayer(open)

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && isTop()) close()
    }
    const outside = (e: PointerEvent) => {
      // A row's menu and its dialogs sit in portals outside the popover.
      if ((e.target as Element).closest?.('[role="menu"],[role="dialog"]')) return
      if (!phone && root.current && !root.current.contains(e.target as Node)) close()
    }
    // Pointer events, because a menu trigger cancels pointerdown and so sends no mousedown. A touch
    // waits for pointerup, which a scroll never sends.
    const onDown = (e: PointerEvent) => {
      if (e.pointerType !== "touch") outside(e)
    }
    const onUp = (e: PointerEvent) => {
      if (e.pointerType === "touch") outside(e)
    }
    window.addEventListener("keydown", onKey)
    document.addEventListener("pointerdown", onDown)
    document.addEventListener("pointerup", onUp)
    return () => {
      window.removeEventListener("keydown", onKey)
      document.removeEventListener("pointerdown", onDown)
      document.removeEventListener("pointerup", onUp)
    }
  }, [phone, close, isTop, root])

  return { isTop, hasLayer }
}
