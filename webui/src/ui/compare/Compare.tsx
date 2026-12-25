import { Box, chakra, Text } from "@chakra-ui/react"
import {
  type KeyboardEvent,
  type PointerEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react"
import { useZoomPan } from "../../design/useZoomPan"
import type { View as PanZoom } from "../../design/viewerGeometry"
import { Segmented } from "../../page/settings/parts"
import { useMinSmWidth } from "../../useWide"
import { Button } from "../button/Button"

/** `w` and `h` are the natural size; each mark is in the same units. */
export interface Picture {
  label: string
  src: string
  w: number
  h: number
  marks?: [x: number, y: number, w: number, h: number][]
}

type View = "side" | "slider" | "overlay" | "blink"

const views: { value: View; label: string }[] = [
  { value: "side", label: "Side by side" },
  { value: "slider", label: "Slider" },
  { value: "overlay", label: "Overlay" },
  { value: "blink", label: "Blink" },
]

// The height pictures are fitted to, both before and after a pane is measured.
const ROOM = 248
const BLINK_MS = 800
const ZOOM_STEP = 1.25
const STEP = 5

/** The widest and tallest of the pair, so both pictures draw at one scale. */
interface Span {
  w: number
  h: number
}

const naturalScale = (span: Span) => Math.min(1, ROOM / span.h)

const percent = (part: number, whole: number) => `${(part / whole) * 100}%`

/** The zoom and pan all panes share; `view` is null until a pane is measured. */
interface Zoom {
  view: PanZoom | null
  zoomed: boolean
  stageProps: ReturnType<typeof useZoomPan>["stageProps"]
}

function Shot({
  picture,
  span,
  scale,
  marks,
  opacity,
}: {
  picture: Picture
  span: Span
  scale: number
  marks: boolean
  opacity?: number
}) {
  return (
    // The wrapper takes the picture's own shape, so the marks can be placed in percent.
    <Box
      position="relative"
      lineHeight="0"
      data-testid="compare-shot"
      style={{
        width: percent(picture.w, span.w),
        maxWidth: `${picture.w * scale}px`,
      }}
    >
      <img
        src={picture.src}
        alt={picture.label}
        draggable={false}
        style={{ width: "100%", opacity }}
      />
      {marks &&
        picture.marks?.map(([x, y, w, h]) => (
          <Box
            key={`${x}-${y}-${w}-${h}`}
            data-testid="change-box"
            position="absolute"
            borderWidth="2px"
            borderColor="tone.waiting.fg"
            borderRadius="control"
            style={{
              left: percent(x, picture.w),
              top: percent(y, picture.h),
              width: percent(w, picture.w),
              height: percent(h, picture.h),
            }}
          />
        ))}
    </Box>
  )
}

function Tag({ children, right = false }: { children: string; right?: boolean }) {
  return (
    <Text
      data-testid="compare-tag"
      position="absolute"
      left={right ? undefined : "2"}
      right={right ? "2" : undefined}
      top="2"
      px="2"
      fontSize="xs"
      color="white"
      bg="blackAlpha.700"
      borderRadius="control"
      pointerEvents="none"
      zIndex="1"
    >
      {children}
    </Text>
  )
}

const frame = {
  position: "relative",
  h: "280px",
  minW: "0",
  bg: "black",
  borderWidth: "1px",
  borderColor: "border",
  borderRadius: "box",
  overflow: "hidden",
} as const

const center = {
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
} as const

/** The room around a stage, under the tags. */
const inset = { pt: "6", px: "2", pb: "2" } as const

/** What makes a frame take zoom gestures. */
const gestures = ({ zoomed, stageProps }: Zoom) => ({
  ...stageProps,
  "data-zoom-pane": true,
  "data-testid": "compare-pane",
  userSelect: "none" as const,
  cursor: zoomed ? "grab" : undefined,
  // A vertical swipe scrolls the page until the picture is zoomed.
  style: { touchAction: zoomed ? "none" : "pan-y" },
})

/** The box the picture is drawn in and clipped to, inside an `inset` parent. */
function Stage({ children }: { children: ReactNode }) {
  return (
    <Box
      data-zoom-stage
      position="relative"
      w="full"
      h={`${ROOM}px`}
      // The inset leaves 2px less than ROOM inside the frame's border.
      my="-1px"
      overflow="hidden"
      {...center}
    >
      {children}
    </Box>
  )
}

/**
 * One picture in the pair's common box, so both zoom and pan alike. It sits at the top left, where
 * stacked pictures meet, unless it has a pane to itself.
 */
function Layer({
  picture,
  span,
  marks,
  opacity,
  view,
  centred = false,
}: {
  picture: Picture
  span: Span
  marks: boolean
  opacity?: number
  view: Zoom["view"]
  centred?: boolean
}) {
  const scale = view?.scale ?? naturalScale(span)
  return (
    <Box
      data-testid="compare-stack"
      flexShrink="0"
      {...(centred && center)}
      style={
        view
          ? {
              position: "absolute",
              left: 0,
              top: 0,
              width: `${span.w * scale}px`,
              height: `${span.h * scale}px`,
              transform: `translate(${view.x}px, ${view.y}px)`,
            }
          : // Until the pane is measured, CSS alone fits the pair.
            { width: `${span.w * scale}px`, maxWidth: "100%", height: `${ROOM}px` }
      }
    >
      <Shot picture={picture} span={span} scale={scale} marks={marks} opacity={opacity} />
    </Box>
  )
}

function Pane({
  picture,
  span,
  marks,
  zoom,
}: {
  picture: Picture
  span: Span
  marks: boolean
  zoom: Zoom
}) {
  return (
    <Box {...frame} {...inset} {...gestures(zoom)}>
      <Tag>{picture.label}</Tag>
      <Stage>
        <Layer picture={picture} span={span} marks={marks} view={zoom.view} centred />
      </Stage>
    </Box>
  )
}

function DidNotOpen() {
  return (
    <Box {...frame} {...center}>
      <Tag>Build</Tag>
      <Text color="white">Did not open</Text>
    </Box>
  )
}

/** The divider and its grip. Only this takes drags, so the picture stays free for other gestures. */
function Split({ value, onChange }: { value: number; onChange: (value: number) => void }) {
  const dragging = useRef(false)
  const set = (next: number) => onChange(Math.round(Math.min(100, Math.max(0, next))))

  function onPointerDown(e: PointerEvent<HTMLDivElement>) {
    // The split's drag is its own: the pane under it must not pan.
    e.stopPropagation()
    // Stops the text selection a mouse drag would start, which also stops the focus.
    e.preventDefault()
    e.currentTarget.focus()
    e.currentTarget.setPointerCapture?.(e.pointerId)
    dragging.current = true
  }

  function onPointerMove(e: PointerEvent<HTMLDivElement>) {
    e.stopPropagation()
    const pane = e.currentTarget.parentElement
    if (!dragging.current || !pane) return
    const rect = pane.getBoundingClientRect()
    set(((e.clientX - rect.left) / rect.width) * 100)
  }

  function onKeyDown(e: KeyboardEvent) {
    const next = {
      ArrowLeft: value - STEP,
      ArrowRight: value + STEP,
      Home: 0,
      End: 100,
    }[e.key]
    if (next === undefined) return
    e.preventDefault()
    set(next)
  }

  const stop = (e: PointerEvent) => {
    e.stopPropagation()
    dragging.current = false
  }

  return (
    <chakra.div
      role="slider"
      aria-label="Split"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={value}
      aria-valuetext={`${value}%`}
      tabIndex={0}
      position="absolute"
      top="0"
      bottom="0"
      w="44px"
      transform="translateX(-50%)"
      display="flex"
      alignItems="center"
      justifyContent="center"
      cursor="ew-resize"
      zIndex="1"
      style={{ left: `${value}%`, touchAction: "none" }}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={stop}
      onPointerCancel={stop}
      onDoubleClick={(e) => e.stopPropagation()}
      onKeyDown={onKeyDown}
    >
      <Box position="absolute" top="0" bottom="0" w="2px" bg="white" {...center}>
        <Box flexShrink="0" boxSize="32px" borderRadius="full" bg="white" />
      </Box>
    </chakra.div>
  )
}

/** Both pictures in one pane, aligned at the top left: split, or faded. */
function Stack({
  left,
  right,
  span,
  marks,
  split,
  onSplit,
  zoom,
}: {
  left: Picture
  right: Picture
  span: Span
  marks: boolean
  /** Undefined draws the overlay. */
  split?: number
  onSplit: (value: number) => void
  zoom: Zoom
}) {
  const slider = split !== undefined
  // Both layers have the pair's size, so their top left corners meet.
  const layer = (picture: Picture, opacity?: number) => (
    <Stage>
      <Layer picture={picture} span={span} marks={marks} opacity={opacity} view={zoom.view} />
    </Stage>
  )
  return (
    <Box {...frame} {...gestures(zoom)}>
      <Box position="absolute" inset="0" {...inset}>
        {layer(left)}
      </Box>
      <Box
        data-testid="compare-right-layer"
        position="absolute"
        inset="0"
        {...inset}
        bg={slider ? "black" : undefined}
        style={slider ? { clipPath: `inset(0 0 0 ${split}%)` } : undefined}
      >
        {layer(right, slider ? undefined : 0.5)}
      </Box>
      {slider && <Split value={split} onChange={onSplit} />}
      <Tag>{left.label}</Tag>
      <Tag right>{right.label}</Tag>
    </Box>
  )
}

/** Two pictures at one scale in four views. A null `right` is a screen that did not open. */
export function Compare({ left, right }: { left: Picture; right: Picture | null }) {
  const wide = useMinSmWidth()
  const [view, setView] = useState<View>(wide ? "side" : "blink")
  const [marks, setMarks] = useState(true)
  const [split, setSplit] = useState(50)
  const [paused, setPaused] = useState(false)
  const [blinked, setBlinked] = useState(false)
  const blinking = view === "blink" && right !== null

  useEffect(() => {
    if (!blinking || paused) return
    const timer = setInterval(() => setBlinked((b) => !b), BLINK_MS)
    return () => clearInterval(timer)
  }, [blinking, paused])

  const span = {
    w: Math.max(left.w, right?.w ?? 0),
    h: Math.max(left.h, right?.h ?? 0),
  }
  const stacked = right !== null && (view === "slider" || view === "overlay")
  const two = view !== "blink" && !stacked
  const panes = useRef<HTMLDivElement>(null)
  const pan = useZoomPan(panes, { inPage: { natural: span, layout: view } })
  const zoom = { view: pan.view, zoomed: !pan.atFit, stageProps: pan.stageProps }
  const step = (factor: number) => pan.zoomBy((v) => v.scale * factor)
  const tool = { size: "sm", emphasis: "secondary", weight: "regular", type: "button" } as const

  return (
    <Box display="flex" flexDirection="column" gap="2">
      <Box
        display="flex"
        flexWrap="wrap"
        alignItems="center"
        gap="2"
        data-mock-part="compare-tools"
      >
        <Segmented label="View" value={view} options={views} onChange={setView} />
        <Segmented
          label="Changes"
          value={marks ? "mark" : ""}
          options={[{ value: "mark", label: "Mark changes" }]}
          onChange={() => setMarks((m) => !m)}
        />
        <Box display="flex" gap="2">
          <Button {...tool} onClick={() => pan.zoomBy(() => "fit")}>
            Fit
          </Button>
          <Button {...tool} aria-label="Zoom in" onClick={() => step(ZOOM_STEP)}>
            +
          </Button>
          <Button {...tool} aria-label="Zoom out" onClick={() => step(1 / ZOOM_STEP)}>
            −
          </Button>
        </Box>
      </Box>
      <Box
        ref={panes}
        display="grid"
        gridTemplateColumns={two ? "minmax(0, 1fr) minmax(0, 1fr)" : "minmax(0, 1fr)"}
        gap="2"
        data-mock-part="compare-panes"
      >
        {stacked ? (
          <Stack
            left={left}
            right={right}
            span={span}
            marks={marks}
            split={view === "slider" ? split : undefined}
            onSplit={setSplit}
            zoom={zoom}
          />
        ) : view === "blink" ? (
          <Pane picture={(blinked && right) || left} span={span} marks={marks} zoom={zoom} />
        ) : (
          <>
            <Pane picture={left} span={span} marks={marks} zoom={zoom} />
            {right ? (
              <Pane picture={right} span={span} marks={marks} zoom={zoom} />
            ) : (
              <DidNotOpen />
            )}
          </>
        )}
      </Box>
      {blinking && (
        <Box>
          <Button
            size="sm"
            emphasis="secondary"
            weight="regular"
            type="button"
            onClick={() => setPaused((p) => !p)}
          >
            {paused ? "Play blink" : "Pause blink"}
          </Button>
        </Box>
      )}
    </Box>
  )
}
