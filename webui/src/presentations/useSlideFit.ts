import { type RefObject, useLayoutEffect, useReducer } from "react"
import {
  PresentationLayoutOpening,
  PresentationPartTypeDiagram,
  PresentationPartTypeImage,
  type PresentationSlide,
} from "../generated/presentationlist"
import { fitContent, fitTitle } from "./fit"
import { loadSlideFonts } from "./fonts"

/** A third of the canvas height. */
const tallestTitle = 240
/** The canvas height, less the opening slide's smallest top and bottom margins. */
const tallestOpening = 720 - 2 * 56

/**
 * Sets the sizes of the slide in `root`: --t for its titles and --k for its content. It measures
 * with layout sizes only, which ignore the scale of the canvas.
 *
 * Returns what a part calls when it has changed the slide's layout after the first draw.
 */
export function useSlideFit(
  root: RefObject<HTMLElement | null>,
  slide: PresentationSlide,
  /** The element whose children are the columns. An opening slide has none. */
  columnGrid?: RefObject<HTMLElement | null>,
) {
  const [drawn, redraw] = useReducer((n: number) => n + 1, 0)

  // biome-ignore lint/correctness/useExhaustiveDependencies: a new slide or a drawn part is measured again
  useLayoutEffect(() => {
    let live = true
    const measure = () => {
      if (!live || !root.current) return
      const columns = [...(columnGrid?.current?.children ?? [])] as HTMLElement[]
      fitSlide(root.current, columns, slide)
    }
    measure()
    loadSlideFonts().then(measure)
    return () => {
      live = false
    }
  }, [root, slide, drawn])

  return redraw
}

function fitSlide(root: HTMLElement, columns: HTMLElement[], slide: PresentationSlide) {
  const apply = (name: "--t" | "--k", size: number) => root.style.setProperty(name, `${size}`)
  const title = root.querySelector<HTMLElement>("h1, h2")
  const fits =
    slide.layout === PresentationLayoutOpening
      ? () => openingFits(root)
      : () => (title?.offsetHeight ?? 0) <= tallestTitle
  apply(
    "--t",
    fitTitle((size) => {
      apply("--t", size)
      return fits()
    }),
  )
  if (columns.length === 0) return
  apply(
    "--k",
    fitContent({
      hasPicture: (slide.columns ?? []).flat().some(
        // A hand-edited part may be no object.
        (part) =>
          part?.type === PresentationPartTypeImage || part?.type === PresentationPartTypeDiagram,
      ),
      overflows: (size) => {
        apply("--k", size)
        // Both sizes are rounded, so a column that fits can read one pixel over.
        return columns.some(
          (c) => lowestBox(c) > c.clientHeight + 1 || c.scrollWidth > c.clientWidth + 1,
        )
      },
      fills: (size) => {
        apply("--k", size)
        return columns.map((c) => {
          const last = c.lastElementChild as HTMLElement | null
          return last ? (last.offsetTop + last.offsetHeight) / c.clientHeight : 0
        })
      },
    }),
  )
}

/**
 * Where the lowest box in a column ends. Not scrollHeight, which also counts glyphs that reach past
 * their line box. A part's children count too: a part with a smallest height of its own can be
 * shorter than what it holds.
 */
function lowestBox(column: HTMLElement) {
  const boxes = [...column.children].flatMap((part) => [part, ...part.children])
  return Math.max(
    0,
    // A drawn diagram's svg has no offsetTop.
    ...boxes.filter((b) => b instanceof HTMLElement).map((b) => b.offsetTop + b.offsetHeight),
  )
}

function openingFits(root: HTMLElement) {
  const first = root.firstElementChild as HTMLElement | null
  const last = root.lastElementChild as HTMLElement | null
  if (!first || !last) return true
  const height = last.offsetTop + last.offsetHeight - first.offsetTop
  return height <= tallestOpening && root.scrollWidth <= root.clientWidth
}
