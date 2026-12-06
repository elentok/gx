import { Box, chakra } from "@chakra-ui/react"
import { NAV_ATTR } from "./SidebarKeys"
import { CHEVRON_W, IconSlot, Line2, RowFrame, rowMockPart, twoLineRowStyle } from "./SidebarRows"
import { JudgeIcon } from "../ui/judge-icon/JudgeIcon"
import type { JudgeRow } from "../workspaces/sidebarModel"

/** Judge rows and a project's waiting row: the two-line row's columns, no number and no menu. */
export function JudgeRows({ judges }: { judges: JudgeRow[] }) {
  return judges.map((j) => {
    const color = j.tone === "muted" ? "text.faint" : `tone.${j.tone}.fg`
    return (
      <li key={j.key} data-judge-row={j.key} data-mock-part={rowMockPart(j.project, j.title)}>
        <RowFrame current={false}>
          <Box w={`${CHEVRON_W}px`} flex="none" />
          <chakra.a
            href={j.href}
            {...{ [NAV_ATTR]: `judge:${j.key}` }}
            {...twoLineRowStyle}
            flex="1"
            minW="0"
            px="0"
          >
            <IconSlot>
              <JudgeIcon color={color} size={18} strokeWidth={1.6} tap={j.working} label="Judge" />
            </IconSlot>
            <Box as="span" display="flex" flexDirection="column" flex="1 1 0" minW="0">
              <Box
                as="span"
                display="block"
                fontSize="14px"
                lineHeight="18px"
                overflow="hidden"
                textOverflow="ellipsis"
                whiteSpace="nowrap"
                fontWeight={j.bold ? "bold" : undefined}
              >
                {j.title}
              </Box>
              <Line2
                status={{ words: j.words, tone: j.tone }}
                project={j.project}
                line2={j.line2}
              />
            </Box>
          </chakra.a>
          <Box w="24px" flex="none" />
        </RowFrame>
      </li>
    )
  })
}
