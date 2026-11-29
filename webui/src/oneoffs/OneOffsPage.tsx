import { Box, chakra, Text } from "@chakra-ui/react"
import { useRef, useState } from "react"
import { useNavigationType, useSearchParams } from "react-router"
import { useConnectionContext, useConnectionState } from "../connection"
import {
  DefaultLimit,
  type OneOffList,
  type OneOffListRow,
  type OneOffListStatus,
} from "../generated/oneofflist"
import { useOnChange } from "../hooks"
import { ticketHref } from "../hrefs"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { MultiFilter } from "../ui/multi-filter/MultiFilter"
import { STATUS_LABELS, StatusIcon, type StatusKind } from "../ui/status-icon/StatusIcon"
import { TextBox } from "../ui/text-box/TextBox"
import type { Tone } from "../ui/tone"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { useWide } from "../useWide"
import { fetchOneOffs, joinDot, timeLine, type FetchOneOffs } from "./oneoffs"

// A status without a tone draws in the muted text colour.
const ICONS: Record<OneOffListStatus, { kind: StatusKind; tone?: Tone }> = {
  running: { kind: "running", tone: "running" },
  queued: { kind: "queued" },
  "needs-you": { kind: "needsYou", tone: "waiting" },
  done: { kind: "done", tone: "done" },
  cancelled: { kind: "cancelled" },
  draft: { kind: "draft" },
}

const STATUSES = Object.keys(ICONS) as OneOffListStatus[]
const statusLabel = (status: string) => STATUS_LABELS[ICONS[status as OneOffListStatus].kind]

// The URL names of `Query` in the server's `oneofflist` wire package.
const QUERY_KEYS = ["search", "project", "type", "status"]

function Row({ row, child, now }: { row: OneOffListRow; child: boolean; now: number }) {
  const wide = useWide()
  return (
    <Box
      as="li"
      data-mock-part={child ? "row-child" : `row-${row.status}`}
      display="flex"
      flexWrap={wide ? "nowrap" : "wrap"}
      alignItems="flex-start"
      gap="3"
      py="3"
      pl={child ? "8" : "0"}
      borderBottomWidth="1px"
      borderColor="hairline"
    >
      <Box display="flex" flexShrink="0" mt="1">
        <StatusIcon {...ICONS[row.status]} />
      </Box>
      {/* On a phone the basis leaves room for the icon only, so the meta wraps below. */}
      <Box flex={wide ? "1" : "1 1 calc(100% - var(--chakra-spacing-8))"} minW="0">
        <chakra.a href={ticketHref(row.address)} fontWeight="600" color="text">
          {row.title}
        </chakra.a>
        {row.second_line && (
          <Text fontSize="sm" color="text.muted" truncate>
            {row.second_line}
          </Text>
        )}
      </Box>
      <Box
        fontSize="sm"
        color="text.muted"
        {...(wide
          ? { flexShrink: "0", textAlign: "right" }
          : { display: "flex", flexWrap: "wrap", gap: "2", w: "full", pl: "7" })}
      >
        <Box>{joinDot(row.project, row.type)}</Box>
        <Box>{timeLine(row, now)}</Box>
      </Box>
    </Box>
  )
}

