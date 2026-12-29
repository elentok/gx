import { useEffect, useState } from "react"
import { useVisualViewport } from "../ui/modal/useVisualViewportHeight"

const readLayout = () => ({
  height: window.innerHeight,
  // Without the scrollbar, which `right` does not count either. jsdom reports 0.
  width: document.documentElement.clientWidth || window.innerWidth,
})

/**
 * The visible part of the window, less `sidebar` pixels on its left. The visual viewport is what an
 * on-screen keyboard shrinks: iOS Safari leaves the layout viewport under it.
 */
export function usePageArea(sidebar: number) {
  const vv = useVisualViewport()
  const [layout, setLayout] = useState(readLayout)
  useEffect(() => {
    const on = () => setLayout(readLayout())
    window.addEventListener("resize", on)
    return () => window.removeEventListener("resize", on)
  }, [])
  return {
    top: vv?.top ?? 0,
    height: vv?.height ?? layout.height,
    width: layout.width - sidebar,
  }
}
