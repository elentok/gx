import { Box, Kbd } from "@chakra-ui/react"
import type { ReactNode } from "react"
import type { CursorMode } from "./useDiffCursor"

// Each entry: the keys, then what they do. The exact text comes from the spec's Keys section.
const HINTS: Record<CursorMode, [string[], string][]> = {
  diff: [
    [["j", "k"], "move"],
    [["v"], "range"],
    [["Shift+j", "Shift+k"], "extend"],
    [["c"], "comment"],
    [["[", "]"], "previous or next comment"],
    [["C"], "list"],
    [["y"], "copy prompt"],
    [["o"], "expand or load"],
    [["n", "p"], "files"],
    [["/"], "filter"],
  ],
  range: [
    [["j", "k"], "extend"],
    [["Shift+j", "Shift+k"], "extend"],
    [["c"], "comment"],
    [["v", "Esc"], "end range"],
    [["y"], "copy prompt"],
  ],
}

export const RANGE_LIMIT_TEXT = "Range limit: 200 lines"

/** The foot of the diff card: the keys of the current mode. */
export function DiffHintBar({ mode, limit }: { mode: CursorMode; limit: boolean }) {
  const parts: ReactNode[] = []
  for (const [keys, text] of HINTS[mode]) {
    parts.push(
      <Box as="span" key={keys.join("")} mr="3" whiteSpace="nowrap">
        {keys.map((k) => (
          <Kbd key={k} mr="1">
            {k}
          </Kbd>
        ))}
        {text}
      </Box>,
    )
  }
  return (
    <Box
      data-testid="diff-hints"
      data-mode={mode}
      mt="3"
      pt="2"
      borderTop="1px solid"
      borderColor="border"
      fontSize="sm"
      color="text.muted"
    >
      {parts}
      {limit && (
        <Box as="span" role="status" color="tone.warning.fg">
          {RANGE_LIMIT_TEXT}
        </Box>
      )}
    </Box>
  )
}
