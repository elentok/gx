import { Box, Text, type BoxProps } from "@chakra-ui/react"
import type { ReactNode } from "react"

interface TitleBarProps extends BoxProps {
  /** Laid over the title, as the floating window's move button is. */
  handle?: ReactNode
  actions: ReactNode
}

export function TitleBar({ handle, actions, ...box }: TitleBarProps) {
  return (
    <Box
      data-mock-part="scratch-titlebar"
      display="flex"
      alignItems="center"
      gap="2"
      pl="3"
      pr="1"
      py="1"
      borderBottomWidth="1px"
      borderColor="border"
      bg="surface"
      {...box}
    >
      <Box flex="1" alignSelf="stretch" position="relative" display="flex" alignItems="center">
        <Text fontSize="13px" fontWeight="700" color="text">
          Scratchpad
        </Text>
        {handle}
      </Box>
      {actions}
    </Box>
  )
}
