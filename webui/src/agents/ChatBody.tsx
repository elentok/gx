import { Box, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState, type ComponentProps, type ReactNode } from "react"
import { useConnectionContext, useConnectionState } from "../connection"
import { hasChat, useSessionChat, waitingOf, type FetchChat } from "../design/chat"
import { workingCardSlot } from "../page/design/workingCardSlot"
import { FailureBanner, needsTranscript, visibleFailure } from "../page/design/FailureBanner"
import { NoChatNotice } from "../page/design/NoChatNotice"
import type { FetchScreen } from "../design/screen"
import { switchRunning } from "../page/design/modelSwitch"
import { isTriage, promptable } from "../design/view"
import {
  FailureKindCrashed,
  type PromptFile,
  type SessionInfo,
  type SlideContext,
} from "../generated/server"
import { useRestartSession } from "./useRestartSession"
import { useWide } from "../useWide"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import { ViewSwitch } from "../page/stepped/ViewSwitch"
import { AgentChat, roundCounts } from "./AgentChat"
import { AgentComposer } from "./AgentComposer"
import { ChatLinks } from "./ChatLinks"
import { useChatProgress } from "./ChatProgress"
import { isChat } from "./sessionWrites"
import { focusPrompt, useFocusRequest, useSwitchFocus } from "./promptFocus"
import { loginHoldLine, stateLabel } from "./rules"
import type { SessionActions } from "./SessionActions"
import { useAgentChatView } from "./useAgentChatView"

/** The parts of the caller's header that depend on chat state. */
export type ChatHeaderParts = {
  links: ReactNode
  promote: ComponentProps<typeof SessionActions>["promote"]
  /** Absent without a step list, and when condensed. */
  progress: ReactNode
  /** The tab row with the caller's menu beside it, which takes the header's place. Only with `tabs`. */
  row?: (menu: ReactNode) => ReactNode
}

function NoChat({
  session,
  fetchScreen,
  onRestart,
  onNewChat,
}: {
  session: SessionInfo
  fetchScreen?: FetchScreen
  onRestart?: ComponentProps<typeof FailureBanner>["onRestart"]
  onNewChat?: () => void
}) {
  const failure = visibleFailure(session.failure)
  return (
    <>
      {failure && !needsTranscript(failure) && (
        <FailureBanner
          failure={failure}
          session={session}
          newSession={false}
          onRestart={failure.kind === FailureKindCrashed ? onRestart : undefined}
          onNewChat={onNewChat}
          address=""
        />
      )}
      <NoChatNotice
        text="Chat works for Claude and Codex chats only."
        session={session}
        fetchScreen={fetchScreen}
      />
    </>
  )
}

export const OFFLINE_REASON = "Offline. Send turns on when gx reconnects."

/** Why Send is off, first match wins; nothing when the composer may send. */
function sendReason(s: SessionInfo, connected: boolean): string | undefined {
  const state = s.status.state
  if (!connected) return OFFLINE_REASON
  if (!hasChat(s.harness)) return "Sending works for Claude and Codex chats only"
  if (state === "exited") return "Exited. Restore it to send."
  if (switchRunning(s)) return "Switching model. Send turns on when the new agent is idle."
  if (!promptable(s)) {
    return `${stateLabel(s)}. Send turns on when the chat is idle.`
  }
}

/** The composer's reason line: Send is already replaced or explained elsewhere while working or blocked. */
function composerReason(s: SessionInfo, connected: boolean): string | undefined {
  const state = s.status.state
  if (connected && s.login_hold) return loginHoldLine(s)
  if (connected && (state === "working" || state === "blocked")) return undefined
  return sendReason(s, connected)
}

/** Which kind of gx-driven agent this is; undefined for a plain session. */
function drivenKind(s: SessionInfo): "Queue" | "Design" | "Triage" | undefined {
  if (s.queue) return "Queue"
  if (s.design) return "Design"
  if (isTriage(s)) return "Triage"
}

