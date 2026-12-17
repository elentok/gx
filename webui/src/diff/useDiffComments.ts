import { useCallback, useEffect, useRef, useState } from "react"
import { RESYNC_EVENT, type Connection } from "../connection"
import { EventCommentsChanged, type DiffComment } from "../generated/diffwire"
import { fetchDiffComments, type CommentTarget, type FetchDiffComments } from "./commentsApi"

/** The Comments of one project and target. Refetches on a change event of the project, resync and reconnect. */
export function useDiffComments(
  conn: Connection,
  project: string,
  t: CommentTarget,
  fetcher: FetchDiffComments = fetchDiffComments,
): { comments: DiffComment[]; refetch: () => void } {
  const [comments, setComments] = useState<DiffComment[]>([])
  const latest = useRef(0)
  const { target, first, second } = t

  const refetch = useCallback(() => {
    const n = ++latest.current
    fetcher(project, { target, first, second }).then(
      (r) => {
        if (n !== latest.current) return
        setComments(r.targets.flatMap((x) => x.comments))
      },
      () => {},
    )
  }, [project, target, first, second, fetcher])

  useEffect(() => {
    refetch()
    const off = conn.onEvent((address, type) => {
      if (type === RESYNC_EVENT || (type === EventCommentsChanged && address === project)) refetch()
    })
    // Events sent while the stream was down never reach `onEvent`, so a reopened stream refetches.
    let streams = conn.getState().streams
    const offState = conn.subscribe(() => {
      const next = conn.getState().streams
      if (streams > 0 && next > streams) refetch()
      streams = next
    })
    return () => {
      off()
      offState()
      latest.current++
    }
  }, [conn, project, refetch])

  return { comments, refetch }
}
