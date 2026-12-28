import { PanelFailed, PanelRunning } from "../generated/rebaseprogress"
import { MapStepCurrent, MapStepDone, ProgressDone } from "../generated/server"
import type { EpicDetail, EpicDetailRow } from "./detail"
import { modelName, type ModelLabel } from "../modelName"
import type { Tone } from "../ui/tone"
import { ticketPath } from "../hrefs"
import { tierLabel } from "../tiers"
import { epicBadge } from "../view"
import { queuedAfterWords, stoppingStatus, waitingWords } from "./waiting"

type Bucket = "done" | "running" | "asking" | "waiting" | "children" | "attention"

const BUCKETS: Record<string, Bucket> = {
  done: "done",
  cancelled: "done",
  claimed: "running",
  "needs-answer": "asking",
  "waiting-for-children": "children",
  "needs-repair": "attention",
  error: "attention",
}

// Everything else (blocked, open, draft) waits. A row waiting for children is not stuck, so it is muted.
const bucketOfStatus = (status: string): Bucket => BUCKETS[status] ?? "waiting"
const bucketOf = (row: EpicDetailRow): Bucket => bucketOfStatus(row.rendered_status)

const BUCKET_TONES: Record<Bucket, Tone> = {
  done: "done",
  running: "running",
  asking: "paused",
  waiting: "waiting",
  children: "muted",
  attention: "deadlocked",
}

export const isCancelled = (row: EpicDetailRow) => row.rendered_status === "cancelled"
export const isDoneOrCancelled = (row: EpicDetailRow) => bucketOf(row) === "done"
export const isRunning = (row: EpicDetailRow) => bucketOf(row) === "running"
export const toneOfStatus = (status: string): Tone => BUCKET_TONES[bucketOfStatus(status)]
export const toneOf = (row: EpicDetailRow): Tone =>
  isCancelled(row) ? "muted" : toneOfStatus(row.rendered_status)

