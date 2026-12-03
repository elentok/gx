import { Box, chakra, Text } from "@chakra-ui/react"
import { useSearchParams } from "react-router"
import { useConnectionContext } from "../connection"
import { useFetchedReady } from "../useReady"
import { useEpicList, type FetchEpicList } from "../epics/list"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import type { StatsAmount } from "../generated/server"
import type { ChartColor, DaySeries } from "../ui/day-chart/DayChart"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { StatCard } from "../ui/stat-card/StatCard"
import { exactCount, exactMoney, shortCount, shortMoney } from "../ui/stat-card/format"
import { amounts, costCardProps, formatDuration } from "./costCards"
import { DesignStats } from "./DesignStats"
import { LimitBurnCards } from "./LimitBurnCards"
import { Section } from "./Section"
import {
  parseRange,
  rangeOptionLabel,
  rangeSubtitle,
  RANGES,
  useStats,
  type FetchStats,
  type Stats,
} from "./stats"
import { WebPerformance, type PerfTab } from "./WebPerformance"

const sum = (values: number[]) => values.reduce((a, v) => a + v, 0)
const perDay = (values: number[]) =>
  shortCount(values.length === 0 ? 0 : sum(values) / values.length)
const total = (values: number[]) => shortCount(sum(values))
// The day axis every stat card draws.
const axisOf = ({ days, range, coming_days }: Stats) => ({
  days,
  range,
  comingDays: coming_days,
})

function Throughput({ stats }: { stats: Stats }) {
  const { throughput: t } = stats
  return (
    <Section id="stats-throughput" title="Throughput" tone="running">
      <StatCard
        title="Tickets merged"
        {...axisOf(stats)}
        series={[{ key: "tickets", label: "Tickets", color: "blue", values: t.tickets_merged }]}
      />
      <StatCard
        title="Epics merged"
        {...axisOf(stats)}
        series={[{ key: "epics", label: "Epics", color: "blue", values: t.epics_merged }]}
      />
      <StatCard
        title="Designs completed"
        {...axisOf(stats)}
        series={[{ key: "designs", label: "Designs", color: "blue", values: t.designs_completed }]}
      />
      <StatCard
        title="Lines of code"
        {...axisOf(stats)}
        chart="diverging"
        headline={`+${total(t.lines_added)} −${total(t.lines_removed)}`}
        small=""
        series={[
          { key: "added", label: "Added", color: "blue", values: t.lines_added },
          { key: "removed", label: "Removed", color: "purple", values: t.lines_removed },
        ]}
      />
      <StatCard
        title="Follow-ups"
        {...axisOf(stats)}
        chart="side-by-side"
        headline={`${total(t.follow_ups_created)} created · ${total(t.follow_ups_finished)} finished`}
        small={`${perDay(t.follow_ups_created)}/day created · ${perDay(t.follow_ups_finished)}/day finished`}
        series={[
          { key: "created", label: "Created", color: "blue", values: t.follow_ups_created },
          { key: "finished", label: "Finished", color: "green", values: t.follow_ups_finished },
        ]}
      />
      <StatCard
        title="Forked tickets"
        {...axisOf(stats)}
        chart="stacked"
        series={[
          { key: "code-review", label: "Code review", color: "pink", values: t.forks_code_review },
          { key: "verify", label: "Verify", color: "cyan", values: t.forks_verify },
          { key: "other", label: "Other", color: "gray", values: t.forks_other },
        ]}
      />
      <StatCard
        title="Waiting for design"
        {...axisOf(stats)}
        chart="line"
        headline={shortCount(t.waiting_for_design.at(-1) ?? 0)}
        small="maps open now"
        series={[
          { key: "waiting", label: "Open maps", color: "blue", values: t.waiting_for_design },
        ]}
      />
    </Section>
  )
}

function MentalHealth({ stats }: { stats: Stats }) {
  const { mental_health: m } = stats
  const unlocks = sum(m.break_unlocks) + sum(m.bedtime_unlocks)
  const perDayUnlocks = m.break_unlocks.map((v, i) => v + (m.bedtime_unlocks[i] ?? 0))
  return (
    <Section id="stats-mental-health" title="Mental health" tone="waiting">
      <StatCard
        title="Breaks and unlocks"
        {...axisOf(stats)}
        chart="side-by-side"
        headline={`${total(m.break_starts)} Breaks · ${shortCount(unlocks)} unlocks`}
        small={`${perDay(m.break_starts)}/day Breaks · ${perDay(perDayUnlocks)}/day unlocks · ${total(m.break_unlocks)} Break, ${total(m.bedtime_unlocks)} Bedtime · ignores the project filter`}
        series={[
          { key: "breaks", label: "Breaks", color: "green", values: m.break_starts },
          { key: "break-unlocks", label: "Break unlocks", color: "amber", values: m.break_unlocks },
          {
            key: "bedtime-unlocks",
            label: "Bedtime unlocks",
            color: "red",
            values: m.bedtime_unlocks,
          },
        ]}
      />
    </Section>
  )
}

