import { useEffect, useLayoutEffect, useRef, useState } from "react"
import type { CommandMenuLine } from "../ui/command-menu/CommandMenu"
import { linePlacement, type LineBox, type Span } from "./linePlacement"

/** Opens the menu next to the typed line instead of beside the whole field. */
export interface LineAnchor {
  /** The positioned card the caller renders the menu into. */
  card: HTMLElement | null
  /** Nothing hides the menu. */
  read: () => LineBox | null | undefined
}

const measureLine = ({ card, read }: LineAnchor): CommandMenuLine | "hidden" => {
  const spans = card && read()
  if (!card || !spans) return "hidden"
  // The menu is positioned against the card's padding box.
  const origin = card.getBoundingClientRect().top + card.clientTop
  const local = ({ top, bottom }: Span) => ({ top: top - origin, bottom: bottom - origin })
  return linePlacement({ height: card.clientHeight }, local(spans.line), local(spans.area))
}

const samePlace = (a: CommandMenuLine | "hidden", b: CommandMenuLine | "hidden") =>
  a === "hidden" || b === "hidden"
    ? a === b
    : a.side === b.side && a.offset === b.offset && a.maxH === b.maxH

/**
 * Follows the anchor's line while the menu is open. `place` is undefined without an anchor, or while
 * the line leaves no place for the menu; only the second is `hidden`.
 */
export function useLinePlacement(anchor: LineAnchor | undefined, open: boolean) {
  const [measured, setMeasured] = useState<CommandMenuLine | "hidden">("hidden")
  const measure = () => {
    if (!open || !anchor) return
    const next = measureLine(anchor)
    setMeasured((prev) => (samePlace(prev, next) ? prev : next))
  }
  // A field or the observer may hold a callback from an earlier render, so both go through this ref.
  const latestMeasure = useRef(measure)
  // No dependency list: any render may have moved the line.
  useLayoutEffect(() => {
    latestMeasure.current = measure
    measure()
  })
  const card = anchor?.card
  useEffect(() => {
    if (!card || typeof ResizeObserver === "undefined") return
    const observer = new ResizeObserver(() => latestMeasure.current())
    observer.observe(card)
    return () => observer.disconnect()
  }, [card])
  return {
    place: anchor && measured !== "hidden" ? measured : undefined,
    hidden: anchor !== undefined && measured === "hidden",
    /** Call when the anchored field scrolls: scroll events do not bubble. */
    onScroll: () => latestMeasure.current(),
  }
}
