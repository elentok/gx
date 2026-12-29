import { chakra, Text } from "@chakra-ui/react"
import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react"
import { LuCheck, LuChevronLeft, LuChevronRight } from "react-icons/lu"
import { useConfirmRequest } from "../../actions/confirmRequest"
import { inScratchpad } from "../../scratchpad/mark"
import { useIsTopLayer } from "../../ui/modal/layers"
import { TextBox } from "../../ui/text-box/TextBox"
import { useDevice } from "../../useWide"
import { filterPickerList, type PickerList, type PickerRow } from "../../shell/modelPickerList"
import { useViewportMaxHeight } from "../../shell/useViewportMaxHeight"

export type PopoverHarness = "claude" | "codex"

/** The row above the models: a draft's "Default" or nothing for a chat. `dim` is the model it stands for. */
export type TopRow = { label: string; dim?: string }

/** `"top"` is the top row; otherwise the picked model. */
export type PopoverPick = PickerRow | "top"

export type ModelPopoverProps = {
  list: PickerList
  /** The id of the current or picked model; `null` means the top row is the pick. */
  selectedId: string | null
  effort: string
  topRow?: TopRow
  /** Rows right below the top row (New session's tiers); hidden while the filter has text. `on` checks the row and unchecks the top row. */
  tierRows?: { id: string; label: string; on: boolean }[]
  onTier?: (id: string) => void
  /** The model the top row stands for: the effort stepper steps its levels while the top row is the pick. */
  topId?: string
  /** The effort a row runs with for the wanted effort (`effortFor` in modelPickerList). */
  effortFor: (row: PickerRow, wanted: string) => string
  onApply: (pick: PopoverPick, effort: string) => void
  /** The list is loading or failed: only the top row and the current model show. */
  unavailable?: boolean
  /** `false` where nothing is running (drafts, Settings): the pick shows its check only. */
  tagCurrent?: boolean
  /** An empty `effort` means none is known: the stepper shows "Agent default". */
  onEffort?: (effort: string) => void
  /** Drafts only: shows the Harness tabs for this harness. The component does not switch lists. */
  harness?: PopoverHarness
  onHarness?: (harness: PopoverHarness) => void
  onClose?: () => void
  /** The levels the stepper offers while no model is picked (the top row is the pick). */
  noModelEfforts?: string[]
  /** What an empty effort reads as; "Agent default" when absent. */
  emptyEffortLabel?: string
  /** Where focus goes when the popover closes, when it names a target; else the button that opened the popover when absent. */
  applyFocus?: () => HTMLElement | null
  /** Focus the filter on a phone too; by default a phone focuses the body so the keyboard stays down. `false` keeps the body focused on desktop too. */
  focusFilter?: boolean
  /** The caller's own dialog is named "Choose model", so this root drops its dialog role instead of nesting a second one. */
  insideDialog?: boolean
  /** Shown between the filter and the list (the newer-model banner). */
  banner?: ReactNode
  /** Disables the filter, rows and stepper; the caller shows why. */
  disabled?: boolean
  /** Rendered last inside the picker, as the mock holds its switch bar. */
  footer?: ReactNode
  /** Settings only: adds a `Use "<text>"` row for filter text that matches no model id. `filter` anchors the confirm. */
  onUseText?: (text: string, filter: HTMLElement) => void
}

const HARNESSES: { id: PopoverHarness; label: string }[] = [
  { id: "claude", label: "Claude" },
  { id: "codex", label: "Codex" },
]

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

const rowStyle = {
  display: "flex",
  alignItems: "center",
  gap: "2",
  w: "full",
  textAlign: "left",
  px: "2.5",
  minH: "9",
  borderRadius: "control",
  fontSize: "sm",
} as const

/** The name inside a row: it takes the room, and a tag beside it sits on its baseline. */
const labelStyle = {
  flex: "1 1 0%",
  minW: "0",
  display: "flex",
  alignItems: "baseline",
  gap: "2",
} as const

