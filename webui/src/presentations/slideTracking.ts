import { useLayoutEffect, useRef, useState } from "react"
import type { Presentation, PresentationSlide } from "../generated/presentationlist"

/**
 * The index to show: `asked`, except when the slides change, where the slide on screen is followed by
 * its `id`. A slide that is gone leaves `asked`, already cut to the last one. `moved` writes the URL.
 */
export function useFollowedIndex(
  slides: PresentationSlide[],
  asked: number,
  moved: (to: number) => void,
): number {
  const seen = useRef({ slides, index: asked })
  let index = asked
  const changed = seen.current.slides !== slides
  if (changed) {
    // A slide written by hand may have no id.
    const id = seen.current.slides[seen.current.index]?.id
    const found = id ? slides.findIndex((s) => s.id === id) : -1
    if (found >= 0) index = found
  }
  useLayoutEffect(() => {
    seen.current = { slides, index }
    if (changed) moved(index)
  })
  return index
}

const NO_SLIDES: PresentationSlide[] = []

/**
 * The title and slides of the last version that can be shown. A broken one has no slides to compare
 * with or to follow, and only its file name for a title.
 */
export function useGoodSlides(presentation: Presentation, live: boolean) {
  const [kept, setKept] = useState<{
    title: string
    slides: PresentationSlide[]
    live: boolean
  }>()
  const { title, slides } = presentation
  const broken = !!presentation.reason
  if (!broken && (kept?.slides !== slides || kept.title !== title || kept.live !== live))
    setKept({ title, slides, live })
  if (!broken) return { broken, title, slides, live }
  return {
    broken,
    title: kept?.title ?? title,
    slides: kept?.slides ?? NO_SLIDES,
    live: kept?.live ?? false,
  }
}

/**
 * The index of the first slide, in deck order, that changed and was not on screen since, or -1. Only
 * two server answers are compared: a cached one says nothing about what changed during this view.
 */
export function useUnseenChange(
  slides: PresentationSlide[],
  live: boolean,
  onScreen: string | undefined,
): number {
  const [kept, setKept] = useState({ slides, live, unseen: new Set<string>() })
  let { unseen } = kept
  const updated = kept.slides !== slides || kept.live !== live
  if (updated && kept.live) {
    const before = new Map(kept.slides.map((s) => [s.id, JSON.stringify(s)]))
    const differs = slides.filter((s) => s.id && before.get(s.id) !== JSON.stringify(s))
    unseen = new Set([...unseen, ...differs.map((s) => s.id!)])
  }
  if (onScreen && unseen.has(onScreen)) {
    unseen = new Set(unseen)
    unseen.delete(onScreen)
  }
  if (updated || unseen !== kept.unseen) setKept({ slides, live, unseen })
  return slides.findIndex((s) => s.id && unseen.has(s.id))
}
