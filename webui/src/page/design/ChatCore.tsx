import { Box, chakra, Text } from "@chakra-ui/react"
import { Fragment, useContext, useState, type ReactNode } from "react"
import { formatChatTime, type ChatTime } from "../../design/chatTime"
import { DayDivider, TimedEntry, useTimedNavigation, type TimedKey } from "../../design/chatTimed"
import { Button } from "../../ui/button/Button"
import { fetchArchive } from "../../design/chat"
import {
  SubagentCallFinished,
  SubagentCallRunning,
  type PromptFile,
  type SessionChatImage,
  type SessionChatMessage,
  type SessionChatResponse,
  type SessionChatSubagentCall,
} from "../../generated/server"
import { subagentHref } from "../../hrefs"
import { SubagentOriginContext } from "../../subagentOrigin"
import { FileChips } from "./FileChips"
import { FilePage } from "./FilePage"
import { ImageViewer } from "./ImageViewer"
import { withKeys } from "../../uniqueKeys"
import { sessionImageUrl } from "../../design/sessionImages"
import { LinkedText } from "../../files/LinkedText"
import { Markdown } from "../markdown/Markdown"
import { useFollowScroll } from "../../useFollowScroll"
import { ResizeInPlaceContext, ScrollBoxContext } from "../../pictures/ScrollBoxContext"
import { useBionicReading } from "../../bionicReading"

// The part of the chat both the Design page and the Agents page show: the scrolling messages and the working row.

const MAX_THUMBS = 3

/** How many of the newest messages a chat mounts; "Show earlier" adds this many more. */
const CHAT_WINDOW = 60

// Layout by tile count (thumbnails plus the "+N" tile): the first of three takes the left column; four make a square.
const GRID_LAYOUT: Record<
  number,
  { cols: string; rows?: string; aspectRatio: string; tallFirst?: boolean }
> = {
  1: { cols: "1fr", aspectRatio: "4/3" },
  2: { cols: "1fr 1fr", aspectRatio: "2/1" },
  3: { cols: "2fr 1fr", rows: "1fr 1fr", aspectRatio: "3/2", tallFirst: true },
  4: { cols: "1fr 1fr", rows: "1fr 1fr", aspectRatio: "1/1" },
}

// Up to three thumbnails; the rest fold into a separate "+N" tile. A tap opens the full-size view at that image.
function ChatImageGrid({
  images,
  sessionId,
  part,
}: {
  images: SessionChatImage[]
  sessionId: string
  part?: string
}) {
  const [viewing, setViewing] = useState<number>()
  const shown = images.slice(0, MAX_THUMBS)
  const extra = images.length - shown.length
  const layout = GRID_LAYOUT[shown.length + (extra > 0 ? 1 : 0)]
  const tile = {
    w: "100%",
    h: "100%",
    minH: "0",
    borderRadius: "control",
    overflow: "hidden",
    display: "block",
    p: "0",
    border: "0",
    bg: "surface",
    cursor: "pointer",
  }
  return (
    <Box
      data-mock-part={part}
      display="grid"
      gap="1"
      gridTemplateColumns={layout.cols}
      gridTemplateRows={layout.rows}
      w="200px"
      maxW="100%"
      aspectRatio={layout.aspectRatio}
    >
      {withKeys(shown, (img) => img.id ?? "").map(({ item: img, index: i, key }) => (
        <Box
          as="button"
          key={key}
          aria-label={`Image ${i + 1} of ${images.length}`}
          onClick={() => setViewing(i)}
          gridRow={layout.tallFirst && i === 0 ? "1 / 3" : undefined}
          {...tile}
        >
          {img.id && !img.placeholder ? (
            <img
              src={sessionImageUrl(sessionId, img.id)}
              alt=""
              loading="lazy"
              decoding="async"
              style={{ width: "100%", height: "100%", objectFit: "cover", display: "block" }}
            />
          ) : (
            <Box data-testid="chat-image-placeholder" w="100%" h="100%" bg="border" />
          )}
        </Box>
      ))}
      {extra > 0 && (
        <Box
          as="button"
          aria-label={`${extra} more`}
          onClick={() => setViewing(MAX_THUMBS)}
          fontWeight="semibold"
          fontSize="lg"
          {...tile}
          display="flex"
          alignItems="center"
          justifyContent="center"
          bg="surface.raised"
        >
          {`+${extra}`}
        </Box>
      )}
      {viewing !== undefined && (
        <ImageViewer
          images={images}
          source={(img) => sessionImageUrl(sessionId, img.id ?? "")}
          start={viewing}
          mode="readOnly"
          onClose={() => setViewing(undefined)}
        />
      )}
    </Box>
  )
}

