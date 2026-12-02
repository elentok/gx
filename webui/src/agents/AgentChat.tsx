import { Box, Text } from "@chakra-ui/react"
import { useState } from "react"
import { BlockingCard } from "../design/BlockingCard"
import { DeliveryCard, tailCard } from "../design/DeliveryCard"
import { ChatMessages } from "../design/ChatCore"
import { WorkingCard } from "../design/WorkingCard"
import { sheetCardsOf } from "../design/chat"
import { FileLinkProvider } from "../files/FileLinkContext"
import { FailureBanner, visibleFailure } from "../design/FailureBanner"
import { postAnswer, type PostAnswer } from "../design/prompt"
import { SwitchLine } from "../design/modelSwitch"
import { QuestionSheet } from "../design/QuestionSheet"
import { ScreenModal } from "../design/ScreenModal"
import { useRoundDraft } from "../design/roundDraft"
import { useTypingInSheet } from "../design/useTypingInSheet"
import {
  CardSourceClaudeDialog,
  CardSourceCodex,
  CardSourcePermission,
  CardSourceRound,
  FailureKindBlocked,
  ReasonCodexNotReady,
  ReasonCodexStopped,
  SessionBlocked,
  type QuestionCard,
  type SessionAnswer,
  type SessionChatResponse,
  type SessionInfo,
} from "../generated/server"
import { ReasonStale } from "../ticket/answer"
import { Button } from "../ui/button/Button"
import { SessionNotices } from "./SessionNotices"
import { allAnswered, hasPreview, isAnswered, type QuestionMode } from "../ui/question-sheet/round"

// Codex calls whose keys were partly typed. Module-level so leaving the page and coming back keeps Submit off.
const stoppedCalls = new Set<string>()

/** The first open card, docked above the banner. The caller keys it by card id, so a new card starts a fresh draft. */
function CardSheet({
  session,
  card,
  lastMessage,
  post,
  refetch,
  hold,
  crowded,
  onScreen,
}: {
  /** The chat owns the screen, as a released card unmounts this sheet. */
  onScreen: () => void
  session: SessionInfo
  card: QuestionCard
  /** A failure banner or the first-prompt row takes height beside the card. */
  crowded: boolean
  lastMessage?: string
  post: PostAnswer
  refetch: () => void
  /** Asks the chat to keep this sheet when it stops listing the card, or to let it go. */
  hold: (on: boolean) => void
}) {
  const { draft, setAnswers, setIndex, clear } = useRoundDraft(session.id, card.id)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState("")
  // Codex typed some keys and stopped: another Submit would type the rest on top of them.
  const [stopped, setStopped] = useState(() => stoppedCalls.has(card.id))
  const cards = sheetCardsOf(card)
  // With the composer hidden, the card takes what the keyboard leaves instead of half the layout viewport.
  const typing = useTypingInSheet()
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

  const send = async (
    answers: SessionAnswer[],
    extra?: { release?: boolean; chat_about?: boolean },
  ) => {
    if (pending) return
    setPending(true)
    setError("")
    // From now, as the chat can drop the card while the keys are still being typed.
    if (claude) hold(true)
    try {
      const res = await post({
        id: session.id,
        source: card.source,
        card_id: card.id,
        answers,
        ...extra,
        last_message: lastMessage,
      })
      if (res.refused) {
        if (res.reason === ReasonCodexNotReady)
          setError("Codex is not ready for the answer yet. Retry in a moment.")
        else if (res.reason === ReasonCodexStopped) {
          stoppedCalls.add(card.id)
          setStopped(true)
          setError("Codex took part of the answer and stopped. Open Screen to finish it.")
        } else setError(res.message ?? "The answer was refused.")
        if (res.reason === ReasonStale) {
          hold(false)
          refetch()
        }
      } else {
        hold(false)
        clear()
        refetch()
        if (extra?.release) onScreen()
      }
    } catch {
      setError("Could not send the answer. Try again.")
    } finally {
      setPending(false)
    }
  }

  return (
    <Box
      display="flex"
      flexDirection="column"
      gap="2"
      maxH={typing ? undefined : preview ? "70dvh" : "50dvh"}
      minH="0"
      // A preview card, or any card with a row or banner beside it, can push what follows under the composer, so it gives way on a short screen.
      flex={typing || preview || crowded ? "0 1 auto" : "none"}
    >
      <QuestionSheet
        round={cards}
        answers={draft.answers}
        onAnswers={setAnswers}
        initialIndex={draft.index}
        onIndex={setIndex}
        mode={mode}
        onChatAbout={noted && preview ? () => send(drafted(), { chat_about: true }) : undefined}
      />
      {error && <Text role="alert">{error}</Text>}
      <Box
        data-mock-part="actions"
        display="flex"
        gap="2"
        justifyContent="flex-end"
        flexWrap="wrap"
      >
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
          disabled={!ready || pending || stopped}
          onClick={() => ready && send(drafted())}
        >
          Submit
        </Button>
      </Box>
    </Box>
  )
}

