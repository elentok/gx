import { Box, Spinner as ChakraSpinner } from "@chakra-ui/react"
import type { Tone } from "../tone"

// Centered in both directions in the space the page leaves, for a page that has no data yet.
export function Spinner({
  label,
  tone = "muted",
  minH = "70vh",
}: {
  label: string
  tone?: Tone
  /** "0" inside a box smaller than a page. */
  minH?: string
}) {
  return (
    <Box
      role="status"
      aria-label={label}
      data-tone={tone}
      display="flex"
      alignItems="center"
      justifyContent="center"
      minH={minH}
    >
      <ChakraSpinner size="xl" borderWidth="3px" color={`tone.${tone}.fg`} />
    </Box>
  )
}
