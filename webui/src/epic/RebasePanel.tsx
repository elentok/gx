import { Box, Text } from "@chakra-ui/react"
import type { ReactNode } from "react"
import {
  PanelAbandoned,
  PanelFailed,
  PanelFinished,
  PanelRunning,
  StepDone,
  StepFailed,
  StepNotStarted,
  StepRunning,
  type RebasePanel as Panel,
} from "../generated/rebaseprogress"

// A step that is neither done nor running reads as later.
const LATER = { icon: "○", color: "text.dim", title: "text.dim" }
const MARKS: Record<string, typeof LATER> = {
  [StepDone]: { icon: "✓", color: "tone.done.fg", title: "text" },
  [StepRunning]: { icon: "●", color: "tone.running.fg", title: "text" },
  [StepFailed]: { icon: "✕", color: "tone.paused.fg", title: "text" },
  [StepNotStarted]: { icon: "–", color: "text.dim", title: "text.dim" },
}

// The tone of the left border, by panel state.
const EDGES: Record<string, string> = {
  [PanelRunning]: "waiting",
  [PanelFailed]: "paused",
  [PanelFinished]: "running",
  [PanelAbandoned]: "running",
}

/** The steps of a rebase onto main; only a finished or abandoned one carries a title. */
export function RebasePanel({ panel, buttons }: { panel: Panel; buttons?: ReactNode }) {
  const failed = panel.state === PanelFailed
  const edge = EDGES[panel.state]
  return (
    <Box
      data-mock-part="panel"
      mt="14px"
      px="14px"
      py="12px"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="hairline"
      borderRadius="box"
      borderLeftWidth="3px"
      borderLeftColor={`tone.${edge}.fg`}
      lineHeight="normal"
    >
      <Text fontWeight="700" fontSize="14px">
        {panel.title ?? (failed ? panel.status : "Rebase on main")}
      </Text>
      <Box as="ul" listStyleType="none" display="flex" flexDirection="column" gap="6px" mt="8px">
        {panel.steps.map((s) => {
          const mark = MARKS[s.state] ?? LATER
          return (
            <Box as="li" key={s.title} display="flex" gap="10px" fontSize="14px">
              <Box as="span" w="16px" textAlign="center" fontWeight="700" color={mark.color}>
                {mark.icon}
              </Box>
              <Box>
                <Text color={mark.title}>{s.title}</Text>
                {s.sub_line && (
                  <Text fontSize="13px" color="text.dim">
                    {s.sub_line}
                  </Text>
                )}
              </Box>
            </Box>
          )
        })}
      </Box>
      {(failed || panel.push_again) && buttons && (
        <Box mt="10px" display="flex" flexWrap="wrap" gap="8px">
          {buttons}
        </Box>
      )}
    </Box>
  )
}
