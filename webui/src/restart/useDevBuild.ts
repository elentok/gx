import { useCallback, useContext, useEffect, useRef, useState } from "react"
import { ConnectionContext, RESYNC_EVENT } from "../connection"
import { useDev } from "../dev"
import { EventDevBuildChanged, EventDevChanged, type DevBuildStatus } from "../generated/server"
import { useLatest } from "../hooks"
import type { FetchDevBuild, PostDevBuildStart } from "./api"

const REREAD_ON: string[] = [EventDevBuildChanged, EventDevChanged, RESYNC_EVENT]

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e))

/** The Dev build as the Restart server dialog sees it. */
export function useDevBuild(fetchBuild: FetchDevBuild, startBuild: PostDevBuildStart) {
  const conn = useContext(ConnectionContext)
  const dev = useDev()
  const [read, setRead] = useState<{ status?: DevBuildStatus; error?: string }>({})
  const [message, setMessage] = useState<string>()
  const [starting, setStarting] = useState(false)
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
      (status) => apply(() => ({ status })),
      (e) => apply((prev) => ({ status: prev.status, error: errorText(e) })),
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

  const start = async () => {
    setStarting(true)
    setMessage(undefined)
    try {
      const res = await startBuild()
      if (res.refused) {
        setMessage(res.message || "The build was refused.")
        refetch()
      }
    } catch (e) {
      setMessage(`Could not start the build: ${errorText(e)}`)
      refetch()
    } finally {
      setStarting(false)
    }
  }

  const { status, error } = read
  const running = status?.state === "running"
  return {
    visible: status ? !!status.checkout || running : dev.has_checkout,
    checkout: status ? status.checkout : dev.checkout,
    readError: error,
    message,
    disabled: !status || !!error || running || starting,
    start,
  }
}

export type DevBuild = ReturnType<typeof useDevBuild>
