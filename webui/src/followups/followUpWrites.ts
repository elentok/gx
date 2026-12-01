import { apiFetch } from "../apiFetch"
import type { KeptTickets, QueueRequest, QueueResult } from "../generated/server"
import { WriteError } from "../useWrite"

export type PostFollowUp = (req: QueueRequest) => Promise<QueueResult>

// Same-origin, so the browser sends the Origin header the server's CSRF guard checks.
const post =
  (path: string): PostFollowUp =>
  async (req) => {
    const res = await apiFetch(path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(req),
    })
    if (!res.ok)
      throw new WriteError((await res.text().catch(() => "")).trim() || `HTTP ${res.status}`)
    const result = await res.json().catch(() => null)
    if (result) return result
    throw new WriteError(`HTTP ${res.status}`)
  }

/** Answers the question of an asking follow-up: `choice` is the option's text. */
export const postAnswerFollowUp: PostFollowUp = post("/v1/follow-ups/answer")
/** Starts a new judge for a failed follow-up, as the judge ticket's Retry does. */
export const postRetryFollowUp: PostFollowUp = post("/v1/follow-ups/retry")
/** Reopens a closed follow-up; the result's `reopened` is its new address. */
export const postReopenFollowUp: PostFollowUp = post("/v1/follow-ups/reopen")

/** Closes an open follow-up; `close_reason` is the reason and `kept` the duplicate's kept ticket. */
export const postCloseFollowUp: PostFollowUp = post("/v1/follow-ups/close")

export type FetchKept = (address: string) => Promise<KeptTickets>

/** The tickets a Duplicate close of the follow-up at `address` can keep. */
export const fetchKeptTickets: FetchKept = async (address) => {
  const res = await apiFetch(`/v1/follow-ups/kept?address=${encodeURIComponent(address)}`)
  if (!res.ok)
    throw new WriteError((await res.text().catch(() => "")).trim() || `HTTP ${res.status}`)
  return res.json()
}

export interface FollowUpWrites {
  answer?: PostFollowUp
  retry?: PostFollowUp
  reopen?: PostFollowUp
}
