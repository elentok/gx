import { Box, Text } from "@chakra-ui/react"
import { postJson } from "../../design/open"
import type {
  LaunchStep,
  PendingRow,
  UsageOverrideRequest,
  UsageOverrideResult,
} from "../../generated/server"
import {
  VerdictConcurrencyCap,
  VerdictUsagePrefixClaude,
  VerdictUsagePrefixCodex,
} from "../../generated/server"
import { Button } from "../../ui/button/Button"
import { refusalText, useWrite } from "../../useWrite"

// The one verdict that means the ticket is starting or running, so it shows nothing.
const CLAIMED = "claimed"

// The one line slot a ticket's launch step or cap wait shares: a launching ticket shows its step and never the
// cap wait. Else "<verdict>: <reason>" for a queued, unclaimed ticket, else undefined. The words come from the
// server as given, except the cap verdict, which reads as a wait for a slot.
export function verdictText(
  pending: PendingRow[] | undefined,
  address: string,
  launchStep?: LaunchStep,
): string | undefined {
  const row = pending?.find((p) => p.address === address)
  return launchOrVerdictText(launchStep, row?.verdict, row?.reason)
}

// verdictText for a caller that holds the step and the verdict directly, like the epic card.
export function launchOrVerdictText(
  launchStep: LaunchStep | undefined,
  verdictWord: string | undefined,
  reason: string | undefined,
): string | undefined {
  if (launchStep?.label) {
    const { label, position, total } = launchStep
    return total ? `Launching: ${label} (${position}/${total})` : `Launching: ${label}`
  }
  if (!verdictWord || verdictWord === CLAIMED) return undefined
  const verdict = verdictWord === VerdictConcurrencyCap ? "Waiting for a slot" : verdictWord
  return reason ? `${verdict}: ${reason}` : verdict
}

export type UsageHarness = "claude" | "codex"

export type OverrideUsage = (harness: UsageHarness) => Promise<UsageOverrideResult>

const postUsageOverride: OverrideUsage = (harness) =>
  postJson<UsageOverrideResult>("/v1/usage/override")({ harness } satisfies UsageOverrideRequest)

// The harness whose usage gate holds the ticket, from the verdict's prefix; undefined for any other verdict.
function usageHarness(text: string): UsageHarness | undefined {
  if (text.startsWith(VerdictUsagePrefixClaude)) return "claude"
  if (text.startsWith(VerdictUsagePrefixCodex)) return "codex"
  return undefined
}

// The queue-changed event the server publishes drops the verdict, so an accepted click needs no state here.
function UsageOverrideButton({
  harness,
  override,
}: {
  harness: UsageHarness
  override: OverrideUsage
}) {
  const { run, pending, refusal } = useWrite({ toastRefusal: false })
  return (
    <>
      <Button
        emphasis="secondary"
        size="sm"
        disabled={pending}
        onClick={() => run(() => override(harness))}
      >
        Override
      </Button>
      {refusal && (
        <Text as="span" data-usage-refusal fontSize="13px" color="text.dim">
          {refusalText(refusal)}
        </Text>
      )}
    </>
  )
}

export function VerdictLine({
  text,
  pl,
  overrideUsage = postUsageOverride,
}: {
  text: string
  pl?: string
  overrideUsage?: OverrideUsage
}) {
  const harness = usageHarness(text)
  return (
    <Box display="flex" flexWrap="wrap" alignItems="center" gap="2" pl={pl}>
      <Text data-verdict fontSize="13px" color="text.dim" overflowWrap="anywhere">
        {text}
      </Text>
      {harness && <UsageOverrideButton harness={harness} override={overrideUsage} />}
    </Box>
  )
}
