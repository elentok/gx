import { useState } from "react"
import { LuWallet } from "react-icons/lu"
import { useConnectionContext } from "../connection"
import type { SpendLimit } from "../generated/spendlimit"
import { Strip } from "../ui/strip/Strip"
import { monthDay, spendAmount } from "./format"
import { useUsageSummary } from "./useUsageSummary"

const DISMISS_KEY = "gx.spend-warning.dismissed"

const resetsSentence = (l: SpendLimit) =>
  l.resets_at === undefined ? "" : ` Resets ${monthDay(l.resets_at)}.`

/** Title "$34.87 left of the $250.00 Claude spend limit", detail "Ask for a higher limit now. Resets Jan 1." */
export function spendWarningText(l: SpendLimit): { title: string; detail: string } {
  const left = spendAmount(l.symbol, l.limit - l.used)
  return {
    title: `${left} left of the ${spendAmount(l.symbol, l.limit)} Claude spend limit`,
    detail: `Ask for a higher limit now.${resetsSentence(l)}`,
  }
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
  const { title, detail } = spendWarningText(limit)
  return (
    <Strip
      tone="waiting"
      icon={<LuWallet />}
      title={title}
      detail={detail}
      onClose={onDismiss}
      part="spend"
    />
  )
}

/** Title "Claude spend limit reached", detail "gx holds new Claude starts until a reading shows room. Resets Jan 1." */
export function spendReachedText(l: SpendLimit): { title: string; detail: string } {
  const what = l.overridden
    ? "The hold is overridden."
    : "gx holds new Claude starts until a reading shows room."
  return { title: "Claude spend limit reached", detail: `${what}${resetsSentence(l)}` }
}

/** The red strip: no dismissal, and the server's marks alone decide that it shows. */
export function SpendReachedStrip({ limit }: { limit: SpendLimit }) {
  const { title, detail } = spendReachedText(limit)
  return <Strip tone="paused" icon={<LuWallet />} title={title} detail={detail} part="spend" />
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