export function OneOffsPage({ fetchList = fetchOneOffs }: { fetchList?: FetchOneOffs }) {
  const conn = useConnectionContext()
  const wide = useWide()
  // Read for its tick, which moves a running row's time on.
  useConnectionState(conn)
  const [params, setParams] = useSearchParams()
  const query = new URLSearchParams(
    [...params].filter(([key]) => QUERY_KEYS.includes(key)),
  ).toString()
  const search = params.get("search") ?? ""
  // The router applies a URL change in a transition, which would move the caret of a box bound to it.
  // This page only replaces the URL, and such a write can land after the next key press, so the box
  // takes the URL's text only from Back, Forward or a link.
  const [typed, setTyped] = useState(search)
  const navigation = useNavigationType()
  useOnChange(search, () => void (navigation !== "REPLACE" && setTyped(search)))
  // The row count "Show more" asked for; it outlives a refetch that overtakes that request.
  const asked = useRef({ query, rows: 0 })
  const { data, failed, source, retry } = useFetched(
    "one-offs",
    // Runs after render, so `data` is what is on screen, the cached copy included.
    (): Promise<OneOffList> => {
      if (asked.current.query !== query) asked.current = { query, rows: 0 }
      const onScreen = data?.one_offs.length ?? 0
      return fetchList(Math.max(DefaultLimit, asked.current.rows, onScreen), query)
    },
    conn,
    { id: query },
  )
  useFetchedReady({ failed, source }, data?.total === 0)
  const rows = data?.one_offs ?? []
  const loaded = new Set(rows.map((r) => r.address))
  const now = Date.now()
  // The header and the filter options keep the last answer while the next query loads.
  const [answer, setAnswer] = useState(data)
  if (data && data !== answer) setAnswer(data)

  const showMore = () => {
    asked.current = { query, rows: rows.length + DefaultLimit }
    retry()
  }

  const replaceParam = (key: string, values: string[]) => {
    const next = new URLSearchParams(params)
    next.delete(key)
    for (const value of values) if (value) next.append(key, value)
    setParams(next, { replace: true })
  }
  const clearFilters = () => {
    setTyped("")
    setParams({}, { replace: true })
  }
  const filter = (key: string, name: string, plural: string, options: readonly string[]) => (
    <MultiFilter
      name={name}
      plural={plural}
      options={options}
      selected={params.getAll(key)}
      onChange={(next) => replaceParam(key, next)}
      labelOf={key === "status" ? statusLabel : undefined}
    />
  )

  return (
    <DetailPage title={{ kind: "One-offs" }}>
      <Box data-mock-part="header">
        <PageHeader
          title="One-offs"
          icon={<PageIcon kind="oneOffs" />}
          subtitle={answer && `${answer.total} ${answer.total === 1 ? "one-off" : "one-offs"}`}
        />
      </Box>
      <Box
        data-mock-part="filters"
        display="flex"
        flexWrap={wide ? "nowrap" : "wrap"}
        alignItems="center"
        gap="4"
        mt="4"
      >
        <TextBox
          kind="search"
          name="one-offs-filter"
          label="Filter one-offs"
          hideLabel
          placeholder="Filter one-offs"
          maxW={wide ? "320px" : undefined}
          flex={wide ? "1" : "1 0 100%"}
          minW="0"
          value={typed}
          onChange={(e) => {
            setTyped(e.target.value)
            replaceParam("search", [e.target.value])
          }}
          onKeyDown={(e) => {
            if (e.key !== "Escape") return
            setTyped("")
            replaceParam("search", [])
          }}
        />
        {filter("project", "Project", "projects", answer?.projects ?? [])}
        {filter("type", "Type", "types", answer?.types ?? [])}
        {filter("status", "Status", "statuses", STATUSES)}
      </Box>
      {failed ? (
        <Box mt="6" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load the one-offs</Text>
          <Button emphasis="ghost" onClick={retry}>
            Retry
          </Button>
        </Box>
      ) : !data ? (
        <FullScreenLoader label="Loading one-offs" />
      ) : data.total === 0 && query ? (
        <EmptyState title="No one-offs match.">
          <Button emphasis="secondary" onClick={clearFilters}>
            Clear filters
          </Button>
        </EmptyState>
      ) : data.total === 0 ? (
        <EmptyState title="No one-offs yet." />
      ) : (
        <>
          <Box as="ul" data-mock-part="list" listStyleType="none" mt="6" mb="0" p="0">
            {rows.map((r) => (
              <Row key={r.address} row={r} child={loaded.has(r.parent)} now={now} />
            ))}
          </Box>
          {rows.length < data.total && (
            <Box data-mock-part="show-more" display="flex" justifyContent="center" pt="6" pb="20">
              <Button emphasis="secondary" h="auto" py="2" fontSize="base" onClick={showMore}>
                Show {DefaultLimit} more
              </Button>
            </Box>
          )}
        </>
      )}
    </DetailPage>
  )
}
