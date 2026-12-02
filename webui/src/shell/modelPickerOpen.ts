import { useSyncExternalStore } from "react"
import { apiFetch } from "../apiFetch"
import {
  ReasonSessionCodexV1,
  type SessionInfo,
  type SessionModelsResponse,
  type SessionResult,
  type SessionSwitchRequest,
} from "../generated/server"

export type FetchModels = (sessionId: string) => Promise<SessionModelsResponse | null>
export type SwitchModel = (body: SessionSwitchRequest) => Promise<SessionResult>

export type ModelPick = { model: string; effort?: string }

/** A start or resume the server refused for a Codex v1 model, waiting for another pick. */
export type CodexPick = {
  refused: SessionResult
  /** The same action with the pick. */
  retry: (pick: ModelPick) => Promise<SessionResult>
  settle: (res: SessionResult) => void
}

export type ModelPickerRequest = {
  /** Override the real calls; tests inject fakes. */
  fetchModels?: FetchModels
  switchModel?: SwitchModel
} & (
  | {
      session: SessionInfo
      pick?: undefined
      /** A switch made outside the picker and refused; the open picker starts with it. */
      refused?: SessionResult
    }
  | { session?: undefined; pick: CodexPick; refused?: undefined }
)

const readModels = async (query: string) => {
  try {
    const res = await apiFetch(`/v1/sessions/models?${query}`)
    return res.ok ? ((await res.json()) as SessionModelsResponse) : null
  } catch {
    return null
  }
}

/** The model list of the session's harness, or null when the route fails (the picker then shows the current model only). */
export const fetchSessionModels: FetchModels = (id) =>
  readModels(`session=${encodeURIComponent(id)}`)

/** The Codex list for a pick, which may have no session yet. */
export const fetchCodexModels: FetchModels = () => readModels("harness=codex")

export const isCodexV1 = (res: SessionResult) => res.reason === ReasonSessionCodexV1

// App-level state like renameOpen: the chord opens one picker and only its host re-renders.
let request: ModelPickerRequest | null = null
const listeners = new Set<() => void>()

function set(next: ModelPickerRequest | null) {
  // A pick that is closed or replaced answers with its refusal; after a settled retry this is a no-op.
  request?.pick?.settle(request.pick.refused)
  request = next
  listeners.forEach((l) => {
    l()
  })
}

export const openModelPicker = (open: ModelPickerRequest) => set(open)
export const closeModelPicker = () => set(null)

/** Opens the picker for a v1 refusal; answers with the retry's result, or the refusal if the person cancels. */
export const askForModel = (refused: SessionResult, retry: CodexPick["retry"]) =>
  new Promise<SessionResult>((settle) => openModelPicker({ pick: { refused, retry, settle } }))

export function useModelPickerRequest(): ModelPickerRequest | null {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => request,
  )
}
