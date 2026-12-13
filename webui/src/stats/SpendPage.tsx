import { Box, Link, Text } from "@chakra-ui/react"
import { useSearchParams } from "react-router"
import { useConnectionContext } from "../connection"
import type { DayCoverage, Window } from "../generated/server"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { PageIcon } from "../page/PageIcon"
import { Button } from "../ui/button/Button"
import { Card } from "../ui/card/Card"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { GxMenu, type MenuEntry } from "../ui/menu/Menu"
import { exactMoney } from "../ui/stat-card/format"
import { useFetchedReady } from "../useReady"
import { useDevice } from "../useWide"
import { formatDuration } from "./costCards"
import { Section } from "./Section"
import { gapLine, notOpenLine, windowCoverage } from "./spendCoverage"
import { SpendChart } from "./SpendChart"
import { useSpend, type FetchSpend } from "./spend"
import { clockOf, isFiveHour, windowLength } from "./spendWindow"

const HARNESSES = ["Claude", "Codex"]

const titleOf = (w: Window) => `${w.harness} · ${windowLength(w)} window`

const cardPart = (w: Window) => `${w.harness.toLowerCase()}-${isFiveHour(w) ? "5h" : "weekly"}-card`

/** `short` is the phone line: the big amount above it already says "at least", and it must fit one row. */
export function limitLine(w: Window, now: number, atLeast = false, short = false): string {
  const head = `Limit at ${Math.round(w.percent)}%`
  if (w.percent <= 0) return head
  const secs = Math.max(0, Math.round((new Date(w.end as string).getTime() - now) / 1000))
  const perPoint = w.show_dollars
    ? short
      ? ` · ${exactMoney(w.dollars)} per point`
      : ` · ${atLeast ? "at least " : ""}${exactMoney(w.dollars)} per limit point`
    : ""
  return `${head} · resets in ${formatDuration(secs)}${perPoint}`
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

function WindowCard({ w, days, group }: { w: Window; days: DayCoverage[]; group: string }) {
  const phone = useDevice() === "phone"
  if (!w.open) {
    return (
      <Card title={titleOf(w)} data-mock-part={cardPart(w)}>
        <Text fontWeight="600">No open window yet</Text>
        <Text color="text.dim" fontSize="sm">
          {notOpenLine(w)}
        </Text>
      </Card>
    )
  }
  const now = Date.now()
  const coverage = windowCoverage(w, days, now)
  const note = [
    gapLine(coverage),
    group && `Showing ${group} only. The limit line still counts every group.`,
    group && w.total === 0 && `No ${group} spend in this window`,
    coverage.none && "No spend data for this window",
    coverage.partial.length > 0 &&
      `Spend may be incomplete on ${coverage.partial.map((p) => p.label).join(", ")}.`,
  ]
    .filter((line): line is string => typeof line === "string" && line !== "")
    .map((line) => (/[.!?]$/.test(line) ? line : `${line}.`))
    .join(" ")
  return (
    <Card data-mock-part={cardPart(w)}>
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
          {isFiveHour(w) ? "15-minute bars" : "Hourly bars"} · {clockOf(w.start)} to{" "}
          {clockOf(w.end)}
        </Text>
      </Box>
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
          estimated {group ? `${group} ` : ""}spend in this window
        </Text>
      </Box>
      <Text color="text.muted" fontSize="13px" whiteSpace={phone ? "nowrap" : undefined}>
        {limitLine(w, now, coverage.atLeast, phone)}
      </Text>
      <SpendChart w={w} now={now} coverage={coverage} group={group} />
      {note && (
        <Text color="text.dim" fontSize="13px" mt="2">
          {note}
        </Text>
      )}
    </Card>
  )
}

export function SpendPage({ fetchSpend }: { fetchSpend?: FetchSpend }) {
  const conn = useConnectionContext()
  const [params, setParams] = useSearchParams()
  const group = params.get("group") ?? ""
  const { spend, failed, source, retry } = useSpend(fetchSpend, conn, group)
  useFetchedReady({ failed, source })
  const pick = (value: string) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (value) next.set("group", value)
        else next.delete("group")
        return next
      },
      { replace: true },
    )
  return (
    <DetailPage title={{ kind: "Stats" }}>
      <Box data-mock-part="header">
        <Link href="#/stats" display="inline-block" mb="2" color="text.dim" opacity="1">
          ← Stats
        </Link>
        <PageHeader
          title="Spend"
          wrapSubtitle
          icon={<PageIcon kind="stats" />}
          subtitle="Estimated dollars · all projects · times on your local clock"
        />
      </Box>
      <GroupPicker groups={spend?.groups ?? []} group={group} onPick={pick} />
      {failed ? (
        <Box mt="6" display="flex" alignItems="center" gap="3">
          <Text color="text.muted">Could not load spend</Text>
          <Button emphasis="ghost" onClick={retry}>
            Retry
          </Button>
        </Box>
      ) : !spend ? (
        <FullScreenLoader label="Loading spend" />
      ) : (
        HARNESSES.map((name) => (
          <Section
            key={name}
            id={`spend-${name.toLowerCase()}`}
            mockPart={`heading-${name.toLowerCase()}`}
            title={name}
            tone={name === "Claude" ? "running" : "done"}
            single
          >
            {spend.windows
              .filter((w) => w.harness === name)
              .map((w) => (
                <WindowCard key={w.limit_id} w={w} days={spend.coverage} group={group} />
              ))}
            {spend.lines
              .filter((line) => line.includes(name))
              .map((line) => (
                <Text key={line} color="text.dim" gridColumn="1 / -1">
                  {line}
                </Text>
              ))}
          </Section>
        ))
      )}
    </DetailPage>
  )
}
