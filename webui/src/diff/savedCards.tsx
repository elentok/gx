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
export function CommentCard({ comment, nth }: { comment: DiffComment; nth?: number }) {
  return (
    <Box
      data-testid="comment-card"
      data-mock-part={nth === undefined ? undefined : `saved-comment-${nth}`}
      mt="[6px]"
      mr="3"
      mb="2"
      ml="[98px]"
      px="3"
      py="2.5"
      fontFamily="text"
      fontSize="13.5px"
      lineHeight="1.45"
      bg="surface.raised"
      border="1px solid"
      borderColor="border"
      borderLeftWidth="3px"
      borderLeftColor="kind.design.fg"
      borderRadius="box"
    >
      <Box
        data-testid="comment-card-heading"
        fontFamily="mono"
        fontSize="12px"
        mb="1"
        color="kind.design.fg"
      >
        {`${comment.side === "old" ? "Old" : "New"} side, lines ${linesOf(comment)}`}
      </Box>
      <Box data-testid="comment-card-text" whiteSpace="pre-wrap" color="text.muted">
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
    const nth = out.length + 1
    out.push({
      part,
      side: c.side === "old" ? "deletions" : "additions",
      line: c.endLine,
      from: c.startLine,
      render: () => <CommentCard comment={c} nth={nth} />,
    })
  }
  return out
}
