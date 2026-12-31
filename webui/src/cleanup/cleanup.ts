import { tildePath } from "../agents/homePath"
import { apiFetch } from "../apiFetch"
import type { Connection } from "../connection"
import type { CleanupCleanRequest, CleanupJob, CleanupScanStarted } from "../generated/ops"
import type {
  CleanupList,
  CleanupPart,
  CleanupRow,
  CleanupWriteRequest,
  CleanupWriteResult,
} from "../generated/server"
import { useFetched } from "../useFetched"
import { WriteError } from "../useWrite"

export type { CleanupJob, CleanupList, CleanupRow }

export type FetchCleanup = () => Promise<CleanupList>

const readList = (query: string): FetchCleanup => {
  return async () => {
    const res = await apiFetch(`/v1/cleanup${query}`)
    if (!res.ok) throw new Error(`cleanup: HTTP ${res.status}`)
    return res.json()
  }
}

export const fetchCleanup = readList("?sizes=1")
// A read with sizes runs `du` on every worktree, which only the open page wants.
const fetchCleanupUnsized = readList("")

export type CleanupAction = "add-code-review" | "agent"

export type PostCleanup = (
  action: CleanupAction,
  body: CleanupWriteRequest,
) => Promise<CleanupWriteResult>

// Same-origin, so the browser sends the Origin header the server's CSRF guard checks.
async function write<T>(path: string, body: unknown): Promise<T> {
  const res = await apiFetch(`/v1/cleanup/${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  })
  if (!res.ok)
    throw new WriteError((await res.text().catch(() => "")).trim() || `HTTP ${res.status}`)
  return res.json()
}

export const postCleanup: PostCleanup = (action, body) => write(action, body)

export type PostClean = (body: CleanupCleanRequest) => Promise<CleanupJob>

export const postClean: PostClean = (body) => write("clean", body)

export type StartCleanupScan = () => Promise<CleanupScanStarted>

export const startCleanupScan: StartCleanupScan = async () => {
  const res = await apiFetch("/v1/cleanup/scan", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
  })
  if (!res.ok) throw new Error(`cleanup scan: HTTP ${res.status}`)
  return res.json()
}

// Throttled, not debounced: a running clean sends events fast enough to push a
// debounce back until it ends, which froze the progress line.
function useList(key: string, fetcher: FetchCleanup, conn?: Connection, enabled = true) {
  return useFetched(key, () => fetcher(), conn, { minRefetchIntervalMs: 1000, enabled })
}

export function useCleanup(fetcher: FetchCleanup = fetchCleanup, conn?: Connection) {
  return useList("cleanup", fetcher, conn)
}

// Its own cache key, so that a list without sizes never replaces the page's.
export function useCleanupCount(
  fetcher: FetchCleanup = fetchCleanupUnsized,
  conn?: Connection,
  enabled = true,
) {
  return useList("cleanup-count", fetcher, conn, enabled)
}

export const VERDICTS = [
  {
    verdict: "safe",
    mock: "safe",
    title: "Safe to remove",
    hint: "Ticked for you. Nothing here holds work you would lose.",
    tone: "running",
  },
  {
    verdict: "unclear",
    mock: "agent",
    title: "Unclear",
    hint: "Holds work gx cannot judge. An agent can advise.",
    tone: "waiting",
  },
  {
    verdict: "your-call",
    mock: "yours",
    title: "Your call",
    hint: "Not ticked. Tick what you want gone.",
    tone: "paused",
  },
] as const

export const KINDS = [
  { kind: "epic", title: "Epics" },
  { kind: "chat", title: "Chats" },
  { kind: "branch", title: "Branches" },
  { kind: "worktree", title: "Worktrees" },
] as const

/**
 * The Person's own ticks by row id, or by `partKey` for a part that stays; a row
 * not in it follows its default.
 */
export type Ticks = Record<string, boolean>

export const partKey = (row: CleanupRow, part: CleanupPart): string =>
  `${row.id}\n${part.kind}:${part.name}`

export const partName = (part: CleanupPart, home: string | undefined): string =>
  tildePath(part.display_name || part.name, home)

/** A worktree row is titled by its folder: `row.name` is its branch, which the row id is made of. */
export const rowTitle = (row: CleanupRow, home: string | undefined): string => {
  const folder = row.kind === "worktree" && row.parts.find((p) => p.kind === "worktree")
  return tildePath(folder ? folder.name : row.name, home)
}

/** The parts of a Safe row that are not safe on their own. */
export const keptParts = (row: CleanupRow): CleanupPart[] =>
  row.verdict === "safe" ? row.parts.filter((p) => p.stays) : []

export const tickable = (row: CleanupRow): boolean =>
  !row.untickable && row.parts.some((p) => !p.untickable)

export const isTicked = (row: CleanupRow, ticks: Ticks): boolean =>
  tickable(row) && (ticks[row.id] ?? row.parts.some((p) => p.ticked))

/** The rows that start ticked, or nothing while a project may still add some. */
export const safeCount = ({ projects, rows }: CleanupList): number | undefined =>
  projects.some((p) => p.state === "scanning")
    ? undefined
    : rows.filter((r) => isTicked(r, {})).length

/** A ticked row and the parts of it that a clean removes. */
export interface Picked {
  row: CleanupRow
  parts: CleanupPart[]
}

// A row with safe parts removes those and the others the Person ticked; a row
// ticked over its rule removes all it can.
export const pick = (row: CleanupRow, ticks: Ticks): Picked => {
  const anySafe = row.parts.some((p) => p.ticked)
  const parts = row.parts.filter(
    (p) => !p.untickable && (!anySafe || p.ticked || ticks[partKey(row, p)]),
  )
  return { row, parts }
}

export const cleanRequest = (picked: Picked[]): CleanupCleanRequest => ({
  rows: picked.map(({ row, parts }) => ({
    id: row.id,
    project: row.project,
    token: row.token,
    parts: parts.map(({ kind, name, token }) => ({ kind, name, token })),
  })),
})

const DAY_MS = 86_400_000

/** Whole days since the work was last touched. */
export const ageDays = (quietSince: string): number =>
  Math.max(0, Math.floor((Date.now() - Date.parse(quietSince)) / DAY_MS))
