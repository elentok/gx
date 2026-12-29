import type { ReactNode, Ref } from "react"
import { NO_SIDEBAR_SWIPE_ATTR } from "../shell/useSidebarSwipe"
import { Modal } from "../ui/modal/Modal"
import { useVisualViewportHeight } from "../ui/modal/useVisualViewportHeight"
import { SCRATCHPAD_ATTR } from "./mark"
import { TitleBar } from "./TitleBar"

/** The full screen form for a phone: a modal layer that stays above the on-screen keyboard. */
export function ScratchpadSheet({
  root,
  layer,
  onClose,
  actions,
  children,
}: {
  root: Ref<HTMLDivElement>
  layer: Ref<() => boolean>
  onClose: () => void
  actions: ReactNode
  children: ReactNode
}) {
  const { overlay } = useVisualViewportHeight()
  return (
    <Modal
      label="Scratchpad"
      onClose={onClose}
      closeOnEscape={false}
      closeOnBackdrop={false}
      ref={root}
      layerRef={layer}
      backdrop={{ ...overlay, p: "0" }}
      data-mock-part="scratchpad"
      {...{ [NO_SIDEBAR_SWIPE_ATTR]: "", [SCRATCHPAD_ATTR]: "" }}
      w="full"
      h="full"
      p="0"
      gap="normal"
      borderWidth="0"
      borderRadius="0"
      bg="surface.raised"
      overflow="hidden"
    >
      <TitleBar actions={actions} />
      {children}
    </Modal>
  )
}
