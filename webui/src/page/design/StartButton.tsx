import { Box, Spinner, VisuallyHidden } from "@chakra-ui/react"
import { useId } from "react"
import { Button } from "../../ui/button/Button"
import { TipPopup, type TipTriggerProps } from "../../ui/info-tip/TipPopup"
import { sendPill } from "./sendSlot"

interface Props {
  /** The Start button's text; "Start design" by default. */
  label?: string
  /** Why Start is blocked: the tooltip text. No reason means no tooltip. */
  reason?: string
  disabled: boolean
  pending: boolean
  /** Start for a page with no `<form>`: the button is then a plain button that calls this. */
  onStart?: () => void
}

// Chakra's `_disabled` also matches `aria-disabled`, and the Button sets `pointer-events: none`
// there, so a blocked Start replaces it to keep pointer events on for hover and tap.
const blockedLook = { opacity: 0.5, cursor: "default", pointerEvents: "auto" } as const

/** A draft's Start pill, the labelled action in the card's send slot. */
export function StartButton({
  label = "Start design",
  reason: blockedReason,
  disabled,
  pending,
  onStart,
}: Props) {
  const reasonId = useId()
  const reason = disabled ? blockedReason : undefined
  const start = (tip?: TipTriggerProps) => (
    <Button
      type={onStart ? "button" : "submit"}
      tone="running"
      aria-disabled={disabled || undefined}
      aria-describedby={reason ? reasonId : undefined}
      {...sendPill}
      px="11px"
      _disabled={blockedLook}
      {...tip}
      onClick={(e) => {
        if (!disabled) {
          onStart?.()
          return
        }
        e.preventDefault()
        tip?.onClick()
      }}
    >
      {pending && <Spinner size="sm" />}
      {label}
    </Button>
  )
  if (!reason) return start()
  return (
    <Box display="contents">
      <VisuallyHidden id={reasonId}>{reason}</VisuallyHidden>
      <TipPopup content={reason}>{start}</TipPopup>
    </Box>
  )
}
