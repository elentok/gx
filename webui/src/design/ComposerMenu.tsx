import { Box, chakra, Text } from "@chakra-ui/react"
import { LuClock, LuEllipsis, LuTrash2 } from "react-icons/lu"
import { Button } from "../ui/button/Button"
import { GxMenu, type MenuEntry } from "../ui/menu/Menu"

// A switch's look: a track with a knob, amber when on.
function Track({ on }: { on: boolean }) {
  const [w, h, knob] = [36, 20, 16]
  const pad = (h - knob) / 2
  return (
    <Box
      aria-hidden
      w={`${w}px`}
      h={`${h}px`}
      borderRadius="full"
      bg={on ? "tone.waiting.fg" : "border"}
      position="relative"
      flexShrink={0}
    >
      <Box
        position="absolute"
        top={`${pad}px`}
        left={`${on ? w - knob - pad : pad}px`}
        w={`${knob}px`}
        h={`${knob}px`}
        borderRadius="full"
        bg={on ? "surface" : "text.dim"}
      />
    </Box>
  )
}

export type AutoSwitch = {
  label: string
  description: string
  on: boolean
  disabled?: boolean
  onFlip?: () => void
}

// A switch row: label and description at the left edge every row shares, the switch at the right edge.
function SwitchRow({ s }: { s: AutoSwitch }) {
  return (
    <chakra.button
      type="button"
      role="switch"
      aria-checked={s.on}
      aria-label={`${s.label} ${s.on ? "on" : "off"}`}
      data-part="menu-switch"
      disabled={s.disabled}
      onClick={s.onFlip}
      display="flex"
      alignItems="center"
      justifyContent="space-between"
      gap="3"
      w="full"
      minH="48px"
      ps="3"
      pe="3"
      py="2"
      textAlign="left"
      cursor="pointer"
      _hover={{ bg: "surface" }}
      _disabled={{ opacity: 0.5, cursor: "default", pointerEvents: "none" }}
    >
      <Box>
        <Text fontWeight="600" fontSize="15px">
          {s.label}
        </Text>
        <Text fontSize="xs" color="text.muted">
          {s.description}
        </Text>
      </Box>
      <Track on={s.on} />
    </chakra.button>
  )
}

/**
 * The composer's own ⋯ menu: History where the session offers it, the Auto switches on a Design page.
 * With no row to show it renders nothing. A draft adds Remove draft.
 */
export function ComposerMenu({
  history,
  switches = [],
  onRemove,
  onCancel,
}: {
  history?: () => void
  switches?: AutoSwitch[]
  /** Remove draft (drafts only); opens the registry's confirm. */
  onRemove?: () => void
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
        ({ kind: "content", value: s.label, content: <SwitchRow s={s} /> }) satisfies MenuEntry,
    ),
    ...(onRemove
      ? [
          {
            value: "remove-draft",
            label: (
              <Box as="span" display="inline-flex" alignItems="center" gap="2">
                <LuTrash2 aria-hidden /> Remove draft
              </Box>
            ),
            onSelect: onRemove,
          } satisfies MenuEntry,
        ]
      : []),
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
