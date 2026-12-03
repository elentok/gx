import { Box, chakra } from "@chakra-ui/react"
import type { ReactNode } from "react"

/** What the center column of a stepped page shows. */
export type ChatView = "status" | "questions" | "chat"

function SegButton({
  on,
  onClick,
  children,
}: {
  on: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <chakra.button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      flex="1"
      minH="40px"
      whiteSpace="nowrap"
      px="3"
      borderRadius="control"
      fontWeight="semibold"
      bg={on ? "surface" : "transparent"}
      color={on ? "text" : "text.muted"}
      boxShadow={on ? "0 0 0 1px {colors.border}" : "none"}
      fontSize="15px"
      cursor="pointer"
    >
      {children}
    </chakra.button>
  )
}

export function ViewSwitch({
  view,
  onView,
  withStatus,
  round,
  menu,
}: {
  view: ChatView
  onView: (view: ChatView) => void
  withStatus: boolean
  /** The open round's counts, which add the Questions segment. */
  round?: { answered: number; total: number }
  /** The ⋯ menu, here while the keyboard layout hides the title row. */
  menu?: ReactNode
}) {
  const tabs = (
    // The mock marks only a switch that has a Status segment.
    <Box
      data-mock-part={withStatus ? "view-switch" : undefined}
      role="group"
      aria-label={withStatus ? "Writing view" : "View"}
      display="flex"
      gap="3px"
      p="3px"
      flex="none"
      bg="surface.raised"
      borderRadius="box"
    >
      {withStatus && (
        <SegButton on={view === "status"} onClick={() => onView("status")}>
          Status
        </SegButton>
      )}
      {round && (
        <SegButton on={view === "questions"} onClick={() => onView("questions")}>
          Questions ({round.answered} of {round.total})
        </SegButton>
      )}
      <SegButton on={view === "chat"} onClick={() => onView("chat")}>
        Chat
      </SegButton>
    </Box>
  )
  if (!menu) return tabs
  return (
    <Box display="flex" alignItems="center" gap="2" flex="none">
      <Box flex="1" minW="0" display="flex">
        {tabs}
      </Box>
      {menu}
    </Box>
  )
}
