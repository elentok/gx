import { Box, chakra, Link, Text } from "@chakra-ui/react"
import { useState, type ReactNode } from "react"
import { useNavigate } from "react-router"
import { ClaudeGateNote } from "../page/claude/ClaudeGateNote"
import { useProjectClaudeGate } from "../claude/useClaudeGate"
import { projectOf } from "../diff/diffUrl"
import { ticketHref } from "../hrefs"
import { useWide } from "../useWide"
import { VerdictLine } from "../page/verdict/verdict"
import { LongRunningBadge } from "../page/LongRunningBadge"
import { Button } from "../ui/button/Button"
import { ItemMenu } from "../page/workspaces/itemActions"
import { HarnessLabel } from "../ui/harness-label/HarnessLabel"
import type { EpicDetailRow } from "./detail"
import { FixAgentDialog } from "../page/epic/FixAgentDialog"
import type { FixAgent } from "./fixAgent"
import {
  cardLook,
  type CardLook,
  idOf,
  indentMargin,
  isCancelled,
  isDoneOrCancelled,
  isRunning,
  rowChips,
  toneOf,
} from "./rows"

/** The card's right padding: clears the 24px "More actions" button at its top-right corner. */
const MENU_CLEARANCE = "40px"

const toneVar = (tone: string) => `var(--chakra-colors-tone-${tone}-fg)`

// A 30% arc on a faint track, spinning.
function Spinner() {
  return (
    <chakra.svg
      role="img"
      aria-label="Running"
      data-tone="running"
      viewBox="0 0 10 10"
      w="14px"
      h="14px"
      flexShrink={0}
      animation="spin 1.05s linear infinite"
      _motionReduce={{ animation: "none" }}
    >
      <circle cx="5" cy="5" r="4" fill="none" stroke="rgba(108,180,255,0.3)" strokeWidth="2" />
      <circle
        cx="5"
        cy="5"
        r="4"
        fill="none"
        stroke={toneVar("running")}
        strokeWidth="2"
        strokeLinecap="round"
        strokeDasharray="7.54 25.13"
      />
    </chakra.svg>
  )
}

// The done card's mark: a bare check, no circle.
function Check() {
  return (
    <chakra.svg
      role="img"
      aria-label="Done"
      data-tone="done"
      viewBox="0 0 12 12"
      w="16px"
      h="16px"
      flexShrink={0}
    >
      <path
        d="M2 6.5l2.7 2.7L10 3.3"
        fill="none"
        stroke={toneVar("done")}
        strokeWidth="2.2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </chakra.svg>
  )
}

// A ticket the rebase holds is waiting, whatever its status says. One left on the old base runs on.
const isHeld = (row: EpicDetailRow) =>
  !!row.rebase_label && row.rebase_label !== "running · old base"

function Dot({ row }: { row: EpicDetailRow }) {
  const held = isHeld(row)
  const tone = held ? "waiting" : toneOf(row)
  let mark: ReactNode
  if (!held && isRunning(row)) mark = <Spinner />
  else if (!held && isDoneOrCancelled(row) && !isCancelled(row)) mark = <Check />
  else
    mark = <Box as="span" data-dot w="10px" h="10px" borderRadius="full" bg={`tone.${tone}.fg`} />
  return (
    <Box
      as="span"
      data-mark
      flexShrink={0}
      display="inline-flex"
      w="16px"
      h="16px"
      alignItems="center"
      justifyContent="center"
    >
      {mark}
    </Box>
  )
}

const metaColor = (row: EpicDetailRow) => {
  if (isHeld(row)) return "tone.waiting.fg"
  if (isRunning(row)) return "tone.running.fg"
  return cardLook(row).kind === "note" ? "tone.paused.fg" : "text.dim"
}

