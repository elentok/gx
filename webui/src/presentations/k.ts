/** A content size, in canvas pixels, that fitting can change through --k. */
export const k = (px: number) => `calc(${px}px * var(--k, 1))`

/**
 * A smallest height that shrinks with the content, so a full slide fits, and never grows, which
 * would end the growth of the other content early.
 */
export const kShrinkOnly = (px: number) => `min(${px}px, ${k(px)})`
