import { createContext, type RefObject } from "react"
import type { ResizeInPlace } from "../useFollowScroll"

// The box the chat scrolls in. An IntersectionObserver applies no rootMargin inside a nested scroll box unless
// that box is its root.
export const ScrollBoxContext = createContext<RefObject<HTMLElement | null> | null>(null)

/** That box's way to change a size without moving the reader. Null outside a chat. */
export const ResizeInPlaceContext = createContext<ResizeInPlace | null>(null)
