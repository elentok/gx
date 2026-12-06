import { Box, Text } from "@chakra-ui/react"
import type { SpendLimit } from "../generated/server"
import { ProgressBar } from "../ui/progress-bar/ProgressBar"
import { barTone, limitTone, resetDate, spendLine, wholePercent } from "./format"

// Every state comes from the server's fields: no "past reset" or "reached" is worked out here.
export function SpendLimitRow({ limit }: { limit: SpendLimit }) {
  const whole = wholePercent(limit.percent)
  const tone = limitTone(whole)
  return (
    <Box role="group" aria-label="Spend limit" data-mock-part="spend-row" px="3" py="1.5">
      <Text color="text.muted">Spend limit</Text>
      {limit.waiting ? (
        <>
          <Text fontSize="22px" lineHeight="1.3" fontStyle="italic" color="text.dim">
            waiting
          </Text>
          <Text mt="0.5" fontSize="xs" color="text.dim">
            reset passed · waiting for the next reading
          </Text>
        </>
      ) : (
        <>
          <Text
            data-tone={tone}
            fontSize="22px"
            lineHeight="1.3"
            fontWeight="semibold"
            letterSpacing="0.02em"
            color={tone === "running" ? "text" : `tone.${tone}.fg`}
            style={{ fontVariantNumeric: "tabular-nums" }}
          >
            {whole}%
          </Text>
          <Box mt="1.5">
            <ProgressBar thin value={Math.min(100, whole)} max={100} tone={barTone(whole)} />
          </Box>
          <Text mt="1" fontSize="xs" color="text.muted">
            {spendLine(limit)}
          </Text>
          {limit.resets_at !== undefined && (
            <Text fontSize="xs" color="text.dim">
              {resetDate(limit.resets_at)}
            </Text>
          )}
        </>
      )}
    </Box>
  )
}
