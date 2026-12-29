import { chakra, Text, type TextProps } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { Button } from "../ui/button/Button"
import { closeModelPicker } from "./modelPickerOpen"

/** The switch bar of a model picker: dismiss, submit, and why submit is disabled. */
export function PickerFooter({
  dismissLabel,
  submitLabel,
  canSubmit,
  reason,
  before,
}: {
  dismissLabel: string
  submitLabel: string
  canSubmit: boolean
  reason: string | null
  /** Shown in the button row, ahead of the buttons. */
  before?: ReactNode
}) {
  return (
    <chakra.div data-mock-part="switch-bar" borderTopWidth="1px" borderColor="hairline">
      <chakra.div
        display="flex"
        alignItems="center"
        justifyContent="flex-end"
        gap="2"
        px="3"
        py="2.5"
      >
        {before}
        <Button type="button" size="sm" emphasis="secondary" onClick={closeModelPicker}>
          {dismissLabel}
        </Button>
        <Button type="submit" size="sm" tone="running" disabled={!canSubmit}>
          {submitLabel}
        </Button>
      </chakra.div>
      {reason && (
        <Text
          data-mock-part="disabled-reason"
          fontSize="xs"
          color="text.dim"
          textAlign="right"
          px="3"
          pb="2.5"
        >
          {reason}
        </Text>
      )}
    </chakra.div>
  )
}

/** The alert for a refused pick or switch; the caller places it. */
export function PickerRefusal({
  overPage = false,
  children,
  ...layout
}: Pick<TextProps, "position" | "top" | "left" | "right" | "mx" | "mt" | "mb"> & {
  /** The tone tint is see-through, so an alert lying over the page needs a solid base under it. */
  overPage?: boolean
  children: ReactNode
}) {
  return (
    <Text
      {...layout}
      role="alert"
      px="2.5"
      py="2"
      borderRadius="control"
      fontSize="sm"
      color="tone.paused.fg"
      {...(overPage
        ? {
            bg: "surface.raised",
            bgImage: "linear-gradient({colors.tone.paused.bg}, {colors.tone.paused.bg})",
          }
        : { bg: "tone.paused.bg" })}
    >
      {children}
    </Text>
  )
}
