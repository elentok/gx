import { Box, Text } from "@chakra-ui/react"
import { dayLabel } from "./dayLabel"
import { CHART_HEIGHT, slotRow } from "./slots"

const WEEK = 7
// A dated label this close to the end would run into "Today".
const TODAY_ROOM = 5
// A date in the last third still reaches "Today" on the narrowest cards (three columns beside the
// docked sidebar), so it hides there and stays on wider ones.
const NEAR_TODAY = 2 / 3
const NARROW = "@container (max-width: 239px)"

// One block behind the last seven places of the two-week range, coming days included.
export function WeekBand({ places, range }: { places: number; range?: number }) {
  if (range !== 14) return null
  return (
    <Box
      data-week-band
      position="absolute"
      top="0"
      h={`${CHART_HEIGHT}px`}
      bg="sidebar.hover"
      style={{
        left: `${(Math.max(0, places - WEEK) / places) * 100}%`,
        width: `${(Math.min(WEEK, places) / places) * 100}%`,
      }}
    />
  )
}

// What to write under place `i`. "Today" is the last data day, never the browser's clock.
function labelAt(keys: string[], dataDays: number, range: number, i: number) {
  if (range === 14) return String(Number(keys[i].split("-")[2]))
  if (i === dataDays - 1) return "Today"
  const step = range === 90 ? 30 : WEEK
  return i % step === 0 && i < dataDays - TODAY_ROOM ? dayLabel(keys[i]) : ""
}

// The line under a chart. It shares the chart's slots, so each label lines up with its day.
export function DayLabels({
  days,
  comingDays,
  range,
}: {
  days: string[]
  comingDays: string[]
  range?: number
}) {
  if (range === undefined) return null
  const keys = [...days, ...comingDays]
  return (
    <Box mt="1" containerType="inline-size" style={slotRow(keys.length, range)}>
      {keys.map((key, i) => {
        const text = labelAt(keys, days.length, range, i)
        const today = range === 14 && i === days.length - 1
        const nearToday = range !== 14 && text !== "Today" && i > days.length * NEAR_TODAY
        return (
          <Box
            key={key}
            display="flex"
            minW="0"
            // A date starts at its place and "Today" ends at the right edge; both are wider than a place.
            justifyContent={range === 14 ? "center" : text === "Today" ? "flex-end" : "flex-start"}
          >
            <Text
              data-day-label={i}
              data-today={today || undefined}
              fontSize="11px"
              lineHeight="1.4"
              whiteSpace="nowrap"
              color="text.dim"
              css={nearToday ? { [NARROW]: { display: "none" } } : undefined}
              style={today ? { color: "var(--chakra-colors-text)", fontWeight: 700 } : undefined}
            >
              {text}
            </Text>
          </Box>
        )
      })}
    </Box>
  )
}
