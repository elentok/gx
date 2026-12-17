import { useEffect, useMemo, useRef, useState } from "react"
import type { DiffComment } from "../generated/diffwire"
import type { DiffCommit, DiffFile } from "../generated/server"
import type { FetchDiffCommitPatches, FetchDiffPatch } from "./api"
import {
  type CommentMatch,
  createPatchCache,
  type MatchPage,
  matchComment,
  ownTicketNarrowing,
  type PatchSource,
  ticketOf,
  WHOLE_RANGE,
} from "./commentMatch"
import { UNCOMMITTED } from "./diffUrl"
import { ticketShas } from "./useDiffData"

/** A commit part is asked through the commit-patch call; this stands in for its first SHA. */
const COMMIT_PART = "commit"

/** The page's narrowings as every Comment sees them: each ticket a Comment names, narrowed on its own. */
export function jumpPageOf(
  comments: readonly DiffComment[],
  commits: readonly DiffCommit[],
  uncommitted: boolean,
  own?: string,
): MatchPage {
  const tickets = new Map<string, readonly string[]>(ownTicketNarrowing(own))
  for (const c of comments) {
    const ticket = ticketOf(c)
    if (!ticket || tickets.has(ticket)) continue
    const shas = ticketShas([...commits], ticket)
    if (shas) tickets.set(ticket, shas)
  }
  return { commits: commits.map((c) => c.sha), tickets, uncommitted }
}

/**
 * The match of each Comment to the page's narrowings. It fetches the file patch of every commented
 * narrowing in the background, cached per narrowing and file; a refetch retries failures and drops
 * the worktree's patches.
 */
export function useCommentMatches({
  comments,
  page,
  project,
  firstSha,
  secondSha,
  headSha,
  worktree,
  files,
  fetchPatch,
  fetchCommitPatches,
}: {
  comments: readonly DiffComment[]
  page: MatchPage
  project: string
  /** The whole range's resolved SHAs. */
  firstSha: string
  secondSha: string
  /** The worktree's HEAD: the uncommitted row is HEAD to the snapshot. */
  headSha: string
  worktree: boolean
  /** The view's files: a large or generated one is not fetched, and its lines count as held. */
  files: readonly DiffFile[]
  fetchPatch: FetchDiffPatch
  fetchCommitPatches: FetchDiffCommitPatches
}): CommentMatch[] {
  const [tick, setTick] = useState(0)
  const range = useRef({ firstSha, secondSha })
  range.current = { firstSha, secondSha }
  // A ref range's patches belong to its SHAs, so a new range starts a new cache. A worktree's
  // SHAs move on every refetch, so its cache stays and drops its own entries below.
  const rangeKey = worktree ? "" : `${project}\n${firstSha}\n${secondSha}`
  // biome-ignore lint/correctness/useExhaustiveDependencies: `rangeKey` is what starts a new cache
  const cache = useMemo(
    () =>
      createPatchCache(
        (p, a, b, path) =>
          a === COMMIT_PART
            ? fetchCommitPatches(p, range.current.firstSha, range.current.secondSha, path, [
                b,
              ]).then((r) => r[0]?.patch ?? "")
            : fetchPatch(p, a, b, path),
        () => setTick((n) => n + 1),
      ),
    [fetchPatch, fetchCommitPatches, rangeKey],
  )
  // A new worktree range and a window focus both ask the cache to refetch.
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new range is the trigger
  useEffect(() => {
    cache.refetch()
  }, [cache, firstSha, secondSha])
  useEffect(() => {
    window.addEventListener("focus", cache.refetch)
    return () => window.removeEventListener("focus", cache.refetch)
  }, [cache])

  const big = useMemo(
    () => new Set(files.filter((f) => f.large || f.generated).map((f) => f.path)),
    [files],
  )
  // `tick` is how an answer that landed reaches the match.
  // biome-ignore lint/correctness/useExhaustiveDependencies: see above
  return useMemo(() => {
    const source: PatchSource = (part, path) => {
      const ends =
        part === WHOLE_RANGE
          ? [firstSha, secondSha]
          : part === UNCOMMITTED
            ? [headSha, secondSha]
            : [COMMIT_PART, part]
      return cache.ask({
        project,
        part,
        path,
        firstSha: ends[0],
        secondSha: ends[1],
        worktree,
        unloaded: big.has(path),
      })
    }
    return comments.map((c) => matchComment(c, page, source))
  }, [comments, page, cache, project, firstSha, secondSha, headSha, worktree, big, tick])
}