// Wide: one row. Phone: the meta drops to a second line, indented under the title.
function Line({
  row,
  meta,
  wide,
  titleLink,
  bold,
}: {
  row: EpicDetailRow
  meta: string
  wide: boolean
  titleLink?: boolean
  bold?: boolean
}) {
  const chips = rowChips(row)
  const title = titleLink ? (
    <Link href={ticketHref(row.address)} color="inherit" display="inline">
      {row.title}
    </Link>
  ) : (
    row.title
  )
  // Done and cancelled cards are two lines on a phone even with no meta, so the list stays one height.
  const reserveLine = !wide && isDoneOrCancelled(row) && !meta
  const metaNode = (meta || reserveLine) && (
    <Text
      as="span"
      data-meta
      aria-hidden={reserveLine || undefined}
      fontSize="13px"
      color={metaColor(row)}
      whiteSpace="nowrap"
      flexShrink={0}
      // Wide, a long meta cuts off with an ellipsis instead of squeezing the title.
      maxW={wide ? "40%" : undefined}
      overflow="hidden"
      textOverflow="ellipsis"
      title={reserveLine ? undefined : meta}
      pl={wide ? undefined : "80px"}
    >
      {reserveLine ? " " : meta}
    </Text>
  )
  return (
    <Box
      display="flex"
      flexDirection={wide ? "row" : "column"}
      alignItems={wide ? "center" : "stretch"}
      gap={wide ? "12px" : "2px"}
      minW="0"
    >
      <Box
        display="flex"
        flexDirection="column"
        gap="2px"
        minW="0"
        flex={wide ? "1 1 0" : undefined}
      >
        <Box display="flex" alignItems="center" gap={wide ? "12px" : "10px"} minW="0">
          <Dot row={row} />
          <Text
            as="span"
            fontFamily="mono"
            fontSize="16px"
            color="text.dim"
            flexShrink={0}
            whiteSpace="nowrap"
            w={wide ? "48px" : "44px"}
          >
            {idOf(row.address)}
          </Text>
          <Text
            as="span"
            color={isCancelled(row) ? "text.dim" : isDoneOrCancelled(row) ? "text.muted" : "white"}
            data-title
            fontSize="16px"
            fontWeight={bold ? 500 : undefined}
            minW="0"
            flex="1 1 0"
            overflowWrap="anywhere"
          >
            {title}
          </Text>
          <LongRunningBadge of={row} />
        </Box>
        {chips && (
          <Box data-chips pl={wide ? "88px" : "80px"} minW="0">
            <HarnessLabel {...chips} dot />
          </Box>
        )}
      </Box>
      {metaNode}
    </Box>
  )
}

// On phones the card's buttons span the row at touch height.
const phoneButton = (wide: boolean) => (wide ? {} : { w: "100%", h: "44px" })

function CardFrame({
  row,
  wide,
  children,
}: {
  row: EpicDetailRow
  wide: boolean
  children: React.ReactNode
}) {
  // Done and cancelled cards are outline only.
  const folded = isDoneOrCancelled(row)
  return (
    <Box
      bg={folded ? undefined : "surface.raised"}
      borderWidth="1px"
      borderColor={
        folded ? "hairline.folded" : isRunning(row) ? "rgba(108,180,255,0.40)" : "hairline"
      }
      borderRadius="box"
      minH={wide ? (folded ? "44px" : "48px") : undefined}
      pl={wide ? "16px" : "14px"}
      pr={MENU_CLEARANCE}
      py={folded ? "9px" : "10px"}
      display="flex"
      alignItems="center"
    >
      <Box flex="1" minW="0">
        {children}
      </Box>
    </Box>
  )
}