// A sent message's chips. A press opens that file, and the page steps through this message's files only.
function ChatFileList({ files, part }: { files: PromptFile[]; part?: string }) {
  const [viewing, setViewing] = useState<number>()
  return (
    <>
      <FileChips
        files={files.map((f) => ({ ...f, key: f.id }))}
        part={part}
        onOpen={(key) => setViewing(files.findIndex((f) => f.id === key))}
      />
      {viewing !== undefined && (
        <FilePage files={files} start={viewing} onClose={() => setViewing(undefined)} />
      )}
    </>
  )
}

function Separator({ children }: { children: string }) {
  return (
    <Text
      role="separator"
      textAlign="center"
      fontSize="xs"
      color="text.dim"
      borderBlockStart="1px solid"
      borderColor="border"
      pt="1"
    >
      {children}
    </Text>
  )
}

// The calls a tools run shows when the page hides tool calls.
const shownSubagentCalls = (m: SessionChatMessage) =>
  (m.subagent_calls ?? []).filter((c) => c.state !== SubagentCallRunning)

// Kinds Entry draws whatever their text.
const ALWAYS_DRAWN = new Set([
  "compacted",
  "interrupted",
  "conversation",
  "prompt",
  "command",
  "output",
])

// Whether Entry draws anything; the day dividers skip entries that draw nothing.
function rendersSomething(m: SessionChatMessage, showTools: boolean): boolean {
  if (m.kind === "tools") return showTools || shownSubagentCalls(m).length > 0
  return ALWAYS_DRAWN.has(m.kind) || !!m.text
}

// The mock capture refuses two rendered parts with one name: the first is bare, the next ones count from 2.
function partNumbering(name: string) {
  let n = 0
  return () => (++n === 1 ? name : `${name}-${n}`)
}

function Entry({
  m,
  showTools,
  sessionId,
  textPart,
  thumbsPart,
  filesPart,
}: {
  m: SessionChatMessage
  showTools: boolean
  sessionId: string
  textPart?: string
  thumbsPart?: string
  filesPart?: string
}) {
  const bionic = useBionicReading()
  if (m.kind === "compacted") return <Separator>Context compacted</Separator>
  if (m.kind === "interrupted") return <Separator>Turn interrupted</Separator>
  if (m.kind === "conversation") return <Separator>{m.text}</Separator>
  if (m.kind === "tools") {
    if (showTools) return <ToolCalls m={m} sessionId={sessionId} />
    return <SubagentCallList calls={shownSubagentCalls(m)} sessionId={sessionId} />
  }
  if (m.kind === "prompt" || m.kind === "command") {
    const images = m.images ?? []
    const hasImages = images.length > 0
    const slides = [...new Set(m.slides?.map((s) => `Slide ${s.number}`))].join(" · ")
    const files = m.files ?? []
    const attached = hasImages || files.length > 0
    return (
      <Box
        alignSelf="flex-end"
        maxW="85%"
        bg="surface.raised"
        border={attached ? "1px solid" : undefined}
        borderColor={attached ? "border" : undefined}
        borderRadius="box"
        px="3"
        py="2"
        fontSize="base"
        display="flex"
        flexDirection="column"
        gap="2"
      >
        {slides && (
          <Box as="span" fontSize="sm" color="text.muted">
            {slides}
          </Box>
        )}
        {hasImages && <ChatImageGrid images={images} sessionId={sessionId} part={thumbsPart} />}
        <ChatFileList files={files} part={filesPart} />
        {m.text && (
          <Box as="span" data-mock-part={textPart} whiteSpace="pre-wrap">
            <LinkedText bionic={bionic}>{m.text}</LinkedText>
          </Box>
        )}
      </Box>
    )
  }
  if (m.kind === "output") return <CommandOutput text={m.text} />
  if (!m.text) return null
  return (
    <Markdown fontSize="base" bionic={bionic} pictures={m.role === "agent" && m.kind === "text"}>
      {m.text}
    </Markdown>
  )
}

