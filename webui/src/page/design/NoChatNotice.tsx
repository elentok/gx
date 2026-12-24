import { Box, Text } from "@chakra-ui/react"
import { useState } from "react"
import type { SessionInfo } from "../../generated/server"
import { Button } from "../../ui/button/Button"
import type { FetchScreen } from "../../design/screen"
import { ScreenModal } from "./ScreenModal"

/** A session with no chat has no transcript, so its screen is the only thing to read. */
export function NoChatNotice({
  text,
  session,
  fetchScreen,
}: {
  text: string
  session: SessionInfo
  fetchScreen?: FetchScreen
}) {
  const [screen, setScreen] = useState(false)
  return (
    <Box
      display="flex"
      alignItems="center"
      justifyContent="space-between"
      gap="3"
      flexWrap="wrap"
      borderWidth="1px"
      borderRadius="box"
      px="3"
      py="2"
    >
      <Text color="text.muted" fontSize="sm">
        {text}
      </Text>
      <Button emphasis="secondary" onClick={() => setScreen(true)}>
        Show screen
      </Button>
      {screen && (
        <ScreenModal
          target={session.id}
          fetcher={fetchScreen}
          session={session}
          onClose={() => setScreen(false)}
        />
      )}
    </Box>
  )
}
