import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import type { Window } from "../generated/server"
import type { SpendSession, Sessions } from "../generated/statsspend"
import { Button } from "../ui/button/Button"
import { chartColorVar } from "../ui/day-chart/DayChart"
import { Modal } from "../ui/modal/Modal"
import { TextBox } from "../ui/text-box/TextBox"
import { exactMoney } from "../ui/stat-card/format"
import { useDevice } from "../useWide"
import type { BarRef, FetchSessions } from "./spend"
import { type BarSlot, groupColor, groupLabel, type SplitBy, spikeTimes } from "./spendBars"
import { slotRange } from "./SpendTooltip"

const UNKNOWN = "Unknown sessions"

/** What a bar click opens: the bar for the read, and its range text for the header. */
export type OpenBar = {
  ref: BarRef
  range: string
  /** Names of the Agent group and Step filters that are on, for the header chips. */
  filters: string[]
  /** The spike chip's inputs: set only on a spike bar with a usual bar. */
  spike?: { total: number; usual: number }
}

/** The dialog's input for one bar activation; `slot.at` (ms) doubles as the React key. */
export function openBarOf(
  w: Window,
  slot: BarSlot,
  page: Pick<BarRef, "group" | "stepKey" | "steps" | "range"> & { stepName: string; by: SplitBy },
): OpenBar {
  const { group, stepKey, stepName, by, steps, range } = page
  return {
    range: slotRange(slot, w.bar_minutes >= 1440),
    filters: [group && groupLabel(w.harness, group), stepKey && stepName].filter(
      (f): f is string => !!f,
    ),
    spike:
      slot.spike && (w.usual_bar ?? 0) > 0
        ? { total: slot.total, usual: w.usual_bar ?? 0 }
        : undefined,
    ref: {
      harness: w.harness,
      limitId: w.limit_id,
      at: slot.at / 1000,
      group,
      split: by,
      stepKey,
      steps,
      range,
    },
  }
}

type Sort = "dollars" | "latest" | "name"
const SORTS: [Sort, string][] = [
  ["dollars", "Most $"],
  ["latest", "Latest"],
  ["name", "Name"],
]

/** Latest record time in ms, or null for the zero time the server sends when no record has one. */
const latestMs = (s: SpendSession) => {
  const t = Date.parse(s.latest)
  return Number.isNaN(t) || t <= 0 ? null : t
}

const nameOf = (s: SpendSession) => (s.id === "" ? UNKNOWN : s.name || s.id)

const byDollars = (a: SpendSession, b: SpendSession) => b.dollars - a.dollars

const COMPARE: Record<Sort, (a: SpendSession, b: SpendSession) => number> = {
  dollars: byDollars,
  name: (a, b) => nameOf(a).localeCompare(nameOf(b)) || byDollars(a, b),
  latest: (a, b) => {
    const x = latestMs(a)
    const y = latestMs(b)
    if (x === y) return byDollars(a, b)
    if (x === null) return 1
    if (y === null) return -1
    return y - x || byDollars(a, b)
  },
}

function Chip({
  tone,
  testId,
  children,
}: {
  tone: "running" | "waiting"
  testId: string
  children: string
}) {
  return (
    <Text
      as="span"
      py="2px"
      px="9px"
      borderRadius="full"
      fontSize="12px"
      color={`tone.${tone}.fg`}
      bg={`tone.${tone}.bg`}
      data-testid={testId}
    >
      {children}
    </Text>
  )
}

function Row({ row, harness, phone }: { row: SpendSession; harness: string; phone: boolean }) {
  const [expanded, setExpanded] = useState(false)
  const unknown = row.id === ""
  const label = unknown ? harness : groupLabel(harness, row.group)
  const name = nameOf(row)
  return (
    <Box as="li" py="2" borderTopWidth="1px" borderColor="border" data-testid="spend-session-row">
      <Box
        display="grid"
        gridTemplateColumns={phone ? "28px minmax(0,1fr) auto" : "28px minmax(0,1fr) auto auto"}
        alignItems="center"
        columnGap={phone ? "10px" : "3"}
        rowGap={phone ? "2px" : undefined}
        pl={phone ? "6px" : undefined}
        fontSize="14px"
      >
        <Button
          emphasis="ghost"
          tone="muted"
          aria-label={`Steps of ${name}`}
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
          px="0"
          minW="28px"
          h="28px"
        >
          {expanded ? "▾" : "▸"}
        </Button>
        <Box minW="0" overflowWrap="break-word">
          {row.link && !unknown ? (
            <chakra.a
              href={row.link}
              color="tone.running.fg"
              _hover={{ textDecoration: "underline" }}
            >
              {name}
            </chakra.a>
          ) : (
            <Text as="span" fontStyle={unknown ? "italic" : undefined}>
              {name}
            </Text>
          )}
        </Box>
        <Box
          display="flex"
          alignItems="center"
          gap="1"
          color="text.muted"
          fontSize="12.5px"
          order={phone ? 3 : undefined}
          gridColumn={phone ? "2 / -1" : undefined}
        >
          <Box
            w="8px"
            h="8px"
            borderRadius="tiny"
            bg={chartColorVar(groupColor(row.group))}
            data-part="group-swatch"
          />
          {label}
        </Box>
        <Text as="span" fontVariantNumeric="tabular-nums">
          {exactMoney(row.dollars)}
        </Text>
      </Box>
      {expanded && (
        <Box as="ul" listStyleType="none" m="0" pl="22px" fontSize="12.5px" color="text.muted">
          {row.steps.map((s) => (
            <Box
              as="li"
              key={s.key}
              display="flex"
              justifyContent="space-between"
              gap="3"
              data-testid="spend-session-step"
            >
              <span>{s.label}</span>
              <Text as="span" fontVariantNumeric="tabular-nums">
                {exactMoney(s.dollars)}
              </Text>
            </Box>
          ))}
        </Box>
      )}
    </Box>
  )
}

