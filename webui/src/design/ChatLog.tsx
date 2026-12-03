import { Box } from "@chakra-ui/react"
import { useEffect, useState, type ReactNode } from "react"
import { useConnectionContext, useConnectionState } from "../connection"
import type { SessionChatResponse, SessionInfo } from "../generated/server"
import { FileLinkProvider } from "../files/FileLinkContext"
import { hasChat, roundKeyOf, roundOf } from "./chat"
import { ChatMessages } from "./ChatCore"
import { WorkingCard } from "./WorkingCard"
import type { WorkingStep } from "./WorkingRow"
import type { AutoMenuState } from "./AutoMenu"
import { BlockingCard } from "./BlockingCard"
import { DeliveryCard, tailCard } from "./DeliveryCard"
import { Composer } from "./Composer"
import { FooterLine } from "./FooterLine"
import { SwitchLine } from "./modelSwitch"
import {
  FailureBanner,
  GxStopped,
  needsTranscript,
  replacesComposer,
  visibleFailure,
  type FailureActions,
} from "./FailureBanner"
import { NoChatNotice } from "./NoChatNotice"
import type { PostAnswer, PostPrompt } from "./prompt"
import { QuestionSheet } from "./QuestionSheet"
import { PROMPT_BOX_SELECTOR } from "../ui/expandable-text/look"
import type { RoundDraft } from "./roundDraft"
import { useTypingInSheet } from "./useTypingInSheet"

// The sheet and the composer share the round's answers (see useRoundDraft: they survive a reload).
function ChatTail({
  session,
  chat,
  connected,
  post,
  answer,
  onStale,
  done,
  nextTitle,
  actions,
  questions,
  onQuestions,
  roundDraft,
  autoMenu,
}: {
  session: SessionInfo
  chat: SessionChatResponse
  connected: boolean
  post?: PostPrompt
  answer?: PostAnswer
  onStale: () => void
  done?: boolean
  nextTitle?: string
  actions: FailureActions
  questions: boolean
  onQuestions: (on: boolean) => void
  roundDraft: RoundDraft
  autoMenu: AutoMenuState
}) {
  const { draft, setAnswers, setIndex, clear } = roundDraft
  const { answers } = draft
  const [focus, setFocus] = useState<{ index: number }>()
  const failure = visibleFailure(session.failure, done)
  const round = roundOf(chat)
  const tail = tailCard(session)
  const typing = useTypingInSheet()
  return (
    // The bottom area: at most half the screen, so only the question body scrolls past that.
    // In the Questions view the cap is gone and the sheet takes the rest of the column.
    <Box
      data-questions-view={questions ? "" : undefined}
      flex={questions ? "1" : typing ? "0 1 auto" : "none"}
      maxH={questions || typing ? undefined : "50dvh"}
      display="flex"
      flexDirection="column"
      minH="0"
      gap="3"
    >
      {round.length > 0 && questions && (
        <QuestionSheet
          round={round}
          answers={answers}
          onAnswers={setAnswers}
          focus={focus}
          initialIndex={draft.index}
          onIndex={setIndex}
          questions={questions}
        />
      )}
      {failure && (
        <FailureBanner
          failure={failure}
          session={session}
          lastMessage={chat.messages.at(-1)?.id}
          post={post}
          onStale={onStale}
          {...actions}
        />
      )}
      {!failure && tail === "blocking" && <BlockingCard session={session} onDone={onStale} />}
      {!failure && tail === "delivery" && <DeliveryCard session={session} onDone={onStale} />}
      {!failure && tail === "stopped" && <GxStopped reason={session.actionable.reason ?? ""} />}
      {done || replacesComposer(failure) ? (
        <FooterLine session={session} />
      ) : (
        // Hidden, not unmounted, so the draft stays.
        <Box display={typing ? "none" : "contents"}>
          <Composer
            session={session}
            lastMessage={chat.messages.at(-1)?.id}
            next={chat.next}
            nextTitle={nextTitle}
            connected={connected}
            post={post}
            answer={answer}
            roundId={roundKeyOf(chat)}
            onStale={onStale}
            round={round}
            answers={answers}
            onRoundSent={() => {
              clear()
              onQuestions(false)
            }}
            onReview={(index) => {
              onQuestions(true)
              setFocus({ index })
            }}
            autoMenu={autoMenu}
          />
        </Box>
      )}
    </Box>
  )
}

// Every dialog and popover (Send, jump menu, screen, steps) is one of these; Escape closes the top one first.
const LAYERS = '[role="dialog"],[role="alertdialog"],[role="menu"]'

