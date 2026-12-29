/** The first and last differing positions, so an outside edit keeps the caret where it was. */
export function diff(a: string, b: string) {
  let start = 0
  const max = Math.min(a.length, b.length)
  while (start < max && a[start] === b[start]) start++
  let endA = a.length
  let endB = b.length
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) {
    endA--
    endB--
  }
  return { from: start, to: endA, insert: b.slice(start, endB) }
}

/**
 * Puts `next` in a textarea and keeps its selection on the same text; a render alone would move the
 * caret to the end. The render that follows finds the text there and leaves the box alone.
 */
export function replaceKeepingSelection(box: HTMLTextAreaElement, next: string) {
  const { from, to, insert } = diff(box.value, next)
  const map = (at: number) => {
    if (at <= from) return at
    if (at >= to) return at + insert.length - (to - from)
    return Math.min(at, from + insert.length)
  }
  const { selectionStart, selectionEnd, selectionDirection } = box
  box.value = next
  box.setSelectionRange(map(selectionStart), map(selectionEnd), selectionDirection)
}
