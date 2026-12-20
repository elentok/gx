import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react"
import {
  clampPan,
  fitView,
  isFit,
  type Size,
  toggleView,
  type View,
  zoomAt,
} from "./viewerGeometry"

const DOUBLE_TAP_MS = 300
const DOUBLE_TAP_PX = 30
const WHEEL_ZOOM_STEP = 0.01
const SWIPE_PX = 60

export const dpr = () => window.devicePixelRatio || 1

/** The zoom and pan of the picture in the stage: wheel, pinch, drag, double tap and swipe, plus the Fit/100% toggle. `onStep` is called with the neighbour a swipe at Fit moves to. */
export function useZoomPan(
  stageRef: React.RefObject<HTMLDivElement | null>,
  { index, last, onStep }: { index: number; last: number; onStep: (to: number) => void },
) {
  // null is Fit, so a resize keeps the whole image on screen.
  const [zoomed, setZoomed] = useState<View | null>(null)
  const [natural, setNatural] = useState<Size | null>(null)
  const [stage, setStage] = useState<Size>({ w: 0, h: 0 })
  const ready = natural && stage.w > 0 && stage.h > 0
  const view = ready ? (zoomed ?? fitView(natural, stage)) : null
  const live = useRef({ view, natural, stage })
  live.current = { view, natural, stage }
  const pointers = useRef(new Map<number, { x: number; y: number }>())
  const lastTap = useRef({ t: 0, x: 0, y: 0 })
  const sawTouch = useRef(false)
  const swipeFrom = useRef<number | null>(null)

  /** Back to Fit, and wait for the next picture's size. */
  const reset = () => {
    setZoomed(null)
    setNatural(null)
  }

  useLayoutEffect(() => {
    const measure = () => {
      const r = stageRef.current?.getBoundingClientRect()
      if (r) setStage({ w: r.width, h: r.height })
    }
    measure()
    window.addEventListener("resize", measure)
    return () => window.removeEventListener("resize", measure)
  }, [stageRef])

  const local = useCallback(
    (clientX: number, clientY: number) => {
      const r = stageRef.current?.getBoundingClientRect()
      return { x: clientX - (r?.left ?? 0), y: clientY - (r?.top ?? 0) }
    },
    [stageRef],
  )

  const toggle = (clientX: number, clientY: number) => {
    const { view, natural, stage } = live.current
    if (!view || !natural) return
    const p = local(clientX, clientY)
    setZoomed(toggleView(view, p.x, p.y, natural, stage, dpr()))
  }

  // Zoom keys and the Fit/100% button act around the middle of the stage.
  const zoomBy = (to: (view: View, natural: Size, dpr: number) => number | "fit") => {
    const { view, natural, stage } = live.current
    if (!view || !natural) return
    const ratio = dpr()
    const next = to(view, natural, ratio)
    if (next === "fit") return setZoomed(null)
    setZoomed(zoomAt(view, next, stage.w / 2, stage.h / 2, natural, stage, ratio))
  }
  const toggleMiddle = () => toggle(live.current.stage.w / 2, live.current.stage.h / 2)
  const atFit = !view || !natural || isFit(view, natural, stage)

  // Native and not passive, so a wheel over the stage never scrolls the page behind.
  useEffect(() => {
    const el = stageRef.current
    if (!el) return
    const onWheel = (e: WheelEvent) => {
      e.preventDefault()
      const { view, natural, stage } = live.current
      if (!view || !natural) return
      if (e.ctrlKey) {
        const p = local(e.clientX, e.clientY)
        const next = view.scale * Math.exp(-e.deltaY * WHEEL_ZOOM_STEP)
        setZoomed(zoomAt(view, next, p.x, p.y, natural, stage, dpr()))
        return
      }
      setZoomed(
        clampPan({ scale: view.scale, x: view.x - e.deltaX, y: view.y - e.deltaY }, natural, stage),
      )
    }
    el.addEventListener("wheel", onWheel, { passive: false })
    return () => el.removeEventListener("wheel", onWheel)
  }, [local, stageRef])

  const onPointerDown = (e: React.PointerEvent) => {
    sawTouch.current = e.pointerType === "touch"
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY })
    // A second finger makes it a pinch, never a swipe.
    swipeFrom.current = pointers.current.size === 1 ? e.clientX : null
    e.currentTarget.setPointerCapture?.(e.pointerId)
  }

  const onPointerMove = (e: React.PointerEvent) => {
    const prev = pointers.current.get(e.pointerId)
    const { view, natural, stage } = live.current
    if (!prev || !view || !natural) return
    const all = [...pointers.current.entries()]
    pointers.current.set(e.pointerId, { x: e.clientX, y: e.clientY })
    if (all.length === 2) {
      const other = all.find(([id]) => id !== e.pointerId)?.[1]
      if (!other) return
      const before = Math.hypot(prev.x - other.x, prev.y - other.y)
      const after = Math.hypot(e.clientX - other.x, e.clientY - other.y)
      if (before === 0) return
      const mid = local((e.clientX + other.x) / 2, (e.clientY + other.y) / 2)
      setZoomed(zoomAt(view, view.scale * (after / before), mid.x, mid.y, natural, stage, dpr()))
      return
    }
    setZoomed(
      clampPan(
        { scale: view.scale, x: view.x + e.clientX - prev.x, y: view.y + e.clientY - prev.y },
        natural,
        stage,
      ),
    )
  }

  const onPointerUp = (e: React.PointerEvent) => {
    // The last move position, so the distance does not depend on the up event carrying coordinates.
    const lastX = pointers.current.get(e.pointerId)?.x
    const wasDown = pointers.current.delete(e.pointerId)
    const from = swipeFrom.current
    swipeFrom.current = null
    if (wasDown && from !== null && lastX !== undefined && atFit) {
      const dx = lastX - from
      if (dx > SWIPE_PX && index > 0) return onStep(index - 1)
      if (dx < -SWIPE_PX && index < last) return onStep(index + 1)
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
      toggle(e.clientX, e.clientY)
    } else {
      lastTap.current = { t: now, x: e.clientX, y: e.clientY }
    }
  }

  const stageProps = {
    onDoubleClick: (e: React.MouseEvent) => {
      // A touch double tap is handled on pointer up; Chrome also sends dblclick after it.
      if (!sawTouch.current) toggle(e.clientX, e.clientY)
    },
    onPointerDown,
    onPointerMove,
    onPointerUp,
    onPointerCancel: (e: React.PointerEvent) => pointers.current.delete(e.pointerId),
  }

  return { view, natural, setNatural, atFit, reset, zoomBy, toggleMiddle, stageProps }
}
