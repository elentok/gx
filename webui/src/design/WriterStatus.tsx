import { Box, Spinner as ChakraSpinner, Text, chakra } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import type {
  DraftState,
  DraftedTicket,
  TicketWriter,
  TicketWriting,
  WriterState,
} from "../generated/ticketwriting"
import { epicHref, subagentHref } from "../hrefs"
import { slugOf } from "../slug"
import { allPublished, PLANNING_TICKETS, writtenLine } from "../stepped/model"
import { Chip } from "../ui/chip/Chip"
import { ProgressBar } from "../ui/progress-bar/ProgressBar"
import type { Tone } from "../ui/tone"
import { CallLabel } from "./CallLabel"
import { formatElapsed } from "./taskRows"

const TICKET_TONES: Record<DraftState, Tone> = {
  waiting: "muted",
  written: "running",
  refused: "waiting",
  "not written": "paused",
  published: "done",
}

// A running writer has a dot, drawn in place of a glyph.
const WRITER_MARKS: Record<Exclude<WriterState, "running">, { glyph: string; tone: Tone }> = {
  finished: { glyph: "✓", tone: "done" },
  failed: { glyph: "✕", tone: "paused" },
  waiting: { glyph: "○", tone: "muted" },
}

const counted = (n: number, noun: string) => `${n} ${noun}${n === 1 ? "" : "s"}`

// A refused ticket of a failed writer reads as not written and keeps its problems.
function stateWords({ state, problems = 0 }: DraftedTicket): string {
  if (problems === 0 || (state !== "refused" && state !== "not written")) return state
  return `${state} · ${counted(problems, "problem")}`
}

// A ticket with problems was handed in once, so it keeps the full title colour.
const isUnstarted = ({ state, problems = 0 }: DraftedTicket) =>
  state === "waiting" || (state === "not written" && problems === 0)

/** The right end of a card head: how long the writer has run, or that it has not started. */
function headWords({ state, started_at, ended_at }: TicketWriter, now: number): string | undefined {
  if (state === "waiting") return "Waiting"
  // Only a running writer's clock moves; any other state without an end has no known time.
  const end = ended_at ? Date.parse(ended_at) : state === "running" ? now : undefined
  const elapsed = started_at && end !== undefined && formatElapsed(end - Date.parse(started_at))
  if (state !== "failed") return elapsed || undefined
  return elapsed ? `failed · ${elapsed}` : "failed"
}

// The client's clock only ticks each second, so a call just made can be ahead of it.
const minutesSince = (at: string, now: number) =>
  Math.max(0, Math.floor((now - Date.parse(at)) / 60_000))

const handedIn = (tickets: DraftedTicket[]) =>
  tickets.filter((t) => t.state === "written" || t.state === "published").length

function WriterMark({ state }: { state: WriterState }) {
  return (
    <Box as="span" aria-hidden w="16px" flex="none" display="flex" justifyContent="center">
      {state === "running" ? (
        <Box
          as="span"
          w="7px"
          h="7px"
          borderRadius="full"
          bg="tone.running.fg"
          animation="taskPulse 1.6s ease-in-out infinite"
        />
      ) : (
        <Text as="span" fontSize="xs" color={`tone.${WRITER_MARKS[state].tone}.fg`}>
          {WRITER_MARKS[state].glyph}
        </Text>
      )}
    </Box>
  )
}

const LINK_LOOK = {
  fontWeight: "600",
  color: "tone.running.fg",
  textDecoration: "none",
  _hover: { textDecoration: "underline" },
} as const

function WriterName({ writer, origin }: { writer: TicketWriter; origin: string }) {
  // The main session's writer has no call, so it has no transcript page of its own.
  if (!writer.session_id || !writer.call_id) {
    return (
      <Text as="span" fontWeight="600">
        {writer.name}
      </Text>
    )
  }
  return (
    <chakra.a href={subagentHref(writer.session_id, writer.call_id, origin)} {...LINK_LOOK}>
      {`${writer.name} ↗`}
    </chakra.a>
  )
}

function TicketTable({ tickets, wide }: { tickets: DraftedTicket[]; wide: boolean }) {
  const cell = { py: "2", pr: "3", textAlign: "left", verticalAlign: "top" } as const
  const head = { ...cell, py: "1", fontSize: "sm", fontWeight: "400", color: "text.dim" } as const
  const pill = (ticket: DraftedTicket) => (
    <Box display="flex" flexWrap="wrap" alignItems="baseline" columnGap="2">
      <Chip tone={TICKET_TONES[ticket.state]} outlined={false}>
        {stateWords(ticket)}
      </Chip>
      {ticket.slice && (
        <chakra.a href={epicHref(ticket.slice)} minW="0" overflowWrap="anywhere" {...LINK_LOOK}>
          {slugOf(ticket.slice)}
        </chakra.a>
      )}
    </Box>
  )
  return (
    <chakra.table w="100%" mt="2" fontSize="md" tableLayout="fixed" borderCollapse="collapse">
      <colgroup>
        <chakra.col w={wide ? "48px" : "32px"} />
        <col />
        {wide && <chakra.col w="190px" />}
      </colgroup>
      {wide && (
        <thead>
          <chakra.tr borderBottomWidth="1px" borderColor="hairline">
            <chakra.th {...head}>#</chakra.th>
            <chakra.th {...head}>Ticket</chakra.th>
            <chakra.th {...head}>State</chakra.th>
          </chakra.tr>
        </thead>
      )}
      <tbody>
        {tickets.map((ticket) => (
          <chakra.tr
            // A published ticket's real ID can equal another's place in the publish order.
            key={`${ticket.number} ${ticket.title}`}
            borderBottomWidth="1px"
            borderColor="hairline"
            _last={{ borderBottomWidth: "0" }}
          >
            <chakra.td {...cell} fontFamily="condensed" color="text.dim">
              {ticket.number}
            </chakra.td>
            <chakra.td {...cell} pr={wide ? "3" : "0"} overflowWrap="anywhere">
              <Text as="span" color={isUnstarted(ticket) ? "text.muted" : "text"}>
                {ticket.title}
              </Text>
              {!wide && <Box mt="1">{pill(ticket)}</Box>}
            </chakra.td>
            {wide && (
              <chakra.td {...cell} pr="0">
                {pill(ticket)}
              </chakra.td>
            )}
          </chakra.tr>
        ))}
      </tbody>
    </chakra.table>
  )
}

