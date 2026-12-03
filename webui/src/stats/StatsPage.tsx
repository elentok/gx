import { Box, chakra, Text } from "@chakra-ui/react"
import { useLayoutEffect, useRef, type ReactNode } from "react"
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
import { PinButton } from "../ui/stat-card/PinButton"
import { StatCard, type ChartCard } from "../ui/stat-card/StatCard"
import { exactCount, exactMoney, shortCount, shortMoney } from "../ui/stat-card/format"
import type { Tone } from "../ui/tone"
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
import { useStatsPins, type FetchStatsPins, type PostStatsPin } from "./statsPins"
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

function throughputCards(stats: Stats): ChartCard[] {
  const { throughput: t } = stats
  return [
    {
      id: "tickets-merged",
      title: "Tickets merged",
      ...axisOf(stats),
      series: [{ key: "tickets", label: "Tickets", color: "blue", values: t.tickets_merged }],
    },
    {
      id: "epics-merged",
      title: "Epics merged",
      ...axisOf(stats),
      series: [{ key: "epics", label: "Epics", color: "blue", values: t.epics_merged }],
    },
    {
      id: "designs-completed",
      title: "Designs completed",
      ...axisOf(stats),
      series: [{ key: "designs", label: "Designs", color: "blue", values: t.designs_completed }],
    },
    {
      id: "lines-of-code",
      title: "Lines of code",
      ...axisOf(stats),
      chart: "diverging",
      headline: `+${total(t.lines_added)} −${total(t.lines_removed)}`,
      small: "",
      series: [
        { key: "added", label: "Added", color: "blue", values: t.lines_added },
        { key: "removed", label: "Removed", color: "purple", values: t.lines_removed },
      ],
    },
    {
      id: "follow-ups",
      title: "Follow-ups",
      ...axisOf(stats),
      chart: "side-by-side",
      headline: `${total(t.follow_ups_created)} created · ${total(t.follow_ups_finished)} finished`,
      small: `${perDay(t.follow_ups_created)}/day created · ${perDay(t.follow_ups_finished)}/day finished`,
      series: [
        { key: "created", label: "Created", color: "blue", values: t.follow_ups_created },
        { key: "finished", label: "Finished", color: "green", values: t.follow_ups_finished },
      ],
    },
    {
      id: "forked-tickets",
      title: "Forked tickets",
      ...axisOf(stats),
      chart: "stacked",
      series: [
        { key: "code-review", label: "Code review", color: "pink", values: t.forks_code_review },
        { key: "verify", label: "Verify", color: "cyan", values: t.forks_verify },
        { key: "other", label: "Other", color: "gray", values: t.forks_other },
      ],
    },
    {
      id: "waiting-for-design",
      title: "Waiting for design",
      ...axisOf(stats),
      chart: "line",
      headline: shortCount(t.waiting_for_design.at(-1) ?? 0),
      small: "maps open now",
      series: [{ key: "waiting", label: "Open maps", color: "blue", values: t.waiting_for_design }],
    },
  ]
}

function mentalHealthCards(stats: Stats): ChartCard[] {
  const { mental_health: m } = stats
  const unlocks = sum(m.break_unlocks) + sum(m.bedtime_unlocks)
  const perDayUnlocks = m.break_unlocks.map((v, i) => v + (m.bedtime_unlocks[i] ?? 0))
  return [
    {
      id: "breaks-and-unlocks",
      title: "Breaks and unlocks",
      ...axisOf(stats),
      chart: "side-by-side",
      headline: `${total(m.break_starts)} Breaks · ${shortCount(unlocks)} unlocks`,
      small: `${perDay(m.break_starts)}/day Breaks · ${perDay(perDayUnlocks)}/day unlocks · ${total(m.break_unlocks)} Break, ${total(m.bedtime_unlocks)} Bedtime · ignores the project filter`,
      series: [
        { key: "breaks", label: "Breaks", color: "green", values: m.break_starts },
        { key: "break-unlocks", label: "Break unlocks", color: "amber", values: m.break_unlocks },
        {
          key: "bedtime-unlocks",
          label: "Bedtime unlocks",
          color: "red",
          values: m.bedtime_unlocks,
        },
      ],
    },
  ]
}

