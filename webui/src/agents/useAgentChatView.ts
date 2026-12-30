import { useLayoutEffect, useRef, useState, type FocusEvent } from "react"
import { postAnswer, type PostAnswer } from "../design/prompt"
import { readComposerDraft } from "../drafts"
import {
  SessionBlocked,
  type QuestionCard,
  type SessionChatResponse,
  type SessionInfo,
} from "../generated/server"
import type { ChatView } from "../page/stepped/ViewSwitch"
import { useOpenCard } from "./useOpenCard"
import { useRemembered } from "./useRemembered"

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

/**
 * Whether the composer has focus, and its Interrupt confirm is open. "overlay" is focus in a layer the composer
 * opened outside its own element, such as the large editor.
 */
function useComposerPresence() {
  const [focus, setFocus] = useState<"inline" | "overlay">()
  const [confirming, setConfirming] = useState(false)
  const events = {
    onFocus: (e: FocusEvent) => setFocus(e.currentTarget.contains(e.target) ? "inline" : "overlay"),
    onBlur: (e: FocusEvent) => {
      // A window that loses focus blurs the box, which stays the active element.
      if (e.relatedTarget === null && document.activeElement === e.target) return
      setFocus(undefined)
    },
  }
  return { focus, confirming, setConfirming, events }
}

/** Whether the Questions view has never shown for this session and card. */
function useUnseen(key: string, shows: boolean) {
  const [seen, setSeen] = useRemembered<ReadonlySet<string>>("chatView.seen", new Set())
  // After the commit, not during render: a render that is redone with the Chat pick never reached the reader.
  useLayoutEffect(() => {
    if (shows) setSeen((prev) => (prev.has(key) ? prev : new Set(prev).add(key)))
  }, [key, shows, setSeen])
  const forget = (gone: string) => setSeen((prev) => new Set([...prev].filter((k) => k !== gone)))
  return { unseen: !shows && !seen.has(key), forget }
}

/**
 * The open card of an Agents page chat and which of Questions and Chat shows. It sits above both the chat and
 * the composer, so a switch of views loses nothing.
 */
export function useAgentChatView({
  session,
  chat,
  refetch,
  post = postAnswer,
  tabs,
}: {
  session: SessionInfo
  chat?: SessionChatResponse
  refetch: () => void
  post?: PostAnswer
  /** Set where the views share a tab row with a presentation's Slides, which `slides` says is showing. */
  tabs?: { slides: boolean }
}) {
  const { card, hold } = useSheetCard(session, chat?.questions[0])
  // By session id, so switching chats does not carry an open screen over.
  const [screenFor, setScreenFor] = useState<string>()
  const openScreen = () => setScreenFor(session.id)
  // A round card's id is its labels and titles, so two chats can share one.
  const key = JSON.stringify([session.id, card?.id])
  const [pick, setPick] = useRemembered<
    { key: string; view: ChatView; byAnswer?: boolean } | undefined
  >("chatView.pick", undefined)
  // The card an accepted answer was for, until it leaves the list.
  const [answered, setAnswered] = useRemembered<{ session: string; key: string } | undefined>(
    "chatView.answered",
    undefined,
  )
  // The card whose first answer should take focus, until its sheet has done so.
  const [answerFor, setAnswerFor] = useState<string>()
  const composer = useComposerPresence()
  // Decided in the render that first sees a card: after the commit the composer is hidden and has lost focus.
  const [seen, setSeen] = useState(key)
  const [lastView, setLastView] = useState<ChatView>("chat")
  if (seen !== key) {
    setSeen(key)
    if (card) {
      // In a tab row a new card never changes the tab in view; its light says it is there.
      if (
        (tabs && lastView !== "questions") ||
        composer.confirming ||
        (composer.focus && readComposerDraft(session.id).trim())
      )
        setPick({ key, view: "chat" })
      else if (composer.focus === "inline") setAnswerFor(key)
    }
  }
  const shown = useRef({ sessionId: session.id, key })
  useLayoutEffect(() => {
    shown.current = { sessionId: session.id, key }
  }, [session.id, key])
  // Called when the server accepts a send. It picks Chat for the card open now, which for a prompt may have
  // arrived while the post was in flight. Once the reader is on another session it stores nothing, as that would
  // drop their pick there.
  const toChat = (byAnswer = false) => {
    if (shown.current.sessionId !== session.id) return
    setPick({ key: shown.current.key, view: "chat", byAnswer })
    if (byAnswer) setAnswered({ session: session.id, key: shown.current.key })
  }
  const open = useOpenCard({
    sessionId: session.id,
    card,
    lastMessage: chat?.messages.at(-1)?.id,
    post,
    refetch,
    hold,
    onScreen: openScreen,
    onAccepted: () => toChat(true),
  })
  // Derived, not stored, so it cannot go stale: a card opens in Questions, and the reader's pick holds for
  // that session and card only.
  const view: ChatView = !open ? "chat" : pick?.key === key ? pick.view : "questions"
  if (lastView !== view) setLastView(view)
  const { unseen, forget } = useUnseen(key, view === "questions" && !tabs?.slides)
  // A repeated dialog has the same id, so what the answer left behind ends with its card. A chat not read yet
  // lists nothing, which is not the card leaving.
  if (chat && answered?.session === session.id && answered.key !== key) {
    setAnswered(undefined)
    setPick((p) => (p?.byAnswer && p.key === answered.key ? undefined : p))
    forget(answered.key)
  }
  return {
    open,
    key,
    view,
    onView: (next: ChatView) => setPick({ key, view: next }),
    unseen,
    screenOpen: screenFor === session.id,
    openScreen,
    toChat,
    closeScreen: () => setScreenFor(undefined),
    answerWanted: answerFor === key,
    wantAnswer: () => setAnswerFor(key),
    answerFocused: () => setAnswerFor(undefined),
    composerEvents: composer.events,
    onInterruptConfirm: composer.setConfirming,
  }
}

export type AgentChatView = ReturnType<typeof useAgentChatView>
