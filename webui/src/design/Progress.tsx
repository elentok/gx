import { Box, Link, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import type { EpicDetail } from "../epic/detail"
import { retroStateWords } from "../epic/RetroButton"
import { idOf, isCancelled, isDoneOrCancelled } from "../epic/rows"
import {
  RetroStateDone,
  RetroStateSkipped,
  type EpicDetailRow,
  type RetroState,
} from "../generated/server"
import { epicHref, ticketHref } from "../hrefs"
import { GAP, MARK_W, Row, type ExtraStep } from "../stepped/Progress"

const BRANCH = "branch"
const DONE = "done"

// The rows under a step, indented to its label.
const SubRows = ({ children }: { children: ReactNode }) => (
  <Box
    pl={`calc(${MARK_W} + var(--chakra-spacing-${GAP}))`}
    mt="1"
    mb="2"
    display="flex"
    flexDirection="column"
    gap="1"
  >
    {children}
  </Box>
)

/** The Design-only slot of the step tree: the map's tickets under Resolve tickets. Empty rows render nothing. */
export function Tickets({ rows }: { rows: EpicDetailRow[] }) {
  if (rows.length === 0) return null
  const closed = rows.filter(isDoneOrCancelled)
  const cancelled = closed.filter(isCancelled).length
  return (
    <SubRows>
      {closed.length > 0 && (
        <Row glyph="✓" tone="done">
          <Text as="span" color="text.muted">
            {closed.length} closed{cancelled > 0 && ` · ${cancelled} cancelled`}
          </Text>
        </Row>
      )}
      {rows
        .filter((r) => !isDoneOrCancelled(r))
        .map((r) => (
          <Box key={r.address} data-current={r.current || undefined}>
            <Row glyph={r.current ? "▸" : "·"} tone={r.current ? "running" : "muted"}>
              <Text as="span" color="text.dim" mr="2">
                {idOf(r.address)}
              </Text>
              <Link
                href={ticketHref(r.address)}
                color={r.current ? "tone.running.fg" : "text"}
                display="inline"
              >
                {r.title}
              </Link>
              {r.blocked && (
                <Text
                  as="span"
                  role="img"
                  aria-label="Blocked"
                  title="Blocked"
                  color="text.muted"
                  ml="2"
                >
                  🔒
                </Text>
              )}
            </Row>
          </Box>
        ))}
    </SubRows>
  )
}

const FINISHED_RETRO: RetroState[] = [RetroStateDone, RetroStateSkipped]

/** The Retro step after Done: a row per Retro the Design and its implementation epic have. */
export function retroStep(detail: EpicDetail): ExtraStep | undefined {
  const retros = [
    { name: "Design", retro: detail.retro },
    { name: "Implementation", retro: detail.slices?.[0]?.retro },
  ].flatMap(({ name, retro }) => (retro ? [{ name, ...retro }] : []))
  if (retros.length === 0) return undefined
  return {
    step: "retro",
    label: "Retro",
    state: retros.every((r) => FINISHED_RETRO.includes(r.state)) ? DONE : "current",
    rows: (
      <SubRows>
        {retros.map(({ name, state, address }) => {
          const text = `${name}: ${retroStateWords[state]}`
          return (
            <Row key={name} glyph="·" tone="muted">
              {state === RetroStateSkipped ? (
                <Text as="span" color="text.muted">
                  {text}
                </Text>
              ) : (
                <Link href={ticketHref(address ?? "")} color="text" display="inline">
                  {text}
                </Link>
              )}
            </Row>
          )
        })}
      </SubRows>
    ),
  }
}

export const ImplLink = ({ address }: { address: string }) => (
  <Link href={epicHref(address)} fontSize="sm" color="tone.running.fg">
    Open implementation epic →
  </Link>
)

/** Progress links to the implementation epic once the design is handed off: at Branch and Done. */
export const showsImplLink = (detail: EpicDetail) =>
  !!detail.slices?.[0]?.exists &&
  !!detail.steps?.some((s) => (s.step === BRANCH || s.step === DONE) && s.state !== "todo")
