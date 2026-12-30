import { Box, chakra, Text } from "@chakra-ui/react"
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react"
import {
  LuChevronLeft,
  LuChevronRight,
  LuMaximize,
  LuMessageSquare,
  LuMinimize,
} from "react-icons/lu"
import { useParams, useSearchParams } from "react-router"
import { RESYNC_EVENT, useConnectionContext, useConnectionState } from "../connection"
import type { FetchChat } from "../design/chat"
import type { FetchScreen } from "../design/screen"
import { formatAge } from "../epics/cardTime"
import { EventPresentationChanged, type Presentation } from "../generated/presentationlist"
import type { SessionInfo } from "../generated/server"
import { useLatest } from "../hooks"
import { presentationHref, PRESENTATIONS_HREF, routePath } from "../hrefs"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { useKeyboardOpen } from "../page/useKeyboardOpen"
import { isTextTarget } from "../shell/keys"
import { SubagentOriginContext } from "../subagentOrigin"
import { Button } from "../ui/button/Button"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { hasLayer, useIsTopLayer } from "../ui/modal/layers"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { useDevice } from "../useWide"
import { FullScreenOverlay } from "./FullScreenOverlay"
import { PresentationChat } from "./PresentationChat"
import {
  PresentationDraft,
  useDraftStart,
  useDraftText,
  type DraftCalls,
} from "./PresentationDraft"
import {
  fetchPresentation as fetchFromServer,
  imageUrl,
  type FetchPresentation,
} from "./presentations"
import { Slide } from "./Slide"
import { useFollowedIndex, useGoodSlides, useUnseenChange } from "./slideTracking"
import { useFullScreen } from "./useFullScreen"
import { useKeptChat } from "./useKeptChat"
import { useSlideSwipe } from "./useSlideSwipe"
import type { TakeFocus } from "./useTakeFocus"

// Menus and popovers are not in the `hasLayer` stack.
const OPEN_POPUP = '[role="menu"][data-state="open"], [role="dialog"][data-state="open"]'

/** The index of the slide `?n=` names: the first for a bad value, the last for one past the end. */
function slideIndex(n: string | null, count: number): number {
  if (!n || !/^\d+$/.test(n)) return 0
  return Math.max(Math.min(Number(n), count), 1) - 1
}

/**
 * Refetches when this presentation changes. Not `useFetched`'s `conn`, which also refetches on events
 * this page must ignore.
 */
function useRefetchOnChange(address: string, refetch: () => void) {
  const conn = useConnectionContext()
  useEffect(() => {
    const off = conn.onEvent((changed, type) => {
      const mine = type === EventPresentationChanged && (!changed || changed === address)
      if (mine || type === RESYNC_EVENT) refetch()
    })
    // Events sent while the stream was down never reach `onEvent`, so a reopened stream refetches.
    let streams = conn.getState().streams
    const offState = conn.subscribe(() => {
      const next = conn.getState().streams
      if (streams > 0 && next > streams) refetch()
      streams = next
    })
    return () => {
      off()
      offState()
    }
  }, [conn, address, refetch])
}

type ChatFetchers = { fetchChat?: FetchChat; fetchScreen?: FetchScreen }

