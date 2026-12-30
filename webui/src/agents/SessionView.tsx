import { Box, Link } from "@chakra-ui/react"
import { useNavigate } from "react-router"
import { placementOf, useSnapshotField } from "../connection"
import { StarMark } from "../ui/Star"
import type { FetchChat } from "../design/chat"
import type { FetchScreen } from "../design/screen"
import { designOf } from "../design/view"
import type { SessionInfo } from "../generated/server"
import { designHref } from "../hrefs"
import { useDevice, useWide } from "../useWide"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import { BackLinkLine } from "../page/initiatives/BackLinkLine"
import { PageHeader } from "../page/PageHeader"
import { ChatBody, type ChatHeaderParts } from "./ChatBody"
import { tildePath } from "./homePath"
import { stateLabel } from "./rules"
import { StatusMark } from "./SessionGlyphs"
import { SessionActions } from "./SessionActions"

function DesignLink({ map, ml }: { map: string; ml?: string }) {
  return (
    <Link fontSize="sm" ml={ml} color="tone.running.fg" href={designHref(map)}>
      Open design page →
    </Link>
  )
}

function SessionHeader({
  session: s,
  promote,
  links,
  progress,
}: { session: SessionInfo } & ChatHeaderParts) {
  const navigate = useNavigate()
  const starred = useSnapshotField((snap) => placementOf(snap, s.id)?.starred)
  const actions = (
    <SessionActions session={s} onRemoved={() => navigate("/agents")} promote={promote} />
  )
  const home = useSnapshotField((snap) => snap.home)
  const map = designOf(s)
  const wide = useWide()
  // With the keyboard up the header would take the height the chat needs; it returns when the keyboard closes.
  const keyboardOpen = useKeyboardOpen()
  const device = useDevice()
  const compact = keyboardOpen && device !== "desktop"
  const parts = ["Chat", s.project, ...(wide ? [] : [stateLabel(s)]), tildePath(s.dir, home)]
  const subtitle = (s.ticket ? [...parts, s.ticket] : parts).join(" · ")
  return (
    <Box as="header" data-mock-part="page-header" display={compact ? "none" : undefined}>
      <PageHeader
        title={s.name || s.id}
        inline={starred ? <StarMark /> : undefined}
        subtitle={
          <>
            {subtitle}
            <BackLinkLine link={s} />
          </>
        }
        wrapSubtitle
        separator
        actions={
          <>
            <StatusMark session={s} />
            {map && <DesignLink map={map} />}
            {links}
            {progress}
            {actions}
          </>
        }
      />
    </Box>
  )
}

/** The main column for a selected session: its header, chat and composer. */
export function SessionView({
  session,
  fetchChat,
  fetchScreen,
}: {
  session: SessionInfo
  fetchChat?: FetchChat
  fetchScreen?: FetchScreen
}) {
  return (
    <ChatBody
      session={session}
      fetchChat={fetchChat}
      fetchScreen={fetchScreen}
      header={(parts) => <SessionHeader session={session} {...parts} />}
    />
  )
}
