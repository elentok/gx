import { Box, Spinner } from "@chakra-ui/react"
import { useRef, type ReactNode } from "react"
import { LuSend } from "react-icons/lu"
import { codexSkillHint } from "../design/chat"
import { FooterLine } from "../design/FooterLine"
import { ComposerImages } from "../design/ComposerImages"
import { InterruptControl } from "../design/InterruptControl"
import { NextPromptStrip } from "../design/NextPromptStrip"
import { MovedNote } from "../design/MovedNote"
import { WorkingRow } from "../design/WorkingRow"
import { useNextPrompt } from "../design/useNextPrompt"
import {
  postInterruptSession,
  postNextPrompt,
  stateToken,
  type InterruptSession,
  type NextPromptCall,
} from "../design/open"
import { canSendNext, promptable } from "../design/view"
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
  nextCall = postNextPrompt,
  onStale,
  reason,
  onSent,
  historyCalls,
  onUnlock,
  onInterruptConfirm,
  pinnedWorking = false,
}: {
  /** Told while the Interrupt confirm is open. */
  onInterruptConfirm?: (open: boolean) => void
  /** The phone Chat layout pins Working and Interrupt above the prompt. */
  pinnedWorking?: boolean
  session: SessionInfo
  lastMessage?: string
  connected: boolean
  post?: PostPrompt
  interrupt?: InterruptSession
  /** Tests inject a fake for the Next prompt's Edit, Cancel and Send now. */
  nextCall?: NextPromptCall
  onStale?: () => void
  /** The line under the box; the caller decides the text. */
  reason?: string
  /** Called with the text once the server took the prompt, so the chat can show it before the transcript catches up. */
  /** `queued` is a Send next: the strip shows that text, so the chat log must not echo it. */
  onSent?: (text: string, images: string[], queued: boolean) => void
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
  const { send, sendNext, write, enabled, nextEnabled, pending, refusal, error } = usePromptSend({
    session,
    lastMessage,
    connected,
    post,
    onStale,
    toastRefusal: false,
  })
  // A Working session takes no plain send: Interrupt ends its turn and keeps the session.
  const working = session.status.state === "working" && !promptable(session)
  const offersNext = canSendNext(session)
  const {
    next,
    moved,
    clearMoved,
    onOp: onNextOp,
  } = useNextPrompt(session, {
    write,
    text,
    setText,
    images,
    nextCall,
  })
  const history = useSessionHistory({
    enabled: !!session.offers_history,
    sessionId: session.id,
    text,
    setText,
    images,
    box,
    calls: historyCalls,
    quiet: pinnedWorking,
  })
  const canSend = images.canSend(text)
  const sentWith = (queued: boolean) => () => {
    onSent?.(text, images.readyIds, queued)
    clearMoved()
    setText("")
    images.clear()
  }
  const sendText = () => send({ text, ...images.payload }, sentWith(false))
  // The send_next post keeps the draft until the server took it, as a plain send does.
  const sendNextText = () => sendNext({ text, ...images.payload }, sentWith(true))
  // A phone has no key send.
  const onSubmit = wide
    ? () => {
        if (!canSend) return
        if (enabled) sendText()
        else if (nextEnabled) sendNextText()
      }
    : undefined
  const edit = (value: string) => {
    clearMoved()
    setText(value)
  }

  // The fallback phone layout gives both actions equal space below the box.
  const half = wide ? undefined : { flex: "1" }
  const interruptButton = (
    <InterruptControl
      connected={connected}
      pending={pending}
      quiet={pinnedWorking}
      buttonProps={
        pinnedWorking
          ? { ...phoneHeight, size: "sm", px: "2", flexShrink: "0" }
          : { ...phoneHeight, ...half }
      }
      onConfirmOpen={onInterruptConfirm}
      onInterrupt={() => write(() => interrupt({ id: session.id, state: stateToken(session) }))}
    />
  )
  const nextDisabled = !nextEnabled || !canSend
  const nextButton = offersNext && (
    <Button
      {...phoneHeight}
      {...(pinnedWorking
        ? {
            size: "sm",
            flexShrink: "0",
            ...(nextDisabled && { emphasis: "secondary", tone: "muted" }),
          }
        : half)}
      data-mock-part="send-next"
      disabled={nextDisabled}
      onClick={sendNextText}
    >
      {pending ? <Spinner size="sm" /> : pinnedWorking && <LuSend size={16} aria-hidden="true" />}
      Send next
    </Button>
  )
  const workingButtons = (
    <>
      {interruptButton}
      {nextButton}
    </>
  )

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
  const prompt = (actions?: ReactNode) => (
    <>
      {moved && <MovedNote />}
      <PromptBox
        rows={wide ? 3 : 2}
        mockPart="prompt-box"
        label="Message"
        name="chat-message"
        title={`Message to ${session.name || session.id}`}
        placeholder={
          session.status.state === "exited" || next?.held
            ? "Message the agent"
            : "Message the agent. It sends when the agent is idle."
        }
        value={text}
        onChange={edit}
        onSubmit={onSubmit}
        note={line ?? null}
        footer={<FooterLine session={session} />}
        actions={
          actions && (
            <Box
              data-testid="phone-send-row"
              borderTopWidth="1px"
              borderColor="hairline"
              px="2"
              pt="1"
              pb="1.5"
            >
              {actions}
            </Box>
          )
        }
        completion={{
          target: { sessionId: session.id },
          harness: session.harness,
          off: !enabled && !nextEnabled,
        }}
      />
    </>
  )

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
      {pinnedWorking && (
        <Box
          display="flex"
          alignItems="center"
          justifyContent="space-between"
          gap="2"
          ps="3"
          pe="1"
          minH="46px"
          bg="surface.raised"
          borderWidth="1px"
          borderColor="hairline"
          borderRadius="box"
        >
          <WorkingRow />
          {interruptButton}
        </Box>
      )}
      {next && (
        <NextPromptStrip
          sessionId={session.id}
          next={next}
          promptable={promptable(session)}
          disabled={!connected || pending}
          onOp={onNextOp}
        />
      )}
      {onUnlock ? (
        <LockedComposer session={session} onUnlock={onUnlock} />
      ) : (
        <>
          <ComposerImages
            state={images}
            gap="3"
            tall={!wide}
            afterAdd={history.button}
            send={
              working ? (
                pinnedWorking ? (
                  nextButton
                ) : wide ? (
                  workingButtons
                ) : null
              ) : (
                <Button {...phoneHeight} disabled={!enabled || !canSend} onClick={sendText}>
                  {pending && <Spinner size="sm" />}
                  Send
                </Button>
              )
            }
          >
            {pinnedWorking ? prompt : prompt()}
          </ComposerImages>
          {working && !wide && !pinnedWorking && (
            <Box display="flex" gap="2" data-testid="phone-send-row">
              {workingButtons}
            </Box>
          )}
        </>
      )}
      {history.popup}
    </Box>
  )
}
