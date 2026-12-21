import { chakra } from "@chakra-ui/react"

export const TOP = 16
export const FONT = "12"

export const Svg = chakra("svg")
export const SvgText = chakra("text")

/** The plot's shared measurements, built once in SpendChart and passed to every layer. */
export type Geometry = {
  x: (t: number) => number
  yPct: (p: number) => number
  plotH: number
  plotW: number
  TOP: number
  LEFT: number
  W: number
  phone: boolean
  /** x of the Now line; undefined when Now is outside the window. */
  nowX?: number
}
