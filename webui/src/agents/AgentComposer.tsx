import { Box, Flex, Spinner } from "@chakra-ui/react"
import { useRef, type ReactNode } from "react"
import { LuArrowUp, LuSend } from "react-icons/lu"
import { ComposerMenu } from "../design/ComposerMenu"
import { codexSkillHint } from "../design/chat"
import { FooterLine } from "../design/FooterLine"
import { ComposerCard } from "../design/ComposerCard"
import { AttachButton, ComposerImages, useAttach } from "../design/ComposerImages"
import { ROW_PAD, SendHint, sendPill, sendPlain, sendSquare } from "../design/sendSlot"
import { InterruptControl } from "../design/InterruptControl"
import { NextPromptStrip } from "../design/NextPromptStrip"
import { MovedNote } from "../design/MovedNote"
import { WorkingCard } from "../design/WorkingCard"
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
import type { SessionChatResponse, SessionInfo } from "../generated/server"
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
  insetActions = false,
  activity,
}: {
  /** Told while the Interrupt confirm is open. */
  onInterruptConfirm?: (open: boolean) => void
  /** The phone Chat toolbar goes inside the prompt box. */
  insetActions?: boolean
  activity?: Pick<SessionChatResponse, "tasks" | "current" | "others">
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
  const box = useRef<HTMLDivElement>(null)
  const [text, setText] = useComposerDraft(session.id)
  const images = useComposerImages(session.id)
  const attach = useAttach()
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
  const pinnedWorking = insetActions && working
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
    quiet: insetActions,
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
          ? { ...sendPill, size: "sm", px: "2", marginStart: "auto" }
          : { ...sendPill, ...half }
      }
      onConfirmOpen={onInterruptConfirm}
      onInterrupt={() => write(() => interrupt({ id: session.id, state: stateToken(session) }))}
    />
  )
  const sendDisabled = !(working ? nextEnabled : enabled) || !canSend
  const sendButton = (!working || offersNext) && (
    <Button
      {...(working ? sendSquare : sendPlain)}
      {...(insetActions && sendDisabled && { emphasis: "secondary", tone: "muted" })}
      aria-label={working ? "Send next" : "Send"}
      data-mock-part={working ? "send-next" : undefined}
      disabled={sendDisabled}
      onClick={working ? sendNextText : sendText}
    >
      {pending ? (
        <Spinner size="sm" />
      ) : working ? (
        <LuSend size={18} aria-hidden="true" />
      ) : (
        <LuArrowUp size={20} aria-hidden="true" />
      )}
    </Button>
  )
  const workingButtons = (
    <>
      {interruptButton}
      {sendButton}
    </>
  )
  // What the box's send slot holds: the working pair on a wide fallback, nothing on a phone's, else plain Send.
  const sendSlotFor = (): ReactNode => {
    if (!working || insetActions)
      return (
        <>
          {!working && <SendHint />}
          {sendButton}
        </>
      )
    return wide ? workingButtons : null
  }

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
        bare
        label="Message"
        name="chat-message"
        title={`Message to ${session.name || session.id}`}
        placeholder="Message"
        value={text}
        onChange={edit}
        onSubmit={onSubmit}
        note={line ?? null}
        header={(expand) => (
          <FooterLine
            session={session}
            actions={
              <>
                {expand}
                <ComposerMenu history={session.offers_history ? history.open : undefined} />
              </>
            }
          />
        )}
        editorCard={{
          headerBand: (
            <FooterLine
              session={session}
              actions={<ComposerMenu history={session.offers_history ? history.open : undefined} />}
            />
          ),
          bottom: (
            <Flex align="center" gap="2" {...ROW_PAD}>
              <AttachButton onClick={attach.open} />
              <Box flex="1" />
              {sendButton}
            </Flex>
          ),
        }}
        actions={
          actions && (
            <Box data-testid="phone-send-row" borderTopWidth="1px" borderColor="hairline">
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
    <ComposerCard
      rootRef={box}
      mockPart="composer"
      above={
        next && (
          <NextPromptStrip
            sessionId={session.id}
            next={next}
            promptable={promptable(session)}
            disabled={!connected || pending}
            onOp={onNextOp}
          />
        )
      }
    >
      {insetActions && (
        <WorkingCard
          sessionId={session.id}
          working={pinnedWorking ? {} : undefined}
          tasks={activity?.tasks}
          current={activity?.current}
          others={activity?.others}
          action={pinnedWorking ? interruptButton : undefined}
        />
      )}
      {onUnlock ? (
        <LockedComposer session={session} onUnlock={onUnlock} />
      ) : (
        <>
          <ComposerImages state={images} inputRef={attach.inputRef} send={sendSlotFor()}>
            {insetActions ? prompt : prompt()}
          </ComposerImages>
          {working && !wide && !pinnedWorking && (
            <Box display="flex" gap="2" data-testid="phone-send-row" {...ROW_PAD}>
              {workingButtons}
            </Box>
          )}
        </>
      )}
      {history.popup}
    </ComposerCard>
  )
}
