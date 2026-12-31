import { Box, chakra, Link, Text } from "@chakra-ui/react"
import { Fragment, useLayoutEffect, useMemo, useRef, type ReactNode } from "react"
import {
  Link as RouterLink,
  Navigate,
  useLocation,
  useNavigate,
  useParams,
  useSearchParams,
} from "react-router"
import { useWide } from "../useWide"
import type { FetchSessions, FetchSpend } from "./spend"
import { SpendPage } from "./SpendPage"
import {
  DEFAULT_SECTION,
  isSectionSlug,
  PINNED_SECTION,
  sectionSearch,
  STATS_SECTIONS,
  type StatsSlug,
} from "./sections"
import { useConnectionContext } from "../connection"
import { useFetchedReady } from "../useReady"
import { useEpicList, type FetchEpicList } from "../epics/list"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { StatsRangeTwoWeeks, type StatsAmount } from "../generated/server"
import type { ChartColor, DaySeries } from "../ui/day-chart/DayChart"
import type { DayAxis } from "../ui/day-chart/dayAxis"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { PinButton } from "../ui/stat-card/PinButton"
import { StatCard, type ChartCard } from "../ui/stat-card/StatCard"
import { exactCount, exactMoney, shortCount, shortMoney } from "../ui/stat-card/format"
import type { Tone } from "../ui/tone"
import { CHECK_BLOCKS, checksCards, hasCountedRuns, OldRunsNote } from "./ChecksCards"
import { ClaudeGroupCard } from "./ClaudeGroupCard"
import { amounts, costCardProps, formatDuration, groupSpendCard } from "./costCards"
import { DesignStats } from "./DesignStats"
import { limitBurnCards } from "./LimitBurnCards"
import { modelCard } from "./modelCards"
import { quotaCards } from "./QuotaCards"
import { Section } from "./Section"
import { smallTaskCards } from "./smallTaskCards"
import { SpendLimitCard, spendCards } from "./SpendCards"
import {
  axisOf,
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
function throughputCards(stats: Stats, axis: DayAxis): ChartCard[] {
  const { throughput: t } = stats
  return [
    {
      id: "tickets-merged",
      // The mock draws this card as its own part on the longer ranges.
      "data-mock-part":
        stats.range === StatsRangeTwoWeeks ? "tickets-merged" : `tickets-merged-${stats.range}d`,
      title: "Tickets merged",
      axis,
      series: [{ key: "tickets", label: "Tickets", color: "blue", values: t.tickets_merged }],
    },
    {
      id: "epics-merged",
      "data-mock-part": "epics-merged",
      title: "Epics merged",
      axis,
      series: [{ key: "epics", label: "Epics", color: "blue", values: t.epics_merged }],
    },
    {
      id: "designs-completed",
      "data-mock-part": "designs-completed",
      title: "Designs completed",
      axis,
      series: [{ key: "designs", label: "Designs", color: "blue", values: t.designs_completed }],
    },
    {
      id: "lines-of-code",
      "data-mock-part": "lines-of-code",
      title: "Lines of code",
      axis,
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
      "data-mock-part": "follow-ups",
      title: "Follow-ups",
      axis,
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
      "data-mock-part": "forked-tickets",
      title: "Forked tickets",
      axis,
      chart: "stacked",
      series: [
        { key: "code-review", label: "Code review", color: "pink", values: t.forks_code_review },
        { key: "verify", label: "Verify", color: "cyan", values: t.forks_verify },
        { key: "other", label: "Other", color: "gray", values: t.forks_other },
      ],
    },
    {
      id: "waiting-for-design",
      "data-mock-part": "waiting-for-design",
      title: "Waiting for design",
      axis,
      chart: "line",
      headline: shortCount(t.waiting_for_design.at(-1) ?? 0),
      small: "maps open now",
      series: [{ key: "waiting", label: "Open maps", color: "blue", values: t.waiting_for_design }],
    },
  ]
}

function mentalHealthCards(stats: Stats, axis: DayAxis): ChartCard[] {
  const { mental_health: m } = stats
  const unlocks = sum(m.break_unlocks) + sum(m.bedtime_unlocks)
  const perDayUnlocks = m.break_unlocks.map((v, i) => v + (m.bedtime_unlocks[i] ?? 0))
  return [
    {
      id: "breaks-and-unlocks",
      "data-mock-part": "breaks-and-unlocks",
      title: "Breaks and unlocks",
      axis,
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

/** A card that is not a StatCard; it still pins, through the `titleControl` it is given. */
type NodeCard = { id: string; title: string; render: (titleControl: ReactNode) => ReactNode }
// `block` tells apart cards that share a title once they are out of their block.
type PageCard = (ChartCard | NodeCard) & { block?: string }

function costCards(stats: Stats, axis: DayAxis, project: string): PageCard[] {
  const spend = stats.claude_spend
  const limitCard: NodeCard[] = spend.limit
    ? [
        {
          id: "claude-spend-limit",
          title: "Claude spend limit",
          render: (titleControl) => (
            <SpendLimitCard
              spend={spend}
              project={project}
              now={Date.now() / 1000}
              titleControl={titleControl}
            />
          ),
        },
      ]
    : []
  return [
    ...spendCards({ axis, spend, project }),
    ...limitCard,
    ...limitBurnCards({ axis, burns: stats.limit_burn, project }),
    ...quotaCards(stats.limit_burn, axis, project),
    {
      id: "tokens",
      "data-mock-part": "tokens",
      ...costCardProps(
        stats,
        axis,
        "Tokens",
        (g) => g.tokens,
        (h) => h.tokens,
        { short: shortCount, exact: exactCount },
        project,
      ),
    },
    {
      id: "spend-est",
      "data-mock-part": "spend-est",
      ...costCardProps(
        stats,
        axis,
        "Spend (est.)",
        (g) => g.spend,
        (h) => h.dollars,
        { short: shortMoney, exact: exactMoney },
        project,
      ),
    },
    groupSpendCard(stats, axis, "One-off"),
    groupSpendCard(stats, axis, "Judge"),
    ...(stats.claude_usage.days.length > 0
      ? [
          {
            id: "claude-agent-groups",
            title: "Claude Agent groups (est. USD)",
            render: (titleControl: ReactNode) => (
              <ClaudeGroupCard stats={stats} axis={axis} titleControl={titleControl} />
            ),
          },
        ]
      : []),
    ...modelCard(stats, axis, "claude", "Claude"),
    ...modelCard(stats, axis, "codex", "Codex"),
  ]
}

function grillingCards(stats: Stats, axis: DayAxis): ChartCard[] {
  const { grilling: g } = stats
  const card = (
    id: string,
    mockPart: string,
    title: string,
    label: string,
    data: StatsAmount[],
  ): ChartCard => ({
    id,
    "data-mock-part": mockPart,
    title,
    axis,
    series: [{ key: "count", label, color: "blue", values: amounts(data) }],
  })
  const overRange = (v: number | undefined) => (v === undefined ? "—" : shortCount(v))
  return [
    card("words-read", "words-read", "Words read", "Words", g.words),
    card("questions-asked", "questions-asked", "Questions asked", "Questions", g.questions),
    {
      id: "questions-per-epic",
      "data-mock-part": "questions-per-epic",
      title: "Questions per epic",
      axis,
      chart: "line",
      headline: `avg ${overRange(g.range_epic_avg)} · max ${overRange(g.range_epic_max)}`,
      small: "lines cover the 7 days ending each day",
      series: [
        { key: "avg", label: "Average", color: "blue", values: amounts(g.epic_avg) },
        { key: "max", label: "Max", color: "purple", values: amounts(g.epic_max) },
      ],
    },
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

function frictionCards(stats: Stats, axis: DayAxis): ChartCard[] {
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
      "data-mock-part": "pauses",
      title: "Pauses",
      axis,
      chart: "stacked",
      series: pauseSeries,
      folded,
    },
    {
      id: "run-events",
      "data-mock-part": "run-events",
      title: "Run events",
      axis,
      chart: "stacked",
      series: eventSeries,
    },
    {
      id: "pause-endings",
      "data-mock-part": "pause-endings",
      title: "Pause endings",
      axis,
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

function launchCards(stats: Stats, axis: DayAxis): ChartCard[] {
  const { launch: l } = stats
  return [
    {
      id: "launch-time",
      "data-mock-part": "launch-time",
      title: "Launch time",
      axis,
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

function sectionCards(stats: Stats, project: string) {
  const axis = axisOf(stats)
  const throughput = throughputCards(stats, axis)
  const smallTasks = smallTaskCards(stats, axis)
  const cost = costCards(stats, axis, project)
  const grilling = grillingCards(stats, axis)
  const friction = frictionCards(stats, axis)
  const launch = launchCards(stats, axis)
  const mentalHealth = mentalHealthCards(stats, axis)
  const checks = checksCards(stats, axis)
  const byId = new Map(
    [throughput, smallTasks, cost, grilling, friction, launch, mentalHealth]
      .concat(Object.values(checks))
      .flat()
      .map((c) => [c.id, c]),
  )
  return { throughput, smallTasks, cost, grilling, friction, launch, mentalHealth, checks, byId }
}
type SectionCards = ReturnType<typeof sectionCards>

// Pinned ids with no card drawn for these stats are skipped.
const pinnedCardsOf = (byId: Map<string, PageCard>, pins: string[]) =>
  pins.flatMap((id) => byId.get(id) ?? [])

// The sections' cards, and "Pinned" which takes them out of their sections.
function ChartSections({
  slug,
  stats,
  cards,
  pins,
  onToggle,
  children,
}: {
  slug: StatsSlug
  stats: Stats
  cards: SectionCards
  pins: string[]
  onToggle: (id: string, pinned: boolean, onRevert: () => void) => void
  // The Design or Web performance section, drawn when that one is open.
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

  const { smallTasks, ...others } = cards
  const { throughput, cost, grilling, friction, launch, mentalHealth, checks, byId } = others

  const draw = (card: PageCard) => {
    const pinned = pins.includes(card.id)
    const fullTitle = card.block ? `${card.title} · ${card.block}` : card.title
    const titleControl = (
      <PinButton
        id={card.id}
        title={fullTitle}
        pinned={pinned}
        onToggle={() => {
          toFocus.current = card.id
          const hadFocus = document.activeElement?.getAttribute("data-pin-id") === card.id
          onToggle(card.id, !pinned, () => {
            // The person may have moved on while the save was pending. A card that left this
            // section took the focus to the body, and comes back with it.
            const now = document.activeElement
            if (
              hadFocus &&
              (!now || now === document.body || now.getAttribute("data-pin-id") === card.id)
            )
              toFocus.current = card.id
          })
        }}
      />
    )
    if ("render" in card) return <Fragment key={card.id}>{card.render(titleControl)}</Fragment>
    const title = slug === "pinned" ? fullTitle : card.title
    return <StatCard {...card} title={title} key={card.id} titleControl={titleControl} />
  }
  const section = (
    id: string,
    mockPart: string | undefined,
    title: string,
    tone: Tone,
    cards: PageCard[],
    extra?: ReactNode,
  ) => {
    const left = cards.filter((c) => !pins.includes(c.id))
    if (left.length === 0 && !extra) return null
    return (
      <Section id={id} mockPart={mockPart} title={title} tone={tone}>
        {left.map(draw)}
        {extra}
      </Section>
    )
  }
  const pinnedCards = pinnedCardsOf(byId, pins)

  return (
    <Box ref={root}>
      {slug === "pinned" && (
        <Section id="stats-pinned" mockPart="heading-pinned" title="Pinned" tone="muted">
          {pinnedCards.length === 0 ? (
            <Text color="text.muted">Nothing pinned. Pin a card to see it here.</Text>
          ) : (
            pinnedCards.map(draw)
          )}
        </Section>
      )}
      {slug === "throughput" &&
        section("stats-throughput", "heading-throughput", "Throughput", "running", throughput)}
      {slug === "throughput" &&
        section("stats-small-tasks", "heading-small-tasks", "Small tasks", "running", smallTasks)}
      {slug === "cost" && section("stats-cost", "heading-cost", "Cost and effort", "waiting", cost)}
      {slug === "grilling" &&
        section("stats-grilling", "heading-grilling", "Grilling", "done", grilling)}
      {slug === "friction" &&
        section("stats-friction", "heading-friction", "Friction", "paused", friction)}
      {slug === "launch" &&
        section(
          "stats-launch",
          "heading-launch",
          "Launch",
          "running",
          launch,
          <LaunchSteps stats={stats} />,
        )}
      {slug === "checks" && (
        <Box role="region" aria-label="Checks">
          {hasCountedRuns(stats) ? (
            <>
              <OldRunsNote stats={stats} />
              {CHECK_BLOCKS.map(({ key, title, tone }) => (
                <Fragment key={key}>
                  {section(`checks-${key}`, undefined, title, tone, checks[key])}
                </Fragment>
              ))}
            </>
          ) : (
            <Text data-mock-part="no-runs" mt="6" color="text.muted">
              No check runs in this range.
            </Text>
          )}
        </Box>
      )}
      {(slug === "design" || slug === "web-performance") && children}
      {slug === "mental-health" &&
        section("stats-mental-health", "heading-mental", "Mental health", "waiting", mentalHealth)}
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

type StatsProps = {
  fetchStats?: FetchStats
  fetchEpics?: FetchEpicList
  fetchPins?: FetchStatsPins
  postPin?: PostStatsPin
}

// The fetch, the filters and the error sit here, above the section switch, so a section change keeps them.
function OldSections({
  slug,
  fetchStats,
  fetchEpics,
  fetchPins,
  postPin,
}: StatsProps & { slug: StatsSlug }) {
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

  const cards = useMemo(() => (stats ? sectionCards(stats, project) : undefined), [stats, project])
  const hasPinned = !!cards && !!pins.pins && pinnedCardsOf(cards.byId, pins.pins).length > 0

  return (
    <Layout slug={slug} hasPinned={hasPinned}>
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
      ) : !stats || !cards || !pins.pins ? (
        <FullScreenLoader label="Loading stats" />
      ) : (
        <Box aria-busy={stale} opacity={stale ? 0.5 : 1} transition="opacity 0.15s">
          {refetchFailed && <LoadError onRetry={retryFailed} />}
          <ChartSections
            slug={slug}
            stats={stats}
            cards={cards}
            pins={pins.pins}
            onToggle={pins.toggle}
          >
            {slug === "design" ? (
              <DesignStats designs={stats.designs} />
            ) : (
              <WebPerformance
                data={stats.web_performance}
                days={stats.days}
                range={range}
                tab={perfTab}
                onTab={(t) => set("perf", t === "hard" ? "" : t)}
                includeDev={includeDev}
                onIncludeDev={(on) => set("dev", on ? "1" : "")}
              />
            )}
          </ChartSections>
        </Box>
      )}
    </Layout>
  )
}

function Layout({
  slug,
  hasPinned,
  children,
}: {
  slug: StatsSlug
  hasPinned: boolean
  children: ReactNode
}) {
  const wide = useWide()
  return (
    <DetailPage title={{ kind: "Stats" }}>
      <Box display="flex" flexDirection={wide ? "row" : "column"} gap="6" alignItems="flex-start">
        {/* Open Pinned stays listed after its last unpin, until the person leaves it. */}
        <Switcher slug={slug} showPinned={hasPinned || slug === "pinned"} />
        <Box flex="1" minW="0" w="full">
          {children}
        </Box>
      </Box>
    </DetailPage>
  )
}

function Switcher({ slug, showPinned }: { slug: StatsSlug; showPinned: boolean }) {
  const wide = useWide()
  const { search } = useLocation()
  const navigate = useNavigate()
  const entries = showPinned ? [PINNED_SECTION, ...STATS_SECTIONS] : STATS_SECTIONS
  const to = (next: StatsSlug) =>
    `/stats/${next}${sectionSearch(new URLSearchParams(search), slug, next)}`
  if (!wide) {
    return (
      <chakra.select
        aria-label="Section"
        value={slug}
        onChange={(e) => navigate(to(e.target.value as StatsSlug))}
        mt="2"
        {...selectProps}
      >
        {entries.map((s) => (
          <option key={s.slug} value={s.slug}>
            {s.label}
          </option>
        ))}
      </chakra.select>
    )
  }
  return (
    <Box
      as="nav"
      aria-label="Sections"
      flex="none"
      w="44"
      mt="2"
      display="flex"
      flexDirection="column"
      gap="1"
    >
      {entries.map((s) => (
        <Link
          key={s.slug}
          asChild
          px="2"
          py="1"
          borderRadius="control"
          fontWeight={s.slug === slug ? "600" : "400"}
          color={s.slug === slug ? "text" : "text.muted"}
          bg={s.slug === slug ? "surface.raised" : undefined}
        >
          <RouterLink to={to(s.slug)} aria-current={s.slug === slug ? "page" : undefined}>
            {s.label}
          </RouterLink>
        </Link>
      ))}
    </Box>
  )
}

export function StatsPage(
  props: StatsProps & { fetchSpend?: FetchSpend; fetchSessions?: FetchSessions },
) {
  const { section } = useParams()
  const { search } = useLocation()
  if (section === undefined || !isSectionSlug(section)) {
    return (
      <Navigate replace to={`/stats/${DEFAULT_SECTION}${section === undefined ? search : ""}`} />
    )
  }
  // Spend has no pins loaded, so its switcher lists no Pinned entry.
  return section === "spend" ? (
    <Layout slug={section} hasPinned={false}>
      <SpendPage fetchSpend={props.fetchSpend} fetchSessions={props.fetchSessions} />
    </Layout>
  ) : (
    <OldSections slug={section} {...props} />
  )
}
