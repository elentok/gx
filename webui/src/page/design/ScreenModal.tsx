import { Box, Text } from "@chakra-ui/react"
import { useCallback, useEffect, useRef, useState } from "react"
import { SessionBlocked, type SessionAttachRequest, type SessionInfo } from "../../generated/server"
import { useLatest } from "../../hooks"
import { Button } from "../../ui/button/Button"
import { withKeys } from "../../uniqueKeys"
import { Modal } from "../../ui/modal/Modal"
import { TextBox } from "../../ui/text-box/TextBox"
import { refusalText, useWrite } from "../../useWrite"
import {
  OWNER_TEXT,
  TYPING_REASON,
  postTakeOver,
  tabClientId,
  subscribeOwner,
  useInputOwner,
  type SubscribeOwner,
  type TakeOver,
} from "../../design/inputOwner"
import { ATTACH_KEYS, postInput, type PostInput } from "../../design/keys"
import { fetchScreen, type FetchScreen } from "../../design/screen"
import { changedRows, sameScreen } from "../../design/screenDiff"

const FADE_MS = 3000

// Label on the button, name the keys route takes.
const KEYS: [label: string, key: string][] = [
  ["Esc", "esc"],
  ["Enter", "enter"],
  ["Tab", "tab"],
  ["↑", "up"],
  ["↓", "down"],
  ["←", "left"],
  ["→", "right"],
  ["Ctrl+C", "ctrl+c"],
]

const keyLabel = (label: string) =>
  ({ "↑": "Up", "↓": "Down", "←": "Left", "→": "Right" })[label] ?? label

// A dialog takes a digit as its answer only as a key, not inside a paste.
const typedInput = (text: string) =>
  /^[0-9]$/.test(text) ? { key: { code: text.charCodeAt(0), text } } : { paste: text }

/**
 * Whether a person may type into the session behind a screen. A Queue agent's loop owns it, so typing needs a
 * confirm, offered only while it is Blocked. The confirm lives here, so each opening of the screen asks again.
 */
function useTyping(session: SessionInfo | undefined) {
  const queue = !!session?.queue
  const blocked = session?.status.state === SessionBlocked
  const [confirmed, setConfirmed] = useState(false)
  const [confirming, setConfirming] = useState(false)
  // A later block is a new dialog, so it asks again.
  if (!blocked && (confirmed || confirming)) {
    setConfirmed(false)
    setConfirming(false)
  }
  return {
    keys: !!session && (!queue || confirmed),
    offered: queue && blocked && !confirmed,
    enableTyping: queue || undefined,
    confirming,
    ask: () => setConfirming(true),
    cancel: () => setConfirming(false),
    confirm: () => {
      setConfirming(false)
      setConfirmed(true)
    },
  }
}

/**
 * A screen as plain text rows; the target is whatever the fetcher takes. It reads once on open and again on Refresh,
 * and after each key sent. `session` is the one a person may type into, which adds the key bar and Type field.
 */
