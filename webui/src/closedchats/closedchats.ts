import { apiFetch } from "../apiFetch"
import type { Chat } from "../generated/closedchat"
import type { SessionChatResponse } from "../generated/server"

export type FetchClosedChats = (q: string) => Promise<Chat[]>

export const fetchClosedChats: FetchClosedChats = async (q) => {
  const res = await apiFetch(`/v1/sessions/closed?${new URLSearchParams({ q })}`)
  if (!res.ok) throw new Error(`closed chats: HTTP ${res.status}`)
  return res.json()
}

/** One closed chat's list row and its whole transcript. */
export async function fetchClosedChat(
  id: string,
): Promise<{ chat: Chat; transcript: SessionChatResponse }> {
  const [chats, res] = await Promise.all([
    fetchClosedChats(""),
    apiFetch(`/v1/sessions/closed/transcript?${new URLSearchParams({ chat: id })}`),
  ])
  const chat = chats.find((c) => c.id === id)
  if (!chat || !res.ok) throw new Error(`closed chat: HTTP ${res.status}`)
  return { chat, transcript: await res.json() }
}

export const harnessName = (chat: Chat) => (chat.harness === "codex" ? "Codex" : "Claude")

const relative = new Intl.RelativeTimeFormat("en", { numeric: "auto" })

export function ago(at: string): string {
  const minutes = Math.round((Date.now() - Date.parse(at)) / 60_000)
  if (minutes < 60) return relative.format(-minutes, "minute")
  if (minutes < 60 * 24) return relative.format(-Math.round(minutes / 60), "hour")
  const days = Math.round(minutes / (60 * 24))
  return days < 7 ? relative.format(-days, "day") : relative.format(-Math.round(days / 7), "week")
}
