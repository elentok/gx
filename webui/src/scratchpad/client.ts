import { apiFetchSide } from "../apiFetch"
import { ReasonDraftRevisionConflict } from "../generated/server"
import type { Scratchpad, ScratchpadResult, ScratchpadSaveRequest } from "../generated/ops"
import type { DocOutcome } from "../useRevisionAutosave"
import { WriteError } from "../useWrite"

/** The Scratchpad calls the page makes. A stale save is a value; transport failures throw. */
export interface ScratchpadClient {
  read: () => Promise<DocOutcome<Scratchpad>>
  save: (body: ScratchpadSaveRequest) => Promise<DocOutcome<Scratchpad>>
}

async function call(path: string, body?: ScratchpadSaveRequest): Promise<DocOutcome<Scratchpad>> {
  // A side fetch: a background read or save is not page latency.
  const res = await apiFetchSide(`/v1/scratchpad/${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: body && JSON.stringify(body),
  })
  if (!res.ok) throw new WriteError((await res.text()).trim() || `HTTP ${res.status}`)
  const r = (await res.json()) as ScratchpadResult
  if (r.refused) {
    if (r.reason === ReasonDraftRevisionConflict) return { kind: "conflict" }
    throw new WriteError(r.message || r.reason || "Scratchpad refused")
  }
  if (r.pad) return { kind: "ok", draft: r.pad }
  throw new WriteError("Empty Scratchpad answer")
}

export const realScratchpad: ScratchpadClient = {
  read: () => call("read"),
  save: (body) => call("save", body),
}
