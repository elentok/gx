import { useEffect } from "react"

/** The page header row's visible bottom edge, in viewport pixels. */
export const PAGE_HEADER_BOTTOM_VAR = "--page-header-bottom"

/** Dispatched on window when something above the row may have moved it without resizing it. */
export const PAGE_HEADER_MOVED_EVENT = "gx:page-header-moved"

/** Publishes the row's bottom edge on the document root, so fixed overlays can start below it. */
export function usePublishHeaderBottom(el: HTMLElement | null) {
  useEffect(() => {
    if (!el) return
    const root = document.documentElement.style
    const publish = () =>
      root.setProperty(
        PAGE_HEADER_BOTTOM_VAR,
        `${Math.max(0, el.getBoundingClientRect().bottom)}px`,
      )
    publish()
    // Capture, so scrolling an inner box counts too.
    window.addEventListener("scroll", publish, true)
    window.addEventListener("resize", publish)
    window.addEventListener(PAGE_HEADER_MOVED_EVENT, publish)
    const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(publish)
    observer?.observe(el)
    return () => {
      window.removeEventListener("scroll", publish, true)
      window.removeEventListener("resize", publish)
      window.removeEventListener(PAGE_HEADER_MOVED_EVENT, publish)
      observer?.disconnect()
      root.removeProperty(PAGE_HEADER_BOTTOM_VAR)
    }
  }, [el])
}
