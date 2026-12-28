import { Box, Link } from "@chakra-ui/react"
import type { ReactNode } from "react"

// The slide format has bold, code and links only, and every other Markdown shows as written, which
// no Markdown library does.
const escapable = "\\`*[]()"

/** Draws the markers of one string of a slide. */
export function inline(source: string, plainLinks: boolean): ReactNode[] {
  const nodes: ReactNode[] = []
  let plain = ""
  let i = 0
  const push = (node: ReactNode, end: number) => {
    if (plain) nodes.push(plain)
    plain = ""
    nodes.push(node)
    i = end
  }
  while (i < source.length) {
    const c = source[i]
    if (c === "\\" && i + 1 < source.length && escapable.includes(source[i + 1])) {
      plain += source[i + 1]
      i += 2
      continue
    }
    if (c === "`") {
      const end = source.indexOf("`", i + 1)
      if (end > i + 1) {
        push(
          <Box as="code" key={i} fontFamily="mono" bg="surface.band" borderRadius="tiny" px="0.2em">
            {source.slice(i + 1, end)}
          </Box>,
          end + 1,
        )
        continue
      }
    }
    if (source.startsWith("**", i)) {
      const end = find(source, i + 2, "**")
      if (end > i + 2) {
        push(
          <Box as="strong" key={i} fontWeight="500" color="text">
            {inline(source.slice(i + 2, end), plainLinks)}
          </Box>,
          end + 2,
        )
        continue
      }
    }
    const link = c === "[" ? readLink(source, i) : null
    if (link) {
      const label = inline(link.label, plainLinks)
      const live = !plainLinks && /^https?:\/\//i.test(link.url)
      push(
        live ? (
          <Link
            key={i}
            href={link.url}
            target="_blank"
            rel="noopener noreferrer"
            display="inline"
            color="tone.running.fg"
          >
            {label}
          </Link>
        ) : (
          <span key={i}>{label}</span>
        ),
        link.end,
      )
      continue
    }
    plain += c
    i++
  }
  if (plain) nodes.push(plain)
  return nodes
}

/** The next unescaped delimiter outside code, or -1; a link label also stops at another "[". */
function find(source: string, from: number, delimiter: "**" | "]"): number {
  for (let i = from; i < source.length; i++) {
    if (source[i] === "\\") {
      i++
    } else if (source[i] === "`" && source.indexOf("`", i + 1) > i) {
      i = source.indexOf("`", i + 1)
    } else if (source.startsWith(delimiter, i)) {
      return i
    } else if (delimiter === "]" && source[i] === "[") {
      return -1
    }
  }
  return -1
}

/** Reads `[label](url)` at start; a URL may hold balanced parentheses. */
function readLink(source: string, start: number) {
  const close = find(source, start + 1, "]")
  if (close <= start + 1 || source[close + 1] !== "(") return null
  let depth = 0
  for (let i = close + 2; i < source.length; i++) {
    if (source[i] === "(") depth++
    else if (source[i] === ")" && depth-- === 0) {
      if (i === close + 2) return null
      return { label: source.slice(start + 1, close), url: source.slice(close + 2, i), end: i + 1 }
    }
  }
  return null
}