function Cost({ stats, project }: { stats: Stats; project: string }) {
  return (
    <Section id="stats-cost" title="Cost and effort" tone="waiting">
      {LimitBurnCards({ ...axisOf(stats), burns: stats.limit_burn, project }).map((card) => (
        <StatCard key={card.id} {...card} />
      ))}
      <StatCard
        {...costCardProps(
          stats,
          "Tokens",
          (g) => g.tokens,
          (h) => h.tokens,
          { short: shortCount, exact: exactCount },
          (stamps) => (stamps ? " · older days from ticket stamps (lighter)" : ""),
        )}
      />
      <StatCard
        {...costCardProps(
          stats,
          "Spend (est.)",
          (g) => g.spend,
          (h) => h.dollars,
          { short: shortMoney, exact: exactMoney },
          () => " · older days count Codex as $0",
        )}
      />
    </Section>
  )
}

function Grilling({ stats }: { stats: Stats }) {
  const { grilling: g } = stats
  const card = (title: string, label: string, data: StatsAmount[]) => {
    const values = amounts(data)
    return (
      <StatCard
        title={title}
        {...axisOf(stats)}
        series={[{ key: "count", label, color: "blue", values }]}
      />
    )
  }
  return (
    <Section id="stats-grilling" title="Grilling" tone="done">
      {card("Words read", "Words", g.words)}
      {card("Questions asked", "Questions", g.questions)}
    </Section>
  )
}

const REASON_COLORS: ChartColor[] = ["blue", "purple", "pink", "cyan", "light-gray"]
// Keyed by type, so a type keeps its color whatever else is in the range.
const EVENT_COLORS: Record<string, ChartColor> = {
  "conflict-hit": "blue",
  "ticket-started-over": "purple",
  "manual-merge": "pink",
  "recovery-escalated": "cyan",
  "paused-rate-limit": "light-gray",
  "launch-failed": "sand",
}
// In legend and stack order, the first on the baseline.
const ENDINGS: { key: string; label: string; color: ChartColor }[] = [
  { key: "web", label: "Web", color: "green" },
  { key: "gx", label: "gx", color: "blue-green" },
  { key: "tui", label: "TUI", color: "amber" },
  { key: "cli", label: "CLI", color: "orange" },
  { key: "unknown", label: "Unknown", color: "gray" },
]

const countSeries = (key: string, days: { [key: string]: number }[]) => days.map((d) => d[key] ?? 0)
const keysOf = (days: { [key: string]: number }[]) =>
  [...new Set(days.flatMap((d) => Object.keys(d)))].sort()

function Friction({ stats }: { stats: Stats }) {
  const { friction: f } = stats

  // The server names the top reasons (plus "other" when more exist); the rest are summed into "other" and listed in the tooltip.
  const top = f.pause_reasons.filter((r) => r !== "other")
  const foldedKeys = keysOf(f.pauses_by_reason).filter((k) => !top.includes(k))
  const pauseSeries: DaySeries[] = top.map((r, i) => ({
    key: r,
    label: r,
    color: REASON_COLORS[i % REASON_COLORS.length],
    values: countSeries(r, f.pauses_by_reason),
  }))
  if (f.pause_reasons.includes("other")) {
    pauseSeries.push({
      key: "other",
      label: "other",
      color: "gray",
      values: f.pauses_by_reason.map((d) => sum(foldedKeys.map((k) => d[k] ?? 0))),
    })
  }
  const folded = foldedKeys.map((k) => ({
    key: k,
    label: k,
    values: countSeries(k, f.pauses_by_reason),
  }))

  const eventSeries: DaySeries[] = keysOf(f.run_events).map((k) => ({
    key: k,
    label: k,
    color: EVENT_COLORS[k] ?? "gray",
    values: countSeries(k, f.run_events),
  }))
  const endingSeries: DaySeries[] = ENDINGS.map((e) => ({
    ...e,
    values: countSeries(e.key, f.pause_endings),
  }))

  return (
    <Section id="stats-friction" title="Friction" tone="paused">
      <StatCard
        title="Pauses"
        {...axisOf(stats)}
        chart="stacked"
        series={pauseSeries}
        folded={folded}
      />
      <StatCard title="Run events" {...axisOf(stats)} chart="stacked" series={eventSeries} />
      <StatCard
        title="Pause endings"
        {...axisOf(stats)}
        chart="stacked"
        series={endingSeries}
        headline={f.web_share === undefined ? "—" : `${Math.round(f.web_share * 100)}% web`}
        small={
          f.median_resume_secs === undefined
            ? ""
            : `median ${formatDuration(f.median_resume_secs)} to resume`
        }
      />
    </Section>
  )
}

const seconds = (ms: number) => `${(ms / 1000).toFixed(1)}s`

const UNDER_TARGET: ChartColor = "green"
const OVER_TARGET: ChartColor = "red"

