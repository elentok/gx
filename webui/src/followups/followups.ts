import { apiFetch } from "../apiFetch"
import { formatDuration } from "../epic/rows"
import {
  FollowUpOutcomeBacklog,
  FollowUpOutcomeDuplicate,
  FollowUpOutcomeFixed,
  FollowUpOutcomeNotWorthIt,
  FollowUpOutcomeObsolete,
  FollowUpOutcomeReady,
  FollowUpStateAsking,
  FollowUpStateFailed,
  FollowUpStateJudging,
  FollowUpStateWaiting,
  type FollowUpList,
  type FollowUpOutcome,
  FollowUpPaceCauseFiveHourMark,
  FollowUpPaceCauseHourlyLimit,
  FollowUpPaceCauseWeeklyMark,
  FollowUpPaceCauseSpendMark,
  type FollowUpPaceCause,
  type FollowUpResult,
  type FollowUpRow,
} from "../generated/followuplist"
import type { Tone } from "../ui/tone"
import { exactTime } from "../usage/format"

/** `query` is the project picks and the text filter as a URL query; "" selects everything. */
export type FetchFollowUps = (limit: number, query: string) => Promise<FollowUpList>

export const fetchFollowUps: FetchFollowUps = async (limit, query) => {
  const res = await apiFetch(`/v1/follow-ups?limit=${limit}${query && `&${query}`}`)
  if (!res.ok) throw new Error(`follow-ups: HTTP ${res.status}`)
  return res.json()
}

export type GroupKey = "asking" | "failed" | "judging" | "waiting" | "results"

/** One list row of any group; a result carries its own fields. */
export type Item =
  | { group: Exclude<GroupKey, "results">; row: FollowUpRow }
  | { group: "results"; result: FollowUpResult }

export const itemAddress = (item: Item) =>
  (item.group === "results" ? item.result : item.row).address

export const GROUPS: { key: GroupKey; label: string; tone: Tone }[] = [
  { key: "asking", label: "Needs you", tone: "waiting" },
  { key: "failed", label: "Failed", tone: "paused" },
  { key: "judging", label: "Judging", tone: "running" },
  { key: "waiting", label: "Waiting", tone: "muted" },
  { key: "results", label: "Results", tone: "done" },
]

/** The non-empty groups in display order. */
export function groupsOf(
  list: FollowUpList,
): { key: GroupKey; label: string; tone: Tone; items: Item[] }[] {
  // The server can send null for an empty group.
  const open = (key: Exclude<GroupKey, "results">): Item[] =>
    (list[key] ?? []).map((row) => ({ group: key, row }))
  return GROUPS.map((g) => ({
    ...g,
    items:
      g.key === "results"
        ? (list.results ?? []).map((result) => ({ group: "results" as const, result }))
        : open(g.key),
  })).filter((g) => g.items.length > 0)
}

/** "2 questions · 1 failed · 5 in progress"; a zero part is left out. */
export function headerLine(list: FollowUpList): string {
  const parts = [
    list.questions && `${list.questions} ${list.questions === 1 ? "question" : "questions"}`,
    list.failures && `${list.failures} failed`,
    list.in_progress && `${list.in_progress} in progress`,
  ].filter(Boolean)
  return parts.length ? parts.join(" · ") : "Nothing open"
}

const OUTCOME_LABELS: Record<FollowUpOutcome, string> = {
  [FollowUpOutcomeReady]: "Ready",
  [FollowUpOutcomeBacklog]: "Backlog",
  [FollowUpOutcomeFixed]: "Fixed",
  [FollowUpOutcomeDuplicate]: "Duplicate",
  [FollowUpOutcomeObsolete]: "Obsolete",
  [FollowUpOutcomeNotWorthIt]: "Not worth it",
}
export const outcomeLabel = (o: FollowUpOutcome) => OUTCOME_LABELS[o]

