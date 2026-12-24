import { useCallback, useState } from "react"
import { roundKeyOf, roundOf } from "../design/chat"
import { tailCard } from "../page/design/DeliveryCard"
import { canRetryRateLimit, visibleFailure } from "../page/design/FailureBanner"
import {
  FailureKindRateLimit,
  type SessionChatResponse,
  type SessionInfo,
} from "../generated/server"
import type { ChatView } from "../page/stepped/ViewSwitch"

function needsPerson(session: SessionInfo, done?: boolean) {
  const failure = visibleFailure(session.failure, done)
  return (
    (!!failure && failure.kind !== FailureKindRateLimit) ||
    canRetryRateLimit(failure, session) ||
    tailCard(session) !== null
  )
}

/** Which of Status, Questions, Slices and Chat the page shows, and how the reader changes it. */
export function useChatView(
  session: SessionInfo | undefined,
  chatty: boolean,
  chat: SessionChatResponse | null | undefined,
  done: boolean | undefined,
  hasStatus: boolean,
  hasSlices = false,
) {
  const [pick, setPick] = useState<{ key: string; view: ChatView; overNeed: boolean }>()
  // Derived, not stored, so it cannot go stale: a round opens in Questions, and the reader's pick holds for
  // that session and round only. The message list and the impl link both read it.
  const viewKey = `${session?.id}|${roundKeyOf(chat)}`
  const round = chatty ? roundOf(chat) : []
  const hasRound = round.length > 0
  // Status hides the chat's notices and cards, so a session that needs the person is not shown there
  // unless the reader picks it during that need. The pick loses that right when the need ends.
  const need = !!session && chatty && needsPerson(session, done)
  if (!need && pick?.overNeed && pick.key.startsWith(`${session?.id}|`)) {
    setPick({ ...pick, overNeed: false })
  }
  const stored = pick?.key === viewKey ? pick : undefined
  const picked = need && stored?.view === "status" && !stored.overNeed ? undefined : stored?.view
  const gone =
    (picked === "status" && !hasStatus) ||
    (picked === "questions" && !hasRound) ||
    (picked === "slices" && !hasSlices)
  const view: ChatView =
    picked && !gone ? picked : hasRound ? "questions" : hasStatus && !need ? "status" : "chat"
  const onView = useCallback(
    (next: ChatView) => setPick({ key: viewKey, view: next, overNeed: need }),
    [viewKey, need],
  )
  // Leaving the questions (a send) goes to Status where the page has one.
  const onQuestions = useCallback(
    (on: boolean) => onView(on ? "questions" : hasStatus ? "status" : "chat"),
    [onView, hasStatus],
  )
  return { viewKey, round, view, onView, onQuestions }
}
