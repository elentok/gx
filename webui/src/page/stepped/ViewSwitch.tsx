import { Box, chakra } from "@chakra-ui/react"
import type { ReactNode } from "react"

/** What the center column of a stepped page shows. */
export type ChatView = "status" | "questions" | "slices" | "chat" | "slides"

// An amber light that circles the border. The fill is a background too, so the gradient shows in the border only.
const waitingLight = {
  background:
    "linear-gradient({colors.surface.raised}, {colors.surface.raised}) padding-box, " +
    "conic-gradient(from var(--gx-orbit-angle), {colors.border} 0deg 200deg, " +
    "{colors.tone.waiting.fg} 320deg, {colors.border} 360deg) border-box",
  animation: "orbit 3s linear infinite",
  _motionReduce: { animation: "none" },
}

function SegButton({
  on,
  waiting,
  tight,
  onClick,
  children,
}: {
  /** Less side padding, so a presentation's three tabs and its menu fit a phone. */
  tight?: boolean
  on: boolean
  waiting?: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <chakra.button
      type="button"
      aria-pressed={on}
      data-waiting={waiting ? "" : undefined}
      data-mock-part={waiting ? "waiting-tab" : undefined}
      onClick={onClick}
      flex="1"
      minH="40px"
      whiteSpace="nowrap"
      px={tight ? "2" : "3"}
      // On every segment, so a lit one is no wider than the others.
      border="1px solid transparent"
      borderRadius="control"
      fontWeight="semibold"
      bg={on ? "surface" : "transparent"}
      color={on ? "text" : "text.muted"}
      boxShadow={on ? "0 0 0 1px {colors.border}" : "none"}
      fontSize="15px"
      cursor="pointer"
      {...(waiting ? waitingLight : undefined)}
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
  slices,
  slides,
  waiting,
  menu,
}: {
  view: ChatView
  onView: (view: ChatView) => void
  withStatus: boolean
  /** The open round's counts, which add the Questions segment. */
  round?: { answered: number; total: number }
  /** The Design's slice count, which adds the Slices segment. */
  slices?: number
  /** Adds a presentation's Slides segment, and stretches the tabs beside the menu. */
  slides?: boolean
  /** Lights the Questions segment: its card has not been seen. */
  waiting?: boolean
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
      flex={menu && slides ? "1" : "none"}
      bg="surface.raised"
      borderRadius="box"
    >
      {slides && (
        <SegButton tight on={view === "slides"} onClick={() => onView("slides")}>
          Slides
        </SegButton>
      )}
      {withStatus && (
        <SegButton on={view === "status"} onClick={() => onView("status")}>
          Status
        </SegButton>
      )}
      {round && (
        <SegButton
          tight={slides}
          on={view === "questions"}
          waiting={waiting}
          onClick={() => onView("questions")}
        >
          Questions ({round.answered} of {round.total})
        </SegButton>
      )}
      {slices !== undefined && (
        <SegButton on={view === "slices"} onClick={() => onView("slices")}>
          Slices ({slices})
        </SegButton>
      )}
      <SegButton tight={slides} on={view === "chat"} onClick={() => onView("chat")}>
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
