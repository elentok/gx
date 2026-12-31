// What a link href names. The link renderers and the reply pictures both read it here,
// so a file cannot be a link without also being a picture.
import { detectPaths } from "./paths"

const hasScheme = /^[a-z][a-z0-9+.-]*:/i

/** A full link to a viewer page. Only the server knows whether it is its own. */
export const viewerRoute = /^https:\/\/[^/?#]+\/?#\/files\//i

export function decode(href: string) {
  try {
    return decodeURI(href)
  } catch {
    return href
  }
}

/** Reads a link target that is a file path, maybe with a `#heading`. */
export function fileTarget(href: string) {
  const target = decode(href)
  const hash = target.indexOf("#")
  const pathPart = hash < 0 ? target : target.slice(0, hash)
  const heading = hash < 0 ? undefined : target.slice(hash + 1) || undefined
  const hit =
    pathPart && !hasScheme.test(pathPart)
      ? detectPaths(pathPart, { wholeText: true })[0]
      : undefined
  return { pathPart, heading, hit }
}

/** An address on a website: `http(s)://`, or `//host`, which takes the page's scheme. */
export const webAddress = /^(https?:)?\/\//i

/** A `//host` address written out, so `viewerRoute` can match it. */
export const withScheme = (href: string) => (href.startsWith("//") ? `https:${href}` : href)

/** This server's own raw file address. */
export const isRawAddress = (href: string) => href.startsWith("/v1/files/")

/** The lookup candidate of a link or image, if its address can name a file. */
export function linkCandidate(href: string): string | undefined {
  if (webAddress.test(href)) {
    const url = withScheme(href)
    return viewerRoute.test(url) ? url : undefined
  }
  return fileTarget(href).hit?.path
}
