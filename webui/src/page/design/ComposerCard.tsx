import { Box, Flex } from "@chakra-ui/react"
import { useLayoutEffect, useRef, useState, type ReactNode, type Ref } from "react"
import { PROMPT_BOX_ATTR } from "../../ui/expandable-text/look"
import { useKeyboardCompact } from "../useKeyboardOpen"
import { useWide } from "../../useWide"

const CARD_RADIUS = 16
const SIDE_INSET = "12px"
type Edge = { left: number; right: number; clipLeft: number; clipRight: number }
const sameEdge = (a: Edge, b: Edge) =>
  a.left === b.left &&
  a.right === b.right &&
  a.clipLeft === b.clipLeft &&
  a.clipRight === b.clipRight
const sideInset = (side: "left" | "right", clip: number) => {
  const inset = `max(${SIDE_INSET}, env(safe-area-inset-${side}))`
  return clip ? `max(0px, calc(${inset} - ${clip}px))` : inset
}
const ringShadow = "0 0 0 3px color-mix(in srgb, {colors.tone.running.fg} 22%, transparent)"

// The one sticky frame both the Design and the Chat composer render. The outer
// box is the sticky strip, with the phone inset clear of the screen's rounded
// corner; the card inside draws the 1px border and the focus ring, so the text box
// inside it never shows a square outline or background of its own.
export function ComposerCard({
  rootRef,
  mockPart,
  above,
  hideBox = false,
  children,
}: {
  /** The box stays mounted for its draft but is not shown: only the strip above it is. */
  hideBox?: boolean
  rootRef: Ref<HTMLDivElement>
  mockPart?: string
  /** Sits in the sticky strip over the card, outside its border (the queued strip). */
  above?: ReactNode
  children: ReactNode
}) {
  const wide = useWide()
  // The card never touches the screen edge: a gap under it keeps its rounded corners and the home indicator clear. The keyboard covers the indicator, so the gap goes while it is open on a phone or tablet.
  const compact = useKeyboardCompact()
  const strip = useRef<HTMLDivElement | null>(null)
  const [edge, setEdge] = useState<Edge | null>(null)
  // Pages have different gutters, so on a phone the strip is stretched to the screen edges and the inset counts from there.
  useLayoutEffect(() => {
    let parent = strip.current?.parentElement ?? null
    // A `display: contents` wrapper has no box of its own, and neither does a hidden one (a chat still loading): measuring its empty box would stretch the strip by a whole screen.
    while (parent && ["contents", "none"].includes(getComputedStyle(parent).display))
      parent = parent.parentElement
    if (wide || !parent) return setEdge(null)
    const box = parent
    // A scrolling column (the Design page's) cuts off whatever sticks out of it, so the strip stops at its edges.
    let clip: Element | null = box
    while (clip && ["visible", ""].includes(getComputedStyle(clip).overflowX))
      clip = clip.parentElement
    const measure = () => {
      const r = box.getBoundingClientRect()
      const width = document.documentElement.clientWidth
      const c = clip && clip !== document.documentElement ? clip.getBoundingClientRect() : null
      const clipLeft = c ? Math.max(0, Math.round(c.left)) : 0
      const clipRight = c ? Math.max(0, Math.round(width - c.right)) : 0
      const next = {
        left: Math.round(r.left) - clipLeft,
        right: Math.round(width - r.right) - clipRight,
        clipLeft,
        clipRight,
      }
      setEdge((was) => (was && sameEdge(was, next) ? was : next))
    }
    measure()
    // The parent also changes size without a window resize (a sidebar toggle, say).
    if (typeof ResizeObserver === "undefined") return
    const observer = new ResizeObserver(measure)
    observer.observe(box)
    return () => observer.disconnect()
  }, [wide])
  return (
    <Box
      ref={(el: HTMLDivElement | null) => {
        strip.current = el
        if (typeof rootRef === "function") rootRef(el)
        else if (rootRef) rootRef.current = el
      }}
      position="sticky"
      bottom="0"
      bg="surface"
      pt="3"
      pb={compact ? "0" : "calc(12px + env(safe-area-inset-bottom))"}
      // A phone at 320px must not be pushed wider by a long line in the strip.
      minW="0"
      // The negative margins widen the strip past its parent, so the cap widens by the same amount.
      maxW={edge && edge.left + edge.right ? `calc(100% + ${edge.left + edge.right}px)` : "100%"}
      display="flex"
      flexDirection="column"
      gap="2"
      {...(edge ? { ml: `-${edge.left}px`, mr: `-${edge.right}px` } : {})}
      // The inset counts from the screen edge, less whatever gutter the clipping column already keeps. A wide screen has no rounded corner to clear, so the card lines up with the conversation column.
      ps={wide ? "0" : sideInset("left", edge?.clipLeft ?? 0)}
      pe={wide ? "0" : sideInset("right", edge?.clipRight ?? 0)}
    >
      {/* Hidden while empty (no card, no strip) so it adds no gap over the card. */}
      <Flex w="full" direction="column" gap="2" _empty={{ display: "none" }}>
        {above}
      </Flex>
      <Box
        role="form"
        aria-label="Composer"
        data-composer-card=""
        data-card-radius={CARD_RADIUS}
        data-mock-part={mockPart}
        display={hideBox ? "none" : "flex"}
        flexDirection="column"
        w="full"
        borderRadius="box"
        bg="surface.raised"
        borderWidth="1px"
        borderColor="border"
        // No `overflow: hidden`: the command menu opens above the card. The parts inside are
        // transparent and round their own top corners instead.
        css={{
          [`&:has(textarea[${PROMPT_BOX_ATTR}]:focus-visible), &:has(.cm-editor.cm-focused)`]: {
            borderColor: "tone.running.fg",
            boxShadow: `${ringShadow} !important`,
          },
        }}
      >
        {children}
      </Box>
    </Box>
  )
}
