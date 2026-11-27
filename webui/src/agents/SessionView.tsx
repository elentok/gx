import { Box, Link, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useState, type ComponentProps } from "react"
import { useNavigate } from "react-router"
import { useConnectionContext, useConnectionState } from "../connection"
import { hasChat, useSessionChat, type FetchChat } from "../design/chat"
import { FailureBanner, needsTranscript, visibleFailure } from "../design/FailureBanner"
import { ScreenModal } from "../design/ScreenModal"
import type { FetchScreen } from "../design/screen"
import { switchRunning } from "../design/modelSwitch"
import { useTypingInSheet } from "../design/useTypingInSheet"
import { designOf, isTriage, promptable } from "../design/view"
import type { SessionInfo } from "../generated/server"
import { designHref, triageHref } from "../hrefs"
import { useDevice, useWide } from "../useWide"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { Modal } from "../ui/modal/Modal"
import { PageHeader } from "../page/PageHeader"
import { AgentChat } from "./AgentChat"
import { AgentComposer } from "./AgentComposer"
import { stateLabel, statusMark } from "./rules"
import { StatusMark } from "./SessionGlyphs"
import { SessionActions } from "./SessionActions"

function DesignLink({ map, ml }: { map: string; ml?: string }) {
  return (
    <Link fontSize="sm" ml={ml} color="tone.running.fg" href={designHref(map)}>
      Open design page →
    </Link>
  )
}

function TriageLink({ project }: { project: string }) {
  return (
    <Link fontSize="sm" color="tone.running.fg" href={triageHref(project)}>
      Open triage page →
    </Link>
  )
}

function SessionHeader({
  session: s,
  promote,
}: {
  session: SessionInfo
  promote: ComponentProps<typeof SessionActions>["promote"]
}) {
  const navigate = useNavigate()
  const actions = (
    <SessionActions session={s} onRemoved={() => navigate("/agents")} promote={promote} />
  )
  const { tone } = statusMark(s)
  const map = designOf(s)
  const wide = useWide()
  // With the keyboard up the header would take the height the chat needs; it returns when the keyboard closes.
  const keyboardOpen = useKeyboardOpen()
  const device = useDevice()
  const compact = keyboardOpen && device !== "desktop"
  return (
    <Box as="header" display={compact ? "none" : undefined}>
      <PageHeader
        title={s.name || s.id}
        subtitle={wide ? `Chat · ${s.project}` : `Chat · ${s.project} · ${stateLabel(s)}`}
        actions={
          <>
            <StatusMark session={s} />
            {map && <DesignLink map={map} />}
            {isTriage(s) && <TriageLink project={s.project} />}
            {actions}
          </>
        }
        metaFlush={!wide}
        meta={
          <Box display="flex" alignItems="center" flexWrap="wrap" gap="2">
            {wide && (
              <Chip tone={tone} fontSize="12.5px" outlined={false}>
                {stateLabel(s)}
              </Chip>
            )}
            {wide && (
              <Text as="span" fontSize="sm" color="text.dim">
                {s.dir}
              </Text>
            )}
            {wide && s.ticket && (
              <Text as="span" fontSize="sm" color="text.dim">
                {s.ticket}
              </Text>
            )}
          </Box>
        }
      />
    </Box>
  )
}

/** A non-Claude session has no transcript, so its screen is the only thing to read. */
function NoChat({ session, fetchScreen }: { session: SessionInfo; fetchScreen?: FetchScreen }) {
  const [screen, setScreen] = useState(false)
  const failure = visibleFailure(session.failure)
  return (
    <>
      {failure && !needsTranscript(failure) && (
        <FailureBanner failure={failure} session={session} newSession={false} address="" />
      )}
      <Box
        display="flex"
        alignItems="center"
        justifyContent="space-between"
        gap="3"
        flexWrap="wrap"
        borderWidth="1px"
        borderRadius="box"
        px="3"
        py="2"
      >
        <Text color="text.muted" fontSize="sm">
          Chat works for Claude and Codex chats only.
        </Text>
        <Button emphasis="secondary" onClick={() => setScreen(true)}>
          Show screen
        </Button>
        {screen && (
          <ScreenModal
            target={session.id}
            fetcher={fetchScreen}
            keys={!session.queue}
            onClose={() => setScreen(false)}
          />
        )}
      </Box>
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
  const [confirming, setConfirming] = useState(false)
  const typingInSheet = useTypingInSheet()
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
      />
      {chatty && chat && chat.messages.length === 0 && !chat.archived && !chat.unreadable && (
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
      {chatty ? (
        shown ? (
          <AgentChat session={session} chat={shown} refetch={refetch} />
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
          <NoChat session={session} fetchScreen={fetchScreen} />
          <Box flex="1" />
        </>
      )}
      {locked && (
        <Box display="flex" alignItems="center" gap="2" flexWrap="wrap">
          <Text fontSize="sm" color="text.dim">
            gx is driving this agent, so the composer is off.
          </Text>
          <Button emphasis="secondary" onClick={() => setConfirming(true)}>
            Turn on composer
          </Button>
        </Box>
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
      {/* Hidden, not unmounted, so the draft stays. */}
      <Box display={typingInSheet ? "none" : "contents"}>
        <AgentComposer
          session={session}
          connected={connected && chatty && !locked}
          lastMessage={chat?.messages.at(-1)?.id}
          onStale={refetch}
          onSent={(sent, images) => {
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
          reason={locked ? undefined : composerReason(session, connected)}
        />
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
