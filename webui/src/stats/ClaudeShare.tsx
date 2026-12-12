import { Box, chakra, Text } from "@chakra-ui/react"
import { useId, useState } from "react"
import { chartColorVar } from "../ui/day-chart/colors"
import { exactMoney } from "../ui/stat-card/format"
import { GROUP_COLORS, orderedGroups } from "./costCards"
import type { Day } from "../generated/claudeusage"

export interface Share {
  group: string
  dollars: number
  percent: number
}

export interface ClaudeShare {
  total: number
  shares: Share[]
  reasons: { reason: string; dollars: number }[]
  incomplete: boolean
}

// Same filtered days as the trend; Day/Week grouping never enters the arithmetic.
export function claudeShare(days: Day[]): ClaudeShare {
  const byGroup = new Map<string, number>()
  const byReason = new Map<string, number>()
  for (const d of days) {
    for (const g of d.groups) {
      byGroup.set(g.group, (byGroup.get(g.group) ?? 0) + g.dollars)
      for (const r of g.reasons ?? [])
        byReason.set(r.reason, (byReason.get(r.reason) ?? 0) + r.dollars)
    }
  }
  const positive = orderedGroups([...byGroup.keys()].filter((g) => (byGroup.get(g) ?? 0) > 0))
  const total = positive.reduce((a, g) => a + (byGroup.get(g) ?? 0), 0)
  return {
    total,
    shares: positive.map((group) => {
      const dollars = byGroup.get(group) ?? 0
      return { group, dollars, percent: (dollars / total) * 100 }
    }),
    reasons: [...byReason]
      .map(([reason, dollars]) => ({ reason, dollars }))
      .filter((r) => r.dollars > 0),
    incomplete: days.some((d) => d.coverage !== "observed"),
  }
}

const SIZE = 96
const R = SIZE / 2

function slicePath(from: number, to: number) {
  const point = (f: number) => {
    const a = 2 * Math.PI * f - Math.PI / 2
    return `${R + R * Math.cos(a)} ${R + R * Math.sin(a)}`
  }
  return `M${R} ${R} L${point(from)} A${R} ${R} 0 ${to - from > 0.5 ? 1 : 0} 1 ${point(to)} Z`
}

function Pie({ shares, label }: { shares: Share[]; label: string }) {
  let acc = 0
  return (
    <svg
      role="img"
      aria-label={label}
      width={SIZE}
      height={SIZE}
      viewBox={`0 0 ${SIZE} ${SIZE}`}
      style={{ flexShrink: 0 }}
    >
      {shares.length === 0 ? (
        <circle cx={R} cy={R} r={R - 1} fill="none" stroke="currentColor" strokeOpacity={0.3} />
      ) : shares.length === 1 ? (
        <circle cx={R} cy={R} r={R} fill={chartColorVar(GROUP_COLORS[shares[0].group] ?? "gray")} />
      ) : (
        shares.map((s) => {
          const from = acc
          acc += s.dollars / shares.reduce((a, x) => a + x.dollars, 0)
          return (
            <path
              key={s.group}
              d={slicePath(from, acc)}
              fill={chartColorVar(GROUP_COLORS[s.group] ?? "gray")}
            />
          )
        })
      )}
    </svg>
  )
}

const pct = (p: number) => `${p.toFixed(1)}%`

export function ClaudeShareSection({ days }: { days: Day[] }) {
  const share = claudeShare(days)
  const [open, setOpen] = useState(false)
  const panel = useId()
  const coverage = share.incomplete
    ? "Incomplete coverage: some dates partial or unavailable"
    : "Full coverage of recovered local usage"
  const label = share.shares.map((s) => `${s.group} ${pct(s.percent)}`).join(", ")
  return (
    <Box mt="3" data-testid="claude-share" aria-label="Claude Agent group share" role="group">
      <Text fontSize="xs" color="text.muted" mb="1">
        Share of {exactMoney(share.total)} recovered estimated USD
      </Text>
      <Box display="flex" flexWrap="wrap" gap="3" alignItems="center">
        <Pie shares={share.shares} label={label || "No recovered usage"} />
        {share.shares.length === 0 ? (
          <Text fontSize="sm">No recovered usage in this selection</Text>
        ) : (
          <Box as="ul" listStyleType="none" fontSize="sm" m="0" p="0">
            {share.shares.map((s) => (
              <li key={s.group}>
                {s.group === "Other" ? (
                  <chakra.button
                    type="button"
                    aria-expanded={open}
                    aria-controls={panel}
                    onClick={() => setOpen((o) => !o)}
                    textDecoration="underline"
                  >
                    {`Other ${pct(s.percent)}`}
                  </chakra.button>
                ) : (
                  `${s.group} ${pct(s.percent)}`
                )}
              </li>
            ))}
          </Box>
        )}
      </Box>
      <Text fontSize="xs" color="text.dim" mt="1">
        {coverage}
      </Text>
      {open && (
        <Box id={panel} role="region" aria-label="Other attribution reasons" mt="2" fontSize="sm">
          {share.reasons.map((r) => (
            <Box key={r.reason} display="flex" justifyContent="space-between" gap="3">
              <span>{r.reason}</span>
              <span>{exactMoney(r.dollars)}</span>
            </Box>
          ))}
        </Box>
      )}
    </Box>
  )
}
