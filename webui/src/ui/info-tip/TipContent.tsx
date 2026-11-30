import { Portal, Tooltip } from "@chakra-ui/react"
import type { ReactNode } from "react"

/** The portalled bubble of every tooltip. The `Tooltip.Root` around it owns when it opens. */
export function TipContent({ children }: { children: ReactNode }) {
  return (
    <Portal>
      <Tooltip.Positioner>
        <Tooltip.Content
          bg="surface.raised"
          color="text"
          borderWidth="1px"
          borderColor="border"
          borderRadius="box"
          px="2"
          py="1"
          fontSize="xs"
          maxW="64"
        >
          {children}
        </Tooltip.Content>
      </Tooltip.Positioner>
    </Portal>
  )
}
