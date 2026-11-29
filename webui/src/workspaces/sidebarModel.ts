import {
  CardKindDesign,
  CardKindImplementation,
  PlacementChat,
  PlacementEpic,
  PlacementOther,
  SectionNeedsYou,
  SectionOnHold,
  SessionExited,
  SessionWorking,
  SortActivity,
  SortName,
  SortNeedsYou,
  SortProject,
  SortStatus,
  type ChatDraftRow,
  type DesignDraftRow,
  type EpicListRow,
  type MapRef,
  type SessionInfo,
  type SessionPlacement,
  type Sort,
} from "../generated/server"
import { isActionable, isUnread, stateLabel } from "../agents/rules"
import { RING_KIND, isLive, ringArc, ringProgress } from "../epics/ring"
import { agentHref, chatDraftHref, designHref, draftHref, triageHref } from "../hrefs"
import { isArchivable } from "../select/selectModel"
import { titleHref } from "../epics/cardLinks"
import type { Kind, Tone } from "../ui/tone"

export const NEEDS_YOU = "Needs you"
export const WORKING = "Working"
export const DRAFT = "Draft"

export const MAX_NUMBERED = 9

export interface SidebarStatus {
  words: string
  /** waiting is amber, running blue, muted is the dimmed server word. */
  tone: Extract<Tone, "waiting" | "running" | "muted">
  /** Tooltip on the status words. */
  title?: string
}

export interface SidebarAgent {
  id: string
  label: string
  href: string
  status: SidebarStatus
  /** A Fix agent (session with fix_of set); drawn with a wrench. */
  fix?: boolean
  /** The session this row was built from, for the agent menu. */
  session: SessionInfo
  /** The session has Unread; the row title is drawn bold. */
  unread?: boolean
}

/** The row kinds the menus and the select area know; every other row kind acts as an epic. */
export type RowItemKind = "chat" | "design" | "draft" | "chat-draft" | "epic"

export const rowItemKind = (kind: SidebarRow["kind"]): RowItemKind =>
  kind === "chat" || kind === "design" || kind === "draft" || kind === "chat-draft" ? kind : "epic"

export interface SidebarRow {
  key: string
  /** Design is purple, epic teal (the ring kinds), chat pink; a draft has its own icon. */
  kind: Kind | "chat" | "draft" | "chat-draft"
  title: string
  href: string
  status: SidebarStatus
  /** Ring fill 0 to 1; absent on chats, which show the chat icon. */
  ring?: number
  /** Ring arc color token, from the card's work_kind (see ringArc). */
  arc?: string
  /** Alt+n shortcut, 1 to 9, on own rows only. */
  number?: number
  /** The section this row falls under in the By project and By status sorts; absent in the others. */
  group?: string
  /** True on On hold rows so the view dims their words. */
  held?: boolean
  /** The card's epic (or a Design's -impl) holds a queue item; Hold is then disabled. */
  queued?: boolean
  /** The map the card's epic pairs with. */
  map?: MapRef
  /** A Finished loop epic or a Design at its last step: Archive fits it. */
  archivable?: boolean
  /** A chat's session, for its menu's Stop and Remove. */
  session?: SessionInfo
  /** A draft's row, for its menu's Rename and Remove. */
  draft?: DesignDraftRow
  /** A Design's sessions (its row nests none), for the bulk Stop. */
  sessions?: SessionInfo[]
  /** A chat draft's id, for the bulk Remove. */
  chatDraftId?: string
  /** A chat, or a Design with a session, has Unread; the title is drawn bold. */
  unread?: boolean
  agents: SidebarAgent[]
  /** A card row's epic addresses (both of a joined pair); only card rows have it. */
  addresses?: string[]
}

export interface Sidebar {
  rows: SidebarRow[]
  held: SidebarRow[]
  other: SidebarAgent[]
}

export type NavKind = "row" | "agent"

