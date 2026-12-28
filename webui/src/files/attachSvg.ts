/**
 * Replaces host's children with the parsed SVG markup.
 *
 * The SVG is rendered by our own Pele renderer, not taken from outside. This insert is not a
 * sanitiser: DOMParser does not make untrusted markup safe.
 */
export function attachSvg(host: Element, svg: string) {
  const doc = new DOMParser().parseFromString(svg, "text/html")
  host.replaceChildren(...Array.from(doc.body.childNodes))
}
