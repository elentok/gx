import { Box, chakra, Text } from "@chakra-ui/react"
import { useId } from "react"
import { BionicText } from "../../page/bionic/BionicText"
import { Markdown } from "../../page/markdown/Markdown"

export function Choice({
  label,
  letter,
  id,
  consequence,
  on,
  recommended,
  radius = "control",
  bionic = false,
  disabled = false,
  onClick,
}: {
  label: string
  /** An options row's A, B, C. Yes, No and Huh? have none. */
  letter?: string
  /** The option's id, shown muted after the label. */
  id?: string
  consequence?: string
  on: boolean
  recommended: boolean
  /** A preview question's rows are as round as the sheet. */
  radius?: "control" | "box"
  /** Bolds the start of each word of the label and the consequence. The caller decides; Choice reads no preference. */
  bionic?: boolean
  disabled?: boolean
  onClick: () => void
}) {
  const dim = on ? "surface" : "text.dim"
  // The button's name is the label alone; the letter and id are decoration and the consequence its description.
  const uid = useId()
  return (
    <chakra.button
      type="button"
      aria-pressed={on}
      data-answer=""
      // The sheet clips an outer ring at its sides, so the ring is drawn inside the button.
      data-focus-ring="inset"
      aria-labelledby={`${uid}-label`}
      aria-describedby={consequence ? `${uid}-consequence` : undefined}
      display="flex"
      flexDirection="column"
      alignItems="stretch"
      textAlign="start"
      px="4"
      py="2"
      minH="44px"
      justifyContent="center"
      borderRadius={radius}
      borderWidth="1px"
      borderColor={on ? "tone.done.fg" : "transparent"}
      bg={on ? "tone.done.fg" : "tone.muted.bg"}
      color={on ? "surface" : "text"}
      fontWeight="500"
      cursor="pointer"
      disabled={disabled}
      _disabled={{ opacity: 0.5, cursor: "not-allowed" }}
      onClick={(e) => {
        // A file link in the label navigates; it must not toggle the answer.
        if ((e.target as HTMLElement).closest("a")) return
        onClick()
      }}
    >
      <Box display="flex" alignItems="center" gap="2">
        {letter && <Text as="span">{letter}</Text>}
        <Markdown inline bionic={bionic} flex="1" fontSize="base" id={`${uid}-label`}>
          {label}
        </Markdown>
        {id && (
          <Text as="span" fontSize="xs" color={dim}>
            {id}
          </Text>
        )}
        {recommended && (
          <Text
            as="span"
            data-recommended=""
            fontSize="xs"
            color={on ? "surface" : "tone.waiting.fg"}
          >
            ★ recommended
          </Text>
        )}
      </Box>
      {consequence && (
        <Text as="span" id={`${uid}-consequence`} fontSize="sm" fontWeight="normal" color={dim}>
          <BionicText on={bionic}>{consequence}</BionicText>
        </Text>
      )}
    </chakra.button>
  )
}
