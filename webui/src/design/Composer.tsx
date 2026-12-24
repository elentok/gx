import { Box, Flex, Spinner, Text } from "@chakra-ui/react"
import {
  useEffect,
  useRef,
  useState,
  type ComponentProps,
  type FocusEvent,
  type ReactNode,
} from "react"
import { ClaudeGateNote } from "../page/claude/ClaudeGateNote"
import { useClaudeGate } from "../claude/useClaudeGate"
import { useComposerDraft } from "../drafts"
import {
  CardSourceRound,
  type SessionChatResponse,
  type SessionInfo,
  type SessionNext,
  type SessionRoundCard,
} from "../generated/server"
import { Button } from "../ui/button/Button"
import { AutoCountdown, autoSwitches, type RunCall } from "./AutoAdvanceBar"
import { ComposerMenu } from "../page/design/ComposerMenu"
import {
  postAutoAdvance,
  postAutoQueue,
  postCancelAutoAdvance,
  postCancelAutoQueue,
  postInterruptSession,
  postNextPrompt,
  stateToken,
  type CancelAutoAdvance,
  type InterruptSession,
  type NextPromptCall,
  type SetAutoAdvance,
  type SetAutoQueue,
} from "./open"
import { codexSkillHint } from "./chat"
import { ComposerCard } from "../page/design/ComposerCard"
import { ModeText } from "../ui/expandable-text/ModeText"
import type { ViMode } from "../ui/expandable-text/types"
import { ComposerImages, EditorBottomRow, useAttach } from "../page/design/ComposerImages"
import { LuArrowRight, LuArrowUp, LuMaximize2 } from "react-icons/lu"
import { RefusalLine } from "../page/design/RefusalLine"
import { refusalText } from "../useWrite"
import { FooterLine } from "../page/design/FooterLine"
import { SendHint, sendPill, sendPlain, sendSquare, STOP_PILL } from "../page/design/sendSlot"
import { InterruptControl } from "../page/design/InterruptControl"
import { WorkingCard } from "../page/design/WorkingCard"
import type { WorkingStep } from "../page/design/WorkingRow"
import { useComposerImages } from "./useComposerImages"
import { PromptBox } from "../ui/expandable-text/PromptBox"
import { postAnswer, type PostAnswer, type PostPrompt } from "./prompt"
import type { Answers } from "../ui/question-sheet/round"
import { ReasonStale } from "../ticket/answer"
import { unansweredOf } from "./round"
import { SendPopover } from "./SendPopover"
import { usePromptSend } from "./usePromptSend"
import { useWide } from "../useWide"
import { useSessionHistory } from "../history/useSessionHistory"
import { canSendNext, promptable } from "./view"
import { NextPromptStrip } from "../page/design/NextPromptStrip"
import { MovedNote } from "../page/design/MovedNote"
import { useNextPrompt } from "./useNextPrompt"

type SendKind = "text" | "next" | "round" | "continue"