// A needs-you or repair-paused ticket: the title is the link and its question or hint sits in a second row.
function NoteCard({
  row,
  meta,
  wide,
  note,
  fixAgent,
}: {
  row: EpicDetailRow
  meta: string
  wide: boolean
  note: Extract<CardLook, { kind: "note" }>
  fixAgent?: FixAgent
}) {
  const navigate = useNavigate()
  const [fixing, setFixing] = useState(false)
  const { answerPath, reviewLink } = note
  const projectGate = useProjectClaudeGate(projectOf(row.address))
  const gate = note.fix ? projectGate : undefined
  return (
    <Box
      bg="rgba(255,112,102,0.07)"
      borderWidth="1px"
      borderColor="rgba(255,112,102,0.35)"
      borderRadius="box"
      pl="16px"
      pr={MENU_CLEARANCE}
      py="12px"
      display="flex"
      flexDirection="column"
      gap="10px"
    >
      <Line row={row} meta={meta} wide={wide} titleLink bold />
      <Box
        data-note-row
        display="flex"
        flexDirection={wide ? "row" : "column"}
        alignItems={wide ? "center" : "stretch"}
        gap={wide ? "12px" : "10px"}
        pl={wide ? "88px" : "80px"}
      >
        {note.text && (
          <Text
            data-hint
            fontSize="14px"
            color="text.muted"
            flex={wide ? "1 1 0" : undefined}
            minW="0"
          >
            {note.text}
          </Text>
        )}
        {answerPath && (
          <Button
            tone="paused"
            size="sm"
            onClick={() => navigate(answerPath)}
            {...phoneButton(wide)}
          >
            Answer
          </Button>
        )}
        {reviewLink && (
          <Button
            tone="paused"
            size="sm"
            // The server sends a hash link; the router takes the path.
            onClick={() => navigate(reviewLink.slice(1))}
            {...phoneButton(wide)}
          >
            Review mocks
          </Button>
        )}
        {gate && <ClaudeGateNote gate={gate} />}
        {note.fix && (
          <Button
            tone="paused"
            size="sm"
            disabled={!!gate}
            onClick={() => setFixing(true)}
            {...phoneButton(wide)}
          >
            Fix it with an agent
          </Button>
        )}
      </Box>
      {fixing && (
        <FixAgentDialog
          prompt={row.fix_prompt ?? ""}
          request={{ address: row.address, state: row.state }}
          fixAgent={fixAgent}
          onClose={() => setFixing(false)}
        />
      )}
    </Box>
  )
}

// A ticket as one anchor to its page, or a NoteCard when it needs a person.
export function TicketCard({
  row,
  meta,
  indent,
  mockPart,
  fixAgent,
  verdict,
  plain,
}: {
  row: EpicDetailRow
  meta: string
  indent: number
  /** The design mock's name for this card, which the mock check selects it by. */
  mockPart?: string
  fixAgent?: FixAgent
  verdict?: string
  /** Plain text for the archive: no link and no note actions, since the ticket page reads only the active index. */
  plain?: boolean
}) {
  const look = cardLook(row)
  const wide = useWide()
  return (
    <Box
      data-indent={indent}
      data-mock-part={mockPart}
      data-tone={toneOf(row)}
      ml={indentMargin(indent, wide)}
      position="relative"
    >
      {/* A sibling of the link, not inside it: a button in an anchor is invalid and would navigate. */}
      <Box position="absolute" top="6px" right="6px" zIndex="1">
        <ItemMenu item={{ key: row.address, name: row.title, kind: "ticket" }} workspaces={[]} />
      </Box>
      {plain ? (
        <CardFrame row={row} wide={wide}>
          <Line row={row} meta={meta} wide={wide} />
        </CardFrame>
      ) : look.kind === "note" ? (
        <NoteCard row={row} meta={meta} wide={wide} note={look} fixAgent={fixAgent} />
      ) : (
        <Link
          href={ticketHref(row.address)}
          display="block"
          color="inherit"
          _hover={{ textDecoration: "none" }}
        >
          <CardFrame row={row} wide={wide}>
            <Line row={row} meta={meta} wide={wide} />
            {verdict && <VerdictLine text={verdict} pl={wide ? "88px" : "80px"} />}
          </CardFrame>
        </Link>
      )}
    </Box>
  )
}
