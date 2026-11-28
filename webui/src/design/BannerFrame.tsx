import { Box, type BoxProps } from "@chakra-ui/react"

/** The outlined region every Session failure sits in. */
export function BannerFrame({ kind, ...props }: BoxProps & { kind: string }) {
  return (
    <Box
      role="region"
      aria-label="Session failure"
      data-kind={kind}
      borderWidth="1px"
      borderRadius="box"
      p="3"
      display="flex"
      justifyContent="space-between"
      {...props}
    />
  )
}
