import { Box, chakra, Text } from "@chakra-ui/react"
import { useRef, useState, type ReactNode } from "react"
import { useSearchParams } from "react-router"
import { useConnectionContext, useConnectionState } from "../connection"
import {
  FollowUpDefaultLimit,
  FollowUpUrgentByAgent,
  type FollowUpList,
  type FollowUpResult,
  type FollowUpRow,
} from "../generated/followuplist"
import { ticketHref } from "../hrefs"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { JudgeIcon } from "../ui/judge-icon/JudgeIcon"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { MultiFilter } from "../ui/multi-filter/MultiFilter"
import { Question } from "../ui/question-sheet/Question"
import type { Answer, QuestionCard } from "../ui/question-sheet/round"
import { TextBox } from "../ui/text-box/TextBox"
import type { Tone } from "../ui/tone"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { useWide } from "../useWide"
import { refusalText, useWrite } from "../useWrite"
import {
  postAnswerFollowUp,
  postReopenFollowUp,
  postRetryFollowUp,
  postUrgentFollowUp,
  type FollowUpWrites,
} from "./followUpWrites"
import { ReadyEpicButton } from "./ReadyEpicButton"
import { ReopenDialog } from "./ReopenDialog"
import {
  chipOf,
  fetchFollowUps,
  gavelTone,
  groupsOf,
  headerLine,
  itemAddress,
  metaLine,
  paceWait,
  secondLine,
  type FetchFollowUps,
  type Item,
} from "./followups"

// The URL names of `FollowUpQuery` in the server's `followuplist` wire package.
const PROJECT = "project"
const TEXT = "text"
// The URL name of the selected item's address.
const SELECTED = "item"

function Tag({ tone, children, part }: { tone: Tone; children: string; part?: string }) {
  return (
    <Box
      as="span"
      data-mock-part={part}
      data-tone={tone}
      display="inline-block"
      px="2"
      borderRadius="tiny"
      bg={`tone.${tone}.bg`}
      color={`tone.${tone}.fg`}
      fontFamily="condensed"
      fontWeight="600"
      fontSize="base"
      textTransform="uppercase"
    >
      {children}
    </Box>
  )
}

function Row({
  item,
  selected,
  now,
  onSelect,
  urgentNth,
}: {
  item: Item
  selected: boolean
  now: number
  onSelect: () => void
  /** The row's place among the urgent rows in list order, from 1. */
  urgentNth?: number
}) {
  const title = (item.group === "results" ? item.result : item.row).title
  const slug = title
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .slice(0, 40)
  return (
    <chakra.button
      type="button"
      data-mock-part={`row-${slug}`}
      aria-current={selected}
      onClick={onSelect}
      display="flex"
      alignItems="flex-start"
      gap="2"
      w="full"
      minH="44px"
      p="2"
      textAlign="left"
      borderRadius="control"
      borderLeftWidth="3px"
      borderLeftColor={selected ? "tone.running.fg" : "transparent"}
      bg={selected ? "sidebar.current" : "transparent"}
      color="text"
    >
      <Box pt="2px" flex="0 0 auto">
        <JudgeIcon tone={gavelTone(item)} size={18} />
      </Box>
      <Box minW="0" flex="1">
        <Text fontSize="sm">{title}</Text>
        <Text fontSize="12px" color="text.muted">
          {urgentNth && (
            <Box as="span" mr="2">
              <Tag tone="paused" part={`row-urgent-tag-${urgentNth}`}>
                Urgent
              </Tag>
            </Box>
          )}
          {secondLine(item, now)}
        </Text>
      </Box>
    </chakra.button>
  )
}

const cardOf = (row: FollowUpRow): QuestionCard => {
  const q = row.question!
  return {
    label: "1",
    title: q.text,
    kind: "single-select",
    recommended: String.fromCharCode(97 + q.options.indexOf(q.recommended)),
    // The id is the key hint beside the option; the wire's recommended is an option's text.
    options: q.options.map((o, k) => ({
      id: String.fromCharCode(97 + k),
      label: o,
      consequence:
        o === q.recommended
          ? "The ticket is ready as soon as you answer."
          : "A new judge writes the ticket.",
    })),
  }
}

// The part of the detail that scrolls when a wide page cannot fit it. Whatever follows stays visible.
const DetailScroll = ({ children }: { children: ReactNode }) => {
  const wide = useWide()
  return (
    <Box
      data-mock-part="detail-scroll"
      flex="1"
      minH="0"
      overflowY={wide ? "auto" : undefined}
      overscrollBehavior={wide ? "contain" : undefined}
      display="flex"
      flexDirection="column"
      gap="3"
    >
      {children}
    </Box>
  )
}

