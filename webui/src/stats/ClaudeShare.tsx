import { Box, chakra, Text } from "@chakra-ui/react"
import { useId, useState } from "react"
import { exactMoney, exactPercent as pct } from "../ui/stat-card/format"
import { GROUP_COLORS, orderedGroups } from "./costCards"
import { Pie } from "./Pie"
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
        <Pie
          slices={share.shares.map((s) => ({
            ...s,
            name: s.group,
            color: GROUP_COLORS[s.group] ?? "gray",
          }))}
          label={label || "No recovered usage"}
        />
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
