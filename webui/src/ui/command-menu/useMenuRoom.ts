import { useEffect, type RefObject } from "react"

// The menu sits 6px off the field; the rest keeps it clear of the screen edge.
const OFFSET = 6
const EDGE_GAP = 8
// Below this the menu is a sliver nobody can use; a stale measurement must not shrink it that far.
const MIN_ROOM = 120

const scrollingAncestor = (el: HTMLElement) => {
  for (let p = el.parentElement; p; p = p.parentElement) {
    if (/^(auto|scroll)$/.test(getComputedStyle(p).overflowY)) return p
  }
}

/** Scrolls `box` until the whole menu fits below the field, keeping the field's top inside the box. */
const scrollToFit = (box: HTMLElement, field: HTMLElement, menu: HTMLElement) => {
  // The cap goes first: it hides the menu's own height and limits how far the box can scroll.
  menu.style.maxHeight = "none"
  const { top, bottom } = box.getBoundingClientRect()
  const r = field.getBoundingClientRect()
  const missing = r.bottom + OFFSET + menu.getBoundingClientRect().height + EDGE_GAP - bottom
  const by = Math.min(missing, r.top - top)
  if (by > 0) box.scrollTop += by
}

/**
 * Caps the menu's height at the room between its field and the edge of the visual viewport; does
 * nothing when off or without visualViewport. iOS Safari does not shrink the layout viewport for the
 * on-screen keyboard, so the room is measured against the visual viewport. A below menu inside a
 * scrolling box also scrolls that box and stays inside it. `menu` is the absolutely positioned menu;
 * its parent is the field's wrapper. A new `content` key measures again.
 */
export const useMenuRoom = (
  menu: RefObject<HTMLElement | null>,
  placement: "above" | "below",
  on: boolean,
  content: string,
) => {
  // biome-ignore lint/correctness/useExhaustiveDependencies: new content changes the menu's height, so it measures again.
  useEffect(() => {
    const vv = window.visualViewport
    const el = menu.current
    const field = el?.parentElement
    if (!on || !vv || !el || !field) return
    const box = placement === "below" ? scrollingAncestor(field) : undefined
    const measure = () => {
      if (box) scrollToFit(box, field, el)
      const r = field.getBoundingClientRect()
      const top = vv.offsetTop ?? 0
      const end = Math.min(top + vv.height, box?.getBoundingClientRect().bottom ?? Infinity)
      const space = placement === "above" ? r.top - top : end - r.bottom
      // Set on the element, not through state: a frame with another cap would clamp the box's scroll.
      el.style.maxHeight = `${Math.max(MIN_ROOM, Math.round(space - OFFSET - EDGE_GAP))}px`
    }
    measure()
    // Coming back from another app moves the viewport without a visualViewport event, so re-measure on these too.
    const later = () => requestAnimationFrame(measure)
    vv.addEventListener("resize", measure)
    vv.addEventListener("scroll", measure)
    window.addEventListener("resize", measure)
    window.addEventListener("pageshow", later)
    document.addEventListener("visibilitychange", later)
    document.addEventListener("focusin", later)
    return () => {
      vv.removeEventListener("resize", measure)
      vv.removeEventListener("scroll", measure)
      window.removeEventListener("resize", measure)
      window.removeEventListener("pageshow", later)
      document.removeEventListener("visibilitychange", later)
      document.removeEventListener("focusin", later)
      el.style.maxHeight = ""
    }
  }, [menu, placement, on, content])
}
