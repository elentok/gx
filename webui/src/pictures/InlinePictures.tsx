import { Box, chakra, Text } from "@chakra-ui/react"
import {
  createContext,
  type MouseEvent,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react"
import { flushSync } from "react-dom"
import { LuImage } from "react-icons/lu"
import { useFileLinks } from "../files/FileLinkContext"
import { markIfGone, rawUrl } from "../files/rawUrl"
import { HostedFound, HostedKindImage, HostedKindSVG } from "../generated/ops"
import { ImageViewer } from "../page/design/ImageViewer"
import { Spinner } from "../ui/spinner/Spinner"
import type { PictureMarker } from "./rehypePictures"
import { ResizeInPlaceContext, ScrollBoxContext } from "./ScrollBoxContext"

const baseName = (path: string) => path.split("/").pop() ?? path

/** The files among `candidates` that are pictures, each once, in order. */
function picturePaths(ctx: FileLinks, candidates: string[]) {
  // By resolved path: two spellings of one file are one picture.
  const paths = new Set<string>()
  for (const candidate of candidates) {
    const r = ctx?.verdict(candidate)
    if (r?.verdict !== HostedFound || !r.path) continue
    if (r.kind === HostedKindImage || r.kind === HostedKindSVG) paths.add(r.path)
  }
  return [...paths]
}

type FileLinks = ReturnType<typeof useFileLinks>

type Reply = {
  /** The paths whose picture could not be loaded. */
  failed: ReadonlySet<string>
  fail: (path: string) => void
  /** Opens the viewer on `paths`, at `start`. The list stays as given while it is open. */
  view: (paths: string[], start: number) => void
}

const ReplyContext = createContext<Reply>({ failed: new Set(), fail: () => {}, view: () => {} })

/** What the pictures of one reply share. It holds the viewer, which so closes when its reply leaves. */
export function PictureReply({ children }: { children: ReactNode }) {
  const [failed, setFailed] = useState<ReadonlySet<string>>(() => new Set())
  const [viewing, setViewing] = useState<{
    images: { id: string; path: string }[]
    start: number
  }>()
  const fail = useCallback((path: string) => setFailed((f) => new Set(f).add(path)), [])
  const view = useCallback(
    (paths: string[], start: number) =>
      setViewing({ images: paths.map((path, i) => ({ id: String(i), path })), start }),
    [],
  )
  const reply = useMemo(() => ({ failed, fail, view }), [failed, fail, view])
  return (
    <ReplyContext value={reply}>
      {children}
      {viewing && (
        <ImageViewer
          images={viewing.images}
          source={(img) => rawUrl(img.path)}
          fileName={(img) => baseName(img.path)}
          start={viewing.start}
          mode="readOnly"
          // Dark lines of a see-through picture would vanish on the black page.
          backing="white"
          onClose={() => setViewing(undefined)}
        />
      )}
    </ReplyContext>
  )
}

// Whether `place` has come within one screen of the visible area. It stays true from then on.
function useNear() {
  const place = useRef<HTMLButtonElement>(null)
  const scrollBox = useContext(ScrollBoxContext)
  const [near, setNear] = useState(() => typeof IntersectionObserver === "undefined")
  useEffect(() => {
    if (near || !place.current) return
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) setNear(true)
      },
      { root: scrollBox?.current, rootMargin: "100% 0px" },
    )
    observer.observe(place.current)
    return () => observer.disconnect()
  }, [near, scrollBox])
  return { place, near }
}

// Every change of a picture box's size goes through this, so that it never moves the reader.
function useBoxResize() {
  const resizeInPlace = useContext(ResizeInPlaceContext)
  return useCallback(
    (element: Element | null, change: () => void) => {
      if (resizeInPlace && element) resizeInPlace(element, () => flushSync(change))
      else change()
    },
    [resizeInPlace],
  )
}

const BUTTON = { type: "button", border: "0", p: "0", cursor: "pointer" } as const

