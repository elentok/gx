import { Box, Flex, Text } from "@chakra-ui/react"
import { ChipDirectionDown, ChipDirectionUp, type SpendLimit } from "../generated/spendlimit"
import { InfoTip } from "../ui/info-tip/InfoTip"
import { ProgressBar } from "../ui/progress-bar/ProgressBar"
import {
  barTone,
  limitTone,
  resetDate,
  spendChipText,
  spendChipTooltip,
  spendForecastLine,
  spendLine,
  wholePercent,
} from "./format"

// Every state comes from the server's fields: no "past reset", "reached" or forecast case is worked out here.
export function SpendLimitRow({ limit }: { limit: SpendLimit }) {
  const whole = wholePercent(limit.percent)
  const tone = limitTone(whole)
  const chip = limit.chip
  const forecast = limit.waiting ? undefined : spendForecastLine(limit.forecast)
  const chipColor =
    chip?.direction === ChipDirectionUp
      ? "tone.waiting.fg"
      : chip?.direction === ChipDirectionDown
        ? "tone.done.fg"
        : "text.muted"
  const showToday = chip !== undefined && !limit.waiting
  return (
    <Box role="group" aria-label="Spend limit" data-mock-part="spend-row" px="3" py="1.5">
      <Flex align="center" gap="2" wrap="wrap">
        <Text color="text.muted">Spend limit</Text>
        {chip && (
          <Box as="span" data-mock-part="chip" display="inline-flex">
            <InfoTip
              variant="chip"
              chipColor={chipColor}
              label="Spend limit burn"
              content={spendChipTooltip(chip, limit.symbol)}
            >
              {spendChipText(chip, limit.symbol)}
            </InfoTip>
          </Box>
        )}
      </Flex>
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
          {(limit.resets_at !== undefined || showToday) && (
            <Flex justify="space-between" gap="2" fontSize="xs" color="text.dim">
              <span>{limit.resets_at !== undefined && resetDate(limit.resets_at)}</span>
              {showToday && (
                <Text as="span" color="text.faint">
                  today so far
                </Text>
              )}
            </Flex>
          )}
        </>
      )}
      {forecast && (
        <Text
          data-mock-part="forecast"
          mt="1"
          fontSize="xs"
          color={forecast.warn ? "tone.waiting.fg" : "text.dim"}
        >
          {forecast.text}
        </Text>
      )}
    </Box>
  )
}
