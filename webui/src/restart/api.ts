import { apiFetch } from "../apiFetch"
import { postJson } from "../design/open"
import type { RestartBlockers } from "../generated/ops"
import type {
  DevBuildCancelResult,
  DevBuildStartResult,
  DevBuildStatus,
  RestartCheckReport,
  RestartRequest,
  RestartResult,
  RetryMigrationRequest,
  RetryMigrationResult,
} from "../generated/server"

export type FetchRestartCheck = () => Promise<RestartCheckReport>
export type FetchRestartBlockers = () => Promise<RestartBlockers>
export type PostRestart = (body: RestartRequest) => Promise<RestartResult>
export type RetryMigration = (body: RetryMigrationRequest) => Promise<RetryMigrationResult>

export type FetchDevBuild = () => Promise<DevBuildStatus>
export type PostDevBuildStart = () => Promise<DevBuildStartResult>

export type PostDevBuildCancel = () => Promise<DevBuildCancelResult>

export const postRetryMigration: RetryMigration = postJson("/v1/projects/retry-migration")

const startDevBuild = postJson<DevBuildStartResult>("/v1/dev-build/start")
export const postDevBuildStart: PostDevBuildStart = () => startDevBuild({})

const cancelDevBuild = postJson<DevBuildCancelResult>("/v1/dev-build/cancel")
export const postDevBuildCancel: PostDevBuildCancel = () => cancelDevBuild({})

const getJson = async (path: string, init?: RequestInit) => {
  const res = await apiFetch(path, init)
  if (!res.ok) throw new Error((await res.text().catch(() => "")).trim() || `HTTP ${res.status}`)
  return res.json()
}

// The browser's cache lock would queue a new check behind an older one that is still out.
export const fetchRestartCheck: FetchRestartCheck = () =>
  getJson("/v1/restart/check", { cache: "no-store" })

export const fetchDevBuild: FetchDevBuild = () => getJson("/v1/dev-build")

export const fetchRestartBlockers: FetchRestartBlockers = () =>
  getJson("/v1/restart/blockers", { cache: "no-store" })

export const postRestart: PostRestart = async (body) => {
  const res = await apiFetch("/v1/restart", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  })
  if (!res.ok) throw new Error((await res.text().catch(() => "")).trim() || `HTTP ${res.status}`)
  return res.json()
}
