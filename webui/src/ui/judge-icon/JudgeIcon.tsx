import { Box } from "@chakra-ui/react"
import type { Tone } from "../tone"

/** The Lucide gavel: a judge. Draws in the tone's colour, unless `color` says otherwise. */
export function JudgeIcon({
  tone = "muted",
  color,
  size = 16,
  strokeWidth = 2,
  tap = false,
  label,
}: {
  tone?: Tone
  color?: string
  size?: number
  strokeWidth?: number
  /** The gavel taps (a judge is working); still under reduced motion. */
  tap?: boolean
  /** An accessible name; without one the icon is decorative. */
  label?: string
}) {
  return (
    <Box
      as="span"
      data-judge-icon=""
      data-tap={tap ? "" : undefined}
      display="inline-flex"
      flexShrink="0"
      color={color ?? `tone.${tone}.fg`}
      css={
        tap
          ? {
              "& svg": {
                transformOrigin: "75% 80%",
                animation: "judgeTap 1.4s ease-in-out infinite",
              },
              "@media (prefers-reduced-motion: reduce)": { "& svg": { animation: "none" } },
            }
          : undefined
      }
    >
      <svg
        aria-label={label}
        aria-hidden={label ? undefined : "true"}
        role={label ? "img" : undefined}
        viewBox="0 0 24 24"
        width={size}
        height={size}
        fill="none"
        stroke="currentColor"
        strokeWidth={strokeWidth}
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
