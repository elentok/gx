import { Box, Flex } from "@chakra-ui/react"
import { LuX } from "react-icons/lu"

import { Button } from "../../ui/button/Button"

/** The boxed red line under a refused send, with Retry, or over the row for failed images. Leave `onRetry` out when no tracked send can run again. */
export function RefusalLine({
  text,
  onRetry,
  retryDisabled,
  icon = true,
}: {
  /** The refused-send line leads with an ✕; the image-failure line has none. */
  icon?: boolean
  text: string
  onRetry?: () => void
  retryDisabled?: boolean
}) {
  return (
    <Flex
      role="alert"
      align="center"
      gap="2"
      mx="12px"
      mt="6px"
      px="10px"
      py="8px"
      borderRadius="control"
      fontSize="sm"
      color="tone.paused.fg"
      bg="color-mix(in srgb, var(--chakra-colors-tone-paused-fg) 10%, transparent)"
    >
      {icon && <LuX size={16} aria-hidden="true" />}
      <Box as="span" flex="1">
        {text}
      </Box>
      {onRetry && (
        <Button
          emphasis="ghost"
          h="32px"
          px="10px"
          borderRadius="control"
          border="1px solid currentColor"
          disabled={retryDisabled}
          onClick={onRetry}
        >
          Retry
        </Button>
      )}
    </Flex>
  )
}
