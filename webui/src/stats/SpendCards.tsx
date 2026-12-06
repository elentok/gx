import { Box } from "@chakra-ui/react"
import type { StatsSpend } from "../generated/server"
import { spendAmount, spendForecastLine } from "../usage/format"
import type { DayAxis } from "../ui/day-chart/dayAxis"
import type { ChartCard } from "../ui/stat-card/StatCard"
import { AllProjectsNote, startsNote } from "./LimitBurnCards"

/** The Claude spend card; none until some spend sample exists. */
export function spendCards({
  axis,
  spend,
  project,
}: {
  axis: DayAxis
  spend: StatsSpend
  project: string
}): ChartCard[] {
  if (!spend.has_samples) return []
  const money = (n: number) => spendAmount(spend.currency, n)
  const values = spend.days.map((d) => (d.no_data ? null : d.amount))
  const forecast = spendForecastLine(spend.forecast)
  const partial = spend.start_day !== undefined
  return [
    {
      id: "claude-spend",
      "data-mock-part": "spend-daily-card",
      title: "Claude spend",
      axis,
      partial,
      headline: money(spend.sum),
      small: `${money(spend.average)}/day${startsNote(spend.start_day)}`,
      // One series: StatCard draws no legend. "blue" is the Claude burn cards' colour.
      series: [{ key: "spent", label: "Spent", color: "blue", values }],
      formatValue: money,
      footer: (
        <>
          <Box
            display="flex"
            justifyContent="space-between"
            gap="3"
            mt="1"
            fontSize="xs"
            color="text.muted"
          >
            {spend.week_average !== undefined ? (
              <span>7-day average: {money(spend.week_average)} a day</span>
            ) : (
              <span />
            )}
            {forecast && (
              <span
                style={
                  forecast.warn ? { color: "var(--chakra-colors-tone-deadlocked-fg)" } : undefined
                }
              >
                {forecast.text}
              </span>
            )}
          </Box>
          {project && <AllProjectsNote />}
        </>
      ),
    },
  ]
}
