import { Box, Popover, Portal, Text } from "@chakra-ui/react"
import { useRef, type RefObject } from "react"
import { Button } from "../ui/button/Button"

// Interrupt asks first: a small confirm anchored on the button, so a stray click can't end the agent's turn.
export function InterruptPopover({
  open,
  disabled,
  anchorRef,
  onConfirm,
  onClose,
  initialFocus = "cancel",
}: {
  open: boolean
  disabled: boolean
  /** The Interrupt button the popover anchors on. */
  anchorRef: RefObject<HTMLElement | null>
  onConfirm: () => void
  onClose: () => void
  /** Which button takes focus on open: Cancel for a click, Interrupt for the Esc key. */
  initialFocus?: "cancel" | "confirm"
}) {
  const cancel = useRef<HTMLButtonElement>(null)
  const confirm = useRef<HTMLButtonElement>(null)
  return (
    <Popover.Root
      open={open}
      onOpenChange={(e) => !e.open && onClose()}
      initialFocusEl={() => (initialFocus === "confirm" ? confirm.current : cancel.current)}
      finalFocusEl={() => anchorRef.current}
      // Interrupt is not "outside": its own click toggles, so a second click can't reopen what the first closed.
      persistentElements={[() => anchorRef.current]}
      positioning={{
        placement: "top-end",
        gutter: 10,
        getAnchorRect: () => anchorRef.current?.getBoundingClientRect() ?? null,
      }}
      lazyMount
      unmountOnExit
    >
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            role="alertdialog"
            aria-label="Stop the agent?"
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="14px"
            boxShadow="lg"
            color="text"
            w="min(320px, calc(100vw - 32px))"
            css={{ "--popover-bg": "colors.surface.raised" }}
          >
            <Popover.Arrow>
              <Popover.ArrowTip borderColor="border" />
            </Popover.Arrow>
            {/* The mock's .pop: 10px padding, the text, then the buttons with no divider. */}
            <Box px="10px" pt="10px">
              <Text fontWeight="600" fontSize="md" mb="1">
                Stop the agent?
              </Text>
              <Text fontSize="sm" color="text.dim" mb="10px">
                It stops the current work. Your queued messages stay.
              </Text>
            </Box>
            <Box px="10px" pb="10px" display="flex" justifyContent="flex-end" gap="2">
              <Button ref={cancel} h="36px" px="14px" emphasis="secondary" onClick={onClose}>
                Keep working
              </Button>
              <Button
                ref={confirm}
                h="36px"
                px="14px"
                tone="paused"
                disabled={disabled}
                onClick={onConfirm}
              >
                Stop
              </Button>
            </Box>
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  )
}
