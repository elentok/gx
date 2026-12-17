import { Box } from "@chakra-ui/react"
import type { ReactNode } from "react"
import type { CursorMode } from "./useDiffCursor"

// Each entry: the keys, then what they do. The exact text comes from the spec's Keys section.
export type HintMode = CursorMode | "writing" | "list"

const HINTS: Record<HintMode, [string[], string][]> = {
  writing: [
    [["Ctrl+Enter"], "save"],
    [["Esc"], "cancel"],
  ],
  list: [
    [["j", "k"], "move"],
    [["Enter"], "jump to lines"],
    [["y"], "copy prompt"],
    [["Esc"], "back to diff"],
  ],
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

// A phone has no room for every key: it keeps the ones that work without a keyboard row.
const PHONE_HINT_TEXTS = new Set([
  "move",
  "comment",
  "list",
  "copy prompt",
  "end range",
  "save",
  "cancel",
])

export const RANGE_LIMIT_TEXT = "Range limit: 200 lines"

/** A key chip of a hint bar (the mock's `kbd`). */
export function HintKey({
  children,
  tone = "muted",
  mr,
}: {
  children: ReactNode
  /** `solid` is for a chip on a filled green button. */
  tone?: "muted" | "solid"
  mr?: string
}) {
  const solid = tone === "solid"
  return (
    <Box
      as="kbd"
      display="inline-block"
      mr={mr}
      px="1.5"
      py="1px"
      fontFamily="mono"
      fontSize="11.5px"
      fontWeight="normal"
      borderRadius="tiny"
      bg={solid ? "transparent" : "hairline"}
      border="1px solid"
      borderColor={solid ? "surface" : "border"}
      color={solid ? "surface" : "text.muted"}
    >
      {children}
    </Box>
  )
}

/** The mode pill that starts a hint bar. */
export function ModeBadge({ children }: { children: ReactNode }) {
  return (
    <Box
      as="span"
      px="2"
      py="px"
      fontFamily="mono"
      fontSize="11.5px"
      borderRadius="full"
      bg="tone.running.bg"
      color="tone.running.fg"
    >
      {children}
    </Box>
  )
}

/** The foot of the diff card: the keys of the current mode. */
export function DiffHintBar({
  mode,
  limit = false,
  testId = "diff-hints",
  phone = false,
}: {
  mode: HintMode
  limit?: boolean
  testId?: string
  phone?: boolean
}) {
  const parts: ReactNode[] = []
  for (const [keys, text] of HINTS[mode]) {
    if (phone && !PHONE_HINT_TEXTS.has(text)) continue
    parts.push(
      <Box
        as="span"
        key={keys.join("")}
        whiteSpace="nowrap"
        lineHeight={phone ? "14px" : undefined}
      >
        {keys.map((k) => (
          <HintKey key={k} mr="1">
            {k}
          </HintKey>
        ))}
        {text}
      </Box>,
    )
  }
  return (
    <Box
      data-testid={testId}
      data-mock-part="hint-bar"
      data-mode={mode}
      display="flex"
      flexWrap="wrap"
      alignItems="center"
      rowGap={phone ? "2px" : "6px"}
      columnGap={phone ? "10px" : "14px"}
      px="3"
      py={phone ? "0.5" : "2"}
      borderTop="1px solid"
      borderColor="border"
      bg="surface.raised"
      fontSize="12px"
      color="text.dim"
    >
      <ModeBadge>{mode}</ModeBadge>
      {parts}
      {limit && (
        <Box as="span" role="status" color="tone.warning.fg">
          {RANGE_LIMIT_TEXT}
        </Box>
      )}
    </Box>
  )
}
