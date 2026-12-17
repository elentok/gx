import { useCallback, useEffect, useMemo, useState } from "react"
import type { FetchEpicDetail } from "../epic/detail"
import type { DiffCommit } from "../generated/server"
import { useLatest } from "../hooks"
import { useKeyedFetch } from "../useKeyedFetch"
import type { FetchDiffCommits, FetchDiffFiles, FetchDiffWorktree } from "./api"
import { groupCommits } from "./commitGroups"
import { type DiffUrl, UNCOMMITTED, worktreeValue } from "./diffUrl"

/** Ticket titles by address: the epic's rows, or its archived detail when the epic is archived. */
function useTicketTitles(
  epic: string | undefined,
  fetchEpic: FetchEpicDetail,
  fetchArchived: FetchEpicDetail,
) {
  // The answer is stored with the epic it was fetched for and read back only while that is the current
  // epic, so no render shows another epic's names.
  const [answer, setAnswer] = useState<{
    epic: string
    titles: ReadonlyMap<string, string>
    design: string
  }>()
  useEffect(() => {
    if (!epic) return
    let current = true
    fetchEpic(epic)
      .then((r) => (r.kind === "ok" ? r : fetchArchived(epic)))
      .then((r) => {
        if (current && r.kind === "ok") {
          setAnswer({
            epic,
            titles: new Map(r.detail.rows.map((x) => [x.address, x.title])),
            design: r.detail.slice_of || epic,
          })
        }
      })
      .catch(() => {})
    return () => {
      current = false
    }
  }, [epic, fetchEpic, fetchArchived])
  return answer && answer.epic === epic ? answer : NO_TITLES
}

// One identity, because the commit groups are memoized on `titles`.
const NO_TITLES: { titles: ReadonlyMap<string, string>; design: string | undefined } = {
  titles: new Map(),
  design: undefined,
}

/**
 * Worktree mode only: while `fetched` is pending for a new key, return the last settled answer of the
 * same `scope`, so a refetch that changes the SHAs swaps the diff instead of blanking it.
 */
function useHeld<T>(fetched: T | undefined, scope: string | null): T | undefined {
  const [held, setHeld] = useState<{ scope: string; value: T }>()
  useEffect(() => {
    if (fetched !== undefined && scope !== null) setHeld({ scope, value: fetched })
  }, [fetched, scope])
  if (fetched !== undefined || scope === null) return fetched
  return held?.scope === scope ? held.value : undefined
}

/**
 * The commits a `ticket` key narrows to, or undefined for the whole diff: a squash of the ticket's
 * epic holds work that no narrowing can pick out, unless all of this ticket's work came after it.
 */
export function ticketShas(commits: DiffCommit[], ticket: string): string[] | undefined {
  const own = commits.filter((c) => c.ticket === ticket).map((c) => c.sha)
  const epic = ticket.slice(0, ticket.lastIndexOf("/") + 1)
  const squashed = commits.flatMap((c) => c.squashed_tickets ?? [])
  if (!squashed.some((a) => a.startsWith(epic))) return own
  return squashed.includes(ticket) || !own.length ? undefined : own
}

/** What the page shows for the diff's source: a ref range, or a worktree against its base. */
export type DiffSource = {
  chip:
    | { kind: "range"; base: string; tip: string }
    | { kind: "worktree"; target: string; since?: string }
  firstLabel: string
  secondLabel: string
  emptyText: string
  /** Refs can be edited in the page. */
  canEdit: boolean
  /** The source's own call failed. */
  failed: boolean
  /** The source's own call has not answered yet. */
  pending: boolean
  /** The Fix prompt's `Target:` line: a worktree's branch, else its label. */
  target: string
  /** Untracked files the snapshot skipped. */
  leftOut: number
  uncommitted: boolean
}

