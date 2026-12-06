import { Box, chakra, Flex, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { LuRefreshCw } from "react-icons/lu"
import {
  LimitChipDown,
  LimitChipUp,
  type UsageLimitWindow,
  type UsageLimits,
  type UsageSummary,
} from "../generated/server"
import { InfoTip } from "../ui/info-tip/InfoTip"
import { ProgressBar } from "../ui/progress-bar/ProgressBar"
import {
  barTone,
  chipText,
  chipTooltip,
  exactTime,
  forecastLine,
  isPastReset,
  limitTone,
  readTime,
  resetsIn,
  wholePercent,
} from "./format"
import { SpendBlock } from "./SpendBlock"
import { SpendLimitRow } from "./SpendLimitRow"

function LimitRow({
  name,
  label,
  win,
  now,
}: {
  name: string
  label: string
  win: UsageLimitWindow
  now: number
}) {
  const pastReset = isPastReset(win.resets_at, now)
  const whole = wholePercent(win.used_percentage)
  const tone = limitTone(whole)
  const live = !pastReset && whole < 100
  const chip = win.chip
  const forecast = live ? forecastLine(win.forecast) : undefined
  const todaySoFar = !pastReset && (chip !== undefined || forecast !== undefined)
  const chipColor =
    chip?.direction === LimitChipUp
      ? "tone.waiting.fg"
      : chip?.direction === LimitChipDown
        ? "tone.done.fg"
        : "text.muted"
  return (
    <Box role="group" aria-label={label} px="3" py="1.5">
      <Flex align="center" gap="2" wrap="wrap">
        <Text color="text.muted">{name}</Text>
        {chip && (
          <InfoTip
            variant="chip"
            chipColor={chipColor}
            label={`${label} burn`}
            content={chipTooltip(chip)}
          >
            {chipText(chip)}
          </InfoTip>
        )}
      </Flex>
      {pastReset ? (
        <Text fontSize="22px" lineHeight="1.3" fontStyle="italic" color="text.dim">
          waiting
        </Text>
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
            <ProgressBar thin value={whole} max={100} tone={barTone(whole)} />
          </Box>
        </>
      )}
      <Flex justify="space-between" gap="2" mt="0.5" fontSize="xs" color="text.dim">
        {pastReset ? (
          <span>reset passed · waiting for the next reading</span>
        ) : (
          <Flex align="center" gap="1.5">
            <span>{resetsIn(win.resets_at, now)}</span>
            <InfoTip label={`${label} reset time`} content={exactTime(win.resets_at)} />
          </Flex>
        )}
        {todaySoFar && (
          <Text as="span" color="text.faint">
            today so far
          </Text>
        )}
      </Flex>
      {forecast && (
        <Text mt="1" fontSize="xs" color={forecast.warn ? "tone.waiting.fg" : "text.dim"}>
          {forecast.text}
        </Text>
      )}
    </Box>
  )
}

function TitleRow({
  provider,
  limits,
  now,
  reading,
  onRefresh,
}: {
  provider: "Claude" | "Codex"
  limits: UsageLimits
  now: number
  reading: boolean
  onRefresh: () => void
}) {
  const read = readTime(limits, reading, now)
  const part = provider.toLowerCase()
  const label = `Refresh ${provider} usage`
  return (
    <Flex align="center" gap="2" wrap="nowrap" pr="3">
      <Text
        flex="1"
        // On a narrow panel the read time wraps, not the title.
        whiteSpace="nowrap"
        pl="3"
        pt="1.5"
        pb="0.5"
        fontSize="xs"
        textTransform="uppercase"
        letterSpacing="0.06em"
        color="text.faint"
      >
        {provider} limits
      </Text>
      {read && (
        <Text
          as="span"
          data-mock-part={`${part}-read-time`}
          data-tone={read.tone}
          fontSize="xs"
          color={read.tone ? `tone.${read.tone}.fg` : "text.faint"}
          mr="1"
          mt="0.5"
        >
          {read.text}
        </Text>
      )}
      <chakra.button
        type="button"
        data-mock-part={`${part}-refresh-button`}
        aria-label={label}
        title={label}
        disabled={reading}
        onClick={onRefresh}
        display="inline-flex"
        alignItems="center"
        h="22px"
        px="6px"
        mt="3px"
        fontSize="xs"
        color="text.muted"
        bg="transparent"
        borderWidth="1px"
        borderColor="transparent"
        borderRadius="control"
        cursor="pointer"
        _hover={{ color: "text", bg: "tone.muted.bg" }}
        _disabled={{ opacity: 0.5, pointerEvents: "none" }}
      >
        <Box
          as="span"
          display="inline-flex"
          data-spinning={reading ? "" : undefined}
          animation={reading ? "spin 1s linear infinite" : undefined}
          _motionReduce={{ animation: "none" }}
        >
          <LuRefreshCw size={14} strokeWidth={2} aria-hidden />
        </Box>
      </chakra.button>
    </Flex>
  )
}

function Provider({
  provider,
  prefix,
  limits,
  now,
  reading,
  onRefresh,
  children,
}: {
  provider: "Claude" | "Codex"
  prefix: string
  limits: UsageLimits
  now: number
  reading: boolean
  onRefresh: () => void
  children?: ReactNode
}) {
  const { five_hour, seven_day } = limits
  return (
    <>
      <TitleRow
        provider={provider}
        limits={limits}
        now={now}
        reading={reading}
        onRefresh={onRefresh}
      />
      {five_hour && (
        <LimitRow name="5h limit" label={`${prefix}5h limit`} win={five_hour} now={now} />
      )}
      {seven_day && (
        <LimitRow name="Weekly limit" label={`${prefix}Weekly limit`} win={seven_day} now={now} />
      )}
      {children}
    </>
  )
}

// A provider with no window draws nothing, so callers use this to place separators.
export function hasWindow(limits: UsageLimits | undefined): limits is UsageLimits {
  return !!(limits?.five_hour || limits?.seven_day)
}

export function LimitsBlock({
  summary,
  now,
  onRefresh,
}: {
  summary: UsageSummary
  now: number
  /** Starts one reading of both providers, whichever button is pressed. */
  onRefresh: () => void
}) {
  const spend = summary.spend_limit
  const claude = hasWindow(summary.limits) || spend ? summary.limits : undefined
  const codex = hasWindow(summary.codex) ? summary.codex : undefined
  const shared = { now, reading: !!summary.reading, onRefresh }
  return (
    <>
      {claude && (
        <Provider provider="Claude" prefix="" limits={claude} {...shared}>
          {spend && (
            <>
              <SpendLimitRow limit={spend} />
              <Box role="separator" h="1px" bg="border" my="1" />
              <SpendBlock summary={summary} />
            </>
          )}
        </Provider>
      )}
      {claude && codex && <Box role="separator" h="1px" bg="border" my="1" />}
      {codex && <Provider provider="Codex" prefix="Codex " limits={codex} {...shared} />}
    </>
  )
}
