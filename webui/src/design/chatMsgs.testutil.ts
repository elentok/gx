import type { SessionChatMessage, SessionChatResponse } from "../generated/server"

export const msg = (id: string, over: Partial<SessionChatMessage>): SessionChatMessage => ({
  id,
  role: "agent",
  kind: "text",
  text: "",
  at: new Date().toISOString(),
  ...over,
})

export const chatOf = (messages: SessionChatMessage[]): SessionChatResponse => ({
  conversation_id: "c1",
  messages,
  questions: [],
  links: [],
})
