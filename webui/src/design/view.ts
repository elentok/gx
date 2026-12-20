import type { SessionInfo } from "../generated/server"

/** A Design's session sits on a ticket of its map epic, or on the epic itself before Chart makes the map. */
export const designOf = (s: SessionInfo) =>
  s.design && s.ticket ? s.ticket.split("/")[0] : undefined

/** A Triage's session is linked to its project by flow, not by a ticket. */
export const isTriage = (s: SessionInfo) => s.flow === "triage"

const byNewest = (a: SessionInfo, b: SessionInfo) =>
  Date.parse(b.status_changed_at) - Date.parse(a.status_changed_at)

const byNewestRun = (a: SessionInfo, b: SessionInfo) =>
  Date.parse(b.run_started_at) - Date.parse(a.run_started_at)

/** A Design's live sessions, latest run start first: the order designs/open picks by (server/designs.go). */
// promptable mirrors the server's SessionStatus.Promptable: Idle, or a finished turn that left a
// background task running.
export const promptable = (s: SessionInfo) =>
  s.status.state === "idle" || (s.status.state === "working" && !!s.status.background)

/** Send next is offered while the agent cannot take text: Working with no background work, or Blocked. Not for a Queue agent. */
export const canSendNext = (s: SessionInfo) =>
  ((s.status.state === "working" && !s.status.background) || s.status.state === "blocked") &&
  !s.queue

/** The Next prompt the strip shows: none for a Queue agent, and held while Exited, which cannot send. */
export const nextOf = (s: SessionInfo) =>
  s.queue || !s.next ? undefined : { ...s.next, held: s.next.held || s.status.state === "exited" }

export const liveSessions = (address: string, sessions: SessionInfo[]) =>
  sessions.filter((s) => designOf(s) === address && s.status.state !== "exited").sort(byNewestRun)

/** The session that drives a Design: the newest live one, else the newest Exited one. */
export const designSession = (address: string, sessions: SessionInfo[]): SessionInfo | undefined =>
  liveSessions(address, sessions)[0] ??
  sessions.filter((s) => designOf(s) === address).sort(byNewest)[0]

/** Whether the Design has any session, live or Exited. Removed sessions are not in the list. */
export const hasDesignSession = (address: string, sessions: SessionInfo[]) =>
  sessions.some((s) => designOf(s) === address)

const onFlow = (flow: string, key: string) => (s: SessionInfo) =>
  s.flow === flow && s.flow_key === key

/** A stepped flow's live sessions by flow and key (a Triage has no ticket), latest run start first. */
export const liveFlowSessions = (
  flow: string,
  key: string,
  sessions: SessionInfo[],
): SessionInfo[] =>
  sessions.filter((s) => onFlow(flow, key)(s) && s.status.state !== "exited").sort(byNewestRun)

/** A stepped session by flow and key: the newest live one, else the newest Exited one. */
export const flowSession = (
  flow: string,
  key: string,
  sessions: SessionInfo[],
): SessionInfo | undefined =>
  liveFlowSessions(flow, key, sessions)[0] ?? sessions.filter(onFlow(flow, key)).sort(byNewest)[0]