export function ScreenModal({
  target,
  fetcher = fetchScreen,
  session,
  poster = postInput,
  subscribe = subscribeOwner,
  takeOver: postTakeOverFn = postTakeOver,
  blockedHintMs,
  onClose,
}: {
  target: string
  fetcher?: FetchScreen
  session?: SessionInfo
  poster?: PostInput
  subscribe?: SubscribeOwner
  takeOver?: TakeOver
  blockedHintMs?: number
  onClose: () => void
}) {
  const typing = useTyping(session)
  const { keys, enableTyping } = typing
  // A ticket page opens the screen by ticket address, but input goes to the agent's session.
  const inputTarget = session?.id ?? target
  const input = useInputOwner({
    target: inputTarget,
    enabled: keys,
    subscribe,
    takeOver: postTakeOverFn,
    enableTyping,
    hintMs: blockedHintMs,
  })
  const [rows, setRows] = useState<string[]>()
  const [error, setError] = useState("")
  const [loading, setLoading] = useState(false)
  const [text, setText] = useState("")
  const { run, pending, refusal, error: sendError } = useWrite({ toastRefusal: false })
  // The rows a key is compared against, kept in a ref so a Refresh between keys is the baseline too.
  const rowsRef = useRef<string[] | undefined>(undefined)
  const fadeRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const [marked, setMarked] = useState<number[]>([])
  const [unchanged, setUnchanged] = useState(false)
  useEffect(() => () => clearTimeout(fadeRef.current), [])

  const latestFetcher = useLatest(fetcher)
  // `diff` marks what a key changed; `show` is declared below but only called after render.
  const load = useCallback(
    async (diff = false) => {
      setLoading(true)
      setError("")
      try {
        const res = await latestFetcher.current(target)
        if (res.kind === "ok") {
          if (diff) showRef.current(res.detail.rows)
          else {
            rowsRef.current = res.detail.rows
            setRows(res.detail.rows)
          }
        } else setError("This session has no screen.")
      } catch {
        setError("Could not load the screen. Try Refresh.")
      } finally {
        setLoading(false)
      }
    },
    [target],
  )
  // Only a different target reloads (`load` changes with it); Refresh is the other way in.
  useEffect(() => {
    void load()
  }, [load])

  const show = (next: string[]) => {
    const prev = rowsRef.current
    rowsRef.current = next
    setRows(next)
    setMarked(prev ? changedRows(prev, next) : [])
    setUnchanged(!!prev && sameScreen(prev, next))
    clearTimeout(fadeRef.current)
    fadeRef.current = setTimeout(() => {
      setMarked([])
      setUnchanged(false)
    }, FADE_MS)
  }
  const showRef = useLatest(show)

  // Through the tab's own attach, so the input owner rules apply to these keys.
  const send = (body: Pick<SessionAttachRequest, "key" | "paste">, after?: () => void) =>
    run(
      () =>
        poster({
          id: inputTarget,
          client: tabClientId(),
          enable_typing: enableTyping,
          ...body,
        }),
      {
        onDone: (res) => {
          after?.()
          if (res.rows) show(res.rows)
          else void load(true)
        },
      },
    )

  const problem = refusal ? refusalText(refusal) : sendError

  return (
    <Modal
      label="Screen"
      onClose={onClose}
      w={{ md: "min(1200px, 92vw)" }}
      px={{ md: "5" }}
      py={{ md: "4.5" }}
      gap={{ md: "3" }}
    >
      <Box display="flex" gap="2" alignItems="center" justifyContent="space-between">
        <Text
          as="h3"
          m="0"
          fontFamily="condensed"
          fontSize="22px"
          fontWeight="700"
          textTransform="uppercase"
        >
          Screen
        </Text>
        <Box display="flex" gap="2">
          <Button
            emphasis="secondary"
            weight="regular"
            disabled={loading}
            onClick={() => void load()}
          >
            Refresh
          </Button>
          <Button emphasis="ghost" tone="muted" weight="regular" onClick={onClose}>
            Close
          </Button>
        </Box>
      </Box>
      {error && <Text role="alert">{error}</Text>}
      {rows && (
        <Box
          as="pre"
          aria-label="Screen rows"
          fontSize="xs"
          overflow="auto"
          maxH={{ md: "70vh" }}
          m="0"
          p="3"
          borderWidth="1px"
          borderRadius="control"
          bg="surface.raised"
        >
          {withKeys(rows, (row) => row).map(({ item: row, index: line, key }) => (
            <Box
              key={key}
              as="span"
              display="block"
              color={marked.includes(line) ? "tone.waiting.fg" : undefined}
              fontWeight={marked.includes(line) ? "700" : undefined}
              transition="color 0.6s, font-weight 0.6s"
            >
              {row || " "}
            </Box>
          ))}
        </Box>
      )}
      <Text role="status" fontSize="xs" color="text.dim" m="0">
        {unchanged ? "Screen unchanged" : ""}
      </Text>
      {typing.offered && (
        <Box display="flex">
          <Button emphasis="secondary" onClick={typing.ask}>
            Enable typing
          </Button>
        </Box>
      )}
      {typing.confirming && (
        <Modal label="Enable typing for Queue agent" onClose={typing.cancel} maxW="sm">
          <Text>gx is driving this agent. Type into this Queue agent's screen anyway?</Text>
          <Box display="flex" gap="2" justifyContent="flex-end">
            <Button emphasis="secondary" onClick={typing.cancel} autoFocus>
              Cancel
            </Button>
            <Button onClick={typing.confirm}>Enable typing</Button>
          </Box>
        </Modal>
      )}
      {keys && (
        <>
          {input.owner && (
            <Box
              display="flex"
              gap="2"
              alignItems="center"
              flexWrap="wrap"
              aria-label="Input owner"
              role="group"
            >
              <Text fontSize="xs" color="text.dim" m="0" role="status">
                {OWNER_TEXT[input.owner]}
              </Text>
              {input.owner !== "self" && (
                <Button
                  emphasis="secondary"
                  disabled={input.owner === "gx-typing"}
                  onClick={() => void input.takeOver()}
                >
                  Take over
                </Button>
              )}
              {input.owner === "gx-typing" && (
                <Text fontSize="xs" color="text.dim" m="0">
                  {TYPING_REASON}
                </Text>
              )}
              {input.blocked && (
                <Text fontSize="xs" color="tone.waiting.fg" m="0" role="status">
                  {input.owner === "gx-typing"
                    ? "Your key was not sent: gx is typing."
                    : "Your key was not sent: another owner has the input. Take over to type."}
                </Text>
              )}
            </Box>
          )}
          <Box display="flex" flexDirection="column" gap="1.5" aria-label="Keys" role="group">
            <Text
              fontSize="xs"
              color="text.dim"
              textTransform="uppercase"
              letterSpacing="0.06em"
              fontWeight="600"
            >
              Keys
            </Text>
            <Box display="flex" flexWrap="wrap" gap="1.5">
              {KEYS.map(([label, key]) => (
                <Button
                  key={key}
                  emphasis="secondary"
                  aria-label={keyLabel(label)}
                  disabled={pending}
                  h={{ base: "44px", md: "40px" }}
                  minW="44px"
                  flex={{ base: "1 0 20%", md: "0 0 auto" }}
                  fontFamily="mono"
                  weight="regular"
                  fontSize="13px"
                  onClick={() => send({ key: ATTACH_KEYS[key] })}
                >
                  {label}
                </Button>
              ))}
            </Box>
          </Box>
          <Box
            as="form"
            display="flex"
            flexDirection="column"
            gap="1.5"
            onSubmit={(e: React.FormEvent) => {
              e.preventDefault()
              if (text) void send(typedInput(text), () => setText(""))
            }}
          >
            <Text
              fontSize="xs"
              color="text.dim"
              textTransform="uppercase"
              letterSpacing="0.06em"
              fontWeight="600"
            >
              Type text
            </Text>
            <Box display="flex" gap="2">
              <TextBox
                kind="line"
                verbatim
                size="lg"
                label="Text to type"
                hideLabel
                name="screen-text"
                placeholder="Text is typed as is, without Enter"
                value={text}
                onChange={(e) => setText(e.currentTarget.value)}
                flex="1"
                minW="0"
              />
              <Button
                type="submit"
                emphasis="secondary"
                disabled={pending}
                h="44px"
                weight="regular"
                fontSize="13px"
              >
                Type
              </Button>
            </Box>
          </Box>
          {problem && <Text role="alert">{problem}</Text>}
        </>
      )}
    </Modal>
  )
}
