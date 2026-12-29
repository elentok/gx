import { Box, chakra } from "@chakra-ui/react"
import {
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
  type ReactNode,
  type Ref,
} from "react"
import { NO_SIDEBAR_SWIPE_ATTR } from "../shell/useSidebarSwipe"
import { hasLayer } from "../ui/modal/layers"
import { SCRATCHPAD_ATTR, wasHeld } from "./mark"
import { move, resize, shownPlace, type Place } from "./placement"
import { readPlace, writePlace } from "./placeStore"
import { TitleBar } from "./TitleBar"
import { usePageArea } from "./usePageArea"

const KEY_STEP = 16
const ARROWS: Record<string, [number, number]> = {
  ArrowLeft: [-KEY_STEP, 0],
  ArrowRight: [KEY_STEP, 0],
  ArrowUp: [0, -KEY_STEP],
  ArrowDown: [0, KEY_STEP],
}

type Gesture = typeof move

/**
 * Pointer and arrow key handlers for moving or resizing the window. The place is saved when a drag or
 * a key step ends, and never because the page area changed.
 */
function useGesture(
  apply: Gesture,
  want: Place,
  setWant: (place: Place) => void,
  area: { width: number; height: number },
) {
  const from = useRef<{ id: number; x: number; y: number; want: Place; moved?: Place } | null>(null)
  const end = (e: PointerEvent) => {
    if (from.current?.id !== e.pointerId) return
    if (from.current.moved) writePlace(from.current.moved)
    from.current = null
  }
  return {
    pointer: {
      onPointerDown: (e: PointerEvent) => {
        // A button on the handle keeps its own click, unless it is the handle itself.
        const button = (e.target as Element).closest("button")
        if (e.button > 0 || (button && !button.hasAttribute("data-drag"))) return
        e.currentTarget.setPointerCapture?.(e.pointerId)
        from.current = { id: e.pointerId, x: e.clientX, y: e.clientY, want }
      },
      onPointerMove: (e: PointerEvent) => {
        const start = from.current
        if (start?.id !== e.pointerId) return
        start.moved = apply(start.want, area, e.clientX - start.x, e.clientY - start.y)
        setWant(start.moved)
      },
      onPointerUp: end,
      // The event's coordinates mean nothing, so the last move stands.
      onPointerCancel: end,
    },
    onKeyDown: (e: KeyboardEvent) => {
      const step = ARROWS[e.key]
      if (!step || e.altKey || e.ctrlKey || e.metaKey) return
      e.preventDefault()
      const next = apply(want, area, ...step)
      setWant(next)
      writePlace(next)
    },
  }
}

const handleStyle = { touchAction: "none", userSelect: "none" } as const

/**
 * The floating box with its title bar and resize corner. `sidebar` is the width of the docked
 * sidebar, which the window never covers.
 */
export function ScratchpadWindow({
  root,
  sidebar,
  actions,
  onViEscape,
  children,
}: {
  root: Ref<HTMLDivElement>
  sidebar: number
  actions: ReactNode
  /** An Escape in the vi editor that the editor itself never saw. */
  onViEscape: () => void
  children: ReactNode
}) {
  const [want, setWant] = useState(readPlace)
  const area = usePageArea(sidebar)
  const shown = shownPlace(want, area)
  const moving = useGesture(move, want, setWant, area)
  const sizing = useGesture(resize, want, setWant, area)
  return (
    <Box
      role="region"
      aria-label="Scratchpad"
      data-mock-part="scratchpad"
      {...{ [NO_SIDEBAR_SWIPE_ATTR]: "", [SCRATCHPAD_ATTR]: "" }}
      ref={root}
      tabIndex={-1}
      onKeyDown={(e: KeyboardEvent) => {
        // The page's window and document listeners never see it; a layer over the window still does.
        if (e.key === "Escape" && !hasLayer()) e.stopPropagation()
        if (wasHeld(e.nativeEvent) && (e.target as Element).closest(".cm-content")) onViEscape()
      }}
      position="fixed"
      style={{
        right: shown.right,
        top: area.top + area.height - shown.bottom - shown.height,
        width: shown.width,
        height: shown.height,
      }}
      // Above sticky headers and strips, below the sliding sidebar, menus, dialogs and toasts.
      zIndex="banner"
      display="flex"
      flexDirection="column"
      overflow="hidden"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
      boxShadow="0 12px 32px rgba(0,0,0,0.45)"
    >
      <TitleBar
        actions={actions}
        cursor="move"
        {...handleStyle}
        {...moving.pointer}
        handle={
          // The button lies over the plain title, as a button may not hold a paragraph.
          <chakra.button
            type="button"
            aria-label="Move Scratchpad"
            data-drag=""
            position="absolute"
            inset="0"
            cursor="move"
            onKeyDown={moving.onKeyDown}
          />
        }
      />
      {children}
      <chakra.button
        type="button"
        aria-label="Resize Scratchpad"
        data-mock-part="scratch-resize"
        data-drag=""
        position="absolute"
        right="0"
        bottom="0"
        zIndex="1"
        boxSize="18px"
        color="text.dim"
        cursor="nwse-resize"
        {...handleStyle}
        {...sizing.pointer}
        onKeyDown={sizing.onKeyDown}
      >
        <svg width="18" height="18" viewBox="0 0 18 18" stroke="currentColor" aria-hidden>
          <path d="M15 7L7 15M15 12l-3 3" strokeWidth="1.5" strokeLinecap="round" />
        </svg>
      </chakra.button>
    </Box>
  )
}
