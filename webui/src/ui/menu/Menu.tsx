import { Box, Menu as ChakraMenu, Portal, Text, useMenuContext } from "@chakra-ui/react"
import { Fragment, useEffect, useRef, useState, type ReactElement, type ReactNode } from "react"
import { useWide } from "../../useWide"
import { useCloseSignal, useOnCloseSignal } from "../closeSignal"
import { lastInput } from "../inputModality"
import { focusTopDialog } from "../modal/layers"
import { MenuSwitch } from "./MenuSwitch"
import { PhoneMenu } from "./PhoneMenu"
import { useReportOpen } from "./useReportOpen"

interface ItemBase {
  /** Unique within the menu; also the key. */
  value: string
  label: ReactNode
  /** A smaller line under the label, or at the right edge with `inlineHint`. */
  hint?: ReactNode
  inlineHint?: boolean
  disabled?: boolean
  /** Why the item is disabled; shown as its hint and as its title. */
  disabledReason?: string
}

export interface ActionItem extends ItemBase {
  kind?: "action"
  danger?: boolean
  /** Marks the item that is the current choice (aria-current); false marks it as not current. */
  current?: boolean
  /** False keeps the menu open after the pick. */
  closeOnSelect?: boolean
  /** The design mock's name for this item, for the mock check. */
  mockPart?: string
  onSelect: () => void
}

export interface CheckboxItem extends ItemBase {
  kind: "checkbox"
  checked: boolean
  onCheckedChange: (checked: boolean) => void
  closeOnSelect?: boolean
  /** "switch" draws a switch at the right edge; label and `hint` stack at the left. */
  indicator?: "switch"
}

export interface RadioGroupItem {
  kind: "radio-group"
  /** Names the group; also the key. */
  value: string
  current: string
  onValueChange: (value: string) => void
  options: {
    value: string
    label: ReactNode
    hint?: ReactNode
    disabled?: boolean
  }[]
}

export interface SubmenuItem extends Omit<ItemBase, "disabled" | "disabledReason"> {
  kind: "submenu"
  items: MenuEntry[]
}

export interface SeparatorItem {
  kind: "separator"
}

/** A free-form row (a key-value block, a row with its own button). */
export interface ContentItem {
  kind: "content"
  value: string
  content: ReactNode
}

export type MenuEntry =
  | ActionItem
  | CheckboxItem
  | RadioGroupItem
  | SubmenuItem
  | SeparatorItem
  | ContentItem

/** Joins groups of entries into one list with a rule between non-empty groups. */
export function menuGroups(groups: MenuEntry[][]): MenuEntry[] {
  return groups
    .filter((g) => g.length > 0)
    .flatMap((g, i) => (i > 0 ? [{ kind: "separator" } as const, ...g] : g))
}

/** The one place item styling and focus state are drawn. */
const itemStyle = {
  cursor: "pointer",
  color: "text",
  ps: "3",
  fontWeight: "600",
  fontSize: "15px",
  _highlighted: { bg: "surface" },
  _disabled: { cursor: "not-allowed", color: "text.muted" },
} as const

function rowLayout(inlineHint?: boolean) {
  return inlineHint
    ? ({
        flexDirection: "row",
        alignItems: "center",
        justifyContent: "space-between",
        gap: "10px",
      } as const)
    : ({ flexDirection: "column", alignItems: "flex-start" } as const)
}

function Label({ item }: { item: ItemBase }) {
  const hint = item.disabled && item.disabledReason ? item.disabledReason : item.hint
  return (
    <>
      <Text as="span">{item.label}</Text>
      {hint && (
        <Text
          as="span"
          fontSize="xs"
          fontWeight="400"
          color="text.muted"
          // At the right edge the label wraps instead of the hint, as in the phone menu.
          {...(item.inlineHint && { flex: "none", whiteSpace: "nowrap" })}
          // The mock check skips the reason's wording: it comes from the server.
          data-mock-sample={(item as ActionItem).mockPart === "rebase-item" || undefined}
        >
          {hint}
        </Text>
      )}
    </>
  )
}

