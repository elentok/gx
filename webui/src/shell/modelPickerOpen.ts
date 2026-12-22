import { useSyncExternalStore } from "react"
import { apiFetch } from "../apiFetch"
import {
  ReasonSessionCodexV1,
  type SessionInfo,
  type SessionModelsResponse,
  type SessionResult,
  type SessionSwitchRequest,
} from "../generated/server"
import { refusalText } from "../useWrite"

export type FetchModels = (sessionId: string) => Promise<SessionModelsResponse | null>
export type SwitchModel = (body: SessionSwitchRequest) => Promise<SessionResult>

export type ModelPick = { model: string; effort?: string }

/** What the picker and the worker model dialog need from a Codex v1 refusal. */
export type CodexRefusal = { role: string; model: string; message: string }

/** `message` overrides the result's own text, for a start that holds it in `start_error`. */
export const codexRefusal = (res: SessionResult, message = refusalText(res)): CodexRefusal => ({
  role: res.role ?? "",
  model: res.model ?? "",
  message,
})

/** A start or resume the server refused for a Codex v1 model, waiting for another pick. */
export type CodexPick = {
  refused: CodexRefusal
  /** The same action with the pick. */
  retry: (pick: ModelPick) => Promise<SessionResult>
  settle: (res: SessionResult) => void
  /** The button that started the action; focus goes back to it when the dialog closes. */
  opener: HTMLElement | null
}

export type ModelPickerRequest = {
  /** Override the real calls; tests inject fakes. */
  fetchModels?: FetchModels
  switchModel?: SwitchModel
} & (
  | {
      session: SessionInfo
      pick?: undefined
      /** Where focus goes after a switch that closes the picker; the opening button when absent. */
      focusAfter?: () => HTMLElement | null
      /** A switch made outside the picker and refused; the open picker starts with it. */
      refused?: CodexRefusal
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

/** The model list of a harness, with no session: the Settings Models cells and the chat draft use it. */
export type FetchHarnessModels = (harness: string) => Promise<SessionModelsResponse | null>
export const fetchHarnessModels: FetchHarnessModels = (harness) =>
  readModels(`harness=${encodeURIComponent(harness)}`)

export const isCodexV1 = (res: SessionResult) => res.reason === ReasonSessionCodexV1

// App-level state like renameOpen: the chord opens one picker and only its host re-renders.
let request: ModelPickerRequest | null = null
const listeners = new Set<() => void>()

function set(next: ModelPickerRequest | null) {
  // A pick that is closed or replaced answers with its refusal; after a settled retry this is a no-op.
  request?.pick?.settle({ refused: true, reason: ReasonSessionCodexV1, ...request.pick.refused })
  request = next
  listeners.forEach((l) => {
    l()
  })
}

export const openModelPicker = (open: ModelPickerRequest) => set(open)
export const closeModelPicker = () => set(null)

/**
 * The focused element, to be read before the action's button disables itself for its request: a
 * browser then moves focus to <body>.
 */
export const currentOpener = () => document.activeElement as HTMLElement | null

/** Opens the picker for a v1 refusal; answers with the retry's result, or the refusal if the person cancels. */
export const askForModel = (
  refused: CodexRefusal,
  retry: CodexPick["retry"],
  opener = currentOpener(),
) =>
  new Promise<SessionResult>((settle) =>
    openModelPicker({ pick: { refused, retry, settle, opener } }),
  )

export function useModelPickerRequest(): ModelPickerRequest | null {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => request,
  )
}
