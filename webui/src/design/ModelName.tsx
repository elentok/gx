import { chakra } from "@chakra-ui/react"
import type { SessionInfo } from "../generated/server"
import { switchFocusTarget } from "../agents/promptFocus"
import { openModelPicker } from "../shell/modelPickerOpen"
import { headerButtonStyle } from "./headerButton"
import { LinkButton } from "./LinkButton"

/** The footer model name: the switcher button, or plain text while a switch runs. */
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
  return (
    <LinkButton
      data-testid="model-name-button"
      data-model-button={session.id}
      aria-label={`Open model picker: ${text}`}
      font="inherit"
      color="inherit"
      minW="0"
      style={headerButtonStyle}
      // A blur of the message box shrinks it, which moves this button away before the release.
      onMouseDown={(e) => e.preventDefault()}
      onClick={() => openModelPicker({ session, focusAfter: switchFocusTarget(session.id) })}
    >
      {/* The button is a flex box, which cannot show an ellipsis itself; its text can. */}
      <chakra.span truncate minW="0">
        {text}
      </chakra.span>
    </LinkButton>
  )
}
