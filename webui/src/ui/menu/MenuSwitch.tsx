import { Box } from "@chakra-ui/react"

// A drawn switch: the menu item carries the checkbox role and state, so this is decoration only.
export function MenuSwitch({ on }: { on: boolean }) {
  return (
    <Box
      aria-hidden
      data-part="menu-switch"
      w="32px"
      h="18px"
      p="2px"
      borderRadius="full"
      borderWidth="1px"
      borderColor={on ? "tone.waiting.fg" : "border"}
      bg={on ? "tone.waiting.fg" : "surface"}
      display="flex"
      justifyContent={on ? "flex-end" : "flex-start"}
      flexShrink={0}
      transition="background 0.1s"
    >
      <Box w="14px" h="14px" borderRadius="full" bg={on ? "surface" : "text.dim"} />
    </Box>
  )
}
