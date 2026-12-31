import { chakra } from "@chakra-ui/react"

/** The text with the first place `q` appears marked. */
export function Marked({ text, q }: { text: string; q: string }) {
  const at = q ? text.toLowerCase().indexOf(q.toLowerCase()) : -1
  if (at < 0) return text
  return (
    <>
      {text.slice(0, at)}
      <chakra.mark bg="tone.waiting.bg" color="tone.waiting.fg" borderRadius="tiny">
        {text.slice(at, at + q.length)}
      </chakra.mark>
      {text.slice(at + q.length)}
    </>
  )
}

/** A matching line that starts at most `lead` characters before the word, so an ellipsis at its end does not cut the word off. */
export function snippet(line: string, q: string, lead: number): string {
  const start = Math.max(0, line.toLowerCase().indexOf(q.toLowerCase()) - lead)
  return start ? `…${line.slice(start)}` : line
}
