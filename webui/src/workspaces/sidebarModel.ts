import {
  CardKindDesign,
  CardKindImplementation,
  PlacementChat,
  PlacementEpic,
  PlacementOther,
  SectionNeedsYou,
  SectionOnHold,
  SessionExited,
  SortActivity,
  SortName,
  WorkspaceGroupNone,
  WorkspaceGroupProject,
  WorkspaceGroupStatus,
  type ChatDraftRow,
  type DesignDraftRow,
  type EpicListRow,
  type MapRef,
  type SessionInfo,
  type SessionPlacement,
  type WorkspaceView,
} from "../generated/server"
import type { RebaseOffer } from "../generated/rebaseprogress"
import { isActionable, isUnread, isWorking, stateLabel } from "../agents/rules"
import { RING_KIND, isLive, isReadyToQueue, ringArc, ringProgress } from "../epics/ring"
import {
  FollowUpStateFailed,
  FollowUpStateJudging,
  type FollowUpList,
  type FollowUpRow,
} from "../generated/followuplist"
import {
  agentHref,
  chatDraftHref,
  designHref,
  draftHref,
  followUpHref,
  followUpsProjectHref,
} from "../hrefs"
import { isArchivable } from "../select/selectModel"
import { titleHref } from "../epics/cardLinks"
import type { Kind, Tone } from "../ui/tone"

export const NEEDS_YOU = "Needs you"
export const WORKING = "Working"
export const DRAFT = "Draft"

export const MAX_NUMBERED = 9

