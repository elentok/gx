import { Box } from "@chakra-ui/react"
import { useState } from "react"
import { useConnectionContext } from "../connection"
import type { SpendLimit } from "../generated/spendlimit"
import { spendAmount } from "./format"
import { useUsageSummary } from "./useUsageSummary"

const DISMISS_KEY = "gx.spend-warning.dismissed"

const resetDay = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric" })

/** "$34.87 left of the $250.00 Claude spend limit. Ask for a higher limit now. Resets Jan 1." */
export function spendWarningText(l: SpendLimit): string {
  const left = spendAmount(l.symbol, l.limit - l.used)
  const resets =
    l.resets_at === undefined ? "" : ` Resets ${resetDay.format(new Date(l.resets_at * 1000))}.`
  return `${left} left of the ${spendAmount(l.symbol, l.limit)} Claude spend limit. Ask for a higher limit now.${resets}`
}

const stamp = (l: SpendLimit) => JSON.stringify({ limit: l.limit, period_key: l.period_key })

// Storage can throw, and a stored value can be garbage: both read as "not dismissed".
function isDismissed(l: SpendLimit): boolean {
  try {
    return localStorage.getItem(DISMISS_KEY) === stamp(l)
  } catch {
    return false
  }
}

function saveDismissed(l: SpendLimit): void {
  try {
    localStorage.setItem(DISMISS_KEY, stamp(l))
  } catch {
    // The in-memory flag still hides the strip until the page reloads.
  }
}

/** The amber strip itself, with no dismissal logic. */
export function SpendWarningStrip({
  limit,
  onDismiss,
}: {
  limit: SpendLimit
  onDismiss: () => void
}) {
  return (
    <Box bg="surface">
      <Box
        role="status"
        data-tone="waiting"
        data-mock-part="banner"
        px="4"
        py="1"
        textAlign="center"
        fontFamily="condensed"
        fontSize="sm"
        fontWeight="600"
        color="tone.waiting.fg"
        bg="tone.waiting.bg"
        borderBottomWidth="1px"
        borderBottomColor="border"
      >
        {spendWarningText(limit)}
        <Box
          as="button"
          data-mock-part="dismiss"
          ml="3"
          fontFamily="inherit"
          fontWeight="inherit"
          color="text.muted"
          textDecoration="underline"
          cursor="pointer"
          onClick={onDismiss}
        >
          Dismiss
        </Box>
      </Box>
    </Box>
  )
}

/** "Claude spend limit reached. gx holds new Claude starts until a reading shows room. Resets Jan 1." */
export function spendReachedText(l: SpendLimit): string {
  const resets =
    l.resets_at === undefined ? "" : ` Resets ${resetDay.format(new Date(l.resets_at * 1000))}.`
  const what = l.overridden
    ? "The hold is overridden."
    : "gx holds new Claude starts until a reading shows room."
  return `Claude spend limit reached. ${what}${resets}`
}

/** The red strip: no dismissal, and the server's marks alone decide that it shows. */
export function SpendReachedStrip({ limit }: { limit: SpendLimit }) {
  return (
    <Box bg="surface">
      <Box
        role="status"
        data-tone="deadlocked"
        data-mock-part="banner"
        px="4"
        py="1"
        textAlign="center"
        fontFamily="condensed"
        fontSize="sm"
        fontWeight="600"
        color="tone.deadlocked.fg"
        bg="tone.deadlocked.bg"
        borderBottomWidth="1px"
        borderBottomColor="border"
      >
        {spendReachedText(limit)}
      </Box>
    </Box>
  )
}

/** The red strip when the limit is reached, else the amber warning until dismissed in this browser. */
export function SpendStrips() {
  const state = useUsageSummary(useConnectionContext())
  // The stamp of a dismissal made since load, so a throwing storage still hides the strip.
  const [session, setSession] = useState<string | null>(null)
  const limit = state?.summary.spend_limit
  if (limit?.reached) return <SpendReachedStrip limit={limit} />
  if (!limit?.warning) return null
  if (session === stamp(limit) || isDismissed(limit)) return null
  return (
    <SpendWarningStrip
      limit={limit}
      onDismiss={() => {
        saveDismissed(limit)
        setSession(stamp(limit))
      }}
    />
  )
}
