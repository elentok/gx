import { Text } from "@chakra-ui/react"
import type { ComponentProps } from "react"
import { isMac } from "../platform"
import { useWide } from "../useWide"
import type { Button } from "../ui/button/Button"

type ButtonProps = Partial<ComponentProps<typeof Button>> & Record<`data-${string}`, string>

export const SEND_RADIUS = 12

/** The bottom row's one spacing: 14px above, 10px on the sides and below, in every state. */
export const ROW_PAD = { pt: "14px", pl: "10px", pr: "10px", pb: "10px" } as const

/** An icon-only action (Send next, a phone's Send answers): a 44px rounded square. The data attributes carry the size for tests, as jsdom has no layout. */
export const sendSquare: ButtonProps = {
  tone: "running",
  w: "44px",
  h: "44px",
  px: "0",
  justifyContent: "center",
  borderRadius: `${SEND_RADIUS}px`,
  flex: "none",
  "data-send-slot": "square",
  "data-send-side": "44",
  "data-send-radius": String(SEND_RADIUS),
}

/** Plain Send: the mock's filled round 36px button (disabled dims it, it never turns outlined). */
export const sendPlain: ButtonProps = {
  tone: "running",
  emphasis: "main",
  w: "36px",
  h: "36px",
  px: "0",
  justifyContent: "center",
  borderRadius: "full",
  flex: "none",
  "data-send-slot": "round",
}

/** Every labelled action (Continue, Send answers, Send next, Interrupt): a pill with Send's radius. */
export const sendPill: ButtonProps = {
  tone: "running",
  h: "44px",
  px: "4",
  justifyContent: "center",
  borderRadius: `${SEND_RADIUS}px`,
  whiteSpace: "nowrap",
  flex: "none",
  "data-send-slot": "pill",
  "data-send-radius": String(SEND_RADIUS),
}

/** The desktop key hint beside plain Send; a phone has no key send. */
export function SendHint() {
  const wide = useWide()
  if (!wide) return null
  return (
    <Text as="span" data-send-hint="" fontSize="xs" color="text.dim" whiteSpace="nowrap">
      {isMac() ? "⌘↵ to send" : "Ctrl+↵ to send"}
    </Text>
  )
}
