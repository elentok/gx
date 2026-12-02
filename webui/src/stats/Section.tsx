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
      <Box display="grid" gridTemplateColumns={{ base: "1fr", sm: "1fr 1fr" }} gap="4">
        {children}
      </Box>
    </Box>
  )
}
