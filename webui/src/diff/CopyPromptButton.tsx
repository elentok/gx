import { chakra } from "@chakra-ui/react"
import { HintKey } from "./DiffHintBar"

const VARIANTS = {
  filled: {
    h: "30px",
    px: "10px",
    gap: "6px",
    fontSize: "12.5px",
    bg: "tone.done.fg",
    borderColor: "tone.done.fg",
    color: "surface",
  },
  outlined: {
    h: "32px",
    px: "3",
    gap: "2",
    fontSize: "13px",
    bg: "surface.raised",
    borderColor: "border",
    color: "text",
  },
} as const

export function CopyPromptButton({
  disabled,
  onCopy,
  filled,
}: {
  disabled: boolean
  onCopy: () => void
  /** The phone mock draws it as a solid green button. */
  filled?: boolean
}) {
  return (
    <chakra.button
      data-testid="copy-prompt"
      data-mock-part="copy-prompt"
      type="button"
      disabled={disabled}
      onClick={onCopy}
      display="inline-flex"
      alignItems="center"
      fontWeight="600"
      borderRadius="box"
      border="1px solid"
      _focusVisible={{
        outline: "2px solid",
        outlineColor: "tone.running.fg",
        outlineOffset: "1px",
      }}
      _disabled={{ opacity: 0.45, cursor: "not-allowed" }}
      {...VARIANTS[filled ? "filled" : "outlined"]}
    >
      Copy prompt
      <HintKey tone={filled ? "solid" : "muted"}>y</HintKey>
    </chakra.button>
  )
}