// Keyed by the address, so each follow-up keeps its own pick and note while it is selected.
function AskingDetail({ row, head, ctx }: { row: FollowUpRow; head: ReactNode; ctx: Ctx }) {
  const wide = useWide()
  const [answer, setAnswer] = useState<Answer>({})
  const { run, pending, refusal, error } = useWrite({ toastRefusal: false })
  if (!row.question) return <DetailScroll>{head}</DetailScroll>
  const card = cardOf(row)
  const picked = card.options?.find((o) => o.id === answer.choice)
  const failure = refusal ? refusalText(refusal) : error
  const send = () =>
    picked &&
    void run(
      () =>
        (ctx.writes.answer ?? postAnswerFollowUp)({
          address: row.address,
          choice: picked.label,
          note: answer.note ?? "",
        }),
      { onDone: ctx.refetch },
    )
  return (
    <>
      <DetailScroll>
        {head}
        <Question
          card={card}
          answer={answer}
          onChange={setAnswer}
          onPicked={() => {}}
          mode="notes"
        />
      </DetailScroll>
      {failure && (
        <Text role="alert" fontSize="sm" color="tone.paused.fg">
          {failure}
        </Text>
      )}
      <Box
        display="flex"
        flexDirection={wide ? "row" : "column"}
        alignItems={wide ? "center" : "stretch"}
        justifyContent="space-between"
        gap="3"
      >
        <Text fontSize="sm" color="text.muted">
          A note, or an answer other than the recommended one, starts a new judge.
        </Text>
        <Button
          tone="waiting"
          size={wide ? "sm" : "md"}
          disabled={!picked || pending}
          onClick={send}
          flexShrink="0"
          // An undefined height would override the button's own.
          h={wide ? "32px" : "44px"}
          w={wide ? undefined : "full"}
          justifyContent="center"
        >
          Send answer
        </Button>
      </Box>
      <Actions>
        <UrgentFollowUp row={row} ctx={ctx} />
        <OpenFollowUp address={row.address} />
      </Actions>
    </>
  )
}

const MarkLine = ({ row }: { row: FollowUpRow }) => (
  <Box data-mock-part="mark-line" borderLeftWidth="3px" borderLeftColor="tone.paused.fg" pl="3">
    <Text fontSize="sm" fontWeight="600" color="tone.paused.fg">
      {row.urgent_by === FollowUpUrgentByAgent
        ? "Marked urgent by the filing agent"
        : "Marked urgent by you"}
    </Text>
    {row.urgent_reason && (
      <Text fontSize="sm" color="text.muted" overflowWrap="anywhere">
        {row.urgent_reason}
      </Text>
    )}
  </Box>
)

const Actions = ({ children }: { children: ReactNode }) => {
  const wide = useWide()
  return (
    <Box display="flex" flexWrap={wide ? undefined : "wrap"} alignItems="center" gap="2">
      {children}
    </Box>
  )
}

// A phone has no room for it between the buttons, so it takes a line under them.
const Refusal = ({ children }: { children: string }) => {
  const wide = useWide()
  return (
    <Text
      role="alert"
      fontSize="sm"
      color="tone.paused.fg"
      order={wide ? undefined : 1}
      w={wide ? undefined : "100%"}
    >
      {children}
    </Text>
  )
}

const OpenFollowUp = ({ address, besideRetry }: { address: string; besideRetry?: boolean }) => {
  const wide = useWide()
  return (
    <chakra.a
      href={ticketHref(address)}
      display="inline-flex"
      alignItems="center"
      h="32px"
      // Three actions overrun a 390px phone by a few pixels with the usual padding.
      px={besideRetry && !wide ? "2" : "3"}
      borderRadius="control"
      fontSize="sm"
      fontWeight="600"
      color="text.muted"
      _hover={{ bg: "tone.muted.bg" }}
    >
      Open follow-up
    </chakra.a>
  )
}

function RetryFollowUp({ address, ctx }: { address: string; ctx: Ctx }) {
  const { run, pending, refusal, error } = useWrite({ toastRefusal: false })
  const failure = refusal ? refusalText(refusal) : error
  return (
    <>
      <Button
        emphasis="secondary"
        size="sm"
        disabled={pending}
        onClick={() =>
          void run(() => (ctx.writes.retry ?? postRetryFollowUp)({ address }), {
            onDone: ctx.refetch,
          })
        }
      >
        Retry
      </Button>
      {failure && <Refusal>{failure}</Refusal>}
    </>
  )
}

