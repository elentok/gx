import { Box } from "@chakra-ui/react"
import { forwardRef } from "react"
import type { DiffComment } from "../generated/diffwire"
import type { CommentMatch } from "./commentMatch"
import { DiffHintBar } from "./DiffHintBar"

export const NOT_IN_DIFF_TEXT = "Not in this diff"

const baseName = (path: string) => path.slice(path.lastIndexOf("/") + 1)
const linesOf = (c: DiffComment) =>
  c.startLine === c.endLine ? `${c.startLine}` : `${c.startLine}-${c.endLine}`
const firstLines = (text: string) => text.split("\n").slice(0, 2).join("\n")

function Item({
  comment,
  match,
  ticketLabel,
  current,
  onJump,
}: {
  comment: DiffComment
  match: CommentMatch
  ticketLabel: string | undefined
  current: boolean
  onJump: (() => void) | undefined
}) {
  const jumping = onJump !== undefined
  return (
    <Box
      as="li"
      role={jumping ? "option" : undefined}
      aria-selected={jumping ? current : undefined}
      data-testid="comment-list-item"
      data-current={current || undefined}
      data-match={match.kind}
      onClick={onJump}
      listStyleType="none"
      px="2.5"
      py="12px"
      fontSize="13px"
      cursor={jumping ? "pointer" : undefined}
      bg={current ? "tone.running.bg" : "transparent"}
      borderBottom="1px solid"
      borderColor="hairline.folded"
      borderLeft="2px solid"
      borderLeftColor={current ? "tone.running.fg" : "transparent"}
    >
      <Box fontFamily="mono" fontSize="12px" display="flex" gap="1.5" flexWrap="wrap">
        <Box
          as="span"
          color="kind.design.fg"
        >{`${comment.side === "old" ? "Old" : "New"} ${linesOf(comment)}`}</Box>
        <Box as="span" color="text.dim" truncate minW="0">
          {baseName(comment.path)}
        </Box>
        {ticketLabel && <span data-testid="comment-list-ticket">{ticketLabel}</span>}
        {match.kind === "absent" && (
          <Box as="span" data-testid="comment-list-absent" color="tone.waiting.fg">
            {NOT_IN_DIFF_TEXT}
          </Box>
        )}
      </Box>
      <Box mt="[3px]" color="text.muted" whiteSpace="pre-wrap" overflow="hidden" maxH="3em">
        {firstLines(comment.text)}
      </Box>
    </Box>
  )
}

/**
 * The Comment list (the `comment-list` part). With `onJump` unset it is read-only: its items are
 * plain list rows that nothing activates.
 */
export const CommentList = forwardRef<
  HTMLUListElement,
  {
    comments: readonly DiffComment[]
    matches: readonly CommentMatch[]
    /** Ticket label of a Comment, shown on an Epic range. */
    ticketLabel?: (c: DiffComment) => string | undefined
    current: number
    onJump?: (index: number) => void
    /** Draw the list hints under the list (the phone); the wide layout shows them in the card. */
    hints?: boolean
  }
>(function CommentList({ comments, matches, ticketLabel, current, onJump, hints = true }, ref) {
  const jumping = onJump !== undefined
  return (
    <Box
      data-mock-part="comment-list"
      border="1px solid"
      borderColor="border"
      borderRadius="box"
      bg="surface.raised"
      overflow="hidden"
      _focusWithin={{ borderColor: "tone.running.fg" }}
    >
      <Box
        px="2.5"
        py="2"
        fontSize="xs"
        textTransform="uppercase"
        letterSpacing="0.06em"
        color="text.dim"
        borderBottom="1px solid"
        borderColor="border"
      >
        {`Comments ${comments.length}`}
      </Box>
      <Box
        as="ul"
        ref={ref}
        data-testid="comment-list"
        role={jumping ? "listbox" : "list"}
        aria-label="Comments"
        tabIndex={jumping ? 0 : undefined}
        m="0"
        p="0"
        outline="none"
      >
        {comments.map((c, i) => (
          <Item
            key={c.id}
            comment={c}
            match={matches[i] ?? { kind: "pending" }}
            ticketLabel={ticketLabel?.(c)}
            current={jumping && i === current}
            onJump={onJump && (() => onJump(i))}
          />
        ))}
      </Box>
      {jumping && hints && <DiffHintBar mode="list" testId="comment-list-hints" />}
    </Box>
  )
})
