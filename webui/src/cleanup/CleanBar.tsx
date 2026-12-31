import { Box, Text } from "@chakra-ui/react"
import type { Ref } from "react"
import type { CleanupJob } from "../generated/ops"
import { Button } from "../ui/button/Button"
import { ProgressBar } from "../ui/progress-bar/ProgressBar"
import { counted } from "./CleanConfirm"

export function CleanBar({
  count,
  onClean,
  running,
  progressRef,
}: {
  count: number
  onClean: () => void
  /** The job while it runs; it takes the button's place. */
  running?: CleanupJob
  progressRef: Ref<HTMLParagraphElement>
}) {
  return (
    <Box
      data-mock-part="clean-bar"
      position="sticky"
      bottom="0"
      zIndex="1"
      bg="surface"
      borderTopWidth="1px"
      borderColor="border"
      py="2"
      mt="4"
    >
      {running ? (
        <>
          <Text ref={progressRef} role="status" tabIndex={-1} mb="1" fontSize="sm">
            Cleaning {running.done} of {running.total}… you can leave this page.
          </Text>
          <ProgressBar value={running.done} max={running.total} />
        </>
      ) : (
        <Box display="flex" alignItems="center" gap="3" flexWrap="wrap">
          <Button tone="running" fontSize="sm" disabled={count === 0} onClick={onClean}>
            Clean up {counted(count, "item", "items")}
          </Button>
          <Text color="text.muted" fontSize="sm">
            Nothing is removed before you confirm.
          </Text>
        </Box>
      )}
    </Box>
  )
}