function Entry({ entry }: { entry: MenuEntry }) {
  switch (entry.kind) {
    case "separator":
      return <ChakraMenu.Separator bg="border" mx="1" my="1.5" />
    case "content":
      return <Box>{entry.content}</Box>
    case "checkbox":
      return (
        <ChakraMenu.CheckboxItem
          value={entry.value}
          checked={entry.checked}
          onCheckedChange={entry.onCheckedChange}
          closeOnSelect={entry.closeOnSelect}
          disabled={entry.disabled}
          title={entry.disabled ? entry.disabledReason : undefined}
          {...(entry.indicator === "switch" ? rowLayout(true) : rowLayout(entry.inlineHint))}
          {...itemStyle}
        >
          {entry.indicator === "switch" ? (
            <>
              <Box display="flex" flexDirection="column" alignItems="flex-start" minW="0">
                <Label item={entry} />
              </Box>
              <MenuSwitch on={entry.checked} />
            </>
          ) : (
            <>
              <Label item={entry} />
              {!entry.inlineHint && <ChakraMenu.ItemIndicator />}
            </>
          )}
        </ChakraMenu.CheckboxItem>
      )
    case "radio-group":
      return (
        <ChakraMenu.RadioItemGroup
          value={entry.current}
          onValueChange={(e) => entry.onValueChange(e.value)}
        >
          {entry.options.map((o) => (
            <ChakraMenu.RadioItem
              key={o.value}
              value={o.value}
              disabled={o.disabled}
              {...rowLayout(false)}
              {...itemStyle}
              ps="8"
            >
              <Label item={o} />
              <ChakraMenu.ItemIndicator />
            </ChakraMenu.RadioItem>
          ))}
        </ChakraMenu.RadioItemGroup>
      )
    case "submenu":
      return (
        <ChakraMenu.Root
          positioning={{ placement: "right-start", gutter: 2 }}
          lazyMount
          unmountOnExit
        >
          <ChakraMenu.TriggerItem {...rowLayout(true)} {...itemStyle}>
            {entry.inlineHint ? (
              <>
                <Text as="span">{entry.label}</Text>
                <Box display="flex" alignItems="center" gap="2" minW="0">
                  {entry.hint && (
                    <Text as="span" fontSize="xs" fontWeight="400" color="text.muted">
                      {entry.hint}
                    </Text>
                  )}
                  <Text as="span" aria-hidden>
                    ›
                  </Text>
                </Box>
              </>
            ) : (
              <>
                <Box display="flex" flexDirection="column" alignItems="flex-start">
                  <Label item={entry} />
                </Box>
                <Text as="span" aria-hidden>
                  ›
                </Text>
              </>
            )}
          </ChakraMenu.TriggerItem>
          <Panel entries={entry.items} mockPart="submenu" />
        </ChakraMenu.Root>
      )
    default:
      return (
        <ChakraMenu.Item
          value={entry.value}
          closeOnSelect={entry.closeOnSelect}
          disabled={entry.disabled}
          title={entry.disabled ? entry.disabledReason : undefined}
          aria-current={entry.current}
          data-mock-part={entry.mockPart}
          onClick={entry.disabled ? undefined : entry.onSelect}
          {...rowLayout(entry.inlineHint)}
          {...itemStyle}
          {...(entry.danger && { color: "tone.paused.fg" })}
        >
          <Label item={entry} />
        </ChakraMenu.Item>
      )
  }
}

/** Portalled so a scrolling container (the sidebar) cannot clip the menu or its submenus. */
function Panel({
  entries,
  arrow,
  mockPart,
}: {
  entries: MenuEntry[]
  arrow?: boolean
  mockPart: "menu" | "submenu"
}) {
  const { open, getPositionerProps } = useMenuContext()
  // The side the panel opens on, after any flip; the triangle sits on the opposite edge, facing the button.
  const side = (getPositionerProps() as Record<string, unknown>)["data-side"]
  return (
    <Portal>
      <ChakraMenu.Positioner>
        <ChakraMenu.Content
          // Zag focuses the content a frame after a pointer move and never cancels it. When that frame is late, the
          // menu is already closing: focus would drop to the body as it unmounts, so a field gets it back.
          // A trigger gets it too, without a ring after a pointer pick (a browser that ignores `focusVisible` shows
          // one; accepted). `inert` would draw the ring as well.
          // Another menu's panel does not: two closing panels would pass focus back and forth until the stack overflows.
          onFocus={(e) => {
            if (open || e.target !== e.currentTarget) return
            const from = e.relatedTarget as HTMLElement | null
            if (!from || from.matches('[data-scope="menu"][data-part="content"]')) return
            if (!from.matches('[data-part="trigger"]')) return from.focus()
            const focusVisible = lastInput() !== "pointer"
            from.focus({ focusVisible, preventScroll: true } as FocusOptions)
          }}
          data-mock-part={mockPart}
          bg="surface.raised"
          borderWidth="1px"
          borderColor="border"
          minW="280px"
          css={{
            "--arrow-size": "10px",
            "--arrow-background": "var(--chakra-colors-surface-raised)",
          }}
        >
          {arrow && (
            // No `data-part` override: Zag finds the arrow by `[data-part=arrow]` to place it on the button.
            <ChakraMenu.Arrow data-arrow-edge={side === "top" ? "bottom" : "top"}>
              <ChakraMenu.ArrowTip borderColor="border" />
            </ChakraMenu.Arrow>
          )}
          {entries.map((e, i) => (
            <Fragment key={"value" in e ? e.value : `sep-${i}`}>
              <Entry entry={e} />
            </Fragment>
          ))}
        </ChakraMenu.Content>
      </ChakraMenu.Positioner>
    </Portal>
  )
}

