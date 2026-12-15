import { Box, Flex, Text } from "@chakra-ui/react"
import type { SessionUsage } from "../generated/server"

const number = new Intl.NumberFormat("en-US", { notation: "compact", maximumFractionDigits: 1 })

function Reading({ label, value }: { label: string; value?: number }) {
  return value == null ? null : (
    <Flex justify="space-between" gap="3">
      <Text color="text.dim">{label}</Text>
      <Text fontFamily="mono">{number.format(value)}</Text>
    </Flex>
  )
}

export function ContextDetails({
  usage,
  used,
  ceiling,
}: {
  usage?: SessionUsage
  used: number
  ceiling: number
}) {
  return (
    <Box mt="3">
      <Reading label="First request" value={usage?.first_context} />
      <Reading label="Peak request" value={usage?.peak_context} />
      <Reading label="Remaining to smart zone" value={Math.max(0, ceiling - used)} />
      <Reading label="Reported model capacity" value={usage?.model_context_window} />
      {(usage?.compactions ?? 0) > 0 ? (
        <Text color="text.dim" mt="1">
          {usage!.compactions} {usage!.compactions === 1 ? "compaction" : "compactions"}
        </Text>
      ) : null}
      {usage?.context_stale ? (
        <Text color="tone.waiting.fg" mt="1" role="status">
          Compacted. Waiting for a new request reading.
        </Text>
      ) : null}
      {usage?.first_context ? (
        <Text color="text.dim" mt="2">
          First request includes instructions, tools, the prompt, and any inherited history.
        </Text>
      ) : null}
    </Box>
  )
}
