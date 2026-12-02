import { useState } from "react"

/** A closed mark for this visit, dropped as soon as `value` changes in any way. */
export function useCloseMark(value: unknown) {
  const [mark, setMark] = useState({ value, closed: false })
  if (mark.value !== value) setMark({ value, closed: false })
  const close = () => setMark({ value, closed: true })
  return [mark.closed && mark.value === value, close] as const
}
