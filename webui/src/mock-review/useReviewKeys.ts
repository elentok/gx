import { useEffect, useRef, useState } from "react"
import { useLatest } from "../hooks"
import { hasLayer } from "../ui/modal/layers"

/**
 * Moves focus to the `data-focus` element named `to` under `root`, once it is on screen. `shown`
 * changes when a part that was asked for can appear later.
 */
export function useFocusOn(shown: unknown) {
  const root = useRef<HTMLDivElement>(null)
  // A new object each time, so asking for the same part twice moves focus twice.
  const [want, setWant] = useState<{ to: string } | null>(null)
  // biome-ignore lint/correctness/useExhaustiveDependencies: `shown` reruns the search when the part appears.
  useEffect(() => {
    if (!want) return
    const parts = root.current?.querySelectorAll<HTMLElement>("[data-focus]") ?? []
    Array.from(parts)
      .find((p) => p.dataset.focus === want.to)
      ?.focus()
  }, [want, shown])
  return { root, focusOn: (to: string) => setWant({ to }) }
}

/** Escape on the review page: the note box is only left, everything else is `onEscape`'s. */
export function useReviewEscape(onEscape: () => void) {
  const latest = useLatest(onEscape)
  useEffect(() => {
    // Read in the capture phase: a layer's own handler can remove it before the bubble phase.
    let layered = false
    const capture = () => {
      layered = hasLayer()
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || layered) return
      const target = e.target instanceof HTMLElement ? e.target : null
      // Before defaultPrevented: the editor claims Escape in the note box for itself.
      if (target?.closest('[data-mock-part="note"]')) return target.blur()
      if (!e.defaultPrevented) latest.current()
    }
    window.addEventListener("keydown", capture, true)
    window.addEventListener("keydown", onKey)
    return () => {
      window.removeEventListener("keydown", capture, true)
      window.removeEventListener("keydown", onKey)
    }
  }, [])
}
