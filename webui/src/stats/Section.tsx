import { Box } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { SectionHeading } from "../page/SectionHeading"
import type { Tone } from "../ui/tone"

export function Section({
  id,
  title,
  tone,
  mockPart,
  single,
  children,
}: {
  id: string
  title: string
  tone: Tone
  /** Names the heading's box for the mock check. */
  mockPart?: string
  /** One column at every width, for cards that need the full width. */
  single?: boolean
  children: ReactNode
}) {
  return (
    <Box mt="6" role="region" aria-labelledby={id}>
      <Box w="fit-content" data-mock-part={mockPart}>
        <SectionHeading id={id} tone={tone} compact={mockPart !== undefined}>
          {title}
        </SectionHeading>
      </Box>
      <Box
        display="grid"
        // A zero minimum, so that a long headline or label cannot widen a column.
        gridTemplateColumns={
          single
            ? "minmax(0, 1fr)"
            : {
                base: "minmax(0, 1fr)",
                sm: "repeat(2, minmax(0, 1fr))",
                lg: "repeat(3, minmax(0, 1fr))",
              }
        }
        gap="4"
      >
        {children}
      </Box>
    </Box>
  )
}