function costCards(stats: Stats, project: string): ChartCard[] {
  return [
    ...LimitBurnCards({ ...axisOf(stats), burns: stats.limit_burn, project }),
    {
      id: "tokens",
      ...costCardProps(
        stats,
        "Tokens",
        (g) => g.tokens,
        (h) => h.tokens,
        { short: shortCount, exact: exactCount },
        (stamps) => (stamps ? " · older days from ticket stamps (lighter)" : ""),
      ),
    },
    {
      id: "spend-est",
      ...costCardProps(
        stats,
        "Spend (est.)",
        (g) => g.spend,
        (h) => h.dollars,
        { short: shortMoney, exact: exactMoney },
        () => " · older days count Codex as $0",
      ),
    },
  ]
}

function grillingCards(stats: Stats): ChartCard[] {
  const { grilling: g } = stats
  const card = (id: string, title: string, label: string, data: StatsAmount[]): ChartCard => ({
    id,
    title,
    ...axisOf(stats),
    series: [{ key: "count", label, color: "blue", values: amounts(data) }],
  })
  return [
    card("words-read", "Words read", "Words", g.words),
    card("questions-asked", "Questions asked", "Questions", g.questions),
  ]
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

function frictionCards(stats: Stats): ChartCard[] {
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

  return [
    {
      id: "pauses",
      title: "Pauses",
      ...axisOf(stats),
      chart: "stacked",
      series: pauseSeries,
      folded,
    },
    {
      id: "run-events",
      title: "Run events",
      ...axisOf(stats),
      chart: "stacked",
      series: eventSeries,
    },
    {
      id: "pause-endings",
      title: "Pause endings",
      ...axisOf(stats),
      chart: "stacked",
      series: endingSeries,
      headline: f.web_share === undefined ? "—" : `${Math.round(f.web_share * 100)}% web`,
      small:
        f.median_resume_secs === undefined
          ? ""
          : `median ${formatDuration(f.median_resume_secs)} to resume`,
    },
  ]
}

const seconds = (ms: number) => `${(ms / 1000).toFixed(1)}s`

const UNDER_TARGET: ChartColor = "green"
const OVER_TARGET: ChartColor = "red"

function launchCards(stats: Stats): ChartCard[] {
  const { launch: l } = stats
  return [
    {
      id: "launch-time",
      title: "Launch time",
      ...axisOf(stats),
      headline: l.median_ms === undefined ? "—" : seconds(l.median_ms),
      small:
        l.share_under_target === undefined
          ? ""
          : `${Math.round(l.share_under_target * 100)}% under ${seconds(l.target_ms)}`,
      series: [
        {
          key: "median",
          label: "Median",
          color: UNDER_TARGET,
          values: amounts(l.days).map((v) => (v === null ? null : v / 1000)),
        },
      ],
      dayColors: l.days.map((d) => {
        if (d.no_data) return undefined
        return d.value <= l.target_ms ? UNDER_TARGET : OVER_TARGET
      }),
      legend: [
        { label: "At or under target", color: UNDER_TARGET },
        { label: "Over target", color: OVER_TARGET },
      ],
      formatValue: (secs) => seconds(secs * 1000),
    },
  ]
}

function LaunchSteps({ stats }: { stats: Stats }) {
  const steps = Object.entries(stats.launch.step_median_ms).sort(([a], [b]) => a.localeCompare(b))
  return (
    <Box
      data-testid="launch-steps"
      data-mock-part="median-per-step"
      display="flex"
      flexDirection="column"
      gap="1"
    >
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
  )
}

// The sections' cards, and "Pinned" which takes them out of their sections.
function ChartSections({
  stats,
  project,
  pins,
  onToggle,
  children,
}: {
  stats: Stats
  project: string
  pins: string[]
  onToggle: (id: string, pinned: boolean) => void
  // Drawn between "Launch" and "Mental health".
  children: ReactNode
}) {
  const root = useRef<HTMLDivElement>(null)
  // A pinned card remounts in its new place, which drops the focus.
  const toFocus = useRef<string | null>(null)
  useLayoutEffect(() => {
    if (!toFocus.current) return
    root.current?.querySelector<HTMLElement>(`[data-pin-id="${toFocus.current}"]`)?.focus()
    toFocus.current = null
  })

  const throughput = throughputCards(stats)
  const cost = costCards(stats, project)
  const grilling = grillingCards(stats)
  const friction = frictionCards(stats)
  const launch = launchCards(stats)
  const mentalHealth = mentalHealthCards(stats)
  const byId = new Map(
    [throughput, cost, grilling, friction, launch, mentalHealth].flat().map((c) => [c.id, c]),
  )

  const draw = (card: ChartCard) => {
    const pinned = pins.includes(card.id)
    return (
      <StatCard
        {...card}
        key={card.id}
        // Pins are stored under the card id, so the mock's names are derived: it spells the
        // 5-hour cards out and draws "Tickets merged" as its own part on the longer ranges.
        data-mock-part={
          card.id === "tickets-merged" && stats.range !== 14
            ? `${card.id}-${stats.range}d`
            : card.id.replace("-5h-", "-5-hour-")
        }
        titleControl={
          <PinButton
            id={card.id}
            title={card.title}
            pinned={pinned}
            onToggle={() => {
              toFocus.current = card.id
              onToggle(card.id, !pinned)
            }}
          />
        }
      />
    )
  }
  const section = (
    id: string,
    title: string,
    tone: Tone,
    cards: ChartCard[],
    extra?: ReactNode,
  ) => {
    const left = cards.filter((c) => !pins.includes(c.id))
    if (left.length === 0 && !extra) return null
    return (
      // The mock names a heading by the first word of its id.
      <Section id={id} mockPart={`heading-${id.split("-")[1]}`} title={title} tone={tone}>
        {left.map(draw)}
        {extra}
      </Section>
    )
  }
  const pinnedCards = pins.flatMap((id) => byId.get(id) ?? [])

  return (
    <Box ref={root}>
      {pinnedCards.length > 0 && (
        <Section id="stats-pinned" mockPart="heading-pinned" title="Pinned" tone="muted">
          {pinnedCards.map(draw)}
        </Section>
      )}
      {section("stats-throughput", "Throughput", "running", throughput)}
      {section("stats-cost", "Cost and effort", "waiting", cost)}
      {section("stats-grilling", "Grilling", "done", grilling)}
      {section("stats-friction", "Friction", "paused", friction)}
      {section("stats-launch", "Launch", "running", launch, <LaunchSteps stats={stats} />)}
      {children}
      {section("stats-mental-health", "Mental health", "waiting", mentalHealth)}
    </Box>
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
  fetchPins,
  postPin,
}: {
  fetchStats?: FetchStats
  fetchEpics?: FetchEpicList
  fetchPins?: FetchStatsPins
  postPin?: PostStatsPin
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
  const pins = useStatsPins(fetchPins, postPin, conn)
  const loadFailed = failed || pins.failed
  const retryFailed = () => {
    if (failed || refetchFailed) retry()
    if (pins.failed) pins.retry()
  }
  // failed is false while old numbers are on screen, and source stays null for a new filter.
  useFetchedReady({
    failed: loadFailed || refetchFailed,
    source:
      source === null || pins.source === null
        ? null
        : source === "cache" || pins.source === "cache"
          ? "cache"
          : "network",
  })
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
      <Box data-mock-part="header">
        <PageHeader
          title="Stats"
          icon={<PageIcon kind="stats" />}
          subtitle={`${project || "All projects"} · ${rangeSubtitle(range)}`}
        />
      </Box>
      <Box
        data-mock-part="filters"
        display="flex"
        alignItems="center"
        gap="4"
        mt="4"
        w="fit-content"
      >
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
      {loadFailed ? (
        <LoadError onRetry={retryFailed} />
      ) : !stats || !pins.pins ? (
        <FullScreenLoader label="Loading stats" />
      ) : (
        <Box aria-busy={stale} opacity={stale ? 0.5 : 1} transition="opacity 0.15s">
          {refetchFailed && <LoadError onRetry={retryFailed} />}
          <ChartSections stats={stats} project={project} pins={pins.pins} onToggle={pins.toggle}>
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
          </ChartSections>
        </Box>
      )}
    </DetailPage>
  )
}
