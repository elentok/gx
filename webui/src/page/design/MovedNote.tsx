import { Box } from "@chakra-ui/react"
import { MOVED_NOTE } from "../../design/nextPromptEdit"

/** The one line above a prompt box after Edit moved the Next prompt back into it. */
export function MovedNote() {
  return (
    <Box role="status" data-mock-part="moved-note" fontSize="13px" color="tone.waiting.fg" px="1">
      {MOVED_NOTE}
    </Box>
  )
}
