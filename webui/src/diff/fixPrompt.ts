// The Fix prompt: one text an agent can use with no other context. Pure data in, string out.
// See `### Fix prompt` in docs/specs/human-review-comment-and-copy.md.
import type { DiffComment } from "../generated/diffwire"
import { ticketOf } from "./commentMatch"
import { SHORT_SHA } from "./commentsApi"
import { UNCOMMITTED } from "./diffUrl"

export const FIX_PROMPT_OPENING =
  "Fix the review comments below. Each comment gives a file, a line range, the quoted lines and the Person's text. Change only what a comment asks for. When done, run the project's checks and list the comments you did not fix, with a reason."

/** Up to two origin lines, each at most once; a stored commit never gets a separate ticket line. */
function originLines(c: DiffComment): string[] {
  const ticket = ticketOf(c)
  if (c.commit && c.commit !== UNCOMMITTED) {
    const sha = c.commit.slice(0, SHORT_SHA)
    return [ticket ? `Written on commit ${sha} (ticket ${ticket})` : `Written on commit ${sha}`]
  }
  const lines = ticket ? [`Written on ticket ${ticket}`] : []
  if (c.commit === UNCOMMITTED) lines.push("Written on uncommitted edits")
  return lines
}

/** A backtick fence longer than any backtick run in the quoted lines (at least three). */
function fenceFor(quoted: string[]): string {
  const longest = Math.max(0, ...quoted.flatMap((l) => (l.match(/`+/g) ?? []).map((r) => r.length)))
  return "`".repeat(Math.max(3, longest + 1))
}

function block(c: DiffComment, n: number): string {
  const fence = fenceFor(c.quoted)
  return [
    `## ${n}. ${c.path}, ${c.side} side, lines ${c.startLine}-${c.endLine}`,
    ...originLines(c),
    `${fence}\n${c.quoted.join("\n")}\n${fence}`,
    c.text,
  ].join("\n")
}

/** Indices into `comments` in prompt order: file (`fileOrder`; unlisted files last), then start line. */
export function promptOrder(
  comments: readonly DiffComment[],
  fileOrder: readonly string[],
): number[] {
  const rank = (path: string) => {
    const i = fileOrder.indexOf(path)
    return i < 0 ? fileOrder.length : i
  }
  return comments
    .map((c, i) => ({ c, i }))
    .sort(
      (a, b) =>
        rank(a.c.path) - rank(b.c.path) ||
        (rank(a.c.path) === fileOrder.length ? a.c.path.localeCompare(b.c.path) : 0) ||
        a.c.startLine - b.c.startLine ||
        a.i - b.i,
    )
    .map((x) => x.i)
}

/**
 * The prompt for `comments`, ordered by file (`fileOrder`, the Diff page order; files it does not
 * list come last) and then by start line. Empty string when there is no Comment.
 */
export function buildFixPrompt(
  comments: readonly DiffComment[],
  fileOrder: readonly string[],
  target: string,
): string {
  if (comments.length === 0) return ""
  const sorted = promptOrder(comments, fileOrder).map((i) => comments[i])
  return [FIX_PROMPT_OPENING, `Target: ${target}`, ...sorted.map((c, i) => block(c, i + 1))].join(
    "\n\n",
  )
}
