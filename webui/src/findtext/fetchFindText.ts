import { apiFetch } from "../apiFetch"
import type { Result } from "../generated/findtext"

export async function fetchFindText(q: string, signal: AbortSignal): Promise<Result> {
  const res = await apiFetch(`/v1/find-text/?${new URLSearchParams({ q })}`, { signal })
  if (!res.ok) throw new Error(`find text: ${res.status}`)
  return (await res.json()) as Result
}
