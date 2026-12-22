import { useEffect, useRef, type RefObject } from "react"
import { useLocation } from "react-router"
import { PROMPT_BOX_SELECTOR } from "../ui/expandable-text/look"

/** Navigation state that asks the chat page it lands on to focus its prompt. A click carries none. */
export const FOCUS_PROMPT_STATE = { focusPrompt: true }

/**
 * Calls `serve` once for each location opened with a focus request, as soon as `ready`. A new location key is a
 * new request.
 */
export function useFocusRequest(ready: boolean, serve: () => void) {
  const { key, state } = useLocation()
  const wanted = (state as { focusPrompt?: boolean } | null)?.focusPrompt === true
  const served = useRef<string>(undefined)
  useEffect(() => {
    if (!wanted || !ready || served.current === key) return
    served.current = key
    serve()
  })
}

export const focusPrompt = (container: RefObject<HTMLElement | null>) =>
  container.current?.querySelector<HTMLElement>(PROMPT_BOX_SELECTOR)?.focus()

const composers = new Map<string, RefObject<HTMLElement | null>>()

/** The session host registers its composer, so a model switch settled elsewhere can focus it. */
export function useSwitchFocus(sessionId: string, container: RefObject<HTMLElement | null>) {
  useEffect(() => {
    composers.set(sessionId, container)
    return () => {
      if (composers.get(sessionId) === container) composers.delete(sessionId)
    }
  }, [sessionId, container])
}

/** The switch trigger: the prompt box of the session's composer once its switch settles, if one is on the page. */
export const switchFocusTarget = (sessionId: string) => (): HTMLElement | null =>
  composers.get(sessionId)?.current?.querySelector<HTMLElement>(PROMPT_BOX_SELECTOR) ?? null

/** Focuses the textarea inside `container` when this location was opened with a focus request. */
export function usePromptFocus(container: RefObject<HTMLElement | null>) {
  useFocusRequest(true, () => focusPrompt(container))
}
