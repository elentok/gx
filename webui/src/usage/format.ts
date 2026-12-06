import { formatAge } from "../epics/cardTime"
import {
  LimitChipDown,
  LimitChipUp,
  LimitForecastNeedsData,
  LimitForecastProjected,
  type LimitBurnChip,
  type LimitForecast,
  type UsageLimits,
} from "../generated/server"
import {
  ChipDirectionDown,
  ChipDirectionUp,
  ForecastStatusNeedsData,
  ForecastStatusProjected,
  type SpendChip,
  type SpendForecast,
  type SpendLimit,
} from "../generated/spendlimit"
import type { Tone } from "../ui/tone"

export { formatCost } from "../epic/rows"

/** The whole number a row shows. Bar tone, text and the server's comparison all use this rule. */
export const wholePercent = (p: number): number => Math.round(p)

/** Takes the whole number the row shows, so 79.5 (shown as 80) is amber. */
export function limitTone(whole: number): Extract<Tone, "running" | "waiting" | "deadlocked"> {
  if (whole >= 95) return "deadlocked"
  if (whole >= 80) return "waiting"
  return "running"
}

/** Bar fill tone: green below 80%, then limitTone's amber and red. Text keeps limitTone. */
export function barTone(whole: number) {
  const tone = limitTone(whole)
  return tone === "running" ? ("done" as const) : tone
}

export const isPastReset = (resetsAtSec: number, nowMs: number): boolean =>
  resetsAtSec * 1000 <= nowMs

export const resetsIn = (resetsAtSec: number, nowMs: number): string =>
  `resets in ${formatAge(resetsAtSec * 1000 - nowMs)}`

/** The text of a provider's title row; undefined when there is neither a read time nor a failure to say. */
export function readTime(
  limits: Pick<UsageLimits, "read_at" | "failed">,
  reading: boolean,
  nowMs: number,
): { text: string; tone?: "done" | "deadlocked" } | undefined {
  if (reading) return { text: "reading…" }
  const age = limits.read_at === undefined ? undefined : nowMs - limits.read_at * 1000
  // formatAge says "<1m" under a minute, so a failure never reads "just now".
  const ago = age === undefined ? undefined : `${formatAge(age)} ago`
  if (limits.failed) return { text: ago ? `failed · ${ago}` : "failed", tone: "deadlocked" }
  if (age === undefined) return undefined
  if (age < 60_000) return { text: "just now", tone: "done" }
  return { text: ago! }
}

const exactTimeFormat = new Intl.DateTimeFormat("en-US", {
  weekday: "short",
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
})

export const exactTime = (resetsAtSec: number): string =>
  exactTimeFormat.format(new Date(resetsAtSec * 1000))

const runsOutFormat = new Intl.DateTimeFormat("en-US", {
  weekday: "short",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
})

/** The two forecast types share a shape but have separate generated status constants, so those come in as arguments. */
function buildForecastLine(
  f: { status: string; at_reset?: number; runs_out_at?: number } | undefined,
  needsData: string,
  projected: string,
  formatRunsOut: (at: Date) => string,
): { text: string; warn: boolean } | undefined {
  if (!f) return undefined
  if (f.status === needsData) return { text: "Forecast needs 3 days of data", warn: false }
  if (f.status !== projected) return undefined
  if (f.runs_out_at)
    return {
      text: `Runs out ~${formatRunsOut(new Date(f.runs_out_at * 1000))}, before the reset`,
      warn: true,
    }
  return { text: `~${f.at_reset}% at reset`, warn: false }
}

/** The forecast line of a weekly row; undefined when the server sends none or the row shows none. Shared with the Stats burn cards. */
export function forecastLine(
  f: LimitForecast | undefined,
): { text: string; warn: boolean } | undefined {
  return buildForecastLine(f, LimitForecastNeedsData, LimitForecastProjected, (at) =>
    runsOutFormat.format(at),
  )
}

export const chipText = (c: LimitBurnChip): string => {
  const mark = c.direction === LimitChipUp ? "▲" : c.direction === LimitChipDown ? "▼" : "="
  return `${mark} ${c.today} vs ${c.yesterday} pts`
}

export const chipTooltip = (c: LimitBurnChip): string =>
  `Burn today ${c.today} pts so far, yesterday ${c.yesterday}`

const moneyFormat = new Intl.NumberFormat("en-US", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

/** "$215.13", or "CHF 215.13" for a 3-letter code. A used amount above the limit is shown as it is. */
export function spendAmount(symbol: string, amount: number): string {
  const s = symbol.trim()
  return `${/[A-Za-z]$/.test(s) ? `${s} ` : s}${moneyFormat.format(amount)}`
}

const monthDayFormat = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric" })

/** "Jan 1", from unix seconds. */
export const monthDay = (sec: number): string => monthDayFormat.format(new Date(sec * 1000))

export const periodWords: Record<string, string> = {
  daily: "today",
  weekly: "this week",
  monthly: "this month",
}

/** "$215.13 of $250.00 spent this month"; no period gives "$215.13 of $250.00 spent". */
export function spendLine(l: Pick<SpendLimit, "used" | "limit" | "symbol" | "period">): string {
  const words = l.period ? periodWords[l.period] : undefined
  return `${spendAmount(l.symbol, l.used)} of ${spendAmount(l.symbol, l.limit)} spent${words ? ` ${words}` : ""}`
}

const resetDateFormat = new Intl.DateTimeFormat("en-US", {
  month: "short",
  day: "numeric",
  year: "numeric",
})

export const resetDate = (resetsAtSec: number): string =>
  `resets ${resetDateFormat.format(new Date(resetsAtSec * 1000))}`

const dayFormat = new Intl.DateTimeFormat("en-US", {
  weekday: "short",
  month: "short",
  day: "numeric",
})

/** "since Fri, Oct 30" from a "2026-10-30" ledger key. Built from parts in local time: Date.parse of the key would be UTC and shift the day west of UTC. */
export function sinceLabel(dayKey: string): string {
  const [y, m, d] = dayKey.split("-").map(Number)
  return `since ${dayFormat.format(new Date(y, m - 1, d))}`
}

/** The forecast line of the spend row, shared with the Stats spend cards; the server decides whether there is one. */
export function spendForecastLine(
  f: SpendForecast | undefined,
): { text: string; warn: boolean } | undefined {
  return buildForecastLine(f, ForecastStatusNeedsData, ForecastStatusProjected, (at) =>
    dayFormat.format(at),
  )
}

const directionMark = (d: SpendChip["direction"]): string =>
  d === ChipDirectionUp ? "▲" : d === ChipDirectionDown ? "▼" : "="

export const spendChipText = (c: SpendChip, symbol: string): string =>
  `${directionMark(c.direction)} ${spendAmount(symbol, c.today)} vs ${spendAmount(symbol, c.yesterday)}`

export const spendChipTooltip = (c: SpendChip, symbol: string): string =>
  `Spent today ${spendAmount(symbol, c.today)} so far, yesterday ${spendAmount(symbol, c.yesterday)}`
