import { chakra, type HTMLChakraProps } from "@chakra-ui/react"
import { forwardRef, type ElementType } from "react"

export const HEADER_BOX = "34px"

const tint = { bg: "tone.muted.bg" }

/** The one hover/open look of the sidebar controls (a tint, no border change). */
export const hoverTint = { _hover: tint, _open: tint } as const

export type IconButtonProps = HTMLChakraProps<"button"> & {
  size: string
  as?: ElementType
  href?: string
}

/**
 * A fixed-size icon box that never shrinks, in the sidebar header and footer. Greyed out with
 * `aria-disabled`, it still gets pointer and focus events.
 */
export const IconButton = forwardRef<HTMLElement, IconButtonProps>(function IconButton(
  { size, ...rest },
  ref,
) {
  return (
    <chakra.button
      ref={ref}
      type={rest.as ? undefined : "button"}
      flex="none"
      boxSize={size}
      minW={size}
      minH={size}
      p="0"
      borderRadius="control"
      display="grid"
      placeItems="center"
      color="text.dim"
      cursor="pointer"
      // Chakra's `_hover` also matches an `aria-disabled` element.
      _hover={rest["aria-disabled"] ? undefined : tint}
      _disabled={{ opacity: 0.5, cursor: "default" }}
      {...rest}
    />
  )
})
