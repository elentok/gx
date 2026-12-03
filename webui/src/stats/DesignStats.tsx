import { Box, chakra, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import type {
  StatsDesigns,
  StatsDesignStep,
  StatsDesignValues,
  StatsDesignWriter,
} from "../generated/statsdesigns"
import { Card } from "../ui/card/Card"
import { shortCount, shortMoney } from "../ui/stat-card/format"
import { formatDuration } from "./costCards"
import { Section } from "./Section"

const NOT_AVAILABLE = "not available"
const BEFORE_CHANGE = "before the change"

type Format = (n: number) => string
type Pair = [label: string, value: number | undefined, format: Format]

const time: Format = (secs) => formatDuration(Math.round(secs))
const share: Format = (n) => `${Math.round(n * 100)}%`

// Pairs wrap instead of forming table columns, so a phone never scrolls sideways.
function Line({ label, pairs }: { label?: string; pairs: Pair[] }) {
  return (
    <Box display="flex" flexWrap="wrap" columnGap="3">
      {label && <Text fontWeight="medium">{label}</Text>}
      {pairs.map(([name, value, format]) => (
        <Text key={name}>
          <chakra.span color="text.muted">{name} </chakra.span>
          {value === undefined ? (
            <chakra.span color="text.dim">{NOT_AVAILABLE}</chakra.span>
          ) : (
            format(value)
          )}
        </Text>
      ))}
    </Box>
  )
}

const stepPairs = (s: StatsDesignStep): Pair[] => [
  ["time", s.seconds, time],
  ["cost", s.cost, shortMoney],
  ["tokens", s.tokens, shortCount],
]

const writerPairs = (w: StatsDesignWriter): Pair[] => [
  ["tickets", w.tickets, shortCount],
  ["time", w.seconds, time],
  ["cost", w.cost, shortMoney],
  ["peak context", w.peak_context, shortCount],
  ["tool calls", w.tool_calls, shortCount],
]

interface Entry {
  name: string
  tag?: string
  past: boolean
  values: StatsDesignValues
  // One per writer of a Design, or the one median of them.
  writers: { label: string; writer: StatsDesignWriter }[]
}

// The new Designs and their median come first, then the past ones with their own median.
function entriesOf(d: StatsDesigns): Entry[] {
  const rows = (past: boolean): Entry[] =>
    d.rows
      .filter((r) => !!r.before_change === past)
      .map((r) => ({
        name: `${r.project}:${r.map}`,
        tag: past ? BEFORE_CHANGE : `gx ${r.gx_version}`,
        past,
        values: r.values,
        writers: (r.writers ?? []).map((w) => ({ label: `writer ${w.writer}`, writer: w })),
      }))
  const median = (
    name: string,
    past: boolean,
    values: StatsDesignValues,
    writer: StatsDesignWriter,
    tag?: string,
  ): Entry => ({ name, tag, past, values, writers: [{ label: "writer median", writer }] })

  const current = rows(false)
  const base = d.before_change
  return [
    ...(current.length ? [median("Median", false, d.medians, d.writer_medians), ...current] : []),
    ...(base.designs
      ? [
          median(
            `Median ${BEFORE_CHANGE}`,
            true,
            base.medians,
            base.writer_medians,
            `${base.designs} ${base.designs === 1 ? "Design" : "Designs"} that ran writer subagents, any day`,
          ),
        ]
      : []),
    ...rows(true),
  ]
}

const SUBSECTIONS: { title: string; body: (e: Entry) => ReactNode }[] = [
  {
    title: "Speed and cost per ticket",
    body: ({ values: v }) => (
      <Line
        pairs={[
          ["published tickets", v.published_tickets, shortCount],
          ["time", v.seconds_per_ticket, time],
          ["cost", v.cost_per_ticket, shortMoney],
        ]}
      />
    ),
  },
  {
    title: "Per step",
    body: ({ values: v }) => (
      <>
        <Line label="spec" pairs={stepPairs(v.spec)} />
        <Line label="claim check" pairs={stepPairs(v.claim_check)} />
        <Line label="review" pairs={stepPairs(v.review)} />
        <Line label="ticket writing" pairs={stepPairs(v.ticket_writing)} />
      </>
    ),
  },
  {
    title: "Per writer",
    body: ({ writers }) =>
      writers.length === 0 ? (
        <Line pairs={[["writers", undefined, shortCount]]} />
      ) : (
        writers.map((w) => <Line key={w.label} label={w.label} pairs={writerPairs(w.writer)} />)
      ),
  },
  {
    title: "Process faults",
    body: ({ values: { faults: f } }) => (
      <Line
        pairs={[
          ["failed writers", f.failed_writers, shortCount],
          ["restarted writers", f.restarted_writers, shortCount],
          ["refused hand-ins", f.refused_hand_ins, shortCount],
          ["spec redrafts", f.spec_redrafts, shortCount],
          ["review findings", f.review_findings, shortCount],
          ["scope findings", f.scope_findings, shortCount],
          ["wrong claims", f.wrong_claims, shortCount],
        ]}
      />
    ),
  },
  {
    title: "Build quality",
    body: ({ values: { quality: q } }) => (
      <Line
        pairs={[
          ["paused", q.paused_share, share],
          ["deviations", q.deviation_share, share],
          ["overrun", q.overrun_share, share],
          ["fix tickets per ticket", q.fixes_per_ticket, shortCount],
          ["build cost per ticket", q.build_cost_per_ticket, shortMoney],
        ]}
      />
    ),
  },
]

export function DesignStats({ designs }: { designs: StatsDesigns }) {
  const entries = entriesOf(designs)
  return (
    <Section id="stats-design" title="Design" tone="running">
      {entries.length === 0 ? (
        <Text fontSize="sm" color="text.muted">
          No Design data in this range
        </Text>
      ) : (
        SUBSECTIONS.map(({ title, body }) => (
          <Box key={title} role="group" aria-label={title} minW="0">
            <Card title={title}>
              <Box display="flex" flexDirection="column" gap="3" fontSize="sm">
                {entries.map((e) => (
                  <Box key={e.name} role="group" aria-label={e.name} wordBreak="break-word">
                    <Box display="flex" flexWrap="wrap" alignItems="baseline" columnGap="2">
                      <Text fontWeight="semibold">{e.name}</Text>
                      {e.tag && (
                        <Text fontSize="xs" color={e.past ? "tone.waiting.fg" : "text.muted"}>
                          {e.tag}
                        </Text>
                      )}
                    </Box>
                    {body(e)}
                  </Box>
                ))}
              </Box>
            </Card>
          </Box>
        ))
      )}
    </Section>
  )
}
