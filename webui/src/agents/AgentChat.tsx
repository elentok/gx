import { Box, Text } from "@chakra-ui/react"
import { useState, type ComponentProps } from "react"
import { BlockingCard } from "../page/design/BlockingCard"
import { DeliveryCard, tailCard } from "../page/design/DeliveryCard"
import { ChatMessages } from "../page/design/ChatCore"
import { FileLinkProvider } from "../files/FileLinkContext"
import { FooterLine } from "../page/design/FooterLine"
import { FailureBanner, visibleFailure } from "../page/design/FailureBanner"
import { SwitchLine } from "../page/design/modelSwitch"
import { QuestionSheet } from "../page/design/QuestionSheet"
import { ScreenModal } from "../page/design/ScreenModal"
import { useTypingInSheet } from "../design/useTypingInSheet"
import {
  CardSourceClaudeDialog,
  CardSourceCodex,
  CardSourcePermission,
  CardSourceRound,
  FailureKindBlocked,
  FailureKindCrashed,
  type QuestionCard,
  type SessionChatResponse,
  type SessionInfo,
} from "../generated/server"
import { useOnChange } from "../hooks"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import { ViewSwitch } from "../page/stepped/ViewSwitch"
import { Button } from "../ui/button/Button"
import { useDevice } from "../useWide"
import { SessionNotices } from "./SessionNotices"
import type { AgentChatView } from "./useAgentChatView"
import type { OpenCard } from "./useOpenCard"
import { allAnswered, hasPreview, isAnswered, type QuestionMode } from "../ui/question-sheet/round"

/** A turn is running, and not only background tasks. */
const turnRuns = (session: SessionInfo) =>
  session.status.state === "working" && !session.status.background

/** The server refuses a printed round's answer until the turn ends. Other cards answer a prompt that is up now. */
const waitsForTurn = (card: QuestionCard, session: SessionInfo) =>
  card.source === CardSourceRound && turnRuns(session)

/**
 * The open card, filling the Questions view. The caller keys it by session and card, so a new card starts a fresh
 * sheet. A fragment, so the sheet takes the column's free height.
 */
function CardSheet({
  session,
  open,
  onScreen,
  answerWanted,
  onAnswerFocused,
}: {
  /** The chat owns the screen, as a released card unmounts this sheet. */
  onScreen: () => void
  session: SessionInfo
  open: OpenCard
  /** Focus the first answer of the current question, then report it. */
  answerWanted: boolean
  onAnswerFocused: () => void
}) {
  const {
    card,
    questions: cards,
    draft,
    setAnswers,
    setIndex,
    pending,
    error,
    stopped,
    send,
  } = open
  // For its scroll of the focused field into view once the keyboard is up.
  useTypingInSheet()
  const [focus, setFocus] = useState<{ index: number }>()
  useOnChange(
    answerWanted,
    () => {
      if (!answerWanted) return
      setFocus({ index: draft.index })
      onAnswerFocused()
    },
    { immediate: true },
  )
  // A round may go with gaps (as in the Design chat): any answer or note is enough. Dialogs and permissions need every answer.
  const ready =
    card.source === CardSourceRound
      ? cards.some(
          (c) => isAnswered(draft.answers[c.label], c) || !!draft.answers[c.label]?.note?.trim(),
        )
      : allAnswered(cards, draft.answers)
  const claude = card.source === CardSourceClaudeDialog
  const hook = claude && !card.fallback
  // A Queue agent belongs to its loop: its permission prompt takes only Approve or Deny.
  const queuePermission = card.source === CardSourcePermission && !!session.queue
  const dismissable = claude || (card.source === CardSourcePermission && !queuePermission)
  const preview = cards.some(hasPreview)
  // A screen-read dialog takes a note and "Chat about this" only in the preview layout.
  const noted = hook || (claude && preview)
  const mode: QuestionMode =
    card.source === CardSourceRound
      ? "round"
      : noted || card.source === CardSourceCodex
        ? "notes"
        : "plain"

  const drafted = () => cards.map((c) => draft.answers[c.label] ?? {})

  return (
    <>
      <QuestionSheet
        questions
        round={cards}
        answers={draft.answers}
        onAnswers={setAnswers}
        initialIndex={draft.index}
        onIndex={setIndex}
        focus={focus}
        mode={mode}
        onChatAbout={noted && preview ? () => send(drafted(), { chat_about: true }) : undefined}
      />
      {error && <Text role="alert">{error}</Text>}
      <Box
        data-mock-part="actions"
        // Sits closer to its sheet than the column's other items do.
        mt="-1"
        display="flex"
        gap="2"
        alignItems="center"
      >
        {/* Left of the buttons on the same row; it shrinks first on a phone. */}
        <Box flex="1 1 0" minW="0" overflow="hidden" mr="auto">
          <FooterLine session={session} />
        </Box>
        {/* The sheet hides the Blocked banner, which is a Queue agent's other way to its screen. */}
        {((claude && error) || queuePermission) && (
          <Button emphasis="ghost" tone="muted" onClick={onScreen}>
            Show screen
          </Button>
        )}
        {hook && (
          <Button
            emphasis="ghost"
            tone="muted"
            disabled={pending}
            onClick={() => send([], { release: true })}
          >
            Answer on screen
          </Button>
        )}
        {dismissable && (
          <Button emphasis="ghost" tone="muted" disabled={pending} onClick={() => send([])}>
            Dismiss
          </Button>
        )}
        <Button
          emphasis="main"
          disabled={!ready || pending || stopped || waitsForTurn(card, session)}
          onClick={() => ready && send(drafted())}
        >
          Submit
        </Button>
      </Box>
    </>
  )
}

