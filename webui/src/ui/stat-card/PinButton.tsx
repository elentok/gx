import { chakra } from "@chakra-ui/react"
import { LuPin } from "react-icons/lu"

export function PinButton({
  id,
  title,
  pinned,
  onToggle,
}: {
  id: string
  title: string
  pinned: boolean
  onToggle: () => void
}) {
  return (
    <chakra.button
      type="button"
      aria-label={`${pinned ? "Unpin" : "Pin"} ${title}`}
      aria-pressed={pinned}
      data-pin-id={id}
      color={pinned ? "tone.running.fg" : "text.faint"}
      // The negative margin keeps the padded hit area from pushing the title down.
      p="2"
      m="-2"
      cursor="pointer"
      onClick={onToggle}
    >
      <LuPin size={16} fill={pinned ? "currentColor" : "none"} />
    </chakra.button>
  )
}
