import { useEffect, useMemo } from "react"
import { copyText } from "../clipboard"
import { useConnectionContext } from "../connection"
import type { DiffFile } from "../generated/server"
import { useLatest } from "../hooks"
import { treeOrder } from "./fileTree"
import { buildFixPrompt } from "./fixPrompt"
import type { CommentDraft } from "./commentDraft"
import { type MatchPage, ownTicketNarrowing } from "./commentMatch"
import { type AddDiffComment, type FetchDiffComments, narrowingFields } from "./commentsApi"
import type { DiffUrl } from "./diffUrl"
import { worktreeValue } from "./diffUrl"
import { skipsKeys } from "./useDiffCursor"
import type { DiffSource, useDiffData } from "./useDiffData"
import { useDiffComments } from "./useDiffComments"

type Data = ReturnType<typeof useDiffData>

/** The target's saved Comments, the save call, and the Copy prompt button and `y` key. */
export function useReviewComments({
  url,
  source,
  returned,
  narrowing,
  wanted,
  uncommittedPicked,
  noWorktree,
  files,
  addComment,
  fetchComments,
}: {
  url: DiffUrl
  source: DiffSource
  returned: Data["returned"]
  narrowing: Data["narrowing"]
  wanted: Data["wanted"]
  uncommittedPicked: boolean
  noWorktree: boolean
  /** The files of the loaded view, for the prompt's file order. */
  files: DiffFile[] | undefined
  addComment: AddDiffComment
  fetchComments: FetchDiffComments
}) {
  const { project, first, second, worktree } = url
  const commentTarget = worktree
    ? { target: worktreeValue(worktree) }
    : url.epic
      ? { target: `epic:${url.epic}` }
      : { target: "refs", first, second }
  const { comments, label } = useDiffComments(
    useConnectionContext(),
    project,
    commentTarget,
    fetchComments,
  )
  const matchPage = useMemo<MatchPage>(
    () => ({
      commits: returned?.commits.map((c) => c.sha) ?? [],
      tickets: new Map<string, readonly string[]>([
        ...(url.ticket && narrowing?.length ? [[url.ticket, narrowing] as const] : []),
        ...ownTicketNarrowing(worktree?.kind === "ticket" ? worktree.id : undefined),
      ]),
      uncommitted: source.uncommitted,
    }),
    [returned, url.ticket, narrowing, source.uncommitted, worktree],
  )
  const save = (d: CommentDraft) =>
    addComment({
      project,
      ...commentTarget,
      path: d.file,
      side: d.side,
      startLine: d.start,
      endLine: d.end,
      quoted: d.quoted,
      text: d.text.trim(),
      ...narrowingFields({
        ticket: url.ticket,
        narrowing: wanted && d.commit ? [d.commit] : undefined,
        uncommittedPicked,
      }),
    })
  // With no worktree there is no live value: the label saved with the target is the only name left.
  const promptTarget = worktree
    ? noWorktree && label
      ? label
      : source.target
    : url.epic
      ? url.epic
      : `${first}...${second}`
  const copyPrompt = () => {
    if (!comments.length) return
    const order = treeOrder(files ?? []).map((f) => f.path)
    void copyText(buildFixPrompt(comments, order, promptTarget), null)
  }
  const copyPromptRef = useLatest(copyPrompt)
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key !== "y" || skipsKeys(e)) return
      copyPromptRef.current()
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [])
  return { comments, matchPage, save, copyPrompt }
}
