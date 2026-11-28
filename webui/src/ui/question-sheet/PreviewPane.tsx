import { Box, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"

/** A preview question's options beside the preview of one of them; under them on a phone. */
export function PreviewLayout({ preview, children }: { preview?: string; children: ReactNode }) {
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
          <Box
            as="pre"
            // Focusable, so the keyboard can scroll a long preview.
            tabIndex={0}
            m="0"
            px="3"
            py="2"
            maxH={{ base: "180px", sm: "260px" }}
            overflow="auto"
            fontFamily="mono"
            fontSize="xs"
            lineHeight="1.35"
            whiteSpace="pre"
          >
            {preview}
          </Box>
        ) : (
          <Text px="3" py="2" fontSize="sm" color="text.dim">
            No preview for this option.
          </Text>
        )}
      </Box>
    </Box>
  )
}
