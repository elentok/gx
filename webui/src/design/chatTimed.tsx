import { Box, chakra, Text } from "@chakra-ui/react"
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type FocusEvent,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
} from "react"
import type { ChatTime } from "./chatTime"

export type TimedKey = string | number

// A day divider: a centred label between two lines. A group, not a separator, so a screen reader does not
// count it as one of the Turn interrupted / Context compacted rows.
export function DayDivider({ children }: { children: string }) {
  const line = <Box flex="1" borderBlockStart="1px solid" borderColor="border" aria-hidden />
  return (
    <Box
      role="group"
      aria-label={children}
      display="flex"
      alignItems="center"
      gap="3"
      fontSize="xs"
      color="text.dim"
      data-testid="day-divider"
    >
      {line}
      <Text as="span">{children}</Text>
      {line}
    </Box>
  )
}

// The pill is always mounted and hidden by style; it sits on the message's top edge, inside the log gap.
export const timedCss = {
  "& > time": { opacity: 0 },
  "&:focus-visible > time, &[data-tapped] > time": { opacity: 1 },
  "@media (hover: hover)": { "&:hover > time": { opacity: 1 } },
}

export type TimedHandlers = {
  /** The roving Tab stop: the one timed message with tabIndex 0. */
  stop: boolean
  /** Pill shown by a tap. */
  tapped: boolean
  register: (el: HTMLElement | null) => void
  onFocused: () => void
  onKey: (e: KeyboardEvent<HTMLElement>) => void
  onTap: () => void
  /** Called when the message unmounts while it holds focus. */
  onGone: () => void
}

const TAP_IGNORED = "a, button, summary, input, textarea, select"

export function TimedEntry({
  time,
  iso,
  children,
  h,
}: {
  time: ChatTime
  iso: string
  children: ReactNode
  h: TimedHandlers
}) {
  const ref = useRef<HTMLDivElement>(null)
  const gone = useRef(h.onGone)
  gone.current = h.onGone
  useLayoutEffect(() => {
    const el = ref.current
    return () => {
      if (el?.contains(document.activeElement)) gone.current()
    }
  }, [])
  return (
    <Box
      ref={(el: HTMLDivElement | null) => {
        ref.current = el
        h.register(el)
      }}
      role="group"
      aria-label={`Sent ${time.full}`}
      title={time.full}
      position="relative"
      display="flex"
      flexDirection="column"
      css={timedCss}
      data-timed
      data-tapped={h.tapped ? "" : undefined}
      tabIndex={h.stop ? 0 : -1}
      onFocus={(e: FocusEvent<HTMLElement>) => {
        if (e.target === e.currentTarget) h.onFocused()
      }}
      onKeyDown={h.onKey}
      onClick={(e: MouseEvent<HTMLElement>) => {
        // A portal, such as the picture viewer, bubbles here through React but is not in this message.
        if (!e.currentTarget.contains(e.target as Node)) return
        if ((e.target as Element).closest(TAP_IGNORED)) return
        if (window.getSelection()?.toString()) return
        h.onTap()
      }}
    >
      <chakra.time
        dateTime={iso}
        aria-hidden
        position="absolute"
        insetInlineEnd="0"
        bottom="100%"
        fontSize="xs"
        fontVariantNumeric="tabular-nums"
        transition="opacity 0.12s"
        lineHeight="18px"
        px="2"
        color="text.muted"
        bg="surface"
        border="1px solid"
        borderColor="border"
        borderRadius="full"
        zIndex="2"
        pointerEvents="none"
      >
        {time.clock}
      </chakra.time>
      {children}
    </Box>
  )
}

// The index an arrow or Home/End key moves to, or -1 for a key that does not move.
function target(key: string, at: number, last: number): number {
  switch (key) {
    case "ArrowUp":
      return at - 1
    case "ArrowDown":
      return at + 1
    case "Home":
      return 0
    case "End":
      return last
    default:
      return -1
  }
}

/**
 * The roving Tab stop, tap-to-show and focus handoff of the timed messages. The Tab stop is the last-focused
 * timed message while it is shown, else the newest. Both states are tied to `windowKey`, so a new conversation
 * starts from the newest again.
 */
export function useTimedNavigation(timedKeys: TimedKey[], windowKey: string) {
  const [rove, setRove] = useState<{ key: string; id: TimedKey }>()
  const [tap, setTap] = useState<{ key: string; id: TimedKey }>()
  const roving =
    rove?.key === windowKey && timedKeys.includes(rove.id)
      ? rove.id
      : timedKeys[timedKeys.length - 1]
  const tapped = tap?.key === windowKey ? tap.id : undefined
  const els = useRef(new Map<TimedKey, HTMLElement>())
  const lost = useRef<TimedKey | undefined>(undefined)
  const prevKeys = useRef<TimedKey[]>([])
  // A focused message that unmounted hands focus to the nearest timed message still shown.
  useLayoutEffect(() => {
    const gone = lost.current
    lost.current = undefined
    if (gone !== undefined) {
      const prev = prevKeys.current
      const at = prev.indexOf(gone)
      const shown = new Set(timedKeys)
      let near: TimedKey | undefined
      let best = Infinity
      prev.forEach((k, i) => {
        const d = Math.abs(i - at)
        if (shown.has(k) && d < best) {
          near = k
          best = d
        }
      })
      els.current.get(near ?? timedKeys[timedKeys.length - 1])?.focus()
    }
    prevKeys.current = timedKeys
  })
  useEffect(() => {
    if (tapped === undefined) return
    const away = (e: Event) => {
      if (!(e.target as Element).closest?.("[data-timed]")) setTap(undefined)
    }
    document.addEventListener("click", away)
    return () => document.removeEventListener("click", away)
  }, [tapped])
  const move = (e: KeyboardEvent<HTMLElement>, key: TimedKey) => {
    if (e.target !== e.currentTarget) return
    const to = target(e.key, timedKeys.indexOf(key), timedKeys.length - 1)
    const el = els.current.get(timedKeys[to])
    if (!el) return
    e.preventDefault()
    el.focus()
  }
  const handlersFor = (key: TimedKey): TimedHandlers => ({
    stop: key === roving,
    tapped: key === tapped,
    register: (el) => {
      if (el) els.current.set(key, el)
      else els.current.delete(key)
    },
    onFocused: () => setRove({ key: windowKey, id: key }),
    onKey: (e) => move(e, key),
    onTap: () => setTap(key === tapped ? undefined : { key: windowKey, id: key }),
    onGone: () => (lost.current = key),
  })
  return { roving, tapped, handlersFor }
}
