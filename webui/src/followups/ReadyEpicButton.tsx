import { chakra } from "@chakra-ui/react"
import { useNavigate } from "react-router"
import type { ReadyEpicCount } from "../generated/followuplist"
import { epicHref } from "../hrefs"
import { GxMenu } from "../ui/menu/Menu"

const buttonProps = {
  type: "button" as const,
  display: "inline-flex",
  alignItems: "center",
  h: "40px",
  px: "4",
  borderWidth: "1px",
  borderColor: "border",
  borderRadius: "control",
  bg: "surface.raised",
  color: "text",
  fontSize: "md",
  fontWeight: "600",
  whiteSpace: "nowrap" as const,
  flexShrink: 0,
}

/** "Ready epic · 6": opens the one open Ready epic, or a menu of them; hidden with none. */
export function ReadyEpicButton({ epics }: { epics: ReadyEpicCount[] }) {
  const navigate = useNavigate()
  if (epics.length === 0) return null
  const total = epics.reduce((sum, e) => sum + e.follow_ups, 0)
  const label = `Ready epic · ${total}`
  if (epics.length === 1)
    return (
      <chakra.a data-mock-part="ready-epic" href={epicHref(epics[0].address)} {...buttonProps}>
        {label}
      </chakra.a>
    )
  return (
    <GxMenu
      trigger={
        <chakra.button data-mock-part="ready-epic" {...buttonProps}>
          {label}
        </chakra.button>
      }
      items={epics.map((e) => ({
        value: e.address,
        label: `${e.project} · ${e.address.slice(e.address.indexOf(":") + 1)}`,
        hint: e.full ? `${e.follow_ups} · Full` : String(e.follow_ups),
        inlineHint: true,
        onSelect: () => navigate(`/e/${e.address}`),
      }))}
    />
  )
}