export function PresentationPage({
  fetchPresentation = fetchFromServer,
  fetchChat,
  fetchScreen,
  create,
  fetchTrees,
  fetchDefaults,
  fetchCommands,
}: { fetchPresentation?: FetchPresentation } & ChatFetchers & DraftCalls) {
  const address = useParams().address ?? ""
  const { data, failed, source, retry } = useFetched(
    "presentation",
    () => fetchPresentation(address),
    undefined,
    { id: address },
  )
  useRefetchOnChange(address, retry)
  useFetchedReady({ failed, source }, data === "not found")
  const shown = data && data !== "not found" ? data : null
  const desktop = useDevice() === "desktop"
  const conn = useConnectionContext()
  const { snapshot, liveSnapshot } = useConnectionState(conn)
  const [text, setText] = useDraftText(address)
  const { chatId, gone, started, drop } = useKeptChat(
    address,
    source === "network" ? (shown?.chat_id ?? "") : "",
    liveSnapshot ? snapshot?.sessions : undefined,
    retry,
    shown,
    !!text.trim(),
  )
  const session = snapshot?.sessions?.find((s) => s.id === chatId)
  // Unset until the person opens or hides the column: a chat then shows and a draft does not.
  const [column, setColumn] = useState<{ address: string; open: boolean }>()
  const open = column?.address === address ? column.open : undefined
  const newChat = () => {
    drop()
    setColumn({ address, open: true })
  }
  // A removed chat leaves its column open, for the previous chat or the draft.
  if (gone && open === undefined) setColumn({ address, open: true })
  // While the server is asked again for a removed chat, the column shows its loading state.
  const chat =
    shown && chatId
      ? {
          chatId,
          session: gone ? undefined : session,
          fetchChat,
          fetchScreen,
          onNewChat: newChat,
        }
      : undefined
  const canDraft = !!shown && source === "network" && !chatId
  const start = useDraftStart({
    address,
    project: shown?.project ?? "",
    open: canDraft && !!open,
    onStarted: (chat) => {
      setText("")
      started(chat)
    },
    create,
    fetchTrees,
    fetchDefaults,
  })
  const draft = canDraft
    ? {
        ...start,
        project: shown.project,
        text,
        onText: setText,
        fetchTrees,
        fetchDefaults,
        fetchCommands,
      }
    : undefined
  // Below the desktop width a draft takes room only once opened; until then the page is the slide's.
  const fill = !!chat || (!!draft && (desktop || !!open))

  return (
    <DetailPage title={{ kind: "Presentations", name: shown?.title }} fill={fill}>
      {shown ? (
        // Keyed: another presentation is a page change, which leaves full screen.
        <View
          key={address}
          presentation={shown}
          live={source === "network"}
          chat={chat}
          draft={draft}
          open={open}
          onOpen={(open) => setColumn({ address, open })}
        />
      ) : data === "not found" ? (
        <NoSlide title="This presentation does not exist.">
          <BackLink />
        </NoSlide>
      ) : failed ? (
        <NoSlide title="Could not load the presentation">
          <Button emphasis="ghost" onClick={retry}>
            Retry
          </Button>
        </NoSlide>
      ) : (
        <>
          <PageHeader title="Presentation" />
          <FullScreenLoader label="Loading presentation" />
        </>
      )}
    </DetailPage>
  )
}

function BackLink({ ref }: { ref?: React.Ref<HTMLAnchorElement> }) {
  return (
    <chakra.a ref={ref} href={PRESENTATIONS_HREF} color="tone.done.fg">
      Back to Presentations
    </chakra.a>
  )
}

/** Says why there is no slide to show. */
function NoSlide({
  part = "missing",
  title,
  children,
}: {
  part?: string
  title: string
  children: React.ReactNode
}) {
  return (
    <Box data-mock-part={part} mt="6">
      <EmptyState title={title}>{children}</EmptyState>
    </Box>
  )
}

