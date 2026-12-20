import { Box, chakra, Flex } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { useWide } from "../useWide"
import type { SessionInfo } from "../generated/server"
import { modelName } from "../modelName"
import { agentDetails } from "./agentDetails"
import { ContextBadge } from "./ContextBadge"
import { CostPopover, costLevel } from "./CostPopover"
import { switchRunning } from "./modelSwitch"
import { ModelName } from "./ModelName"

/** The line inside a composer's box, with the model and conversation usage. */
export function FooterLine({
  session,
  actions,
}: {
  session: SessionInfo
  /** The band's right end: the expand and menu buttons. */
  actions?: ReactNode
}) {
  const wide = useWide()
  const switching = switchRunning(session)
  // While a switch runs, the target stands in for the old model and its effort.
  const { model, effort } = switching
    ? {
        model: modelName(session.switching_model ?? "", session.harness),
        effort: session.switching_effort ?? "",
      }
    : agentDetails(session)
  // A Claude model shows its family only. Another harness is dimmed apart from the model, which
  // stays regular weight.
  const [, harnessWord = "", rest] = /^(Claude|Codex) (.+)$/.exec(model) ?? [model, "", model]
  // An ID modelName cannot prettify stays raw ("claude-sonnet-5-5-preview"), so read its family too.
  const raw = /^claude-([a-z]+)-/.exec(rest)?.[1]
  const family =
    harnessWord !== "Claude"
      ? undefined
      : (/^[A-Z][a-z]+(?= \d|$)/.exec(rest)?.[0] ??
        (raw && raw.charAt(0).toUpperCase() + raw.slice(1)))
  const harness = harnessWord === "Claude" && family ? "" : harnessWord
  const short = family ?? rest
  const text = wide && effort ? `${short} · ${effort}` : short
  // The server sends no context reading for a harness other than Claude or Codex.
  const { context_tokens: tokens, context_level: level, context_ceiling: ceiling } = session
  const cost = session.usage?.estimated_cost
  const parts: { key: string; node: ReactNode }[] = []
  if (tokens != null && level && ceiling) {
    parts.push({
      key: "context",
      node: <ContextBadge tokens={tokens} level={level} ceiling={ceiling} usage={session.usage} />,
    })
  }
  if (cost != null && session.usage) {
    parts.push({
      key: "cost",
      node: (
        <CostPopover
          usage={session.usage}
          level={costLevel(cost, session.cost_orange_limit, session.cost_red_limit)}
        />
      ),
    })
  }
  return (
    <Box
      data-testid="footer-line"
      display="flex"
      alignItems="center"
      gap="2"
      fontSize="sm"
      color="text.dim"
    >
      <Flex align="center" gap="2" flex="1" minW="0">
        <chakra.span
          data-testid="header-model"
          display="flex"
          alignItems="center"
          truncate
          minW="0"
          flexShrink="1"
          // The mock's model name is dim like the chips, not white.
          color="text.dim"
          fontWeight="normal"
        >
          {harness && (
            <chakra.span data-testid="header-harness" color="text.dim" whiteSpace="pre">
              {harness}{" "}
            </chakra.span>
          )}
          <ModelName session={session} text={text} switching={switching} />
          {switching && <chakra.span data-testid="switching-hint"> · switching</chakra.span>}
        </chakra.span>
        {parts.map(({ key, node }) => (
          <Flex key={key} align="center" gap="2" flexShrink="0">
            <span aria-hidden>·</span>
            {node}
          </Flex>
        ))}
      </Flex>
      <Flex data-testid="header-actions" align="center" gap="1" flexShrink="0">
        {actions}
      </Flex>
    </Box>
  )
}
