import { Box, Text } from "@chakra-ui/react"
import type { ReactElement, ReactNode } from "react"
import { LuX } from "react-icons/lu"
import { Button } from "../button/Button"
import type { Tone } from "../tone"

export const STRIP_TONES = ["paused", "waiting", "running"] as const satisfies readonly Tone[]

export type StripTone = (typeof STRIP_TONES)[number]

// One app-wide notice: a full-width row. On a narrow screen the buttons wrap under the text.
export function Strip({
  tone,
  icon,
  title,
  detail,
  problem,
  actions,
  onClose,
  part,
}: {
  tone: StripTone
  /** A react-icons/lu element. */
  icon: ReactElement
  /** The bold first line. */
  title: ReactNode
  /** Muted lines under the title: text, or a command in <code>. */
  detail?: ReactNode
  problem?: string
  /** The buttons. */
  actions?: ReactNode
  onClose?: () => void
  /** The mock part name, for the mock check. */
  part?: string
}) {
  const mockPart = (kind: string) => (part ? `${kind}-${part}` : undefined)
  // The tone background is translucent; the opaque surface behind it keeps what scrolls under from showing.
  return (
    <Box bg="surface">
      <Box
        role="status"
        data-tone={tone}
        data-mock-part={mockPart("strip")}
        display="flex"
        alignItems="center"
        flexWrap="wrap"
        columnGap="3"
        rowGap="2"
        px="4"
        py="2"
        bg={`tone.${tone}.bg`}
        borderLeftWidth="4px"
        borderLeftColor={`tone.${tone}.fg`}
        borderBottomWidth="1px"
        borderBottomColor="border"
      >
        <Box aria-hidden display="flex" fontSize="18px" color={`tone.${tone}.fg`}>
          {icon}
        </Box>
        <Box flex="1 1 0" minW="200px" fontSize="sm" overflowWrap="anywhere">
          <Text fontWeight="600" color="text">
            {title}
          </Text>
          {detail && <Box color="text.muted">{detail}</Box>}
          {problem && (
            <Text role="alert" color="tone.paused.fg">
              {problem}
            </Text>
          )}
        </Box>
        {actions && (
          <Box display="flex" flexWrap="wrap" gap="2" data-mock-part={mockPart("actions")}>
            {actions}
          </Box>
        )}
        {onClose && (
          <Button
            size="sm"
            emphasis="ghost"
            tone="muted"
            aria-label="Close"
            data-mock-part={mockPart("close")}
            onClick={onClose}
          >
            <LuX aria-hidden />
          </Button>
        )}
      </Box>
    </Box>
  )
}
