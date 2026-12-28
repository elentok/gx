import { Box, Text } from "@chakra-ui/react"
import { useEffect, useMemo, useState, type ReactNode } from "react"
import { useNavigate } from "react-router"
import { CardActionAnswer, CardKindDesign, type EpicListRow } from "../generated/server"
import { designHref } from "../hrefs"
import { titleHref } from "../epics/cardLinks"
import { isLive, RING_KIND, ringArc, ringProgress, ringTone } from "../epics/ring"
import { Button } from "../ui/button/Button"
import { ProgressRing } from "../ui/progress-ring/ProgressRing"
import { TextBox } from "../ui/text-box/TextBox"
import { fuzzyScore } from "./fuzzy"

/**
 * A Design opens on its Design page, a card whose Answer link the server set
 * opens there, any other card where its title points.
 */
export const jumpHref = (row: EpicListRow): string =>
  row.card_kind === CardKindDesign
    ? designHref(row.address)
    : (row.actions?.find((a) => a.kind === CardActionAnswer)?.link ?? titleHref(row))

/** One row of a row list. `href` is a hash link, such as `#/e/demo:blog`. */
export type ListRowData = {
  key: string
  title: string
  subtitle: string
  href: string
  /** The filter matches this text, case-insensitively. */
  searchText: string
  lead?: ReactNode
  trailing?: ReactNode
  /** A destructive action: the title takes the danger color. */
  danger?: boolean
  /** A small word before the trailing slot, such as a chord letter. */
  hint?: string
  current?: boolean
  /** Runs instead of following `href`. */
  onSelect?: () => void
}

export type ListSection = {
  key: string
  title: string
  rows: ListRowData[]
  /** Hidden while the filter is empty. */
  hiddenUntilSearch?: boolean
}

/** The rows that match, best match first; Array.sort is stable, so ties keep the caller's order. */
function rankRows(rows: ListRowData[], q: string): ListRowData[] {
  return rows
    .flatMap((r) => {
      const score = fuzzyScore(r.searchText, q)
      return score === null ? [] : [{ r, score }]
    })
    .sort((a, b) => a.score - b.score)
    .map((x) => x.r)
}

function visibleSections(sections: ListSection[], query: string): ListSection[] {
  const q = query.trim()
  return sections
    .map((s) => (q ? { ...s, rows: rankRows(s.rows, q) } : s))
    .filter((s) => s.rows.length > 0 && (q !== "" || !s.hiddenUntilSearch))
}

export function ListRow({
  row,
  active = false,
  onPick,
  id,
  twoLine = false,
  mockPart,
}: {
  row: ListRowData
  /** The keyboard cursor is on this row. */
  active?: boolean
  onPick?: () => void
  id?: string
  /** A fixed 60px row: the name, then a faint second line. The command palette leaves this off. */
  twoLine?: boolean
  /** The mock's name for this row, read by the look check. */
  mockPart?: string
}) {
  const current = row.current ?? false
  return (
    <Box
      id={id}
      data-mock-part={mockPart}
      role="option"
      className="group"
      aria-selected={active}
      aria-current={current ? "true" : undefined}
      data-current={current || undefined}
      display="flex"
      alignItems="center"
      gap="3"
      px="3"
      py="2"
      minH={twoLine ? "60px" : undefined}
      cursor="pointer"
      bg={active ? "surface" : undefined}
      _hover={{ bg: "surface" }}
      onClick={onPick}
    >
      {row.lead}
      <Box minW="0" flex="1">
        <Text
          fontFamily="condensed"
          fontSize="16px"
          fontWeight="600"
          lineClamp="1"
          data-danger={row.danger || undefined}
          color={row.danger ? "tone.paused.fg" : undefined}
        >
          {row.title}
          {current && (
            <Text as="span" ml="2" fontSize="13px" color="text.dim" fontWeight="400">
              current
            </Text>
          )}
        </Text>
        {row.subtitle && (
          <Text fontSize="13px" color={twoLine ? "text.faint" : "text.dim"} lineClamp="1">
            {row.subtitle}
          </Text>
        )}
      </Box>
      {row.hint && (
        <Text as="kbd" fontSize="13px" flex="none" color="text.faint">
          {row.hint}
        </Text>
      )}
      {row.trailing}
    </Box>
  )
}

/**
 * Line 2 of a jump row (the project, then where else it lives) and the text the filter matches.
 * `extra` is more searchable text, such as a ticket id.
 */
export function jumpText(
  title: string,
  project: string | undefined,
  where = "",
  extra = "",
): Pick<ListRowData, "subtitle" | "searchText"> {
  return {
    subtitle: [project, where].filter(Boolean).join(" · "),
    searchText: [title, project, extra, where].filter(Boolean).join(" "),
  }
}

export function epicRow(row: EpicListRow, current: boolean, where?: string): ListRowData {
  const kind = RING_KIND[row.card_kind ?? "implementation"]
  return {
    key: row.address,
    title: row.name,
    ...jumpText(row.name, row.project, where),
    href: jumpHref(row),
    current,
    lead: (
      <ProgressRing
        progress={ringProgress(row)}
        tone={ringTone(row)}
        arc={ringArc(row)}
        kind={kind}
        size="compact"
        live={isLive(row)}
      />
    ),
  }
}