// The chat of a Claude or Codex session. Other harnesses have no chat, so DesignChat never mounts this for them.
function ChatLog({
  session,
  chat,
  refetch,
  post,
  answer,
  done,
  nextTitle,
  working: step,
  actions,
  questions,
  onQuestions,
  roundDraft,
  autoMenu,
  countLine,
  logTail,
}: {
  session: SessionInfo
  chat: SessionChatResponse
  refetch: () => void
  post?: PostPrompt
  answer?: PostAnswer
  done?: boolean
  nextTitle?: string
  working?: WorkingStep
  actions: FailureActions
  questions: boolean
  onQuestions: (on: boolean) => void
  roundDraft: RoundDraft
  autoMenu: AutoMenuState
  countLine?: ReactNode
  logTail?: ReactNode
}) {
  const conn = useConnectionContext()
  const connected = useConnectionState(conn).connected
  useEffect(() => {
    if (!questions) return
    // Capture phase: judge the layers as they were before this same Escape closes one of them.
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || document.querySelector(LAYERS)) return
      // Esc in a sheet text box only leaves the box (the sheet moves focus); it does not close the view.
      if (
        (e.target as HTMLElement | null)?.closest?.(
          `[aria-label=Questions] :is(${PROMPT_BOX_SELECTOR}, input)`,
        )
      )
        return
      onQuestions(false)
    }
    window.addEventListener("keydown", onKey, true)
    return () => window.removeEventListener("keydown", onKey, true)
  }, [questions, onQuestions])
  const busy = session.status.state === "working" && !session.status.background
  const card = (
    <WorkingCard
      working={busy ? step : undefined}
      tasks={chat.tasks}
      current={chat.current}
      others={chat.others}
      sessionId={session.id}
    />
  )
  return (
    <FileLinkProvider base={{ session: session.id }} recheckKey={chat.messages.at(-1)?.id}>
      <Box data-mock-part="chat" display="flex" flexDirection="column" gap="3" flex="1" minH="0">
        {questions ? (
          // The count line already reports the writers, and the card would push the options off a phone.
          (countLine ?? card)
        ) : (
          <ChatMessages
            chat={chat}
            tail={
              <>
                {/* The scroller is a flex column: without this the card shrinks to a clipped strip. */}
                {logTail && <Box flexShrink="0">{logTail}</Box>}
              </>
            }
            sessionId={session.id}
            end={<SwitchLine session={session} />}
            bottom={card}
          />
        )}
        <ChatTail
          session={session}
          chat={chat}
          connected={connected}
          post={post}
          answer={answer}
          onStale={refetch}
          done={done}
          nextTitle={nextTitle}
          actions={actions}
          questions={questions}
          onQuestions={onQuestions}
          roundDraft={roundDraft}
          autoMenu={autoMenu}
        />
      </Box>
    </FileLinkProvider>
  )
}

/** The center column of a Design: its session's chat, or an empty chat when it has none. */
export function DesignChat({
  session,
  chat,
  refetch,
  post,
  answer,
  done,
  nextTitle,
  working,
  actions,
  questions,
  onQuestions,
  roundDraft,
  autoMenu,
  countLine,
  logTail,
}: {
  /** Above the questions, in the Questions view only. */
  countLine?: ReactNode
  /** Entries after the Chat view's messages. */
  logTail?: ReactNode
  session?: SessionInfo
  /** The session's chat, fetched by the page; null while it loads. */
  chat?: SessionChatResponse | null
  refetch: () => void
  post?: PostPrompt
  answer?: PostAnswer
  /** The Design's Progress is Done: no composer, no `ended` banner. */
  done?: boolean
  /** The subtitle under Continue: the next ticket's title, or the step label. */
  nextTitle?: string
  /** The step the busy row names, and the ticket during Resolve tickets. */
  working?: WorkingStep
  actions: FailureActions
  /** The page decides. Shown questions are only the sheet, the failure notices and the composer. */
  questions: boolean
  /** Shows or leaves the questions; the page picks where leaving goes. Pass a stable one. */
  onQuestions: (on: boolean) => void
  /** The open round's draft (useRoundDraft); present once `chat` is, for a harness with a chat. */
  roundDraft?: RoundDraft
  autoMenu: AutoMenuState
}) {
  if (!session) return null
  if (!hasChat(session.harness)) {
    const failure = visibleFailure(session.failure, done)
    return (
      <>
        {failure && !needsTranscript(failure) && (
          <FailureBanner failure={failure} session={session} {...actions} />
        )}
        <NoChatNotice
          text="Chat works for Claude and Codex sessions only."
          session={session}
          fetchScreen={actions.fetchScreen}
        />
        <FooterLine session={session} />
      </>
    )
  }
  if (!chat || !roundDraft) return null
  return (
    <ChatLog
      session={session}
      chat={chat}
      refetch={refetch}
      post={post}
      answer={answer}
      done={done}
      nextTitle={nextTitle}
      working={working}
      actions={actions}
      questions={questions}
      onQuestions={onQuestions}
      roundDraft={roundDraft}
      autoMenu={autoMenu}
      countLine={countLine}
      logTail={logTail}
    />
  )
}
