/** Sizes are multiples of the normal one. Steps are counted as integers, so no drift builds up. */
const stepsPerNormal = 50
const size = (step: number) => (stepsPerNormal + step) / stepsPerNormal

/** There is no lower limit; this only ends the search when nothing fits at any size. */
const lastStepDown = 1 - stepsPerNormal
const lastStepUp = 0.4 * stepsPerNormal
/** A column that fills this share of its height is full enough. */
const fullEnough = 0.65

/** The largest size up to the normal one that fits. */
export function fitTitle(fits: (size: number) => boolean): number {
  let step = 0
  while (step > lastStepDown && !fits(size(step))) step--
  return size(step)
}

/**
 * Both callbacks apply the size and measure the slide at it, so the caller applies the result once
 * more: the last size tried may not be the one returned.
 */
export interface ContentMeasure {
  hasPicture: boolean
  overflows: (size: number) => boolean
  /** The share of its height that each column fills. */
  fills: (size: number) => number[]
}

export function fitContent({ hasPicture, overflows, fills }: ContentMeasure): number {
  const shrunk = fitTitle((s) => !overflows(s))
  if (shrunk < 1 || hasPicture) return shrunk
  let step = 0
  while (
    step < lastStepUp &&
    fills(size(step)).every((share) => share < fullEnough) &&
    !overflows(size(step + 1))
  ) {
    step++
  }
  return size(step)
}
