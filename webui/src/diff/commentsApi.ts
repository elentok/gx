import { apiFetch } from "../apiFetch"
import type { DiffComment, DiffCommentAdd, DiffComments } from "../generated/diffwire"
import { UNCOMMITTED } from "./diffUrl"

/** Names the target the way the routes want it: `<kind>:<id>`, or `refs` with the refs as typed. */
export type CommentTarget = { target: string; first?: string; second?: string }

export type FetchDiffComments = (project: string, t: CommentTarget) => Promise<DiffComments>

export const fetchDiffComments: FetchDiffComments = async (project, t) => {
  const q = new URLSearchParams({ project, target: t.target })
  if (t.first !== undefined) q.set("first", t.first)
  if (t.second !== undefined) q.set("second", t.second)
  const res = await apiFetch(`/v1/diff/comments?${q}`)
  if (!res.ok) throw new Error(`diff comments: HTTP ${res.status}`)
  return res.json()
}

export type AddCommentResult =
  | { kind: "saved"; comment: DiffComment }
  /** The server's exact refusal text (size caps, blank), for the box to show. */
  | { kind: "refused"; reason: string }

export type AddDiffComment = (body: DiffCommentAdd) => Promise<AddCommentResult>

export const addDiffComment: AddDiffComment = async (body) => {
  const res = await apiFetch("/v1/diff/comments", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  })
  if (res.ok) return { kind: "saved", comment: await res.json() }
  if (res.status === 400 || res.status === 413) {
    return { kind: "refused", reason: (await res.text()).trim() }
  }
  throw new Error(`add diff comment: HTTP ${res.status}`)
}

/** What a narrowed view records on a new Comment. The ticket is the anchor; the SHA is a hint. */
export type NarrowingFields = { commit?: string; ticket?: string }

export const SHORT_SHA = 7

export function narrowingFields(view: {
  ticket?: string
  narrowing?: string[]
  uncommittedPicked: boolean
}): NarrowingFields {
  const out: NarrowingFields = {}
  if (view.ticket) out.ticket = view.ticket
  const sha = view.narrowing?.[0]
  if (view.uncommittedPicked) out.commit = UNCOMMITTED
  else if (sha) out.commit = sha.slice(0, SHORT_SHA)
  return out
}
