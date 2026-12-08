import { Box, Spinner } from "@chakra-ui/react"
import { useRef } from "react"
import { codexSkillHint } from "../design/chat"
import { FooterLine } from "../design/FooterLine"
import { ComposerImages } from "../design/ComposerImages"
import { InterruptControl } from "../design/InterruptControl"
import { postInterruptSession, stateToken, type InterruptSession } from "../design/open"
import { promptable } from "../design/view"
import { useComposerImages } from "../design/useComposerImages"
import { PromptBox } from "../ui/expandable-text/PromptBox"
import type { PostPrompt } from "../design/prompt"
import { usePromptSend } from "../design/usePromptSend"
import { useComposerDraft } from "../drafts"
import type { SessionInfo } from "../generated/server"
import { refusalText } from "../useWrite"
import { useWide } from "../useWide"
import { Button } from "../ui/button/Button"
import { useSessionHistory, type HistoryCalls } from "../history/useSessionHistory"
import { LockedComposer } from "./LockedComposer"

// Under the Agents page's chat: the box is always open with Send beside it. A refusal shows inline only, as in the mock.
export function AgentComposer({
  session,
  lastMessage,
  connected,
  post,
  interrupt = postInterruptSession,
  onStale,
  reason,
  onSent,
  historyCalls,
  onUnlock,
  onInterruptConfirm,
}: {
  /** Told while the Interrupt confirm is open. */
  onInterruptConfirm?: (open: boolean) => void
  session: SessionInfo
  lastMessage?: string
  connected: boolean
  post?: PostPrompt
  interrupt?: InterruptSession
  onStale?: () => void
  /** The line under the box; the caller decides the text. */
  reason?: string
  /** Called with the text once the server took the prompt, so the chat can show it before the transcript catches up. */
  onSent?: (text: string, images: string[]) => void
  /** Tests inject fakes for the History list and pick calls. */
  historyCalls?: HistoryCalls
  /** Set while the composer is off: a card replaces the box and its buttons, and calls this to turn it on. */
  onUnlock?: () => void
}) {
  const wide = useWide()
  // A phone's row of buttons is 44px tall.
  const phoneHeight = wide ? undefined : { h: "44px" }
  const box = useRef<HTMLDivElement>(null)
  const [text, setText] = useComposerDraft(session.id)
  const images = useComposerImages(session.id)
  const { send, write, enabled, pending, refusal, error } = usePromptSend({
    session,
    lastMessage,
    connected,
    post,
    onStale,
    toastRefusal: false,
  })
  // A Working session takes no prompt: Interrupt ends its turn and keeps the session.
  const working = session.status.state === "working" && !promptable(session)
  const history = useSessionHistory({
    enabled: !!session.offers_history,
    sessionId: session.id,
    text,
    setText,
    images,
    box,
    calls: historyCalls,
  })
  const canSend = images.canSend(text)
  const sendText = () =>
    send({ text, ...images.payload }, () => {
      onSent?.(text, images.readyIds)
      setText("")
      images.clear()
    })
  // A phone has no key send.
  const onSubmit = wide
    ? () => {
        if (enabled && canSend) sendText()
      }
    : undefined

  // Messages sit inside the box: the caller's reason first, then the last refusal in red, then the Codex `$` hint.
  const failure = refusal ? refusalText(refusal) : error
  const hint = codexSkillHint(session.harness, text)
  const line = reason
    ? { text: reason, red: false }
    : failure
      ? { text: failure, red: true }
      : history.notice
        ? { text: history.notice, red: false }
        : hint
          ? { text: hint, red: false }
          : undefined

  return (
    <Box
      ref={box}
      position="sticky"
      bottom="0"
      bg="surface"
      pt="3"
      pb="0"
      display="flex"
      flexDirection="column"
      gap="2"
      role="form"
      aria-label="Composer"
      data-mock-part="composer"
    >
      {onUnlock ? (
        <LockedComposer session={session} onUnlock={onUnlock} />
      ) : (
        <ComposerImages
          state={images}
          gap="3"
          tall={!wide}
          afterAdd={history.button}
          send={
            working ? (
              <InterruptControl
                connected={connected}
                pending={pending}
                buttonProps={phoneHeight}
                onConfirmOpen={onInterruptConfirm}
                onInterrupt={() =>
                  write(() => interrupt({ id: session.id, state: stateToken(session) }))
                }
              />
            ) : (
              <Button {...phoneHeight} disabled={!enabled || !canSend} onClick={sendText}>
                {pending && <Spinner size="sm" />}
                Send
              </Button>
            )
          }
        >
          <PromptBox
            rows={3}
            label="Message"
            name="chat-message"
            title={`Message to ${session.name || session.id}`}
            placeholder="Message the agent"
            value={text}
            onChange={setText}
            onSubmit={onSubmit}
            note={line ?? null}
            footer={<FooterLine session={session} />}
            completion={{
              target: { sessionId: session.id },
              harness: session.harness,
              off: !enabled,
            }}
          />
        </ComposerImages>
      )}
      {history.popup}
    </Box>
  )
}