export interface SidebarStatus {
  words: string
  /**
   * waiting is amber, running blue, done green, muted is the dimmed server word. ready is blue
   * too, but the row does not count as working.
   */
  tone: Extract<Tone, "waiting" | "running" | "done" | "muted"> | "ready"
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

/** Which parts of a row's second line show; a part that is empty or hidden by the sort is false. */
export interface Line2 {
  status: boolean
  project: boolean
}

export interface SidebarRow {
  key: string
  /** The project name as gx stores it; empty for a chat with none. */
  project: string
  line2: Line2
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
  /** The item carries the Starred mark; the menu offers Unstar. */
  starred?: boolean
  /** Why the server would refuse a Hold for the queue; Hold is then disabled. */
  holdRefusal?: string
  /** The server's "Rebase on main" offer. */
  rebaseOffer?: RebaseOffer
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

/** A running judge, or a project's waiting and failed follow-ups. */
export interface JudgeRow {
  key: string
  title: string
  /** The right label. */
  words: string
  /** `words` with `tone`, built once for the row's second line. */
  status: { words: string; tone: JudgeRow["tone"] }
  line2: Line2
  tone: Extract<Tone, "paused" | "running" | "muted">
  href: string
  /** The project; the By project sort's group of this row. */
  project: string
  /** Set in the By project sort, as on SidebarRow. */
  group?: string
  /** A judge is running: the gavel taps. */
  working?: boolean
  /** A waiting row's failed follow-ups: Line 2 leads with a red "N failed". */
  failed?: number
}

export interface Sidebar {
  rows: SidebarRow[]
  held: SidebarRow[]
  other: SidebarAgent[]
  /** Judge and waiting rows; they have no number and are not in `sidebarEntries`. */
  judges: JudgeRow[]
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

export type SidebarEntry = { section: "rows" | "held" | "other" } & (
  | { row: SidebarRow }
  | { agent: SidebarAgent }
)

/** Every row and agent of the model, in the order SidebarRows renders them (judge rows aside). */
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
  /** The active workspace's view; missing reads as the default (see viewOfWorkspace). */
  view?: WorkspaceView
  /** The Follow-ups list; its open groups give the judge rows. Missing reads as none. */
  followUps?: FollowUpList
}

const JUDGING = { words: "Judging", tone: "running" } as const

/** The one line-2 rule: a part shows when it has text and its sort does not hide it. */
const line2Parts = (
  words: string,
  project: string,
  hideStatus: boolean,
  hideProject: boolean,
): Line2 => ({
  status: !!words && !hideStatus,
  project: !!project && !hideProject,
})

/** A judge row shows status always, and its project except in By project (the group names it). */
const judgeLine2 = (words: string, project: string, byProject: boolean): Line2 =>
  line2Parts(words, project, false, byProject)

const epicName = (address: string) => address.slice(address.indexOf(":") + 1)

const followUpCount = (n: number) => `${n} ${n === 1 ? "follow-up" : "follow-ups"}`

/** "3 follow-ups waiting for blog and 1 more". */
function waitingTitle(rows: FollowUpRow[]): string {
  const epics = [...new Set(rows.flatMap((r) => (r.waiting_on ?? []).map(epicName)))]
  const more = epics.length > 1 ? ` and ${epics.length - 1} more` : ""
  const forEpic = epics.length ? ` for ${epics[0]}${more}` : ""
  return `${followUpCount(rows.length)} waiting${forEpic}`
}

/** Judging rows, then one row per project with waiting or failed follow-ups, in every workspace. */
function judgeRows(list: FollowUpList | undefined, byProject: boolean): JudgeRow[] {
  if (!list) return []
  const judging = (list[FollowUpStateJudging] ?? []).map(
    (r): JudgeRow => ({
      key: `judge:${r.address}`,
      title: r.title,
      words: JUDGING.words,
      status: JUDGING,
      line2: judgeLine2(JUDGING.words, r.project, byProject),
      tone: JUDGING.tone,
      href: followUpHref(r.address),
      project: r.project,
      working: true,
    }),
  )
  const projects = new Map<string, { failed: number; waiting: FollowUpRow[] }>()
  const projectBucket = (project: string) => {
    const e = projects.get(project) ?? { failed: 0, waiting: [] }
    projects.set(project, e)
    return e
  }
  for (const r of list[FollowUpStateFailed] ?? []) projectBucket(r.project).failed++
  for (const r of list.waiting ?? []) projectBucket(r.project).waiting.push(r)
  return [
    ...judging,
    ...[...projects].map(([project, { failed, waiting }]): JudgeRow => {
      // A project with nothing waiting shows its failures as the status; otherwise as a count.
      const noneWaiting = waiting.length === 0
      const words = noneWaiting ? "Failed" : "Queued"
      const tone = noneWaiting ? "paused" : "muted"
      return {
        key: noneWaiting ? `failed:${project}` : `waiting:${project}`,
        title: noneWaiting ? `${followUpCount(failed)} failed` : waitingTitle(waiting),
        words,
        status: { words, tone },
        line2: judgeLine2(words, project, byProject),
        // The icon is red for any failure; the status word keeps its own tone (Queued stays muted).
        tone: failed > 0 ? "paused" : "muted",
        href: followUpsProjectHref(project),
        project,
        ...(!noneWaiting && failed > 0 ? { failed } : {}),
      }
    }),
  ]
}

const lower = (s: string) => s.toLowerCase()

/**
 * The By project sort's groups in order: each project's epics, then its judge rows. A project with
 * judge rows and no other row still has a group.
 */
export function projectGroups({ rows, judges }: Pick<Sidebar, "rows" | "judges">) {
  const names = [...new Set([...rows.map((r) => r.group ?? ""), ...judges.map((j) => j.project)])]
  names.sort((a, b) => lower(a).localeCompare(lower(b)))
  return names.map((group) => ({
    group,
    judges: judges.filter((j) => j.project === group),
    rows: rows.filter((r) => (r.group ?? "") === group),
  }))
}

/** A draft is never Needs you or Working; nothing else sets its status. */
export const draftStatus = (): SidebarStatus => ({ words: DRAFT, tone: "muted" })

const isCard = (r: EpicListRow) =>
  r.card_kind === CardKindDesign || r.card_kind === CardKindImplementation

export function cardStatus(r: EpicListRow): SidebarStatus {
  if (r.section === SectionNeedsYou) return { words: NEEDS_YOU, tone: "waiting" }
  if (r.waiting_on_epic) return { words: "Waiting", tone: "muted", title: r.status_words }
  if (isLive(r)) return { words: r.working_word || WORKING, tone: "running" }
  const words = r.status_words ?? ""
  // By the word: a finished Design without Slices has the same state but reads "Designed".
  if (words === "Merged") return { words, tone: "done" }
  return { words, tone: isReadyToQueue(r) ? "ready" : "muted" }
}

export function sessionStatus(s: SessionInfo): SidebarStatus {
  if (isActionable(s)) return { words: NEEDS_YOU, tone: "waiting" }
  if (isWorking(s)) return { words: WORKING, tone: "running" }
  return { words: stateLabel(s), tone: "muted" }
}

const agentRow = (s: SessionInfo): SidebarAgent => ({
  id: s.id,
  label: s.name || s.ticket || s.id,
  href: agentHref(s.id),
  status: sessionStatus(s),
  fix: !!s.fix_of,
  session: s,
  ...(isUnread(s) ? { unread: true } : {}),
})

function cardRow(
  r: EpicListRow,
  agents: SidebarAgent[],
  held: boolean,
  line2: Line2,
  sessions: SessionInfo[] = [],
): SidebarRow {
  const kind = RING_KIND[r.card_kind ?? CardKindImplementation]
  return {
    key: r.address,
    project: r.project,
    line2,
    addresses: [...new Set([r.address, ...(r.addresses ?? [])])],
    kind,
    title: r.name,
    href: kind === "design" ? designHref(r.address) : titleHref(r),
    status: cardStatus(r),
    ring: ringProgress(r),
    ...(ringArc(r) ? { arc: ringArc(r) } : {}),
    ...(held ? { held: true } : {}),
    ...(r.starred ? { starred: true } : {}),
    ...(r.hold_refusal ? { holdRefusal: r.hold_refusal } : {}),
    ...(r.rebase_offer ? { rebaseOffer: r.rebase_offer } : {}),
    ...(r.map ? { map: r.map } : {}),
    ...(isArchivable(r) ? { archivable: true } : {}),
    // A Design is unread by its sessions; an epic by the server's Needs-you or Merged mark.
    ...((kind === "design" ? sessions.some(isUnread) : r.unread) ? { unread: true } : {}),
    // A Design is one row: its session shows on the Design page, not nested under it.
    agents: kind === "design" ? [] : agents,
    ...(kind === "design" ? { sessions } : {}),
  }
}

export const DEFAULT_VIEW: WorkspaceView = {
  needs_you_on_top: true,
  starred_on_top: false,
  group: WorkspaceGroupNone,
  sort: SortName,
}

/** The pre-view single Sort values, mapped the way the server migrates saved files. */
const LEGACY_VIEWS: Record<string, WorkspaceView> = {
  "needs-you": DEFAULT_VIEW,
  name: { ...DEFAULT_VIEW, needs_you_on_top: false },
  activity: { ...DEFAULT_VIEW, needs_you_on_top: false, sort: SortActivity },
  project: { ...DEFAULT_VIEW, needs_you_on_top: false, group: WorkspaceGroupProject },
  status: { ...DEFAULT_VIEW, needs_you_on_top: false, group: WorkspaceGroupStatus },
}

/**
 * The view of a workspace as the snapshot shows it. A missing or unknown part reads as the
 * default; an old server's single `sort` string migrates like a saved legacy value.
 */
export function viewOfWorkspace(
  w: { view?: Partial<WorkspaceView>; sort?: string } | undefined,
): WorkspaceView {
  if (!w) return DEFAULT_VIEW
  const v = w.view
  if (!v) return (w.sort && LEGACY_VIEWS[w.sort]) || DEFAULT_VIEW
  return {
    needs_you_on_top: v.needs_you_on_top ?? DEFAULT_VIEW.needs_you_on_top,
    starred_on_top: v.starred_on_top ?? DEFAULT_VIEW.starred_on_top,
    group:
      v.group === WorkspaceGroupProject || v.group === WorkspaceGroupStatus
        ? v.group
        : WorkspaceGroupNone,
    sort: v.sort === SortActivity ? SortActivity : SortName,
  }
}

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
  starred: boolean
  at: number | undefined
  /** The project of a card (chats: the session's project, else CHATS_GROUP). */
  project: string
  /** The status words. */
  words: string
  /** Set from the status tone by workingOf; left out for rows that never work. */
  working?: boolean
}

/**
 * Rows go by group (when grouped), then by the on-top switches (Needs you + Starred, Needs you,
 * Starred, the rest), then by the sort. Array.sort is stable, so ties keep server order. Nested lists pass grouped=false.
 */
function sortBy<T>(view: WorkspaceView, entries: Sortable<T>[], grouped = true): T[] {
  const byName = (a: Sortable<T>, b: Sortable<T>) =>
    a.name.toLowerCase().localeCompare(b.name.toLowerCase())
  const onTop = (e: Sortable<T>) => {
    const needs = view.needs_you_on_top && e.needsYou
    const star = view.starred_on_top && e.starred
    return needs && star ? 0 : needs ? 1 : star ? 2 : 3
  }
  const byGroup = (a: Sortable<T>, b: Sortable<T>) => {
    if (!grouped) return 0
    if (view.group === WorkspaceGroupProject)
      return a.project.toLowerCase().localeCompare(b.project.toLowerCase())
    if (view.group === WorkspaceGroupStatus) return cmpStatus(a, b)
    return 0
  }
  const bySort = (a: Sortable<T>, b: Sortable<T>) => {
    if (view.sort !== SortActivity) return byName(a, b)
    if (a.at === undefined || b.at === undefined)
      return a.at === b.at ? byName(a, b) : a.at === undefined ? 1 : -1
    return b.at - a.at || 0
  }
  const cmp = (a: Sortable<T>, b: Sortable<T>) =>
    byGroup(a, b) || onTop(a) - onTop(b) || bySort(a, b)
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
  view = DEFAULT_VIEW,
  followUps,
}: SidebarInput): Sidebar {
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
      view,
      ss.map((s) => {
        const status = sessionStatus(s)
        return {
          item: agentRow(s),
          name: s.name || s.ticket || s.id,
          needsYou: isActionable(s),
          starred: false,
          at: sessionAt(s),
          project: "",
          words: status.words,
          ...workingOf(status),
        }
      }),
      false,
    )
  // Main-list rows drop the part their group header names; held rows sit under no header.
  const line2Of = (words: string, project: string, held = false): Line2 =>
    line2Parts(
      words,
      project,
      !held && view.group === WorkspaceGroupStatus,
      !held && view.group === WorkspaceGroupProject,
    )
  const cardEntry = (r: EpicListRow, held: boolean): Sortable<SidebarRow> => {
    const ss = sessionsOf(r)
    const row = cardRow(
      r,
      held ? [] : sortAgents(ss),
      held,
      line2Of(cardStatus(r).words, r.project, held),
      ss,
    )
    return {
      item: row,
      name: r.name,
      needsYou: row.status.words === NEEDS_YOU,
      starred: !!r.starred,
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
    .map(({ s, p }): Sortable<SidebarRow> => {
      const status = sessionStatus(s)
      return {
        item: {
          key: s.id,
          kind: "chat",
          title: s.name || s.id,
          href: agentHref(s.id),
          status,
          project: s.project ?? "",
          line2: line2Of(status.words, s.project ?? ""),
          session: s,
          ...(p.starred ? { starred: true } : {}),
          ...(isUnread(s) ? { unread: true } : {}),
          agents: [],
        },
        name: s.name || s.id,
        needsYou: status.words === NEEDS_YOU,
        starred: !!p.starred,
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
          project: d.project,
          line2: line2Of(status.words, d.project),
          agents: [],
          ...(d.starred ? { starred: true } : {}),
          draft: d,
        },
        name: d.label,
        needsYou: false,
        starred: !!d.starred,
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
          project: d.project,
          line2: line2Of(status.words, d.project),
          agents: [],
          ...(d.starred ? { starred: true } : {}),
          chatDraftId: d.id,
        },
        name: d.label,
        needsYou: false,
        starred: !!d.starred,
        project: d.project,
        words: status.words,
        at: time(d.edited_at),
      }
    })
  const entries = [...own, ...chats, ...draftEntries, ...chatDraftEntries]
  const all = sortBy(view, entries)
  if (view.group !== WorkspaceGroupNone) {
    const entryOf = new Map(entries.map((e) => [e.item, e]))
    for (const row of all) {
      const e = entryOf.get(row)!
      row.group = view.group === WorkspaceGroupProject ? e.project : e.words
    }
  }
  all.forEach((row, i) => {
    if (i < MAX_NUMBERED) row.number = i + 1
  })

  const byProject = view.group === WorkspaceGroupProject
  const judges = judgeRows(followUps, byProject)
  if (byProject) for (const j of judges) j.group = j.project

  return {
    rows: all,
    judges,
    held: sortBy(
      view,
      mine.filter((r) => r.section === SectionOnHold).map((r) => cardEntry(r, true)),
      false,
    ),
    other: sortAgents(
      currentTriage(placed.filter(({ p }) => p.kind === PlacementOther).map(({ s }) => s)),
    ),
  }
}
