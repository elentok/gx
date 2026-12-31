import { isRawAddress, linkCandidate } from "../files/linkTarget"
import { FILE_CANDIDATE } from "../files/remarkCandidates"

type Node = {
  type: string
  tagName?: string
  properties?: Record<string, unknown>
  children?: Node[]
}

/** The marker's hast property; React sees it as `data-pictures`. */
export const PICTURES = { attr: "data-pictures", prop: "dataPictures" } as const

/**
 * `earlier` holds what the blocks above name: a file they already show is not shown again.
 * `all` holds what the whole reply names, so that each picture can be counted among them.
 */
export type PictureMarker = { candidates: string[]; earlier: string[]; all: string[] }

function nodeCandidate(node: Node) {
  const { href, src } = node.properties ?? {}
  if (node.tagName === "a" && typeof href === "string") return linkCandidate(href)
  if (node.tagName === "img" && typeof src === "string") {
    return isRawAddress(src) ? undefined : linkCandidate(src)
  }
  return node.properties?.[FILE_CANDIDATE.prop]
}

function collect(node: Node, out: string[]) {
  const candidate = nodeCandidate(node)
  if (typeof candidate === "string") out.push(candidate)
  for (const child of node.children ?? []) collect(child, out)
}

/** Puts a marker after each top-level block that names files, holding their candidates in order. */
export function rehypePictures() {
  return (tree: Node) => {
    const all: string[] = []
    const markers: { node: Node; value: Omit<PictureMarker, "all"> }[] = []
    tree.children = tree.children?.flatMap((block) => {
      const candidates: string[] = []
      collect(block, candidates)
      if (candidates.length === 0) return [block]
      const node: Node = { type: "element", tagName: "div", children: [] }
      markers.push({ node, value: { candidates, earlier: [...all] } })
      all.push(...candidates)
      return [block, node]
    })
    // Set last: `all` is complete only once every block is read.
    for (const { node, value } of markers) {
      node.properties = { [PICTURES.prop]: JSON.stringify({ ...value, all }) }
    }
  }
}
