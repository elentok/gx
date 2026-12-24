import { Fragment } from "react"
import { BIONIC_MARKER, BOLD_WEIGHT } from "../../bionic/bionicSpan"
import { splitBionic } from "../../bionic/splitBionic"

/** Text whose word starts are bold. Same textContent as the input. With `on` false it is the plain string. */
export function BionicText({ children, on = true }: { children: string; on?: boolean }) {
  if (!on) return <>{children}</>
  let at = 0
  return (
    <>
      {splitBionic(children).map((p) => {
        const key = at
        at += p.text.length
        return p.bold ? (
          <span key={key} {...{ [BIONIC_MARKER.attr]: "" }} style={{ fontWeight: BOLD_WEIGHT }}>
            {p.text}
          </span>
        ) : (
          <Fragment key={key}>{p.text}</Fragment>
        )
      })}
    </>
  )
}