// The caller keys its detail by the address, so a refusal stays with its own follow-up.
function UrgentFollowUp({ row, ctx }: { row: FollowUpRow; ctx: Ctx }) {
  const { run, pending, refusal, error } = useWrite({ toastRefusal: false })
  const failure = refusal ? refusalText(refusal) : error
  return (
    <>
      <Button
        data-mock-part="urgent-button"
        emphasis="secondary"
        size="sm"
        disabled={pending}
        onClick={() =>
          void run(
            () =>
              (ctx.writes.urgent ?? postUrgentFollowUp)({
                address: row.address,
                urgent: !row.urgent,
              }),
            { onDone: ctx.refetch },
          )
        }
      >
        {row.urgent ? "Remove urgent" : "Mark urgent"}
      </Button>
      {failure && <Refusal>{failure}</Refusal>}
    </>
  )
}

function ReopenFollowUp({ result, ctx }: { result: FollowUpResult; ctx: Ctx }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button emphasis="secondary" size="sm" onClick={() => setOpen(true)}>
        Reopen
      </Button>
      {open && (
        <ReopenDialog
          address={result.address}
          title={result.title}
          post={ctx.writes.reopen ?? postReopenFollowUp}
          onClose={() => setOpen(false)}
          onDone={(res) => {
            setOpen(false)
            if (res.reopened) ctx.open(res.reopened)
            ctx.refetch()
          }}
        />
      )}
    </>
  )
}

function Body({ item, now, head, ctx }: { item: Item; now: number; head: ReactNode; ctx: Ctx }) {
  if (item.group === "results") {
    const r = item.result
    return (
      <DetailScroll key={r.address}>
        {head}
        {r.ticket && (
          <Text fontSize="md">
            <chakra.a href={ticketHref(r.ticket)} textDecoration="underline">
              Open ticket {r.ticket}
            </chakra.a>
          </Text>
        )}
        {r.decided_by_agent && (
          <Text fontSize="sm" color="text.muted">
            decided by agent
          </Text>
        )}
        {!r.ticket && r.detail && <Text fontSize="16px">{r.detail}</Text>}
        {(!r.ticket || r.reopenable) && (
          <Actions>
            {r.reopenable && <ReopenFollowUp key={r.address} result={r} ctx={ctx} />}
            {!r.ticket && <OpenFollowUp address={r.address} />}
          </Actions>
        )}
      </DetailScroll>
    )
  }
  const { row } = item
  if (item.group === "asking")
    return <AskingDetail key={row.address} row={row} head={head} ctx={ctx} />
  const paced = item.group === "waiting" ? paceWait(row, now) : undefined
  return (
    <DetailScroll key={row.address}>
      {head}
      {item.group === "failed" && row.reason && (
        <Text fontSize="md" color="tone.paused.fg">
          {row.reason}
        </Text>
      )}
      {item.group === "judging" && row.judge && (
        <Text fontSize="md">
          <chakra.a href={ticketHref(row.judge)} textDecoration="underline">
            Open the judge
          </chakra.a>
        </Text>
      )}
      {item.group === "waiting" && row.waiting_on && row.waiting_on.length > 0 && (
        <Text fontSize="md" color="text.muted">
          Waits for {row.waiting_on.join(", ")}
        </Text>
      )}
      {paced && (
        <Text fontSize="md" color="text.muted">
          Waits {paced}
        </Text>
      )}
      <Actions>
        {item.group === "failed" && (
          <RetryFollowUp key={row.address} address={row.address} ctx={ctx} />
        )}
        {item.group !== "judging" && <UrgentFollowUp row={row} ctx={ctx} />}
        <OpenFollowUp address={row.address} besideRetry={item.group === "failed"} />
      </Actions>
    </DetailScroll>
  )
}

