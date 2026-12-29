/** Where the person wants the window: its distance from the page area's bottom right corner. */
export type Place = { right: number; bottom: number; width: number; height: number }

export type Size = { width: number; height: number }

export const DEFAULT_PLACE: Place = { right: 16, bottom: 16, width: 400, height: 440 }

const MIN: Size = { width: 280, height: 200 }

const clamp = (v: number, min: number, max: number) => Math.min(Math.max(v, min), max)

/** One axis: the size is cut only once the area is smaller than it; until then the window moves in. */
function fitAxis(offset: number, size: number, min: number, space: number) {
  const shown = Math.min(Math.max(size, min), space)
  return [clamp(offset, 0, space - shown), shown]
}

/** The rectangle to show. `want` itself is untouched, so it comes back when the area grows. */
export function shownPlace(want: Place, area: Size): Place {
  const [right, width] = fitAxis(want.right, want.width, MIN.width, area.width)
  const [bottom, height] = fitAxis(want.bottom, want.height, MIN.height, area.height)
  return { right, bottom, width, height }
}

// The two gestures start from the shown rectangle and write only the axis the person moved, so the
// other one keeps what they wanted before the area shrank.

/** The wanted place after the window moved by `dx`, `dy` (screen pixels, down and right positive). */
export function move(want: Place, area: Size, dx: number, dy: number): Place {
  const shown = shownPlace(want, area)
  const next = { ...want }
  if (dx) next.right = clamp(shown.right - dx, 0, area.width - shown.width)
  if (dy) next.bottom = clamp(shown.bottom - dy, 0, area.height - shown.height)
  return next
}

/** The wanted place after the bottom right corner moved by `dx`, `dy`. The top left stays put. */
export function resize(want: Place, area: Size, dx: number, dy: number): Place {
  const shown = shownPlace(want, area)
  const next = { ...want }
  const along = (offset: number, size: number, min: number, delta: number) => {
    const room = offset + size
    const grown = clamp(size + delta, Math.min(min, room), room)
    return [room - grown, grown]
  }
  if (dx) [next.right, next.width] = along(shown.right, shown.width, MIN.width, dx)
  if (dy) [next.bottom, next.height] = along(shown.bottom, shown.height, MIN.height, dy)
  return next
}
