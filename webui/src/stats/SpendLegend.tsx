import { Box, Text } from "@chakra-ui/react"
import { chartColorVar } from "../ui/day-chart/DayChart"
import { exactMoney } from "../ui/stat-card/format"
import type { Split } from "../generated/statsspend"
import { entryColor, entryLabel } from "./spendBars"

/** One swatch per Agent group, plus the limit line's entry unless this is a range card. */
export function Legend({
  totals,
  harness,
  range,
  split,
  labels,
}: {
  totals: [string, number][]
  harness: string
  range: boolean
  split: Split
  labels?: Record<string, string>
}) {
  return (
    <Box
      display="flex"
      flexWrap="wrap"
      gap="2px 14px"
      mt="2"
      fontSize="13px"
      data-testid="spend-legend"
    >
      {totals.map(([g, d]) => (
        <Box key={g} display="inline-flex" alignItems="center" gap="1">
          <Box w="8px" h="8px" borderRadius="tiny" bg={chartColorVar(entryColor(split, g))} />
          <span>{entryLabel(split, harness, g, labels)}</span>
          <Text as="span" color="text.dim">
            {exactMoney(d)}
          </Text>
        </Box>
      ))}
      {!range && (
        <Box display="inline-flex" alignItems="center" gap="1">
          <Box w="14px" borderTopWidth="2px" borderColor="text" />
          <span>Limit used (right axis)</span>
        </Box>
      )}
    </Box>
  )
}
