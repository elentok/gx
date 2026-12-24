export interface Size {
  w: number
  h: number
}

/** The image's top left corner in stage pixels, and how many CSS pixels one image pixel takes. */
export interface View {
  scale: number
  x: number
  y: number
}

/** The scale that counts as Fit. */
export type Fit = (img: Size, stage: Size) => number

/** The top of the zoom range, in physical screen pixels per image pixel. */
export const MAX_ZOOM = 4

/** An image taller than twice its width is a long screenshot: it fits the width, not the height. */
const isTall = (img: Size) => img.h > 2 * img.w

export function fitScale(img: Size, stage: Size): number {
  if (isTall(img)) return stage.w / img.w
  return Math.min(stage.w / img.w, stage.h / img.h)
}

/** One image pixel per physical screen pixel. */
export const actualScale = (dpr: number) => 1 / dpr

export const maxScale = (img: Size, stage: Size, dpr: number, fitOf: Fit = fitScale) =>
  Math.max(fitOf(img, stage), MAX_ZOOM / dpr)

export const clampScale = (
  scale: number,
  img: Size,
  stage: Size,
  dpr: number,
  fitOf: Fit = fitScale,
) => Math.min(Math.max(scale, fitOf(img, stage)), maxScale(img, stage, dpr, fitOf))

function clampAxis(pos: number, content: number, stage: number): number {
  if (content <= stage) return (stage - content) / 2
  return Math.min(0, Math.max(stage - content, pos))
}

/** Keeps the image inside the stage: centred on an axis where it is smaller, edge to edge where larger. */
export function clampPan(view: View, img: Size, stage: Size): View {
  return {
    scale: view.scale,
    x: clampAxis(view.x, img.w * view.scale, stage.w),
    y: clampAxis(view.y, img.h * view.scale, stage.h),
  }
}

/** The opening view: the whole image, or for a tall one its width from the top. */
export function fitView(img: Size, stage: Size, fitOf: Fit = fitScale): View {
  return clampPan({ scale: fitOf(img, stage), x: 0, y: 0 }, img, stage)
}

/** The Fit of a compared pair: the whole of it, never enlarged. */
export const compareFit: Fit = (img, stage) => Math.min(1, stage.w / img.w, stage.h / img.h)

/** The same zoom (relative to Fit) and the same picture point in the middle, in a stage of another size. */
export function recentre(view: View, img: Size, from: Size, to: Size, fitOf: Fit): View {
  const scale = (view.scale / fitOf(img, from)) * fitOf(img, to)
  const k = scale / view.scale
  const x = to.w / 2 - (from.w / 2 - view.x) * k
  const y = to.h / 2 - (from.h / 2 - view.y) * k
  return clampPan({ scale, x, y }, img, to)
}

/** Changes the scale (kept within range) so the image point under (px, py) stays under it. */
export function zoomAt(
  view: View,
  scale: number,
  px: number,
  py: number,
  img: Size,
  stage: Size,
  dpr: number,
  fitOf: Fit = fitScale,
): View {
  const next = clampScale(scale, img, stage, dpr, fitOf)
  const k = next / view.scale
  return clampPan({ scale: next, x: px - (px - view.x) * k, y: py - (py - view.y) * k }, img, stage)
}

export const isFit = (view: View, img: Size, stage: Size, fitOf: Fit = fitScale) =>
  Math.abs(view.scale - fitOf(img, stage)) < 1e-6

/** Fit goes to 100% around the tapped point; anything else goes back to Fit. */
export function toggleView(
  view: View,
  px: number,
  py: number,
  img: Size,
  stage: Size,
  dpr: number,
  fitOf: Fit = fitScale,
): View {
  if (!isFit(view, img, stage, fitOf)) return fitView(img, stage, fitOf)
  return zoomAt(view, actualScale(dpr), px, py, img, stage, dpr, fitOf)
}
