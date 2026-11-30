import { useEffect, useLayoutEffect, useRef, useState } from "react"
import type { RestartCheckReport, RestartResult } from "../generated/server"
import { useLatest } from "../hooks"
import type { FetchRestartCheck } from "./api"
import type { DevBuild } from "./useDevBuild"

export type RestartCheckView =
  | { state: "loading" }
  /** A later check is out (not the first one). `stale` is the earlier report. */
  | { state: "rechecking"; stale?: RestartCheckReport }
  | { state: "error"; error: string }
  /** `notice` says why a restart on these values was refused. */
  | { state: "report"; report: RestartCheckReport; notice?: string }

/**
 * The restart check as the Restart server dialog sees it: one run on mount, one after each good
 * Dev build that ended too late for the latest run, and one on `recheck`. No build starts a run
 * while `restarting`.
 */
export function useRestartCheck(
  check: FetchRestartCheck,
  ended: DevBuild["ended"],
  restarting: boolean,
) {
  const [report, setReport] = useState<RestartCheckReport>()
  const [error, setError] = useState<string>()
  const [notice, setNotice] = useState<string>()
  const [rechecking, setRechecking] = useState(false)

  const checker = useLatest(check)
  // The newest check; anything that answers an older one is dropped. `startedAt` is monotonic.
  const latest = useRef({ n: 0, startedAt: -Infinity, out: false })
  const runCheck = () => {
    const n = latest.current.n + 1
    latest.current = { n, startedAt: performance.now(), out: true }
    const apply = (next: () => void) => {
      if (n !== latest.current.n) return
      latest.current.out = false
      next()
      setRechecking(false)
    }
    checker.current().then(
      (r) =>
        apply(() => {
          setReport(r)
          setError(undefined)
        }),
      (e) =>
        apply(() => {
          // An older report would leave Restart on with stale values.
          setReport(undefined)
          setError(String(e?.message ?? e))
        }),
    )
  }

  useEffect(runCheck, [])

  const runAgain = () => {
    setRechecking(true)
    setNotice(undefined)
    runCheck()
  }

  const recheck = () => {
    if (!latest.current.out) runAgain()
  }

  // A good build that ended after the latest check started makes that check stale. A layout effect,
  // so Restart is never painted as enabled on the old values.
  const rechecked = useRef(new Set<string | undefined>())
  useLayoutEffect(() => {
    if (restarting || ended?.state !== "done" || ended.ended_ago_ms === undefined) return
    // Two durations, so the server's clock is never compared with the browser's.
    if (ended.ended_ago_ms >= ended.readAt - latest.current.startedAt) return
    if (rechecked.current.has(ended.build_id)) return
    rechecked.current.add(ended.build_id)
    runAgain()
  })

  /**
   * Call before a restart is sent, then pass the refusal to the returned function. It drops a
   * refusal that a newer check has overtaken.
   */
  const applyRefusal = () => {
    setNotice(undefined)
    const sentAt = latest.current.n
    return (res: RestartResult) => {
      if (sentAt !== latest.current.n) return
      if (res.report) setReport(res.report)
      setNotice(res.message)
    }
  }

  const view: RestartCheckView = rechecking
    ? { state: "rechecking", stale: report }
    : error
      ? { state: "error", error }
      : report
        ? { state: "report", report, notice }
        : { state: "loading" }

  return { view, recheck, applyRefusal }
}
