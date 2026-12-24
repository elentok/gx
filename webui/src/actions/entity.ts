import { projectOf, viewDiffUrl, worktreeUrl, type DiffUrl } from "../diff/diffUrl"
import type { RebaseOffer } from "../generated/rebaseprogress"
import type { Action, MapRef, SessionInfo, ViewDiff } from "../generated/server"

export type EntityKind = "epic" | "design" | "ticket" | "chat" | "design-draft" | "chat-draft"

/** What a chat entity is: a plain chat, or one of the agents the app runs itself ("managed": a builder or Triage session on a sidebar row, offered only Stop, Copy ID and Remove). */
export type AgentKind = "chat" | "queue" | "fix" | "managed"

/** Where the action starts. A Design's Stop reads it: the page shows one session, a row lists them all. */
export type Surface = "page" | "row"

/** One entity with the snapshot fields the registry rules read. The rules never fetch anything. */
export interface Entity {
  kind: EntityKind
  /** The address, the session id, or the draft's workspace membership key. */
  key: string
  name: string
  surface?: Surface
  workspace?: string
  held?: boolean
  /** The item carries the Starred mark. */
  starred?: boolean
  /** Why the server would refuse a Hold for the queue; Hold is greyed with it. */
  holdRefusal?: string
  /** The server's "Rebase on main" offer; a reason greys it. */
  rebaseOffer?: RebaseOffer
  prUrl?: string
  /** The map an epic pairs with; a Design is its own, so read it through `mapOf`. */
  map?: MapRef
  archived?: boolean
  /** A chat's session, or the Design session its page shows. */
  session?: SessionInfo
  liveSessions?: number
  agent?: AgentKind
  /** A draft with no prompt, slug or images. Unknown (absent) counts as not empty. */
  draftEmpty?: boolean
  /** The ticket's server action list (`detail.actions`). */
  serverActions?: Action[]
  /** A ticket's status word as the page reads it; the address is `key`. */
  status?: string
  /** The server offers Cancel run on this ticket (`detail.cancellable`). */
  cancellable?: boolean
  /** A claimed or paused ticket's iteration worktree is on disk (`detail.has_worktree`). */
  hasWorktree?: boolean
  /** Set when the response says its "View diff" link shows (`shows_view_diff`): the epic range it opens. */
  viewDiff?: { epic: string; base?: string; tip?: string }
}

/** The entity's `viewDiff` from a response: set only when the response shows the "View diff" link. */
export const viewDiffOf = (epic: string, d: ViewDiff): Entity["viewDiff"] =>
  d.shows_view_diff ? { epic, base: d.diff_base, tip: d.diff_tip } : undefined

const PAUSED_OR_CLAIMED = ["claimed", "needs-answer", "needs-repair"] // oldword:ok

/** The map View map opens, or undefined when the entity has none. */
export const mapOf = (e: Entity): MapRef | undefined =>
  e.kind === "design" ? { address: e.key, archived: false } : e.map

/** The Diff page URL the Show diff action opens, or undefined when the entity has none. Reads the snapshot only. */
export function showDiffUrl(e: Entity): DiffUrl | undefined {
  switch (e.kind) {
    case "chat":
      return e.session?.show_diff_dir
        ? worktreeUrl(e.session.project, { kind: "chat", id: e.key })
        : undefined
    case "design":
      return worktreeUrl(projectOf(e.key), {
        kind: "design",
        id: e.key.slice(e.key.indexOf(":") + 1),
      })
    case "ticket":
      // The server sends a paused ticket under its legacy words, never "paused".
      if (PAUSED_OR_CLAIMED.includes(e.status ?? "") && e.hasWorktree)
        return worktreeUrl(projectOf(e.key), { kind: "ticket", id: e.key })
      return e.viewDiff ? viewDiffUrl({ ...e.viewDiff, ticket: e.key }) : undefined
    case "epic":
      return e.viewDiff ? viewDiffUrl(e.viewDiff) : undefined
    default:
      return undefined
  }
}

/** The agent a session is: the Queue agent, a Fix agent, or a plain chat. */
export const agentKindOf = (s: SessionInfo): AgentKind =>
  s.queue ? "queue" : s.fix_of ? "fix" : "chat"

/** The chat entity of a session, as a row lists it. */
export const chatEntity = (s: SessionInfo): Entity => ({
  kind: "chat",
  key: s.id,
  name: s.name || s.id,
  surface: "row",
  session: s,
  agent: agentKindOf(s),
})

export const isChatEntity = (e: Entity) => e.kind === "chat"
export const isDraftEntity = (e: Entity) => e.kind === "design-draft" || e.kind === "chat-draft"
export const agentOf = (e: Entity): AgentKind => e.agent ?? "chat"
export const isPlainChat = (e: Entity) => isChatEntity(e) && agentOf(e) === "chat"
export const isLoopEntity = (e: Entity) => e.kind === "epic" || e.kind === "design"
