import { Compare, type Picture } from "../ui/compare/Compare"
import type { GalleryEntry } from "./registry"

function picture(label: string, fill: string): Picture {
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="400" height="240"><rect width="400" height="240" fill="${fill}"/></svg>`
  return {
    label,
    src: `data:image/svg+xml,${encodeURIComponent(svg)}`,
    w: 400,
    h: 240,
    marks: [[40, 40, 160, 60]],
  }
}

const mock = picture("Mock", "slategray")

export const compareEntries: GalleryEntry[] = [
  {
    name: "Compare",
    cases: [
      { label: "two pictures", node: <Compare left={mock} right={picture("Build", "teal")} /> },
      { label: "did not open", node: <Compare left={mock} right={null} /> },
    ],
  },
]