/**
 * The card the sheet shows: the first one listed, else a held dialog card while its session stays blocked. The server
 * lists no card for a screen it cannot read, so a refused answer would otherwise vanish with its error.
 */
function useSheetCard(session: SessionInfo, listed?: QuestionCard) {
  const [held, setHeld] = useState<{ session: string; card: QuestionCard }>()
  const blocked = session.status.state === SessionBlocked
  if (held && (held.session !== session.id || (listed ? listed.id !== held.card.id : !blocked)))
    setHeld(undefined)
  const kept = held?.session === session.id && blocked ? held.card : undefined
  const card = listed ?? kept
  const hold = (on: boolean) => setHeld(on && card ? { session: session.id, card } : undefined)
  return { card, hold }
}

/** A blocked notice repeats a Claude dialog or permission sheet, so only one area acts. Codex question sheets keep the notice. */
function sheetCoversBlock(kind: string, card?: QuestionCard): boolean {
  return (
    kind === FailureKindBlocked &&
    !!card &&
    (card.source === CardSourceClaudeDialog || card.source === CardSourcePermission)
  )
}

/** The chat of a Claude or Codex session on the Agents page: the messages, a plain Working row, the question sheet and the failure notice. */
export function AgentChat({
  session,
  chat,
  refetch,
  post = postAnswer,
}: {
  session: SessionInfo
  chat: SessionChatResponse
  refetch: () => void
  post?: PostAnswer
}) {
  const busy = session.status.state === "working" && !session.status.background
  const failure = visibleFailure(session.failure)
  const tail = tailCard(session)
  const listed = chat.questions[0]
  const { card, hold } = useSheetCard(session, listed)
  // By session id, so switching chats does not carry an open screen over.
  const [screenFor, setScreenFor] = useState<string>()
  const banner = failure && !sheetCoversBlock(failure.kind, listed) ? failure : undefined
  return (
    <FileLinkProvider base={{ session: session.id }} recheckKey={chat.messages.at(-1)?.id}>
      {/* Sized by its content first, so the "No messages yet" row beside it cannot squeeze a card and banner under the composer. */}
      <Box display="flex" flexDirection="column" gap="3" flex="1 1 auto" minH="0">
        <ChatMessages
          chat={chat}
          sessionId={session.id}
          end={<SwitchLine session={session} />}
          showTools
          bottom={
            <WorkingCard
              working={busy ? {} : undefined}
              tasks={chat.tasks}
              current={chat.current}
              others={chat.others}
              sessionId={session.id}
            />
          }
        />
        {session.first_prompt_pending && (
          <Text role="status" fontSize="sm" color="fg.muted">
            Starting the agent. Your first prompt is sent as soon as it is ready.
          </Text>
        )}
        {card && (
          <CardSheet
            key={card.id}
            session={session}
            card={card}
            lastMessage={chat.messages.at(-1)?.id}
            post={post}
            refetch={refetch}
            hold={hold}
            crowded={!!banner || !!session.first_prompt_pending}
            onScreen={() => setScreenFor(session.id)}
          />
        )}
        {screenFor === session.id && (
          <ScreenModal
            target={session.id}
            session={session}
            onClose={() => setScreenFor(undefined)}
          />
        )}
        <SessionNotices session={session} onScreen={() => setScreenFor(session.id)} />
        {!failure && tail === "blocking" && <BlockingCard session={session} onDone={refetch} />}
        {!failure && tail === "delivery" && <DeliveryCard session={session} onDone={refetch} />}
        {banner && (
          <FailureBanner
            failure={banner}
            session={session}
            lastMessage={chat.messages.at(-1)?.id}
            onStale={refetch}
            newSession={false}
            address=""
          />
        )}
      </Box>
    </FileLinkProvider>
  )
}