function View({
  presentation,
  live: answerLive,
  chat,
  draft,
  open,
  onOpen,
}: {
  presentation: Presentation
  /** The server's answer, not the cached one. */
  live: boolean
  /** Absent when the page has no chat to show beside the slides, hidden or not. */
  chat?: ChatFetchers & { chatId: string; session?: SessionInfo; onNewChat: () => void }
  /** Absent when the page offers no new chat. */
  draft?: Omit<
    React.ComponentProps<typeof PresentationDraft>,
    "boxRef" | "takeFocus" | "onSend" | "onHide"
  > & { send: ReturnType<typeof useDraftStart>["send"] }
  /** The person's choice for the column; unset until they make one. */
  open?: boolean
  onOpen: (open: boolean) => void
}) {
  const { address, project, updated_at, reason } = presentation
  const { broken, title, slides, live } = useGoodSlides(presentation, answerLive)
  const desktop = useDevice() === "desktop"
  // A column that can be opened keeps the two-column shape while closed, so the slide does not jump.
  // Below the desktop width an unopened draft is only the "Chat" button.
  const split = !!chat || (!!draft && (desktop || !!open))
  const tabbed = !desktop && split
  const [slidesTab, setSlidesTab] = useState(true)
  const slidesOn = tabbed && slidesTab
  // Tabs have no way to hide the chat, so a column hidden on a desktop shows again in them.
  const columnShown = tabbed || (open ?? !!chat)
  const takeFocus: TakeFocus = useRef(null)
  const openColumn = () => {
    // A new draft opens on "Chat"; a chat's tabs open on "Slides".
    if (draft) setSlidesTab(false)
    takeFocus.current = {}
    onOpen(true)
  }
  // A removed chat may leave the session list before this is called, so it renders to serve the wish.
  const [, setRemoved] = useState<string>()
  const focusAfter = (leaving: string) => {
    takeFocus.current = { leaving }
    setRemoved(leaving)
  }
  const chatButton = useRef<HTMLButtonElement>(null)
  useLayoutEffect(() => {
    if (open === false) chatButton.current?.focus()
  }, [open])
  const [params, setParams] = useSearchParams()
  const count = slides.length
  const index = useFollowedIndex(slides, slideIndex(params.get("n"), count), (to) => {
    if (params.get("n") !== String(to + 1)) showSlide(to)
  })
  const first = index === 0
  const last = index === count - 1
  const previousButton = useRef<HTMLButtonElement>(null)
  const nextButton = useRef<HTMLButtonElement>(null)
  const fullButton = useRef<HTMLButtonElement>(null)
  const exitButton = useRef<HTMLButtonElement>(null)
  const { full, enter, leave } = useFullScreen()
  // Full screen is a layer, so no palette or shortcut acts on the app hidden behind it.
  const isTopLayer = useIsTopLayer(full)

  function showSlide(to: number) {
    const next = new URLSearchParams(params)
    next.set("n", String(to + 1))
    setParams(next, { replace: true })
  }
  const go = (to: number) => {
    if (!broken && to >= 0 && to < count) showSlide(to)
  }
  const swipe = useSlideSwipe((step) => go(index + step))

  const onKey = useLatest((e: KeyboardEvent) => {
    if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
    // In full screen the overlay is itself a layer: only one above it takes the keys.
    const covered = full ? !isTopLayer() : hasLayer()
    if (isTextTarget(e.target) || covered || document.querySelector(OPEN_POPUP)) return
    // With tabs the column holds the slides too, so the tab decides there.
    const inChat = tabbed
      ? !slidesTab
      : e.target instanceof Element && !!e.target.closest("[data-chat-column]")
    const step = e.key === "h" || e.key === "ArrowLeft" ? -1 : 0
    const by = e.key === "l" || e.key === "ArrowRight" ? 1 : step
    if (by && !inChat) go(index + by)
    else if (e.key === "Escape" && full) leave()
    else return
    e.preventDefault()
  })
  useEffect(() => {
    const listen = (e: KeyboardEvent) => onKey.current(e)
    window.addEventListener("keydown", listen)
    return () => window.removeEventListener("keydown", listen)
  }, [])

  // A disabled button cannot hold focus.
  useLayoutEffect(() => {
    const active = document.activeElement
    if (first && active === previousButton.current) nextButton.current?.focus()
    if (last && active === nextButton.current) previousButton.current?.focus()
  }, [first, last])

  const onScreen = !broken && (!tabbed || slidesTab)
  const changed = useUnseenChange(slides, live, onScreen ? slides[index]?.id : undefined)
  // The ref is detached before the button leaves the document, while it still has the focus.
  const lostFocus = useRef(false)
  const changedButton = useCallback(
    (el: HTMLButtonElement | null) => () => {
      lostFocus.current = document.activeElement === el
    },
    [],
  )
  useLayoutEffect(() => {
    if (!lostFocus.current) return
    lostFocus.current = false
    const target = last ? previousButton : nextButton
    target.current?.focus()
  })

  const wasFull = useRef(false)
  useLayoutEffect(() => {
    if (full) exitButton.current?.focus()
    else if (wasFull.current) fullButton.current?.focus()
    wasFull.current = full
  }, [full])

  // A broken version ends full screen, and takes the focused control with the slides.
  const slidesHadFocus = useRef(false)
  const slideArea = useCallback(
    (el: HTMLDivElement | null) => () => {
      const active = document.activeElement
      // The full screen overlay is a portal, so the area does not contain it in the document.
      slidesHadFocus.current = !!el?.contains(active) || !!active?.closest("[data-full-screen]")
    },
    [],
  )
  // Read as the draft goes, for the chat that takes its place.
  const draftBox = useCallback((el: HTMLDivElement | null) => {
    return () => {
      if (el?.contains(document.activeElement)) takeFocus.current = {}
    }
  }, [])
  const backLink = useRef<HTMLAnchorElement>(null)
  useLayoutEffect(() => {
    if (!broken) return
    if (full) leave()
    if (!slidesHadFocus.current) return
    slidesHadFocus.current = false
    backLink.current?.focus()
  })

  const slide = broken ? undefined : slides[index]
  const shownSlide = slide && (
    <Slide
      key={index}
      slide={slide}
      presentationTitle={title}
      number={index + 1}
      total={count}
      imageUrl={(name) => imageUrl(address, name)}
    />
  )
  const controls = (
    <Box
      data-mock-part="controls"
      display="flex"
      alignItems="center"
      justifyContent="center"
      gap="3"
    >
      <IconButton
        ref={previousButton}
        label="Previous slide (left or h)"
        disabled={first}
        onClick={() => go(index - 1)}
      >
        <LuChevronLeft />
      </IconButton>
      <Text
        data-testid="slide-counter"
        minW="64px"
        textAlign="center"
        fontVariantNumeric="tabular-nums"
      >
        {index + 1} / {count}
      </Text>
      <IconButton
        ref={nextButton}
        label="Next slide (right or l)"
        disabled={last}
        onClick={() => go(index + 1)}
      >
        <LuChevronRight />
      </IconButton>
      {full ? (
        <IconButton key="exit" ref={exitButton} label="Exit full screen" onClick={leave}>
          <LuMinimize />
        </IconButton>
      ) : (
        <IconButton key="enter" ref={fullButton} label="Full screen" onClick={enter}>
          <LuMaximize />
        </IconButton>
      )}
    </Box>
  )
  const header = (
    // flow-root keeps the header's top margin inside the part, as the mock draws it.
    <Box data-mock-part="presentation-header" display="flow-root">
      <PageHeader
        title={title}
        subtitle={
          <>
            <chakra.a href={PRESENTATIONS_HREF} color="tone.done.fg">
              Presentations
            </chakra.a>
            {` · ${project} · changed ${formatAge(Date.now() - Date.parse(updated_at))} ago`}
          </>
        }
        actions={
          (chat || draft) &&
          !columnShown && (
            <Button ref={chatButton} emphasis="secondary" size="sm" onClick={openColumn}>
              <LuMessageSquare /> Chat
            </Button>
          )
        }
      />
    </Box>
  )
  // The width follows the window's height, so the slide and its buttons never scroll.
  const stage = full ? (
    <FullScreenOverlay swipe={swipe} controls={controls}>
      {shownSlide}
    </FullScreenOverlay>
  ) : (
    <Box
      {...(split
        ? { pt: tabbed ? "2" : "3", w: "100%", maxW: "calc((100dvh - 260px) * 16 / 9)" }
        : { mt: desktop ? "4" : "2", pb: "20", maxW: "calc((100dvh - 320px) * 16 / 9)" })}
      mx="auto"
    >
      <Box
        {...swipe}
        data-mock-part={`slide-${index + 1}`}
        borderRadius="box"
        overflow="hidden"
        borderWidth="1px"
        borderColor="hairline"
      >
        {shownSlide}
      </Box>
      <Box mt="3">{controls}</Box>
      {changed >= 0 && (
        <Box display="flex" justifyContent="center" mt="3">
          <Button
            ref={changedButton}
            data-mock-part="changed-slide"
            emphasis="ghost"
            tone="running"
            size="sm"
            onClick={() => go(changed)}
          >
            Slide {changed + 1} changed →
          </Button>
        </Box>
      )}
    </Box>
  )
  const sentSlide = slide && {
    presentation: address,
    number: index + 1,
    id: slide.id,
    title: slide.title,
  }
  const slidesView = broken ? (
    <NoSlide part="unreadable" title="This presentation cannot be shown">
      <Text>{reason}</Text>
      <BackLink ref={backLink} />
    </NoSlide>
  ) : (
    <Box ref={slideArea} display="contents">
      {stage}
    </Box>
  )
  const tabs = tabbed
    ? {
        on: slidesTab,
        onChange: setSlidesTab,
        content: (
          <Box flex="1" minH="0" overflowY="auto">
            {slidesView}
          </Box>
        ),
      }
    : undefined
  // With the keyboard up the header would take the height the chat needs.
  const headerHidden = useKeyboardOpen() && tabbed && !slidesTab
  // One tree with or without a chat, so a chat that arrives later does not remount the slide on a desktop.
  return (
    <Box
      {...(split && { display: "flex", flex: "1", minH: "0", gap: "4" })}
      {...(tabbed && { flexDirection: "column", gap: "0" })}
    >
      <Box {...(split && !tabbed && { flex: "1", minW: "0", overflowY: "auto" })}>
        {!headerHidden && header}
        {!tabbed && slidesView}
      </Box>
      {chat && columnShown && (
        <SubagentOriginContext.Provider
          value={`${routePath(presentationHref(address))}?n=${index + 1}`}
        >
          <PresentationChat
            {...chat}
            takeFocus={takeFocus}
            onNewChat={() => {
              focusAfter(chat.chatId)
              chat.onNewChat()
            }}
            onRemoved={() => focusAfter(chat.chatId)}
            slide={sentSlide}
            covered={full || slidesOn}
            tabs={tabs}
            onHide={() => onOpen(false)}
          />
        </SubagentOriginContext.Provider>
      )}
      {draft && columnShown && (
        <PresentationDraft
          {...draft}
          boxRef={draftBox}
          takeFocus={takeFocus}
          tabs={tabs}
          onSend={(text) => draft.send(text, sentSlide)}
          onHide={() => onOpen(false)}
        />
      )}
    </Box>
  )
}

function IconButton({
  label,
  ...rest
}: Omit<React.ComponentProps<typeof Button>, "emphasis"> & { label: string }) {
  return <Button emphasis="secondary" aria-label={label} title={label} {...rest} />
}
