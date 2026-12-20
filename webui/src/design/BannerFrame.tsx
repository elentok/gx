import { Box, type BoxProps } from "@chakra-ui/react"

/** The mock's primary banner button: a white fill, where a main Button takes its tone's colour. */
export const WHITE_PRIMARY = { bg: "text", color: "surface", borderColor: "transparent" } as const

/** The outlined region every Session failure sits in. */
export function BannerFrame({ kind, ...props }: BoxProps & { kind: string }) {
  return (
    <Box
      role="region"
      aria-label="Session failure"
      data-kind={kind}
      borderWidth="1px"
      borderRadius="box"
      py="2.5"
      px="3"
      display="flex"
      justifyContent="space-between"
      {...props}
    />
  )
}
