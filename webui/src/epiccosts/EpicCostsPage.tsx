import { Box, Heading, Text } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import { formatCost, formatDuration } from "../epic/rows"
import type { CostStep, DesignCosts, SliceCosts } from "../generated/server"
import { epicHref } from "../hrefs"
import { PageHeader } from "../page/PageHeader"
import { StateHeader } from "../page/StateHeader"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { useReadyWhen } from "../useReady"
import { fetchEpicCosts, type EpicCosts, type FetchEpicCosts } from "./fetch"
import { modelShares } from "./modelSplit"

const formatTokens = (n: number) =>
  n >= 1e6 ? `${(n / 1e6).toFixed(1)}M` : n >= 1e3 ? `${(n / 1e3).toFixed(1)}k` : String(n)

const DASH = "–"

/** Models is the step's cost split, e.g. "opus-4-8 80% · haiku-4-5 20%"; hover shows each cost. */
function Models({ step }: { step: CostStep }) {
  const shares = modelShares(step.models, step.cost)
  if (shares.length === 0) return <>{DASH}</>
  return (
    <Text as="span" title={shares.map((m) => `${m.label} ${formatCost(m.cost)}`).join("\n")}>
      {shares.map((m) => `${m.label} ${m.percent}%`).join(" · ")}
    </Text>
  )
}

function StepTable({ steps }: { steps: CostStep[] }) {
  return (
    <Box as="table" w="full" fontSize="14px" css={{ borderCollapse: "collapse" }}>
      <thead>
        <tr>
          {["Part", "Agent time", "Cost", "Tokens"].map((h, i) => (
            <Box as="th" key={h} textAlign={i === 0 ? "left" : "right"} py="4px" color="text.dim">
              {h}
            </Box>
          ))}
          <Box as="th" textAlign="left" py="4px" pl="16px" color="text.dim">
            Models
          </Box>
        </tr>
      </thead>
      <tbody>
        {steps.map((s) => (
          <tr key={s.key}>
            <Box as="td" py="4px" pl={s.key.startsWith("tickets:") ? "16px" : "0"}>
              {s.label}
              {s.tickets != null && (
                <Text as="span" color="text.dim">
                  {" "}
                  ({s.tickets})
                </Text>
              )}
              {s.estimate && (
                <Text as="span" color="text.dim">
                  {" "}
                  estimate
                </Text>
              )}
            </Box>
            <Box as="td" textAlign="right">
              {s.seconds != null ? formatDuration(s.seconds) : DASH}
            </Box>
            <Box as="td" textAlign="right">
              {s.cost != null ? formatCost(s.cost) : DASH}
            </Box>
            <Box as="td" textAlign="right">
              {s.tokens != null ? formatTokens(s.tokens) : DASH}
            </Box>
            <Box as="td" pl="16px">
              <Models step={s} />
            </Box>
          </tr>
        ))}
      </tbody>
    </Box>
  )
}

function Totals({ cost, agent, wall }: { cost: number; agent: number; wall?: number }) {
  return (
    <Text color="text.dim" fontSize="14px" mb="8px">
      {formatCost(cost)} · agent time {formatDuration(agent)}
      {wall ? ` · wall-clock ${formatDuration(wall)}` : ""}
    </Text>
  )
}

function Card({ title, children }: { title: React.ReactNode; children: React.ReactNode }) {
  return (
    <Box
      mt="20px"
      p="16px"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="hairline"
      borderRadius="box"
    >
      <Heading as="h2" fontSize="16px" mb="4px">
        {title}
      </Heading>
      {children}
    </Box>
  )
}

function DesignCard({ d }: { d: DesignCosts }) {
  const faults = Object.entries(d.faults ?? {})
  return (
    <Card title="Design">
      <Totals cost={d.cost} agent={d.agent_time} wall={d.wall_clock} />
      {d.partial && (
        <Text color="text.dim" fontSize="13px" mb="8px">
          Parts with a dash are not measured yet, so the totals undercount.
        </Text>
      )}
      <StepTable steps={d.steps} />
      {faults.length > 0 && (
        <Text color="text.dim" fontSize="13px" mt="8px">
          Faults: {faults.map(([k, v]) => `${k.replaceAll("_", " ")} ${v}`).join(", ")}
        </Text>
      )}
    </Card>
  )
}

function SliceCard({ s }: { s: SliceCosts }) {
  const extras = [
    s.lines_changed != null && `${s.lines_changed} lines changed`,
    s.cost_per_1k_lines != null && `${formatCost(s.cost_per_1k_lines)} per 1,000 lines`,
    s.rework_ratio != null && `rework ratio ${s.rework_ratio.toFixed(2)}`,
    s.tokens != null && `${formatTokens(s.tokens)} tokens`,
    !s.merged && "not merged yet",
  ].filter(Boolean)
  return (
    <Card
      title={<a href={epicHref(s.address)}>{s.title ? `${s.title} (${s.address})` : s.address}</a>}
    >
      <Totals cost={s.cost} agent={s.agent_time} wall={s.wall_clock} />
      {s.had_codex && (
        <Text color="text.dim" fontSize="13px" mb="8px">
          Codex subagents not counted.
        </Text>
      )}
      <StepTable steps={s.steps} />
      {extras.length > 0 && (
        <Text color="text.dim" fontSize="13px" mt="8px">
          {extras.join(" · ")}
        </Text>
      )}
    </Card>
  )
}

export function EpicCostsPage({
  address,
  fetchCosts = fetchEpicCosts,
}: {
  address: string
  fetchCosts?: FetchEpicCosts
}) {
  const [costs, setCosts] = useState<EpicCosts | null>(null)
  const [error, setError] = useState("")
  useEffect(() => {
    let live = true
    fetchCosts(address)
      .then((r) => {
        if (!live) return
        if (r.kind === "ok") setCosts(r.detail)
        else setError("Epic not found")
      })
      .catch((e: Error) => live && setError(e.message))
    return () => {
      live = false
    }
  }, [address, fetchCosts])
  useReadyWhen(costs !== null || error !== "", error ? "error" : "ready", "network")
  const title = address.split(":")[1] ?? address
  if (error) {
    return (
      <>
        <StateHeader title={title} />
        <EmptyState title={error}>{address}</EmptyState>
      </>
    )
  }
  if (!costs) {
    return (
      <>
        <StateHeader title={title} />
        <FullScreenLoader label="Loading costs" />
      </>
    )
  }
  return (
    <Box p="16px" maxW="820px" mx="auto">
      <PageHeader title={`Costs of ${title}`} />
      <Totals
        cost={costs.total_cost}
        agent={costs.total_agent_time}
        wall={costs.total_wall_clock}
      />
      {costs.partial && (
        <Text color="text.dim" fontSize="13px">
          Some numbers are missing, so the totals undercount.
        </Text>
      )}
      {costs.design && <DesignCard d={costs.design} />}
      {costs.slices.map((s) => (
        <SliceCard key={s.address} s={s} />
      ))}
    </Box>
  )
}