/** The composer stays off for a gx-driven agent until a person confirms; selecting another session resets it. */
function useComposerUnlock(session: SessionInfo) {
  const [unlockedId, setUnlockedId] = useState<string>()
  useEffect(() => {
    setUnlockedId((cur) => (cur === session.id ? cur : undefined))
  }, [session.id])
  const kind = drivenKind(session)
  return {
    kind,
    locked: kind !== undefined && unlockedId !== session.id,
    unlock: () => setUnlockedId(session.id),
  }
}

function UnlockPrompt({
  kind,
  onConfirm,
  onCancel,
}: {
  kind: string
  onConfirm: () => void
  onCancel: () => void
}) {
  return (
    <Modal label={`Turn on composer for ${kind} agent`} onClose={onCancel} maxW="sm">
      <Text>gx is driving this agent. Turn on the composer for this {kind} agent anyway?</Text>
      <Box display="flex" gap="2" justifyContent="flex-end">
        <Button emphasis="secondary" onClick={onCancel} autoFocus>
          Cancel
        </Button>
        <Button onClick={onConfirm}>Turn on composer</Button>
      </Box>
    </Modal>
  )
}

/** A presentation's tabs below the desktop width. */
export type SlideTabs = {
  /** "Slides" shows. */
  on: boolean
  onChange: (on: boolean) => void
  content: ReactNode
}

