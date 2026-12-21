import { FILE_CANDIDATE } from "../files/remarkCandidates"
import { BIONIC_MARKER, BOLD_WEIGHT } from "./bionicSpan"
import { splitBionic } from "./splitBionic"

type HNode = {
  type: string
  tagName?: string
  value?: string
  properties?: Record<string, unknown>
  children?: HNode[]
}

// Their text stays plain. File candidates are left to the `Candidate` component.
const SKIP_TAGS = new Set(["pre", "code", "strong", "b", "h1", "h2", "h3", "h4", "h5", "h6"])

function walk(node: HNode) {
  if (!node.children) return
  if (node.type === "element") {
    if (node.tagName && SKIP_TAGS.has(node.tagName)) return
    if (node.properties?.[FILE_CANDIDATE.prop] !== undefined) return
  }
  const out: HNode[] = []
  for (const child of node.children) {
    if (child.type !== "text") {
      walk(child)
      out.push(child)
      continue
    }
    for (const piece of splitBionic(child.value ?? "")) {
      out.push(
        piece.bold
          ? {
              type: "element",
              tagName: "span",
              properties: { [BIONIC_MARKER.prop]: "", style: `font-weight:${BOLD_WEIGHT}` },
              children: [{ type: "text", value: piece.text }],
            }
          : { type: "text", value: piece.text },
      )
    }
  }
  node.children = out
}

/** A rehype plugin: makes the start of each word in the page text bold. */
export function rehypeBionic() {
  return (tree: HNode) => walk(tree)
}
