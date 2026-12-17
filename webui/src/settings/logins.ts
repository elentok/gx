import { signOut } from "../apiFetch"
import { postJSON } from "../auth/http"
import { formatAge } from "../epics/cardTime"
import type { WebBlockedEntry, WebLoginEntry, WebLoginList } from "../generated/ops"
import type { Refusable } from "../useWrite"

export type { WebBlockedEntry, WebLoginEntry }

/** "TLS 1.3 · X25519MLKEM768"; undefined unless the server sent both. */
export const tlsText = (login: Pick<WebLoginEntry, "tls_version" | "tls_group">) =>
  login.tls_version && login.tls_group ? `${login.tls_version} · ${login.tls_group}` : undefined

/** "Versions: TLS 1.2 · Groups: X25519"; undefined when the row offered neither. */
export const offeredText = (r: Pick<WebBlockedEntry, "versions" | "groups">) =>
  [
    r.versions?.length ? `Versions: ${r.versions.join(", ")}` : "",
    r.groups?.length ? `Groups: ${r.groups.join(", ")}` : "",
  ]
    .filter(Boolean)
    .join(" · ") || undefined

export const blockedTimeText = (time: string, now: number) => {
  const age = formatAge(now - Date.parse(time))
  return age === "<1m" ? "Now" : `${age} ago`
}

export type FetchLogins = () => Promise<WebLoginEntry[]>

export const fetchLogins: FetchLogins = async () =>
  (await postJSON<WebLoginList>("/v1/web/logins")).logins

export type FetchLoginsPage = () => Promise<{ logins: WebLoginEntry[]; blocked: WebBlockedEntry[] }>

/** The logins and the blocked rows from one request, so both always agree. */
export const fetchLoginsPage: FetchLoginsPage = async () => {
  const list = await postJSON<WebLoginList>("/v1/web/logins")
  return { logins: list.logins, blocked: list.blocked ?? [] }
}

export type LoginWrite = (id: string, name?: string) => Promise<Refusable>

export const renameLogin: LoginWrite = (id, name) => postJSON("/v1/web/logins/rename", { id, name })

export const revokeLogin: LoginWrite = (id) => postJSON("/v1/web/logins/revoke", { id })

/** Deletes only that login's push subscription; the login stays. */
export const removeLoginPush: LoginWrite = (id) => postJSON("/v1/web/push/remove", { login_id: id })

/** Ends this browser's login on the server, then signs the page out, whatever the server answered. */
export async function signOutThisDevice(): Promise<void> {
  try {
    await postJSON("/v1/web/auth/sign-out")
  } finally {
    signOut()
  }
}

const DAY = 24 * 60 * 60 * 1000
// Matches webLoginIdleLimit on the server.
const IDLE_LIMIT_DAYS = 90
const WARN_BELOW_DAYS = 30

/** Whole days until the login ends unless used, only when under 30 are left. */
export function endsInDays(lastUsed: string, now: number): number | undefined {
  const t = Date.parse(lastUsed)
  if (Number.isNaN(t)) return undefined
  const left = IDLE_LIMIT_DAYS * DAY - (now - t)
  return left < WARN_BELOW_DAYS * DAY ? Math.max(0, Math.ceil(left / DAY)) : undefined
}

/** "Now · 192.168.1.23", "2h ago · 100.101.12.4"; the IP is left out when unknown. */
export function lastSeenText(
  login: Pick<WebLoginEntry, "last_used" | "last_ip">,
  now: number,
): string {
  const age = formatAge(now - Date.parse(login.last_used))
  return [age === "<1m" ? "Now" : `${age} ago`, login.last_ip].filter(Boolean).join(" · ")
}
