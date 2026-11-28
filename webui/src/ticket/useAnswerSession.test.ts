// @vitest-environment node
import { describe, expect, test } from "vitest"
import canned from "../canned-detail.json"
import type { TicketDetail } from "../generated/server"
import {
  answerSessionReducer,
  answerSessionView,
  initialAnswerSession,
  type AnswerSessionEvent,
} from "./useAnswerSession"

const ELSEWHERE = "This question was answered elsewhere"
const CHANGED = "This question changed. Back to ticket to see the new one."
const ON_TICKET_PAGE = "This question is answered on the ticket page."

const open = canned as TicketDetail
const answered: TicketDetail = {
  ...open,
  latest: { ...open.latest!, outcome: "answered" },
  actions: [],
}
const replaced: TicketDetail = { ...open, latest: { ...open.latest!, seq: open.latest!.seq + 1 } }
const gxAsked: TicketDetail = { ...open, actions: [] }

const network = (detail: TicketDetail): AnswerSessionEvent => ({
  type: "detail",
  detail,
  source: "network",
})
const cache = (detail: TicketDetail): AnswerSessionEvent => ({
  type: "detail",
  detail,
  source: "cache",
})
const refused: AnswerSessionEvent = { type: "refused" }

// The page after these events, drawn with the last detail among them.
function pageAfter(...events: AnswerSessionEvent[]) {
  const state = events.reduce(answerSessionReducer, initialAnswerSession)
  const details = events.flatMap((e) => (e.type === "detail" ? [e.detail] : []))
  return answerSessionView(state, details.at(-1) ?? null)
}

const form = (detail: TicketDetail) => ({ mode: "form", banner: null, detail })
const stale = (banner: string, detail: TicketDetail | null) => ({ mode: "stale", banner, detail })

describe("answer session", () => {
  test("has no page before a detail arrives", () => {
    expect(pageAfter()).toBeNull()
  })

  test("draws an open question as a form, from the cache or the network", () => {
    expect(pageAfter(cache(open))).toEqual(form(open))
    expect(pageAfter(network(open))).toEqual(form(open))
  })

  test("returns the same state for a detail that changes nothing", () => {
    const state = answerSessionReducer(initialAnswerSession, network(open))
    expect(answerSessionReducer(state, network(open))).toBe(state)
  })

  test("keeps the old question when it is answered while open", () => {
    expect(pageAfter(network(open), network(answered))).toEqual(stale(ELSEWHERE, open))
  })

  test("keeps the old question when a new one replaces it", () => {
    expect(pageAfter(network(open), network(replaced))).toEqual(stale(CHANGED, open))
  })

  test("takes the first network detail, not the cached one, as the loaded question", () => {
    expect(pageAfter(cache(open), network(replaced))).toEqual(form(replaced))
  })

  test("draws the first network question when it is replaced after a cached older one", () => {
    const third = { ...open, latest: { ...open.latest!, seq: open.latest!.seq + 2 } }
    expect(pageAfter(cache(open), network(replaced), network(third))).toEqual(
      stale(CHANGED, replaced),
    )
  })

  test("a stale refusal with the same round still open reads as changed", () => {
    expect(pageAfter(network(open), refused)).toEqual(stale(CHANGED, open))
  })

  test("a stale refusal on an answered round reads as answered elsewhere", () => {
    expect(pageAfter(network(open), refused, network(answered))).toEqual(stale(ELSEWHERE, open))
  })

  test("has no question to draw when the page opens on an answered one", () => {
    expect(pageAfter(network(answered))).toEqual(stale(ELSEWHERE, null))
  })

  test("sends an open question with no answer action to the ticket page", () => {
    expect(pageAfter(network(gxAsked))).toEqual(stale(ON_TICKET_PAGE, null))
  })

  test("reads a missing round as answered elsewhere", () => {
    expect(pageAfter(network({ ...open, latest: undefined, actions: [] }))).toEqual(
      stale(ELSEWHERE, null),
    )
  })

  test("draws no question when only a cached one was offered", () => {
    expect(pageAfter(cache(open), cache(answered))).toEqual(stale(ELSEWHERE, null))
  })
})