/** The `data-nav` values of the sidebar's row anchors; `parseNavId` reads them back. */
export const rowNavId = (key: string) => `row:${key}`
export const agentNavId = (id: string) => `agent:${id}`

/** Undefined for any other stop, such as a section header. */
export function parseNavId(navId: string): { kind: NavKind; key: string } | undefined {
  const [, kind, key] = /^(row|agent):(.*)$/.exec(navId) ?? []
  return kind ? { kind: kind as NavKind, key: key! } : undefined
}

export type SidebarEntry = { section: keyof Sidebar } & (
  | { row: SidebarRow }
  | { agent: SidebarAgent }
)

/** Every row and agent of the model, in the order SidebarRows renders them. */
export function sidebarEntries({ rows, held, other }: Sidebar): SidebarEntry[] {
  const withAgents = (section: "rows" | "held", list: SidebarRow[]) =>
    list.flatMap((row): SidebarEntry[] => [
      { section, row },
      ...row.agents.map((agent) => ({ section, agent })),
    ])
  return [
    ...withAgents("rows", rows),
    ...withAgents("held", held),
    ...other.map((agent): SidebarEntry => ({ section: "other", agent })),
  ]
}

export interface SidebarInput {
  rows: EpicListRow[]
  sessions: SessionInfo[]
  placements: SessionPlacement[]
  workspace: string
  /** The snapshot's Design draft rows; missing reads as none. */
  drafts?: DesignDraftRow[]
  /** The snapshot's chat draft rows; missing reads as none. */
  chatDrafts?: ChatDraftRow[]
  /** The active workspace's Sort value; missing or unknown reads as needs-you. */
  sort?: string
}

/** A draft is never Needs you or Working; nothing else sets its status. */
export const draftStatus = (): SidebarStatus => ({ words: DRAFT, tone: "muted" })

const isCard = (r: EpicListRow) =>
  r.card_kind === CardKindDesign || r.card_kind === CardKindImplementation

export function cardStatus(r: EpicListRow): SidebarStatus {
  if (r.section === SectionNeedsYou) return { words: NEEDS_YOU, tone: "waiting" }
  if (r.waiting_on_epic) return { words: "Waiting", tone: "muted", title: r.status_words }
  if (isLive(r)) return { words: r.working_word || WORKING, tone: "running" }
  return { words: r.status_words ?? "", tone: "muted" }
}

export function sessionStatus(s: SessionInfo): SidebarStatus {
  if (isActionable(s)) return { words: NEEDS_YOU, tone: "waiting" }
  if (s.status.state === SessionWorking) return { words: WORKING, tone: "running" }
  return { words: stateLabel(s), tone: "muted" }
}

const agentRow = (s: SessionInfo): SidebarAgent => ({
  id: s.id,
  label: s.name || s.ticket || s.id,
  // A Triage opens its own page, not the agent chat.
  href: s.flow === "triage" && s.flow_key ? triageHref(s.flow_key) : agentHref(s.id),
  status: sessionStatus(s),
  fix: !!s.fix_of,
  session: s,
  ...(isUnread(s) ? { unread: true } : {}),
})

function cardRow(
  r: EpicListRow,
  agents: SidebarAgent[],
  held: boolean,
  sessions: SessionInfo[] = [],
): SidebarRow {
  const kind = RING_KIND[r.card_kind ?? CardKindImplementation]
  return {
    key: r.address,
    addresses: [...new Set([r.address, ...(r.addresses ?? [])])],
    kind,
    title: r.name,
    href: kind === "design" ? designHref(r.address) : titleHref(r),
    status: cardStatus(r),
    ring: ringProgress(r),
    ...(ringArc(r) ? { arc: ringArc(r) } : {}),
    ...(held ? { held: true } : {}),
    ...(r.queued ? { queued: true } : {}),
    ...(r.map ? { map: r.map } : {}),
    ...(isArchivable(r) ? { archivable: true } : {}),
    // A Design is unread by its sessions; an epic by the server's Needs-you or Merged mark.
    ...((kind === "design" ? sessions.some(isUnread) : r.unread) ? { unread: true } : {}),
    // A Design is one row: its session shows on the Design page, not nested under it.
    agents: kind === "design" ? [] : agents,
    ...(kind === "design" ? { sessions } : {}),
  }
}