// A run of tool calls, folded: the count in the summary, one line per call (shell commands, files) when opened.
// The lines mount only once the run is opened: a closed <details> still keeps its children in the DOM, and a
// long chat has hundreds of calls (each line also queues file lookups).
function CallLine({ children, marked }: { children: ReactNode; marked?: boolean }) {
  return (
    <Box
      as="li"
      whiteSpace="pre-wrap"
      wordBreak="break-all"
      borderInlineStart="2px solid"
      borderColor={marked ? "tone.running.fg" : "border"}
      color={marked ? "text.muted" : undefined}
      px="2.5"
    >
      {children}
    </Box>
  )
}

const CALL_LIST_PROPS = {
  as: "ul",
  listStyleType: "none",
  m: "0",
  p: "0",
  fontFamily: "mono",
  display: "flex",
  flexDirection: "column",
  gap: "0.5",
} as const

// "Agent · <type> · " is plain text; on a linked line the description and the arrow open the subagent's page.
// A running subagent is reached from the working card, so the parent's log links it only once it finishes.
// A call with no state comes from the subagent page, which has no card, so it links.
function SubagentCallLine({
  call,
  sessionId,
}: {
  call: SessionChatSubagentCall
  sessionId: string
}) {
  const origin = useContext(SubagentOriginContext)
  const prefix = call.type ? `Agent · ${call.type} · ` : "Agent · "
  if (call.state && call.state !== SubagentCallFinished)
    return <CallLine marked>{`${prefix}${call.description ?? ""}`}</CallLine>
  return (
    <CallLine marked>
      {prefix}
      <chakra.a
        href={subagentHref(sessionId, call.call_id, origin)}
        color="tone.running.fg"
        textDecoration="none"
        _hover={{ textDecoration: "underline" }}
      >
        {`${call.description ?? ""} ↗`}
      </chakra.a>
    </CallLine>
  )
}

// Subagent calls shown outside a tool list: on a page that hides tool calls, and under a folded run.
function SubagentCallList({
  calls,
  sessionId,
}: {
  calls: SessionChatSubagentCall[]
  sessionId: string
}) {
  if (calls.length === 0) return null
  return (
    <Box {...CALL_LIST_PROPS} fontSize="xs" color="text.dim">
      {calls.map((c) => (
        <SubagentCallLine key={c.call_id} call={c} sessionId={sessionId} />
      ))}
    </Box>
  )
}

function ToolCalls({ m, sessionId }: { m: SessionChatMessage; sessionId: string }) {
  const [open, setOpen] = useState(false)
  const calls = m.calls ?? []
  const subagentCalls = m.subagent_calls ?? []
  const marks = new Map(subagentCalls.map((c) => [c.index, c]))
  const n = m.tool_count ?? calls.length
  // Not the link rule: a call with no state links, but must not repeat below a folded run.
  const below = open ? [] : subagentCalls.filter((c) => c.state === SubagentCallFinished)
  return (
    <Box display="flex" flexDirection="column" gap="1">
      <Box
        as="details"
        fontSize="xs"
        color="text.dim"
        data-testid="tool-calls"
        onToggle={(e) => setOpen((e.currentTarget as unknown as HTMLDetailsElement).open)}
      >
        <Box as="summary" cursor="pointer">
          {n === 1 ? "1 tool call" : `${n} tool calls`}
          {m.last_tool ? ` · last: ${m.last_tool}` : ""}
        </Box>
        {open && (
          <Box {...CALL_LIST_PROPS} mt="1">
            {withKeys(calls, (c) => c).map(({ key, item: c }, i) => {
              const mark = marks.get(i)
              return mark ? (
                <SubagentCallLine key={key} call={mark} sessionId={sessionId} />
              ) : (
                <CallLine key={key}>
                  <LinkedText>{c}</LinkedText>
                </CallLine>
              )
            })}
          </Box>
        )}
      </Box>
      {/* Outside the <details>: the browser hides everything in a folded one. */}
      <SubagentCallList calls={below} sessionId={sessionId} />
    </Box>
  )
}

const OUTPUT_LINE_LIMIT = 12

