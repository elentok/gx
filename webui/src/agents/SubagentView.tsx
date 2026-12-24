import { Box, Flex } from "@chakra-ui/react"
import { useConnectionContext, useConnectionState } from "../connection"
import type { SessionInfo } from "../generated/server"
import { useClaimHeader } from "../page/useClaimHeader"
import { MascotToggle } from "../page/shell/MascotToggle"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { SubagentMissing, SubagentPage } from "./SubagentPage"
import { useSubagentWatch, type PostSubagentWatch } from "./subagentWatch"
import { useSubagentChat, type FetchSubagentChat } from "./useSubagentChat"

/** The route's body for `/agents/<session>/subagents/<call id>`: fetch, watch while open, show. */
export function SubagentView({
  session,
  callId,
  fetchSubagentChat,
  postWatch,
}: {
  session: SessionInfo
  callId: string
  fetchSubagentChat?: FetchSubagentChat
  postWatch?: PostSubagentWatch
}) {
  // Keep the sidebar toggle inside the height the Agents page reserves for this view.
  useClaimHeader()
  const conn = useConnectionContext()
  const { streams } = useConnectionState(conn)
  const { detail, notFound, message } = useSubagentChat(session.id, callId, conn, fetchSubagentChat)
  useSubagentWatch(conn, session.id, callId, streams, postWatch)
  return (
    <Flex h="100%" direction="column" overflowY="auto">
      <Box px="4" pt="2" flexShrink="0" _empty={{ display: "none" }}>
        <MascotToggle />
      </Box>
      {detail ? (
        <SubagentPage session={session} chat={detail} />
      ) : notFound ? (
        <SubagentMissing sessionId={session.id} message={message} />
      ) : (
        <FullScreenLoader label="Loading subagent" />
      )}
    </Flex>
  )
}
