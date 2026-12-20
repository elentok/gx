import { chakra } from "@chakra-ui/react"
import type { SessionInfo } from "../generated/server"
import { openModelPicker } from "../shell/modelPickerOpen"
import { headerButtonStyle } from "./headerButton"
import { LinkButton } from "./LinkButton"
import { OutdatedModel } from "./OutdatedModel"

/** The footer model name: the outdated popover, the picker button, or plain text. */
export function ModelName({
  session,
  text,
  switching,
}: {
  session: SessionInfo
  text: string
  switching: boolean
}) {
  const plain = (
    <chakra.span truncate minW="0">
      {text}
    </chakra.span>
  )
  if (switching) return plain
  if (session.latest_model) return <OutdatedModel session={session} text={text} />
  if (session.design) return plain
  return (
    <LinkButton
      data-testid="model-name-button"
      font="inherit"
      color="inherit"
      minW="0"
      style={headerButtonStyle}
      _hover={{ textDecoration: "underline" }}
      onClick={() => openModelPicker({ session })}
    >
      {/* The button is a flex box, which cannot show an ellipsis itself; its text can. */}
      <chakra.span truncate minW="0">
        {text}
      </chakra.span>
    </LinkButton>
  )
}
