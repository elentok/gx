import { Box, Text } from "@chakra-ui/react"
import { Button } from "../ui/button/Button"

export function SaveFailed({ onRetry }: { onRetry: () => void }) {
  return (
    <Box display="flex" alignItems="center" gap="3" data-mock-part="answers-error">
      <Text color="tone.failed.fg">Could not save</Text>
      <Button size="sm" emphasis="secondary" onClick={onRetry}>
        Try again
      </Button>
    </Box>
  )
}
