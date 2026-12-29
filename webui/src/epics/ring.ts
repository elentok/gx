import {
  CardKindDesign,
  CardKindFollowUps,
  CardKindImplementation,
  CardKindOneOff,
  EpicListFinished,
  EpicListReady,
  SectionNeedsYou,
  SectionReadyToQueue,
  WorkKindDesign,
  type EpicListRow,
} from "../generated/server"
import type { Kind, Tone } from "../ui/tone"

/**
 * A loop epic the person can queue now, drawn blue. A held one is in On hold, one waiting on
 * another epic says so, and a Design still branching works on the joined card.
 */
export const isReadyToQueue = (row: EpicListRow) =>
  row.state === EpicListReady &&
  row.section === SectionReadyToQueue &&
  !row.waiting_on_epic &&
  !row.working

export const RING_KIND: Record<EpicListRow["card_kind"] & string, Kind> = {
  [CardKindDesign]: "design",
  [CardKindImplementation]: "implementation",
  [CardKindOneOff]: "oneoff",
  [CardKindFollowUps]: "followups",
}

const PILL_TONE: Record<string, Tone> = {
  Question: "waiting",
  "Needs you": "waiting",
  Permission: "waiting",
  Paused: "paused",
  "Mock review": "paused",
  Stopped: "paused",
  Deadlocked: "deadlocked",
  "Merge blocked": "deadlocked",
  "Awaiting merge": "done",
}

/** A PR with every check green waits for a person on GitHub; the server sends it in the implementing section. */
export const isReadyForReview = (row: EpicListRow) =>
  !!row.pr && row.status_words === "Ready for review"

export const READY_FOR_REVIEW_REASON = "Waiting for you to merge the PR on GitHub."

export const needsYouTone = (row: EpicListRow): Tone => PILL_TONE[row.state_pill ?? ""] ?? "waiting"

/** A removed epic that finished waits in Needs you with no pill: a plain card with a muted ring. */
export const isRemovedDone = (row: EpicListRow) =>
  row.section === SectionNeedsYou && !!row.removed && !row.state_pill

/** The Follow-ups "Needs you" pill is amber; the card is otherwise running. */
export const followUpsTone = (row: EpicListRow): Tone =>
  row.state_pill === "Needs you" ? "waiting" : "running"

/** The colour token of a card's status words. */
export function statusTone(row: EpicListRow): string {
  if (row.rebase_state === "failed") return "tone.paused.fg"
  if (row.rebase_state || isStopping(row)) return "tone.waiting.fg"
  if (isReadyForReview(row)) return "tone.done.fg"
  if (isRemovedDone(row)) return "tone.waiting.fg"
  if (row.pr && row.section !== SectionNeedsYou) return "kind.design.fg"
  if (isReadyToQueue(row)) return "tone.running.fg"
  return `kind.${RING_KIND[row.card_kind ?? CardKindImplementation]}.fg`
}

export function ringTone(row: EpicListRow): Tone {
  // The mock draws the same teal ring in every state; only the pill and border turn amber.
  if (row.card_kind === CardKindFollowUps && row.state_pill) return "running"
  if (isRemovedDone(row)) return "muted"
  if (row.rebase_state === "failed") return "paused"
  if (row.section === SectionNeedsYou) return needsYouTone(row)
  if (row.state === EpicListFinished || isReadyForReview(row)) return "done"
  return isLive(row) ? "running" : "muted"
}

/**
 * The mock draws a Follow-ups card's arc teal (the implementation colour) at Write and Done too.
 * A working Design is purple; the kind comes from the row's work_kind, never from card_kind,
 * because the joined card at Branch is "implementation" while the Design still works.
 */
export const DESIGN_ARC = "kind.design.fg"

/** The arc of a Design ring that is live and running; the one place the purple rule lives. */
export const designArc = (live: boolean, tone: Tone): string | undefined =>
  live && tone === "running" ? DESIGN_ARC : undefined

export const ringArc = (row: EpicListRow): string | undefined => {
  if (row.card_kind === CardKindFollowUps && ringTone(row) !== "muted")
    return "kind.implementation.fg"
  if (row.work_kind === WorkKindDesign) return designArc(isLive(row), ringTone(row))
  return undefined
}

/** A Design at Create tickets has no fraction yet; the server sends its bare working word. */
export const hasNoFractionYet = (row: EpicListRow) =>
  row.card_kind === CardKindDesign && !!row.working && row.working_word === "Creating tickets"

/** The card decides no rule: the epic is stopping exactly when the server lists running tickets. */
export const isStopping = (row: EpicListRow) => !!row.stopping?.length

export const isLive = (row: EpicListRow) => !!row.working && !isStopping(row)

export const ringProgress = (row: EpicListRow) =>
  (row.ring_progress ?? (row.total ? (row.done / row.total) * 100 : 0)) / 100
