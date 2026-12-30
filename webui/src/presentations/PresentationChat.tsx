import { Box, Spinner, Text } from "@chakra-ui/react"
import { useRef } from "react"
import { LuPanelRightClose } from "react-icons/lu"
import { ChatBody, type ChatHeaderParts, type SlideTabs } from "../agents/ChatBody"
import { EscStopContext } from "../page/design/StopControl"
import { ViewSwitch } from "../page/stepped/ViewSwitch"
import { SessionActions } from "../agents/SessionActions"
import { StatusMark } from "../agents/SessionGlyphs"
import { useConnectionContext, useConnectionState } from "../connection"
import { hasChat, type FetchChat } from "../design/chat"
import { useChatOnScreen, useFocusReport } from "../design/focus"
import type { FetchScreen } from "../design/screen"
import type { SessionInfo, SlideContext } from "../generated/server"
import { Button } from "../ui/button/Button"
import { useTakeFocus, type TakeFocus } from "./useTakeFocus"

function Header({
  session,
  links,
  promote,
  onHide,
  onRemoved,
}: { session: SessionInfo; onHide: () => void; onRemoved: () => void } & Pick<
  ChatHeaderParts,
  "links" | "promote"
>) {
  return (
    <Box data-testid="presentation-chat-header" display="flex" alignItems="center" gap="2" pb="2">
      <StatusMark session={session} />
      <Text flex="1" minW="0" truncate fontWeight="semibold">
        {session.name || session.id}
      </Text>
      {links}
      {/* No navigation: the page sees the chat leave the session list and asks the server again. */}
      <SessionActions session={session} promote={promote} onRemoved={onRemoved} />
      <Button
        emphasis="ghost"
        tone="muted"
        size="sm"
        aria-label="Hide chat"
        title="Hide chat"
        onClick={onHide}
      >
        <LuPanelRightClose />
      </Button>
    </Box>
  )
}

/** The tab row and the Slides view where no chat body draws them: a loading chat and a draft. */
export function BareTabs({ tabs }: { tabs: SlideTabs }) {
  return (
    <>
      <ViewSwitch
        view={tabs.on ? "slides" : "chat"}
        onView={(next) => tabs.onChange(next === "slides")}
        withStatus={false}
        slides
      />
      {tabs.on && tabs.content}
    </>
  )
}

/** The chat beside the slides. Mounted only while it is shown, so a hidden chat is not reported as looked at. */
export function PresentationChat({
  session,
  covered,
  onHide,
  fetchChat,
  fetchScreen,
  slide,
  takeFocus,
  onNewChat,
  onRemoved,
  tabs,
}: {
  /** Set below the desktop width, where the chat is a tab beside the slides. */
  tabs?: SlideTabs
  /** Puts the draft in this chat's place, for an ended or crashed chat. */
  onNewChat: () => void
  /** The person removed this chat from its menu. */
  onRemoved: () => void
  takeFocus?: TakeFocus
  /** The slide on screen; absent in a presentation with none. */
  slide?: SlideContext
  /** Absent until the session list arrives. */
  session?: SessionInfo
  /** Something hides the column, such as full screen. */
  covered: boolean
  onHide: () => void
  fetchChat?: FetchChat
  fetchScreen?: FetchScreen
}) {
  const conn = useConnectionContext()
  const { streams } = useConnectionState(conn)
  const lookedAt = covered ? undefined : session
  useFocusReport(conn, lookedAt?.id, streams, hasChat(lookedAt?.harness))
  useChatOnScreen(lookedAt?.id)
  const column = useRef<HTMLDivElement>(null)
  useTakeFocus(takeFocus, column, session?.id, !!tabs?.on)
  return (
    <ChatColumn ref={column} tabbed={!!tabs}>
      {session ? (
        // Only the column beside the slides asks to stop: a tab is below the desktop width.
        <EscStopContext.Provider value={!tabs}>
          <ChatBody
            key={session.id}
            session={session}
            fetchChat={fetchChat}
            fetchScreen={fetchScreen}
            condensed
            loadsBare
            slide={slide}
            onNewChat={onNewChat}
            onRestart={async () => {
              onNewChat()
              return {}
            }}
            tabs={tabs}
            header={({ links, promote, row }) =>
              row ? (
                row(
                  <Box display="flex" alignItems="center">
                    {links}
                    <SessionActions session={session} promote={promote} onRemoved={onRemoved} />
                  </Box>,
                )
              ) : (
                <Header
                  session={session}
                  links={links}
                  promote={promote}
                  onHide={onHide}
                  onRemoved={onRemoved}
                />
              )
            }
          />
        </EscStopContext.Provider>
      ) : (
        <>
          {tabs && <BareTabs tabs={tabs} />}
          {!tabs?.on && (
            <Box
              flex="1"
              display="flex"
              alignItems="center"
              justifyContent="center"
              role="progressbar"
              aria-label="Loading chat"
            >
              <Spinner size="xl" borderWidth="3px" color="tone.muted.fg" />
            </Box>
          )}
        </>
      )}
    </ChatColumn>
  )
}

/** The column beside the slides, for a chat or its draft. With tabs it is the whole width under the header. */
export function ChatColumn({
  ref,
  tabbed,
  children,
}: {
  ref?: React.Ref<HTMLDivElement>
  tabbed?: boolean
  children: React.ReactNode
}) {
  return (
    <Box
      ref={ref}
      data-mock-part="chat-column"
      data-chat-column
      display="flex"
      flexDirection="column"
      minH="0"
      {...(tabbed
        ? { flex: "1", minW: "0", pt: "2" }
        : {
            flex: "none",
            w: "420px",
            borderInlineStartWidth: "1px",
            borderColor: "hairline",
            pl: "4",
            pt: "3",
          })}
    >
      {children}
    </Box>
  )
}
