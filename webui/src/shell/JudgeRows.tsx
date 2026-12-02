import { Box, chakra } from "@chakra-ui/react"
import { NAV_ATTR } from "./SidebarKeys"
import { CHEVRON_W, IconSlot, RowFrame, rowStyle } from "./SidebarRows"
import { JudgeIcon } from "../ui/judge-icon/JudgeIcon"
import type { JudgeRow } from "../workspaces/sidebarModel"

/** The row's name in a mock check: the start of its title, as the mocks cut it. */
const mockPartOf = (title: string) =>
  `judge-${title
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .slice(0, 18)}`

/** Judge rows and a project's waiting row: the epic row's columns, no number and no menu. */
export function JudgeRows({ judges }: { judges: JudgeRow[] }) {
  return judges.map((j) => {
    const color = j.tone === "muted" ? "text.faint" : `tone.${j.tone}.fg`
    return (
      <li key={j.key} data-judge-row={j.key} data-mock-part={mockPartOf(j.title)}>
        <RowFrame current={false}>
          <Box w={`${CHEVRON_W}px`} flex="none" />
          <chakra.a
            href={j.href}
            {...{ [NAV_ATTR]: `judge:${j.key}` }}
            {...rowStyle}
            flex="1"
            minW="0"
            px="0"
          >
            <IconSlot>
              <JudgeIcon tone={j.tone} size={18} strokeWidth={1.6} tap={j.working} label="Judge" />
            </IconSlot>
            <Box
              as="span"
              flex="1"
              minW="0"
              fontSize="14px"
              overflow="hidden"
              textOverflow="ellipsis"
              whiteSpace="nowrap"
              fontWeight={j.bold ? "bold" : undefined}
            >
              {j.title}
            </Box>
            <Box
              as="span"
              fontSize="12px"
              color={color}
              whiteSpace="nowrap"
              overflow="hidden"
              textOverflow="ellipsis"
            >
              {j.words}
            </Box>
          </chakra.a>
          <Box w="24px" flex="none" />
        </RowFrame>
      </li>
    )
  })
}