// Loaded off the page first: a saved page must not wait on an <img> whose request never ends.
function Picture({
  path,
  several,
  list,
}: {
  path: string
  several: boolean
  /** The pictures of the whole reply that have not failed. */
  list: string[]
}) {
  const [loaded, setLoaded] = useState<{ unsized: boolean }>()
  const reply = useContext(ReplyContext)
  const failed = reply.failed.has(path)
  const { fail } = reply
  const at = list.indexOf(path)
  const button = {
    ...BUTTON,
    "aria-label": `Image ${at + 1} of ${list.length}`,
    onClick: (e: MouseEvent<HTMLButtonElement>) => {
      // The viewer hands focus back to what had it, and not every browser focuses a clicked button.
      e.currentTarget.focus()
      reply.view(list, at)
    },
  }
  const markMissing = useFileLinks()?.markMissing
  const { place, near } = useNear()
  const src = rawUrl(path)
  const resize = useBoxResize()
  useEffect(() => {
    if (!near) return
    const img = new Image()
    img.onload = () => {
      const unsized = img.naturalWidth === 0 || img.naturalHeight === 0
      resize(place.current, () => setLoaded({ unsized }))
    }
    img.onerror = () => {
      resize(place.current, () => fail(path))
      markIfGone(path, markMissing)
    }
    img.src = src
    return () => {
      img.onload = null
      img.onerror = null
    }
  }, [path, src, near, markMissing, fail, place, resize])
  const name = baseName(path)
  const part = `picture-${name.toLowerCase().replace(/[^a-z0-9]/g, "-")}`
  if (failed) {
    return (
      <Box
        data-mock-part={part}
        display="inline-flex"
        alignItems="center"
        gap="2"
        px="3"
        h="44px"
        maxW="100%"
        borderWidth="1px"
        borderStyle="dashed"
        borderColor="border"
        borderRadius="control"
        color="text.dim"
        fontSize="sm"
      >
        <LuImage aria-hidden />
        <Text as="span" truncate>
          No preview of {name}
        </Text>
      </Box>
    )
  }
  if (!loaded) {
    return (
      <chakra.button
        {...button}
        ref={place}
        data-mock-part={part}
        w={several ? "160px" : "320px"}
        // As high as the tallest picture the row can hold.
        h={several ? { base: "104px", md: "200px" } : "200px"}
        maxW="100%"
        display="flex"
        alignItems="center"
        justifyContent="center"
        borderRadius="control"
        overflow="hidden"
        bg="surface.raised"
      >
        <Spinner label="Loading picture" minH="0" />
      </chakra.button>
    )
  }
  // An SVG may state no size, and `auto` would then draw nothing.
  const size = loaded.unsized ? "44px" : "auto"
  return (
    <chakra.button
      {...button}
      data-mock-part={part}
      // The cap sits on the box: on the image alone, the box keeps the width `maxH` would give.
      maxW={several ? "100%" : "min(480px, 100%)"}
      display="flex"
      alignItems="center"
      justifyContent="center"
      minW="44px"
      minH="44px"
      borderRadius="control"
      overflow="hidden"
      bg="surface.raised"
    >
      <chakra.img
        src={src}
        alt={name}
        display="block"
        bg="white"
        maxW="100%"
        maxH={several ? { base: "104px", md: "200px" } : "320px"}
        minW="0"
        w={size}
        h={size}
        objectFit="contain"
      />
    </chakra.button>
  )
}

/** The pictures of the image files among `candidates`, the paths one block of a reply names. */
export function InlinePictures({ candidates, earlier, all }: PictureMarker) {
  const ctx = useFileLinks()
  const { failed } = useContext(ReplyContext)
  const register = ctx?.register
  const key = JSON.stringify(candidates)
  useEffect(() => register?.(JSON.parse(key)), [register, key])
  const shown = new Set(picturePaths(ctx, earlier))
  const paths = picturePaths(ctx, candidates).filter((path) => !shown.has(path))
  // In a chat the boxes appear in a step of their own, once there is a place to measure.
  const inChat = useContext(ResizeInPlaceContext) !== null
  const resize = useBoxResize()
  const place = useRef<HTMLDivElement>(null)
  const wanted = JSON.stringify(paths)
  const [admitted, setAdmitted] = useState("[]")
  useEffect(() => {
    if (!inChat || wanted === admitted) return
    let live = true
    // flushSync does nothing from inside an effect.
    queueMicrotask(() => {
      if (live) resize(place.current, () => setAdmitted(wanted))
    })
    return () => {
      live = false
    }
  }, [inChat, wanted, admitted, resize])
  const drawn: string[] = inChat ? JSON.parse(admitted) : paths
  if (paths.length === 0 && drawn.length === 0) return null
  const list = picturePaths(ctx, all).filter((path) => !failed.has(path))
  // From the found files, not the loaded ones: sizes must not jump when one fails.
  const several = drawn.length > 1
  return (
    <div ref={place} data-picture-place="">
      {drawn.length > 0 && (
        <Box
          data-picture-group={several ? "several" : "one"}
          display="flex"
          flexWrap="wrap"
          alignItems="flex-start"
          gap="2"
          my="3"
        >
          {drawn.map((path) => (
            <Picture key={path} path={path} several={several} list={list} />
          ))}
        </Box>
      )}
    </div>
  )
}
