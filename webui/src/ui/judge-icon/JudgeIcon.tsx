import { Box } from "@chakra-ui/react"
import type { Tone } from "../tone"

/** The Lucide gavel: a judge. Draws in the tone's colour. */
export function JudgeIcon({ tone = "muted", size = 16 }: { tone?: Tone; size?: number }) {
  return (
    <Box
      as="span"
      data-judge-icon=""
      display="inline-flex"
      flexShrink="0"
      color={`tone.${tone}.fg`}
    >
      <svg
        aria-hidden="true"
        viewBox="0 0 24 24"
        width={size}
        height={size}
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="m14.5 12.5-8 8a2.119 2.119 0 1 1-3-3l8-8" />
        <path d="m16 16 6-6" />
        <path d="m8 8 6-6" />
        <path d="m9 7 8 8" />
        <path d="m21 11-8-8" />
      </svg>
    </Box>
  )
}