function Detail({ item, now, ctx }: { item: Item; now: number; ctx: Ctx }) {
  const chip = chipOf(item)
  const title = (item.group === "results" ? item.result : item.row).title
  const wide = useWide()
  const urgentRow = item.group !== "results" && item.row.urgent ? item.row : undefined
  const head = (
    <>
      <Box display="flex" alignItems="center" gap="2" flexWrap="wrap">
        <Tag tone={chip.tone}>{chip.label}</Tag>
        {urgentRow && (
          <Tag tone="paused" part="detail-urgent-tag">
            Urgent
          </Tag>
        )}
        <Text fontSize="sm" color="text.muted">
          {metaLine(item, now)}
        </Text>
      </Box>
      <Text fontFamily="condensed" fontWeight="600" fontSize="title" lineHeight="1.2">
        {title}
      </Text>
      {item.group !== "results" && item.row.problem && (
        <Text color="text.muted">{item.row.problem}</Text>
      )}
      {urgentRow && <MarkLine row={urgentRow} />}
    </>
  )
  return (
    <Box
      data-mock-part="detail"
      alignSelf={wide ? "flex-start" : undefined}
      maxH={wide ? "full" : undefined}
      minH="0"
      flex="1"
      minW="0"
      display="flex"
      flexDirection="column"
      gap="3"
      p="4"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
    >
      <Body item={item} now={now} head={head} ctx={ctx} />
    </Box>
  )
}

/** What the detail's actions need from the page. */
interface Ctx {
  writes: FollowUpWrites
  refetch: () => void
  /** Selects an address, such as a reopened follow-up's new one. */
  open: (address: string) => void
}

