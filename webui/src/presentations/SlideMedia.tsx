import { Box, Flex, Image } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import { attachSvg } from "../files/attachSvg"
import { renderMermaid } from "../files/renderMermaid"
import { slideFontFamily } from "../ui/theme"
import { loadSlideFonts } from "./fonts"
import { k, kShrinkOnly } from "./k"

/** Said in the place of a part that cannot be drawn. It takes the room a picture would. */
export function PartNote({
  children,
  atStart,
  mockPart,
}: {
  children: string
  atStart: boolean
  mockPart?: string
}) {
  return (
    <Box
      data-mock-part={mockPart}
      // No minH="0": fitting must see a note that does not fit, not draw it over other parts.
      flex="1"
      display="grid"
      placeItems="center"
      // In two columns it is only as wide as its words, like the picture it replaces.
      justifyContent={atStart ? "flex-start" : undefined}
    >
      <Box
        alignSelf="stretch"
        justifySelf="stretch"
        display="grid"
        placeItems="center"
        minH={kShrinkOnly(240)}
        px="32px"
        textAlign="center"
        borderWidth="2px"
        borderStyle="dashed"
        borderColor="hairline.note"
        borderRadius="box"
        fontSize="30px"
        color="text.dim"
      >
        {children}
      </Box>
    </Box>
  )
}

/** The rest of the column, which a picture fills. */
const pictureBox = { flex: "1", minH: k(240), minW: "0" } as const

interface DiagramProps {
  source: string
  /** In two columns a picture starts at the top left, not in the centre. */
  atStart: boolean
  /** The diagram is drawn, or its note has taken its place. */
  onDrawn: () => void
}

export function Diagram({ source, atStart, onDrawn }: DiagramProps) {
  const host = useRef<HTMLDivElement>(null)
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    let live = true
    setFailed(false)
    loadSlideFonts()
      .then(() => renderMermaid(source, slideFontFamily))
      .then(
        (svg) => {
          if (!live || !host.current) return
          attachSvg(host.current, svg)
          fill(host.current, atStart)
          onDrawn()
        },
        () => {
          if (!live) return
          setFailed(true)
          onDrawn()
        },
      )
    return () => {
      live = false
    }
  }, [source, atStart, onDrawn])
  if (failed) return <PartNote atStart={atStart}>This diagram cannot be drawn</PartNote>
  return (
    <Box
      ref={host}
      {...pictureBox}
      display="grid"
      // A definite track, so the SVG's 100% height is the box's.
      gridTemplate="minmax(0, 1fr) / minmax(0, 1fr)"
      placeItems={atStart ? "start" : "center"}
      css={{
        // Pele reads these CSS variables.
        "--pele-bg": "{colors.surface}",
        "--pele-fg": "{colors.text}",
        "--pele-muted": "{colors.text.dim}",
        "--pele-line": "{colors.text.dim}",
        "--pele-surface": "{colors.surface.raised}",
        "--pele-surface-alt": "{colors.surface.band}",
        "--pele-border": "{colors.hairline}",
        "--pele-accent": "{colors.tone.running.fg}",
      }}
    />
  )
}

/** Lets the SVG fill its box up to twice its natural size. Pele's own style values are kept. */
function fill(host: Element, atStart: boolean) {
  const svg = host.querySelector("svg")
  if (!svg) return
  svg.removeAttribute("width")
  svg.removeAttribute("height")
  svg.style.width = "100%"
  svg.style.height = "100%"
  const [, , width, height] = (svg.getAttribute("viewBox") ?? "").split(/[\s,]+/).map(Number)
  if (width && height) {
    svg.style.maxWidth = `${width * 2}px`
    svg.style.maxHeight = `${height * 2}px`
  }
  if (atStart) svg.setAttribute("preserveAspectRatio", "xMinYMin meet")
}

interface PictureProps {
  url: string
  alt: string
  caption?: string
  missing: boolean
  atStart: boolean
  /** The image has loaded, or its note has taken its place. */
  onDrawn: () => void
}

export function Picture({ url, alt, caption, missing, atStart, onDrawn }: PictureProps) {
  const [failedUrl, setFailedUrl] = useState<string>()
  if (missing || failedUrl === url)
    return (
      <PartNote atStart={atStart} mockPart="missing-image">
        This image is missing
      </PartNote>
    )
  return (
    <Flex
      {...pictureBox}
      direction="column"
      align={atStart ? "flex-start" : "center"}
      justify={atStart ? "flex-start" : "center"}
      gap="14px"
    >
      <Image
        src={url}
        alt={alt}
        onLoad={onDrawn}
        onError={() => {
          setFailedUrl(url)
          onDrawn()
        }}
        minH="0"
        maxW="full"
        maxH="full"
        objectFit="contain"
        objectPosition={atStart ? "top left" : "center"}
        borderRadius="box"
        borderWidth="1px"
        borderStyle="solid"
        borderColor="hairline"
      />
      {caption && (
        <Box as="p" fontSize={k(22)} color="text.dim">
          {caption}
        </Box>
      )}
    </Flex>
  )
}
