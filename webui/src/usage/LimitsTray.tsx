import { footerHover } from "../shell/FooterButton"
import { Box, chakra, Popover, Portal } from "@chakra-ui/react"
import { useState } from "react"
import type { Connection } from "../connection"
import { useCloseSignal, useOnCloseSignal } from "../ui/closeSignal"
import { postJson } from "../design/open"
import {
  UsageModeLimits,
  UsageModeSpending,
  type SpendLimit,
  type UsageLimits,
  type UsageRefreshResult,
} from "../generated/server"
import { useWrite } from "../useWrite"
import { barTone, isPastReset, wholePercent } from "./format"
import { hasWindow, LimitsBlock } from "./LimitsBlock"
import { SpendBlock } from "./SpendBlock"
import { useUsageSummary, type FetchSummary } from "./useUsageSummary"

const MIN_FILL = 8

// The bar shows the tighter of the 5h and weekly windows. A window that is
// missing or already reset counts as empty.
// With neither window, a spend limit the server has not marked waiting fills the bar.
export function barFill(limits: UsageLimits | undefined, now: number, spendLimit?: SpendLimit) {
  if (!hasWindow(limits) && spendLimit && !spendLimit.waiting) {
    const whole = wholePercent(spendLimit.percent)
    return {
      percent: Math.min(100, Math.max(MIN_FILL, whole)),
      tone: barTone(whole),
      whole,
      which: "spend",
    }
  }
  const live = [limits?.five_hour, limits?.seven_day].filter(
    (w): w is NonNullable<typeof w> => !!w && !isPastReset(w.resets_at, now),
  )
  if (live.length === 0) return { percent: MIN_FILL, tone: barTone(0), whole: 0, which: "5h" }
  const five = limits?.five_hour
  let top = live[0]
  for (const w of live)
    if (wholePercent(w.used_percentage) > wholePercent(top.used_percentage)) top = w
  const whole = wholePercent(top.used_percentage)
  return {
    percent: Math.min(100, Math.max(MIN_FILL, whole)),
    tone: barTone(whole),
    whole,
    which: top === five ? "5h" : "weekly",
  }
}

function Bar({
  letter,
  name,
  limits,
  now,
  spendLimit,
}: {
  letter: string
  name: string
  limits: UsageLimits | undefined
  now: number
  spendLimit?: SpendLimit
}) {
  const { percent, tone, whole, which } = barFill(limits, now, spendLimit)
  return (
    <Box
      aria-hidden
      display="flex"
      flexDirection="column"
      alignItems="center"
      gap="1px"
      data-meter={letter}
      data-tone={tone}
      data-percent={whole}
      title={`${name} ${which} limit`}
    >
      <Box w="5px" h="15px" borderRadius="tiny" overflow="hidden" position="relative" bg="hairline">
        <Box
          data-part="fill"
          position="absolute"
          left="0"
          right="0"
          bottom="0"
          h={`${percent}%`}
          bg={`tone.${tone}.fg`}
        />
      </Box>
      <Box
        as="span"
        fontFamily="mono"
        fontWeight="600"
        fontSize="8px"
        lineHeight="1"
        color={`tone.${tone}.fg`}
      >
        {letter}
      </Box>
    </Box>
  )
}

export type RefreshUsage = () => Promise<UsageRefreshResult>

const postUsageRefresh: RefreshUsage = () => postJson<UsageRefreshResult>("/v1/usage/refresh")({})

// Renders nothing until a fetch succeeds, as the gear menu's block did: no spinner.
export function LimitsTray({
  conn,
  fetcher,
  refresh = postUsageRefresh,
}: {
  conn: Connection
  fetcher?: FetchSummary
  refresh?: RefreshUsage
}) {
  const state = useUsageSummary(conn, fetcher)
  const [open, setOpen] = useState(false)
  // The reading state on screen comes from the summary; this only reports a failed post.
  const { run } = useWrite()
  const onRefresh = () => void run(refresh)
  useOnCloseSignal(useCloseSignal(), () => setOpen(false))
  const summary = state?.summary
  if (!state || !summary) return null
  const limitsBlock = <LimitsBlock summary={summary} now={state.now} onRefresh={onRefresh} />
  const body =
    summary.mode === UsageModeLimits ? (
      limitsBlock
    ) : summary.mode === UsageModeSpending ? (
      <>
        <SpendBlock summary={summary} />
        {(hasWindow(summary.limits) || hasWindow(summary.codex)) && (
          <Box role="separator" h="1px" bg="border" my="1" />
        )}
        {limitsBlock}
      </>
    ) : null
  if (!body) return null
  const label = "Usage limits"
  return (
    <Popover.Root
      open={open}
      onOpenChange={(e) => setOpen(e.open)}
      positioning={{ placement: "top-end" }}
      lazyMount
      unmountOnExit
    >
      <Popover.Trigger asChild>
        <chakra.button
          type="button"
          aria-label={label}
          title={label}
          data-mock-part="tray"
          h="30px"
          display="flex"
          alignItems="flex-start"
          gap="3px"
          pt="2px"
          px="6px"
          borderWidth="1px"
          borderColor="transparent"
          borderRadius="control"
          cursor="pointer"
          {...footerHover}
        >
          <Bar
            letter="C"
            name="Claude"
            limits={summary.limits}
            now={state.now}
            spendLimit={summary.spend_limit}
          />
          <Bar letter="X" name="Codex" limits={summary.codex} now={state.now} />
        </chakra.button>
      </Popover.Trigger>
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            role="dialog"
            aria-label={label}
            data-mock-part="panel"
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="box"
            boxShadow="lg"
            color="text"
            w="280px"
            maxW="calc(100vw - 2rem)"
            py="1"
          >
            {body}
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  )
}
