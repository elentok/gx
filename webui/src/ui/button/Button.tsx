import { chakra } from "@chakra-ui/react"
import type { ComponentProps, ReactNode } from "react"
import type { Tone } from "../tone"

export type ButtonSize = "sm" | "md"
export type ButtonEmphasis = "main" | "secondary" | "ghost"
export type ButtonWeight = "strong" | "regular"

type Props = Omit<ComponentProps<typeof chakra.button>, "color" | "variant" | "size"> & {
  emphasis?: ButtonEmphasis
  tone?: Tone
  size?: ButtonSize
  weight?: ButtonWeight
  children: ReactNode
}

// Action button. Tone picks the color, emphasis picks how much of it fills the button.
export function Button({
  emphasis = "main",
  tone = "done",
  size = "md",
  weight = "strong",
  children,
  ...rest
}: Props) {
  const fg = `tone.${tone}.fg`
  const style = {
    main: { bg: fg, color: "surface", borderColor: fg, _hover: { filter: "brightness(1.12)" } },
    secondary: {
      bg: "surface.raised",
      color: "text",
      borderColor: "border",
      _hover: { borderColor: "text.dim" },
    },
    ghost: {
      bg: "transparent",
      color: tone === "muted" ? "text.muted" : fg,
      borderColor: "transparent",
      _hover: { bg: `tone.${tone}.bg` },
    },
  }[emphasis]
  return (
    <chakra.button
      data-gx-action="page-button"
      data-emphasis={emphasis}
      data-size={size}
      data-tone={tone}
      data-weight={weight}
      display="inline-flex"
      alignItems="center"
      gap="6px"
      px={size === "sm" ? "3" : "4"}
      h={size === "sm" ? "32px" : "40px"}
      borderRadius="control"
      borderWidth="1px"
      fontFamily="text"
      fontWeight={weight === "regular" ? "400" : "600"}
      fontSize={size === "sm" ? "sm" : "md"}
      cursor="pointer"
      transition="background 0.1s, filter 0.1s"
      _active={{ transform: "translateY(1px)" }}
      _disabled={{ opacity: 0.5, cursor: "default", pointerEvents: "none" }}
      {...style}
      {...rest}
    >
      {children}
    </chakra.button>
  )
}
