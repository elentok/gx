// The place is per device, so it lives in localStorage and not on the server. Storage can throw.
import { DEFAULT_PLACE, type Place } from "./placement"

const KEY = "gx.scratchpad.place"

export function readPlace(): Place {
  try {
    const { right, bottom, width, height } = JSON.parse(localStorage.getItem(KEY) ?? "")
    if ([right, bottom, width, height].every(Number.isFinite))
      return { right, bottom, width, height }
  } catch {
    // Blocked, empty or broken storage is the same as nothing stored.
  }
  return DEFAULT_PLACE
}

export function writePlace(place: Place) {
  try {
    localStorage.setItem(KEY, JSON.stringify(place))
  } catch {
    // The window keeps its place until it closes.
  }
}
