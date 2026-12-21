import { Box, chakra, Flex, Popover, Portal, Text } from "@chakra-ui/react"
import { useState } from "react"
import type { Breakdown, Kind, Model, SessionUsage } from "../generated/server"
import { formatCost } from "../epic/rows"
import { modelName } from "../modelName"
import { levelColor } from "./ContextBadge"
import { headerButtonStyle } from "./headerButton"

export type CostLevel = "regular" | "orange" | "red"

// The cost takes the mock's true orange; the context ring keeps its amber.
export const COST_COLOR: Record<CostLevel, string> = {
  regular: "text.dim",
  orange: "chart.orange",
  red: levelColor("red"),
}

/** Above a limit, not at it: a cost exactly on a limit keeps the lower level. */
export function costLevel(cost: number, orange?: number, red?: number): CostLevel {
  if (red != null && cost > red) return "red"
  if (orange != null && cost > orange) return "orange"
  return "regular"
}

const compact = new Intl.NumberFormat("en-US", { notation: "compact", maximumFractionDigits: 1 })

const KINDS: {
  key: "input" | "cache_read" | "cache_write" | "output"
  label: string
  color: string
}[] = [
  { key: "input", label: "Uncached input", color: "chart.blue" },
  { key: "cache_read", label: "Cache reads", color: "chart.cyan" },
  { key: "cache_write", label: "Cache writes", color: "context.newly-cached" },
  { key: "output", label: "Output", color: "chart.purple" },
]

// The server sends the price; the web only prints it.
const price = (p: number) =>
  `$${Number.isInteger(p) ? p : p.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 4 })}/M`

const detail = (kind: Kind) =>
  kind.price_per_million == null
    ? `${compact.format(kind.tokens)} tokens`
    : `${compact.format(kind.tokens)} tokens · ${price(kind.price_per_million)}`

function scopeLine(usage: SessionUsage, cost: Breakdown) {
  const scope = usage.scope === "thread" ? "This thread only" : "Conversation, including subagents"
  return cost.models.length > 1 ? `${scope} · ${cost.models.length} models` : scope
}

// A row without a price mixes prices; the line says why. Counts come from the server.
function subLines(cost: Breakdown, rows: typeof KINDS) {
  const lines: string[] = []
  const write = cost.cache_write
  if (cost.write_1h_tokens && write.price_per_million == null) {
    lines.push(
      `Cache writes include ${compact.format(cost.write_1h_tokens)} one-hour writes at a higher price.`,
    )
  }
  if (cost.long_prompt_replies && rows.some((k) => cost[k.key].price_per_million == null)) {
    const n = cost.long_prompt_replies
    const verb = n === 1 ? "request was" : "requests were"
    lines.push(`${n} ${verb} priced at the higher long-prompt rate.`)
  }
  if (cost.reasoning_tokens) {
    lines.push(`Output includes ${compact.format(cost.reasoning_tokens)} reasoning tokens.`)
  }
  return lines
}

// Codex models carry no role (""), so only an explicit subagent role counts.
const hasSubagents = (cost: Breakdown) =>
  cost.models.some((m) => m.role === "subagent" || m.role === "both")

const roleTags = (role: string) =>
  role === "both"
    ? " · main · subagent"
    : role === "subagent"
      ? " · subagent"
      : role === "main"
        ? " · main"
        : ""

const modelLabel = (m: Model) => (m.name ? modelName(m.name) : "Unknown model")

const heading = {
  color: "text.dim",
  fontWeight: "600",
  textTransform: "uppercase",
  letterSpacing: "0.04em",
  fontSize: "2xs",
  mt: "3",
  mb: "1",
} as const

function ByModel({ breakdown }: { breakdown: Breakdown }) {
  const tags = hasSubagents(breakdown)
  const total = breakdown.models.reduce((sum, m) => sum + m.dollars, 0) || 1
  return (
    <Box>
      <Text {...heading}>By model</Text>
      {breakdown.models.map((m) => (
        <Box key={`${m.name}-${m.role}`} data-testid="model-row" mb="1.5">
          <Flex justify="space-between" align="baseline" gap="2">
            <Text>
              {modelLabel(m)}
              {tags && <chakra.span color="text.dim">{roleTags(m.role)}</chakra.span>}
            </Text>
            <Text fontFamily="mono" fontWeight="600">
              {formatCost(m.dollars)}
            </Text>
          </Flex>
          <Box h="1" mt="1" borderRadius="full" bg="hairline" overflow="hidden">
            <Box h="full" bg="chart.blue" style={{ width: `${(m.dollars / total) * 100}%` }} />
          </Box>
          {m.fallback_row && (
            <Text color="tone.waiting.fg">Priced as {modelName(m.fallback_row)}</Text>
          )}
        </Box>
      ))}
    </Box>
  )
}

/** A bar of coloured segments; `share` is the grow percentage the caller already computed. */
function SegmentBar({ segments }: { segments: { key: string; share: number; color: string }[] }) {
  return (
    <Flex h="2" gap="2px" overflow="hidden" borderRadius="full" bg="hairline">
      {segments.map((s) => (
        <Box key={s.key} bg={s.color} style={{ flex: `${s.share} 0 0` }} />
      ))}
    </Flex>
  )
}

function Dot({ color }: { color: string }) {
  return <Box w="2" h="2" borderRadius="full" bg={color} flexShrink={0} alignSelf="center" />
}

