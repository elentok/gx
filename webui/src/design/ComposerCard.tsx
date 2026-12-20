import { Box } from "@chakra-ui/react"
import { useLayoutEffect, useRef, useState, type ReactNode, type Ref } from "react"
import { PROMPT_BOX_ATTR } from "../ui/expandable-text/look"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import { useWide } from "../useWide"

const CARD_RADIUS = 16
const CARD_MAX_WIDTH = "760px"
const SIDE_INSET = "12px"
const ringShadow = "0 0 0 3px color-mix(in srgb, {colors.tone.running.fg} 22%, transparent)"

// The one sticky frame both the Design and the Chat composer render. The outer
// box is the sticky strip, with the phone inset clear of the screen's rounded
// corner; the card inside draws the border and the focus ring, so the text box
// inside it never shows a square outline of its own.
export function ComposerCard({
  rootRef,
  mockPart,
  above,
  children,
}: {
  rootRef: Ref<HTMLDivElement>
  mockPart?: string
  /** Sits in the sticky strip over the card, outside its border (the queued strip). */
  above?: ReactNode
  children: ReactNode
}) {
  const wide = useWide()
  // The card never touches the screen edge: a gap under it keeps its rounded corners and the home indicator clear. The keyboard covers the indicator, so the gap shrinks then.
  const keyboardOpen = useKeyboardOpen()
  const strip = useRef<HTMLDivElement | null>(null)
  const [edge, setEdge] = useState<{ left: number; right: number } | null>(null)
  // Pages have different gutters, so on a phone the strip is stretched to the screen edges and the inset counts from there.
  useLayoutEffect(() => {
    let parent = strip.current?.parentElement ?? null
    // A `display: contents` wrapper has no box of its own.
    while (parent && getComputedStyle(parent).display === "contents") parent = parent.parentElement
    if (wide || !parent) return setEdge(null)
    const box = parent
    const measure = () => {
      const r = box.getBoundingClientRect()
      const left = Math.round(r.left)
      const right = Math.round(document.documentElement.clientWidth - r.right)
      setEdge((was) => (was?.left === left && was.right === right ? was : { left, right }))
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
      pb={keyboardOpen ? "8px" : "calc(12px + env(safe-area-inset-bottom))"}
      display="flex"
      flexDirection="column"
      gap="2"
      {...(edge ? { ml: `-${edge.left}px`, mr: `-${edge.right}px` } : {})}
      ps={`max(${SIDE_INSET}, env(safe-area-inset-left))`}
      pe={`max(${SIDE_INSET}, env(safe-area-inset-right))`}
    >
      {above && (
        <Box w="full" maxW={CARD_MAX_WIDTH} mx="auto">
          {above}
        </Box>
      )}
      <Box
        role="form"
        aria-label="Composer"
        data-composer-card=""
        data-card-radius={CARD_RADIUS}
        data-card-max-width="760"
        data-mock-part={mockPart}
        display="flex"
        flexDirection="column"
        gap="2"
        w="full"
        maxW={CARD_MAX_WIDTH}
        mx="auto"
        borderRadius={`${CARD_RADIUS}px`}
        bg="surface.raised"
        boxShadow="inset 0 0 0 1px {colors.hairline}"
        css={{
          [`&:has(textarea[${PROMPT_BOX_ATTR}]:focus-visible), &:has(.cm-editor.cm-focused)`]: {
            boxShadow: `inset 0 0 0 1px {colors.tone.running.fg}, ${ringShadow} !important`,
          },
        }}
      >
        {children}
      </Box>
    </Box>
  )
}
