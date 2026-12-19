import { Box, chakra, Flex } from "@chakra-ui/react"
import { useWide } from "../useWide"
import type { SessionInfo } from "../generated/server"
import { modelName } from "../modelName"
import { agentDetails } from "./agentDetails"
import { ContextBadge } from "./ContextBadge"
import { CostPopover, costLevel } from "./CostPopover"
import { switchRunning } from "./modelSwitch"
import { ModelName } from "./ModelName"

/** The line inside a composer's box, with the model and conversation usage. */
export function FooterLine({ session }: { session: SessionInfo }) {
  const wide = useWide()
  const switching = switchRunning(session)
  // While a switch runs, the target stands in for the old model and its effort.
  const { model, effort } = switching
    ? {
        model: modelName(session.switching_model ?? "", session.harness),
        effort: session.switching_effort ?? "",
      }
    : agentDetails(session)
  const text = wide && effort ? `${model} · ${effort}` : model
  // The server sends no context reading for a harness other than Claude or Codex.
  const { context_tokens: tokens, context_level: level, context_ceiling: ceiling } = session
  const cost = session.usage?.estimated_cost
  return (
    <Box
      data-testid="footer-line"
      display="flex"
      alignItems="center"
      justifyContent="space-between"
      gap="2"
      fontSize="xs"
      color="text.dim"
    >
      <chakra.span truncate>
        <ModelName session={session} text={text} switching={switching} />
        {switching && <chakra.span data-testid="switching-hint"> · switching</chakra.span>}
      </chakra.span>
      <Flex align="center" gap="2" flexShrink="0">
        {cost != null && session.usage ? (
          <CostPopover
            usage={session.usage}
            level={costLevel(cost, session.cost_orange_limit, session.cost_red_limit)}
          />
        ) : null}
        {tokens != null && level && ceiling && (
          <ContextBadge tokens={tokens} level={level} ceiling={ceiling} usage={session.usage} />
        )}
      </Flex>
    </Box>
  )
}
