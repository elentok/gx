import { Box, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import { useLocation, useSearchParams } from "react-router"
import { useConnectionContext } from "../connection"
import type { DayCoverage, Window } from "../generated/server"
import type { Split } from "../generated/statsspend"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { Card } from "../ui/card/Card"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { GxMenu, type MenuEntry } from "../ui/menu/Menu"
import { TextBox } from "../ui/text-box/TextBox"
import { exactMoney } from "../ui/stat-card/format"
import { useFetchedReady } from "../useReady"
import { useDevice } from "../useWide"
import { formatDuration } from "./costCards"
import { CostPerSession } from "./CostPerSession"
import { Section } from "./Section"
import { type BarSlot, barSizeName, describeFilter, type SpendView } from "./spendBars"
import { type OpenBar, openBarOf, SpendSessionsDialog } from "./SpendSessionsDialog"
import { gapLine, notOpenLine, windowCoverage } from "./spendCoverage"
import { type DateRange, localDay, rangeError } from "./spendRange"
import { SpendChart } from "./SpendChart"
import {
  fetchSessions as readSessions,
  useSpend,
  type FetchSessions,
  type FetchSpend,
} from "./spend"
import { clockOf, isFiveHour, windowLength } from "./spendWindow"

// The keys are the server's harness keys, as on a window and a line.
const HARNESSES = [
  { name: "Claude", key: "claude" },
  { name: "Codex", key: "codex" },
]

const titleOf = (w: Window) =>
  w.gateway
    ? `${w.harness} · ${w.gateway.period} gateway period`
    : `${w.harness} · ${windowLength(w)} window`

const cardPart = (w: Window) =>
  `${w.harness.toLowerCase()}-${w.gateway ? "gateway" : isFiveHour(w) ? "5h" : "weekly"}-card`

/** A gateway amount in its own currency: the symbol the gateway reports, not always `$`. */
const gatewayMoney = (symbol: string | undefined, n: number) =>
  !symbol || symbol === "$"
    ? exactMoney(n)
    : `${symbol}${n.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`

/** "at 14:05" for a sample from today, "on Dec 12" for an older one. */
function sampleWhen(at: string | undefined, now: number): string {
  if (!at) return ""
  const d = new Date(at)
  if (d.toDateString() === new Date(now).toDateString()) {
    return ` at ${d.toLocaleTimeString("en-US", { hour: "2-digit", minute: "2-digit", hour12: false })}`
  }
  return ` on ${d.toLocaleDateString("en-US", { month: "short", day: "numeric" })}`
}

/** "gx counted $201.40 · 94%": the share is dropped when it cannot be told. */
function gxCountedLine(w: Window): string {
  const g = w.gateway
  const total = `${w.at_least ? "at least " : ""}${exactMoney(g?.total ?? 0)}`
  if (!g?.has_share) return `gx counted ${total}`
  const pct = `${w.at_least ? "at least " : ""}${g.early ? "about " : ""}${g.share ?? 0}%`
  return `gx counted ${total} · ${pct}${g.early ? " since early reset" : ""}`
}

function GatewayHead({ w }: { w: Window }) {
  const now = Date.now()
  const g = w.gateway
  return (
    <Box mb="1">
      {!g?.no_reading && (
        <Text fontSize="30px" fontWeight="600" lineHeight="1.2">
          {gatewayMoney(g?.symbol, g?.used ?? 0)}
          <Text as="span" fontSize="13px" fontWeight="400" color="text.dim">
            {` of ${gatewayMoney(g?.symbol, g?.limit ?? 0)}${sampleWhen(g?.span_end ?? g?.sample_at, now)}`}
          </Text>
        </Text>
      )}
      <Text color="text.dim" fontSize="13px">
        {gxCountedLine(w)}
      </Text>
    </Box>
  )
}

/** A monthly period resets days away: "12d 4h" for a day or more, else the usual short form. */
function gatewayCountdown(secs: number): string {
  const hours = Math.floor(secs / 3600)
  return hours >= 24 ? `${Math.floor(hours / 24)}d ${hours % 24}h` : formatDuration(secs)
}

/** `short` is the phone line: the big amount above it already says "at least", and it must fit one row. */
export function limitLine(w: Window, now: number, atLeast = false, short = false): string {
  if (w.no_reading || w.gateway?.no_reading) return "No limit reading"
  const head = `Limit at ${Math.round(w.percent)}%`
  if (w.percent <= 0) return head
  const secs = Math.max(0, Math.round((new Date(w.end as string).getTime() - now) / 1000))
  const perPoint = w.show_dollars
    ? short
      ? ` · ${exactMoney(w.dollars)} per point`
      : ` · ${atLeast ? "at least " : ""}${exactMoney(w.dollars)} per limit point`
    : ""
  // A past window (it has a next one) already reset.
  const resets =
    w.next_start !== 0
      ? ""
      : ` · resets in ${w.gateway ? gatewayCountdown(secs) : formatDuration(secs)}`
  return `${head}${resets}${perPoint}`
}

/** "<limit id>@<window start>": the value of one `step` URL param. */
const stepValue = (limitId: string, start: number) => `${limitId}@${start}`

function StepButtons({
  w,
  onStep,
}: {
  w: Window
  onStep: (limitId: string, start: number | null) => void
}) {
  return (
    <Box display="flex" gap="2" mt="2" data-testid="spend-step">
      <Button
        emphasis="secondary"
        size="sm"
        disabled={w.previous_start === 0}
        onClick={() => onStep(w.limit_id, w.previous_start)}
      >
        Previous
      </Button>
      <Button
        emphasis="secondary"
        size="sm"
        disabled={w.next_start === 0}
        onClick={() => onStep(w.limit_id, w.next_start)}
      >
        Next
      </Button>
      <Button
        emphasis="ghost"
        size="sm"
        disabled={w.next_start === 0}
        onClick={() => onStep(w.limit_id, null)}
      >
        Current
      </Button>
    </Box>
  )
}

function GroupPicker({
  groups,
  group,
  onPick,
}: {
  groups: string[]
  group: string
  onPick: (group: string) => void
}) {
  const names = [...new Set([...groups, ...(group ? [group] : [])])].sort()
  const entry = (value: string, label: string): MenuEntry => ({
    value,
    label,
    current: value === group,
    onSelect: () => onPick(value),
  })
  return (
    <Box display="flex" alignItems="center" gap="2" mt="4" data-mock-part="group-filter">
      <Text color="text.dim" fontSize="sm">
        Agent group
      </Text>
      <GxMenu
        placement="bottom-start"
        trigger={
          <Button emphasis="secondary">
            {group || "All"}
            <span aria-hidden> ▾</span>
          </Button>
        }
        items={[entry("", "All"), ...names.map((n) => entry(n, n))]}
      />
    </Box>
  )
}

/** The step filter: the value is the entry's fixed key, the text is its label. */
function StepPicker({
  entries,
  stepKey,
  onPick,
}: {
  entries: { key: string; label: string }[]
  stepKey: string
  onPick: (key: string) => void
}) {
  const listed = entries.some((e) => e.key === stepKey)
  const all = !stepKey || listed ? entries : [...entries, { key: stepKey, label: stepKey }]
  const shown = all.find((e) => e.key === stepKey)?.label ?? "All"
  return (
    <Box display="flex" alignItems="center" gap="2" mt="4" data-mock-part="step-filter">
      <Text color="text.dim" fontSize="sm">
        Step
      </Text>
      <GxMenu
        placement="bottom-start"
        trigger={
          <Button emphasis="secondary">
            {shown}
            <span aria-hidden> ▾</span>
          </Button>
        }
        items={[
          { value: "", label: "All", current: !stepKey, onSelect: () => onPick("") },
          ...all.map((e) => ({
            value: e.key,
            label: e.label,
            current: e.key === stepKey,
            onSelect: () => onPick(e.key),
          })),
        ]}
      />
    </Box>
  )
}

/** The "Split by" control: what bars, legend and tooltip are keyed by, on every card. */
function SplitPicker({ split, onPick }: { split: Split; onPick: (split: Split) => void }) {
  const entry = (value: Split, label: string): MenuEntry => ({
    value,
    label,
    current: value === split,
    onSelect: () => onPick(value),
  })
  return (
    <Box
      display="flex"
      flexWrap="wrap"
      alignItems="center"
      gap="2"
      mt="4"
      data-mock-part="split-by"
      data-testid="spend-split"
    >
      <Text color="text.dim" fontSize="sm">
        Split by
      </Text>
      <GxMenu
        placement="bottom-start"
        trigger={
          <Button emphasis="secondary">
            {split === "step" ? "Step" : "Agent group"}
            <span aria-hidden> ▾</span>
          </Button>
        }
        items={[entry("group", "Agent group"), entry("step", "Step")]}
      />
    </Box>
  )
}

const DAY_TEXT = /^\d{4}-\d{2}-\d{2}$/

/** A "YYYY-MM-DD" text box: the URL changes only when the typed day is whole (or emptied). */
function DateField({
  label,
  value,
  onChange,
}: {
  label: string
  value: string
  onChange: (value: string) => void
}) {
  const [draft, setDraft] = useState(value)
  useEffect(() => setDraft(value), [value])
  return (
    <TextBox
      kind="line"
      label={label}
      name={label.toLowerCase()}
      placeholder="YYYY-MM-DD"
      verbatim
      value={draft}
      onChange={(e) => {
        const text = e.currentTarget.value.trim()
        setDraft(text)
        if (text === "" || DAY_TEXT.test(text)) onChange(text)
      }}
      w="150px"
    />
  )
}

function RangeInputs({
  range,
  onChange,
  onCurrent,
}: {
  range: Partial<DateRange>
  onChange: (key: "from" | "to", value: string) => void
  onCurrent: () => void
}) {
  const field = (key: "from" | "to", label: string) => (
    <DateField label={label} value={range[key] ?? ""} onChange={(v) => onChange(key, v)} />
  )
  return (
    <Box
      display="flex"
      alignItems="center"
      flexWrap="wrap"
      gap="3"
      mt="3"
      data-testid="spend-range"
    >
      {field("from", "From")}
      {field("to", "To")}
      <Button emphasis="ghost" size="sm" disabled={!range.from && !range.to} onClick={onCurrent}>
        Current
      </Button>
    </Box>
  )
}

/** A custom range card: the whole range, stacked by Agent group, dollars only. */
function RangeCard({
  w,
  days,
  view,
  phone,
  opened,
  onOpen,
}: {
  w: Window
  days: DayCoverage[]
  view: SpendView
  phone: boolean
  opened: boolean
  onOpen: (slot: BarSlot, target: SVGRectElement) => void
}) {
  const now = Date.now()
  const coverage = windowCoverage(w, days, now)
  const filter = describeFilter(view)
  const note = [
    w.at_least && w.gap_line,
    ...filter.notes.map((n) => n.line),
    coverage.partial.length > 0 &&
      `Spend may be incomplete on ${coverage.partial.map((p) => p.label).join(", ")}.`,
  ]
    .filter((line): line is string => typeof line === "string" && line !== "")
    .map((line) => (/[.!?]$/.test(line) ? line : `${line}.`))
    .join(" ")
  return (
    <Card data-mock-part={opened ? "spend-card" : `${w.harness.toLowerCase()}-range-card`}>
      <Box
        display="flex"
        justifyContent="space-between"
        alignItems="baseline"
        flexWrap="wrap"
        columnGap="2"
        mb="1"
      >
        <Text fontFamily="condensed" fontSize="17px" fontWeight="600">
          {w.harness} · custom range
        </Text>
        <Text color="text.dim" fontSize="13px">
          {barSizeName(w.bar_minutes)}
        </Text>
      </Box>
      <Box display="flex" alignItems="baseline" gap="2">
        <Text fontSize="30px" fontWeight="600" lineHeight="1.2" whiteSpace="nowrap">
          {w.at_least && (
            <Text as="span" fontSize="13px" fontWeight="400" color="text.dim">
              at least{" "}
            </Text>
          )}
          {exactMoney(w.total)}
        </Text>
        <Text color="text.dim" fontSize="13px" whiteSpace={phone ? "nowrap" : undefined}>
          estimated {filter.words ? `${filter.words} ` : ""}spend in this range
        </Text>
      </Box>
      {w.empty && (
        <Text color="text.muted" fontSize="13px">
          {w.empty}
        </Text>
      )}
      <SpendChart
        w={w}
        now={now}
        coverage={coverage}
        group={view.group}
        split={view.split}
        labels={view.labels}
        onActivate={onOpen}
        range
      />
      {note && (
        <Text color="text.dim" fontSize="13px" mt="2">
          {note}
        </Text>
      )}
    </Card>
  )
}

function WindowCard({
  w,
  days,
  view,
  onStep,
  onOpen,
  opened,
  range,
}: {
  w: Window
  days: DayCoverage[]
  view: SpendView
  onStep: (limitId: string, start: number | null) => void
  onOpen: (slot: BarSlot, target: SVGRectElement) => void
  /** The dialog is open on a bar of this card. */
  opened: boolean
  range: boolean
}) {
  const phone = useDevice() === "phone"
  if (range)
    return <RangeCard w={w} days={days} view={view} phone={phone} opened={opened} onOpen={onOpen} />
  if (!w.open) {
    return (
      <Card title={titleOf(w)} data-mock-part={cardPart(w)} data-mock-live>
        <Text fontWeight="600">{w.gateway ? "No open period yet" : "No open window yet"}</Text>
        <Text color="text.dim" fontSize="sm">
          {w.gateway
            ? "The next gateway period starts when the gateway limit resets"
            : notOpenLine(w)}
        </Text>
        {(w.previous_start !== 0 || w.next_start !== 0) && <StepButtons w={w} onStep={onStep} />}
      </Card>
    )
  }
  const now = Date.now()
  const coverage = windowCoverage(w, days, now)
  const filter = describeFilter(view)
  const counts = `${w.gateway ? "The head numbers" : "The limit line"} still count${w.gateway ? "" : "s"} every`
  const note = [
    gapLine(coverage),
    ...filter.notes.map((n) => `${n.line} ${counts} ${n.kind}.`),
    filter.words &&
      w.total === 0 &&
      `No ${filter.words} spend in this ${w.gateway ? "period" : "window"}`,
    coverage.none && "No spend data for this window",
    coverage.partial.length > 0 &&
      `Spend may be incomplete on ${coverage.partial.map((p) => p.label).join(", ")}.`,
  ]
    .filter((line): line is string => typeof line === "string" && line !== "")
    .map((line) => (/[.!?]$/.test(line) ? line : `${line}.`))
    .join(" ")
  return (
    <Card data-mock-part={opened ? "spend-card" : cardPart(w)} data-mock-live>
      <Box
        display="flex"
        justifyContent="space-between"
        alignItems="baseline"
        flexWrap="wrap"
        columnGap="2"
        mb="1"
      >
        <Text fontFamily="condensed" fontSize="17px" fontWeight="600">
          {titleOf(w)}
        </Text>
        <Text color="text.dim" fontSize="13px">
          {barSizeName(w.bar_minutes)} · {clockOf(w.start)} to {clockOf(w.end)}
        </Text>
      </Box>
      {w.gateway ? (
        <GatewayHead w={w} />
      ) : (
        <Box display="flex" alignItems="baseline" gap="2">
          <Text fontSize="30px" fontWeight="600" lineHeight="1.2" whiteSpace="nowrap">
            {coverage.atLeast && (
              <Text as="span" fontSize="13px" fontWeight="400" color="text.dim">
                at least{" "}
              </Text>
            )}
            {exactMoney(w.total)}
          </Text>
          <Text color="text.dim" fontSize="13px">
            estimated {filter.words ? `${filter.words} ` : ""}spend in this window
          </Text>
        </Box>
      )}
      <Text color="text.muted" fontSize="13px" whiteSpace={phone ? "nowrap" : undefined}>
        {limitLine(w, now, coverage.atLeast, phone)}
      </Text>
      <SpendChart
        w={w}
        now={now}
        coverage={coverage}
        group={view.group}
        split={view.split}
        labels={view.labels}
        onActivate={onOpen}
      />
      {note && (
        <Text color="text.dim" fontSize="13px" mt="2">
          {note}
        </Text>
      )}
      <StepButtons w={w} onStep={onStep} />
    </Card>
  )
}

/** The Spend URL params: group, custom range and past-window steps, each change replacing history. */
function useSpendParams() {
  const [params, setParams] = useSearchParams()
  const edit = (change: (next: URLSearchParams) => void) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        // A "Cost jump" warning's target lasts until the Person uses a control.
        next.delete("jump")
        change(next)
        return next
      },
      { replace: true },
    )
  const group = params.get("group") ?? ""
  // `step_key`, not `step`: that one is the past-window param.
  const stepKey = params.get("step_key") ?? ""
  const split = params.get("split") ?? "group"
  const from = params.get("from") ?? ""
  const to = params.get("to") ?? ""
  const range: DateRange | undefined = from && to ? { from, to } : undefined
  const setValue = (key: string, value: string) => (next: URLSearchParams) => {
    if (value) next.set(key, value)
    else next.delete(key)
  }
  return {
    // `<harness key>:<group>`, as the server's warning path writes it.
    jumpHarness: params.get("jump")?.split(":")[0],
    group,
    split,
    stepKey,
    setStepKey: (value: string) => edit(setValue("step_key", value)),
    setSplit: (value: Split) => edit(setValue("split", value === "step" ? value : "")),
    from,
    to,
    range,
    // A custom range has no past-window steps.
    steps: range ? [] : params.getAll("step"),
    setGroup: (value: string) => edit(setValue("group", value)),
    setRange: (key: "from" | "to", value: string) => edit(setValue(key, value)),
    clearRange: () =>
      edit((next) => {
        next.delete("from")
        next.delete("to")
      }),
    // `start` null returns that limit to its current window; other limits keep their step.
    step: (limitId: string, start: number | null) =>
      edit((next) => {
        const kept = next.getAll("step").filter((s) => !s.startsWith(`${limitId}@`))
        next.delete("step")
        for (const s of kept) next.append("step", s)
        if (start !== null) next.append("step", stepValue(limitId, start))
      }),
  }
}