/** A blocked notice repeats a Claude dialog or permission sheet, so only one area acts. Codex question sheets keep the notice. */
function sheetCoversBlock(kind: string, card?: QuestionCard): boolean {
  return (
    kind === FailureKindBlocked &&
    !!card &&
    (card.source === CardSourceClaudeDialog || card.source === CardSourcePermission)
  )
}

/** The counts on the Questions segment of an open card. */
export function roundCounts({ questions, draft }: NonNullable<AgentChatView["open"]>) {
  return {
    answered: questions.filter((c) => isAnswered(draft.answers[c.label], c)).length,
    total: questions.length,
  }
}

/**
 * The chat of a Claude or Codex session on the Agents page. An open card splits it into Questions (the sheet) and
 * Chat (the messages); the notices and cards show in both.
 */
export function AgentChat({
  session,
  chat,
  refetch,
  onRestart,
  onNewChat,
  noSwitch,
  view: {
    open,
    key,
    view,
    onView,
    unseen,
    screenOpen,
    openScreen,
    closeScreen,
    answerWanted,
    answerFocused,
  },
}: {
  session: SessionInfo
  chat: SessionChatResponse
  refetch: () => void
  /** Restart for a crashed session; the page supplies it, as it knows where to go next. */
  onRestart?: ComponentProps<typeof FailureBanner>["onRestart"]
  onNewChat?: () => void
  /** The caller draws the Questions and Chat switch, in its own tab row. */
  noSwitch?: boolean
  view: AgentChatView
}) {
  const device = useDevice()
  const keyboard = useKeyboardOpen()
  const failure = visibleFailure(session.failure)
  const tail = tailCard(session)
  const banner = failure && !sheetCoversBlock(failure.kind, chat.questions[0]) ? failure : undefined
  const questions = view === "questions"
  const viewSwitch = open && !noSwitch && (
    <Box data-mock-part="switch" flex="none">
      <ViewSwitch
        view={view}
        onView={onView}
        withStatus={false}
        waiting={unseen}
        round={roundCounts(open)}
      />
    </Box>
  )
  return (
    <FileLinkProvider base={{ session: session.id }} recheckKey={chat.messages.at(-1)?.id}>
      {/* Each child keeps its slot, so the message list does not remount while the view stays Chat. */}
      <Box
        display="flex"
        flexDirection="column"
        gap="3"
        flex="1 1 auto"
        minH="0"
        overflowY={questions ? "auto" : undefined}
        // The composer is outside this column, so the column's gap does not reach it.
        pb={questions ? undefined : "3"}
        // With the session header hidden for the keyboard, the switch would touch the top of the screen.
        // Under a caller's tab row the card would touch the row instead.
        pt={
          !questions
            ? undefined
            : noSwitch
              ? "5"
              : keyboard && device !== "desktop"
                ? "3"
                : undefined
        }
      >
        {!questions && viewSwitch}
        {questions ? (
          open && (
            // No card of its own; the marker tells Esc that the Questions view is open.
            <Box data-questions-view="" display="contents">
              {viewSwitch}
              <CardSheet
                key={key}
                session={session}
                open={open}
                onScreen={openScreen}
                answerWanted={answerWanted}
                onAnswerFocused={answerFocused}
              />
            </Box>
          )
        ) : (
          <>
            {chat.messages.length === 0 && !chat.archived && !chat.unreadable && (
              <Text
                color="text.muted"
                flex="1"
                display="flex"
                alignItems="center"
                justifyContent="center"
              >
                No messages yet
              </Text>
            )}
            <ChatMessages
              chat={chat}
              sessionId={session.id}
              end={<SwitchLine session={session} />}
              showTools
            />
            {session.first_prompt_pending && (
              <Text data-mock-part="starting" role="status" fontSize="sm" color="fg.muted">
                Starting the agent. Your first prompt is sent as soon as it is ready.
              </Text>
            )}
          </>
        )}
        {screenOpen && <ScreenModal target={session.id} session={session} onClose={closeScreen} />}
        {/* Hidden when empty, so it takes no gap of the column. */}
        <Box
          data-mock-part="notices"
          display="flex"
          flexDirection="column"
          gap="3"
          flex="none"
          // A tall card (a long prompt in a send failure) must scroll, or its Dismiss button is cut off.
          maxH="55dvh"
          overflowY="auto"
          _empty={{ display: "none" }}
        >
          <SessionNotices session={session} onScreen={openScreen} />
          {!failure && tail === "blocking" && <BlockingCard session={session} onDone={refetch} />}
          {!failure && tail === "delivery" && <DeliveryCard session={session} onDone={refetch} />}
          {banner && (
            <FailureBanner
              failure={banner}
              session={session}
              lastMessage={chat.messages.at(-1)?.id}
              onStale={refetch}
              newSession={false}
              onRestart={banner.kind === FailureKindCrashed ? onRestart : undefined}
              onNewChat={onNewChat}
              address=""
            />
          )}
        </Box>
      </Box>
    </FileLinkProvider>
  )
}
