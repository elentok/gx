import { Box, chakra, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"

// A description made only of "- " lines is a bullet list; `code` spans are mono. Anything else is one paragraph.
const codeSpans = (text: string): ReactNode[] =>
  text.split("`").map((part, i) =>
    i % 2 === 1 ? (
      <chakra.code key={`code-${part}`} fontFamily="mono" fontSize="12px" color="text">
        {part}
      </chakra.code>
    ) : (
      part
    ),
  )

/** `parts` names bullets for the mock check, by position. */
export function Description({
  text,
  parts = [],
  mockPart = "description",
}: {
  text: string
  parts?: string[]
  mockPart?: string
}) {
  const lines = text.split("\n")
  if (!lines.every((l) => l.startsWith("- "))) {
    return (
      <Text fontSize="13px" color="text.muted" maxW="62ch">
        {text}
      </Text>
    )
  }
  return (
    <Box
      as="ul"
      data-mock-part={mockPart}
      fontSize="13px"
      color="text.muted"
      maxW="62ch"
      pl="18px"
      listStyleType="disc"
    >
      {lines.map((l, i) => (
        <li key={l} data-mock-part={parts[i] || undefined}>
          {codeSpans(l.slice(2))}
        </li>
      ))}
    </Box>
  )
}
