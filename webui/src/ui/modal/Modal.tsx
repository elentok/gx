import { Box, type BoxProps } from "@chakra-ui/react"
import {
  useEffect,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  type Ref,
} from "react"
import { createPortal } from "react-dom"
import { useLatest } from "../../hooks"
import { useIsTopLayer } from "./layers"

interface ModalProps extends Omit<BoxProps, "children"> {
  label: string
  onClose: () => void
  /** Overrides for the backdrop, such as a bottom sheet's placement. */
  backdrop?: BoxProps & { "data-mock-part"?: string }
  ref?: Ref<HTMLDivElement>
  /** Escape closes the topmost layer; false for a dialog that handles Escape itself. */
  closeOnEscape?: boolean
  /** A press on the backdrop closes; false to ignore it. */
  closeOnBackdrop?: boolean
  /** Gets this dialog's "am I the topmost layer" check, for keys handled outside it. */
  layerRef?: Ref<() => boolean>
  children: ReactNode
}

const FOCUSABLE =
  'a[href], button, input, select, textarea, [contenteditable="true"], [tabindex]:not([tabindex="-1"])'

const SENTINEL = "data-tab-sentinel"

function focusables(panel: HTMLElement) {
  return [...panel.querySelectorAll<HTMLElement>(FOCUSABLE)].filter(
    (el) =>
      !el.hasAttribute("disabled") &&
      !el.hasAttribute(SENTINEL) &&
      el.getAttribute("type") !== "hidden",
  )
}

/**
 * A zero-size tab stop at one end of the panel. Safari skips buttons and links when it tabs, so `trapTab` cannot know
 * which element is last there; the browser's next stop after the last control is this sentinel, which sends focus
 * to the other end.
 */
function Sentinel({ end }: { end: boolean }) {
  return (
    <Box
      {...{ [SENTINEL]: "" }}
      tabIndex={0}
      aria-hidden="true"
      position="absolute"
      w="0"
      h="0"
      outline="none"
      onFocus={(e) => {
        const items = focusables(e.currentTarget.parentElement!)
        const target = end ? items[0] : items[items.length - 1]
        target?.focus()
      }}
    />
  )
}

/** Wraps Tab and Shift-Tab at the panel's ends; inner moves are left to the browser. */
function trapTab(e: ReactKeyboardEvent<HTMLElement>) {
  if (e.key !== "Tab") return
  const panel = e.currentTarget
  const items = focusables(panel)
  const first = items[0]
  const last = items[items.length - 1]
  const active = document.activeElement
  if (!first || !last) return e.preventDefault()
  const wrapTo = () => {
    if (!panel.contains(active)) return first
    if (e.shiftKey) return active === first || active === panel ? last : null
    return active === last ? first : null
  }
  const target = wrapTo()
  if (!target) return
  e.preventDefault()
  target.focus()
}

/** A dialog over a dimmed backdrop. Escape (when topmost) and a press on the backdrop close it; the rest of the props style the panel. */
export function Modal({
  label,
  onClose,
  backdrop,
  closeOnEscape = true,
  closeOnBackdrop = true,
  layerRef,
  children,
  onKeyDown,
  ...panel
}: ModalProps) {
  // A drag that starts in the panel and ends on the backdrop fires a click there; only a press on the backdrop closes.
  const pressedBackdrop = useRef(false)
  const close = useLatest(onClose)
  const isTop = useIsTopLayer()
  useImperativeHandle(layerRef, () => isTop, [isTop])
  // A layout effect, so a dialog on screen already hears Escape (see useIsTopLayer).
  useLayoutEffect(() => {
    if (!closeOnEscape) return
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && isTop() && close.current()
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [closeOnEscape, isTop])
  const backdropRef = useRef<HTMLDivElement>(null)
  // Keep focus in the layer from the start, so the first Tab does not land on the page behind.
  // The panel itself, not its first input: that would open the keyboard on a phone.
  useEffect(() => {
    const panelEl = backdropRef.current?.firstElementChild as HTMLElement | null
    if (!panelEl || panelEl.contains(document.activeElement)) return
    panelEl.focus()
  }, [])
  // In the body, so no ancestor stacking context (a sticky footer) puts it under the sidebar.
  return createPortal(
    <Box
      ref={backdropRef}
      position="fixed"
      inset="0"
      zIndex="modal"
      bg="overlay"
      display="flex"
      alignItems="center"
      justifyContent="center"
      p="4"
      {...backdrop}
      onMouseDown={(e) => (pressedBackdrop.current = e.target === e.currentTarget)}
      onClick={(e) =>
        closeOnBackdrop && pressedBackdrop.current && e.target === e.currentTarget && onClose()
      }
    >
      <Box
        role="dialog"
        aria-modal="true"
        aria-label={label}
        bg="surface"
        borderWidth="1px"
        borderColor="border"
        borderRadius="box"
        p="3"
        maxW="full"
        maxH="full"
        display="flex"
        flexDirection="column"
        gap="2"
        tabIndex={-1}
        outline="none"
        {...panel}
        onKeyDown={(e) => {
          onKeyDown?.(e)
          trapTab(e)
        }}
      >
        <Sentinel end={false} />
        {children}
        <Sentinel end />
      </Box>
    </Box>,
    document.body,
  )
}