/** A session's chat under the caller's header: messages, progress and composer. */
export function ChatBody({
  session,
  fetchChat,
  fetchScreen,
  condensed,
  header,
  slide,
  onRestart,
  onNewChat,
  tabs,
  loadsBare,
}: {
  /** Draws only the spinner while the chat is read: no header or message box. A tab row stays. */
  loadsBare?: boolean
  /** Puts the chat behind a "Chat" tab beside a "Slides" one, in place of the header. */
  tabs?: SlideTabs
  /** Replaces the Agents page's Restart, which leaves the page. */
  onRestart?: ComponentProps<typeof FailureBanner>["onRestart"]
  onNewChat?: () => void
  /** The presentation slide on screen, sent with the composer's messages. */
  slide?: SlideContext
  session: SessionInfo
  fetchChat?: FetchChat
  fetchScreen?: FetchScreen
  /** Progress is the line above the message box, which opens a sheet, at every width. */
  condensed?: boolean
  header: (parts: ChatHeaderParts) => ReactNode
}) {
  const conn = useConnectionContext()
  const { connected } = useConnectionState(conn)
  const chatty = hasChat(session.harness)
  const { kind, locked, unlock } = useComposerUnlock(session)
  const wide = useWide()
  const restartAway = useRestartSession()
  const restart = onRestart ?? restartAway
  const composerLocked = locked && !session.login_hold
  const insetActions = !wide && chatty && !composerLocked
  const [confirming, setConfirming] = useState(false)
  const {
    detail: chat,
    notFound,
    refetch,
  } = useSessionChat(chatty ? session.id : undefined, conn, fetchChat)
  // Prompts the server took that the transcript has not shown yet; each leaves once the chat has one more copy of its text.
  // Each sits right after the message that was last when it was sent, so replies that stream in land below it.
  const [echoed, setEchoed] = useState<
    (EchoPrompt & { sessionId: string; conversationId: string; seen: number; after?: string })[]
  >([])
  // Codex clears its screen before it reports the new conversation id. Keep the old transcript hidden during that gap.
  const [cleared, setCleared] = useState<{ sessionId: string; conversationId: string }>()
  const historyCleared =
    session.harness === "codex" &&
    cleared?.sessionId === session.id &&
    cleared.conversationId === chat?.conversation_id
  const messages = historyCleared ? [] : (chat?.messages ?? [])
  // An echo belongs to the conversation it was sent in: /clear starts a new one whose first message is its own /clear,
  // so the old count would never be passed and the echo would stay.
  const waiting = echoed.filter(
    (e) =>
      e.sessionId === session.id &&
      (e.conversationId === "" || e.conversationId === chat?.conversation_id) &&
      echoMatches(messages, e) <= e.seen,
  )
  const shown =
    chat && (historyCleared || waiting.length > 0)
      ? { ...chat, messages: withEchoes(messages, waiting) }
      : chat
  const chatView = useAgentChatView({
    session,
    chat: shown ?? undefined,
    refetch,
    tabs: tabs && { slides: tabs.on },
  })
  const composer = useRef<HTMLDivElement>(null)
  useSwitchFocus(session.id, composer)
  const focusInput = () => {
    if (chatView.view === "questions") chatView.wantAnswer()
    else focusPrompt(composer)
  }
  // Which one takes focus depends on the view, so the request waits for the chat, unless none will come.
  useFocusRequest(!chatty || notFound || !!shown, focusInput)
  const progress = useChatProgress({
    sessionId: session.id,
    name: session.name || session.id,
    list: chatty && isChat(session) ? session.progress : undefined,
    chat: shown ?? undefined,
    refetch,
    connected,
    focusFallback: focusInput,
    condensed,
  })
  const bare = !!loadsBare && chatty && !shown && !notFound
  return (
    <Box display="flex" flexDirection="column" height="100%" minH="0">
      {bare && !tabs
        ? null
        : header({
            row:
              tabs &&
              ((menu) => (
                <ViewSwitch
                  view={tabs.on ? "slides" : chatView.view}
                  onView={(next) => {
                    tabs.onChange(next === "slides")
                    if (next !== "slides") chatView.onView(next)
                  }}
                  withStatus={false}
                  slides
                  waiting={chatView.unseen}
                  round={chatView.open && roundCounts(chatView.open)}
                  menu={menu}
                />
              )),
            promote:
              kind === undefined
                ? {
                    lastMessage: chat?.messages.at(-1)?.id,
                    hasMessages: (chat?.messages.length ?? 0) > 0,
                    connected: connected && chatty,
                    reason: sendReason(session, connected),
                    onStale: refetch,
                  }
                : undefined,
            links: chatty && isChat(session) && (
              <ChatLinks
                key={session.id}
                sessionId={session.id}
                chat={chat ?? undefined}
                notFound={notFound}
                refetch={refetch}
                connected={connected}
                starredOnly={historyCleared}
              />
            ),
            progress: progress.button,
          })}
      {tabs?.on && tabs.content}
      {/* Hidden under Slides, not unmounted, so the typed text stays. The messages do unmount, so they open at their end. */}
      <Box display={tabs?.on ? "none" : "flex"} flex="1" minH="0">
        <Box display="flex" flexDirection="column" flex="1" minW="0" minH="0">
          {tabs?.on ? null : chatty ? (
            shown ? (
              <AgentChat
                session={session}
                chat={shown}
                refetch={refetch}
                onRestart={restart}
                onNewChat={onNewChat}
                view={chatView}
                noSwitch={!!tabs}
              />
            ) : (
              // Fills the chat area while it loads, so the composer stays at the bottom instead of jumping down.
              <Box
                flex="1"
                minH="0"
                display="flex"
                alignItems="center"
                justifyContent="center"
                role={notFound ? undefined : "progressbar"}
                aria-label={notFound ? undefined : "Loading chat"}
              >
                {!notFound && <Spinner size="xl" borderWidth="3px" color="tone.muted.fg" />}
              </Box>
            )
          ) : (
            <>
              <NoChat
                session={session}
                fetchScreen={fetchScreen}
                onRestart={restart}
                onNewChat={onNewChat}
              />
              <Box flex="1" />
            </>
          )}
          {confirming && kind && (
            <UnlockPrompt
              kind={kind}
              onCancel={() => setConfirming(false)}
              onConfirm={() => {
                unlock()
                setConfirming(false)
              }}
            />
          )}
          {!bare && progress.line}
          {progress.sheet}
          {/* Hidden, not unmounted, so the draft stays. A bare load is before there is a draft. */}
          <Box ref={composer} display={bare ? "none" : "contents"} {...chatView.composerEvents}>
            <AgentComposer
              session={historyCleared ? { ...session, usage: undefined } : session}
              insetActions={insetActions}
              questions={chatView.view === "questions"}
              workingCard={workingCardSlot(session.id, {
                activity: shown ?? undefined,
                // The Questions view already shows the question, so the card does not say it again.
                waiting:
                  chatView.view === "chat"
                    ? waitingOf(shown, () => chatView.onView("questions"))
                    : undefined,
              })}
              onInterruptConfirm={chatView.onInterruptConfirm}
              connected={connected && chatty && !locked && !session.login_hold}
              lastMessage={chat?.messages.at(-1)?.id}
              onStale={refetch}
              slide={slide}
              onSent={(sent, ids, queued, files, sentSlide) => {
                chatView.toChat()
                if (queued) return
                // `ids` is the whole payload; files never show in the image grid.
                const images = ids.filter((id) => !files.some((f) => f.id === id))
                const echo = {
                  text: stripChips(sent),
                  images,
                  files,
                  ...(sentSlide && { slides: [sentSlide] }),
                }
                if (session.harness === "codex" && echo.text === "/clear" && ids.length === 0) {
                  setCleared({ sessionId: session.id, conversationId: chat?.conversation_id ?? "" })
                  setEchoed((all) => all.filter((e) => e.sessionId !== session.id))
                  return
                }
                setEchoed((all) => [
                  ...all,
                  {
                    ...echo,
                    sessionId: session.id,
                    conversationId: chat?.conversation_id ?? "",
                    seen: echoMatches(chat?.messages ?? [], echo),
                    after: chat?.messages.at(-1)?.id,
                  },
                ])
              }}
              reason={composerReason(session, connected)}
              // A held agent gets the plain box, off: turning it on would still send nothing.
              onUnlock={composerLocked ? () => setConfirming(true) : undefined}
              crashed={session.failure?.kind === FailureKindCrashed}
            />
          </Box>
        </Box>
        {progress.column}
      </Box>
    </Box>
  )
}

