import type { EpicDetail } from "../epic/detail"
import type { EpicDetailRow, MapStep } from "../generated/server"

// The generated file is imported for types only: its tygo constants are not runtime values.
export const RESOLVE_TICKETS = "resolve-tickets"
const CREATE_TICKETS = "create-tickets"
const DONE = "done"

export type Flow = "design" | "chat"

/** What the step line, Progress tree, steps sheet and Continue read: one shape for every stepped flow. */
export interface SteppedModel {
  flow: Flow
  /** A Design's map address, or a chat's session id. */
  key: string
  steps: MapStep[]
  /** 0 to 100. */
  ringPercent: number
  done: boolean
  current?: MapStep
  /** Continue's subtitle: the next ticket while tickets resolve, else the current step. */
  nextTitle?: string
  /** The map's tickets while Resolve tickets is the current step (Design only); else empty. */
  tickets: EpicDetailRow[]
  /** A line under a step of the Progress tree, keyed by step. */
  notes?: Record<string, string>
}

const creatingTickets = (detail: EpicDetail) =>
  detail.steps?.find((s) => s.state === "current")?.step === CREATE_TICKETS

/** The writers' progress, which the page shows only while Create tickets is the current step. */
export function writingOf(detail: EpicDetail) {
  return creatingTickets(detail) ? detail.ticket_writing : undefined
}

/**
 * Whether the map's tickets are neither drafted nor published at Create tickets. The page also
 * needs a live session and no countdown before it calls this planning.
 */
export const awaitsPlan = (detail: EpicDetail) =>
  creatingTickets(detail) && !detail.ticket_writing && !detail.slices?.length

export const PLANNING_TICKETS = "Planning tickets"

type WritingCounts = { written: number; published: number; total: number }

export const allPublished = ({ published, total }: WritingCounts) =>
  total > 0 && published === total

/** A partial publish keeps the written words: published tickets count as written. */
export const writtenLine = (writing: WritingCounts) =>
  allPublished(writing)
    ? `${writing.published} of ${writing.total} published`
    : `${writing.written} of ${writing.total} written`

/** A Design's model from its map's epic detail. A detail from an older server has no steps. */
export function designModel(detail: EpicDetail, planning = false): SteppedModel {
  const steps = detail.steps ?? []
  const current = steps.find((s) => s.state === "current")
  const resolving = current?.step === RESOLVE_TICKETS
  const writing = writingOf(detail)
  const noteText = planning ? PLANNING_TICKETS : writing && writtenLine(writing)
  return {
    flow: "design",
    key: detail.address,
    steps,
    ringPercent: detail.ring_progress ?? 0,
    done: steps.some((s) => s.step === DONE && s.state === "done"),
    current,
    nextTitle: (resolving && detail.rows.find((r) => r.current)?.title) || current?.label,
    tickets: resolving ? detail.rows : [],
    notes: noteText ? { [CREATE_TICKETS]: noteText } : undefined,
  }
}
