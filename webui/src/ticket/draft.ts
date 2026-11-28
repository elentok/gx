import { useCallback, useMemo } from "react"
import type { TicketDetail } from "../generated/server"
import type { Answer } from "../ui/question-sheet/round"
import { createKeyedStore } from "./keyedStore"

// The unsent answer per ticket. It outlives the answer page (leaving and coming back). It remembers
// the question (round seq) it belongs to; the state token moves on activity within one question and
// must not drop the pick.
type Draft = { answer: Answer; state: string | undefined }

const drafts = createKeyedStore<Draft>()

export const clearDraft = (address: string) => drafts.delete(address)

/** For tests: forget every draft. */
export const clearDrafts = () => drafts.clear()

/** The draft for the question a detail shows. */
export const useQuestionDraft = ({ address, latest }: TicketDetail) =>
  useDraft(address, latest ? String(latest.seq) : undefined)

/**
 * The draft for one ticket's current question. A draft stored for another question loses its pick
 * and text and keeps its note, whether the question changed while mounted or before the mount.
 */
export function useDraft(
  address: string,
  state: string | undefined,
): [Answer, (a: Answer) => void] {
  const stored = drafts.useValue(address)
  const answer = useMemo<Answer>(
    () => (stored && stored.state === state ? stored.answer : { note: stored?.answer.note }),
    [stored, state],
  )
  const set = useCallback(
    (a: Answer) => drafts.set(address, { answer: a, state }),
    [address, state],
  )
  return [answer, set]
}
