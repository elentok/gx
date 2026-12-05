import { useCallback, useLayoutEffect, useRef, type UIEvent } from "react"

// A scrolling box that opens at its newest line and follows the content as it grows, until the reader scrolls
// up. `ref` goes on the box and `innerRef` on the wrapper inside it that grows with the content. The effect
// runs once at mount, so attach both on the first render. To start following again, remount the caller.
// `onFollow` hears on each scroll whether the box still follows.
//
// Only the reader's own input (wheel, touch drag, keys, dragging the scrollbar) stops the following. A change
// of scrollTop alone never does: when the box grows (the Working card under it shrinks) or the content
// shrinks, the browser clamps scrollTop upward, and a scroll event that arrives after more content has
// landed looks exactly like the reader leaving.
export function useFollowScroll(onFollow?: (following: boolean) => void) {
  const ref = useRef<HTMLDivElement>(null)
  const innerRef = useRef<HTMLDivElement>(null)
  const stuck = useRef(true)
  // The scrollbar thumb is held: the scroll events that follow are the reader's.
  const dragging = useRef(false)
  // The last scrollTop seen, to tell a drag up from a drag down.
  const lastTop = useRef(0)
  const frame = useRef(0)
  const pin = useCallback(() => {
    if (!ref.current || !stuck.current) return
    ref.current.scrollTop = ref.current.scrollHeight
    lastTop.current = ref.current.scrollTop
  }, [])
  useLayoutEffect(() => {
    pin()
    const box = ref.current
    const leave = () => {
      stuck.current = false
    }
    let touchY = 0
    const onWheel = (e: WheelEvent) => {
      if (e.deltaY < 0) leave()
    }
    const onTouchStart = (e: TouchEvent) => {
      touchY = e.touches[0]?.clientY ?? 0
    }
    const onTouchMove = (e: TouchEvent) => {
      const y = e.touches[0]?.clientY ?? touchY
      // A finger moving down drags the older lines into view.
      if (y > touchY) leave()
      touchY = y
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "ArrowUp" || e.key === "PageUp" || e.key === "Home") leave()
    }
    // A press on the box itself, not on a line in it, is the scrollbar.
    const onPointerDown = (e: PointerEvent) => {
      if (e.target === box) dragging.current = true
    }
    const onPointerUp = () => {
      dragging.current = false
    }
    box?.addEventListener("wheel", onWheel, { passive: true })
    box?.addEventListener("touchstart", onTouchStart, { passive: true })
    box?.addEventListener("touchmove", onTouchMove, { passive: true })
    box?.addEventListener("keydown", onKeyDown)
    box?.addEventListener("pointerdown", onPointerDown)
    window.addEventListener("pointerup", onPointerUp)
    window.addEventListener("pointercancel", onPointerUp)
    let ro: ResizeObserver | undefined
    // The scrolling box never grows with its content: watch the wrapper inside it.
    if (innerRef.current && typeof ResizeObserver !== "undefined") {
      ro = new ResizeObserver(pin)
      ro.observe(innerRef.current)
      // The box shrinks when what sits under it grows (the Working row): keep the bottom in view.
      if (box) ro.observe(box)
    }
    return () => {
      ro?.disconnect()
      cancelAnimationFrame(frame.current)
      box?.removeEventListener("wheel", onWheel)
      box?.removeEventListener("touchstart", onTouchStart)
      box?.removeEventListener("touchmove", onTouchMove)
      box?.removeEventListener("keydown", onKeyDown)
      box?.removeEventListener("pointerdown", onPointerDown)
      window.removeEventListener("pointerup", onPointerUp)
      window.removeEventListener("pointercancel", onPointerUp)
    }
  }, [pin])
  const onScroll = (e: UIEvent<HTMLElement>) => {
    const t = e.currentTarget
    const gap = t.scrollHeight - t.scrollTop - t.clientHeight
    if (gap < 80) stuck.current = true
    else if (dragging.current && t.scrollTop < lastTop.current) stuck.current = false
    lastTop.current = t.scrollTop
    // Still following, yet far from the bottom with no input from the reader: the layout moved the box
    // (a clamp, or content that landed before this event). Take the bottom back now.
    if (stuck.current && gap >= 80) pin()
    // The box can also grow, get clamped and return to its old size before the next frame, which the
    // ResizeObserver does not report. Look once more after this frame has laid out.
    if (stuck.current) {
      cancelAnimationFrame(frame.current)
      frame.current = requestAnimationFrame(() => {
        const box = ref.current
        if (box && stuck.current && box.scrollHeight - box.scrollTop - box.clientHeight >= 80) pin()
      })
    }
    onFollow?.(stuck.current)
  }
  return { ref, innerRef, onScroll }
}
