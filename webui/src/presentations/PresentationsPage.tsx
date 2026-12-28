import { Box, chakra, Text } from "@chakra-ui/react"
import { useRef } from "react"
import { useSearchParams } from "react-router"
import { useConnectionContext } from "../connection"
import { formatAge } from "../epics/cardTime"
import { DefaultListLimit, type PresentationRow } from "../generated/presentationlist"
import { presentationHref } from "../hrefs"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { TextBox } from "../ui/text-box/TextBox"
import { useCappedList } from "../useCappedList"
import { useFetchedReady } from "../useReady"
import { useSearchBox } from "../useSearchBox"
import { useWide } from "../useWide"
import {
  fetchPresentations as fetchFromServer,
  imageUrl,
  type FetchPresentations,
} from "./presentations"
import { Slide } from "./Slide"

/** The age in its largest unit only, as a card has no room for two. */
function changedAgo(ms: number): string {
  const [age] = formatAge(ms).split(" ")
  return age === "1d" ? "yesterday" : `${age} ago`
}

const frame = {
  borderWidth: "1px",
  borderColor: "hairline",
  borderRadius: "12px",
  overflow: "hidden",
} as const

function Card({ row, now }: { row: PresentationRow; now: number }) {
  const { address, title, slide_count: count, first_slide: slide, unreadable } = row
  const slides = unreadable ? "" : `${count} ${count === 1 ? "slide" : "slides"}`
  const meta = [row.project, slides, changedAgo(now - Date.parse(row.updated_at))]
  return (
    <Box as="li" data-mock-part={unreadable ? "unreadable-card" : undefined} minW="0">
      <chakra.a href={presentationHref(address)} display="block" color="text">
        {unreadable || !slide ? (
          <Box
            {...frame}
            aspectRatio="16 / 9"
            display="flex"
            alignItems="center"
            justifyContent="center"
            px="4"
            textAlign="center"
          >
            {unreadable && <Text color="text.muted">This presentation cannot be shown</Text>}
          </Box>
        ) : (
          <Box {...frame}>
            <Slide
              slide={slide}
              presentationTitle={title}
              number={1}
              total={count}
              plainLinks
              imageUrl={(name) => imageUrl(address, name)}
            />
          </Box>
        )}
        <Text fontWeight="600" mt="2">
          {title}
        </Text>
        <Text fontSize="sm" color="text.muted">
          {meta.filter(Boolean).join(" · ")}
        </Text>
      </chakra.a>
    </Box>
  )
}

export function PresentationsPage({
  fetchList = fetchFromServer,
}: {
  fetchList?: FetchPresentations
}) {
  const conn = useConnectionContext()
  const wide = useWide()
  const [params, setParams] = useSearchParams()
  const search = params.get("search") ?? ""
  const query = search && new URLSearchParams({ search }).toString()
  const [typed, setTyped] = useSearchBox(search)
  const box = useRef<HTMLInputElement>(null)
  // The header count shows `answer`, so it stays while the next query loads.
  const { data, answer, failed, source, retry, showMore } = useCappedList(
    "presentations",
    query,
    DefaultListLimit,
    fetchList,
    (list) => list.presentations,
    conn,
  )
  useFetchedReady({ failed, source }, data?.total === 0)
  const rows = data?.presentations ?? []
  const hasMore = rows.length < (data?.total ?? 0)
  const now = Date.now()

  const filterBy = (text: string) => {
    setTyped(text)
    const next = new URLSearchParams(params)
    if (text) next.set("search", text)
    else next.delete("search")
    setParams(next, { replace: true })
  }

  return (
    <DetailPage title={{ kind: "Epics", name: "Presentations" }}>
      <Box data-mock-part="header">
        <PageHeader
          title="Presentations"
          icon={<PageIcon kind="presentations" />}
          subtitle={
            answer && `${answer.total} ${answer.total === 1 ? "presentation" : "presentations"}`
          }
        />
      </Box>
      <Box data-mock-part="filters" mt="4">
        <TextBox
          kind="search"
          name="presentations-filter"
          label="Filter presentations"
          hideLabel
          placeholder="Filter presentations"
          maxW={wide ? "320px" : undefined}
          ref={box}
          value={typed}
          onChange={(e) => filterBy(e.target.value)}
          onKeyDown={(e) => void (e.key === "Escape" && filterBy(""))}
        />
      </Box>
      {failed ? (
        <Box mt="6" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load the presentations</Text>
          <Button emphasis="ghost" onClick={retry}>
            Retry
          </Button>
        </Box>
      ) : !data ? (
        <FullScreenLoader label="Loading presentations" />
      ) : data.total === 0 && query ? (
        <EmptyState title="No presentations match.">
          <Button
            emphasis="secondary"
            onClick={() => {
              filterBy("")
              box.current?.focus()
            }}
          >
            Clear filter
          </Button>
        </EmptyState>
      ) : data.total === 0 ? (
        <EmptyState title="No presentations yet.">
          <Text color="text.muted">Ask an Agent in any chat to make one.</Text>
        </EmptyState>
      ) : (
        <>
          <Box
            as="ul"
            data-mock-part="list"
            display="grid"
            gridTemplateColumns="repeat(auto-fill, minmax(260px, 1fr))"
            gap="5"
            listStyleType="none"
            mt="6"
            mb="0"
            p="0"
            pb={hasMore ? "0" : "20"}
          >
            {rows.map((row) => (
              <Card key={row.address} row={row} now={now} />
            ))}
          </Box>
          {hasMore && (
            <Box data-mock-part="show-more" display="flex" justifyContent="center" pt="6" pb="20">
              <Button emphasis="secondary" h="auto" py="2" fontSize="base" onClick={showMore}>
                Show {DefaultListLimit} more
              </Button>
            </Box>
          )}
        </>
      )}
    </DetailPage>
  )
}
