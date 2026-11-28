import { useLayoutEffect, useRef, type UIEvent } from "react"

// A scrolling box that opens at its newest line and follows the content as it grows, until the reader scrolls
// up. `ref` goes on the box and `innerRef` on the wrapper inside it that grows with the content. The effect
// runs once at mount, so attach both on the first render. To start following again, remount the caller.
// `onFollow` hears on each scroll whether the box still follows.
export function useFollowScroll(onFollow?: (following: boolean) => void) {
  const ref = useRef<HTMLDivElement>(null)
  const innerRef = useRef<HTMLDivElement>(null)
  const stuck = useRef(true)
  // The last scrollTop seen. Our own pins fire their scroll events a frame later, when the content may have
  // grown past the 80px slack (a message, the Working row): only a scroll that moves up is the reader leaving.
  const lastTop = useRef(0)
  // The content height at the last scroll event. Shrinking content (the Working row leaves, tool calls fold)
  // makes the browser clamp scrollTop upward: that is not the reader leaving.
  const lastHeight = useRef(0)
  useLayoutEffect(() => {
    const pin = () => {
      if (!ref.current || !stuck.current) return
      ref.current.scrollTop = ref.current.scrollHeight
      lastTop.current = ref.current.scrollTop
      lastHeight.current = ref.current.scrollHeight
    }
    pin()
    // The scrolling box never grows with its content: watch the wrapper inside it.
    if (!innerRef.current || typeof ResizeObserver === "undefined") return
    const ro = new ResizeObserver(pin)
    ro.observe(innerRef.current)
    // The box shrinks when what sits under it grows (the Working row): keep the bottom in view.
    if (ref.current) ro.observe(ref.current)
    return () => ro.disconnect()
  }, [])
  const onScroll = (e: UIEvent<HTMLElement>) => {
    const t = e.currentTarget
    const gap = t.scrollHeight - t.scrollTop - t.clientHeight
    if (gap < 80) stuck.current = true
    else if (t.scrollTop < lastTop.current && t.scrollHeight >= lastHeight.current)
      stuck.current = false
    lastTop.current = t.scrollTop
    lastHeight.current = t.scrollHeight
    onFollow?.(stuck.current)
  }
  return { ref, innerRef, onScroll }
}