/** A missing or unknown value reads as needs-you. */
const sortOf = (sort: string | undefined): Sort =>
  sort === SortName || sort === SortActivity || sort === SortProject || sort === SortStatus
    ? sort
    : SortNeedsYou

export const CHATS_GROUP = "Chats"

/** Needs you, then every working row (by the flag, never the word), then idle rows. */
const statusRank = (e: { words: string; working?: boolean }) =>
  e.words === NEEDS_YOU ? 0 : e.working ? 1 : 2
const cmpStatus = (
  a: { words: string; working?: boolean },
  b: { words: string; working?: boolean },
) => statusRank(a) - statusRank(b) || a.words.toLowerCase().localeCompare(b.words.toLowerCase())

/** The one place a status-based row's working flag comes from; rows that never work omit it. */
const workingOf = (status: SidebarStatus) => ({ working: status.tone === "running" })

const time = (iso: string | undefined): number | undefined => {
  const t = iso ? Date.parse(iso) : NaN
  return Number.isNaN(t) ? undefined : t
}

const newest = (times: (number | undefined)[]): number | undefined => {
  const known = times.filter((t): t is number => t !== undefined)
  return known.length ? Math.max(...known) : undefined
}

interface Sortable<T> {
  item: T
  name: string
  needsYou: boolean
  at: number | undefined
  /** The project of a card (chats: the session's project, else CHATS_GROUP). */
  project: string
  /** The status words. */
  words: string
  /** Set from the status tone by workingOf; left out for rows that never work. */
  working?: boolean
}

/** Array.sort is stable, so ties keep server order. */
function sortBy<T>(sort: Sort, entries: Sortable<T>[]): T[] {
  const byName = (a: Sortable<T>, b: Sortable<T>) =>
    a.name.toLowerCase().localeCompare(b.name.toLowerCase())
  const cmp = (a: Sortable<T>, b: Sortable<T>) => {
    if (sort === SortName) return byName(a, b)
    if (sort === SortProject)
      return a.project.toLowerCase().localeCompare(b.project.toLowerCase()) || byName(a, b)
    if (sort === SortStatus) return cmpStatus(a, b) || byName(a, b)
    if (sort === SortActivity) {
      if (a.at === undefined || b.at === undefined)
        return a.at === b.at ? byName(a, b) : a.at === undefined ? 1 : -1
      return b.at - a.at || 0
    }
    return Number(b.needsYou) - Number(a.needsYou) || byName(a, b)
  }
  return [...entries].sort(cmp).map((e) => e.item)
}

/** Triage sessions: drop exited ones, keep only the newest per flow_key. */
function currentTriage(ss: SessionInfo[]): SessionInfo[] {
  const newest = new Map<string, SessionInfo>()
  for (const s of ss) {
    if (s.flow !== "triage" || s.status.state === SessionExited) continue
    const k = s.flow_key ?? s.id
    const cur = newest.get(k)
    if (!cur || (sessionTime(s) ?? 0) >= (sessionTime(cur) ?? 0)) newest.set(k, s)
  }
  return ss.filter((s) => s.flow !== "triage" || newest.get(s.flow_key ?? s.id) === s)
}

const sessionTime = (s: SessionInfo) => time(s.status_changed_at)

