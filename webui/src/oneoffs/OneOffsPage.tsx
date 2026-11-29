import { Box, chakra, Text } from "@chakra-ui/react"
import { useRef } from "react"
import { useConnectionContext, useConnectionState } from "../connection"
import {
  DefaultLimit,
  type OneOffList,
  type OneOffListRow,
  type OneOffListStatus,
} from "../generated/oneofflist"
import { ticketHref } from "../hrefs"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { StatusIcon, type StatusKind } from "../ui/status-icon/StatusIcon"
import type { Tone } from "../ui/tone"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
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

function Row({ row, child, now }: { row: OneOffListRow; child: boolean; now: number }) {
  return (
    <Box
      as="li"
      data-mock-part={child ? "row-child" : `row-${row.status}`}
      display="flex"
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
      <Box flex="1" minW="0">
        <chakra.a href={ticketHref(row.address)} fontWeight="600" color="text">
          {row.title}
        </chakra.a>
        {row.second_line && (
          <Text fontSize="sm" color="text.muted" truncate>
            {row.second_line}
          </Text>
        )}
      </Box>
      <Box flexShrink="0" textAlign="right" fontSize="sm" color="text.muted">
        <Box>{joinDot(row.project, row.type)}</Box>
        <Box>{timeLine(row, now)}</Box>
      </Box>
    </Box>
  )
}

export function OneOffsPage({ fetchList = fetchOneOffs }: { fetchList?: FetchOneOffs }) {
  const conn = useConnectionContext()
  // Read for its tick, which moves a running row's time on.
  useConnectionState(conn)
  // The row count "Show more" asked for; it outlives a refetch that overtakes that request.
  const asked = useRef(0)
  const { data, failed, source, retry } = useFetched(
    "one-offs",
    // Runs after render, so `data` is what is on screen, the cached copy included.
    (): Promise<OneOffList> =>
      fetchList(Math.max(DefaultLimit, asked.current, data?.one_offs.length ?? 0)),
    conn,
  )
  useFetchedReady({ failed, source }, data?.total === 0)
  const rows = data?.one_offs ?? []
  const loaded = new Set(rows.map((r) => r.address))
  const now = Date.now()

  const showMore = () => {
    asked.current = rows.length + DefaultLimit
    retry()
  }

  return (
    <DetailPage title={{ kind: "One-offs" }}>
      <Box data-mock-part="header">
        <PageHeader
          title="One-offs"
          icon={<PageIcon kind="oneOffs" />}
          subtitle={data && `${data.total} ${data.total === 1 ? "one-off" : "one-offs"}`}
        />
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
