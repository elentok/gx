import { type RefObject, useEffect } from "react"
import { useLatest } from "../hooks"

/** Reports the element's height now and on every resize, and 0 once it is gone. */
export function useElementHeight(
  ref: RefObject<HTMLElement | null>,
  onHeight?: (height: number) => void,
) {
  const report = useLatest(onHeight)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const measure = () => report.current?.(el.offsetHeight)
    measure()
    const observer = typeof ResizeObserver === "undefined" ? undefined : new ResizeObserver(measure)
    observer?.observe(el)
    return () => {
      observer?.disconnect()
      report.current?.(0)
    }
  }, [ref])
}
