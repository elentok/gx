import { Box, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import { useLocation, useNavigate } from "react-router"
import type { ItemKind, Result, Row } from "../generated/findtext"
import {
  agentHref,
  chatDraftHref,
  designHref,
  draftHref,
  epicHref,
  followUpHref,
  initiativeHref,
  routePath,
  ticketHref,
} from "../hrefs"
import { Marked, snippet } from "../marked"
import { useListKeys } from "../nav/useListKeys"
import { useDismissLayer } from "../shell/useDismissLayer"
import { Button } from "../ui/button/Button"
import { TextBox } from "../ui/text-box/TextBox"
import { useWide } from "../useWide"
import { fetchFindText } from "./fetchFindText"
import { dismissFind, setFindOpen, useFindOpen } from "./open"

const MIN_CHARS = 2
// How much of a matching line leads up to the word.
const LEAD = 32

/** Each kind's word on its row, and the address of its own page. */
const KINDS: Record<ItemKind, { label: string; href: (address: string) => string }> = {
  epic: { label: "Epic", href: epicHref },
  ticket: { label: "Ticket", href: ticketHref },
  initiative: { label: "Initiative", href: initiativeHref },
  design: { label: "Design", href: designHref },
  follow_up: { label: "Follow-up", href: followUpHref },
  chat_draft: { label: "Chat draft", href: chatDraftHref },
  design_draft: { label: "Design draft", href: draftHref },
  chat: { label: "Chat", href: agentHref },
}

export function FindTextWindow() {
  const open = useFindOpen()
  const phone = !useWide()
  const root = useRef<HTMLDivElement>(null)
  useDismissLayer({ open, close: dismissFind, root, phone })
  useEffect(() => () => setFindOpen(false), [])
  return (
    <Box ref={root} display="contents">
      {/* Mounted per opening, so each one starts with an empty query. */}
      {open && <Dialog phone={phone} />}
    </Box>
  )
}

function Dialog({ phone }: { phone: boolean }) {
  const navigate = useNavigate()
  const { pathname, search } = useLocation()
  const [query, setQuery] = useState("")
  const [answer, setAnswer] = useState<{ q: string; result: Result } | null>(null)
  const [failed, setFailed] = useState(false)
  const q = query.trim()
  // Counted in Unicode characters, not UTF-16 units.
  const short = [...q].length < MIN_CHARS
  const shown = short || failed ? null : answer
  const rows = shown?.result.rows ?? []

  const pick = (row: Row) => {
    const to = routePath(KINDS[row.kind].href(row.address))
    if (to === pathname + search) return dismissFind()
    setFindOpen(false)
    navigate(to)
  }
  const { cursor, setCursor, activeId, onKeyDown } = useListKeys({
    count: rows.length,
    rowId: (i) => `find-row-${i}`,
    onEnter: (i) => pick(rows[i]),
  })

  useEffect(() => {
    // Retry clears `failed`, which runs this again for the same query.
    if (short || failed) return
    const request = new AbortController()
    const { signal } = request
    fetchFindText(q, signal).then(
      (result) => {
        if (signal.aborted) return
        setAnswer({ q, result })
        setCursor(0)
      },
      () => {
        if (signal.aborted) return
        setAnswer(null)
        setFailed(true)
      },
    )
    return () => request.abort()
  }, [q, short, failed, setCursor])

  const change = (value: string) => {
    setQuery(value)
    const next = value.trim()
    if (next === q) return
    setFailed(false)
    if ([...next].length < MIN_CHARS) setAnswer(null)
  }

  return (
    <Box
      role="dialog"
      aria-label="Find text"
      data-mock-part="find-text"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      display="flex"
      flexDirection="column"
      zIndex="modal"
      position="fixed"
      {...(phone
        ? { inset: "0", p: "4", gap: "3" }
        : {
            top: "12vh",
            left: "50%",
            transform: "translateX(-50%)",
            w: "720px",
            maxW: "calc(100vw - 32px)",
            p: "3",
            gap: "2",
            boxShadow: "lg",
            borderRadius: "box",
          })}
    >
      <Box display="flex" alignItems="center" gap="2">
        <TextBox
          kind="search"
          label="Find text"
          hideLabel
          name="find-text-query"
          placeholder="Find text in open items…"
          autoFocus
          flex="1"
          role="combobox"
          data-mock-part="search"
          aria-expanded
          aria-controls="find-list"
          aria-activedescendant={activeId}
          value={query}
          onChange={(e) => change(e.currentTarget.value)}
          onKeyDown={onKeyDown}
        />
        {phone && (
          <Button emphasis="ghost" tone="muted" onClick={dismissFind}>
            Close
          </Button>
        )}
      </Box>
      <Box
        id="find-list"
        role="listbox"
        aria-label="Matches"
        data-mock-part="list"
        overflowY="auto"
        maxH={phone ? undefined : "60vh"}
        flex={phone ? "1" : undefined}
      >
        {short ? (
          <Note>Type 2 or more characters</Note>
        ) : failed ? (
          <Box px="3" py="2" display="flex" alignItems="center" gap="3" data-mock-part="note">
            <Text color="text.muted">The search failed</Text>
            <Button emphasis="ghost" onClick={() => setFailed(false)}>
              Retry
            </Button>
          </Box>
        ) : !shown ? (
          <Note>Searching…</Note>
        ) : shown.result.rows.length === 0 ? (
          <Note>No match</Note>
        ) : (
          shown.result.rows.map((row, i) => (
            <Match
              key={`${row.kind} ${row.address}`}
              row={row}
              q={shown.q}
              index={i}
              active={i === cursor}
              onPick={() => pick(row)}
            />
          ))
        )}
      </Box>
      {shown && shown.result.total > rows.length && (
        <Text px="3" fontSize="13px" color="text.dim" data-mock-part="more">
          {/* One text node, as in the mock, which the mock check compares. */}
          {`Showing the first ${rows.length} of ${shown.result.total}. Type more to narrow.`}
        </Text>
      )}
    </Box>
  )
}

function Note({ children }: { children: string }) {
  return (
    <Box px="3" py="2" color="text.muted" data-mock-part="note">
      {children}
    </Box>
  )
}

function Match({
  row,
  q,
  index,
  active,
  onPick,
}: {
  row: Row
  q: string
  index: number
  active: boolean
  onPick: () => void
}) {
  const wide = useWide()
  const kind = KINDS[row.kind].label
  const line = row.line ? snippet(row.line, q, LEAD) : ""
  const cut = line !== row.line
  return (
    <Box
      id={`find-row-${index}`}
      role="option"
      aria-selected={active}
      data-mock-part={`row-${index + 1}`}
      px="3"
      py="2"
      cursor="pointer"
      bg={active ? "surface" : undefined}
      _hover={{ bg: "surface" }}
      onClick={onPick}
    >
      <Box display="flex" alignItems="baseline" gap="3">
        <Text fontFamily="condensed" fontSize="16px" fontWeight="600" lineClamp="1" minW="0">
          <Marked text={row.name} q={q} />
        </Text>
        <Box flex="1" />
        <Text fontSize="13px" color="text.faint" flex="none">
          {row.project ? `${kind} · ${row.project}` : kind}
        </Text>
      </Box>
      {row.line && (
        <Text fontSize="14px" color="text.muted" lineClamp={wide ? "1" : "2"}>
          {/* The "…" is a text node of its own, as in the mock, which the mock check compares. */}
          {cut && "…"}
          <Marked text={cut ? line.slice(1) : line} q={q} />
        </Text>
      )}
    </Box>
  )
}