export function FollowUpsPage({
  fetchList = fetchFollowUps,
  writes = {},
}: {
  fetchList?: FetchFollowUps
  writes?: FollowUpWrites
}) {
  const conn = useConnectionContext()
  const wide = useWide()
  // Read for its tick, which moves the times on.
  useConnectionState(conn)
  const [params, setParams] = useSearchParams()
  const projects = params.getAll(PROJECT)
  const urlText = params.get(TEXT) ?? ""
  // The box holds its own value: the URL catches up a render later, which would move the caret.
  const [box, setBox] = useState({ url: urlText, value: urlText })
  if (box.url !== urlText) setBox({ url: urlText, value: urlText })
  // The server ignores surrounding spaces, so typing one asks nothing new.
  const text = urlText.trim()
  const search = new URLSearchParams(projects.map((p) => [PROJECT, p]))
  if (text) search.set(TEXT, text)
  const query = search.toString()
  // The result count "Show 50 more" asked for; it outlives a refetch that overtakes that request.
  const asked = useRef({ query, results: 0 })
  const { data, failed, source, retry } = useFetched(
    "follow-ups",
    // Runs after render, so `data` is what is on screen, the cached copy included.
    (): Promise<FollowUpList> => {
      if (asked.current.query !== query) asked.current = { query, results: 0 }
      const onScreen = data?.results.length ?? 0
      return fetchList(Math.max(FollowUpDefaultLimit, asked.current.results, onScreen), query)
    },
    conn,
    { id: query },
  )
  // The header and the filter options keep the last answer while the next query loads.
  const latest = data && { data, query, text, projects: projects.join() }
  const [answer, setAnswer] = useState(latest)
  if (latest && (latest.data !== answer?.data || latest.query !== answer.query)) setAnswer(latest)
  // So does the list while only the text changes, or it would blink away on each keystroke.
  const shown = latest ?? (answer?.projects === projects.join() ? answer : null)
  const list = shown?.data
  const groups = list ? groupsOf(list) : []
  const items = groups.flatMap((g) => g.items)
  const urgentItems = items.filter((i) => i.group !== "results" && i.row.urgent)
  useFetchedReady({ failed, source }, items.length === 0)
  const now = Date.now()

  const showMore = () => {
    asked.current = { query, results: (data?.results.length ?? 0) + FollowUpDefaultLimit }
    retry()
  }
  const replaceParam = (key: string, values: string[]) => {
    const next = new URLSearchParams(params)
    next.delete(key)
    for (const value of values) if (value) next.append(key, value)
    next.delete(SELECTED)
    setParams(next, { replace: true })
  }
  const select = (address: string) => {
    const next = new URLSearchParams(params)
    next.set(SELECTED, address)
    setParams(next, { replace: true })
  }
  const named = params.get(SELECTED)
  // A phone shows the list until a row is picked; a wide page always has a detail beside it.
  const selected = items.find((i) => itemAddress(i) === named) ?? (wide ? items[0] : undefined)
  const showList = wide || !selected
  const ready = <ReadyEpicButton epics={answer?.data.ready_epics ?? []} />
  const back = () => {
    const next = new URLSearchParams(params)
    next.delete(SELECTED)
    setParams(next, { replace: true })
  }

  const setText = (value: string) => {
    setBox({ url: box.url, value })
    replaceParam(TEXT, [value])
  }
  // Nothing to filter on an empty page. A set filter keeps the row, to change it.
  const showFilter = !data || items.length > 0 || projects.length > 0 || box.value !== ""
  // On a phone the Ready epic button lives in this row, so it keeps the row alive on its own.
  const phoneReady = !wide && !!answer?.data.ready_epics?.length

  return (
    // A wide page fills the window, so the list and the detail each scroll on their own.
    <DetailPage fill={wide} title={{ kind: "Follow-ups" }} mockPart="page">
      <Box data-mock-part="header">
        <PageHeader
          title="Follow-ups"
          icon={<PageIcon kind="followUps" />}
          subtitle={answer && headerLine(answer.data)}
          actions={wide ? ready : undefined}
        />
      </Box>
      {(showFilter || phoneReady) && (
        <Box
          data-mock-part="filters"
          display="flex"
          alignItems="center"
          gap={wide ? "4" : "3"}
          flexWrap="wrap"
          mt="4"
        >
          {showFilter && (
            <>
              <TextBox
                kind="search"
                name="follow-ups-filter"
                label="Filter follow-ups"
                hideLabel
                placeholder="Filter follow-ups"
                maxW="320px"
                flex="1"
                minW="160px"
                value={box.value}
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Escape") setText("")
                }}
              />
              <MultiFilter
                name="Project"
                plural="projects"
                options={answer?.data.projects ?? []}
                selected={projects}
                onChange={(next) => replaceParam(PROJECT, next)}
              />
            </>
          )}
          {!wide && <Box ml="auto">{ready}</Box>}
        </Box>
      )}
      {failed ? (
        <Box mt="6" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load the follow-ups</Text>
          <Button emphasis="ghost" onClick={retry}>
            Retry
          </Button>
        </Box>
      ) : !list ? (
        <FullScreenLoader label="Loading follow-ups" />
      ) : items.length === 0 ? (
        <Box data-mock-part="empty" mt="6">
          {shown?.text ? (
            <EmptyState title="No matches.">
              No follow-up has this text in its title or number.
            </EmptyState>
          ) : (
            <EmptyState title="No follow-ups yet.">
              A judge starts as soon as someone files one.
            </EmptyState>
          )}
        </Box>
      ) : (
        <Box
          display="flex"
          flexDirection={wide ? "row" : "column"}
          gap="5"
          mt={wide ? "5" : "4"}
          pb={wide ? undefined : "20"}
          flex={wide ? "1" : undefined}
          minH="0"
        >
          {showList && (
            <Box
              data-mock-part="list"
              flex={wide ? "0 0 360px" : undefined}
              w={wide ? "360px" : "full"}
              pt="1px"
              minH="0"
              overflowY={wide ? "auto" : undefined}
              display="flex"
              flexDirection="column"
              gap="3"
            >
              {groups.map((g) => (
                <Box key={g.key} as="section" flexShrink="0" aria-label={g.label}>
                  <Box mb="2" pb="1px" fontSize="xl" lineHeight="30px">
                    <Tag tone={g.tone}>{`${g.label} ${g.items.length}`}</Tag>
                  </Box>
                  {g.items.map((item) => (
                    <Row
                      key={itemAddress(item)}
                      item={item}
                      selected={item === selected}
                      now={now}
                      onSelect={() => select(itemAddress(item))}
                      urgentNth={urgentItems.indexOf(item) + 1 || undefined}
                    />
                  ))}
                  {g.key === "results" && list.results.length < list.result_total && (
                    <Box data-mock-part="show-more" display="flex" justifyContent="center" pt="3">
                      <Button
                        emphasis="secondary"
                        onClick={showMore}
                        h="auto"
                        py="2"
                        fontSize="base"
                      >
                        Show {FollowUpDefaultLimit} more
                      </Button>
                    </Box>
                  )}
                </Box>
              ))}
            </Box>
          )}
          {selected && !wide && (
            <Box display="flex" flexDirection="column" gap="2">
              <Box alignSelf="flex-start">
                <Button emphasis="ghost" tone="muted" size="sm" onClick={back}>
                  ‹ All follow-ups
                </Button>
              </Box>
              <Detail item={selected} now={now} ctx={{ writes, refetch: retry, open: select }} />
            </Box>
          )}
          {selected && wide && (
            <Detail item={selected} now={now} ctx={{ writes, refetch: retry, open: select }} />
          )}
        </Box>
      )}
    </DetailPage>
  )
}
