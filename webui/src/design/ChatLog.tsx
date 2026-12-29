import { Box, Text } from "@chakra-ui/react"
import { useState, type ReactNode } from "react"
import { useConnectionContext, useConnectionState } from "../connection"
import type { SessionChatResponse, SessionInfo } from "../generated/server"
import { FileLinkProvider } from "../files/FileLinkContext"
import { hasChat, roundKeyOf, roundOf, waitingOf } from "./chat"
import { workingCardSlot } from "../page/design/workingCardSlot"
import { ChatMessages } from "../page/design/ChatCore"
import type { WorkingStep } from "../page/design/WorkingRow"
import { BlockingCard } from "../page/design/BlockingCard"
import { DeliveryCard, tailCard } from "../page/design/DeliveryCard"
import { Composer } from "./Composer"
import { FooterLine } from "../page/design/FooterLine"
import { SwitchLine } from "../page/design/modelSwitch"
import {
  FailureBanner,
  GxStopped,
  needsTranscript,
  replacesComposer,
  visibleFailure,
  type FailureActions,
} from "../page/design/FailureBanner"
import { NoChatNotice } from "../page/design/NoChatNotice"
import type { PostAnswer, PostPrompt } from "./prompt"
import { QuestionSheet } from "../page/design/QuestionSheet"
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
  autoSwitches,
  focus,
  setFocus,
  step,
  showTasks,
}: {
  step?: WorkingStep
  showTasks: boolean
  focus?: { index: number }
  setFocus: (f: { index: number }) => void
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
  autoSwitches?: boolean
}) {
  const { draft, setAnswers, setIndex, clear } = roundDraft
  const { answers } = draft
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
      {!done && replacesComposer(failure) ? (
        <Box
          aria-label="Composer disabled"
          data-mock-part="composer"
          display="flex"
          flexDirection="column"
          gap="2"
          p="3"
          bg="surface.raised"
          borderWidth="1px"
          borderColor="border"
          borderRadius="box"
        >
          <Text fontSize="sm" color="text.dim">
            Message box off: the session stopped.
          </Text>
          <Box borderTopWidth="1px" borderColor="hairline" pt="2">
            <FooterLine session={session} />
          </Box>
        </Box>
      ) : done ? (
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
            autoSwitches={autoSwitches}
            workingCard={workingCardSlot(session.id, {
              step,
              activity: showTasks ? chat : undefined,
              // The Questions view already shows the question, so the card does not say it again.
              waiting: questions
                ? undefined
                : waitingOf(chat, () => {
                    onQuestions(true)
                    // A new object each time, so a second Answer focuses again.
                    setFocus({ index: 0 })
                  }),
            })}
          />
        </Box>
      )}
    </Box>
  )
}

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
  autoSwitches,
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
  autoSwitches?: boolean
  countLine?: ReactNode
  logTail?: ReactNode
}) {
  const conn = useConnectionContext()
  const connected = useConnectionState(conn).connected
  const [focus, setFocus] = useState<{ index: number }>()
  return (
    <FileLinkProvider base={{ session: session.id }} recheckKey={chat.messages.at(-1)?.id}>
      <Box data-mock-part="chat" display="flex" flexDirection="column" gap="3" flex="1" minH="0">
        {questions ? (
          countLine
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
          autoSwitches={autoSwitches}
          focus={focus}
          setFocus={setFocus}
          step={step}
          // The count line already reports the writers, and the card would push the options off a phone.
          showTasks={!(questions && countLine)}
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
  autoSwitches,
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
  /** Shows or leaves the questions; the page picks where leaving goes. */
  onQuestions: (on: boolean) => void
  /** The open round's draft (useRoundDraft); present once `chat` is, for a harness with a chat. */
  roundDraft?: RoundDraft
  autoSwitches?: boolean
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
      autoSwitches={autoSwitches}
      countLine={countLine}
      logTail={logTail}
    />
  )
}
