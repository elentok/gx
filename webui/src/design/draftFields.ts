import type { DesignDraftLaunch } from "../generated/server"

/** The prompt and overrides a draft autosaves with its revision. */
export interface TextFields {
  idea: string
  launch?: DesignDraftLaunch
}

/** The slug and project, which have their own revision-free write. */
export interface TargetFields {
  slug: string
  project: string
}

export type Fields = TextFields & TargetFields

export const hasText = (d: Partial<Fields>) => !!(d.slug?.trim() || d.idea?.trim())

export const defaultLaunch: DesignDraftLaunch = { harness: "", model: "", effort: "" }

export const hasLaunchOverrides = (launch?: DesignDraftLaunch) =>
  !!(launch?.harness || launch?.model || launch?.effort)
