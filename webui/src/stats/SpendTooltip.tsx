import { Box, Text } from "@chakra-ui/react"
import { exactMoney } from "../ui/stat-card/format"
import type { Split } from "../generated/statsspend"
import { entryLabel, spikeTimes } from "./spendBars"
import type { Geometry } from "./spendGeometry"

const rangeClock = new Intl.DateTimeFormat(undefined, { hour: "numeric", minute: "2-digit" })

/** "Tue 8", whatever the locale's own order is. */
const dayParts = new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric" })
export const dayLabel = {
  format: (t: number) => {
    const p = dayParts.formatToParts(t)
    const pick = (type: string) => p.find((x) => x.type === type)?.value ?? ""
    return `${pick("weekday")} ${pick("day")}`
  },
}

export type TooltipSlot = {
  from: number
  to: number
  total: number
  groups: Record<string, number>
  spike?: boolean
}

/** A bar's time range, or its day on a daily chart. */
export const slotRange = (slot: { from: number; to: number }, daily: boolean) =>
  daily
    ? dayLabel.format(slot.from)
    : `${rangeClock.format(slot.from)} – ${rangeClock.format(slot.to)}`

/** The hover box for one bar slot. `reading` is the limit percent there, if any. */
export function Tooltip({
  geo,
  slot,
  order,
  harness,
  daily,
  range,
  reading,
  split,
  labels,
  usual = 0,
}: {
  usual?: number
  geo: Geometry
  slot: TooltipSlot
  order: string[]
  harness: string
  daily: boolean
  range: boolean
  reading: number | undefined
  split: Split
  labels?: Record<string, string>
}) {
  const { x, W } = geo
  return (
    <Box
      role="tooltip"
      position="absolute"
      top="0"
      left={`${(x(slot.from) / W) * 100}%`}
      transform={x(slot.from) > W / 2 ? "translateX(-105%)" : "translateX(8px)"}
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
      p="2"
      fontSize="sm"
      pointerEvents="none"
    >
      <Text>{slotRange(slot, daily)}</Text>
      {order
        .filter((g) => (slot.groups[g] ?? 0) > 0)
        .map((g) => (
          <Text key={g}>
            {entryLabel(split, harness, g, labels)} {exactMoney(slot.groups[g])}
          </Text>
        ))}
      <Text>Total {exactMoney(slot.total)}</Text>
      {slot.spike && usual > 0 && (
        <Text>
          Spike: {exactMoney(slot.total)}, about {spikeTimes(slot.total, usual)} times the usual{" "}
          {exactMoney(usual)} bar in this window
        </Text>
      )}
      {!range && <Text>Limit {reading === undefined ? "—" : `${Math.round(reading)}%`}</Text>}
    </Box>
  )
}
