import type { CommandMenuLine } from "../ui/command-menu/CommandMenu"

const OFFSET = 6
const PREFER_BELOW = 220
const LIST_MAX = 280

/** Top and bottom edges, in px from the card's top edge. */
export interface Span {
  top: number
  bottom: number
}

/** The typed line and the text area around it, in viewport px. */
export interface LineBox {
  line: Span
  area: Span
}

/**
 * Where the completion menu goes next to a typed line inside a card. No minimum height: a floor would
 * push the menu over the line or out of the card.
 */
export function linePlacement(
  card: { height: number },
  line: Span,
  area: Span,
): CommandMenuLine | "hidden" {
  if (line.bottom <= area.top || line.top >= area.bottom) return "hidden"
  const below = card.height - line.bottom
  const above = line.top
  const side = below < PREFER_BELOW && above > below ? "above" : "below"
  const room = (side === "above" ? above : below) - OFFSET
  if (room <= 0) return "hidden"
  const offset = (side === "above" ? card.height - line.top : line.bottom) + OFFSET
  return { side, offset, maxH: room, listMaxH: Math.min(LIST_MAX, room) }
}