/**
 * The sessions behind one bar. A snapshot: it reads once when it mounts and never refreshes; the
 * person closes it and opens the bar again for new spend. Page state only, no address.
 */
export function SpendSessionsDialog({
  bar,
  fetchSessions,
  onClose,
}: {
  bar: OpenBar
  fetchSessions: FetchSessions
  onClose: () => void
}) {
  const phone = useDevice() === "phone"
  const [read, setRead] = useState<Sessions | "failed" | null>(null)
  // Local state: the dialog remounts on every open, so each open starts fresh.
  const [sort, setSort] = useState<Sort>("dollars")
  const [search, setSearch] = useState("")
  const opener = useRef(document.activeElement as HTMLElement | null)

  // Once per open: the bar is fixed for this mount, so the read never repeats.
  // biome-ignore lint/correctness/useExhaustiveDependencies: a snapshot, by design
  useEffect(() => {
    let live = true
    fetchSessions(bar.ref).then(
      (s) => live && setRead(s),
      () => live && setRead("failed"),
    )
    return () => {
      live = false
    }
  }, [])

  // Modal moves focus in but does not save the opener; focus goes back to the bar on close.
  useEffect(() => {
    const back = opener.current
    return () => back?.focus()
  }, [])

  const sessions = typeof read === "object" && read ? read : null
  const needle = search.trim().toLowerCase()
  const rows = sessions
    ? sessions.rows.filter((r) => nameOf(r).toLowerCase().includes(needle)).sort(COMPARE[sort])
    : []
  return (
    <Modal
      label="Sessions behind this bar"
      onClose={onClose}
      backdrop={{ p: phone ? "0" : "20px", ...{ "data-testid": "spend-sessions-scrim" } }}
      data-mock-part="session-dialog"
      data-fullscreen={phone || undefined}
      bg="surface.raised"
      borderRadius={phone ? "0" : "control"}
      borderWidth={phone ? "0" : undefined}
      p="14px"
      w="full"
      h={phone ? "full" : undefined}
      maxW={phone ? "full" : "760px"}
      overflowX="hidden"
      gap="3"
      _focus={{ outline: "none", boxShadow: "none" }}
      _focusVisible={{ outline: "none", boxShadow: "none" }}
    >
      <Box display="flex" alignItems="center" justifyContent="space-between" gap="3">
        <Text
          as="h4"
          m="0"
          fontFamily="inherit"
          fontSize={phone ? "15px" : "17px"}
          fontWeight="600"
          minW="0"
          whiteSpace={phone ? "nowrap" : undefined}
          overflow={phone ? "hidden" : undefined}
          textOverflow={phone ? "ellipsis" : undefined}
          data-testid="spend-sessions-header"
        >
          {sessions
            ? `${bar.range} · ${exactMoney(sessions.dollars)} · ${sessions.count} ${sessions.count === 1 ? "session" : "sessions"}`
            : bar.range}
        </Text>
        <Button
          emphasis="secondary"
          aria-label="Close"
          onClick={onClose}
          w="36px"
          h="36px"
          px="0"
          borderRadius="control"
          justifyContent="center"
          flexShrink={0}
        >
          ✕
        </Button>
      </Box>
      {(bar.filters.length > 0 || bar.spike) && (
        <Box display="flex" flexWrap="wrap" gap="2">
          {bar.filters.map((f) => (
            <Chip key={f} tone="running" testId="spend-filter-chip">
              {f}
            </Chip>
          ))}
          {bar.spike && (
            <Chip tone="waiting" testId="spend-spike-chip">
              {`▲ Spike · about ${spikeTimes(bar.spike.total, bar.spike.usual)}× the usual ${exactMoney(bar.spike.usual)} bar`}
            </Chip>
          )}
        </Box>
      )}
      {read === "failed" ? (
        <Text color="text.muted">Could not load sessions</Text>
      ) : !sessions ? (
        <Text color="text.dim">Loading sessions</Text>
      ) : (
        <>
          <Box
            display="flex"
            flexWrap={phone ? "nowrap" : "wrap"}
            gap="2"
            alignItems="center"
            // The input stays 16px on touch so iOS does not zoom; only the hint text matches the mock.
            css={phone ? { "& input::placeholder": { fontSize: "14px" } } : undefined}
            data-mock-part="session-tools"
          >
            <TextBox
              kind="search"
              name="session-search"
              label="Search sessions"
              hideLabel
              flex="1"
              minW={phone ? "0" : "140px"}
              placeholder="Search sessions"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
            <Box display="flex" gap="2" flexWrap="nowrap">
              {SORTS.map(([key, text]) => (
                <Button
                  key={key}
                  emphasis="secondary"
                  size="sm"
                  weight="regular"
                  h="26px"
                  px="10px"
                  minW="0"
                  fontSize="12px"
                  aria-pressed={sort === key}
                  onClick={() => setSort(key)}
                  borderRadius="full"
                  borderColor={sort === key ? "tone.running.fg" : "border"}
                  bg={sort === key ? "tone.running.bg" : "surface.raised"}
                >
                  {text}
                </Button>
              ))}
            </Box>
          </Box>
          {rows.length === 0 ? (
            <Text color="text.muted">No sessions match</Text>
          ) : (
            <Box
              as="ul"
              listStyleType="none"
              m="0"
              p="0"
              overflowY="auto"
              flex="1"
              data-mock-part="session-rows"
            >
              {rows.map((row) => (
                <Row key={row.id || UNKNOWN} row={row} harness={bar.ref.harness} phone={phone} />
              ))}
            </Box>
          )}
        </>
      )}
    </Modal>
  )
}
