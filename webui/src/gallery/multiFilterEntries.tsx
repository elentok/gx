import { useState } from "react"
import { MultiFilter } from "../ui/multi-filter/MultiFilter"
import type { GalleryEntry } from "./registry"

const projects = ["blog", "docs", "shop"]

function Picked({ initial }: { initial: string[] }) {
  const [selected, setSelected] = useState(initial)
  return (
    <MultiFilter
      name="Project"
      plural="projects"
      options={projects}
      selected={selected}
      onChange={setSelected}
    />
  )
}

export const multiFilterEntries: GalleryEntry[] = [
  {
    name: "MultiFilter",
    cases: [
      { label: "none picked", node: <Picked initial={[]} /> },
      { label: "one picked", node: <Picked initial={["blog"]} /> },
      { label: "several picked", node: <Picked initial={["blog", "docs"]} /> },
    ],
  },
]
