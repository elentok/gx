import { Box, chakra, Text, type BoxProps } from "@chakra-ui/react"

/**
 * The conflict banner: the text changed on another device, and the ways out. With `keepBoth` the
 * message takes its own line, as three buttons leave it no room.
 */
export function DraftBanner({
  actions,
  message = "This draft changed on another device.",
  ...box
}: {
  actions: { keepBoth?: () => void; keepMine: () => void; loadTheirs: () => void }
  message?: string
} & BoxProps) {
  const { keepBoth, keepMine, loadTheirs } = actions
  const buttons = keepBoth
    ? [
        { text: "Keep both", onClick: keepBoth },
        { text: "Keep mine", onClick: keepMine },
        { text: "Load theirs", onClick: loadTheirs },
      ]
    : [
        { text: "Load theirs", onClick: loadTheirs },
        { text: "Keep mine", onClick: keepMine },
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
      {...box}
    >
      <Text flex={keepBoth ? "1 0 100%" : "1"} minW="0">
        {message}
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
