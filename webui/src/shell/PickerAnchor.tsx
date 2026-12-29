import { Popover, Portal } from "@chakra-ui/react"
import { useEffect, useRef, type ReactElement, type ReactNode } from "react"
import { currentConfirm } from "../actions/confirmRequest"
import { useLatest } from "../hooks"
import { holdScratchpadEscape, inScratchpad } from "../scratchpad/mark"
import { Modal } from "../ui/modal/Modal"
import { useIsTopLayer } from "../ui/modal/layers"

const TITLE = "Choose model"

/**
 * The one owner of a model picker's opening, dismissal and focus return: a popover over its
 * button, or a centred sheet where there is no button to anchor to.
 */
export function PickerAnchor({
  open = true,
  onOpen,
  onClose,
  trigger,
  sheet,
  positioning,
  finalFocus,
  contentProps,
  children,
}: {
  open?: boolean
  onOpen?: () => void
  onClose: () => void
  /** The opening button; a press on it toggles. Absent where the caller opens the picker itself. */
  trigger?: ReactElement
  sheet?: boolean
  positioning?: Popover.RootProps["positioning"]
  /** Where focus goes on close when there is no `trigger`. */
  finalFocus?: () => HTMLElement | null
  contentProps?: Popover.ContentProps
  children: ReactNode
}) {
  const content = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  // A confirm can close on the pointerdown of the very press that asks to close the picker.
  const pressedOverConfirm = useRef(false)
  const close = useLatest(() => {
    // A click in the confirm is outside the picker, and so is its Escape: the confirm answers alone.
    if (!pressedOverConfirm.current && !currentConfirm()) onClose()
  })
  // The sheet's Modal is its own layer.
  const isTop = useIsTopLayer(open && !sheet)

  useEffect(() => {
    if (!open) return
    const pointer = () => {
      pressedOverConfirm.current = !!currentConfirm()
    }
    const key = (e: KeyboardEvent) => {
      pressedOverConfirm.current = false
      if (sheet || e.key !== "Escape" || !isTop() || inScratchpad(e.target)) return
      // A Modal around the picker listens further out, and must not close with it.
      e.stopPropagation()
      close.current()
    }
    const down = (e: MouseEvent) => {
      const at = e.target as Node
      if (sheet || content.current?.contains(at) || button.current?.contains(at)) return
      close.current()
    }
    document.addEventListener("pointerdown", pointer, true)
    document.addEventListener("keydown", key)
    document.addEventListener("mousedown", down)
    return () => {
      document.removeEventListener("pointerdown", pointer, true)
      document.removeEventListener("keydown", key)
      document.removeEventListener("mousedown", down)
    }
  }, [open, sheet, isTop])

  if (sheet) {
    if (!open) return null
    return (
      <Modal
        label={TITLE}
        onClose={() => close.current()}
        bg="transparent"
        borderWidth="0"
        p="0"
        gap="2"
        w="full"
        maxW="320px"
      >
        {children}
      </Modal>
    )
  }
  return (
    <Popover.Root
      open={open}
      // Only the trigger reaches this: Escape and outside presses are ours, and a focus move
      // the app causes closes nothing.
      onOpenChange={(e) => (e.open ? onOpen?.() : close.current())}
      closeOnEscape={false}
      onEscapeKeyDown={holdScratchpadEscape}
      closeOnInteractOutside={false}
      positioning={positioning}
      // The picker places its own focus (the body on a phone); keep it where it landed.
      initialFocusEl={() => {
        const at = document.activeElement as HTMLElement | null
        return content.current?.contains(at) ? at : null
      }}
      finalFocusEl={finalFocus}
      lazyMount
      unmountOnExit
    >
      {trigger && (
        <Popover.Trigger asChild ref={button}>
          {trigger}
        </Popover.Trigger>
      )}
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            ref={content}
            role="dialog"
            aria-label={TITLE}
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="box"
            boxShadow="lg"
            color="text"
            w="min(300px, calc(100vw - 16px))"
            display="flex"
            flexDirection="column"
            p="0"
            css={{ "--popover-bg": "colors.surface.raised" }}
            {...contentProps}
          >
            {children}
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  )
}
