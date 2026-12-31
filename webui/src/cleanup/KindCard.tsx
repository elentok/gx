import { Box, chakra, Text } from "@chakra-ui/react"
import { Button } from "../ui/button/Button"
import type { CleanupRow, Ticks } from "./cleanup"
import { CleanupRowItem } from "./CleanupRowItem"
import { TickBox, type SetTicks } from "./TickBox"

const FIRST_ROWS = 8
const MORE_ROWS = 50

/** What the Person changed on one card. The page keeps it, as a card with no rows is not mounted. */
export type CardView = { open?: boolean; limit?: number }

/** The rows of one kind inside one verdict, with one tick for all of them. */
export function KindCard({
  title,
  mockPart,
  startOpen,
  view,
  onView,
  rows,
  agents,
  refusals,
  ticks,
  onTick,
  onPartTick,
  pending,
  onAddReview,
}: {
  title: string
  mockPart: string
  startOpen: boolean
  view?: CardView
  onView: (changed: CardView) => void
  rows: CleanupRow[]
  /** The projects that have a live cleanup agent. */
  agents: ReadonlyMap<string, string>
  /** Why the last clean left a row, by row id. */
  refusals: Record<string, string>
  ticks: Ticks
  onTick: SetTicks
  onPartTick: (key: string, on: boolean) => void
  pending: boolean
  onAddReview: (row: CleanupRow) => void
}) {
  const open = view?.open ?? (startOpen || rows.some((r) => r.id in refusals))
  const limit = view?.limit ?? FIRST_ROWS
  // A refused row shows even past the limit.
  const listed = rows.filter((r, i) => i < limit || r.id in refusals)
  return (
    <Box
      data-mock-part={mockPart}
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
      px="2"
      mb="2"
    >
      <Box
        display="flex"
        alignItems="center"
        gap="1"
        minH="44px"
        mx="-2"
        px="2"
        borderBottomWidth={open ? "1px" : "0"}
        borderColor="border"
      >
        <TickBox rows={rows} ticks={ticks} onTick={onTick} label={`Tick all ${title}`} />
        <chakra.button
          type="button"
          aria-expanded={open}
          onClick={() => onView({ open: !open })}
          flex="1"
          display="flex"
          justifyContent="space-between"
          alignItems="center"
          textAlign="left"
          cursor="pointer"
          py="2"
        >
          <Text fontWeight="600" fontSize="sm">
            {title} <chakra.span color="text.muted">{rows.length}</chakra.span>
          </Text>
          <Text color="text.muted" fontSize="sm">
            {open ? "▾" : "▸"}
          </Text>
        </chakra.button>
      </Box>
      {open && (
        <Box as="ul" listStyleType="none" p="0">
          {listed.map((r) => (
            <CleanupRowItem
              key={r.id}
              row={r}
              looking={r.verdict === "unclear" && !r.advice && agents.has(r.project)}
              refusal={refusals[r.id]}
              ticks={ticks}
              onTick={onTick}
              onPartTick={onPartTick}
              pending={pending}
              onAddReview={onAddReview}
            />
          ))}
          {rows.length > listed.length && (
            <Box as="li" py="1">
              <Button
                size="sm"
                emphasis="ghost"
                tone="running"
                onClick={() => onView({ limit: limit + MORE_ROWS })}
              >
                Show more ({rows.length - listed.length} left)
              </Button>
            </Box>
          )}
        </Box>
      )}
    </Box>
  )
}
