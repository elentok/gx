import { Box, type BoxProps } from "@chakra-ui/react"
import type { Ref } from "react"
import type { Tone } from "../ui/tone"

/** A toned box between the project filter and the first section. */
export function Notice({
  tone,
  ref,
  ...rest
}: { tone: Tone; ref?: Ref<HTMLDivElement> } & Omit<BoxProps, "ref">) {
  return (
    <Box
      ref={ref}
      data-mock-part="notice"
      mt="3"
      p="3"
      fontSize="sm"
      borderRadius="box"
      borderWidth="1px"
      borderColor={`tone.${tone}.fg`}
      bg={`tone.${tone}.bg`}
      {...rest}
    />
  )
}