/** What a result row's second line starts with. */
const OUTCOME_PHRASES: Record<FollowUpOutcome, string> = {
  [FollowUpOutcomeReady]: "Ready",
  [FollowUpOutcomeBacklog]: "In a backlog",
  [FollowUpOutcomeFixed]: "Closed as fixed",
  [FollowUpOutcomeDuplicate]: "Closed as duplicate",
  [FollowUpOutcomeObsolete]: "Closed as obsolete",
  [FollowUpOutcomeNotWorthIt]: "Closed as not worth it",
}

const seconds = (at: string | undefined, now: number) =>
  at ? Math.max(0, (now - Date.parse(at)) / 1000) : undefined

const ago = (at: string | undefined, now: number) => {
  const s = seconds(at, now)
  return s === undefined ? "" : `${formatDuration(s)} ago`
}

const join = (...parts: string[]) => parts.filter(Boolean).join(" · ")

/** What an open row's time reads, such as "asked 6m ago"; a judging row reads its running time. */
export function sinceText(row: FollowUpRow, now: number): string {
  const s = seconds(row.since, now)
  if (s === undefined) return ""
  switch (row.state) {
    case FollowUpStateAsking:
      return `asked ${ago(row.since, now)}`
    case FollowUpStateFailed:
      return `failed ${ago(row.since, now)}`
    case FollowUpStateJudging:
      return formatDuration(s)
    case FollowUpStateWaiting:
      return `filed ${ago(row.since, now)}`
  }
}

const PACE_CAUSES: Record<FollowUpPaceCause, string> = {
  [FollowUpPaceCauseHourlyLimit]: "the hourly limit",
  [FollowUpPaceCauseFiveHourMark]: "the 5-hour mark",
  [FollowUpPaceCauseWeeklyMark]: "the weekly mark",
  [FollowUpPaceCauseSpendMark]: "the spend mark",
}

const clockFormat = new Intl.DateTimeFormat("en-US", {
  hour: "2-digit",
  minute: "2-digit",
  hourCycle: "h23",
})

/** Why the Judge pace holds a row and until when; the row and the card put "waits" before it. */
export function paceWait(row: FollowUpRow, now: number): string | undefined {
  if (!row.pace_cause || !row.next_start) return undefined
  const at = new Date(row.next_start)
  const today = at.toDateString() === new Date(now).toDateString()
  const time = today ? clockFormat.format(at) : exactTime(at.getTime() / 1000)
  return `for ${PACE_CAUSES[row.pace_cause]} · next start ${time}`
}

/** The list row's second line. */
export function secondLine(item: Item, now: number): string {
  if (item.group === "results") {
    const r = item.result
    return join(OUTCOME_PHRASES[r.outcome], r.project, ago(r.at, now))
  }
  const { row } = item
  if (row.state === FollowUpStateWaiting && row.waiting_on?.length) {
    return join(row.project, `waits for ${row.waiting_on.join(", ")}`)
  }
  const paced = paceWait(row, now)
  if (paced) return join(row.project, `waits ${paced}`)
  return join(row.project, sinceText(row, now))
}

/** The detail's top line: "gx · follow-up 1052 · asked 6m ago". */
export function metaLine(item: Item, now: number): string {
  const r = item.group === "results" ? item.result : item.row
  const id = r.address.slice(r.address.lastIndexOf("/") + 1)
  const when =
    item.group === "results"
      ? ago(item.result.at, now)
      : item.row.state === FollowUpStateJudging
        ? `judging for ${sinceText(item.row, now)}`
        : sinceText(item.row, now)
  return join(r.project, `follow-up ${id}`, when)
}

/** The state chip's text and tone. */
export function chipOf(item: Item): { label: string; tone: Tone } {
  if (item.group === "results")
    return { label: OUTCOME_PHRASES[item.result.outcome], tone: "muted" }
  const g = GROUPS.find((x) => x.key === item.group)!
  return { label: g.label, tone: g.tone }
}

/** The gavel's tone: asking waiting, failed paused, judging running, the rest muted. */
export const gavelTone = (item: Item): Tone =>
  item.group === "asking"
    ? "waiting"
    : item.group === "failed"
      ? "paused"
      : item.group === "judging"
        ? "running"
        : "muted"