export type EchoPrompt = {
  text: string
  images: string[]
  files?: PromptFile[]
  slides?: SlideContext[]
}

// The transcript text carries "[Image #N]" chips the sent text does not, and stores it trimmed, so both sides drop the chips and the edges.
const stripChips = (text: string) => text.replace(/\[Image #\d+\]/g, "").trim()

// Whitespace runs collapse for matching only: the transcript can store "2.  x" as "2. x", and an echo that misses its message shows twice.
const sameText = (a: string, b: string) => a.replace(/\s+/g, " ") === b.replace(/\s+/g, " ")

// How many transcript messages are this prompt. A slash command shows up as a "command" message, so it counts too. A prompt of only images
// and files has no text to match, so it matches the textless prompts with the same counts of both.
export function echoMatches(
  messages: { kind: string; text?: string; images?: unknown[]; files?: unknown[] }[],
  e: EchoPrompt,
): number {
  const files = e.files?.length ?? 0
  return messages.filter((m) => {
    if (m.kind !== "prompt" && m.kind !== "command") return false
    const text = stripChips(m.text ?? "")
    return e.text === "" && e.images.length + files > 0
      ? text === "" &&
          (m.images?.length ?? 0) === e.images.length &&
          (m.files?.length ?? 0) === files
      : sameText(text, e.text)
  }).length
}

// Puts each echo after its anchor message, in send order. An echo sent into an empty chat goes first; one whose anchor is gone goes last.
export function withEchoes<M extends { id: string }>(
  messages: M[],
  echoes: (EchoPrompt & { after?: string })[],
): M[] {
  const echo = (e: EchoPrompt, i: number) =>
    ({
      id: `echo-${i}`,
      role: "person",
      kind: "prompt",
      text: e.text,
      at: "",
      ...(e.images.length > 0 && { images: e.images.map((id) => ({ id })) }),
      ...(e.files?.length && { files: e.files }),
      slides: e.slides,
    }) as unknown as M
  const known = new Set(messages.map((m) => m.id))
  const out: M[] = []
  echoes.forEach((e, i) => {
    if (e.after === undefined) out.push(echo(e, i))
  })
  for (const m of messages) {
    out.push(m)
    echoes.forEach((e, i) => {
      if (e.after === m.id) out.push(echo(e, i))
    })
  }
  echoes.forEach((e, i) => {
    if (e.after !== undefined && !known.has(e.after)) out.push(echo(e, i))
  })
  return out
}
