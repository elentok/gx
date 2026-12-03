import { Box, Text } from "@chakra-ui/react"
import type { DayAxis, DayLabelKind } from "./dayAxis"
import { dayLabel } from "./dayLabel"
import { CHART_HEIGHT, slotRow } from "./slots"

const WEEK = 7
// The spacing of the "30-day-dates" labels.
const THIRTY_DAYS = 30
// A dated label this close to the end would run into "Today".
const TODAY_ROOM = 5
// A date in the last third still reaches "Today" on the narrowest cards (three columns beside the
// docked sidebar), so it hides there and stays on wider ones.
const NEAR_TODAY = 2 / 3
const NARROW = "@container (max-width: 239px)"

// One block behind the last seven places, coming days included.
export function WeekBand({ axis }: { axis: DayAxis }) {
  if (!axis.weekBand) return null
  const places = axis.days.length + axis.comingDays.length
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
function labelAt(keys: string[], dataDays: number, kind: DayLabelKind, i: number) {
  if (kind === "day-of-month") return String(Number(keys[i].split("-")[2]))
  if (i === dataDays - 1) return "Today"
  const step = kind === "30-day-dates" ? THIRTY_DAYS : WEEK
  return i % step === 0 && i < dataDays - TODAY_ROOM ? dayLabel(keys[i]) : ""
}

// The line under a chart. It shares the chart's slots, so each label lines up with its day.
export function DayLabels({ axis }: { axis: DayAxis }) {
  const { days, comingDays, labels, gap } = axis
  if (!labels) return null
  const everyDay = labels === "day-of-month"
  const keys = [...days, ...comingDays]
  return (
    <Box mt="1" containerType="inline-size" style={slotRow(keys.length, gap)}>
      {keys.map((key, i) => {
        const text = labelAt(keys, days.length, labels, i)
        const today = everyDay && i === days.length - 1
        const nearToday = !everyDay && text !== "Today" && i > days.length * NEAR_TODAY
        return (
          <Box
            key={key}
            display="flex"
            minW="0"
            // A date starts at its place and "Today" ends at the right edge; both are wider than a place.
            justifyContent={everyDay ? "center" : text === "Today" ? "flex-end" : "flex-start"}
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
