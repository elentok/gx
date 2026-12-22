import { type RefObject, useEffect } from "react"

const EDGE_GAP = 16

/**
 * Caps the element's height at the visual viewport minus a gap, and again on its resize. iOS Safari
 * does not shrink the layout viewport for the on-screen keyboard, so `dvh` would not follow it.
 */
export const useViewportMaxHeight = (el: RefObject<HTMLElement | null>) => {
  useEffect(() => {
    const vv = window.visualViewport
    const node = el.current
    if (!vv || !node) return
    const measure = () => {
      node.style.maxHeight = `${Math.max(0, Math.round(vv.height - EDGE_GAP))}px`
    }
    measure()
    vv.addEventListener("resize", measure)
    return () => {
      vv.removeEventListener("resize", measure)
      node.style.maxHeight = ""
    }
  }, [el])
}
