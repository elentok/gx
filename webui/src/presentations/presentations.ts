import { apiFetch } from "../apiFetch"
import type { Presentation, PresentationList } from "../generated/presentationlist"

/** `query` is the search as a URL query; "" selects everything. */
export type FetchPresentations = (limit: number, query: string) => Promise<PresentationList>

export const fetchPresentations: FetchPresentations = async (limit, query) => {
  const res = await apiFetch(`/v1/presentations?limit=${limit}${query && `&${query}`}`)
  if (!res.ok) throw new Error(`presentations: HTTP ${res.status}`)
  return res.json()
}

export type FetchPresentation = (address: string) => Promise<Presentation | "not found">

export const fetchPresentation: FetchPresentation = async (address) => {
  const res = await apiFetch(`/v1/presentations/show?address=${encodeURIComponent(address)}`)
  if (res.status === 404) return "not found"
  if (!res.ok) throw new Error(`presentation: HTTP ${res.status}`)
  return res.json()
}

export const imageUrl = (address: string, name: string) =>
  `/v1/presentations/images/${encodeURIComponent(address)}/${encodeURIComponent(name)}`
