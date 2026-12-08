import { useLayoutEffect, useRef } from "react"

// How long an upward wheel or key may wait for the scroll it causes. One that scrolls nothing (a wheel over a
// nested area) never gets that scroll, so the wait has to end by itself.
const INPUT_SCROLL_MS = 200

// A scrolling box that opens at its newest line and follows the content as it grows, until the reader scrolls
// up. `ref` goes on the box and `innerRef` on the wrapper inside it that grows with the content. The effect
// runs once at mount, so attach both on the first render. `onFollow` hears each change of whether the box
// follows.
//
// Only the reader's own input stops the following. A move of scrollTop alone never does: the browser makes
// those too (a clamp after the layout changed, find-in-page, an anchor link).
export function useFollowScroll(onFollow?: (following: boolean) => void) {
  const ref = useRef<HTMLDivElement>(null)
  const innerRef = useRef<HTMLDivElement>(null)
  const scrolled = useRef(() => {})
  const heard = useRef(onFollow)
  useLayoutEffect(() => {
    heard.current = onFollow
  })
  useLayoutEffect(() => {
    const box = ref.current
    if (!box) return
    let following = true
    const follow = (next: boolean) => {
      if (next === following) return
      following = next
      heard.current?.(next)
    }
    // The scroll bar and a finger say nothing about direction, so the scroll events they cause decide.
    let barHeld = false
    let finger: "up" | "down" | "moved" = "up"
    // The last scrollTop seen, to tell a move up from a move down.
    let lastTop = 0
    // Set while an upward wheel or key waits for its scroll: the box still looks to be at the bottom then, and a
    // pin would pull the reader back before the scroll shows.
    let awaited: ReturnType<typeof setTimeout> | undefined
    const settle = () => {
      clearTimeout(awaited)
      awaited = undefined
    }
    const gap = () => box.scrollHeight - box.scrollTop - box.clientHeight
    const pin = () => {
      if (!following || awaited) return
      box.scrollTop = box.scrollHeight
      lastTop = box.scrollTop
    }
    const takeBack = () => {
      if (gap() >= 80) pin()
    }
    let frame = 0
    scrolled.current = () => {
      // The input is judged before any pin, so a drag up is never pulled back.
      if (box.scrollTop < lastTop) {
        if (awaited || barHeld || finger === "moved") follow(false)
        settle()
      } else if (gap() < 80) follow(true)
      lastTop = box.scrollTop
      takeBack()
      // A box that grew and shrank back within one frame is no size change to the observer.
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(takeBack)
    }
    pin()
    // Key events need focus. -1 gives it on a click without adding a Tab stop.
    if (!box.hasAttribute("tabindex")) box.tabIndex = -1
    // At its top the box cannot scroll up, as in a short chat.
    const awaitScrollUp = () => {
      if (box.scrollTop <= 0) return
      settle()
      // No scroll came, so make up for the pins held back meanwhile.
      awaited = setTimeout(() => {
        settle()
        pin()
      }, INPUT_SCROLL_MS)
    }
    // A wheel with Ctrl is a pinch zoom.
    const onWheel = (e: WheelEvent) => {
      if (e.deltaY < 0 && !e.ctrlKey) awaitScrollUp()
    }
    const onKeyDown = (e: KeyboardEvent) => {
      const up = ["ArrowUp", "PageUp", "Home"].includes(e.key) || (e.key === " " && e.shiftKey)
      if (up) awaitScrollUp()
    }
    // A press on the box itself, not on the content in it, is the scroll bar.
    const onPointerDown = (e: PointerEvent) => {
      if (e.target === box) barHeld = true
    }
    const release = () => {
      barHeld = false
    }
    // Touch events, not pointer events: iOS cancels the pointer early in a drag.
    const onTouchStart = () => {
      finger = "down"
    }
    const onTouchMove = () => {
      finger = "moved"
    }
    const onTouchEnd = (e: TouchEvent) => {
      if (!e.touches?.length) finger = "up"
    }
    const passive = { passive: true }
    // Not passive: a passive listener can run after the box has scrolled, and a wheel that reached the top
    // would then look like one that could not scroll.
    box.addEventListener("wheel", onWheel, { passive: false })
    box.addEventListener("keydown", onKeyDown)
    box.addEventListener("pointerdown", onPointerDown)
    box.addEventListener("touchstart", onTouchStart, passive)
    box.addEventListener("touchmove", onTouchMove, passive)
    box.addEventListener("touchend", onTouchEnd, passive)
    box.addEventListener("touchcancel", onTouchEnd, passive)
    // The release can happen outside the box.
    window.addEventListener("pointerup", release)
    window.addEventListener("pointercancel", release)
    // The scrolling box never grows with its content: watch the wrapper inside it. The box shrinks when what
    // sits under it grows (the Working row), so watch it too.
    let ro: ResizeObserver | undefined
    if (innerRef.current && typeof ResizeObserver !== "undefined") {
      ro = new ResizeObserver(() => {
        if (!awaited && gap() <= 1) follow(true)
        pin()
      })
      ro.observe(innerRef.current)
      ro.observe(box)
    }
    return () => {
      settle()
      cancelAnimationFrame(frame)
      ro?.disconnect()
      box.removeEventListener("wheel", onWheel)
      box.removeEventListener("keydown", onKeyDown)
      box.removeEventListener("pointerdown", onPointerDown)
      box.removeEventListener("touchstart", onTouchStart)
      box.removeEventListener("touchmove", onTouchMove)
      box.removeEventListener("touchend", onTouchEnd)
      box.removeEventListener("touchcancel", onTouchEnd)
      window.removeEventListener("pointerup", release)
      window.removeEventListener("pointercancel", release)
    }
  }, [])
  const onScroll = () => scrolled.current()
  return { ref, innerRef, onScroll }
}
