import type { FollowUpCount } from "../generated/server"

/** The Epics page card a line focuses, as route state `focus`; the card carries the same value as data-focus. */
export const followUpsFocus = (project: string) => `follow-ups:${project}`

/** The projects whose Follow-ups card shows in a workspace; no workspace means all of them. */
export const inWorkspace = (counts: FollowUpCount[], workspace?: string) =>
  workspace === undefined ? counts : counts.filter((c) => c.workspaces?.includes(workspace))

/** The badge: open follow-ups summed over the projects. */
export const badgeTotal = (counts: FollowUpCount[]) => counts.reduce((sum, c) => sum + c.open, 0)

/** The badge's number: none at zero, capped at 99+. */
export const badgeText = (total: number) => (total === 0 ? "" : total > 99 ? "99+" : String(total))

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

export interface BadgeLine {
  project: string
  /** "8 bugs · 4 ideas". */
  text: string
  /** The count pill. */
  count: number
  /** A router path for navigate(). */
  path: string
  /** Route state for navigate(). */
  state: { focus: string }
}

export function badgeLine(c: FollowUpCount): BadgeLine {
  const parts = [plural(c.bugs, "bug", "bugs"), plural(c.ideas, "idea", "ideas")]
  if (c.other > 0) parts.push(`${c.other} other`)
  return {
    project: c.project,
    text: parts.join(" · "),
    count: c.open,
    path: "/epics",
    state: { focus: followUpsFocus(c.project) },
  }
}
