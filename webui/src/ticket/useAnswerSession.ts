import { useReducer } from "react"
import { ActionAnswer, type TicketDetail } from "../generated/server"
import { hasOpenQuestion } from "./answer"
import type { DetailState } from "./detail"

const ELSEWHERE = "This question was answered elsewhere"
const CHANGED = "This question changed. Back to ticket to see the new one."
const ON_TICKET_PAGE = "This question is answered on the ticket page."

export interface AnswerSessionState {
  /**
   * The round the page loaded, null until a network detail arrives. The cached copy may hold an
   * older question, and a page opened on a replaced question is a fresh form.
   */
  loaded: { seq: number | undefined } | null
  /** The last detail that could be answered for that round, kept to draw once the page is stale. */
  form: TicketDetail | null
  refused: boolean
}

export type AnswerSessionEvent =
  | { type: "detail"; detail: TicketDetail | null; source: DetailState["source"] }
  | { type: "refused" }

/** What the answer page draws. A stale `detail` is the frozen question, or null if there is none. */
export type AnswerSession =
  | { mode: "form"; banner: null; detail: TicketDetail }
  | { mode: "stale"; banner: string; detail: TicketDetail | null }

export const initialAnswerSession: AnswerSessionState = {
  loaded: null,
  form: null,
  refused: false,
}

const offers = (detail: TicketDetail) => detail.actions.includes(ActionAnswer)

/** Returns the same state when the event changes nothing; the hook relies on that to settle. */
export function answerSessionReducer(
  state: AnswerSessionState,
  event: AnswerSessionEvent,
): AnswerSessionState {
  if (event.type === "refused") return state.refused ? state : { ...state, refused: true }
  const { detail, source } = event
  if (!detail) return state
  const loaded = state.loaded ?? (source === "network" ? { seq: detail.latest?.seq } : null)
  const current = !loaded || detail.latest?.seq === loaded.seq
  const form = offers(detail) && current ? detail : state.form
  if (loaded === state.loaded && form === state.form) return state
  return { ...state, loaded, form }
}

// Why the form can no longer send, or null while it can. A latest round that is closed or missing
// has no wording in the spec, so it reads as answered elsewhere.
function staleBanner(
  { loaded, form, refused }: AnswerSessionState,
  detail: TicketDetail,
): string | null {
  if (form && loaded && detail.latest?.seq !== loaded.seq) return CHANGED
  // A refusal whose refetch still shows the same open round has no better reason than changed.
  if (offers(detail)) return refused ? CHANGED : null
  if (form) return ELSEWHERE
  return hasOpenQuestion(detail) ? ON_TICKET_PAGE : ELSEWHERE
}

export function answerSessionView(
  state: AnswerSessionState,
  detail: TicketDetail | null,
): AnswerSession | null {
  if (!detail) return null
  const banner = staleBanner(state, detail)
  if (banner === null) return { mode: "form", banner, detail }
  const { loaded, form } = state
  const frozen = loaded && form?.latest && form.latest.seq === loaded.seq ? form : null
  return { mode: "stale", banner, detail: frozen }
}

/** One answer page's session. Mount it afresh per ticket address. */
export function useAnswerSession(detail: TicketDetail | null, source: DetailState["source"]) {
  const [state, dispatch] = useReducer(answerSessionReducer, initialAnswerSession)
  const seen: AnswerSessionEvent = { type: "detail", detail, source }
  const next = answerSessionReducer(state, seen)
  // A render-phase update: React reruns the component before it commits.
  if (next !== state) dispatch(seen)
  return {
    page: answerSessionView(next, detail),
    refuse: () => dispatch({ type: "refused" }),
  }
}
