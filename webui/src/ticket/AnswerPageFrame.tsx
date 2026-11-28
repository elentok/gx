import { Box } from "@chakra-ui/react"
import type { ReactNode } from "react"
import { Button } from "../ui/button/Button"
import { FOOTER_BUTTON } from "./footerButton"

// The mock's phone option rows: tighter padding, 15px text and no "recommended" caption.
const PHONE_OPTION_ROWS = {
  "& button[data-answer]": {
    px: { base: "12px", md: "4" },
    py: "8px",
    fontSize: { base: "15px", md: "base" },
  },
  "& [data-recommended]": { display: { base: "none", md: "inline" } },
}

export const BackButton = ({ onClick }: { onClick: () => void }) => (
  <Button {...FOOTER_BUTTON} data-mock-part="back-to-ticket" onClick={onClick}>
    Back to ticket
  </Button>
)

/** The answer page's scroll body and footer; the banner (stale states) is the body's first item. */
export function AnswerPageFrame({
  form,
  banner,
  footer,
  children,
}: {
  form?: boolean
  banner?: string
  footer: ReactNode
  children?: ReactNode
}) {
  return (
    <Box
      role={form ? "form" : undefined}
      aria-label={form ? "Answer" : undefined}
      flex="1"
      minH="0"
      display="flex"
      flexDirection="column"
    >
      <Box flex="1" minH="0" overflowY="auto" overscrollBehavior="contain">
        <Box
          maxW="760px"
          mx="auto"
          py="4"
          display="flex"
          flexDirection="column"
          gap="4"
          css={PHONE_OPTION_ROWS}
        >
          {banner && (
            <Box
              role="status"
              data-mock-part="stale-banner"
              borderWidth="1px"
              borderColor="tone.waiting.fg"
              bg="tone.waiting.bg"
              color="tone.waiting.fg"
              borderRadius="box"
              py="10px"
              px="12px"
              fontWeight="600"
              fontSize="15px"
            >
              {banner}
            </Box>
          )}
          {children}
        </Box>
      </Box>
      <Box
        data-mock-part="answer-footer"
        borderTopWidth="1px"
        borderColor="border"
        bg="surface.raised"
        py="12px"
        display="flex"
        flexDirection="column"
        gap="2"
      >
        {footer}
      </Box>
    </Box>
  )
}
