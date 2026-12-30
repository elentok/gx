import { Box, Text } from "@chakra-ui/react"
import { type KeyboardEvent, useEffect, useLayoutEffect, useRef, useState } from "react"
import type { SessionCostCoverage, SessionCostGroup } from "../generated/server"
import { weekdayLabel } from "../ui/day-chart/dayLabel"
import { exactMoney } from "../ui/stat-card/format"

export const JUMP_COLOR = "var(--chakra-colors-tone-deadlocked-fg)"
/** The room left of a plot for its axis label. */
export const AXIS_GUTTER = 34
const WIDTH = 220

type TipLine = { text: string; tone?: "muted" | "jump" | "day" }

/** One day of a group in words: the tooltip shows these lines and the slider reads them out. */
export function tipLines(group: SessionCostGroup, { day, coverage }: SessionCostCoverage) {
  const cost = group.days.find((d) => d.day === day)
  const jump = group.warnings?.find((w) => w.day === day)
  const lines: TipLine[] = [{ text: weekdayLabel(day), tone: "day" }]
  if (cost) {
    const unit = cost.sessions === 1 ? "session" : "sessions"
    lines.push({ text: `${exactMoney(cost.average)} a session · ${cost.sessions} ${unit}` })
  } else {
    lines.push({ text: "No sessions this day", tone: "muted" })
  }
  if (coverage === "partial") lines.push({ text: "Spend may be incomplete", tone: "muted" })
  if (coverage === "unavailable") lines.push({ text: "No spend data", tone: "muted" })
  if (jump) {
    // The same words as the Cost jump notification.
    const since =
      jump.base_mean > 0
        ? `${(jump.recent_mean / jump.base_mean).toFixed(1)}x the ${exactMoney(jump.base_mean)} of the 7 days before`
        : "after 7 days of free sessions"
    lines.push({
      text: `Jumped: ${exactMoney(jump.recent_mean)} over 2 days, ${since}`,
      tone: "jump",
    })
  }
  return lines
}

/**
 * Which day of a chart is chosen and which one shows its tooltip. A hover shows
 * over the chosen day and never changes it.
 */
export function useDayTip(count: number) {
  const ref = useRef<HTMLDivElement>(null)
  const [picked, setPicked] = useState(count - 1)
  const [open, setOpen] = useState(false)
  const [hover, setHover] = useState<number | null>(null)
  // A new range can be shorter than the one the day was picked in.
  const chosen = Math.min(picked, count - 1)
  const shown = hover ?? (open ? chosen : null)

  useEffect(() => {
    if (!open) return
    // Blur is not enough: on iOS a tap on plain content moves no focus.
    const close = (e: PointerEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener("pointerdown", close)
    return () => document.removeEventListener("pointerdown", close)
  }, [open])

  const show = (day: number) => {
    setPicked(day)
    setOpen(true)
  }

  return {
    chosen,
    shown,
    slider: {
      ref,
      onFocus: () => show(count - 1),
      onBlur: () => setOpen(false),
      onKeyDown: (e: KeyboardEvent) => {
        const step = e.key === "ArrowLeft" ? -1 : e.key === "ArrowRight" ? 1 : 0
        if (e.key !== "Escape" && step === 0) return
        e.preventDefault()
        setHover(null)
        if (step === 0) setOpen(false)
        else show(open ? Math.max(0, Math.min(count - 1, chosen + step)) : chosen)
      },
    },
    day: (i: number) => ({
      onPointerEnter: () => setHover(i),
      onPointerLeave: () => setHover(null),
      // Focus first: its handler picks the last day, and the tapped one must win.
      onClick: () => {
        ref.current?.focus({ preventScroll: true })
        show(i)
      },
    }),
  }
}

export function DayTip({
  lines,
  index,
  count,
  part,
}: {
  lines: TipLine[]
  index: number
  count: number
  part: string
}) {
  const late = index > (count - 1) / 2
  const at = `${((index + 0.5) / count) * 100}%`
  // A late day's box ends at the day, an early one starts there.
  const start = late ? `calc(${at} - ${WIDTH}px)` : at
  const ref = useRef<HTMLDivElement>(null)
  // Measured, as the room below a plot depends on its row and on how the footnote wraps.
  useLayoutEffect(() => {
    const tip = ref.current!
    const card = tip.closest('[data-mock-part$="-cost-per-session"]')
    if (!card) return
    tip.style.marginTop = "0px"
    const over = tip.getBoundingClientRect().bottom - card.getBoundingClientRect().bottom
    tip.style.marginTop = `${-Math.max(0, over)}px`
  })
  return (
    <Box
      ref={ref}
      role="tooltip"
      data-mock-part={`${part}-tooltip`}
      position="absolute"
      top="100%"
      // Clamped to the panel, axis gutter included: a narrow plot has no room on either side of a middle day.
      left={`max(-${AXIS_GUTTER}px, min(${start}, calc(100% - ${WIDTH}px)))`}
      zIndex="2"
      w={`${WIDTH}px`}
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
      p="2"
      fontSize="sm"
      pointerEvents="none"
    >
      {lines.map(({ text, tone }) => (
        <Text
          key={text}
          fontWeight={tone === "day" ? "600" : undefined}
          color={tone === "muted" ? "text.muted" : undefined}
          style={tone === "jump" ? { color: JUMP_COLOR } : undefined}
        >
          {text}
        </Text>
      ))}
    </Box>
  )
}
