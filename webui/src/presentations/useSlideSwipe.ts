import { useRef } from "react"
import { NO_SIDEBAR_SWIPE_ATTR, SWIPE_MIN_PX } from "../shell/useSidebarSwipe"

/**
 * The props of a surface where a horizontal swipe changes the slide: `onSwipe` gets 1 for a swipe
 * left and -1 for a swipe right. The surface also stops the sidebar swipe.
 */
export function useSlideSwipe(onSwipe: (step: 1 | -1) => void) {
  const start = useRef<{ x: number; y: number } | null>(null)
  return {
    [NO_SIDEBAR_SWIPE_ATTR]: true,
    onTouchStart: (e: React.TouchEvent) => {
      // A second finger is a pinch, not a swipe.
      start.current =
        e.touches.length === 1 ? { x: e.touches[0].clientX, y: e.touches[0].clientY } : null
    },
    onTouchEnd: (e: React.TouchEvent) => {
      const from = start.current
      start.current = null
      const to = e.changedTouches[0]
      if (!from || !to) return
      const dx = to.clientX - from.x
      const dy = to.clientY - from.y
      if (Math.abs(dx) < SWIPE_MIN_PX || Math.abs(dx) < 2 * Math.abs(dy)) return
      onSwipe(dx < 0 ? 1 : -1)
    },
  }
}
