import { apiFetch } from "../apiFetch"
import type { AnswerRequest, Finished, MarkRequest, Review, Saved } from "../generated/mockreview"
import { WriteError } from "../useWrite"

export type FetchMockReview = (address: string) => Promise<Review>
export type SaveMockAnswer = (req: AnswerRequest) => Promise<Saved>
export type SaveMockMark = (req: MarkRequest) => Promise<Saved>
export type FinishMockReview = (address: string) => Promise<Finished>

export const finishMockReview: FinishMockReview = async (address) => {
  const res = await apiFetch("/v1/mock-review/finish", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ address }),
  })
  if (!res.ok)
    throw new WriteError((await res.text().catch(() => "")).trim() || `HTTP ${res.status}`)
  return res.json()
}

async function save(what: "answer" | "mark", req: AnswerRequest | MarkRequest): Promise<Saved> {
  const res = await apiFetch(`/v1/mock-review/${what}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(req),
  })
  if (!res.ok) throw new Error(`mock ${what}: HTTP ${res.status}`)
  return res.json()
}

export const saveMockAnswer: SaveMockAnswer = (req) => save("answer", req)
export const saveMockMark: SaveMockMark = (req) => save("mark", req)

export const fetchMockReview: FetchMockReview = async (address) => {
  const res = await apiFetch(`/v1/mock-review?address=${encodeURIComponent(address)}`)
  if (!res.ok) throw new Error(`mock review: HTTP ${res.status}`)
  return res.json()
}
