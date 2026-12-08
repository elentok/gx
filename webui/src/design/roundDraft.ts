import { useCallback, useEffect, useState } from "react"
import { readRoundDraft, writeRoundDraft } from "../drafts"
import { useLatest } from "../hooks"
import type { Answers } from "../ui/question-sheet/round"

type RoundDraftData = { answers: Answers; index: number; scroll: number }

const EMPTY: RoundDraftData = { answers: {}, index: 0, scroll: 0 }

// What belongs to one round and is dropped with it. The scroll and the sent flag are mutable boxes, not
// state: every scroll event saving through state would repaint the page.
function openRound(sessionId: string, roundKey: string | undefined) {
  const draft: RoundDraftData = {
    ...EMPTY,
    ...(roundKey !== undefined && readRoundDraft<RoundDraftData>(sessionId, roundKey)),
  }
  const round = { sessionId, roundKey, scroll: { current: draft.scroll }, sent: { current: false } }
  return { round, draft }
}

/** What useRoundDraft returns: the draft and its setters. */
export type RoundDraft = ReturnType<typeof useRoundDraft>

// A half-answered round survives a reload: its answers, the open question and the page scroll.
// drafts.ts keeps one entry per session, tagged with the round, so a new round never picks up an old draft.
// With no round key there is no round, and nothing is read or written.
export function useRoundDraft(sessionId: string, roundKey: string | undefined) {
  const [state, setState] = useState(() => openRound(sessionId, roundKey))
  // During render, so the new round's children never see the old round's draft.
  if (state.round.sessionId !== sessionId || state.round.roundKey !== roundKey)
    setState(openRound(sessionId, roundKey))
  const { round, draft } = state
  const latest = useLatest(draft)

  const save = useCallback(
    (d: RoundDraftData) => {
      if (round.roundKey !== undefined && !round.sent.current)
        writeRoundDraft(round.sessionId, round.roundKey, { ...d, scroll: round.scroll.current })
    },
    [round],
  )
  useEffect(() => save(draft), [save, draft])
  // Restores once per round; later drafts must not yank the page back.
  useEffect(() => {
    if (round.roundKey === undefined) return
    if (round.scroll.current > 0) window.scrollTo(0, round.scroll.current)
    const listener = () => {
      round.scroll.current = window.scrollY
      save(latest.current)
    }
    window.addEventListener("scroll", listener, { passive: true })
    return () => window.removeEventListener("scroll", listener)
  }, [round, save])

  const update = useCallback(
    (change: (d: RoundDraftData) => RoundDraftData) =>
      setState((s) => ({ ...s, draft: change(s.draft) })),
    [],
  )
  return {
    draft,
    setAnswers: useCallback(
      (change: (all: Answers) => Answers) => update((d) => ({ ...d, answers: change(d.answers) })),
      [update],
    ),
    setIndex: useCallback((index: number) => update((d) => ({ ...d, index })), [update]),
    /** The round went out: drop the draft and stop saving until the round changes. */
    clear: useCallback(() => {
      if (round.roundKey === undefined) return
      round.sent.current = true
      // The session has one entry, which a newer round may own by the time a late send lands.
      if (readRoundDraft(round.sessionId, round.roundKey) !== null)
        writeRoundDraft(round.sessionId, round.roundKey, null)
    }, [round]),
  }
}
