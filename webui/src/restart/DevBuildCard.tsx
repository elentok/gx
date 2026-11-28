import { Box, Text } from "@chakra-ui/react"
import { Button } from "../ui/button/Button"
import type { DevBuild } from "./useDevBuild"

export function DevBuildCard({ checkout, readError, message, disabled, start }: DevBuild) {
  return (
    <Box
      data-mock-part="build-card"
      display="flex"
      flexDirection="column"
      gap="2"
      p="3"
      borderWidth="1px"
      borderColor="border"
      borderRadius="control"
      bg="surface.raised"
    >
      <Box display="flex" alignItems="center" justifyContent="space-between" gap="3">
        <Box minW="0">
          <Text fontWeight="600" fontSize="sm">
            Dev build
          </Text>
          <Text fontFamily="mono" fontSize="11px" color="text.dim" wordBreak="break-all">
            {checkout}
          </Text>
        </Box>
        <Button
          data-mock-part="build-button"
          emphasis="secondary"
          size="sm"
          flexShrink={0}
          disabled={disabled}
          onClick={start}
        >
          Build
        </Button>
      </Box>
      {readError && (
        <Text role="alert" color="tone.deadlocked.fg">
          {`Could not read the Dev build: ${readError}`}
        </Text>
      )}
      {message && (
        <Text role="alert" color="tone.deadlocked.fg">
          {message}
        </Text>
      )}
    </Box>
  )
}