function MainAndSubagents({ breakdown }: { breakdown: Breakdown }) {
  const { main_dollars: main, subagent_dollars: sub } = breakdown
  // Grow factors that sum to 100, so the segments fill the bar whatever the amounts.
  const spent = main + sub || 1
  return (
    <Box>
      <Text {...heading}>Main agent and subagents</Text>
      <SegmentBar
        segments={[
          { key: "main", share: (main / spent) * 100, color: "chart.blue" },
          { key: "sub", share: (sub / spent) * 100, color: "chart.pink" },
        ]}
      />
      <Flex justify="space-between" mt="1">
        <Flex gap="1.5">
          <Dot color="chart.blue" />
          <Text>Main {formatCost(main)}</Text>
        </Flex>
        <Flex gap="1.5">
          <Dot color="chart.pink" />
          <Text>Subagents {formatCost(sub)}</Text>
        </Flex>
      </Flex>
    </Box>
  )
}

// Mounted inside the popover content, which unmounts on close: the notes start closed each open.
function Disclosure({ breakdown, codex }: { breakdown: Breakdown; codex: boolean }) {
  const [open, setOpen] = useState(false)
  const fallbacks = breakdown.models.filter((m) => m.fallback_row)
  return (
    <Box mt="3" pt="2" borderTopWidth="1px" borderColor="hairline">
      <chakra.button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        w="full"
        textAlign="left"
        color="text.dim"
        cursor="pointer"
        borderWidth="0"
        bg="transparent"
        p="0"
        fontSize="inherit"
      >
        {open ? "▾" : "▸"} Estimate at API list prices · prices read {breakdown.prices_read}
        {fallbacks.length > 0 && (
          <chakra.span color="tone.waiting.fg"> · {fallbacks.length} fallback</chakra.span>
        )}
        {codex && " · child threads not counted"}
      </chakra.button>
      {open && (
        <Box mt="2" color="text.dim" data-testid="cost-notes">
          <Text>
            This is an estimate at API list prices. A subscription is not billed this way.
          </Text>
          {fallbacks.map((m) => (
            <Text key={`${m.name}-${m.role}`}>
              {modelLabel(m)} has no price of its own, so the {modelName(m.fallback_row ?? "")} row
              was used.
            </Text>
          ))}
          {codex && <Text>Child threads are not counted.</Text>}
          <Text>Prices read {breakdown.prices_read}.</Text>
        </Box>
      )}
    </Box>
  )
}

/** The "≈$" figure in a composer footer; opens the cost breakdown. */
export function CostPopover({
  usage,
  level = "regular",
}: {
  usage: SessionUsage
  level?: CostLevel
}) {
  const breakdown = usage.cost
  const cost = usage.estimated_cost ?? 0
  const codex = usage.scope === "thread"
  const rows = breakdown ? KINDS.filter((k) => breakdown[k.key].tokens > 0) : []
  // Grow factors that sum to 100, so the segments fill the bar whatever the amounts.
  const spent = breakdown ? rows.reduce((sum, k) => sum + breakdown[k.key].dollars, 0) || 1 : 1
  return (
    <Popover.Root
      positioning={{ placement: "top-end", gutter: 8, fitViewport: true, overflowPadding: 8 }}
      lazyMount
      unmountOnExit
    >
      <Popover.Trigger asChild>
        <chakra.button
          type="button"
          aria-label="Cost details"
          data-mock-part="cost-level"
          data-tone={level}
          borderWidth="0"
          color={COST_COLOR[level]}
          fontSize="xs"
          cursor="pointer"
          _hover={{ color: "text" }}
          style={{ ...headerButtonStyle, fontVariantNumeric: "tabular-nums" }}
        >
          ≈{formatCost(cost)}
        </chakra.button>
      </Popover.Trigger>
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            role="dialog"
            aria-label="Cost details"
            data-mock-part="cost-popover"
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="box"
            boxShadow="lg"
            color="text"
            boxSizing="border-box"
            w="22rem"
            maxW="calc(100vw - 1rem)"
            maxH="min(calc(100dvh - 2rem), var(--available-height))"
            overflowY="auto"
            p="3"
            fontSize="xs"
          >
            <Popover.Arrow>
              <Popover.ArrowTip borderColor="border" />
            </Popover.Arrow>
            {breakdown ? (
              <>
                <Flex justify="space-between" align="baseline">
                  <Text fontWeight="700">Estimated cost</Text>
                  <Text fontFamily="mono" fontWeight="700" fontSize="xl">
                    ≈{formatCost(cost)}
                  </Text>
                </Flex>
                <Text color="text.dim" mb="2">
                  {scopeLine(usage, breakdown)}
                </Text>
                <SegmentBar
                  segments={rows.map((k) => ({
                    key: k.key,
                    share: (breakdown[k.key].dollars / spent) * 100,
                    color: k.color,
                  }))}
                />
                <Box mt="2">
                  {rows.map((k) => (
                    <Flex key={k.key} align="baseline" gap="2" py="2px">
                      <Dot color={k.color} />
                      <Box flex="1" minW="0">
                        <Text>{k.label}</Text>
                        <Text color="text.dim">{detail(breakdown[k.key])}</Text>
                      </Box>
                      <Text fontFamily="mono" fontWeight="600">
                        {formatCost(breakdown[k.key].dollars)}
                      </Text>
                    </Flex>
                  ))}
                </Box>
                {subLines(breakdown, rows).map((line) => (
                  <Text key={line} color="text.dim" mt="1">
                    {line}
                  </Text>
                ))}
                {breakdown.models.length > 1 && <ByModel breakdown={breakdown} />}
                {hasSubagents(breakdown) && <MainAndSubagents breakdown={breakdown} />}
                <Disclosure breakdown={breakdown} codex={codex} />
              </>
            ) : null}
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  )
}
