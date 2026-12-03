import { Box } from "@chakra-ui/react"
import type { CSSProperties, ReactNode } from "react"
import { chartColorVar } from "./colors"

export const CHART_HEIGHT = 110

// One equal place per day. The drawing and the hit buttons share this, so hover lands on the drawn day.
export const slotRow = (places: number, range?: number): CSSProperties => ({
  display: "grid",
  gridTemplateColumns: `repeat(${places}, minmax(0, 1fr))`,
  // Range 14 has no gap, so that a week background can be one block.
  columnGap: range === 30 ? "1px" : "0px",
})

export const slotCenter = (i: number, places: number) => `${((i + 0.5) / places) * 100}%`

export function Slots({
  places,
  range,
  children,
}: {
  places: number
  range?: number
  children: (i: number) => ReactNode
}) {
  return (
    <Box position="absolute" inset="0" style={slotRow(places, range)}>
      {Array.from({ length: places }, (_, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: a place is its position and never moves
        <Box key={i} data-slot={i} position="relative" display="flex" justifyContent="center">
          {children(i)}
        </Box>
      ))}
    </Box>
  )
}

export function NoDataMark({ day, baseY }: { day: number; baseY: number }) {
  return (
    <Box
      data-nodata={day}
      position="absolute"
      w="70%"
      maxW="16px"
      h="3px"
      borderRadius="tiny"
      style={{ top: baseY - 3, background: chartColorVar("gray") }}
    />
  )
}

// A line over the whole chart, coming days included.
export function Baseline({ y }: { y: number }) {
  return (
    <svg
      width="100%"
      height={CHART_HEIGHT}
      // Positioned, so that it paints over the week background.
      style={{ display: "block", overflow: "visible", position: "relative" }}
      aria-hidden
    >
      <line data-baseline x1="0" x2="100%" y1={y} y2={y} stroke="var(--chakra-colors-border)" />
    </svg>
  )
}
