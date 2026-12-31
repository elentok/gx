import { Box, chakra, Text } from "@chakra-ui/react"
import { useState } from "react"
import { useSnapshotField } from "../connection"
import { CleanupAdviceKeep } from "../generated/ops"
import { sizeText } from "../health/formatBytes"
import { ticketHref } from "../hrefs"
import { Button } from "../ui/button/Button"
import {
  ageDays,
  keptParts,
  partKey,
  partName,
  rowTitle,
  type CleanupRow,
  type Ticks,
} from "./cleanup"
import { Pill } from "./Pill"
import { TickBox, type SetTicks } from "./TickBox"

const capitalised = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

export function CleanupRowItem({
  row,
  looking,
  refusal,
  ticks,
  onTick,
  onPartTick,
  pending,
  onAddReview,
}: {
  row: CleanupRow
  /** An agent is judging this row and has not advised on it yet. */
  looking: boolean
  refusal?: string
  ticks: Ticks
  onTick: SetTicks
  onPartTick: (key: string, on: boolean) => void
  /** A write of the page is on its way. */
  pending: boolean
  onAddReview: (row: CleanupRow) => void
}) {
  const [open, setOpen] = useState(false)
  const home = useSnapshotField((snap) => snap.home)
  const title = rowTitle(row, home)
  const kept = keptParts(row)
  // The chats of an epic row are its Design sessions. They read as one part.
  const designs = row.parts.filter(
    (p) => row.kind === "epic" && p.kind === "chat" && !kept.includes(p),
  )
  const rest = row.parts.filter((p) => !designs.includes(p) && !kept.includes(p))
  const partCount = rest.length + kept.length + (designs.length > 0 ? 1 : 0)
  const facts = [
    row.project,
    row.reason,
    row.kind === "worktree" && row.size_bytes !== undefined && sizeText(row.size_bytes, "binary"),
    row.quiet_since && `${ageDays(row.quiet_since)}d`,
  ]
  return (
    <Box
      as="li"
      display="flex"
      gap="1"
      py="1.5"
      borderBottomWidth="1px"
      borderColor="hairline"
      _last={{ borderBottomWidth: "0" }}
    >
      <TickBox rows={[row]} ticks={ticks} onTick={onTick} label={`Tick ${title}`} />
      <Box minW="0" flex="1">
        <Text fontSize="sm" overflowWrap="anywhere">
          {title}
        </Text>
        <Text
          data-mock-part={row.retro_address && "retro-reason"}
          color="text.muted"
          fontSize={row.retro_address ? "xs" : "13px"}
          overflowWrap="anywhere"
        >
          {facts.filter(Boolean).join(" · ")}
          {row.retro_address && (
            <>
              {" "}
              <chakra.a
                href={ticketHref(row.retro_address)}
                data-mock-part="retro-link"
                textDecoration="underline"
              >
                Open the Retro
              </chakra.a>
            </>
          )}
        </Text>
        {looking && (
          <Text fontSize="xs" color="tone.waiting.fg">
            The agent is looking at this…
          </Text>
        )}
        {row.advice && (
          <Box display="flex" flexWrap="wrap" alignItems="baseline" gap="2" mt="1">
            {row.advice.verdict === CleanupAdviceKeep ? (
              <Pill tone="paused" size="xs">
                Keep
              </Pill>
            ) : (
              <Pill tone="running" size="xs">
                Safe to remove
              </Pill>
            )}
            <Text data-mock-sample="true" fontSize="xs" minW="0" overflowWrap="anywhere">
              {row.advice.reason}
            </Text>
          </Box>
        )}
        {!open &&
          kept.map((p) => (
            <Text
              key={partKey(row, p)}
              data-mock-part="stays-line"
              fontSize="xs"
              color="tone.waiting.fg"
              overflowWrap="anywhere"
            >
              Stays: {capitalised(p.kind)} {partName(p, home)} · {p.stays}
            </Text>
          ))}
        {(row.kind === "epic" || kept.length > 0) && (
          <chakra.button
            type="button"
            aria-expanded={open}
            onClick={() => setOpen(!open)}
            display="block"
            fontSize="13px"
            color="text.dim"
            cursor="pointer"
            py="0.5"
          >
            {open ? "▾" : "▸"} {partCount} {partCount === 1 ? "part" : "parts"}
          </chakra.button>
        )}
        {row.can_add_code_review && (
          <Box py="1">
            <Button
              size="sm"
              emphasis="secondary"
              disabled={pending}
              onClick={() => onAddReview(row)}
            >
              Add code review
            </Button>
          </Box>
        )}
        {open && designs.length > 0 && (
          <Text fontSize="13px" color="text.dim" pl="4">
            {designs.length} Design {designs.length === 1 ? "session" : "sessions"}
          </Text>
        )}
        {open &&
          [...rest, ...kept].map((p) =>
            kept.includes(p) ? (
              <chakra.label
                key={partKey(row, p)}
                data-mock-part="kept-part"
                display="flex"
                gap="2"
                alignItems="flex-start"
                py="1"
                pl="4"
                cursor={p.untickable ? "not-allowed" : "pointer"}
              >
                <chakra.input
                  type="checkbox"
                  boxSize="16px"
                  mt="0.5"
                  flex="none"
                  accentColor="var(--chakra-colors-tone-running-fg)"
                  disabled={p.untickable}
                  checked={!p.untickable && !!ticks[partKey(row, p)]}
                  onChange={(e) => onPartTick(partKey(row, p), e.target.checked)}
                />
                <Box fontSize="xs" minW="0">
                  <Text color="text.dim" overflowWrap="anywhere">
                    {capitalised(p.kind)} {partName(p, home)}
                  </Text>
                  <Text color="tone.waiting.fg" overflowWrap="anywhere">
                    Stays: {p.stays}
                  </Text>
                </Box>
              </chakra.label>
            ) : (
              <Text
                key={partKey(row, p)}
                fontSize="13px"
                color="text.dim"
                pl="4"
                overflowWrap="anywhere"
              >
                {p.kind === "epic"
                  ? "The epic moves to the Archive"
                  : `${capitalised(p.kind)} ${partName(p, home)}`}
              </Text>
            ),
          )}
        {refusal && (
          <Text fontSize="xs" color="tone.deadlocked.fg" overflowWrap="anywhere">
            Not removed: {refusal}
          </Text>
        )}
      </Box>
    </Box>
  )
}