function Launch({ stats }: { stats: Stats }) {
  const { launch: l } = stats
  const steps = Object.entries(l.step_median_ms).sort(([a], [b]) => a.localeCompare(b))
  return (
    <Section id="stats-launch" title="Launch" tone="running">
      <StatCard
        title="Launch time"
        {...axisOf(stats)}
        headline={l.median_ms === undefined ? "—" : seconds(l.median_ms)}
        small={
          l.share_under_target === undefined
            ? ""
            : `${Math.round(l.share_under_target * 100)}% under ${seconds(l.target_ms)}`
        }
        series={[
          {
            key: "median",
            label: "Median",
            color: UNDER_TARGET,
            values: amounts(l.days).map((v) => (v === null ? null : v / 1000)),
          },
        ]}
        dayColors={l.days.map((d) => {
          if (d.no_data) return undefined
          return d.value <= l.target_ms ? UNDER_TARGET : OVER_TARGET
        })}
        legend={[
          { label: "At or under target", color: UNDER_TARGET },
          { label: "Over target", color: OVER_TARGET },
        ]}
        formatValue={(secs) => seconds(secs * 1000)}
      />
      <Box data-testid="launch-steps" display="flex" flexDirection="column" gap="1">
        <Text fontWeight="medium">Median per step</Text>
        {steps.length === 0 ? (
          <Text color="text.muted">—</Text>
        ) : (
          steps.map(([step, ms]) => (
            <Box key={step} display="flex" justifyContent="space-between">
              <Text color="text.muted">{step}</Text>
              <Text>{seconds(ms)}</Text>
            </Box>
          ))
        )}
      </Box>
    </Section>
  )
}

const selectProps = {
  fontSize: "sm",
  px: "2",
  py: "1",
  borderWidth: "1px",
  borderRadius: "control",
  bg: "transparent",
} as const

function LoadError({ onRetry }: { onRetry: () => void }) {
  return (
    <Box mt="6" display="flex" alignItems="center" gap="3">
      <Text color="text.muted">Could not load stats</Text>
      <Button emphasis="ghost" onClick={onRetry}>
        Retry
      </Button>
    </Box>
  )
}

export function StatsPage({
  fetchStats,
  fetchEpics,
}: {
  fetchStats?: FetchStats
  fetchEpics?: FetchEpicList
}) {
  const conn = useConnectionContext()
  const [params, setParams] = useSearchParams()
  const range = parseRange(params.get("range"))
  const project = params.get("project") ?? ""
  const includeDev = params.get("dev") === "1"
  const perfTab: PerfTab = params.get("perf") === "route" ? "route" : "hard"
  const { stats, failed, stale, refetchFailed, source, retry } = useStats(
    { range, project, includeDev },
    fetchStats,
    conn,
  )
  // failed is false while old numbers are on screen, and source stays null for a new filter.
  useFetchedReady({ failed: failed || refetchFailed, source })
  const { list } = useEpicList(fetchEpics, conn)

  const projects = [
    ...new Set([...(list?.epics.map((e) => e.project) ?? []), ...(project ? [project] : [])]),
  ].sort()
  const set = (key: string, value: string) =>
    setParams((p) => {
      const next = new URLSearchParams(p)
      if (value) next.set(key, value)
      else next.delete(key)
      return next
    })

  return (
    <DetailPage title={{ kind: "Stats" }}>
      <PageHeader
        title="Stats"
        icon={<PageIcon kind="stats" />}
        subtitle={`${project || "All projects"} · ${rangeSubtitle(range)}`}
      />
      <Box display="flex" alignItems="center" gap="4" mt="4">
        <chakra.select
          aria-label="Project"
          value={project}
          onChange={(e) => set("project", e.target.value)}
          {...selectProps}
        >
          <option value="">All projects</option>
          {projects.map((p) => (
            <option key={p} value={p}>
              {p}
            </option>
          ))}
        </chakra.select>
        <chakra.select
          aria-label="Range"
          value={range}
          onChange={(e) => set("range", e.target.value)}
          {...selectProps}
        >
          {RANGES.map((r) => (
            <option key={r} value={r}>
              {rangeOptionLabel(r)}
            </option>
          ))}
        </chakra.select>
      </Box>
      {failed ? (
        <LoadError onRetry={retry} />
      ) : !stats ? (
        <FullScreenLoader label="Loading stats" />
      ) : (
        <Box aria-busy={stale} opacity={stale ? 0.5 : 1} transition="opacity 0.15s">
          {refetchFailed && <LoadError onRetry={retry} />}
          <Throughput stats={stats} />
          <Cost stats={stats} project={project} />
          <Grilling stats={stats} />
          <Friction stats={stats} />
          <Launch stats={stats} />
          <DesignStats designs={stats.designs} />
          <WebPerformance
            data={stats.web_performance}
            days={stats.days}
            range={range}
            tab={perfTab}
            onTab={(t) => set("perf", t === "hard" ? "" : t)}
            includeDev={includeDev}
            onIncludeDev={(on) => set("dev", on ? "1" : "")}
          />
          <MentalHealth stats={stats} />
        </Box>
      )}
    </DetailPage>
  )
}
