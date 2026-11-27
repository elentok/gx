import { Box, chakra, Text } from "@chakra-ui/react"

/** The conflict banner: the draft's text changed on another device, and the ways out. */
export function DraftBanner({
  actions,
}: {
  actions: { keepMine: () => void; loadTheirs: () => void }
}) {
  const buttons = [
    { text: "Load theirs", onClick: actions.loadTheirs },
    { text: "Keep mine", onClick: actions.keepMine },
  ]
  return (
    <Box
      role="alert"
      display="flex"
      alignItems="center"
      flexWrap="wrap"
      gap="2"
      mx="0"
      mt="3"
      px="3"
      py="10px"
      borderRadius="box"
      bg="tone.waiting.bg"
      color="tone.waiting.fg"
      fontSize="13px"
      flexShrink="0"
    >
      <Text flex="1" minW="0">
        This draft changed on another device.
      </Text>
      {buttons.map(({ text, onClick }) => (
        <chakra.button
          key={text}
          type="button"
          onClick={onClick}
          h="30px"
          px="10px"
          borderRadius="control"
          borderWidth="1px"
          borderColor="currentColor"
          cursor="pointer"
        >
          {text}
        </chakra.button>
      ))}
    </Box>
  )
}
