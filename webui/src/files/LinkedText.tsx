import { type ReactNode, useMemo } from "react"
import { BionicText } from "../page/bionic/BionicText"
import { FileLink } from "../page/files/FileLink"
import { useFileLinksOn, useFoundFile } from "./FileLinkContext"
import { detectPaths, type PathCandidate } from "./paths"

function Candidate({ hit, text, bionic }: { hit: PathCandidate; text: string; bionic: boolean }) {
  const found = useFoundFile(hit.path)
  const shown = text.slice(hit.start, hit.end)
  if (!found?.path) return <BionicText on={bionic}>{shown}</BionicText>
  return (
    <FileLink path={found.path} line={hit.line}>
      {shown}
    </FileLink>
  )
}

/**
 * Plain text in which the paths the server found become file links. Everything else stays text.
 * `bionic` bolds the start of each word; the caller passes it, this component never reads the preference.
 */
export function LinkedText({ children, bionic = false }: { children: string; bionic?: boolean }) {
  const active = useFileLinksOn()
  const hits = useMemo(() => (active ? detectPaths(children) : []), [active, children])
  if (hits.length === 0) return <BionicText on={bionic}>{children}</BionicText>
  const parts: ReactNode[] = []
  let at = 0
  for (const hit of hits) {
    parts.push(
      <BionicText key={`t${hit.start}`} on={bionic}>
        {children.slice(at, hit.start)}
      </BionicText>,
    )
    parts.push(<Candidate key={hit.start} hit={hit} text={children} bionic={bionic} />)
    at = hit.end
  }
  parts.push(
    <BionicText key="end" on={bionic}>
      {children.slice(at)}
    </BionicText>,
  )
  return <>{parts}</>
}