const costCardId = (harness: string) => `spend-${harness}-cost`

/**
 * Scrolls to a warned Harness's cost card, once per open: the location object changes on every
 * navigation, also to the same path, and not on a refetch. Its `key` alone stays "default" for
 * every address the browser changes itself, such as a pasted link.
 */
function useScrollToCost(harness: string | undefined, loaded: boolean) {
  const opened = useLocation()
  const handled = useRef<typeof opened>(undefined)
  useEffect(() => {
    if (!loaded || handled.current === opened) return
    handled.current = opened
    if (harness) document.getElementById(costCardId(harness))?.scrollIntoView?.({ block: "start" })
  }, [harness, loaded, opened])
}

export function SpendPage({
  fetchSpend,
  fetchSessions,
}: {
  fetchSpend?: FetchSpend
  fetchSessions?: FetchSessions
}) {
  const { group, from, to, range, setGroup: pick, setRange, clearRange: current } = useSpendParams()
  // Decided here, before any fetch: a range the page rejects never reaches the server.
  const error = range ? rangeError(range, localDay(Date.now())) : ""
  return (
    <>
      <Box data-mock-part="header">
        <PageHeader
          title="Spend"
          wrapSubtitle
          icon={<PageIcon kind="stats" />}
          subtitle="Estimated dollars · all projects · times on your local clock"
        />
      </Box>
      <RangeInputs range={{ from, to }} onChange={setRange} onCurrent={current} />
      {error ? (
        <>
          <GroupPicker groups={[]} group={group} onPick={pick} />
          <Text role="alert" color="text.muted" mt="6" data-testid="spend-range-error">
            {error}
          </Text>
        </>
      ) : (
        <SpendBody fetchSpend={fetchSpend} fetchSessions={fetchSessions} />
      )}
    </>
  )
}

