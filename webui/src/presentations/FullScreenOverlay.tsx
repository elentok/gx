import { Box } from "@chakra-ui/react"
import { Global } from "@emotion/react"
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react"
import { createPortal } from "react-dom"
import type { useSlideSwipe } from "./useSlideSwipe"

const IDLE_MS = 3000

// After any key the browser draws a ring on focus the app gave, so `:focus-visible` alone does not
// say the Person put focus there. A Tab, Enter or Space since the last pointer press does.
// Module level: the key that opens the overlay is pressed before it mounts.
let byKeyboard = false
window.addEventListener("pointerdown", () => (byKeyboard = false), true)
window.addEventListener("keydown", (e) => (byKeyboard ||= /^(Tab|Enter| )$/.test(e.key)), true)

/** True after `IDLE_MS` without `wake`, unless a button inside `ref` then has keyboard focus. */
function useIdle(ref: React.RefObject<HTMLElement | null>) {
  const [idle, setIdle] = useState(false)
  const timer = useRef<number>(undefined)
  const wake = useCallback(() => {
    setIdle(false)
    window.clearTimeout(timer.current)
    const expire = () => {
      const active = document.activeElement
      // Asked again later: nothing tells when the focus stops being visible.
      if (byKeyboard && ref.current?.contains(active) && active?.matches(":focus-visible"))
        timer.current = window.setTimeout(expire, IDLE_MS)
      else setIdle(true)
    }
    timer.current = window.setTimeout(expire, IDLE_MS)
  }, [ref])
  useEffect(() => {
    wake()
    return () => window.clearTimeout(timer.current)
  }, [wake])
  return { idle, wake }
}

/**
 * Makes the rest of the body inert, so Tab stays on the overlay's buttons. Only what is there when
 * the overlay opens: a dialog added later stays usable.
 */
function useInertPage(overlay: React.RefObject<HTMLElement | null>) {
  // A layout effect: the app must be usable again before focus goes back to "Full screen".
  useLayoutEffect(() => {
    const others = Array.from(document.body.children).filter(
      (el) => el !== overlay.current && !el.hasAttribute("inert"),
    )
    for (const el of others) el.setAttribute("inert", "")
    return () => {
      for (const el of others) el.removeAttribute("inert")
    }
  }, [overlay])
}

export function FullScreenOverlay({
  swipe,
  controls,
  children,
}: {
  swipe: ReturnType<typeof useSlideSwipe>
  controls: React.ReactNode
  children: React.ReactNode
}) {
  const controlsRef = useRef<HTMLDivElement>(null)
  const { idle, wake } = useIdle(controlsRef)
  const overlayRef = useRef<HTMLDivElement>(null)
  useInertPage(overlayRef)
  // In the body at the dialogs' level: over the sidebar, and under a dialog opened later.
  return createPortal(
    <>
      {/* Toasts stack over dialogs, so the level cannot keep them off the slide. Not `display`:
          the toaster sets that inline. */}
      <Global styles={{ '[data-scope="toast"][data-part="group"]': { visibility: "hidden" } }} />
      <Box
        ref={overlayRef}
        data-mock-part="full-screen"
        data-full-screen
        {...swipe}
        onPointerMove={wake}
        // A tap. Slide keys send no click, so they leave the buttons hidden.
        onClick={wake}
        position="fixed"
        inset="0"
        h="100dvh"
        zIndex="modal"
        bg="black"
        display="flex"
        alignItems="center"
        justifyContent="center"
      >
        <Box w="min(100vw, 177.778dvh)" borderRadius="box" overflow="hidden">
          {children}
        </Box>
        <Box
          ref={controlsRef}
          // Not `visibility`: a hidden button must still be reachable by Tab.
          data-hidden={idle || undefined}
          onFocus={(e) => {
            if (e.target.matches(":focus-visible")) wake()
          }}
          position="absolute"
          bottom="4"
          left="0"
          right="0"
          opacity="0.85"
          css={{ "&[data-hidden]": { opacity: 0, pointerEvents: "none" } }}
        >
          {controls}
        </Box>
      </Box>
    </>,
    document.body,
  )
}
