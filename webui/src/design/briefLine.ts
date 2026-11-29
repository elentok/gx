import type { Span } from "../commands/linePlacement"

/** What decides where the textarea wraps its text. Longhands: not every browser reads a computed shorthand. */
const COPIED = [
  "font-family",
  "font-size",
  "font-style",
  "font-weight",
  "font-stretch",
  "font-variant",
  "font-kerning",
  "font-feature-settings",
  "letter-spacing",
  "word-spacing",
  "text-indent",
  "text-transform",
  "line-height",
  "padding-top",
  "padding-right",
  "padding-bottom",
  "padding-left",
  "border-top-width",
  "border-right-width",
  "border-bottom-width",
  "border-left-width",
  "border-top-style",
  "border-right-style",
  "border-bottom-style",
  "border-left-style",
  "box-sizing",
  "white-space",
  "overflow-wrap",
  "word-break",
  "tab-size",
]

/**
 * The visual line that holds the textarea's cursor, and the textarea itself, in viewport px. A
 * textarea does not say where its text wraps, so a hidden copy of it is laid out and measured.
 */
export function readBriefLine(area: HTMLTextAreaElement): { line: Span; area: Span } {
  const style = getComputedStyle(area)
  const mirror = document.createElement("div")
  for (const name of COPIED) mirror.style.setProperty(name, style.getPropertyValue(name))
  Object.assign(mirror.style, {
    position: "absolute",
    visibility: "hidden",
    top: "0",
    left: "0",
    width: `${area.clientWidth}px`,
  })
  // Empty, so it adds no place to break a word. The text after it still wraps the word it is in.
  const mark = document.createElement("span")
  mirror.append(
    area.value.slice(0, area.selectionStart),
    mark,
    area.value.slice(area.selectionStart),
  )
  document.body.append(mirror)
  const middle = mark.offsetTop + mark.offsetHeight / 2
  mirror.remove()
  const { top, bottom } = area.getBoundingClientRect()
  // The mark is as high as the font, centred in a line that is higher.
  const half = (Number.parseFloat(style.lineHeight) || 0) / 2
  const at = top + middle - area.scrollTop
  return { line: { top: at - half, bottom: at + half }, area: { top, bottom } }
}
