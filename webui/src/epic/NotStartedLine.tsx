import { Box } from "@chakra-ui/react"
import { Badge } from "../ui/badge/Badge"

// Marks where the upcoming work begins in the ticket list.
export function NotStartedLine() {
  return (
    <Box
      data-mock-part="not-started-line"
      display="flex"
      alignItems="center"
      gap="10px"
      h="24px"
      mt="8px"
      flexShrink={0}
    >
      <Badge>Not started</Badge>
      <Box flex="1" h="1px" bg="hairline" />
    </Box>
  )
}