// Under the chat, one line: the Auto menu, then Note and the main action. Nothing sends unless the session is Idle.
export function Composer({
  session,
  lastMessage,
  next,
  nextTitle,
  connected,
  post,
  answer = postAnswer,
  roundId = "",
  interrupt = postInterruptSession,
  setAutoAdvance = postAutoAdvance,
  setAutoQueue = postAutoQueue,
  cancelAutoAdvance = postCancelAutoAdvance,
  cancelAutoQueue = postCancelAutoQueue,
  onStale,
  round = [],
  answers = {},
  onRoundSent,
  onReview,
  autoSwitches: isDesign,
  nextCall = postNextPrompt,
  step,
  activity,
  waiting,
}: {
  /** Tests inject a fake for the Next prompt's Edit, Cancel and Send now. */
  nextCall?: NextPromptCall
  session: SessionInfo
  /** The id of the last chat message the page saw. */
  lastMessage?: string
  next?: SessionNext
  /** Shown under Continue: the map's next ticket title, or the step label. */
  nextTitle?: string
  connected: boolean
  post?: PostPrompt
  /** Posts the open round's answers; the server words the prompt. */
  answer?: PostAnswer
  /** The server's card id of the open round. */
  roundId?: string
  interrupt?: InterruptSession
  setAutoAdvance?: SetAutoAdvance
  setAutoQueue?: SetAutoQueue
  cancelAutoAdvance?: CancelAutoAdvance
  cancelAutoQueue?: CancelAutoAdvance
  /** The conversation moved under the person: refetch the chat, keep the draft. */
  onStale?: () => void
  /** The open Grilling round: Send answers all of it in one prompt. */
  round?: SessionRoundCard[]
  answers?: Answers
  /** The round went out. */
  onRoundSent?: () => void
  /** A row of the unanswered popover: open the sheet at that question. */
  onReview?: (index: number) => void
  /** A Design page: the composer menu lists the Auto switches and the countdown shows. */
  autoSwitches?: boolean
  /** The step the card names while Working. */
  step?: WorkingStep
  /** The card's tasks; left out where the page already reports them. */
  activity?: Pick<SessionChatResponse, "tasks" | "current" | "others">
  /** The card's waiting state, from `waitingOf`. */
  waiting?: ComponentProps<typeof WorkingCard>["waiting"]
}) {
  const wide = useWide()
  const [gapsOpen, setGapsOpen] = useState(false)
  const sendRef = useRef<HTMLButtonElement>(null)
  // The vi mode the prompt box reports; null while there is no inline editor.
  const [viMode, setViMode] = useState<ViMode | null>(null)
  const [text, setText] = useComposerDraft(session.id)
  // Shared text is never hidden behind a closed Note: it opens on load and on every change (another tab).
  const images = useComposerImages(session.id)
  const hasImages = images.images.length > 0
  const shared = text !== "" || hasImages
  // A Working session takes no prompt: Interrupt ends its turn and keeps the session.
  const working = session.status.state === "working" && !promptable(session)
  const [open, setOpen] = useState(shared)
  // Adding an image while the agent works must not force the note open.
  useEffect(() => {
    if (shared && !working) setOpen(true)
  }, [shared, working])
  const root = useRef<HTMLDivElement>(null)
  const attach = useAttach()
  // A restored text must show even while Working, where the effect above stays shut.
  const history = useSessionHistory({
    enabled: !!session.offers_history,
    sessionId: session.id,
    text,
    setText: (t: string) => {
      setText(t)
      if (t !== "") setOpen(true)
    },
    images,
    box: root,
  })
  const hasContent = images.hasContent(text)
  const { send, sendNext, write, enabled, nextEnabled, pending, refusal, error } = usePromptSend({
    session,
    lastMessage,
    connected,
    post,
    onStale,
    toastRefusal: false,
  })
  // Retry runs the last tracked send again; a queued-strip op clears it, so its refusal has no Retry.
  const lastSend = useRef<SendKind>(undefined)
  const failure = refusal ? refusalText(refusal) : error
  // Edit moves the Next prompt into the box; the Note opens on purpose, as Working keeps the effect shut.
  const {
    next: nextPrompt,
    moved,
    clearMoved,
    onOp: onStripOp,
  } = useNextPrompt(session, {
    write,
    text,
    setText,
    images,
    nextCall,
    afterEdit: () => setOpen(true),
  })
  const onNextOp: typeof onStripOp = (op) => {
    lastSend.current = undefined
    return onStripOp(op)
  }
  const clearSent = () => {
    clearMoved()
    setText("")
    images.clear()
  }

  const run: RunCall = (call) => (connected ? write(call) : Promise.resolve())

  const inRound = round.length > 0
  const sendRound = () => {
    lastSend.current = "round"
    setGapsOpen(false)
    if (!enabled) return
    return write(
      async () => {
        const res = await answer({
          id: session.id,
          source: CardSourceRound,
          card_id: roundId,
          answers: round.map((c) => answers[c.label] ?? {}),
          note: text.trim() || undefined,
          last_message: lastMessage,
          ...images.payload,
        })
        if (res.refused && res.reason === ReasonStale) onStale?.()
        return res
      },
      {
        onDone: () => {
          clearSent()
          onRoundSent?.()
        },
      },
    )
  }
  const unanswered = unansweredOf(round, answers)
  // With gaps, Send's click opens the popover instead of sending; a click while it is open closes it.
  const onSendRound = () => {
    if (gapsOpen) setGapsOpen(false)
    else if (images.blocking) return
    else if (unanswered.length > 0) setGapsOpen(true)
    else sendRound()
  }

  const sendText = () => {
    lastSend.current = "text"
    return send({ text, ...images.payload }, clearSent)
  }
  // Cmd/Ctrl+Enter runs the main button only when that is Send or Send answers; a phone has no key send.
  const onSubmit = wide
    ? () => {
        if (!enabled) return
        if (inRound) onSendRound()
        else if (images.canSend(text)) sendText()
      }
    : undefined
  // Send next is for the plain Message box only, never a round's note.
  const offersNext = canSendNext(session) && !inRound
  const boxOn = enabled || (offersNext && nextEnabled)
  const sendNextText = () => {
    lastSend.current = "next"
    return sendNext({ text, ...images.payload }, clearSent)
  }

  const sendContinue = () => {
    lastSend.current = "continue"
    return send({ continue: true })
  }
  // Retry runs the current render's send, so an edited draft goes out, not the old closure's text.
  const retries: Record<SendKind, () => unknown> = {
    text: sendText,
    next: sendNextText,
    round: sendRound,
    continue: sendContinue,
  }
  const canContinue = !!next?.action.action?.length
  const continueShown = !working && canContinue && !inRound && !hasContent
  // Only Continue starts a new agent: a message to the open chat stays allowed while Claude is blocked.
  const gate = useClaudeGate(session.harness)
  // A phone round with no answers dims Send answers.
  // Notes (on a question or in the composer) and images are worth sending without any answer.
  const hasQuestionNote = round.some((c) => !!answers[c.label]?.note?.trim())
  const noAnswers = !wide && unanswered.length === round.length && !hasQuestionNote && !hasContent
  // The Working strip (Stop) sits above the card while the agent works; Continue comes after a run-end line unless a note or round is waiting to go.
  const mainButton = working ? (
    offersNext && (
      <Button
        {...sendSquare}
        aria-label="Send next"
        data-mock-part="send-next"
        disabled={!nextEnabled || !images.canSend(text)}
        onClick={sendNextText}
      >
        {pending ? <Spinner size="sm" /> : <LuArrowUp size={20} aria-hidden="true" />}
      </Button>
    )
  ) : continueShown ? (
    <Button
      aria-label={nextTitle ? `Continue ${nextTitle}` : "Continue"}
      {...sendPill}
      w="108px"
      px="0"
      disabled={!enabled || !!gate}
      onClick={sendContinue}
    >
      {pending && <Spinner size="sm" />}
      Continue
      <LuArrowRight size={16} aria-hidden="true" />
    </Button>
  ) : inRound ? (
    <>
      <Button
        ref={sendRef}
        data-send-answers=""
        {...sendPill}
        px="14px"
        disabled={!enabled || images.blocking || noAnswers}
        onClick={onSendRound}
      >
        {pending && <Spinner size="sm" />}
        Send answers
      </Button>
      <SendPopover
        open={gapsOpen && unanswered.length > 0}
        unanswered={unanswered}
        total={round.length}
        sendDisabled={!enabled || images.blocking}
        anchorRef={sendRef}
        onSendAnyway={sendRound}
        onAnswer={(c) => onReview?.(round.findIndex((r) => r.label === c.label))}
        onClose={() => setGapsOpen(false)}
      />
    </>
  ) : (
    <Button
      {...sendPlain}
      aria-label="Send"
      disabled={!enabled || !images.canSend(text)}
      onClick={sendText}
    >
      {pending ? <Spinner size="sm" /> : <LuArrowUp size={20} aria-hidden="true" />}
    </Button>
  )

  // The key hint belongs to plain Send only: a pill has its own label, and the key does nothing for them.
  const isPlainSend = !working && !continueShown && !inRound && open

  // The menu lists the Auto switches on a Design page only (the caller sets `autoSwitches`).
  const composerMenu = (
    <ComposerMenu
      history={session.offers_history ? history.open : undefined}
      switches={
        isDesign
          ? autoSwitches({
              session,
              disabled: !connected || pending,
              run,
              setAutoAdvance,
              setAutoQueue,
            })
          : []
      }
    />
  )

  // The one working card of the Design page, with Stop while the turn runs.
  const workingCard = (
    <WorkingCard
      sessionId={session.id}
      working={working ? (step ?? {}) : undefined}
      tasks={activity?.tasks}
      current={activity?.current}
      others={activity?.others}
      waiting={waiting}
      action={
        working && (
          <InterruptControl
            connected={connected}
            pending={pending}
            buttonProps={STOP_PILL}
            onInterrupt={() =>
              write(() => interrupt({ id: session.id, state: stateToken(session) }))
            }
          />
        )
      }
    />
  )

  const strip = nextPrompt && (
    <NextPromptStrip
      sessionId={session.id}
      next={nextPrompt}
      promptable={promptable(session)}
      disabled={!connected || pending}
      onOp={onNextOp}
      autoAdvanceNote
    />
  )

  // The Design row closes again when the empty box loses focus to something outside the composer
  // (focus moving into its own buttons, the large editor or a menu keeps it open).
  const closeEmptyOnBlur = (e: FocusEvent<HTMLElement>) => {
    const to = e.relatedTarget as HTMLElement | null
    if (hasContent || working || inRound) return
    if (
      to &&
      (root.current?.contains(to) || to.closest('[role="dialog"],[role="menu"],[role="listbox"]'))
    )
      return
    if (e.currentTarget.contains(to)) return
    setOpen(false)
  }

  const hint = codexSkillHint(session.harness, text)
  const band = (expand?: ReactNode) => (
    <FooterLine
      session={session}
      actions={
        <>
          {expand}
          {composerMenu}
        </>
      }
    />
  )

  return (
    <ComposerCard
      rootRef={root}
      mockPart="composer"
      above={
        <Flex direction="column" gap="2" _empty={{ display: "none" }}>
          {isDesign && (
            <AutoCountdown
              session={session}
              disabled={!connected || pending}
              run={run}
              cancelAutoAdvance={cancelAutoAdvance}
              cancelAutoQueue={cancelAutoQueue}
            />
          )}
          {strip}
          {workingCard}
        </Flex>
      }
    >
      <ComposerImages
        state={images}
        phone={!wide}
        header={
          !open &&
          band(
            <Button
              emphasis="ghost"
              tone="muted"
              aria-label="Expand the message box"
              data-mock-part="expand-button"
              w="32px"
              h="32px"
              px="0"
              onClick={() => setOpen(true)}
            >
              <LuMaximize2 size={16} aria-hidden="true" color="var(--chakra-colors-text-dim)" />
            </Button>,
          )
        }
        hideAttach={!open}
        inputRef={attach.inputRef}
        mode={viMode && <ModeText mode={viMode} badge />}
        afterAdd={
          !open && (
            <Button
              emphasis="ghost"
              tone="muted"
              weight="regular"
              aria-label="Add a note"
              justifyContent="flex-start"
              flex="1"
              minW="0"
              h="44px"
              pl="14px"
              fontWeight="500"
              whiteSpace="nowrap"
              onClick={() => setOpen(true)}
            >
              Add a note
            </Button>
          )
        }
        send={
          <>
            {continueShown && gate ? (
              <ClaudeGateNote gate={gate} />
            ) : (
              wide &&
              canContinue &&
              !working && (
                <Text as="span" fontSize="xs" color="text.dim" truncate minW="0">
                  {nextTitle}
                </Text>
              )
            )}
            {isPlainSend && <SendHint />}
            {mainButton}
          </>
        }
      >
        {failure && (
          <RefusalLine
            text={failure}
            onRetry={lastSend.current ? () => retries[lastSend.current!]() : undefined}
            retryDisabled={pending || !connected}
          />
        )}
        {open && moved && <MovedNote />}
        {open && (
          <Box onBlur={closeEmptyOnBlur}>
            <PromptBox
              rows={3}
              mockPart="prompt-box"
              bare
              grow
              label="Message"
              name="design-note"
              title={inRound ? "Note on this round" : "Message to the agent"}
              placeholder={
                inRound
                  ? "A note on this round"
                  : nextPrompt?.held
                    ? "Message the agent"
                    : "Message the agent. It sends when the agent is idle."
              }
              value={text}
              disabled={!boxOn}
              autoFocus
              onChange={(v) => {
                clearMoved()
                setText(v)
              }}
              onSubmit={onSubmit}
              note={hint ? { text: hint } : undefined}
              onMode={setViMode}
              header={band}
              editorCard={{
                headerBand: <FooterLine session={session} actions={composerMenu} />,
                bottom: <EditorBottomRow onAttach={attach.open}>{mainButton}</EditorBottomRow>,
              }}
              completion={{
                target: { sessionId: session.id },
                harness: session.harness,
                off: !boxOn,
              }}
            />
          </Box>
        )}
      </ComposerImages>
      {history.notice && (
        <Text role="status" fontSize="xs" color="text.dim">
          {history.notice}
        </Text>
      )}
      {history.popup}
    </ComposerCard>
  )
}
