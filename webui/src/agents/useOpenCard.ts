import { useLayoutEffect, useRef, useState } from "react"
import { sheetCardsOf } from "../design/chat"
import type { PostAnswer } from "../design/prompt"
import { useRoundDraft } from "../design/roundDraft"
import {
  CardSourceClaudeDialog,
  CardSourceTicketAsk,
  ReasonCodexNotReady,
  ReasonCodexStopped,
  type QuestionCard,
  type SessionAnswer,
} from "../generated/server"
import { ReasonStale, refusalText } from "../ticket/answer"

// Codex calls whose keys were partly typed. Module-level so leaving the page and coming back keeps Submit off.
const stoppedCalls = new Set<string>()

// The send state of one card. A new object per card, so a send knows whether its card is still the open one.
const openSend = (sessionId: string, cardId: string | undefined) => ({
  owner: { sessionId, cardId },
  pending: false,
  error: "",
  // Codex typed some keys and stopped: another Submit would type the rest on top of them.
  stopped: cardId !== undefined && stoppedCalls.has(cardId),
})

/**
 * The open card's draft and send, owned above the sheet so the sheet can unmount and lose nothing. Both start over
 * when the session or the card changes.
 */
export function useOpenCard({
  sessionId,
  card,
  lastMessage,
  post,
  refetch,
  hold,
  onScreen,
  onAccepted,
}: {
  sessionId: string
  card?: QuestionCard
  lastMessage?: string
  post: PostAnswer
  refetch: () => void
  /** Asks the chat to keep the sheet when it stops listing the card, or to let it go. */
  hold: (on: boolean) => void
  onScreen: () => void
  onAccepted: () => void
}) {
  const { draft, setAnswers, setIndex, clear } = useRoundDraft(sessionId, card?.id)
  const [sending, setSending] = useState(() => openSend(sessionId, card?.id))
  if (sending.owner.sessionId !== sessionId || sending.owner.cardId !== card?.id)
    setSending(openSend(sessionId, card?.id))
  const current = useRef({ sessionId, cardId: card?.id })
  useLayoutEffect(() => {
    current.current = { sessionId, cardId: card?.id }
  }, [sessionId, card?.id])

  if (!card) return undefined
  const { owner, pending, error, stopped } = sending
  // A late result must not let go of a newer card's sheet or change the view picked on it.
  const stillOpen = () =>
    current.current.sessionId === sessionId && current.current.cardId === card.id

  const send = async (
    answers: SessionAnswer[],
    extra?: { release?: boolean; chat_about?: boolean },
  ) => {
    if (pending) return
    // An older card's send must not show on the newer card.
    const show = (change: Partial<typeof sending>) =>
      setSending((s) => (s.owner === owner ? { ...s, ...change } : s))
    show({ pending: true, error: "" })
    // From now, as the chat can drop the card while the keys are still being typed.
    if (card.source === CardSourceClaudeDialog) hold(true)
    try {
      const res = await post({
        id: sessionId,
        source: card.source,
        card_id: card.id,
        answers,
        ...extra,
        last_message: lastMessage,
      })
      if (res.refused) {
        if (res.reason === ReasonCodexNotReady)
          show({ error: "Codex is not ready for the answer yet. Retry in a moment." })
        else if (res.reason === ReasonCodexStopped) {
          stoppedCalls.add(card.id)
          show({
            stopped: true,
            error: "Codex took part of the answer and stopped. Open Screen to finish it.",
          })
        } else {
          const message = res.message ?? "The answer was refused."
          const reason = res.reason ?? ""
          show({
            error: card.source === CardSourceTicketAsk ? refusalText({ reason, message }) : message,
          })
        }
        if (res.reason === ReasonStale) {
          if (stillOpen()) hold(false)
          refetch()
        }
      } else {
        if (stillOpen()) {
          hold(false)
          onAccepted()
        }
        clear()
        refetch()
        if (extra?.release) onScreen()
      }
    } catch {
      show({ error: "Could not send the answer. Try again." })
    } finally {
      show({ pending: false })
    }
  }

  return {
    card,
    questions: sheetCardsOf(card),
    draft,
    setAnswers,
    setIndex,
    pending,
    error,
    stopped,
    send,
  }
}

export type OpenCard = NonNullable<ReturnType<typeof useOpenCard>>
