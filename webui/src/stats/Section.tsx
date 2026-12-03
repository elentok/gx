import { Box } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { SectionHeading } from "../page/SectionHeading"
import type { Tone } from "../ui/tone"

export function Section({
  id,
  title,
  tone,
  children,
}: {
  id: string
  title: string
  tone: Tone
  children: ReactNode
}) {
  return (
    <Box mt="6" role="region" aria-labelledby={id}>
      <SectionHeading id={id} tone={tone}>
        {title}
      </SectionHeading>
      <Box
        display="grid"
        // A zero minimum, so that a long headline or label cannot widen a column.
        gridTemplateColumns={{
          base: "minmax(0, 1fr)",
          sm: "repeat(2, minmax(0, 1fr))",
          lg: "repeat(3, minmax(0, 1fr))",
        }}
        gap="4"
      >
        {children}
      </Box>
    </Box>
  )
}
