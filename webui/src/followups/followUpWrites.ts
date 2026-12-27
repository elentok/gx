import { apiFetch } from "../apiFetch"
import type { BacklogChoices, KeptTickets, QueueRequest, QueueResult } from "../generated/server"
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
/** Sets or removes the Person's urgent mark, as `urgent` says. */
export const postUrgentFollowUp: PostFollowUp = post("/v1/follow-ups/urgent")
/** Reopens a closed follow-up;the result's `reopened` is its new address. */
export const postReopenFollowUp: PostFollowUp = post("/v1/follow-ups/reopen")

/** Closes an open follow-up; `close_reason` is the reason and `kept` the duplicate's kept ticket. */
export const postCloseFollowUp: PostFollowUp = post("/v1/follow-ups/close")

/** Closes a promoted follow-up out of its open Ready epic; same fields as the plain close. */
export const postReadyCloseFollowUp: PostFollowUp = post("/v1/follow-ups/ready-close")
/** Moves a promoted follow-up out of its open Ready epic to a Backlog (`backlog`, `note`). */
export const postReadyMoveFollowUp: PostFollowUp = post("/v1/follow-ups/ready-move")

export type FetchBacklogs = (address: string) => Promise<BacklogChoices>

/** The Backlogs the follow-up at `address` can move to; the default one when the project has none. */
export const fetchBacklogChoices: FetchBacklogs = async (address) => {
  const res = await apiFetch(`/v1/follow-ups/backlogs?address=${encodeURIComponent(address)}`)
  if (!res.ok)
    throw new WriteError((await res.text().catch(() => "")).trim() || `HTTP ${res.status}`)
  return res.json()
}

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
  urgent?: PostFollowUp
  reopen?: PostFollowUp
}
