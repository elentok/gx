import { Text } from "@chakra-ui/react"

/** Why an EpicBar action is held back, on its own line under the action row. */
export function GatedAction({ testId, reason }: { testId: string; reason: string }) {
  return (
    <Text
      data-testid={testId}
      data-mock-part="reason"
      mt="2"
      fontSize="14px"
      color="text.dim"
      textAlign="right"
    >
      {reason}
    </Text>
  )
}
