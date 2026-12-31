import { Badge } from "../ui/badge/Badge"
import type { Tone } from "../ui/tone"

export function Pill({
  tone,
  size,
  children,
}: {
  tone: Tone
  size: "xs" | "sm"
  children: string
}) {
  return (
    <Badge
      tone={tone}
      px="12px"
      borderRadius="full"
      borderWidth="1px"
      borderColor={`tone.${tone}.fg`}
      fontSize={size}
      textTransform="none"
      whiteSpace="nowrap"
    >
      {children}
    </Badge>
  )
}
