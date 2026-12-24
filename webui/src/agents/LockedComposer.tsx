import { Box, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { LuLock } from "react-icons/lu"
import { ComposerMenu } from "../page/design/ComposerMenu"
import { FooterLine } from "../page/design/FooterLine"
import type { SessionInfo } from "../generated/server"
import { Button } from "../ui/button/Button"
import { HeaderBand } from "../ui/expandable-text/PromptBox"

/** The mock's locked card body: the dimmed header band, then one line in place of the text box. */
function LockedBody({
  session,
  actions,
  children,
}: {
  session: SessionInfo
  actions?: ReactNode
  children: ReactNode
}) {
  return (
    <>
      <Box opacity={0.75}>
        <HeaderBand>
          {/* The header keeps the model button so a locked Design can still open the switcher. */}
          <FooterLine session={session} actions={actions} />
        </HeaderBand>
      </Box>
      <Box display="flex" alignItems="center" gap="10px" p="14px" fontSize="sm">
        {children}
      </Box>
    </>
  )
}

/** Stands in for the message box of a gx-driven agent until a person turns it on. */
export function LockedComposer({
  session,
  onUnlock,
  history,
}: {
  session: SessionInfo
  onUnlock: () => void
  history?: () => void
}) {
  return (
    <Box data-mock-part="locked-composer" display="contents">
      <LockedBody session={session} actions={<ComposerMenu history={history} />}>
        <Box flex="1" minW="0" display="flex" alignItems="center" gap="2" color="text.dim">
          <Box flexShrink="0" aria-hidden="true">
            <LuLock size={16} />
          </Box>
          <Text>gx is driving this session. Turn on to type here.</Text>
        </Box>
        <Button
          emphasis="secondary"
          h="40px"
          px="12px"
          flexShrink="0"
          aria-label="Turn on composer"
          onClick={onUnlock}
        >
          Turn on
        </Button>
      </LockedBody>
    </Box>
  )
}

/** Stands in for the message box of a crashed session: the banner above holds Restore, so this only says why. */
export function CrashedComposer({ session }: { session: SessionInfo }) {
  return (
    <Box data-mock-part="locked-composer" display="contents">
      <LockedBody session={session}>
        <Text flex="1" color="text.dim">
          Messages are off until the session is restored.
        </Text>
      </LockedBody>
    </Box>
  )
}
