import { Heading } from "@chakra-ui/react"
import { Badge } from "../ui/badge/Badge"
import type { Tone } from "../ui/tone"

export function SectionHeading({
  id,
  tone,
  compact,
  children,
}: {
  id: string
  tone: Tone
  /** A tight line height, so the chip is as tall as its text needs. */
  compact?: boolean
  children: string
}) {
  return (
    <Heading as="h2" id={id} mb="2" lineHeight={compact ? "25px" : undefined}>
      <Badge tone={tone} lineHeight={compact ? "25px" : undefined}>
        {children}
      </Badge>
    </Heading>
  )
}
