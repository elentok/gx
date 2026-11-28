import { Box, Text, type BoxProps } from "@chakra-ui/react"
import { useState, type ReactNode } from "react"
import { LuMaximize2, LuX } from "react-icons/lu"
import { Button } from "../button/Button"
import { Modal } from "../modal/Modal"

/** The drawing itself: never wrapped, so it scrolls both ways inside its own box. */
function Drawing({ children, ...box }: BoxProps) {
  return (
    <Box
      as="pre"
      // Focusable, so the keyboard can scroll a long preview.
      tabIndex={0}
      m="0"
      px="3"
      pb="2"
      overflow="auto"
      // Else a swipe past the edge scrolls the row of questions behind it.
      overscrollBehaviorX="contain"
      fontFamily="mono"
      fontSize="xs"
      lineHeight="1.35"
      whiteSpace="pre"
      {...box}
    >
      {children}
    </Box>
  )
}

/** A preview question's options beside the preview of one of them; under them on a phone. */
export function PreviewLayout({
  name,
  preview,
  missing,
  children,
}: {
  /** Names the shown option in the full-screen view. */
  name: string
  preview?: string
  /** Shown in the pane when the option has no preview. */
  missing: string
  children: ReactNode
}) {
  const [full, setFull] = useState(false)
  return (
    <Box display="flex" flexDirection={{ base: "column", sm: "row" }} gap="2">
      <Box
        data-mock-part="options"
        display="flex"
        flexDirection="column"
        gap="2"
        flex="none"
        w={{ base: "100%", sm: "220px" }}
      >
        {children}
      </Box>
      <Box
        data-mock-part="pane"
        role="region"
        aria-label="Option preview"
        flex="1"
        // As tall as its drawing, not as the option list.
        alignSelf={{ base: "stretch", sm: "flex-start" }}
        minW="0"
        bg="surface"
        borderRadius="control"
      >
        {preview ? (
          <>
            <Box display="flex" justifyContent="flex-end">
              <Button
                emphasis="ghost"
                tone="muted"
                size="sm"
                aria-label="Show the preview full screen"
                onClick={() => setFull(true)}
              >
                <LuMaximize2 aria-hidden />
              </Button>
            </Box>
            <Drawing maxH={{ base: "180px", sm: "260px" }}>{preview}</Drawing>
          </>
        ) : (
          <Text px="3" py="2" fontSize="sm" color="text.dim">
            {missing}
          </Text>
        )}
      </Box>
      {full && preview && (
        <Modal
          label={name}
          onClose={() => setFull(false)}
          bg="surface.raised"
          borderWidth="0"
          p="0"
          gap="0"
          w="full"
          h="full"
          // React bubbles keys out of the portal to the question sheet; Escape must still reach the Modal.
          onKeyDown={(e) => e.key !== "Escape" && e.stopPropagation()}
        >
          <Box data-mock-part="header" display="flex" alignItems="center" gap="2" px="3" py="2">
            <Text flex="1" minW="0" fontWeight="600">
              {name}
            </Text>
            <Button
              emphasis="ghost"
              tone="muted"
              size="sm"
              aria-label="Close"
              onClick={() => setFull(false)}
            >
              <LuX aria-hidden />
            </Button>
          </Box>
          <Drawing data-mock-part="body" flex="1" minH="0">
            {preview}
          </Drawing>
        </Modal>
      )}
    </Box>
  )
}
