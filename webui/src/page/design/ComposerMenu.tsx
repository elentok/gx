import { Box } from "@chakra-ui/react"
import { LuClock, LuEllipsis } from "react-icons/lu"
import { Button } from "../../ui/button/Button"
import { GxMenu, type MenuEntry } from "../../ui/menu/Menu"

export type AutoSwitch = {
  label: string
  description: string
  on: boolean
  disabled?: boolean
  onFlip?: () => void
}

/**
 * The composer's own ⋯ menu: History where the session offers it, the Auto switches on a Design page.
 * With no row to show it renders nothing.
 */
export function ComposerMenu({
  history,
  switches = [],
  onCancel,
}: {
  history?: () => void
  switches?: AutoSwitch[]
  /** Cancel (the New chat sheet): discards the draft and closes. */
  onCancel?: () => void
}) {
  const items: MenuEntry[] = [
    ...(history
      ? [
          {
            value: "history",
            label: (
              <Box as="span" display="inline-flex" alignItems="center" gap="2">
                <LuClock aria-hidden /> History
              </Box>
            ),
            onSelect: history,
          } satisfies MenuEntry,
        ]
      : []),
    ...switches.map(
      (s) =>
        ({
          kind: "checkbox",
          value: s.label,
          label: s.label,
          hint: s.description,
          checked: s.on,
          disabled: s.disabled,
          indicator: "switch",
          closeOnSelect: false,
          onCheckedChange: () => s.onFlip?.(),
        }) satisfies MenuEntry,
    ),
    ...(onCancel
      ? [{ value: "cancel", label: "Cancel", onSelect: onCancel } satisfies MenuEntry]
      : []),
  ]
  if (items.length === 0) return null
  return (
    <GxMenu
      placement="bottom-end"
      arrow
      items={items}
      trigger={
        <Button
          emphasis="ghost"
          tone="muted"
          aria-label="Composer menu"
          title="Composer menu"
          w="32px"
          h="32px"
          minW="0"
          px="0"
          justifyContent="center"
          flex="none"
        >
          <LuEllipsis size={18} color="var(--chakra-colors-text-dim)" />
        </Button>
      }
    />
  )
}
