import { Box, Text } from "@chakra-ui/react"
import { postDismissNotice } from "../design/open"
import {
  SessionNoticeCodexAppLost,
  SessionNoticeNoComposerMarker,
  SessionNoticeUntrustedRead,
  type SessionInfo,
} from "../generated/server"
import { Button } from "../ui/button/Button"
import { refusalText, useWrite } from "../useWrite"

/** One fixed text per kind. A kind the web UI does not know yet shows nothing. */
export const noticeText: Record<string, string> = {
  [SessionNoticeUntrustedRead]:
    "gx typed while the terminal was still redrawing after a resize. Check that the prompt landed as you meant it.",
  [SessionNoticeNoComposerMarker]:
    "The first prompt was sent without seeing the agent's input box. If it looks wrong, see the screen.",
  [SessionNoticeCodexAppLost]:
    "Codex App Server exited. If Codex was working, the turn may be incomplete.",
}

/** The session's non-blocking terminal issues. Dismiss removes one on the server, so the session data alone decides what shows. */
export function SessionNotices({
  session,
  onScreen,
}: {
  session: SessionInfo
  onScreen: () => void
}) {
  const { run, pending, refusal, error } = useWrite({ toastRefusal: false })
  const problem = refusal ? refusalText(refusal) : error
  const shown = (session.notices ?? []).filter((k) => noticeText[k])
  if (shown.length === 0) return null
  return (
    <Box display="flex" flexDirection="column" gap="3" flex="none">
      {shown.map((kind) => (
        <Box key={kind} role="status" display="flex" alignItems="center" gap="2">
          <Text fontSize="sm" color="fg.muted" flex="1">
            {noticeText[kind]}
          </Text>
          {kind === SessionNoticeNoComposerMarker && (
            <Button emphasis="ghost" tone="muted" onClick={onScreen}>
              Show screen
            </Button>
          )}
          <Button
            emphasis="ghost"
            tone="muted"
            disabled={pending}
            onClick={() => run(() => postDismissNotice({ id: session.id, kind }))}
          >
            Dismiss
          </Button>
        </Box>
      ))}
      {problem && <Text role="alert">{problem}</Text>}
    </Box>
  )
}
