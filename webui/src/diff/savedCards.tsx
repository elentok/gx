import { Box } from "@chakra-ui/react"
import type { DiffComment } from "../generated/diffwire"
import { holdsLines, type MatchPage, narrowingParts, WHOLE_RANGE } from "./commentMatch"
import { UNCOMMITTED } from "./diffUrl"
import type { PartAnnotation, PatchPart } from "./DiffFileCard"

/** `A-B` for a span, or the one line. */
const linesOf = (c: DiffComment) =>
  c.startLine === c.endLine ? `${c.startLine}` : `${c.startLine}-${c.endLine}`

/**
 * A saved Comment under its last line. The text is a text node with its line breaks kept
 * (`pre-wrap`), never markup.
 */
export function CommentCard({ comment }: { comment: DiffComment }) {
  return (
    <Box
      data-testid="comment-card"
      p="3"
      bg="surface.raised"
      borderY="1px solid"
      borderColor="kind.design.fg"
      borderLeftWidth="3px"
    >
      <Box data-testid="comment-card-heading" fontSize="sm" color="text.muted">
        {`${comment.side === "old" ? "Old" : "New"} side, lines ${linesOf(comment)}`}
      </Box>
      <Box data-testid="comment-card-text" whiteSpace="pre-wrap" color="text">
        {comment.text}
      </Box>
    </Box>
  )
}

/** The key a loaded part has in a Comment's narrowing (see `narrowingParts`). */
const partKey = (p: PatchPart) => p.sha ?? (p.uncommitted ? UNCOMMITTED : WHOLE_RANGE)

/**
 * The saved-Comment annotations of one file: a Comment draws in the first part of its narrowing that
 * holds its lines, and nowhere when the page's narrowing is not its own.
 */
export function savedAnnotations(
  comments: readonly DiffComment[],
  page: MatchPage,
  file: string,
  parts: readonly PatchPart[],
): PartAnnotation[] {
  const out: PartAnnotation[] = []
  for (const c of comments) {
    if (c.path !== file) continue
    const keys = narrowingParts(c, page)
    if (!keys) continue
    const part = parts.findIndex(
      (p) => keys.includes(partKey(p)) && holdsLines(p.text, c.side, c.startLine, c.endLine),
    )
    if (part < 0) continue
    out.push({
      part,
      side: c.side === "old" ? "deletions" : "additions",
      line: c.endLine,
      from: c.startLine,
      render: () => <CommentCard comment={c} />,
    })
  }
  return out
}
