import { useState } from "react"
import type { SessionModelsResponse } from "../generated/server"
import { useOnChange } from "../hooks"

/** How long to wait before asking again while the server still reads the list in the background. */
const REFRESH_MS = 1500

/** Reads the model list of a key (a session id or a harness). */
export type FetchModelsFor = (key: string) => Promise<SessionModelsResponse | null>

/**
 * The model list of one key; polls while the server still reads it. A failed read keeps the answer
 * shown. Reads on mount, so a button can name its model before its picker opens, and again each
 * time `active` turns on.
 */
export function useModels(key: string, fetchModels: FetchModelsFor, active = true) {
  const [got, setGot] = useState<{ key: string; res: SessionModelsResponse }>()
  const [refreshNo, setRefreshNo] = useState(0)
  // A bump of refreshNo is the re-read trigger. Turning `active` off must not stop a poll.
  useOnChange(active, () => {
    if (active) setRefreshNo((n) => n + 1)
    return undefined
  })
  useOnChange(
    [key, fetchModels, refreshNo],
    () => {
      let live = true
      let timer: ReturnType<typeof setTimeout> | undefined
      void fetchModels(key).then((res) => {
        if (!live) return
        if (res) setGot({ key, res })
        if (res?.refreshing) timer = setTimeout(() => setRefreshNo((n) => n + 1), REFRESH_MS)
      })
      return () => {
        live = false
        clearTimeout(timer)
      }
    },
    { immediate: true },
  )
  return got?.key === key ? got.res : null
}