export function buildSidebar({
  rows,
  sessions,
  placements,
  workspace,
  drafts = [],
  chatDrafts = [],
  sort,
}: SidebarInput): Sidebar {
  const mode = sortOf(sort)
  const byId = new Map(sessions.map((s) => [s.id, s]))
  const placed = placements.flatMap((p) => {
    const s = byId.get(p.session)
    return s ? [{ p, s }] : []
  })
  const sessionsOf = (r: EpicListRow) =>
    placed
      .filter(
        ({ p }) =>
          p.kind === PlacementEpic &&
          !!p.epic &&
          (p.epic === r.address || !!r.addresses?.includes(p.epic)),
      )
      .map(({ s }) => s)
  const sessionAt = (s: SessionInfo) => time(s.status_changed_at)
  const sortAgents = (ss: SessionInfo[]) =>
    sortBy(
      mode,
      ss.map((s) => {
        const status = sessionStatus(s)
        return {
          item: agentRow(s),
          name: s.name || s.ticket || s.id,
          needsYou: isActionable(s),
          at: sessionAt(s),
          project: "",
          words: status.words,
          ...workingOf(status),
        }
      }),
    )
  const cardEntry = (r: EpicListRow, held: boolean): Sortable<SidebarRow> => {
    const ss = sessionsOf(r)
    const row = cardRow(r, held ? [] : sortAgents(ss), held, ss)
    return {
      item: row,
      name: r.name,
      needsYou: row.status.words === NEEDS_YOU,
      project: r.project,
      words: row.status.words,
      ...workingOf(row.status),
      at: newest([time(r.last_activity_at), ...ss.map(sessionAt)]),
    }
  }

  const mine = rows.filter((r) => isCard(r) && r.workspace === workspace)
  const own = mine.filter((r) => r.section !== SectionOnHold).map((r) => cardEntry(r, false))
  const chats = placed
    .filter(({ p }) => p.kind === PlacementChat && p.workspace === workspace)
    .map(({ s }): Sortable<SidebarRow> => {
      const status = sessionStatus(s)
      return {
        item: {
          key: s.id,
          kind: "chat",
          title: s.name || s.id,
          href: agentHref(s.id),
          status,
          session: s,
          ...(isUnread(s) ? { unread: true } : {}),
          agents: [],
        },
        name: s.name || s.id,
        needsYou: status.words === NEEDS_YOU,
        project: s.project || CHATS_GROUP,
        words: status.words,
        ...workingOf(status),
        at: sessionAt(s),
      }
    })
  const draftEntries = drafts
    .filter((d) => d.workspace === workspace)
    .map((d): Sortable<SidebarRow> => {
      const status = draftStatus()
      return {
        item: {
          key: d.member_key,
          kind: "draft",
          title: d.label,
          href: draftHref(d.id),
          status,
          agents: [],
          draft: d,
        },
        name: d.label,
        needsYou: false,
        project: d.project,
        words: status.words,
        at: time(d.edited_at),
      }
    })
  const chatDraftEntries = chatDrafts
    .filter((d) => d.workspace === workspace)
    .map((d): Sortable<SidebarRow> => {
      const status = draftStatus()
      return {
        item: {
          key: d.member_key,
          kind: "chat-draft",
          title: d.label,
          href: chatDraftHref(d.id),
          status,
          agents: [],
          chatDraftId: d.id,
        },
        name: d.label,
        needsYou: false,
        project: d.project,
        words: status.words,
        at: time(d.edited_at),
      }
    })
  const entries = [...own, ...chats, ...draftEntries, ...chatDraftEntries]
  const all = sortBy(mode, entries)
  if (mode === SortProject || mode === SortStatus) {
    const entryOf = new Map(entries.map((e) => [e.item, e]))
    for (const row of all) {
      const e = entryOf.get(row)!
      row.group = mode === SortProject ? e.project : e.words
    }
  }
  all.forEach((row, i) => {
    if (i < MAX_NUMBERED) row.number = i + 1
  })

  return {
    rows: all,
    held: sortBy(
      mode,
      mine.filter((r) => r.section === SectionOnHold).map((r) => cardEntry(r, true)),
    ),
    other: sortAgents(
      currentTriage(placed.filter(({ p }) => p.kind === PlacementOther).map(({ s }) => s)),
    ),
  }
}