function WriterCard({
  writer,
  place,
  now,
  origin,
  wide,
}: {
  writer: TicketWriter
  /** The card's position from 1, which names it in the mock: the Main agent's number is 0. */
  place: number
  now: number
  origin: string
  wide: boolean
}) {
  const { state, last_call_at } = writer
  const head = headWords(writer, now)
  const notWritten = writer.tickets.filter((t) => t.state === "not written").length
  return (
    <Box
      as="section"
      aria-label={writer.name}
      data-mock-part={`writer-${place}`}
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
      p="3"
    >
      <Box display="flex" alignItems="baseline" gap="2">
        <WriterMark state={state} />
        <WriterName writer={writer} origin={origin} />
        <Text as="span" fontSize="sm" color="text.dim">
          {handedIn(writer.tickets)} of {writer.tickets.length}
        </Text>
        {head && (
          <Text
            as="span"
            ml="auto"
            fontSize="xs"
            color={state === "failed" ? "tone.paused.fg" : "text.dim"}
            css={{ fontVariantNumeric: "tabular-nums" }}
          >
            {head}
          </Text>
        )}
      </Box>
      {state === "running" && writer.current_call && (
        <Box display="flex" pl="6" fontSize="xs" color="text.dim" whiteSpace="nowrap" minW="0">
          <CallLabel label={writer.current_call} path={writer.current_call_path} />
        </Box>
      )}
      {state === "running" && last_call_at && (
        <Text pl="6" fontSize="xs" color="text.dim">
          Last activity {minutesSince(last_call_at, now)} min ago
        </Text>
      )}
      {state === "failed" && notWritten > 0 && (
        <Text pl="6" fontSize="xs" color="tone.paused.fg">
          Stopped with {counted(notWritten, "ticket")} not written.
        </Text>
      )}
      <TicketTable tickets={writer.tickets} wide={wide} />
    </Box>
  )
}

/** The Status view until the first ticket table exists. */
export function PlanningStatus() {
  return (
    <Box
      data-mock-part="status"
      display="flex"
      alignItems="center"
      gap="2"
      p="3"
      flex="none"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
      color="text.muted"
    >
      <ChakraSpinner size="sm" />
      <Text>{PLANNING_TICKETS}</Text>
    </Box>
  )
}

function Totals({ writing }: { writing: TicketWriting }) {
  return (
    <>
      <chakra.span fontWeight="700">{writtenLine(writing)}</chakra.span>
      {writing.refused > 0 && (
        <chakra.span color="tone.waiting.fg"> · {writing.refused} refused</chakra.span>
      )}
      {writing.not_written > 0 && (
        <chakra.span color="tone.paused.fg"> · {writing.not_written} not written</chakra.span>
      )}
    </>
  )
}

/** The totals above an open round's questions, with the writers still at work. */
export function CountLine({ writing }: { writing: TicketWriting }) {
  const running = writing.writers.filter((w) => w.state === "running").length
  return (
    <Text fontSize="sm" flex="none">
      <Totals writing={writing} />
      {running > 0 && (
        <chakra.span color="text.dim">
          {" "}
          · {running} {running === 1 ? "writer" : "writers"} running
        </chakra.span>
      )}
    </Text>
  )
}

/** The Status view of a Design at Create tickets: the totals, then one card per writer. */
export function WriterStatus({
  writing,
  origin,
  wide,
}: {
  writing: TicketWriting
  /** The router path a transcript page leads back to. */
  origin: string
  wide: boolean
}) {
  const running = writing.writers.some((w) => w.state === "running")
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!running) return
    setNow(Date.now())
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(id)
  }, [running])
  return (
    <Box data-mock-part="status" display="flex" flexDirection="column" gap="3" flex="none">
      <Box data-mock-part="totals" display="flex" flexDirection="column" gap="2">
        <Text>
          <Totals writing={writing} />
        </Text>
        <ProgressBar
          value={writing.written}
          max={writing.total}
          tone={allPublished(writing) ? "done" : "running"}
        />
      </Box>
      {[...writing.writers]
        // Number 0 is the Main agent, which comes after the writers.
        .sort((a, b) => (a.number || Infinity) - (b.number || Infinity))
        .map((writer, i) => (
          <WriterCard
            key={writer.number}
            writer={writer}
            place={i + 1}
            now={now}
            origin={origin}
            wide={wide}
          />
        ))}
    </Box>
  )
}