/**
 * The shared menu. `trigger` is one element (a button) and names the menu: its accessible name
 * becomes the menu's. Changing `closeSignal` closes the menu, so a parent can close every menu
 * opened from it.
 */
export function GxMenu(props: MenuProps) {
  const inherited = useCloseSignal()
  const all = { ...props, closeSignal: props.closeSignal ?? inherited }
  // On a phone the menu is an anchored popover with in-place submenus; placement is a desktop concern.
  return useWide() ? <WideMenu {...all} /> : <PhoneMenu {...all} />
}

export interface MenuProps {
  trigger: ReactElement
  items: MenuEntry[]
  onClosed?: () => void
  /** True while the menu is open, false once it closes or unmounts. */
  onOpenChange?: (open: boolean) => void
  closeSignal?: unknown
  placement?: "bottom-end" | "bottom-start" | "top-end" | "top-start"
  /** Keeps the panel inside this element instead of the viewport (a narrow sidebar on a tablet). */
  boundary?: () => Element
  /** Draws a pointer triangle toward the trigger (wide menus only; a phone menu is a dimmed sheet). */
  arrow?: boolean
}

const SETTLE_MS = 2000

/**
 * Zag returns focus to the trigger after a close and offers no way to skip it, at a moment it does
 * not announce. For a short while, a dialog the pick opened takes back any focus that lands outside it:
 * its first text field where it marks one (tablet and desktop), else the panel.
 */
function keepFocusInDialog(): () => void {
  const takeBack = (e: FocusEvent) => focusTopDialog(e.target as Node)
  const stop = () => {
    clearTimeout(timer)
    document.removeEventListener("focusin", takeBack)
    document.removeEventListener("pointerdown", stop, true)
    document.removeEventListener("keydown", stop, true)
  }
  // The return can land late under load, so the window ends when the person acts, not only on a timer.
  const timer = setTimeout(stop, SETTLE_MS)
  document.addEventListener("focusin", takeBack)
  document.addEventListener("pointerdown", stop, true)
  document.addEventListener("keydown", stop, true)
  return stop
}

function WideMenu({
  trigger,
  items,
  onClosed,
  onOpenChange,
  closeSignal,
  placement = "bottom-end",
  boundary,
  arrow,
}: MenuProps) {
  const [open, setOpen] = useState(false)
  useReportOpen(open, onOpenChange)
  useOnCloseSignal(closeSignal, () => setOpen(false))
  // Only one window is live at a time, and unmount ends it: a timer left after the page is gone throws.
  const endWindow = useRef<() => void>(undefined)
  useEffect(() => () => endWindow.current?.(), [])
  return (
    <ChakraMenu.Root
      open={open}
      lazyMount
      unmountOnExit
      loopFocus
      positioning={{ placement, boundary }}
      onOpenChange={(e) => {
        setOpen(e.open)
        if (e.open) return
        // Not gated on the dialog being mounted yet: its layer registers in an effect, after this runs.
        endWindow.current?.()
        endWindow.current = keepFocusInDialog()
        onClosed?.()
      }}
    >
      <ChakraMenu.Trigger asChild>{trigger}</ChakraMenu.Trigger>
      <Panel entries={items} arrow={arrow} mockPart="menu" />
    </ChakraMenu.Root>
  )
}