// Plain text on purpose: command output is not Markdown, so `*` and `#` must stay literal.
function CommandOutput({ text }: { text: string }) {
  const [expanded, setExpanded] = useState(false)
  const lines = text.split("\n")
  const cut = !expanded && lines.length > OUTPUT_LINE_LIMIT
  return (
    <Box
      alignSelf="flex-end"
      maxW="85%"
      display="flex"
      flexDirection="column"
      alignItems="flex-end"
      gap="1.5"
    >
      <Text
        as="pre"
        data-testid="command-output"
        w="max-content"
        maxW="100%"
        borderInlineStart="2px solid"
        borderColor="border"
        px="2.5"
        py="0.5"
        fontFamily="mono"
        fontSize="xs"
        lineHeight="1.65"
        color="text.dim"
        textAlign="left"
        whiteSpace="pre"
        overflow="hidden"
      >
        {cut ? `${lines.slice(0, OUTPUT_LINE_LIMIT).join("\n")}\n…` : text}
      </Text>
      {cut && (
        <Button size="sm" emphasis="ghost" tone="running" onClick={() => setExpanded(true)}>
          {`Show all (${lines.length} lines)`}
        </Button>
      )}
    </Box>
  )
}

// The messages scroll alone. They open at the newest one and follow the content as it grows (a new message,
// streamed text, a folded tool run, an image that loads) until the reader scrolls up.
function ChatScroller({
  children,
  topAnchor = false,
}: {
  children: ReactNode
  topAnchor?: boolean
}) {
  const { ref, innerRef, onScroll, resizeInPlace } = useFollowScroll()
  return (
    <Box
      ref={ref}
      flex="1"
      minH="0"
      overflowY="auto"
      // No sideways scroll: it would steal the swipe that opens the sidebar on a phone.
      overflowX="hidden"
      overflowWrap="anywhere"
      lineHeight="1.65"
      display="flex"
      flexDirection="column"
      onScroll={onScroll}
    >
      <Box ref={innerRef} flex="1 0 auto" display="flex" flexDirection="column" gap="6">
        {/* A short chat sits at the bottom, next to the composer; the spacer shrinks away once the chat scrolls. */}
        {!topAnchor && <Box flex="1" aria-hidden />}
        <ScrollBoxContext value={ref}>
          <ResizeInPlaceContext value={resizeInPlace}>{children}</ResizeInPlaceContext>
        </ScrollBoxContext>
      </Box>
    </Box>
  )
}

// The Codex notices. An archived rollout is decoded only when the person asks; the page load never does.
function CodexNotices({
  chat,
  sessionId,
  onDecoded,
}: {
  chat: SessionChatResponse
  sessionId: string
  onDecoded: (messages: SessionChatMessage[]) => void
}) {
  const [error, setError] = useState<string>()
  const decode = () => {
    setError(undefined)
    fetchArchive(sessionId).then(
      (r) =>
        r.kind === "ok"
          ? onDecoded(r.detail.messages)
          : setError("No archived rollout for this session."),
      (e: Error) => setError(e.message),
    )
  }
  return (
    <>
      {chat.archived && (
        <Box
          role="status"
          display="flex"
          alignItems="center"
          gap="3"
          flexWrap="wrap"
          fontSize="sm"
          color="text.muted"
        >
          <Text as="span">Codex archived this conversation</Text>
          <Button emphasis="secondary" onClick={decode}>
            Decode
          </Button>
          {error && (
            <Text as="span" color="tone.deadlocked.fg">
              {error}
            </Text>
          )}
        </Box>
      )}
      {chat.unreadable && (
        <Text role="status" fontSize="sm" color="text.muted">
          gx cannot read this Codex conversation
          {chat.codex_version && ` (Codex ${chat.codex_version})`}. The terminal and the agent are
          unaffected. Run `gx codex doctor`.
        </Text>
      )}
    </>
  )
}