/** An epic as a row; gallery cases render it on its own. */
export function JumpRow({
  row,
  current = false,
  active = false,
  onPick,
  id,
}: {
  row: EpicListRow
  current?: boolean
  active?: boolean
  onPick?: () => void
  id?: string
}) {
  return <ListRow row={epicRow(row, current)} active={active} onPick={onPick} id={id} twoLine />
}

export function Menu({
  sections: all,
  label,
  placeholder,
  footer,
  phone,
  floating,
  twoLine,
  empty,
  onClose,
}: {
  /** Shown in place of "No match" while there is nothing to list and no query. */
  empty?: ReactNode
  sections: ListSection[]
  label: string
  placeholder: string
  footer?: ListRowData
  phone: boolean
  /** Every row gets the two-line, 60px form (see `ListRow`). */
  twoLine?: boolean
  /** A popover near the top of the window instead of one hanging under its trigger. */
  floating?: boolean
  onClose: () => void
}) {
  const navigate = useNavigate()
  const [query, setQuery] = useState("")
  const [cursor, setCursor] = useState(0)
  const sections = useMemo(() => visibleSections(all, query), [all, query])
  const flat = [...sections.flatMap((s) => s.rows), ...(footer ? [footer] : [])]
  const pick = (row: ListRowData) => {
    onClose()
    if (row.onSelect) row.onSelect()
    else navigate(row.href.slice(1))
  }
  const activeId = flat[cursor] ? `jump-row-${cursor}` : undefined

  function onKeyDown(e: React.KeyboardEvent) {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault()
      if (flat.length === 0) return
      setCursor((c) => (c + (e.key === "ArrowDown" ? 1 : flat.length - 1)) % flat.length)
    } else if (e.key === "Enter") {
      e.preventDefault()
      if (flat[cursor]) pick(flat[cursor])
    }
  }

  useEffect(() => {
    document.getElementById(activeId ?? "")?.scrollIntoView?.({ block: "nearest" })
  }, [activeId])

  let index = 0
  return (
    <Box
      role="dialog"
      data-mock-part="palette"
      aria-label={label}
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius={phone ? undefined : "box"}
      display="flex"
      flexDirection="column"
      zIndex={phone || floating ? "modal" : "dropdown"}
      {...(phone
        ? {
            position: "fixed",
            inset: "0",
            p: "4",
            gap: "3",
            ...(twoLine ? { boxShadow: "lg" } : {}),
          }
        : floating
          ? {
              position: "fixed",
              top: "12vh",
              left: "50%",
              transform: "translateX(-50%)",
              w: "460px",
              maxW: "calc(100vw - 32px)",
              p: "3",
              gap: "2",
              boxShadow: "lg",
            }
          : {
              position: "absolute",
              top: "100%",
              left: "0",
              mt: "2",
              w: "440px",
              maxW: "calc(100vw - 32px)",
              p: "3",
              gap: "2",
            })}
    >
      <Box display="flex" alignItems="center" gap="2">
        <TextBox
          kind="search"
          label={label}
          hideLabel
          name="menu-query"
          autoFocus
          placeholder={placeholder}
          flex="1"
          value={query}
          role="combobox"
          data-mock-part="search"
          aria-expanded
          aria-controls="jump-list"
          aria-activedescendant={activeId}
          onChange={(e) => {
            setQuery(e.currentTarget.value)
            setCursor(0)
          }}
          onKeyDown={onKeyDown}
        />
        {phone && (
          <Button emphasis="ghost" tone="muted" onClick={onClose}>
            Close
          </Button>
        )}
      </Box>
      <Box
        id="jump-list"
        role="listbox"
        data-mock-part="list"
        overflowY="auto"
        maxH={phone ? undefined : "60vh"}
        flex={phone ? "1" : undefined}
      >
        {sections.length === 0 && !footer && (
          <Box px="3" py="2" color="text.muted">
            {(!query.trim() && empty) || "No match"}
          </Box>
        )}
        {sections.map((s) => (
          <Box key={s.key} role="group" aria-label={s.title}>
            <Text px="3" pt="2" fontSize="13px" color="text.dim" textTransform="uppercase">
              {s.title}
            </Text>
            {s.rows.map((row) => {
              const i = index++
              return (
                <ListRow
                  key={row.key}
                  id={`jump-row-${i}`}
                  mockPart={`row-${i + 1}`}
                  row={row}
                  twoLine={twoLine}
                  active={i === cursor}
                  onPick={() => pick(row)}
                />
              )
            })}
          </Box>
        ))}
        {footer && (
          <ListRow
            id={`jump-row-${index}`}
            row={footer}
            twoLine={twoLine}
            active={index === cursor}
            onPick={() => pick(footer)}
          />
        )}
      </Box>
    </Box>
  )
}
