import { Box, Spinner } from "@chakra-ui/react"
import { useRef, useState, type ReactNode } from "react"
import { LuArrowUp } from "react-icons/lu"
import { ComposerMenu } from "../page/design/ComposerMenu"
import { codexSkillHint } from "../design/chat"
import { FooterLine } from "../page/design/FooterLine"
import { ComposerCard } from "../page/design/ComposerCard"
import { ModeText } from "../ui/expandable-text/ModeText"
import type { ViMode } from "../ui/expandable-text/types"
import { ComposerImages, EditorBottomRow, useAttach } from "../page/design/ComposerImages"
import { SendHint, sendPlain, sendSquare, STOP_PILL } from "../page/design/sendSlot"
import { StopControl } from "../page/design/StopControl"
import { NextPromptStrip } from "../page/design/NextPromptStrip"
import { MovedNote } from "../page/design/MovedNote"
import { RefusalLine } from "../page/design/RefusalLine"
import { workingCardSlot, type WorkingCardSlot } from "../page/design/workingCardSlot"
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
import type { PromptFile, SessionInfo, SlideContext } from "../generated/server"
import { refusalText } from "../useWrite"
import { useWide } from "../useWide"
import { Button } from "../ui/button/Button"
import { useSessionHistory, type HistoryCalls } from "../history/useSessionHistory"
import { CrashedComposer, LockedComposer } from "./LockedComposer"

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
  crashed = false,
  onInterruptConfirm,
  insetActions = false,
  workingCard = workingCardSlot(session.id),
  questions = false,
  slide,
}: {
  /** The presentation slide on screen, told to the Agent with each message that is not a command. */
  slide?: SlideContext
  /** The Questions view shows the card and the queued strip only; the box stays mounted for its draft. */
  questions?: boolean
  /** Told while the Interrupt confirm is open. */
  onInterruptConfirm?: (open: boolean) => void
  /** The phone Chat toolbar goes inside the prompt box. */
  insetActions?: boolean
  /** The one working card, shared by the Chat and Questions views, from `workingCardSlot`. */
  workingCard?: WorkingCardSlot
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
  /** `images` is the sent id list; `files` are the ones in it that are not images. */
  onSent?: (
    text: string,
    images: string[],
    queued: boolean,
    files: PromptFile[],
    slide?: SlideContext,
  ) => void
  /** Tests inject fakes for the History list and pick calls. */
  historyCalls?: HistoryCalls
  /** Set while the composer is off: a card replaces the box and its buttons, and calls this to turn it on. */
  onUnlock?: () => void
  /** A crashed session: the box is replaced by a line saying why it is off. */
  crashed?: boolean
}) {
  const wide = useWide()
  const box = useRef<HTMLDivElement>(null)
  const [text, setText] = useComposerDraft(session.id)
  const images = useComposerImages(session.id)
  const attach = useAttach()
  // The vi mode the prompt box reports; null while there is no inline editor.
  const [viMode, setViMode] = useState<ViMode | null>(null)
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
    onOp: onStripOp,
  } = useNextPrompt(session, {
    write,
    text,
    setText,
    images,
    nextCall,
  })
  const onNextOp: typeof onStripOp = (op) => {
    lastSend.current = undefined
    return onStripOp(op)
  }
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
  const sentSlide = text.trimStart().startsWith("/") ? undefined : slide
  // The slide is the one at the send, which the person may have left by the time the server answers.
  const sentWith = (queued: boolean) => () => {
    onSent?.(text, images.readyIds, queued, images.readyFiles, sentSlide)
    clearMoved()
    setText("")
    images.clear()
  }
  // Retry runs the last tracked send again from the current draft; a queued-strip op clears it.
  const lastSend = useRef<"text" | "next">(undefined)
  const sendText = () => {
    lastSend.current = "text"
    return send({ text, ...images.payload, slide: sentSlide }, sentWith(false))
  }
  // The send_next post keeps the draft until the server took it, as a plain send does.
  const sendNextText = () => {
    lastSend.current = "next"
    return sendNext({ text, ...images.payload, slide: sentSlide }, sentWith(true))
  }
  const retry = lastSend.current === "next" ? sendNextText : sendText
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

  const stopButton = (
    <StopControl
      connected={connected}
      pending={pending}
      buttonProps={STOP_PILL}
      onConfirmOpen={onInterruptConfirm}
      onInterrupt={() => write(() => interrupt({ id: session.id, state: stateToken(session) }))}
    />
  )
  // A Blocked agent cannot take text, so its box queues the message like a Working one.
  const queuing = working || offersNext
  const sendDisabled = !(queuing ? nextEnabled : enabled) || !canSend
  const sendButton = (!working || offersNext) && (
    <Button
      {...(working ? sendSquare : sendPlain)}
      aria-label={working ? "Send next" : "Send"}
      data-mock-part={working ? "send-next" : undefined}
      disabled={sendDisabled}
      onClick={queuing ? sendNextText : sendText}
    >
      {pending ? <Spinner size="sm" /> : <LuArrowUp size={20} aria-hidden="true" />}
    </Button>
  )
  // What the box's send slot holds: Stop lives in the working card above, so only Send or Send next.
  const sendSlot: ReactNode = (
    <>
      {!working && <SendHint />}
      {sendButton}
    </>
  )

  // Messages sit inside the box: the caller's reason first, then the last refusal in red, then the Codex `$` hint.
  const failure = refusal ? refusalText(refusal) : error
  const hint = codexSkillHint(session.harness, text)
  const line = reason
    ? { text: reason, red: false }
    : failure
      ? null
      : history.notice
        ? { text: history.notice, red: false }
        : hint
          ? { text: hint, red: false }
          : undefined
  const prompt = (actions?: ReactNode) => (
    <>
      {failure && !reason && (
        <RefusalLine
          text={failure}
          onRetry={lastSend.current ? retry : undefined}
          retryDisabled={pending || !connected}
        />
      )}
      {moved && <MovedNote />}
      <PromptBox
        rows={wide ? 3 : 2}
        mockPart="prompt-box"
        bare
        grow
        label="Message"
        name="chat-message"
        title={`Message to ${session.name || session.id}`}
        placeholder={working ? "Sends when the agent is idle" : "Message"}
        value={text}
        onChange={edit}
        onSubmit={onSubmit}
        note={line ?? undefined}
        onMode={setViMode}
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
          bottom: <EditorBottomRow onAttach={attach.open}>{sendButton}</EditorBottomRow>,
        }}
        actions={actions && <Box data-testid="phone-send-row">{actions}</Box>}
        completion={{
          target: { sessionId: session.id },
          harness: session.harness,
          off: !enabled && !nextEnabled,
        }}
      />
    </>
  )

  // A held Next prompt on a session that cannot take it yet: the session is coming back.
  const resuming = !!next?.held && session.status.state === "working" && !promptable(session)

  return (
    <ComposerCard
      rootRef={box}
      mockPart="composer"
      hideBox={questions}
      above={
        <>
          {next && (
            <NextPromptStrip
              sessionId={session.id}
              next={next}
              promptable={promptable(session)}
              disabled={!connected || pending}
              onOp={onNextOp}
            />
          )}
          {resuming ? (
            <Box color="tone.done.fg" fontSize="16px" mx="1.5">
              Resuming. Send now returns when the session is ready.
            </Box>
          ) : (
            workingCard({ working, stop: stopButton })
          )}
        </>
      }
    >
      {crashed ? (
        <CrashedComposer session={session} />
      ) : onUnlock ? (
        <LockedComposer
          session={session}
          onUnlock={onUnlock}
          history={session.offers_history ? history.open : undefined}
        />
      ) : (
        <ComposerImages
          state={images}
          inputRef={attach.inputRef}
          send={sendSlot}
          mode={viMode && <ModeText mode={viMode} badge />}
        >
          {insetActions ? prompt : prompt()}
        </ComposerImages>
      )}
      {history.popup}
    </ComposerCard>
  )
}
