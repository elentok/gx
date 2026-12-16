import { Box, Link } from "@chakra-ui/react"
import { useState, type ReactNode } from "react"
import { LuArrowDown, LuArrowUp } from "react-icons/lu"
import {
  SliceStateMerged,
  SliceStateNeedsYou,
  SliceStatePROpen,
  SliceStateQueued,
  SliceStateRunning,
  SliceStateWaiting,
  type EpicSlice,
  type SliceState,
} from "../generated/epicslice"
import { epicHref } from "../hrefs"
import { slugOf } from "../slug"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { refusalText, useWrite } from "../useWrite"
import type { PostSliceOrder } from "./sliceOrder"
import type { Tone } from "../ui/tone"

const STATES: Record<SliceState, { word: string; tone: Tone }> = {
  [SliceStateMerged]: { word: "merged", tone: "done" },
  [SliceStateNeedsYou]: { word: "needs you", tone: "waiting" },
  [SliceStateRunning]: { word: "running", tone: "running" },
  [SliceStatePROpen]: { word: "PR open", tone: "running" },
  [SliceStateQueued]: { word: "queued", tone: "waiting" },
  [SliceStateWaiting]: { word: "waiting", tone: "muted" },
}

function needsText(needs: string[], slices: EpicSlice[]) {
  if (needs.length === 0) return ""
  const positions = needs.map((n) => slices.findIndex((s) => s.address === n) + 1)
  return `needs Slice${positions.length > 1 ? "s" : ""} ${positions.join(", ")}`
}

type Dir = "up" | "down"

/** The move buttons of a row, drawn from the server's facts alone. */
function Arrows({
  slice,
  refused,
  onMove,
}: {
  slice: EpicSlice
  refused?: Dir
  onMove: (dir: Dir) => void
}) {
  if (!slice.arrows) return null
  const name = slugOf(slice.address)
  const button = (dir: Dir, live: boolean | undefined, icon: ReactNode) => (
    <Button
      emphasis="ghost"
      tone="muted"
      size="sm"
      px="0"
      w="32px"
      justifyContent="center"
      aria-label={`Move ${name} ${dir}`}
      disabled={!live}
      outline={refused === dir ? "2px solid" : undefined}
      outlineColor="tone.deadlocked.fg"
      onClick={() => onMove(dir)}
    >
      {icon}
    </Button>
  )
  return (
    <Box as="span" display="inline-flex" gap="4px">
      {button("up", slice.up_live, <LuArrowUp />)}
      {button("down", slice.down_live, <LuArrowDown />)}
    </Box>
  )
}

function SliceRow({
  slice,
  position,
  needs,
  wide,
  refused,
  refusal,
  onMove,
}: {
  slice: EpicSlice
  position: number
  needs: string
  wide: boolean
  refused?: Dir
  refusal?: string
  onMove: (dir: Dir) => void
}) {
  const arrows = (
    <Box as="span" minW={wide ? "68px" : undefined} display="inline-flex" justifyContent="flex-end">
      <Arrows slice={slice} refused={refused} onMove={onMove} />
    </Box>
  )
  const state = slice.state && STATES[slice.state]
  const number = (
    <Box as="span" w="20px" flexShrink={0} color="text.dim">
      {position}
    </Box>
  )
  const name = (
    // A longer name than the column widens it rather than running into the title.
    <Box as="span" display="block" minW="94px" truncate>
      {slice.exists ? (
        <Link href={epicHref(slice.address)} color="tone.running.fg" display="inline">
          {slugOf(slice.address)}
        </Link>
      ) : (
        slugOf(slice.address)
      )}
    </Box>
  )
  // The basis makes a wide row wrap in a narrow Chat region instead of crushing the title.
  const title = (
    <Box as="span" display="block" flex={wide ? "1 1 160px" : undefined} minW="0" truncate>
      {slice.title}
    </Box>
  )
  const need = needs && (
    <Box as="span" color="text.dim" fontSize="13px">
      {needs}
    </Box>
  )
  const pill = (
    <Box as="span" minW={wide ? "68px" : undefined} textAlign="center">
      {state && (
        <Chip tone={state.tone} fontSize="12px">
          {state.word}
        </Chip>
      )}
    </Box>
  )
  const count = (
    <Box
      as="span"
      minW={wide ? "32px" : undefined}
      textAlign="right"
      color="text.dim"
      fontSize={wide ? "14px" : "13px"}
    >
      {slice.done ?? 0}/{slice.total ?? 0}
    </Box>
  )
  return (
    <Box
      as="li"
      borderWidth="1px"
      borderColor="hairline"
      borderRadius="box"
      bg="surface.raised"
      py="7px"
      px="12px"
    >
      {wide ? (
        <Box display="flex" flexWrap="wrap" alignItems="center" columnGap="10px" minH="32px">
          {number}
          {name}
          {title}
          {need}
          {pill}
          {count}
          {arrows}
        </Box>
      ) : (
        <Box display="flex" flexDirection="column" gap="6px">
          <Box display="flex" alignItems="center" gap="8px">
            {number}
            <Box flex="1" minW="0">
              {name}
              {title}
            </Box>
            {arrows}
          </Box>
          <Box
            display="flex"
            flexWrap="wrap"
            alignItems="center"
            gap="8px"
            pl="28px"
            fontSize="13px"
          >
            {pill}
            {count}
            {need}
          </Box>
        </Box>
      )}
      {refusal && (
        <Box
          as="p"
          data-mock-part="refusal"
          role="alert"
          m="0"
          mt="6px"
          pl="28px"
          fontSize="14px"
          color="tone.deadlocked.fg"
        >
          {refusal}
        </Box>
      )}
    </Box>
  )
}

/**
 * A split Design's Slices in list order. Every word, count and button is the server's: a press
 * sends the whole new order, and a refusal shows at the pressed row.
 */
export function SliceList({
  design,
  slices,
  wide,
  reorder,
  onMoved,
}: {
  design: string
  slices: EpicSlice[]
  wide: boolean
  reorder: PostSliceOrder
  onMoved: () => void
}) {
  const write = useWrite({ toastRefusal: false })
  const [pressed, setPressed] = useState<{ address: string; dir: Dir }>()
  const move = (index: number, dir: Dir) => {
    const to = dir === "up" ? index - 1 : index + 1
    const epics = slices.map((s) => slugOf(s.address))
    ;[epics[index], epics[to]] = [epics[to], epics[index]]
    setPressed({ address: slices[index].address, dir })
    void write.run(() => reorder({ design, epics }), { onDone: onMoved })
  }
  const failure = write.refusal ? refusalText(write.refusal) : write.error
  return (
    <Box data-mock-part="slices" display="flex" flexDirection="column" gap="8px">
      <Box display="flex" alignItems="center" minH="32px">
        <Box
          as="h2"
          fontSize="15px"
          fontWeight="600"
          textTransform="uppercase"
          letterSpacing="0.04em"
          color="text.muted"
        >
          Slices
        </Box>
      </Box>
      <Box as="ol" aria-label="Slices" display="flex" flexDirection="column" gap="6px">
        {slices.map((s, i) => (
          <SliceRow
            key={s.address}
            slice={s}
            position={i + 1}
            needs={needsText(s.needs ?? [], slices)}
            wide={wide}
            refused={failure && pressed?.address === s.address ? pressed.dir : undefined}
            refusal={failure && pressed?.address === s.address ? failure : undefined}
            onMove={(dir) => move(i, dir)}
          />
        ))}
      </Box>
    </Box>
  )
}
