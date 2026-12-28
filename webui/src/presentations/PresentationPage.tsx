import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useLayoutEffect, useRef } from "react"
import { LuChevronLeft, LuChevronRight, LuMaximize, LuMinimize } from "react-icons/lu"
import { useParams, useSearchParams } from "react-router"
import { formatAge } from "../epics/cardTime"
import type { Presentation } from "../generated/presentationlist"
import { useLatest } from "../hooks"
import { PRESENTATIONS_HREF } from "../hrefs"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { isTextTarget } from "../shell/keys"
import { Button } from "../ui/button/Button"
import { EmptyState } from "../ui/empty-state/EmptyState"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { hasLayer, useIsTopLayer } from "../ui/modal/layers"
import { useFetched } from "../useFetched"
import { useFetchedReady } from "../useReady"
import { FullScreenOverlay } from "./FullScreenOverlay"
import {
  fetchPresentation as fetchFromServer,
  imageUrl,
  type FetchPresentation,
} from "./presentations"
import { Slide } from "./Slide"
import { useFullScreen } from "./useFullScreen"
import { useSlideSwipe } from "./useSlideSwipe"

// Menus and popovers are not in the `hasLayer` stack.
const OPEN_POPUP = '[role="menu"][data-state="open"], [role="dialog"][data-state="open"]'

/** The index of the slide `?n=` names: the first for a bad value, the last for one past the end. */
function slideIndex(n: string | null, count: number): number {
  if (!n || !/^\d+$/.test(n)) return 0
  return Math.max(Math.min(Number(n), count), 1) - 1
}

export function PresentationPage({
  fetchPresentation = fetchFromServer,
}: {
  fetchPresentation?: FetchPresentation
}) {
  const address = useParams().address ?? ""
  const { data, failed, source, retry } = useFetched(
    "presentation",
    () => fetchPresentation(address),
    undefined,
    { id: address },
  )
  useFetchedReady({ failed, source }, data === "not found")
  const shown = data && data !== "not found" && !data.reason ? data : null
  const backLink = (
    <chakra.a href={PRESENTATIONS_HREF} color="tone.done.fg">
      Back to Presentations
    </chakra.a>
  )

  return (
    <DetailPage title={{ kind: "Presentations", name: shown?.title }}>
      {shown ? (
        // Keyed: another presentation is a page change, which leaves full screen.
        <View key={address} presentation={shown} />
      ) : data === "not found" ? (
        <NoSlide title="This presentation does not exist.">{backLink}</NoSlide>
      ) : data ? (
        <NoSlide part="unreadable" title="This presentation cannot be shown">
          <Text>{data.reason}</Text>
          {backLink}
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

/** Takes the place of the header and the slide when there is none to show. */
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

function View({ presentation }: { presentation: Presentation }) {
  const { address, title, project, updated_at, slides } = presentation
  const [params, setParams] = useSearchParams()
  const count = slides.length
  const index = slideIndex(params.get("n"), count)
  const first = index === 0
  const last = index === count - 1
  const previousButton = useRef<HTMLButtonElement>(null)
  const nextButton = useRef<HTMLButtonElement>(null)
  const fullButton = useRef<HTMLButtonElement>(null)
  const exitButton = useRef<HTMLButtonElement>(null)
  const { full, enter, leave } = useFullScreen()
  // Full screen is a layer, so no palette or shortcut acts on the app hidden behind it.
  const isTopLayer = useIsTopLayer(full)

  const go = (to: number) => {
    if (to < 0 || to >= count) return
    const next = new URLSearchParams(params)
    next.set("n", String(to + 1))
    setParams(next, { replace: true })
  }
  const swipe = useSlideSwipe((step) => go(index + step))

  const onKey = useLatest((e: KeyboardEvent) => {
    if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
    // In full screen the overlay is itself a layer: only one above it takes the keys.
    const covered = full ? !isTopLayer() : hasLayer()
    if (isTextTarget(e.target) || covered || document.querySelector(OPEN_POPUP)) return
    if (e.key === "h" || e.key === "ArrowLeft") go(index - 1)
    else if (e.key === "l" || e.key === "ArrowRight") go(index + 1)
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

  const wasFull = useRef(false)
  useLayoutEffect(() => {
    if (full) exitButton.current?.focus()
    else if (wasFull.current) fullButton.current?.focus()
    wasFull.current = full
  }, [full])

  const slide = slides[index]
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
  return (
    <>
      <Box data-mock-part="header">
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
        />
      </Box>
      {full ? (
        <FullScreenOverlay swipe={swipe} controls={controls}>
          {shownSlide}
        </FullScreenOverlay>
      ) : (
        // The width follows the window's height, so the slide and its buttons never scroll.
        <Box mt="4" pb="20" maxW="calc((100dvh - 320px) * 16 / 9)" mx="auto">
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
        </Box>
      )}
    </>
  )
}

function IconButton({
  label,
  ...rest
}: Omit<React.ComponentProps<typeof Button>, "emphasis"> & { label: string }) {
  return <Button emphasis="secondary" aria-label={label} title={label} {...rest} />
}
