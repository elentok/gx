// Pure match of a saved Comment to a narrowing and a part of the Diff page, plus the background
// patch cache the match reads. Draws nothing. See `### Jumping` in the human-review spec.
import type { DiffComment } from "../generated/diffwire"
import type { FetchDiffPatch } from "./api"
import { UNCOMMITTED } from "./diffUrl"
import { buildRows } from "./rowModel"

/** The part key of the whole range; a commit part is keyed by its full SHA. */
export const WHOLE_RANGE = "range"

/** What the page knows of its narrowings. A ticket absent from `tickets` has no narrowing. */
export type MatchPage = {
  /** Full SHAs of the page's commit list. */
  commits: readonly string[]
  /** Ticket address to the SHAs of its narrowing, in commit order. */
  tickets: ReadonlyMap<string, readonly string[]>
  /** The worktree has an uncommitted row. */
  uncommitted: boolean
}

/** The answer for one part and file: not asked yet, failed, or the patch (undefined when not loaded). */
export type PatchLookup =
  | { state: "pending" }
  | { state: "failed" }
  | { state: "ready"; patch: string | undefined }

/** Part key (see `WHOLE_RANGE`, `UNCOMMITTED`, a SHA) and file path. */
export type PatchSource = (part: string, path: string) => PatchLookup

export type CommentMatch =
  | { kind: "matched"; parts: readonly string[]; part: string }
  | { kind: "absent" }
  | { kind: "pending" }

/** The part keys a Comment may live in, in commit order, or undefined when it has no narrowing here. */
export function narrowingParts(c: DiffComment, page: MatchPage): readonly string[] | undefined {
  if (c.commit === UNCOMMITTED) return page.uncommitted ? [UNCOMMITTED] : undefined
  const sha = shaOf(c, page)
  if (sha) return [sha]
  const ticket = ticketOf(c)
  if (ticket) return page.tickets.get(ticket)
  return c.commit ? undefined : [WHOLE_RANGE]
}

const shaOf = (c: DiffComment, page: MatchPage) =>
  c.commit ? page.commits.find((s) => s.startsWith(c.commit as string)) : undefined

const TICKET_KEY_MARK = "\x00ticket:"

/** The ticket address a Comment belongs to: its `ticket`, else the one in its store key `project\x00ticket:addr`. */
export function ticketOf(c: DiffComment): string | undefined {
  if (c.ticket) return c.ticket
  const at = c.target.indexOf(TICKET_KEY_MARK)
  return at < 0 ? undefined : c.target.slice(at + TICKET_KEY_MARK.length)
}

/**
 * The narrowing a jump reopens: the Comment's commit when it is in the commit list, else its ticket,
 * the uncommitted row, and the whole range (empty) only for a Comment with neither commit nor ticket.
 */
export function jumpTarget(
  c: DiffComment,
  page: MatchPage,
): { commits?: string[]; ticket?: string } {
  if (c.commit === UNCOMMITTED) return { commits: [UNCOMMITTED] }
  const sha = shaOf(c, page)
  if (sha) return { commits: [sha] }
  const ticket = ticketOf(c)
  if (!ticket || page.tickets.get(ticket)?.[0] === WHOLE_RANGE) return {}
  return { ticket }
}

/** The page's own ticket (a ticket worktree page): its Comments count as the whole range. */
export const ownTicketNarrowing = (own: string | undefined): [string, readonly string[]][] =>
  own ? [[own, [WHOLE_RANGE]]] : []

export function matchComment(c: DiffComment, page: MatchPage, source: PatchSource): CommentMatch {
  const parts = narrowingParts(c, page)
  if (!parts) return { kind: "absent" }
  let waiting = false
  for (const part of parts) {
    const got = source(part, c.path)
    if (got.state !== "ready") {
      waiting = true
      continue
    }
    if (got.patch === undefined || holdsLines(got.patch, c.side, c.startLine, c.endLine)) {
      return { kind: "matched", parts, part }
    }
  }
  // A part that has not answered could still hold the lines, so the Comment shows no label yet.
  return waiting ? { kind: "pending" } : { kind: "absent" }
}

/**
 * Whether the patch has these lines on this side. A line in a gap between hunks, or before the
 * first one, counts as held: it is in the file and a click on the separator shows it.
 */
export function holdsLines(patch: string, side: string, start: number, end: number): boolean {
  const key = side === "old" ? "oldLine" : "newLine"
  const nums = buildRows({ file: "", part: 0, patch })
    .map((r) => r[key])
    .filter((n): n is number => n !== null)
  if (!nums.length) return false
  const last = Math.max(...nums)
  return start >= 1 && end <= last
}

export type PatchRequest = {
  project: string
  /** The part key; with the path it is the cache key. */
  part: string
  firstSha: string
  secondSha: string
  path: string
  /** A worktree part: dropped by `refetch`, as the worktree moves. */
  worktree?: boolean
  /** A large file the Person has not loaded: counts as held, never fetched. */
  unloaded?: boolean
}

type Entry = PatchLookup & { worktree: boolean }

/** Background patch fetch, one call per part and path. `onChange` fires when an answer lands. */
export function createPatchCache(fetchPatch: FetchDiffPatch, onChange: () => void = () => {}) {
  const entries = new Map<string, Entry>()
  return {
    ask(r: PatchRequest): PatchLookup {
      if (r.unloaded) return { state: "ready", patch: undefined }
      const key = `${r.part}\n${r.path}`
      const hit = entries.get(key)
      if (hit) return hit
      entries.set(key, { state: "pending", worktree: !!r.worktree })
      fetchPatch(r.project, r.firstSha, r.secondSha, r.path).then(
        (patch) => {
          entries.set(key, { state: "ready", patch, worktree: !!r.worktree })
          onChange()
        },
        () => {
          entries.set(key, { state: "failed", worktree: !!r.worktree })
          onChange()
        },
      )
      return { state: "pending" }
    },
    /** A refetch retries failed asks and drops the worktree's patches. */
    refetch() {
      for (const [k, e] of entries) {
        if (e.state === "failed" || e.worktree) entries.delete(k)
      }
      onChange()
    },
  }
}
