import { Box } from "@chakra-ui/react"
import type { ReactNode } from "react"

/** The filled amber star every Starred surface draws. */
export function StarGlyph({ size = 16 }: { size?: number }) {
  return (
    <svg
      viewBox="0 0 24 24"
      width={size}
      height={size}
      fill="currentColor"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinejoin="round"
    >
      <title>Starred</title>
      <path d="M11.525 2.295a.53.53 0 0 1 .95 0l2.31 4.679a2.123 2.123 0 0 0 1.595 1.16l5.166.756a.53.53 0 0 1 .294.904l-3.736 3.638a2.123 2.123 0 0 0-.611 1.878l.882 5.14a.53.53 0 0 1-.771.56l-4.618-2.428a2.122 2.122 0 0 0-1.973 0L6.396 21.01a.53.53 0 0 1-.77-.56l.881-5.139a2.122 2.122 0 0 0-.611-1.879L2.16 9.795a.53.53 0 0 1 .294-.906l5.165-.755a2.122 2.122 0 0 0 1.597-1.16z" />
    </svg>
  )
}

/** The mark after a page title: a picture, not a button. */
export function StarMark() {
  return (
    <Box
      as="span"
      data-testid="title-star"
      display="inline-flex"
      flex="none"
      color="tone.waiting.fg"
    >
      <StarGlyph size={14} />
    </Box>
  )
}

/**
 * The group-hover opacity, only where the device can hover. A touch screen keeps `:hover` stuck on
 * the last tapped row (select mode taps rows all the time), and that rule outranks the
 * `(hover: none)` one, so the star would vanish and "..." come back.
 */
const HOVER_ONLY = (opacity: number) => ({
  "@media (hover: hover)": { ".group:hover &": { opacity } },
})

/**
 * The menu slot of a row or card. The "..." button shows on hover and focus of the surrounding
 * "group", and always on a touch screen. A Starred item draws a star over the one real "More
 * actions" button, so one menu stays mounted: pointing at or focusing the group swaps the star for
 * "..."; a touch screen has no hover, so there the star replaces "..." for good.
 * `over` (the sidebar's Alt+n number) takes the slot and hides both.
 */
export function MenuSlot({
  starred,
  over,
  children,
}: {
  starred?: boolean
  /** Drawn on top of the slot; when set, the star and the "..." button are both hidden. */
  over?: ReactNode
  children: ReactNode
}) {
  const covered = Boolean(over)
  return (
    <Box className="menu-slot" position="relative">
      {over}
      {starred && (
        <Box
          data-testid="row-star"
          aria-hidden
          position="absolute"
          inset="0"
          display="grid"
          placeItems="center"
          pointerEvents="none"
          color="tone.waiting.fg"
          opacity={covered ? 0 : 1}
          css={{
            // The star is a sibling of the menu button, so its own :focus-within never fires.
            "@media (hover: hover)": {
              ".group:hover &": { opacity: 0 },
              ".menu-slot:focus-within > &": { opacity: 0 },
            },
            "@media (hover: none)": { "&&": { opacity: covered ? 0 : 1 } },
          }}
        >
          <StarGlyph />
        </Box>
      )}
      {/* Shown on hover and focus; always on a touch screen, unless the star takes its place. */}
      <Box
        opacity="0"
        visibility={covered ? "hidden" : undefined}
        _focusWithin={{ opacity: 1 }}
        css={{
          ...HOVER_ONLY(1),
          "@media (hover: none)": { "&&": { opacity: starred ? 0 : 1 } },
        }}
      >
        {children}
      </Box>
    </Box>
  )
}
