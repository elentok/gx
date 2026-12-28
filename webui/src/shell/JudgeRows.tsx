import { Box, chakra } from "@chakra-ui/react"
import { NAV_ATTR } from "./SidebarKeys"
import {
  CHEVRON_W,
  IconSlot,
  RowFrame,
  twoLineRowStyle,
  TwoLineText,
} from "../page/shell/SidebarRows"
import { JudgeIcon } from "../ui/judge-icon/JudgeIcon"
import type { JudgeRow } from "../workspaces/sidebarModel"

/** Judge rows and a project's waiting row: the two-line row's columns, no number and no menu. */
export function JudgeRows({
  judges,
  mockParts,
}: {
  judges: JudgeRow[]
  mockParts: ReadonlyMap<object, string>
}) {
  return judges.map((j) => {
    const color = j.tone === "muted" ? "text.faint" : `tone.${j.tone}.fg`
    return (
      <li key={j.key} data-judge-row={j.key} data-mock-part={mockParts.get(j)}>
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
            <TwoLineText
              title={j.title}
              status={j.status}
              project={j.project}
              line2={j.line2}
              failed={j.failed}
            />
          </chakra.a>
          <Box w="24px" flex="none" />
        </RowFrame>
      </li>
    )
  })
}
