import { Box, Text } from "@chakra-ui/react"
import { LuLock } from "react-icons/lu"
import { FooterLine } from "../design/FooterLine"
import type { SessionInfo } from "../generated/server"
import { Button } from "../ui/button/Button"

/** Stands in for the message box of a gx-driven agent until a person turns it on. */
export function LockedComposer({
  session,
  onUnlock,
}: {
  session: SessionInfo
  onUnlock: () => void
}) {
  return (
    <Box
      display="flex"
      flexDirection="column"
      gap="2"
      p="3"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
    >
      <Box display="flex" alignItems="center" gap="3">
        <Box color="text.dim" flexShrink="0" aria-hidden="true">
          <LuLock size={18} />
        </Box>
        <Box flex="1" minW="0">
          <Text fontWeight="700">Composer off</Text>
          <Text fontSize="sm" color="text.dim">
            gx is driving
          </Text>
        </Box>
        <Button
          emphasis="secondary"
          size="sm"
          flexShrink="0"
          aria-label="Turn on composer"
          onClick={onUnlock}
        >
          Turn on
        </Button>
      </Box>
      <Box borderTopWidth="1px" borderColor="hairline" pt="2">
        <FooterLine session={session} />
      </Box>
    </Box>
  )
}

/** Stands in for the message box of a crashed session: the banner above holds Restore, so this only says why. */
export function CrashedComposer({ session }: { session: SessionInfo }) {
  return (
    <Box
      data-mock-part="locked-composer"
      display="flex"
      flexDirection="column"
      gap="2"
      p="3"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="box"
    >
      <FooterLine session={session} />
      <Box display="flex" alignItems="center" gap="3" color="text.dim">
        <Box flexShrink="0" aria-hidden="true">
          <LuLock size={18} />
        </Box>
        <Text fontSize="sm">Messages are off until the session is restored.</Text>
      </Box>
    </Box>
  )
}