/** The scrolling messages, then, below them and outside the scroll, the caller's bottom block. */
export function ChatMessages({
  chat,
  bottom,
  sessionId,
  showTools = false,
  head,
  tail,
  end,
  topAnchor = false,
  now = new Date(),
}: {
  /** The moment the day labels (Today, Yesterday) are measured from. */
  now?: Date
  /** A short log starts under the header, not at the bottom (the subagent page has no composer). */
  topAnchor?: boolean
  chat: SessionChatResponse
  /** The first entry of the log, above the messages. */
  head?: ReactNode
  /** Entries after the messages. */
  tail?: ReactNode
  /** The last entry, after `tail`. */
  end?: ReactNode
  /** Shows each folded run of tool calls; the Design page leaves them out. */
  showTools?: boolean
  /** The block under the log: the working card, or the subagent page's Working row. */
  bottom?: ReactNode
  /** The session the chat belongs to: the archive route needs it. */
  sessionId: string
}) {
  // /clear keeps the session and changes the conversation: the decoded archive is dropped and the scroller
  // remounts, so it sticks to the bottom again. The draft lives with the session and is untouched.
  const conversationId = chat.conversation_id
  const [decoded, setDecoded] = useState<{
    sessionId: string
    conversationId: string
    messages: SessionChatMessage[]
  }>()
  const messages =
    decoded?.sessionId === sessionId && decoded.conversationId === conversationId
      ? decoded.messages
      : chat.messages
  // Only the newest messages are mounted: a long chat is 100k+ DOM nodes otherwise. "Show earlier" grows the
  // window; a new conversation starts small again.
  const windowKey = `${sessionId}|${conversationId}`
  const [more, setMore] = useState<{ key: string; limit: number }>({
    key: windowKey,
    limit: CHAT_WINDOW,
  })
  const limit = more.key === windowKey ? more.limit : CHAT_WINDOW
  const hiddenCount = Math.max(0, messages.length - limit)
  const shownMessages = hiddenCount > 0 ? messages.slice(hiddenCount) : messages
  // A label goes before the first timed entry that draws something and at each day change after it. Entries
  // that draw nothing or have no valid time neither get a label nor move the current day.
  const rows: {
    key: TimedKey
    label?: string
    time?: ChatTime
    textPart?: string
    thumbsPart?: string
    filesPart?: string
  }[] = []
  let day: string | undefined
  const nextText = partNumbering("chat-text")
  const nextThumbs = partNumbering("chat-thumbs")
  const nextFiles = partNumbering("chat-files")
  shownMessages.forEach((m, i) => {
    const key = m.id || hiddenCount + i
    const t = rendersSomething(m, showTools) ? formatChatTime(m.at, now) : undefined
    const label = t && t.dayKey !== day ? t.dayLabel : undefined
    if (t) day = t.dayKey
    // Separators carry a day label but are not timed.
    const timed = m.kind !== "compacted" && m.kind !== "interrupted" && m.kind !== "conversation"
    const sent = m.kind === "prompt" || m.kind === "command"
    rows.push({
      key,
      label,
      time: timed ? t : undefined,
      textPart: sent && m.text ? nextText() : undefined,
      thumbsPart: sent && m.images?.length ? nextThumbs() : undefined,
      filesPart: sent && m.files?.length ? nextFiles() : undefined,
    })
  })
  const timedKeys = rows.flatMap((r) => (r.time ? [r.key] : []))
  const { handlersFor } = useTimedNavigation(timedKeys, windowKey)
  return (
    <>
      <ChatScroller key={windowKey} topAnchor={topAnchor}>
        {head}
        {messages.length === 0 && (
          <CodexNotices
            chat={chat}
            sessionId={sessionId}
            onDecoded={(m) => setDecoded({ sessionId, conversationId, messages: m })}
          />
        )}
        {chat.truncated && (
          <Text fontSize="xs" color="text.dim" textAlign="center">
            Earlier messages hidden
          </Text>
        )}
        {hiddenCount > 0 && (
          <Box alignSelf="center">
            <Button
              emphasis="secondary"
              onClick={() => setMore({ key: windowKey, limit: limit + CHAT_WINDOW })}
            >
              Show {Math.min(hiddenCount, CHAT_WINDOW)} earlier messages ({hiddenCount} hidden)
            </Button>
          </Box>
        )}
        {shownMessages.map((m, i) => {
          const { label, time, key, ...names } = rows[i]
          const entry = <Entry m={m} showTools={showTools} sessionId={sessionId} {...names} />
          return (
            <Fragment key={key}>
              {label && <DayDivider>{label}</DayDivider>}
              {time ? (
                <TimedEntry time={time} iso={m.at} h={handlersFor(key)}>
                  {entry}
                </TimedEntry>
              ) : (
                entry
              )}
            </Fragment>
          )
        })}
        {tail}
        {end}
        {/* A top-anchored log keeps the block right under the messages, not at the pane bottom. */}
        {topAnchor && bottom}
      </ChatScroller>
      {/* Outside the scroller: the block comes and goes without moving the messages. */}
      {!topAnchor && bottom}
    </>
  )
}