function SpendBody({
  fetchSpend,
  fetchSessions = readSessions,
}: {
  fetchSpend?: FetchSpend
  fetchSessions?: FetchSessions
}) {
  const conn = useConnectionContext()
  // Page state only: no address parameter, so a reload or Back closes it.
  const [open, setOpen] = useState<{ at: number; bar: OpenBar; opener: SVGElement } | null>(null)
  const { jumpHarness, group, split, setSplit, stepKey, setStepKey, range, steps, setGroup, step } =
    useSpendParams()
  const by: Split = split === "step" ? "step" : "group"
  const { spend, failed, source, retry } = useSpend(fetchSpend, conn, {
    group,
    steps,
    range,
    split: by === "step" ? by : "",
    stepKey,
  })
  useFetchedReady({ failed, source })
  // Cached numbers do not count: the read behind them can move the card.
  useScrollToCost(jumpHarness, source === "network" && !spend?.error)
  const labels = Object.fromEntries((spend?.entries ?? []).map((e) => [e.key, e.label]))
  // The read lists every step under both splits.
  const stepEntries = spend?.steps ?? []
  const stepName = stepKey ? (stepEntries.find((e) => e.key === stepKey)?.label ?? stepKey) : ""
  const view: SpendView = { group, stepName, split: by, labels }
  const openBar = (w: Window, slot: BarSlot, opener: SVGElement) =>
    setOpen({
      at: slot.at,
      opener,
      bar: openBarOf(w, slot, { group, stepKey, stepName, by, steps, range }),
    })
  return (
    <>
      {open && (
        <SpendSessionsDialog
          key={open.at}
          bar={open.bar}
          opener={open.opener}
          fetchSessions={fetchSessions}
          onClose={() => setOpen(null)}
        />
      )}
      <Box display="flex" flexWrap="wrap" columnGap="4">
        <GroupPicker groups={spend?.groups ?? []} group={group} onPick={setGroup} />
        <StepPicker entries={stepEntries} stepKey={stepKey} onPick={setStepKey} />
        <SplitPicker split={by} onPick={setSplit} />
      </Box>
      {failed ? (
        <Box mt="6" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load spend</Text>
          <Button emphasis="ghost" onClick={retry}>
            Retry
          </Button>
        </Box>
      ) : !spend ? (
        <FullScreenLoader label="Loading spend" />
      ) : spend.error ? (
        <Text role="alert" color="text.muted" mt="6" data-testid="spend-range-error">
          {spend.error}
        </Text>
      ) : (
        HARNESSES.map(({ name, key }) => (
          <Section
            key={key}
            id={`spend-${key}`}
            mockPart={`heading-${key}`}
            title={name}
            tone={key === "claude" ? "running" : "done"}
            single
          >
            {spend.windows
              .filter((w) => w.harness_key === key)
              .map((w) => (
                <WindowCard
                  key={w.limit_id || w.harness}
                  w={w}
                  days={spend.coverage}
                  view={view}
                  onStep={step}
                  onOpen={(slot, target) => openBar(w, slot, target)}
                  opened={
                    open?.bar.ref.limitId === w.limit_id && open.bar.ref.harness === w.harness
                  }
                  range={range !== undefined}
                />
              ))}
            {spend.cost_per_session
              ?.filter((cost) => cost.harness === name)
              .map((cost) => (
                <Box key={cost.harness} id={costCardId(key)} gridColumn="1 / -1">
                  <CostPerSession cost={cost} />
                </Box>
              ))}
            {spend.lines
              .filter((line) => line.harness === key)
              .map((line) => (
                <Text key={line.text} color="text.dim" gridColumn="1 / -1">
                  {line.text}
                </Text>
              ))}
          </Section>
        ))
      )}
    </>
  )
}
