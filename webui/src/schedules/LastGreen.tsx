import { chakra, Text } from "@chakra-ui/react"
import type { ScheduleInfo } from "../generated/server"

const pad = (n: number) => String(n).padStart(2, "0")

/** "2026-12-14", in the viewer's local time. */
const formatDate = (iso: string) => {
  const at = new Date(iso)
  return `${at.getFullYear()}-${pad(at.getMonth() + 1)}-${pad(at.getDate())}`
}

/** The Last green line of a Daily full check Schedule; nothing for other kinds. */
export function LastGreen({ info }: { info: ScheduleInfo }) {
  const green = info.last_green
  if (!green) return null
  return (
    <Text data-mock-part="last-green" color="text.muted" fontSize="14px">
      {green.commit ? (
        <>
          Last green {green.at && `${formatDate(green.at)} `}
          <chakra.span fontFamily="mono">{green.commit}</chakra.span>
          {green.output_link && (
            <>
              {" "}
              <chakra.a href={green.output_link} onClick={(e) => e.stopPropagation()}>
                Output
              </chakra.a>
            </>
          )}
        </>
      ) : (
        "No green run yet"
      )}
    </Text>
  )
}