function RowCheck() {
  return (
    <chakra.span color="tone.running.fg" display="flex" flexShrink="0">
      <LuCheck size={16} aria-hidden />
    </chakra.span>
  )
}

/** The shared model popover: filter, flat list with More/Fewer, top row and Up/Down/Enter. */
export function ModelPopover({
  list,
  selectedId,
  effort,
  topRow,
  topId,
  tierRows,
  onTier,
  effortFor,
  onApply,
  unavailable,
  tagCurrent = true,
  onEffort,
  harness,
  onHarness,
  onClose,
  noModelEfforts,
  emptyEffortLabel = "Agent default",
  applyFocus,
  focusFilter,
  insideDialog,
  banner,
  disabled,
  footer,
  onUseText,
}: ModelPopoverProps) {
  const [query, setQuery] = useState("")
  // The Use-text confirm opens over the picker: its Escape and clicks must not close the picker.
  const confirming = useConfirmRequest() !== null
  const typed = query.trim()
  const showUseText = !!onUseText && typed !== "" && !list.rows.some((r) => r.id === typed)
  const [expanded, setExpanded] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const filtering = query.trim() !== ""
  const phone = useDevice() === "phone"
  const isTop = useIsTopLayer()
  const [opener] = useState(() => document.activeElement as HTMLElement | null)
  const back = useRef({ opener, applyFocus })
  back.current = { opener, applyFocus }
  useViewportMaxHeight(root)

  // On a phone the body takes focus, so the keyboard does not cover the list.
  useEffect(() => {
    if (!(focusFilter ?? !phone)) root.current?.focus()
  }, [phone, focusFilter])

  useEffect(
    () => () => {
      const { opener: from, applyFocus: after } = back.current
      ;(after?.() ?? from)?.focus()
    },
    [],
  )

  // The popover is not a modal, so Escape and clicks are watched on the document.
  useEffect(() => {
    if (!onClose || confirming) return
    const key = (e: globalThis.KeyboardEvent) => {
      if (e.key === "Escape" && isTop() && !inScratchpad(e.target)) onClose()
    }
    const down = (e: MouseEvent) => {
      if (!root.current?.contains(e.target as Node)) onClose()
    }
    document.addEventListener("keydown", key)
    document.addEventListener("mousedown", down)
    return () => {
      document.removeEventListener("keydown", key)
      document.removeEventListener("mousedown", down)
    }
  }, [onClose, isTop, confirming])

  const picked = list.rows.find((r) => r.id === (selectedId ?? topId))
  const levels = picked ? picked.efforts : (noModelEfforts ?? [])
  const level = picked ? effortFor(picked, effort) : effort
  const showEffort = levels.length > 0 || (!picked && effort === "")
  const stepEffort = (delta: number) => {
    const next = levels[(level ? levels.indexOf(level) : -1) + delta]
    if (next) onEffort?.(next)
  }

  const shown = useMemo(() => {
    let base: PickerList = list
    if (unavailable) {
      base = { rows: list.rows, short: list.rows.filter((r) => r.current), hidden: [] }
    } else {
      // The picked row stays listed after "Fewer models", as the current model does.
      const keep = list.hidden.find((r) => r.id === selectedId)
      if (keep) {
        base = {
          ...list,
          short: [...list.short, keep],
          hidden: list.hidden.filter((r) => r !== keep),
        }
      }
    }
    return filterPickerList(base, query)
  }, [list, query, unavailable, selectedId])
  const rows = filtering || expanded ? [...shown.short, ...shown.hidden] : shown.short
  const moreLabel = expanded ? "Fewer models" : `More models (${shown.hidden.length})`
  const showMore = !filtering && shown.hidden.length > 0

  const apply = (pick: PopoverPick) => {
    onApply(pick, pick === "top" ? effort : effortFor(pick, effort))
  }

  const onKeyDown = (e: KeyboardEvent) => {
    const items = [...(root.current?.querySelectorAll<HTMLElement>("[data-nav]") ?? [])]
    const at = items.indexOf(document.activeElement as HTMLElement)
    const target = e.target as HTMLElement
    if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
      const dir = e.key === "ArrowRight" ? 1 : -1
      if (target.getAttribute("role") === "tab") {
        e.preventDefault()
        const tabs = [...(root.current?.querySelectorAll<HTMLElement>("[role=tab]") ?? [])]
        tabs[(tabs.indexOf(target) + dir + tabs.length) % tabs.length]?.focus()
      } else if (
        !filtering &&
        (target.getAttribute("role") === "radio" || target.getAttribute("name") === "model-filter")
      ) {
        e.preventDefault()
        stepEffort(dir)
      }
    } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault()
      const next = Math.min(items.length - 1, Math.max(0, at + (e.key === "ArrowDown" ? 1 : -1)))
      items[next]?.focus()
    } else if (e.key === "Enter") {
      if (at === 0) {
        if (filtering && rows[0]) {
          e.preventDefault()
          apply(rows[0])
        }
      } else if (at > 0) {
        e.preventDefault()
        items[at].click()
      }
    }
  }

  const radio = (
    on: boolean,
    onClick: () => void,
    key: string,
    children: ReactNode,
    dim = false,
    mockPart?: string,
    highlight = false,
  ) => (
    <chakra.button
      key={key}
      type="button"
      data-mock-part={mockPart}
      role="radio"
      aria-checked={on}
      disabled={disabled}
      data-nav
      onClick={onClick}
      color={dim ? "text.faint" : "text"}
      bg={highlight ? "sidebar.selected" : undefined}
      _hover={{ bg: highlight ? "sidebar.selected" : "sidebar.hover" }}
      {...rowStyle}
    >
      {children}
    </chakra.button>
  )

  return (
    <chakra.div
      ref={root}
      data-mock-part="model-picker"
      role={insideDialog ? undefined : "dialog"}
      aria-label={insideDialog ? undefined : "Choose model"}
      tabIndex={-1}
      onKeyDown={onKeyDown}
      display="flex"
      flexDirection="column"
      minH="0"
      outline="none"
    >
      <chakra.div data-mock-part="picker-filter" mx="3" mt="3">
        <TextBox
          kind="search"
          label="Filter models"
          hideLabel
          name="model-filter"
          data-nav
          autoFocus={focusFilter ?? !phone}
          placeholder="Filter models…"
          value={query}
          onChange={(e) => setQuery(e.currentTarget.value)}
          disabled={disabled}
        />
      </chakra.div>
      {banner}
      <chakra.div role="radiogroup" aria-label="Model" px="1.5" py="2" overflowY="auto" minH="0">
        {topRow &&
          radio(
            selectedId === null && !tierRows?.some((t) => t.on),
            () => apply("top"),
            "top",
            <>
              <chakra.span {...labelStyle}>
                {topRow.label}
                {topRow.dim && (
                  <chakra.span fontSize="xs" color="text.faint">
                    {topRow.dim}
                  </chakra.span>
                )}
              </chakra.span>
              {selectedId === null && !tierRows?.some((t) => t.on) && <RowCheck />}
            </>,
            false,
            "latest-model",
          )}
        {!filtering &&
          tierRows?.map((t) =>
            radio(
              t.on,
              () => onTier?.(t.id),
              `tier-${t.id}`,
              <>
                <chakra.span {...labelStyle}>{t.label}</chakra.span>
                {t.on && <RowCheck />}
              </>,
              false,
              `tier-row-${t.id}`,
            ),
          )}
        {rows.length === 0 && filtering && !showUseText && (
          <Text px="2.5" py="2" fontSize="sm" color="text.dim">
            No model matches.
          </Text>
        )}
        {rows.map((r) => {
          const on = r.id === selectedId
          return radio(
            on,
            () => apply(r),
            r.id,
            <>
              <chakra.span {...labelStyle}>{r.label}</chakra.span>
              {tagCurrent && r.current && (
                <chakra.span fontSize="xs" color="text.faint">
                  current
                </chakra.span>
              )}
              {on && <RowCheck />}
            </>,
            r.outdated || (tagCurrent && r.current),
            undefined,
            on && !r.current,
          )
        })}
        {showUseText &&
          radio(
            false,
            () => {
              const filter = root.current?.querySelector<HTMLElement>("[name=model-filter]")
              if (filter) onUseText(typed, filter)
            },
            "use-text",
            <chakra.span {...labelStyle}>{`Use "${typed}"`}</chakra.span>,
            false,
            "use-text",
          )}
        {showMore && (
          <chakra.button
            type="button"
            data-nav
            data-mock-part="more-models"
            disabled={disabled}
            onClick={() => setExpanded((v) => !v)}
            display="flex"
            alignItems="center"
            w="full"
            px="2.5"
            h="8"
            fontSize="xs"
            color="text.dim"
            textAlign="left"
            _hover={{ color: "text" }}
          >
            {moreLabel}
          </chakra.button>
        )}
      </chakra.div>
      {(showEffort || harness) && (
        <chakra.div borderTopWidth="1px" borderColor="hairline" p="6px">
          {showEffort && (
            <chakra.div data-mock-part="effort" {...footRow} px="2.5">
              <chakra.span color="text.dim" flex="1">
                Effort
              </chakra.span>
              <chakra.div data-testid="effort-stepper" display="flex" alignItems="center" gap="1">
                {levels.length > 0 && (
                  <chakra.button
                    type="button"
                    aria-label="Lower effort"
                    {...arrowStyle}
                    disabled={disabled || !level || levels.indexOf(level) === 0}
                    onClick={() => stepEffort(-1)}
                  >
                    <LuChevronLeft size={16} />
                  </chakra.button>
                )}
                {level ? (
                  <chakra.span minW="52px" textAlign="center">
                    {cap(level)}
                  </chakra.span>
                ) : (
                  <chakra.span color="text.faint" minW="52px" textAlign="center">
                    {emptyEffortLabel}
                  </chakra.span>
                )}
                {levels.length > 0 && (
                  <chakra.button
                    type="button"
                    aria-label="Higher effort"
                    {...arrowStyle}
                    disabled={disabled || levels.indexOf(level) === levels.length - 1}
                    onClick={() => stepEffort(1)}
                  >
                    <LuChevronRight size={16} />
                  </chakra.button>
                )}
              </chakra.div>
            </chakra.div>
          )}
          {harness && (
            <chakra.div data-mock-part="harness-row" {...footRow} px="2.5">
              <chakra.span color="text.dim" flex="1">
                Harness
              </chakra.span>
              <chakra.div
                data-mock-part="harness"
                role="tablist"
                aria-label="Harness"
                display="flex"
                gap="1"
              >
                {HARNESSES.map((h) => (
                  <chakra.button
                    key={h.id}
                    type="button"
                    role="tab"
                    aria-selected={h.id === harness}
                    onClick={() => onHarness?.(h.id)}
                    px="2.5"
                    h="7"
                    fontSize="sm"
                    borderRadius="control"
                    fontWeight={h.id === harness ? "600" : "400"}
                    color={h.id === harness ? "text" : "text.dim"}
                    bg={h.id === harness ? "rgba(108, 180, 255, 0.24)" : undefined}
                  >
                    {h.label}
                  </chakra.button>
                ))}
              </chakra.div>
            </chakra.div>
          )}
        </chakra.div>
      )}
      {footer}
    </chakra.div>
  )
}

const arrowStyle = {
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
  w: "7",
  h: "7",
  borderRadius: "control",
  color: "text.dim",
} as const

/** The Effort and Harness rows: a dim label, the control at the right. */
const footRow = {
  display: "flex",
  alignItems: "center",
  gap: "2",
  minH: "9",
  px: "2.5",
  fontSize: "sm",
} as const
