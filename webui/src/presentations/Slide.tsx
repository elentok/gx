import { Box, Flex, Grid } from "@chakra-ui/react"
import { useRef } from "react"
import {
  type PresentationPart,
  PresentationPartProblemMissingImage,
  PresentationPartTypeCards,
  PresentationPartTypeDiagram,
  PresentationPartTypeImage,
  PresentationPartTypeList,
  PresentationPartTypeTable,
  PresentationPartTypeText,
  type PresentationSlide,
  PresentationLayoutOpening,
} from "../generated/presentationlist"
import { canShow } from "./canShow"
import { inline } from "./inline"
import { k, kShrinkOnly } from "./k"
import { SlideFrame } from "./SlideFrame"
import { Diagram, PartNote, Picture } from "./SlideMedia"
import { useSlideFit } from "./useSlideFit"

export interface SlideProps {
  slide: PresentationSlide
  presentationTitle: string
  number: number
  total: number
  /** Draws links as plain text, for a slide that sits inside a link of its own. */
  plainLinks?: boolean
  /** The address of the presentation's image with this name. */
  imageUrl: (src: string) => string
}

const titleStyle = { fontFamily: "condensed", fontWeight: "600", textWrap: "balance" } as const

/** A title size, in canvas pixels, that fitting can lower through --t. */
const t = (px: number) => `calc(${px}px * var(--t, 1))`

export function Slide({ slide, ...props }: SlideProps) {
  return (
    <SlideFrame>
      {slide.layout === PresentationLayoutOpening ? (
        <Opening slide={slide} />
      ) : (
        <Content slide={slide} {...props} />
      )}
    </SlideFrame>
  )
}

function Opening({ slide }: { slide: PresentationSlide }) {
  const root = useRef<HTMLDivElement>(null)
  useSlideFit(root, slide)
  return (
    // The one column is as wide as its words, which the title and the subtitle share.
    <Grid
      ref={root}
      templateColumns="minmax(0, auto)"
      justifyContent="start"
      alignContent="center"
      h="full"
      p="56px 72px"
    >
      <Box as="h1" {...titleStyle} fontSize={t(104)} lineHeight="1.02">
        {slide.title}
      </Box>
      {slide.subtitle && (
        <Box
          as="p"
          fontSize={t(34)}
          lineHeight="1.4"
          color="text.muted"
          mt="28px"
          maxW="820px"
          textWrap="pretty"
        >
          {slide.subtitle}
        </Box>
      )}
    </Grid>
  )
}

/** A part that cannot be shown counts: its note takes a picture's room. */
const isPicture = (part: PresentationPart) =>
  !canShow(part) ||
  part.type === PresentationPartTypeImage ||
  part.type === PresentationPartTypeDiagram

/** Equal widths, except that the only column with a picture takes the wider one. */
function columnWidths(columns: PresentationPart[][]) {
  const [left, right] = columns.map((parts) => parts.some(isPicture))
  if (columns.length === 2 && left !== right) {
    return left ? "minmax(0, 6fr) minmax(0, 5fr)" : "minmax(0, 5fr) minmax(0, 6fr)"
  }
  return `repeat(${columns.length || 1}, minmax(0, 1fr))`
}

function Content({
  slide,
  presentationTitle,
  number,
  total,
  plainLinks = false,
  imageUrl,
}: SlideProps) {
  const columns = slide.columns ?? []
  const root = useRef<HTMLDivElement>(null)
  const columnGrid = useRef<HTMLDivElement>(null)
  const onDrawn = useSlideFit(root, slide, columnGrid)
  return (
    <Grid
      ref={root}
      h="full"
      templateRows="auto minmax(0, 1fr) auto"
      templateColumns="minmax(0, 1fr)"
      p="56px 72px 32px"
      rowGap="36px"
    >
      <Box as="h2" {...titleStyle} fontSize={t(56)} lineHeight="1.1">
        {slide.title}
      </Box>
      <Grid
        ref={columnGrid}
        templateColumns={columnWidths(columns)}
        templateRows="minmax(0, 1fr)"
        gap="56px"
      >
        {columns.map((parts, i) => (
          <Flex
            // biome-ignore lint/suspicious/noArrayIndexKey: a column has no id and never moves
            key={i}
            data-testid="slide-column"
            // The parts' offsetTop counts from here.
            position="relative"
            direction="column"
            rowGap={k(28)}
            minW="0"
            minH="0"
          >
            {parts.map((part, j) => (
              <Part
                // A hand-edited part may be no object and have no id.
                key={part?.id ?? j}
                part={part}
                plainLinks={plainLinks}
                imageUrl={imageUrl}
                atStart={columns.length === 2}
                onDrawn={onDrawn}
              />
            ))}
          </Flex>
        ))}
      </Grid>
      <Flex
        as="footer"
        justify="space-between"
        gap="24px"
        mt="-8px"
        fontSize="18px"
        color="text.dim"
        fontVariantNumeric="tabular-nums"
      >
        <Box minW="0" truncate>
          {presentationTitle}
        </Box>
        <Box flexShrink="0">{`${number} / ${total}`}</Box>
      </Flex>
    </Grid>
  )
}

