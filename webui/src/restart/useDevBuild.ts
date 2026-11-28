import { useCallback, useContext, useEffect, useRef, useState } from "react"
import { ConnectionContext, RESYNC_EVENT } from "../connection"
import { useDev } from "../dev"
import { EventDevBuildChanged, EventDevChanged, type DevBuildStatus } from "../generated/server"
import { useLatest } from "../hooks"
import type { FetchDevBuild, PostDevBuildCancel, PostDevBuildStart } from "./api"

const REREAD_ON: string[] = [EventDevBuildChanged, EventDevChanged, RESYNC_EVENT]

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e))

/** The Dev build as the Restart server dialog sees it. */
export function useDevBuild(
  fetchBuild: FetchDevBuild,
  startBuild: PostDevBuildStart,
  cancelBuild: PostDevBuildCancel,
) {
  const conn = useContext(ConnectionContext)
  const dev = useDev()
  // `readAt` is on the monotonic clock: when `status` arrived.
  const [read, setRead] = useState<{ status?: DevBuildStatus; readAt?: number; error?: string }>({})
  const [message, setMessage] = useState<string>()
  const [starting, setStarting] = useState(false)
  const [cancelling, setCancelling] = useState(false)
  const fetcher = useLatest(fetchBuild)
  const sent = useRef(0)
  const applied = useRef(0)

  const refetch = useCallback(() => {
    const n = ++sent.current
    // Newer than the last applied one, not the newest sent: output events can come faster than a read returns.
    const apply = (next: (prev: typeof read) => typeof read) => {
      if (n <= applied.current) return
      applied.current = n
      setRead(next)
    }
    fetcher.current().then(
      (status) => {
        const readAt = performance.now()
        apply(() => ({ status, readAt }))
      },
      (e) => apply((prev) => ({ ...prev, error: errorText(e) })),
    )
  }, [])

  useEffect(() => {
    refetch()
    if (!conn) return
    const off = conn.onEvent((_a, type) => {
      if (REREAD_ON.includes(type)) refetch()
    })
    // Events sent while the stream was down never reach `onEvent`.
    let streams = conn.getState().streams
    const offState = conn.subscribe(() => {
      const next = conn.getState().streams
      if (streams > 0 && next > streams) refetch()
      streams = next
    })
    return () => {
      off()
      offState()
    }
  }, [conn, refetch])

  /** Sends a start or a cancel. The new state comes from the read, never from the answer. */
  const send = async (
    verb: "start" | "cancel",
    post: PostDevBuildStart | PostDevBuildCancel,
    setBusy: (busy: boolean) => void,
  ) => {
    setBusy(true)
    setMessage(undefined)
    try {
      const res = await post()
      if (res.refused) {
        setMessage(res.message || `The ${verb} was refused.`)
        refetch()
      }
    } catch (e) {
      setMessage(`Could not ${verb} the build: ${errorText(e)}`)
      refetch()
    } finally {
      setBusy(false)
    }
  }

  const { status, readAt = 0, error } = read
  const running =
    status?.state === "running" ? { durationMs: status.duration_ms ?? 0, readAt } : undefined
  return {
    visible: status ? !!status.checkout || !!running : dev.has_checkout,
    checkout: status ? status.checkout : dev.checkout,
    readError: error,
    message,
    buildId: status?.build_id,
    output: status?.output,
    logPath: status?.log_path,
    running,
    ended:
      status && status.state !== "idle" && status.state !== "running"
        ? { ...status, readAt }
        : undefined,
    disabled: running ? cancelling : !status || !!error || starting,
    start: () => send("start", startBuild, setStarting),
    cancel: () => send("cancel", cancelBuild, setCancelling),
  }
}

export type DevBuild = ReturnType<typeof useDevBuild>
