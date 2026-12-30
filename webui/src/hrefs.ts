import { type DiffUrl, diffQuery } from "./diff/diffUrl"

export const epicHref = (address: string) => `#/e/${address}`

/** The Diff page; the query holds the project, refs, epic, narrowing and file. */
export const costsHref = (address: string) => `#/costs/${address}`
export const diffHref = (url: DiffUrl) => `#/diff?${diffQuery(url)}`

export const ticketPath = (address: string) => `/t/${address}`

export const ticketHref = (address: string) => `#${ticketPath(address)}`

export const answerPath = (address: string) => `/answer/${address}`

export const answerHref = (address: string) => `#${answerPath(address)}`

/** A Design is its map epic's canonical address (ADR 0027). */
export const designHref = (address: string) => `#/d/${address}`

/** A Design draft's page; the id is the draft's. */
export const draftHref = (id: string) => `#/drafts/${id}`

/** A chat draft's page; the id is the draft's. */
export const chatDraftHref = (id: string) => `#/chat-drafts/${id}`

/** The epic address of the open page, or "". */
export function currentAddress(pathname: string): string {
  const [, kind, ...rest] = pathname.split("/")
  const id = decodeURIComponent(rest.join("/"))
  if (kind === "d" || kind === "e" || kind === "map" || kind === "archive-map") return id
  if (kind === "t" || kind === "answer") return id.replace(/\/[^/]*$/, "")
  return ""
}

export const EPICS_HREF = "#/epics"

export const ARCHIVE_HREF = "#/archive"

/** An archived epic's read-only page; the address is the archive address. */
export const archiveHref = (address: string) => `${ARCHIVE_HREF}/${address}`

/** A Slice's own page, live or archived. */
export const sliceHref = (s: { address: string; archived?: boolean }) =>
  (s.archived ? archiveHref : epicHref)(s.address)

/** The Map page. A live and an archived map can share an address, so each side has its own. */
export const mapHref = (address: string, archived = false) =>
  `#/${archived ? "archive-map" : "map"}/${address}`

export const SCHEDULES_HREF = "#/schedules"

export const BACKLOG_HREF = "#/backlog"

export const ONE_OFFS_HREF = "#/one-offs"

export const PRESENTATIONS_HREF = "#/presentations"

export const presentationHref = (address: string) =>
  `${PRESENTATIONS_HREF}/${encodeURIComponent(address)}`

/** The Follow-ups page; `?project=` narrows it to one project. */
export const FOLLOW_UPS_HREF = "#/follow-ups"

/** The Follow-ups page with one follow-up selected (`?item=`). */
export const followUpHref = (address: string) =>
  `${FOLLOW_UPS_HREF}?item=${encodeURIComponent(address)}`

/** The Follow-ups page filtered to one project. */
export const followUpsProjectHref = (project: string) =>
  `${FOLLOW_UPS_HREF}?project=${encodeURIComponent(project)}`

export const INITIATIVES_HREF = "#/initiatives"

/** One Initiative's page; the address holds a colon, so the route takes a splat. */
export const initiativeHref = (address: string) => `${INITIATIVES_HREF}/${address}`

export const STATS_HREF = "#/stats"

export const CLEANUP_HREF = "#/cleanup"
export const TIPS_HREF = "#/tips"

export const AGENTS_HREF = "#/agents"

export const SETTINGS_HREF = "#/settings"

/** A session's label is its id. */
export const agentHref = (label: string) => `${AGENTS_HREF}/${label}`

/** A subagent's page: the one place its URL is built. `origin` is the router path its back link returns to. */
export const subagentHref = (session: string, callId: string, origin?: string) => {
  const href = `${agentHref(encodeURIComponent(session))}/subagents/${encodeURIComponent(callId)}`
  return origin ? `${href}?from=${encodeURIComponent(origin)}` : href
}

/** The origin a subagent URL's query holds. */
export const subagentOrigin = (search: string) =>
  new URLSearchParams(search).get("from") ?? undefined

// The exact paths of the chat, Design and presentation pages, the last with its slide. The origin comes from
// the URL, so nothing else is followed.
const ORIGIN_PATH = /^\/((agents|d)\/[^/?#]+|presentations\/[^/?#]+(\?n=\d+)?)$/

/** Where a first-level subagent's back link goes: the origin, else the session's chat page. */
export const backHref = (session: string, origin?: string) =>
  origin && ORIGIN_PATH.test(origin) ? `#${origin}` : agentHref(session)

/** Splits the splat of `/agents/*` (already decoded by the router) into the session id and an optional subagent call id. */
export const parseAgentSplat = (splat: string): { session: string; callId?: string } => {
  const at = splat.indexOf("/subagents/")
  if (at < 0) return { session: splat }
  const callId = splat.slice(at + "/subagents/".length)
  return callId ? { session: splat.slice(0, at), callId } : { session: splat.slice(0, at) }
}

/** The router path of a hash href. */
export const routePath = (href: string) => href.slice(1)

/** The router path of an agent's page, for navigate(). */
export const agentPath = (label: string) => routePath(agentHref(label))