interface PartProps {
  part: PresentationPart
  plainLinks: boolean
  imageUrl: SlideProps["imageUrl"]
  atStart: boolean
  onDrawn: () => void
}

function Part({ part, plainLinks, imageUrl, atStart, onDrawn }: PartProps) {
  const draw = (source: string) => inline(source, plainLinks)
  if (!canShow(part))
    return (
      <PartNote atStart={atStart} mockPart="unknown-part">
        gx cannot show this part
      </PartNote>
    )
  switch (part.type) {
    case PresentationPartTypeText:
      return (
        <Flex direction="column" rowGap={k(28)}>
          {part.lead && (
            <Box as="p" fontSize={k(38)} lineHeight="1.35" textWrap="pretty">
              {draw(part.lead)}
            </Box>
          )}
          {part.text && (
            <Box as="p" fontSize={k(30)} lineHeight="1.5" color="text.muted" textWrap="pretty">
              {draw(part.text)}
            </Box>
          )}
        </Flex>
      )
    case PresentationPartTypeList:
      return <List items={part.items ?? []} ordered={part.ordered} draw={draw} />
    case PresentationPartTypeCards:
      return (
        <Grid autoFlow="column" autoColumns="minmax(0, 1fr)" gap="24px">
          {part.cards?.map((card, i) => (
            <Box
              // biome-ignore lint/suspicious/noArrayIndexKey: a card has no id and never moves
              key={i}
              bg="surface.raised"
              borderRadius="box"
              p="32px"
              minH={kShrinkOnly(300)}
            >
              <Box as="h3" {...titleStyle} fontSize={k(36)} lineHeight="1.2">
                {card.title}
              </Box>
              <Box as="p" fontSize={k(26)} lineHeight="1.45" color="text.muted" mt="14px">
                {draw(card.text)}
              </Box>
            </Box>
          ))}
        </Grid>
      )
    case PresentationPartTypeTable:
      return <Table head={part.head ?? []} rows={part.rows ?? []} draw={draw} />
    case PresentationPartTypeDiagram:
      return <Diagram source={part.source ?? ""} atStart={atStart} onDrawn={onDrawn} />
    case PresentationPartTypeImage:
      return (
        <Picture
          url={imageUrl(part.src ?? "")}
          alt={part.alt ?? ""}
          caption={part.caption}
          missing={part.problem === PresentationPartProblemMissingImage}
          atStart={atStart}
          onDrawn={onDrawn}
        />
      )
    default:
      return null
  }
}

type Draw = (source: string) => React.ReactNode

function List({ items, ordered, draw }: { items: string[]; ordered?: boolean; draw: Draw }) {
  const marker = ordered
    ? { content: "counter(item)", color: "tone.running.fg", ...titleStyle }
    : {
        content: '""',
        w: k(10),
        h: k(10),
        mt: k(15),
        borderRadius: "tiny",
        bg: "tone.running.fg",
      }
  return (
    <Flex
      as={ordered ? "ol" : "ul"}
      direction="column"
      rowGap={k(16)}
      listStyleType="none"
      fontSize={k(30)}
      lineHeight="1.35"
      css={{ counterReset: "item" }}
    >
      {items.map((item, i) => (
        <Grid
          as="li"
          // biome-ignore lint/suspicious/noArrayIndexKey: a list item has no id and never moves
          key={i}
          templateColumns={`${k(44)} minmax(0, 1fr)`}
          css={{ counterIncrement: "item" }}
          _before={marker}
        >
          <span>{draw(item)}</span>
        </Grid>
      ))}
    </Flex>
  )
}

function Table({ head, rows, draw }: { head: string[]; rows: string[][]; draw: Draw }) {
  return (
    <Box
      as="table"
      w="full"
      borderCollapse="collapse"
      fontSize={k(28)}
      lineHeight="1.35"
      textAlign="left"
    >
      <thead>
        <tr>
          {head.map((cell, i) => (
            <Box
              as="th"
              // biome-ignore lint/suspicious/noArrayIndexKey: a cell has no id and never moves
              key={i}
              p={`${k(12)} 24px ${k(12)} 0`}
              fontSize={k(22)}
              fontWeight="500"
              color="text.dim"
              textAlign="left"
            >
              {draw(cell)}
            </Box>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((row, r) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: a row has no id and never moves
          <tr key={r}>
            {row.map((cell, i) => (
              <Box
                as="td"
                // biome-ignore lint/suspicious/noArrayIndexKey: a cell has no id and never moves
                key={i}
                p={`${k(17)} 24px ${k(17)} 0`}
                borderTopWidth="1px"
                borderTopStyle="solid"
                borderColor="hairline"
                color="text.muted"
                _first={{ color: "text", fontWeight: "500" }}
              >
                {draw(cell)}
              </Box>
            ))}
          </tr>
        ))}
      </tbody>
    </Box>
  )
}
