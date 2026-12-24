import type { SessionInfo, SessionPromptRequest } from "../generated/server"
import { ReasonStale } from "../ticket/answer"
import { useWrite } from "../useWrite"
import { postPrompt, type PostPrompt } from "./prompt"
import { switchRunning } from "../page/design/modelSwitch"
import { canSendNext, promptable } from "./view"

/** The send call both composers share: one guarded prompt post that refetches the chat when the conversation moved. */
export function usePromptSend({
  session,
  lastMessage,
  connected,
  post = postPrompt,
  onStale,
  toastRefusal,
}: {
  session: SessionInfo
  /** The id of the last chat message the page saw. */
  lastMessage?: string
  connected: boolean
  post?: PostPrompt
  onStale?: () => void
  /** Whether a refusal also toasts; off, it shows inline only. */
  toastRefusal: boolean
}) {
  const { run: write, pending, refusal, error } = useWrite({ toastRefusal })
  // A rollback runs from Idle or Blocked, so the status alone cannot say the agent is not ready.
  const enabled = connected && promptable(session) && !switchRunning(session) && !pending
  // Send next only while a turn runs; the server keeps it for the Idle edge.
  const nextEnabled = connected && canSendNext(session) && !pending
  const post1 = (body: Partial<SessionPromptRequest>, onSent?: () => void) =>
    write(
      async () => {
        const res = await post({ id: session.id, text: "", ...body })
        if (res.refused && res.reason === ReasonStale) onStale?.()
        return res
      },
      { onDone: onSent },
    )
  const send = (body: Partial<SessionPromptRequest>, onSent?: () => void) => {
    if (!enabled) return
    return post1({ last_message: lastMessage, ...body }, onSent)
  }
  // No last message: queuing skips the stale check.
  const sendNext = (body: Partial<SessionPromptRequest>, onSent?: () => void) => {
    if (!nextEnabled) return
    return post1({ ...body, send_next: true }, onSent)
  }
  return { send, sendNext, write, enabled, nextEnabled, pending, refusal, error }
}
