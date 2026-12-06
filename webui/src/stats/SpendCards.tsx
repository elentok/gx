import { Box } from "@chakra-ui/react"
import type { StatsSpend } from "../generated/server"
import { periodWords, spendAmount, spendForecastLine } from "../usage/format"
import { Card } from "../ui/card/Card"
import type { DayAxis } from "../ui/day-chart/dayAxis"
import { SpendLineChart, type SpendPoint } from "../ui/day-chart/SpendLineChart"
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

const dateLabel = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric" })
const labelOf = (sec: number) => dateLabel.format(new Date(sec * 1000))

/** The current period of the Spend limit; none until a limit is stored. `now` is epoch seconds. */
export function SpendLimitCard({
  spend,
  project,
  now,
}: {
  spend: StatsSpend
  project: string
  now: number
}) {
  const { limit } = spend
  if (!limit) return null
  const samples = spend.samples ?? []
  const money = (n: number) => spendAmount(limit.symbol, n)
  const words = limit.period ? periodWords[limit.period] : undefined
  const pastReset =
    limit.waiting === true || (limit.resets_at !== undefined && now >= limit.resets_at)
  const start = spend.axis_start ?? samples[0]?.received_at ?? now
  const end = spend.axis_end ?? now
  const last = samples[samples.length - 1]
  const forecast = pastReset ? undefined : spendForecastLine(spend.forecast)
  const points: SpendPoint[] = samples.map((s) => ({ at: s.received_at, value: s.used }))

  // The dashed line needs an end time; only a period with a reset time has one.
  let dashedTo: SpendPoint | undefined
  const f = spend.forecast
  if (!pastReset && last && f?.status === "projected" && spend.axis_end !== undefined) {
    dashedTo =
      f.runs_out_at !== undefined && f.runs_out_at < spend.axis_end
        ? { at: f.runs_out_at, value: limit.limit }
        : { at: spend.axis_end, value: (f.at_reset / 100) * limit.limit }
  }

  return (
    <Card title="Claude spend limit" data-mock-part="spend-period-card">
      <Box display="flex" alignItems="baseline" gap="2" flexWrap="wrap">
        <Box as="span" data-part="headline" fontSize="2xl" fontWeight="600">
          {money(limit.used)}
        </Box>
        <Box as="span" fontSize="xs" color="text.muted">
          {`of ${money(limit.limit)}${words ? ` ${words}` : ""}`}
        </Box>
      </Box>
      {forecast && (
        <Box
          mb="2"
          fontSize="xs"
          color={forecast.warn ? "tone.deadlocked.fg" : "text.muted"}
          data-part="forecast-text"
        >
          {forecast.text}
        </Box>
      )}
      <SpendLineChart
        samples={points}
        limit={limit.limit}
        start={start}
        end={end}
        forecast={dashedTo}
      />
      <Box
        display="flex"
        justifyContent="space-between"
        gap="3"
        mt="1"
        fontSize="xs"
        color="text.faint"
      >
        <span>{labelOf(start)}</span>
        <span>{`limit ${money(limit.limit)}`}</span>
        {spend.axis_end !== undefined ? (
          <span>{`resets ${labelOf(spend.axis_end)}`}</span>
        ) : (
          <span />
        )}
      </Box>
      {project && <AllProjectsNote />}
    </Card>
  )
}
