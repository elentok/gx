import { Box, Text } from "@chakra-ui/react"
import { planName } from "./copy"

/** Which account a successful sign-in used. */
export function SignInAccount({ email = "", plan = "" }: { email?: string; plan?: string }) {
  const rows = { Account: email, Plan: planName(plan) }
  return (
    <Box
      mt="6"
      bg="surface.raised"
      borderWidth="1px"
      borderColor="border"
      borderRadius="12px"
      data-mock-part="account"
    >
      {Object.entries(rows).map(([label, value]) => (
        <Box
          key={label}
          display="flex"
          alignItems="center"
          gap="3"
          minH="52px"
          px="4"
          py="3"
          borderColor="hairline"
          css={{ "& + &": { borderTopWidth: "1px" } }}
        >
          <Text flex="1">{label}</Text>
          <Text minW="0" fontSize="sm" color="text.muted" overflowWrap="anywhere">
            {value}
          </Text>
        </Box>
      ))}
    </Box>
  )
}
