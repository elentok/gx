import { Box, chakra, Text } from "@chakra-ui/react"
import { useState } from "react"
import { useLocation, useNavigate, useSearchParams } from "react-router"
import { useConnectionContext, useConnectionState } from "../connection"
import type { Chat } from "../generated/closedchat"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { TextBox } from "../ui/text-box/TextBox"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { useSearchBox } from "../useSearchBox"
import { useWide } from "../useWide"
import { ago, fetchClosedChats, harnessName, type FetchClosedChats } from "./closedchats"

// How much of a matching line leads up to the word, so the ellipsis does not cut the word off.
const LEAD = 24

function Marked({ text, q }: { text: string; q: string }) {
  const at = q ? text.toLowerCase().indexOf(q.toLowerCase()) : -1
  if (at < 0) return text
  return (
    <>
      {text.slice(0, at)}
      <chakra.mark bg="tone.waiting.bg" color="tone.waiting.fg" borderRadius="2px">
        {text.slice(at, at + q.length)}
      </chakra.mark>
      {text.slice(at + q.length)}
    </>
  )
}

function snippet(line: string, q: string): string {
  const start = Math.max(0, line.toLowerCase().indexOf(q.toLowerCase()) - LEAD)
  return start ? `…${line.slice(start)}` : line
}

function Row({ chat, part, q }: { chat: Chat; part: string; q: string }) {
  const wide = useWide()
  const navigate = useNavigate()
  const { search } = useLocation()
  const greyed = !!chat.reason
  const dim = greyed ? 0.5 : 1
  return (
    <Box as="li" borderBottomWidth="1px" borderColor="hairline">
      <chakra.button
        type="button"
        data-mock-part={greyed ? "row-greyed" : part}
        disabled={greyed}
        onClick={() =>
          navigate({ pathname: `/closed-chats/${encodeURIComponent(chat.id)}`, search })
        }
        display="flex"
        flexWrap={wide ? "nowrap" : "wrap"}
        alignItems="flex-start"
        columnGap="3"
        w="full"
        textAlign="left"
        py="3"
        px="0"
        bg="transparent"
        cursor={greyed ? "default" : "pointer"}
        _hover={greyed ? undefined : { bg: "surface.raised" }}
      >
        <Box flex={wide ? "1" : "1 0 100%"} minW="0">
          <Text fontWeight="600" truncate opacity={dim}>
            <Marked text={chat.title} q={q} />
          </Text>
          {greyed && (
            <Text fontSize="sm" color="text.muted" opacity={dim}>
              {chat.reason}
            </Text>
          )}
          {chat.match && (
            <Text fontSize="sm" color="text.muted" truncate opacity={dim}>
              <Marked text={snippet(chat.match, q)} q={q} />
            </Text>
          )}
        </Box>
        <Box
          fontSize="sm"
          color="text.muted"
          opacity={dim}
          {...(wide
            ? { flexShrink: "0", textAlign: "right" }
            : { display: "flex", flexWrap: "wrap", gap: "2", w: "full" })}
        >
          <Box>{[chat.project, harnessName(chat)].filter(Boolean).join(" · ")}</Box>
          <Box>
            {chat.state} {ago(chat.closed_at)}
          </Box>
        </Box>
      </chakra.button>
    </Box>
  )
}

export function ClosedChatsPage({
  fetchList = fetchClosedChats,
}: {
  fetchList?: FetchClosedChats
}) {
  const conn = useConnectionContext()
  const wide = useWide()
  // Read for its tick, which moves the relative times on.
  useConnectionState(conn)
  const [params, setParams] = useSearchParams()
  const address = params.get("q") ?? ""
  const [typed, setTyped] = useSearchBox(address)
  const search = (text: string) => {
    setTyped(text)
    setParams(text ? { q: text } : {}, { replace: true })
  }
  // The server ignores the outer spaces, so the marks must too.
  const q = address.trim()
  const fetched = useFetched("closed-chats", () => fetchList(q), conn, { id: q })
  const { data } = fetched
  useFetchedReady(fetched, data?.length === 0)
  // The rows on screen stay while the next search loads, marked by the query that found them.
  const [answer, setAnswer] = useState(data && { q, chats: data })
  if (data && data !== answer?.chats) setAnswer({ q, chats: data })

  return (
    <DetailPage title={{ kind: "Closed chats" }}>
      <PageHeader
        title="Closed chats"
        icon={<PageIcon kind="agent" />}
        subtitle="Chats you stopped or removed"
      />
      <Box data-mock-part="search" mt="4">
        <TextBox
          kind="search"
          name="closed-chats-search"
          label="Search closed chats"
          hideLabel
          placeholder="Search titles and messages"
          maxW="420px"
          // A phone would open its keyboard over the list.
          autoFocus={wide}
          value={typed}
          onChange={(e) => search(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Escape") search("")
          }}
        />
      </Box>
      {fetched.failed ? (
        <Box mt="6" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load the closed chats</Text>
          <Button emphasis="ghost" onClick={fetched.retry}>
            Retry
          </Button>
        </Box>
      ) : !answer ? (
        <FullScreenLoader label="Loading closed chats" />
      ) : answer.chats.length > 0 ? (
        <Box as="ul" data-mock-part="list" listStyleType="none" mt="4" mb="0" p="0">
          {answer.chats.map((c, i) => (
            <Row key={c.id} chat={c} part={`row-${i + 1}`} q={answer.q} />
          ))}
        </Box>
      ) : answer.q ? (
        <EmptyState title="No closed chats match.">
          <Button emphasis="secondary" onClick={() => search("")}>
            Clear search
          </Button>
        </EmptyState>
      ) : (
        <EmptyState title="No closed chats yet.">A chat you stop or remove shows here.</EmptyState>
      )}
    </DetailPage>
  )
}
