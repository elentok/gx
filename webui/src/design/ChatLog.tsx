import { Box, chakra } from "@chakra-ui/react"
import { useCallback, useEffect, useState, type ReactNode } from "react"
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
import { isAnswered } from "../ui/question-sheet/round"
import { PROMPT_BOX_SELECTOR } from "../ui/expandable-text/look"
import { type RoundDraft, useRoundDraft } from "./roundDraft"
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

/** What the center column of a stepped page shows. */
export type ChatView = "status" | "questions" | "chat"

/** The switch's frame. `writing` marks a switch that has a Status segment. */
export function SegGroup({ writing, children }: { writing: boolean; children: ReactNode }) {
  return (
    <Box
      data-mock-part={writing ? "view-switch" : undefined}
      role="group"
      aria-label={writing ? "Writing view" : "View"}
      display="flex"
      gap="3px"
      p="3px"
      flex="none"
      bg="surface.raised"
      borderRadius="box"
    >
      {children}
    </Box>
  )
}

function ViewToggle({
  answered,
  total,
  view,
  onView,
  withStatus,
  menu,
}: {
  answered: number
  total: number
  view: ChatView
  onView: (view: ChatView) => void
  withStatus: boolean
  /** The ⋯ menu, here while the keyboard layout hides the title row. */
  menu?: ReactNode
}) {
  const tabs = (
    <SegGroup writing={withStatus}>
      {withStatus && (
        <SegButton on={view === "status"} onClick={() => onView("status")}>
          Status
        </SegButton>
      )}
      <SegButton on={view === "questions"} onClick={() => onView("questions")}>
        Questions ({answered} of {total})
      </SegButton>
      <SegButton on={view === "chat"} onClick={() => onView("chat")}>
        Chat
      </SegButton>
    </SegGroup>
  )
  if (!menu) return tabs
  return (
    <Box display="flex" alignItems="center" gap="2" flex="none">
      <Box flex="1" minW="0" display="flex">
        {tabs}
      </Box>
      {menu}
    </Box>
  )
}

export function SegButton({
  on,
  onClick,
  children,
}: {
  on: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <chakra.button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      flex="1"
      minH="40px"
      whiteSpace="nowrap"
      px="3"
      borderRadius="control"
      fontWeight="semibold"
      bg={on ? "surface" : "transparent"}
      color={on ? "text" : "text.muted"}
      boxShadow={on ? "0 0 0 1px {colors.border}" : "none"}
      fontSize="15px"
      cursor="pointer"
    >
      {children}
    </chakra.button>
  )
}

// Everything that depends on the round. The caller keys it by round, so a new round starts blank (and in the
// Questions view) while a refetch of the same round keeps every answer.
function ChatBody({
  session,
  roundKey,
  chat,
  connected,
  post,
  answer,
  onStale,
  done,
  nextTitle,
  working: step,
  actions,
  view,
  onView,
  status,
  countLine,
  autoMenu,
  logTail,
  tabsMenu,
}: {
  status?: ReactNode
  countLine?: ReactNode
  /** After the messages, before the answered lines. */
  logTail?: ReactNode
  tabsMenu?: ReactNode
  session: SessionInfo
  roundKey: string
  chat: SessionChatResponse
  connected: boolean
  post?: PostPrompt
  answer?: PostAnswer
  onStale: () => void
  done?: boolean
  nextTitle?: string
  working?: WorkingStep
  actions: FailureActions
  view: ChatView
  onView: (view: ChatView) => void
  autoMenu: AutoMenuState
}) {
  const roundDraft = useRoundDraft(session.id, roundKey)
  const round = roundOf(chat)
  const hasRound = round.length > 0
  const questions = view === "questions"
  // Leaving the questions (a send, Escape) goes to Status where the page has one.
  const away: ChatView = status ? "status" : "chat"
  const onQuestions = useCallback((on: boolean) => onView(on ? "questions" : away), [onView, away])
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
      {/* The status cards keep their height, so the page region scrolls them. */}
      <Box
        display="flex"
        flexDirection="column"
        gap="3"
        flex="1"
        minH={view === "status" ? undefined : "0"}
      >
        {hasRound && (
          <ViewToggle
            answered={round.filter((c) => isAnswered(roundDraft.draft.answers[c.label])).length}
            total={round.length}
            view={view}
            onView={onView}
            withStatus={!!status}
            menu={tabsMenu}
          />
        )}
        {view === "status" ? (
          status
        ) : (
          <Box
            data-mock-part="chat"
            display="flex"
            flexDirection="column"
            gap="3"
            flex="1"
            minH="0"
          >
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
              onStale={onStale}
              done={done}
              nextTitle={nextTitle}
              actions={actions}
              questions={questions}
              onQuestions={onQuestions}
              roundDraft={roundDraft}
              autoMenu={autoMenu}
            />
          </Box>
        )}
      </Box>
    </FileLinkProvider>
  )
}

// The chat of a Claude or Codex session. Other harnesses have no chat, so DesignChat never mounts this for them.
function ChatLog({
  session,
  chat,
  refetch,
  ...rest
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
  view: ChatView
  onView: (view: ChatView) => void
  status?: ReactNode
  countLine?: ReactNode
  logTail?: ReactNode
  tabsMenu?: ReactNode
}) {
  const conn = useConnectionContext()
  const connected = useConnectionState(conn).connected
  // Lives above the keyed ChatBody: a round landing remounts it and must not close the Auto popover.
  const [autoMenuOpen, setAutoMenuOpen] = useState(false)
  const roundKey = roundKeyOf(chat)
  return (
    <ChatBody
      key={roundKey}
      autoMenu={{ open: autoMenuOpen, setOpen: setAutoMenuOpen }}
      session={session}
      roundKey={roundKey}
      chat={chat}
      connected={connected}
      onStale={refetch}
      {...rest}
    />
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
  view,
  onView,
  status,
  countLine,
  logTail,
  tabsMenu,
}: {
  /** The Status view, which adds its segment to the switch of an open round. */
  status?: ReactNode
  /** Above the questions, in the Questions view only. */
  countLine?: ReactNode
  /** Entries after the Chat view's messages. */
  logTail?: ReactNode
  /** The ⋯ menu in the view tabs row (keyboard layout). */
  tabsMenu?: ReactNode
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
  /** The page derives it. "questions" is only the sheet, the failure notices and the composer. */
  view: ChatView
  onView: (view: ChatView) => void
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
  if (!chat) return null
  return (
    <ChatLog
      key={session.id}
      session={session}
      chat={chat}
      refetch={refetch}
      post={post}
      answer={answer}
      done={done}
      nextTitle={nextTitle}
      working={working}
      actions={actions}
      view={view}
      onView={onView}
      status={status}
      countLine={countLine}
      logTail={logTail}
      tabsMenu={tabsMenu}
    />
  )
}
