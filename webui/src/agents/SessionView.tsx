import { Box, Link, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState, type ComponentProps, type ReactNode } from "react"
import { useNavigate } from "react-router"
import {
  placementOf,
  useConnectionContext,
  useConnectionState,
  useSnapshotField,
} from "../connection"
import { StarMark } from "../ui/Star"
import { hasChat, useSessionChat, waitingOf, type FetchChat } from "../design/chat"
import { workingCardSlot } from "../page/design/workingCardSlot"
import { FailureBanner, needsTranscript, visibleFailure } from "../page/design/FailureBanner"
import { NoChatNotice } from "../page/design/NoChatNotice"
import type { FetchScreen } from "../design/screen"
import { switchRunning } from "../page/design/modelSwitch"
import { designOf, isTriage, promptable } from "../design/view"
import { FailureKindCrashed, type SessionInfo } from "../generated/server"
import { useRestartSession } from "./useRestartSession"
import { designHref } from "../hrefs"
import { useDevice, useWide } from "../useWide"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import { PageHeader } from "../page/PageHeader"
import { AgentChat } from "./AgentChat"
import { AgentComposer } from "./AgentComposer"
import { ChatLinks } from "./ChatLinks"
import { useChatProgress } from "./ChatProgress"
import { isChat } from "./sessionWrites"
import { focusPrompt, useFocusRequest, useSwitchFocus } from "./promptFocus"
import { tildePath } from "./homePath"
import { loginHoldLine, stateLabel } from "./rules"
import { StatusMark } from "./SessionGlyphs"
import { SessionActions } from "./SessionActions"
import { useAgentChatView } from "./useAgentChatView"

function DesignLink({ map, ml }: { map: string; ml?: string }) {
  return (
    <Link fontSize="sm" ml={ml} color="tone.running.fg" href={designHref(map)}>
      Open design page →
    </Link>
  )
}

function SessionHeader({
  session: s,
  promote,
  links,
  progress,
}: {
  session: SessionInfo
  promote: ComponentProps<typeof SessionActions>["promote"]
  links: ReactNode
  progress: ReactNode
}) {
  const navigate = useNavigate()
  const starred = useSnapshotField((snap) => placementOf(snap, s.id)?.starred)
  const actions = (
    <SessionActions session={s} onRemoved={() => navigate("/agents")} promote={promote} />
  )
  const home = useSnapshotField((snap) => snap.home)
  const map = designOf(s)
  const wide = useWide()
  // With the keyboard up the header would take the height the chat needs; it returns when the keyboard closes.
  const keyboardOpen = useKeyboardOpen()
  const device = useDevice()
  const compact = keyboardOpen && device !== "desktop"
  const parts = ["Chat", s.project, ...(wide ? [] : [stateLabel(s)]), tildePath(s.dir, home)]
  const subtitle = (s.ticket ? [...parts, s.ticket] : parts).join(" · ")
  return (
    <Box as="header" data-mock-part="page-header" display={compact ? "none" : undefined}>
      <PageHeader
        title={s.name || s.id}
        inline={starred ? <StarMark /> : undefined}
        subtitle={subtitle}
        wrapSubtitle
        separator
        actions={
          <>
            <StatusMark session={s} />
            {map && <DesignLink map={map} />}
            {links}
            {progress}
            {actions}
          </>
        }
      />
    </Box>
  )
}

function NoChat({
  session,
  fetchScreen,
  onRestart,
}: {
  session: SessionInfo
  fetchScreen?: FetchScreen
  onRestart?: ComponentProps<typeof FailureBanner>["onRestart"]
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

/** Why Send is off, first match wins; nothing when the composer may send. */
function sendReason(s: SessionInfo, connected: boolean): string | undefined {
  const state = s.status.state
  if (!connected) return "Offline. Send turns on when gx reconnects."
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

/** The main column for a selected session: its header, chat and composer. */
export function SessionView({
  session,
  fetchChat,
  fetchScreen,
}: {
  session: SessionInfo
  fetchChat?: FetchChat
  fetchScreen?: FetchScreen
}) {
  const conn = useConnectionContext()
  const { connected } = useConnectionState(conn)
  const chatty = hasChat(session.harness)
  const { kind, locked, unlock } = useComposerUnlock(session)
  const wide = useWide()
  const restart = useRestartSession()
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
  const chatView = useAgentChatView({ session, chat: shown ?? undefined, refetch })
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
  })
  return (
    <Box display="flex" flexDirection="column" height="100%" minH="0">
      <SessionHeader
        session={session}
        promote={
          kind === undefined
            ? {
                lastMessage: chat?.messages.at(-1)?.id,
                hasMessages: (chat?.messages.length ?? 0) > 0,
                connected: connected && chatty,
                reason: sendReason(session, connected),
                onStale: refetch,
              }
            : undefined
        }
        links={
          chatty &&
          isChat(session) && (
            <ChatLinks
              key={session.id}
              sessionId={session.id}
              chat={chat ?? undefined}
              notFound={notFound}
              refetch={refetch}
              connected={connected}
              starredOnly={historyCleared}
            />
          )
        }
        progress={progress.button}
      />
      <Box display="flex" flex="1" minH="0">
        <Box display="flex" flexDirection="column" flex="1" minW="0" minH="0">
          {chatty ? (
            shown ? (
              <AgentChat
                session={session}
                chat={shown}
                refetch={refetch}
                onRestart={restart}
                view={chatView}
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
              <NoChat session={session} fetchScreen={fetchScreen} onRestart={restart} />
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
          {progress.line}
          {progress.sheet}
          {/* Hidden, not unmounted, so the draft stays. */}
          <Box ref={composer} display="contents" {...chatView.composerEvents}>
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
              onSent={(sent, images, queued) => {
                chatView.toChat()
                if (queued) return
                const echo = { text: stripChips(sent), images }
                if (session.harness === "codex" && echo.text === "/clear" && images.length === 0) {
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

export type EchoPrompt = { text: string; images: string[] }

// The transcript text carries "[Image #N]" chips the sent text does not, and stores it trimmed, so both sides drop the chips and the edges.
const stripChips = (text: string) => text.replace(/\[Image #\d+\]/g, "").trim()

// Whitespace runs collapse for matching only: the transcript can store "2.  x" as "2. x", and an echo that misses its message shows twice.
const sameText = (a: string, b: string) => a.replace(/\s+/g, " ") === b.replace(/\s+/g, " ")

// How many transcript messages are this prompt. A slash command shows up as a "command" message, so it counts too. An images-only prompt has
// no text to match, so it matches the images-only prompts with the same image count.
export function echoMatches(
  messages: { kind: string; text?: string; images?: unknown[] }[],
  e: EchoPrompt,
): number {
  return messages.filter((m) => {
    if (m.kind !== "prompt" && m.kind !== "command") return false
    const text = stripChips(m.text ?? "")
    return e.text === "" && e.images.length > 0
      ? text === "" && (m.images?.length ?? 0) === e.images.length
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
