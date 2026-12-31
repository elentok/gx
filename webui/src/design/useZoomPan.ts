import { useEffect, useLayoutEffect, useRef, useState } from "react"
import {
  clampPan,
  compareFit,
  fitScale,
  fitView,
  isFit,
  recentre,
  type Size,
  toggleView,
  type View,
  zoomAt,
} from "./viewerGeometry"

const DOUBLE_TAP_MS = 300
const DOUBLE_TAP_PX = 30
const WHEEL_ZOOM_STEP = 0.01
const SWIPE_PX = 60

/** Marks an element inside the stage element that takes gestures, and the box its picture is drawn in. */
const PANE = "[data-zoom-pane]"
const STAGE = "[data-zoom-stage]"

export const dpr = () => window.devicePixelRatio || 1

interface Options {
  /** A swipe at Fit moves between `last + 1` pictures. */
  index?: number
  last?: number
  onStep?: (to: number) => void
  /**
   * For pictures inside a page that scrolls, drawn in one or more panes that share one view.
   * At Fit the page keeps the wheel and the swipe, Fit never enlarges, and the browser's own pinch is off.
   * `layout` names the arrangement of the panes, so a change of it measures them again.
   */
  inPage?: { natural: Size; layout: string }
}

/** The zoom and pan of the picture in the stage: wheel, pinch, drag, double tap and swipe, plus the Fit/100% toggle. `onStep` is called with the neighbour a swipe at Fit moves to. */
export function useZoomPan(
  stageRef: React.RefObject<HTMLDivElement | null>,
  { index = 0, last = 0, onStep, inPage }: Options,
) {
  const fit = inPage ? compareFit : fitScale
  // null is Fit, so a resize keeps the whole image on screen.
  const [zoomed, setZoomed] = useState<{ view: View; stage: Size } | null>(null)
  const [loaded, setNatural] = useState<Size | null>(null)
  const [stage, setStage] = useState<Size>({ w: 0, h: 0 })
  // A picture with no size of its own (an SVG may state none) takes the stage's, and fills it.
  const natural = inPage?.natural ?? (loaded && !(loaded.w && loaded.h) ? stage : loaded)
  const ready = natural && stage.w > 0 && stage.h > 0
  let view: View | null = null
  if (ready) {
    if (!zoomed) view = fitView(natural, stage, fit)
    // Panes differ in width between layouts, so the stored view is carried over to this one.
    else if (inPage) view = recentre(zoomed.view, natural, zoomed.stage, stage, fit)
    else view = zoomed.view
  }
  const atFit = !view || !natural || isFit(view, natural, stage, fit)
  const live = useRef({ view, natural, stage, atFit, fit, inPage: !!inPage })
  live.current = { view, natural, stage, atFit, fit, inPage: !!inPage }
  const pointers = useRef(new Map<number, { x: number; y: number }>())
  const lastTap = useRef({ t: 0, x: 0, y: 0 })
  const sawTouch = useRef(false)
  const swipeFrom = useRef<number | null>(null)

  const show = (next: View) => {
    const { natural, stage, fit, inPage } = live.current
    // In a page, a view back at Fit must give the scroll back.
    if (inPage && natural && isFit(next, natural, stage, fit)) return setZoomed(null)
    setZoomed({ view: next, stage })
  }

  /** Back to Fit, and wait for the next picture's size. */
  const reset = () => {
    setZoomed(null)
    setNatural(null)
  }

  /** The box the picture is drawn in: the one of the pane holding `from`, else the first. */
  const box = (from?: EventTarget | null) => {
    const root = (from instanceof Element && from.closest(PANE)) || stageRef.current
    return root?.querySelector(STAGE) ?? stageRef.current
  }

  // biome-ignore lint/correctness/useExhaustiveDependencies: `box` reads only the ref, and a new layout means new panes to measure.
  useLayoutEffect(() => {
    const measure = () => {
      const r = box()?.getBoundingClientRect()
      if (!r) return
      setStage((s) => (s.w === r.width && s.h === r.height ? s : { w: r.width, h: r.height }))
    }
    measure()
    window.addEventListener("resize", measure)
    // A page column can change width without the window doing so.
    const observer =
      inPage && typeof ResizeObserver !== "undefined" ? new ResizeObserver(measure) : null
    if (stageRef.current) observer?.observe(stageRef.current)
    return () => {
      window.removeEventListener("resize", measure)
      observer?.disconnect()
    }
  }, [stageRef, inPage?.layout])

  const local = (clientX: number, clientY: number, from?: EventTarget | null) => {
    const r = box(from)?.getBoundingClientRect()
    return { x: clientX - (r?.left ?? 0), y: clientY - (r?.top ?? 0) }
  }

  const toggle = (clientX: number, clientY: number, from?: EventTarget | null) => {
    const { view, natural, stage, fit } = live.current
    if (!view || !natural) return
    const p = local(clientX, clientY, from)
    show(toggleView(view, p.x, p.y, natural, stage, dpr(), fit))
  }

  const zoomTo = (scale: number, p: { x: number; y: number }) => {
    const { view, natural, stage, fit } = live.current
    if (!view || !natural) return
    show(zoomAt(view, scale, p.x, p.y, natural, stage, dpr(), fit))
  }

  const panBy = (dx: number, dy: number) => {
    const { view, natural, stage } = live.current
    if (!view || !natural) return
    show(clampPan({ scale: view.scale, x: view.x + dx, y: view.y + dy }, natural, stage))
  }

  // Zoom keys and buttons act around the middle of the stage.
  const zoomBy = (to: (view: View, natural: Size, dpr: number) => number | "fit") => {
    const { view, natural, stage } = live.current
    if (!view || !natural) return
    const next = to(view, natural, dpr())
    if (next === "fit") return setZoomed(null)
    zoomTo(next, { x: stage.w / 2, y: stage.h / 2 })
  }
  const toggleMiddle = () => toggle(live.current.stage.w / 2, live.current.stage.h / 2)

  // Native and not passive: React's own listeners cannot prevent the browser's scroll or pinch.
  // biome-ignore lint/correctness/useExhaustiveDependencies: the handlers read the current state from refs.
  useEffect(() => {
    const el = stageRef.current
    if (!el) return
    const outsidePanes = (e: Event) =>
      live.current.inPage && !(e.target instanceof Element && e.target.closest(PANE))
    const onWheel = (e: WheelEvent) => {
      if (outsidePanes(e)) return
      const { view, atFit, inPage } = live.current
      if (inPage && atFit && !e.ctrlKey) return
      e.preventDefault()
      if (!view) return
      if (!e.ctrlKey) return panBy(-e.deltaX, -e.deltaY)
      const p = local(e.clientX, e.clientY, e.target)
      zoomTo(view.scale * Math.exp(-e.deltaY * WHEEL_ZOOM_STEP), p)
    }
    const onTouch = (e: TouchEvent) => {
      if (live.current.inPage && !outsidePanes(e) && e.touches.length >= 2) e.preventDefault()
    }
    // Safari reports a trackpad pinch as gesture events. A touch pinch is already two pointers.
    let gestureScale = 1
    const onGesture = (e: Event) => {
      if (!live.current.inPage || outsidePanes(e)) return
      e.preventDefault()
      const { scale, clientX, clientY } = e as Event & {
        scale: number
        clientX: number
        clientY: number
      }
      const { view } = live.current
      if (e.type === "gesturechange" && view && pointers.current.size === 0) {
        zoomTo(view.scale * (scale / gestureScale), local(clientX, clientY, e.target))
      }
      gestureScale = scale || 1
    }
    const listeners = [
      ["wheel", onWheel],
      ["touchstart", onTouch],
      ["touchmove", onTouch],
      ["gesturestart", onGesture],
      ["gesturechange", onGesture],
    ] as [string, EventListener][]
    for (const [type, on] of listeners) el.addEventListener(type, on, { passive: false })
    return () => {
      for (const [type, on] of listeners) el.removeEventListener(type, on)
    }
  }, [stageRef])

  const onPointerDown = (e: React.PointerEvent) => {
    sawTouch.current = e.pointerType === "touch"
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY })
    // A second finger makes it a pinch, never a swipe.
    swipeFrom.current = pointers.current.size === 1 ? e.clientX : null
    e.currentTarget.setPointerCapture?.(e.pointerId)
  }

  const onPointerMove = (e: React.PointerEvent) => {
    const prev = pointers.current.get(e.pointerId)
    const { view, natural } = live.current
    if (!prev || !view || !natural) return
    const all = [...pointers.current.entries()]
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY })
    if (all.length === 2) {
      const other = all.find(([id]) => id !== e.pointerId)?.[1]
      if (!other) return
      const before = Math.hypot(prev.x - other.x, prev.y - other.y)
      const after = Math.hypot(e.clientX - other.x, e.clientY - other.y)
      if (before === 0) return
      const mid = local((e.clientX + other.x) / 2, (e.clientY + other.y) / 2, e.currentTarget)
      zoomTo(view.scale * (after / before), mid)
      return
    }
    panBy(e.clientX - prev.x, e.clientY - prev.y)
  }

  const onPointerUp = (e: React.PointerEvent) => {
    // The last move position, so the distance does not depend on the up event carrying coordinates.
    const lastX = pointers.current.get(e.pointerId)?.x
    const wasDown = pointers.current.delete(e.pointerId)
    const from = swipeFrom.current
    swipeFrom.current = null
    if (wasDown && from !== null && lastX !== undefined && atFit) {
      const dx = lastX - from
      if (dx > SWIPE_PX && index > 0) return onStep?.(index - 1)
      if (dx < -SWIPE_PX && index < last) return onStep?.(index + 1)
    }
    if (!wasDown || e.pointerType !== "touch" || pointers.current.size > 0) return
    // Touch browsers do not reliably send dblclick, so two quick taps in one place are the toggle.
    const now = e.timeStamp
    const prevTap = lastTap.current
    if (
      now - prevTap.t < DOUBLE_TAP_MS &&
      Math.hypot(e.clientX - prevTap.x, e.clientY - prevTap.y) < DOUBLE_TAP_PX
    ) {
      lastTap.current = { t: 0, x: 0, y: 0 }
      toggle(e.clientX, e.clientY, e.currentTarget)
    } else {
      lastTap.current = { t: now, x: e.clientX, y: e.clientY }
    }
  }

  const stageProps = {
    onDoubleClick: (e: React.MouseEvent) => {
      // A touch double tap is handled on pointer up; Chrome also sends dblclick after it.
      if (!sawTouch.current) toggle(e.clientX, e.clientY, e.currentTarget)
    },
    onPointerDown,
    onPointerMove,
    onPointerUp,
    onPointerCancel: (e: React.PointerEvent) => pointers.current.delete(e.pointerId),
  }

  return { view, natural, setNatural, atFit, reset, zoomBy, toggleMiddle, stageProps }
}
