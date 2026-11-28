import { apiFetch } from "../apiFetch"
import { RoundOpen } from "../generated/server"
import { isAnswered, type Answer } from "../ui/question-sheet/round"

export interface AnswerBody {
  address: string
  state: string
  /** An option id, or "yes"/"no". Empty for a free-text answer. */
  choice?: string
  text?: string
  note?: string
}

export type AnswerResult =
  | { outcome: string; queue?: { address: string }[] }
  | { refused: true; reason: string; message: string }

export const OutcomeDelivered = "delivered"
export const OutcomeQueued = "queued"
export const OutcomeAdopted = "adopted"
export const ReasonStale = "stale"

/** What the page shows after a successful send; seq says which question it answered. */
export interface Sent {
  seq: number
  outcome: string
  /** 1-based place in the queue, for a queued answer. */
  position?: number
  /** What the person sent, for the card of an adopted send: that outcome records no answer of its own. */
  answer?: string
}

export function sentOf(
  seq: number,
  address: string,
  res: { outcome: string; queue?: { address: string }[] },
  answer?: string,
): Sent {
  const place = (res.queue ?? []).findIndex((q) => q.address === address) + 1
  return {
    seq,
    outcome: res.outcome,
    ...(place > 0 ? { position: place } : {}),
    ...(answer ? { answer } : {}),
  }
}

/** Whether the send reached an agent that had already finished, so no answer was recorded. */
export const wasAdopted = (sent: Sent | null): boolean => sent?.outcome === OutcomeAdopted

/** The answer was a person's, sent from the web, not a recovery verb's. */
const HowAnswer = "answer"

export const hasOpenQuestion = (detail: { latest?: { outcome: string } | null }): boolean =>
  detail.latest?.outcome === RoundOpen

export type AnsweredView = "none" | "sent-card" | "compact"

/**
 * The one rule for which answered card the latest round shows. "sent-card" is the "Answer sent"
 * card: a person's answer, shown while it is queued or while this page knows the send (a delivered
 * answer claims the ticket again, so a reload drops it), or an adopted send, which records no answer
 * of its own. "compact" is a recovery verb's answer, which always shows.
 */
export function answeredView(
  detail: { answered: boolean; latest?: { seq: number; answer?: { how?: string } } | null },
  sent: Sent | null,
): AnsweredView {
  const { latest } = detail
  if (!latest) return "none"
  if (wasAdopted(sent)) return "sent-card"
  if (!latest.answer) return "none"
  if (latest.answer.how !== HowAnswer) return "compact"
  return detail.answered || sent?.seq === latest.seq ? "sent-card" : "none"
}

/** Free text needs its text; every other kind is a choice. */
export const isTextKind = (kind: string | undefined): boolean =>
  kind !== "yes-no" && kind !== "options"

/** A pick or text; a choice question may also be answered by a note alone. */
export const isReady = (answer: Answer, isText: boolean): boolean =>
  isAnswered(answer) || (!isText && !!answer.note?.trim())

export function answerBody(
  detail: { address: string; state?: string },
  answer: Answer,
  isText: boolean,
): AnswerBody {
  return {
    address: detail.address,
    state: detail.state ?? "",
    ...(answer.huh
      ? { huh: true }
      : isText
        ? { text: answer.text }
        : answer.choice
          ? { choice: answer.choice }
          : {}),
    ...(!isText && answer.note?.trim() ? { note: answer.note } : {}),
  }
}

export const refusalText = (res: { reason: string; message: string }): string =>
  res.reason === "agent-not-ready"
    ? `${res.message} Approve the agent's prompt first, then send again.`
    : res.message

export type PostAnswer = (body: AnswerBody) => Promise<AnswerResult>

// Same-origin, so the browser sends the Origin header the server's CSRF guard checks.
export const postAnswer: PostAnswer = async (body) => {
  const res = await apiFetch("/v1/tickets/answer", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  })
  const result = await res.json().catch(() => null)
  if (result && ("outcome" in result || result.refused)) return result
  throw new Error(`answer: HTTP ${res.status}`)
}