/** The data side of the Diff page: the range's files and commits, and the files narrowed to chosen commits. */
export function useDiffData(
  url: DiffUrl,
  fetchers: {
    fetchFiles: FetchDiffFiles
    fetchCommits: FetchDiffCommits
    fetchWorktree: FetchDiffWorktree
    fetchEpic: FetchEpicDetail
    fetchArchivedEpic: FetchEpicDetail
  },
) {
  const { fetchFiles, fetchCommits, fetchWorktree, fetchEpic, fetchArchivedEpic } = fetchers
  const { project, worktree } = url
  const { titles, design } = useTicketTitles(url.epic, fetchEpic, fetchArchivedEpic)

  // Only the focus event and an explicit refetch ask again; the old answer stays on screen meanwhile.
  const [tick, setTick] = useState(0)
  const refetch = useCallback(() => setTick((n) => n + 1), [])
  const refetchRef = useLatest(refetch)

  // Worktree mode: the route's answer holds the SHAs, so it comes first. Each ask snapshots the
  // worktree and gives new SHAs, which are new keys for everything below.
  const target = worktree ? worktreeValue(worktree) : ""
  const worktreeFetch = useKeyedFetch(
    project && target ? `worktree\n${project}\n${target}` : null,
    () => fetchWorktree(project, target),
    tick,
  )
  const answer = worktreeFetch && "value" in worktreeFetch ? worktreeFetch.value : undefined
  const noWorktree = !!answer?.reason
  const first = worktree ? (noWorktree ? "" : (answer?.base_sha ?? "")) : url.first
  const second = worktree ? (noWorktree ? "" : (answer?.snapshot_sha ?? "")) : url.second
  // The commit list reads base to HEAD; the snapshot is not a commit of the branch.
  const commitsTip = worktree ? (answer?.head_sha ?? "") : second
  const canFetch = !!project && !!first && !!second
  const key = `${project}\n${first}\n${second}`
  // A worktree refetch is the worktree call above; the SHAs it returns are the new keys.
  const refresh = worktree ? 0 : tick
  const canRefetch = canFetch || !!worktree
  useEffect(() => {
    if (!canRefetch) return
    const onFocus = () => refetchRef.current()
    window.addEventListener("focus", onFocus)
    return () => window.removeEventListener("focus", onFocus)
  }, [canRefetch])

  const heldScope = worktree && project ? `${project}\n${target}` : null
  const commitsFetch = useHeld(
    useKeyedFetch(
      canFetch ? `${key}\n${commitsTip}` : null,
      () => fetchCommits(project, first, commitsTip),
      refresh,
    ),
    heldScope,
  )
  // Only commits the commit call returned can be narrowed to. Until it answers, the URL's SHAs
  // are held back so the file call is not made with a set that may be dropped.
  const returned = commitsFetch && "value" in commitsFetch ? commitsFetch.value : undefined
  const commitsPending = !!(url.commits || url.ticket) && !commitsFetch
  // A `ticket` key expands to the SHAs `ticketShas` picks from the returned commits.
  // `url.commits` is a fresh array on every parse, so it is rebuilt from its content to keep one identity.
  const commitsKey = url.commits?.join(",")
  const urlCommits = useMemo(
    () => (commitsKey === undefined ? undefined : commitsKey === "" ? [] : commitsKey.split(",")),
    [commitsKey],
  )
  const wanted = useMemo(
    () => urlCommits ?? (url.ticket ? ticketShas(returned?.commits ?? [], url.ticket) : undefined),
    [returned, urlCommits, url.ticket],
  )
  const narrowing = useMemo(
    () =>
      returned
        ? wanted?.filter((s) => s === UNCOMMITTED || returned.commits.some((c) => c.sha === s))
        : wanted,
    [returned, wanted],
  )
  const uncommittedPicked = !!worktree && narrowing?.length === 1 && narrowing[0] === UNCOMMITTED
  const emptyNarrowing = !!wanted && !commitsPending && narrowing?.length === 0
  const groups = useMemo(
    () => (returned ? groupCommits(returned.commits, design, titles) : []),
    [returned, design, titles],
  )

  const narrowedKey =
    canFetch && narrowing?.length && !commitsPending ? `${key}\n${narrowing.join(",")}` : null
  const narrowedFetch = useHeld(
    useKeyedFetch(
      narrowedKey,
      () =>
        uncommittedPicked
          ? fetchFiles(project, answer?.head_sha ?? "", second)
          : fetchFiles(project, first, second, narrowing),
      refresh,
    ),
    heldScope && `${heldScope}\n${narrowing?.join(",") ?? ""}`,
  )
  const narrowedResult =
    narrowedFetch && "value" in narrowedFetch && narrowedFetch.value.kind === "files"
      ? narrowedFetch.value.files
      : undefined
  const narrowedFiles = narrowedResult?.files ?? []

  const files = useHeld(
    useKeyedFetch(canFetch ? key : null, () => fetchFiles(project, first, second), refresh),
    heldScope,
  )

  const targetName = answer?.target_label || (worktree?.id ?? "")
  const source: DiffSource = worktree
    ? {
        chip: { kind: "worktree", target: targetName, since: answer?.base_label },
        firstLabel: answer?.base_label ?? "",
        secondLabel: "the worktree",
        emptyText: `No changes since ${answer?.base_label ?? ""}`,
        canEdit: false,
        // A worktree call that failed has no files to show, whatever an older answer left behind.
        failed: !!worktreeFetch && "failed" in worktreeFetch,
        pending: !!project && !worktreeFetch,
        target: answer?.branch || targetName,
        leftOut: noWorktree ? 0 : (answer?.left_out ?? 0),
        uncommitted: !!answer?.uncommitted,
      }
    : {
        chip: { kind: "range", base: url.first, tip: url.second },
        firstLabel: url.first,
        secondLabel: url.second,
        emptyText: `Nothing differs between ${url.first} and ${url.second}.`,
        canEdit: true,
        failed: false,
        pending: false,
        target: "",
        leftOut: 0,
        uncommitted: false,
      }

  return {
    source,
    canFetch,
    worktreeFetch,
    noWorktree,
    answer,
    refetch,
    files,
    returned,
    wanted,
    narrowing,
    emptyNarrowing,
    groups,
    narrowedFiles,
    uncommittedPicked,
    /** The SHAs the patch calls use while the uncommitted row is picked. */
    uncommittedRange: uncommittedPicked && narrowedResult ? narrowedResult : undefined,
  }
}
