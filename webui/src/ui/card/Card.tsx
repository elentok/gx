import { Box, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import type { Tone } from "../tone"

interface CardProps {
  title?: string
  /** Makes the title a heading that code can focus, found by this `data-focus` name. */
  titleFocus?: string
  /** Drawn right of the title. */
  titleControl?: ReactNode
  /** Less space under the title, for a card that leads with a big number. */
  tightTitle?: boolean
  tone?: Tone
  // Runs a light round the border in the tone's color, for an epic with work in flight.
  live?: boolean
  children: ReactNode
  /** Caps the card's height. Its boxes become shrinkable columns, so a child with `minH="0"` can scroll. */
  maxHeight?: string
  /** Names the card's outer box for the mock check. */
  "data-mock-part"?: string
  /** The content follows the clock: the mock check compares the outer box only. */
  "data-mock-live"?: boolean
}

export function Card({
  title,
  titleFocus,
  titleControl,
  tightTitle,
  tone = "muted",
  live,
  children,
  maxHeight,
  "data-mock-part": mockPart,
  "data-mock-live": mockLive,
}: CardProps) {
  const column =
    maxHeight === undefined
      ? undefined
      : ({ display: "flex", flexDirection: "column", minH: "0" } as const)
  const capped = column && { ...column, maxH: maxHeight }
  const heading = title && (
    <Text
      {...(titleFocus && { as: "h2", "data-focus": titleFocus, tabIndex: -1 })}
      fontFamily="condensed"
      fontSize="lg"
      fontWeight="600"
      mb={tightTitle ? "1" : "2"}
    >
      {title}
    </Text>
  )
  const body = (
    <>
      {titleControl ? (
        <Box display="flex" justifyContent="space-between" alignItems="flex-start" gap="2">
          {heading}
          {titleControl}
        </Box>
      ) : (
        heading
      )}
      {children}
    </>
  )
  if (!live) {
    return (
      <Box
        data-tone={tone}
        data-mock-part={mockPart}
        data-mock-live={mockLive}
        bg="surface.raised"
        borderWidth="1px"
        borderColor="border"
        borderRadius="box"
        p="3"
        {...capped}
      >
        {body}
      </Box>
    )
  }
  // The 1px padding shows the rotating gradient behind the body as the border.
  return (
    <Box
      data-tone={tone}
      data-live
      data-mock-part={mockPart}
      data-mock-live={mockLive}
      borderRadius="box"
      p="1px"
      animation="orbit 6s linear infinite"
      _motionReduce={{ animation: "none" }}
      style={{
        background: `conic-gradient(from var(--gx-orbit-angle), var(--chakra-colors-border) 0deg 250deg, var(--chakra-colors-tone-${tone}-fg) 320deg, var(--chakra-colors-border) 360deg)`,
      }}
      {...capped}
    >
      <Box bg="surface.raised" borderRadius="calc(var(--chakra-radii-box) - 1px)" p="3" {...column}>
        {body}
      </Box>
    </Box>
  )
}