export function formatDuration(seconds: number): string {
  const s = Math.round(seconds)
  if (s < 60) return `${s}s`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m}m`
  const rest = m % 60
  return rest ? `${Math.floor(m / 60)}h ${rest}m` : `${m / 60}h`
}

export const formatCost = (dollars: number) => `$${dollars.toFixed(2)}`
// Shown where the dollars would be for a Codex run.
export const NO_COST = "—"

export interface StatPart {
  text: string
  tone?: Tone
  // A toneless part that reads one step brighter than the line (the Design step, "Publishing tickets").
  bright?: boolean
}

const STATE_TONES: Record<NonNullable<EpicDetail["state"]>, Tone> = {
  running: "running",
  merging: "running",
  finished: "done",
  paused: "paused",
  waiting: "waiting",
  // Not "waiting": the theme's waiting tone is the Needs you amber, and an epic that waits on another epic needs no one.
  "waiting-on-epic": "muted",
  "awaiting-merge": "waiting",
  "awaiting-pr": "waiting",
  "writing-pr-text": "running",
  "opening-pr": "running",
  "fixing-ci": "running",
  "pr-open": "waiting",
}

// The panel also outlives the run, so its state says whether the rebase is going on.
export const runningRebase = (d: EpicDetail) =>
  d.rebase_panel?.state === PanelRunning ? d.rebase_panel : undefined

export const failedRebase = (d: EpicDetail) =>
  d.rebase_panel?.state === PanelFailed ? d.rebase_panel : undefined

// A draft Slice epic is still being published into; a Waiting epic that holds no queue item is not waiting for a slot.
function statePart(d: EpicDetail): StatPart | undefined {
  // The rebase pauses the epic, so its status replaces "Paused".
  const rebase = runningRebase(d)
  if (rebase?.status) return { text: rebase.status, tone: "waiting" }
  const failed = failedRebase(d)
  if (failed?.status) return { text: failed.status, tone: "paused" }
  if (!d.state) return undefined
  // The server's list decides; a question on a running ticket does not hide it.
  if (d.stopping?.length) return { text: stoppingStatus(d.stopping), tone: "waiting" }
  // A queued Slice of a split moves on its own, but the Person put it in the queue and should see that.
  if (d.state === "waiting-on-epic" && d.queued && d.slice_place)
    return { text: queuedAfterWords(d.blockers ?? []), tone: "waiting" }
  return { text: statePartText(d, d.state), tone: STATE_TONES[d.state] }
}

function statePartText(d: EpicDetail, state: NonNullable<EpicDetail["state"]>): string {
  if (state === "waiting-on-epic") return waitingWords(d.blockers ?? [])
  // The server owns the wording of a removed finished epic and of the PR text stages (waiting and
  // writing share one state), so card and page agree.
  if ((d.removed || state === "writing-pr-text") && d.status_words) return d.status_words
  return state === "waiting" && !d.queued ? "Not queued" : epicBadge(state)
}

// A running epic's clock counts up, so it reads plain; every other one reads "took".
export function loopStatParts(d: EpicDetail): StatPart[] {
  if (d.draft && d.slice_of) {
    const n = d.rows.filter((r) => !isCancelled(r)).length
    return [
      { text: "Publishing tickets", bright: true },
      n > 0 ? { text: `${n} ${n === 1 ? "ticket" : "tickets"} so far` } : undefined,
    ].filter((p): p is StatPart => !!p)
  }
  const wall =
    d.wall_clock === undefined || runningRebase(d)
      ? undefined
      : `${d.state === "running" ? "" : "took "}${formatDuration(d.wall_clock)}`
  return [
    statePart(d),
    wall && { text: wall },
    { text: formatCost(d.cost_total) },
    { text: `${formatDuration(d.agent_time)} agent time` },
  ].filter((p): p is StatPart => !!p && p.text !== "")
}

// The Design's time: the rows' claim-to-close seconds, plus the claimed row's time so far only while a session
// is live. Undefined when no row has a time.
export function designTime(d: EpicDetail, live: boolean, now: number): number | undefined {
  const times = d.rows.map((r) =>
    isRunning(r)
      ? live && r.claimed_at
        ? Math.max(0, (now - Date.parse(r.claimed_at)) / 1000)
        : undefined
      : r.elapsed,
  )
  const known = times.filter((t): t is number => t !== undefined)
  return known.length ? known.reduce((a, b) => a + b, 0) : undefined
}

export function designStatParts(d: EpicDetail, live: boolean, now: number): StatPart[] {
  const steps = d.steps ?? []
  const doneStep = steps.find((s) => s.step === ProgressDone)
  const label = (
    doneStep?.state === MapStepDone ? doneStep : steps.find((s) => s.state === MapStepCurrent)
  )?.label
  const time = designTime(d, live, now)
  return [
    label ? { text: label, bright: true } : undefined,
    time === undefined ? undefined : { text: formatDuration(time) },
    d.stats.cost === undefined ? undefined : { text: formatCost(d.stats.cost) },
  ].filter((p): p is StatPart => !!p)
}

export const idOf = (address: string) => address.slice(address.lastIndexOf("/") + 1)

// A running row counts up from claimed_at; every other row shows the elapsed time the server sent.
function elapsedOf(row: EpicDetailRow, now: number): number | undefined {
  if (bucketOf(row) === "running" && row.claimed_at) {
    return Math.max(0, (now - Date.parse(row.claimed_at)) / 1000)
  }
  return row.elapsed
}

// Blockers are the row's own-epic ticket numbers, so the ids print as they came.
// Past three blockers the rest fold into "+ N more", so the meta stays short beside the title.
const shownBlockers = 3
function blockerNote(blockers: string[]): string {
  if (blockers.length > shownBlockers) {
    return `after ${blockers.slice(0, shownBlockers).join(", ")} + ${blockers.length - shownBlockers} more`
  }
  const head = blockers.slice(0, -1).join(", ")
  return `after ${head ? `${head} and ` : ""}${blockers[blockers.length - 1]}`
}

export interface RowContext {
  detail: EpicDetail
  now: number
  designLive: boolean
}

export const rowContext = (detail: EpicDetail, now: number, designLive = false): RowContext => ({
  detail,
  now,
  designLive,
})

const joinDot = (...parts: (string | undefined)[]) =>
  parts.filter((p): p is string => p !== undefined && p !== "").join(" · ")

// A map epic's rows carry the status only, so only a loop epic has elapsed time and cost to show.
function elapsedAndCost(
  row: EpicDetailRow,
  elapsed: number | undefined,
  ctx: RowContext,
): (string | undefined)[] {
  if (ctx.detail.kind === "map") return []
  // Codex has no dollar cost: the dash stands in for it, even though a Codex ticket's cost holds its Claude part.
  const noDollars = row.had_codex || (isRunning(row) && row.harness === "codex")
  const cost = noDollars ? NO_COST : row.cost === undefined ? undefined : formatCost(row.cost)
  return [elapsed === undefined ? undefined : formatDuration(elapsed), cost]
}

export type CardLook =
  | { kind: "link" }
  | { kind: "note"; text?: string; answerPath?: string; reviewLink?: string; fix?: boolean }

// An asking, mock review or needs-repair card stays expanded: a second row under the line holds its question
// and an Answer button, or a review or fix button. Every other card is one link to its ticket.
export function cardLook(row: EpicDetailRow): CardLook {
  if (row.needs_answer)
    return { kind: "note", text: row.question, answerPath: ticketPath(row.address) }
  if (row.review_link) return { kind: "note", text: row.reason, reviewLink: row.review_link }
  if (row.rendered_status === "needs-repair") return { kind: "note", fix: true }
  return { kind: "link" }
}

const isUpcoming = (row: EpicDetailRow) =>
  row.rendered_status === "open" || row.rendered_status === "blocked"

export const isNotStarted = (row: EpicDetailRow) =>
  isUpcoming(row) || row.rendered_status === "draft"

// An upcoming row with blockers reads "after NN" with no status word; an open row with none is "ready".
function stateOf(row: EpicDetailRow): { word?: string; after?: string } {
  const after = row.blockers?.length ? blockerNote(row.blockers) : undefined
  const status = row.rendered_status
  if (isUpcoming(row) && after) return { after }
  if (status === "open") return { word: "ready" }
  if (isRunning(row)) return { word: "running", after }
  return { word: status, after }
}

const isAsking = (row: EpicDetailRow) => !!row.needs_answer || bucketOf(row) === "asking"

// A Design row counts up only while a design session runs; its other rows carry no time or cost.
function designMeta(row: EpicDetailRow, ctx: RowContext): string {
  const { word, after } = stateOf(row)
  const time = isRunning(row) && ctx.designLive ? elapsedOf(row, ctx.now) : undefined
  return joinDot(row.type, word ?? after, time === undefined ? undefined : formatDuration(time))
}

// The dim meta text of a card. A done or upcoming row says little; any other live row reads state word,
// pause reason, elapsed time, cost, then the blockers.
export function cardMeta(row: EpicDetailRow, ctx: RowContext): string {
  if (row.rebase_label) return row.rebase_label
  if (isAsking(row)) return "needs answer"
  if (isCancelled(row)) return "cancelled"
  if (isDoneOrCancelled(row)) return doneMeta(row, ctx)
  if (ctx.detail.kind === "map") return designMeta(row, ctx)
  const { word, after } = stateOf(row)
  // A ticket that went back to open keeps its old time and cost, which would read as progress.
  if (isUpcoming(row)) return joinDot(word, after)
  return joinDot(word, row.reason, ...elapsedAndCost(row, elapsedOf(row, ctx.now), ctx), after)
}

// A done Design row shows its claim-to-close time only, and nothing under a minute.
const designDoneTime = (row: EpicDetailRow) =>
  row.elapsed !== undefined && row.elapsed >= 60 ? formatDuration(row.elapsed) : undefined

export type RowChips = {
  harness: string
  tierLabel: string
  model: ModelLabel
  effort: string
  note: string
}

// What a loop row shows after its title: a running row its harness, tier and model; a waiting row the
// server's note (and its harness when it has one). Any other row, and a map row, shows nothing.
export function rowChips(row: EpicDetailRow): RowChips | undefined {
  if (isRunning(row)) {
    if (!row.harness) return undefined
    return {
      harness: row.harness,
      tierLabel: tierLabel(row.tier),
      model: modelName(row.model ?? "", row.harness),
      effort: row.effort ?? "",
      note: "",
    }
  }
  // "follows default" is the common case, so it is not worth a line on the card.
  if (bucketOf(row) !== "waiting" || !row.harness_note || row.harness_note === "follows default")
    return undefined
  return {
    harness: row.harness ?? "",
    tierLabel: "",
    model: modelName(""),
    effort: "",
    note: row.harness_note,
  }
}

// A done row's dim meta: elapsed time, then cost for a loop row.
function doneMeta(row: EpicDetailRow, ctx: RowContext): string {
  if (ctx.detail.kind === "map") return designDoneTime(row) ?? ""
  return joinDot(...elapsedAndCost(row, row.elapsed, ctx))
}

export const MAX_INDENT = 2

/** The left margin of a list item at this indent. */
export const indentMargin = (indent: number, wide: boolean) => `${indent * (wide ? 28 : 20)}px`
