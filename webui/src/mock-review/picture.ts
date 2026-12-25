import type { Box, Picture as WirePicture } from "../generated/mockreview"
import type { Picture } from "../ui/compare/Compare"

export function picture(label: string, { url, width, height }: WirePicture, boxes: Box[]): Picture {
  const marks = boxes
    // A part missing on one side has an empty box there.
    .filter((b) => b.width > 0 && b.height > 0)
    .map((b): [number, number, number, number] => [b.x, b.y, b.width, b.height])
  return { label, src: url, w: width, h: height, marks }
}
