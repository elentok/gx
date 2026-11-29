import { Box } from "@chakra-ui/react"
import type { Tone } from "../tone"

export type StatusKind =
  | "done"
  | "asking"
  | "waiting"
  | "children"
  | "attention"
  | "running"
  | "queued"
  | "needsYou"
  | "cancelled"
  | "draft"

export const STATUS_LABELS: Record<StatusKind, string> = {
  done: "Done",
  asking: "Asking",
  waiting: "Waiting",
  children: "Waiting for children",
  attention: "Needs attention",
  running: "Running",
  queued: "Queued",
  needsYou: "Needs you",
  cancelled: "Cancelled",
  draft: "Draft",
}

const QUESTION = "M6.3 6.4a1.8 1.8 0 1 1 2.5 1.7c-.5.3-.8.6-.8 1.1M8 11.1v.1"

// Every icon is a circle of the same size, so a row of mixed statuses lines up.
const MARKS: Record<StatusKind, string> = {
  done: "M5.2 8.2l2 2 3.6-4.2",
  asking: QUESTION,
  waiting: "",
  children: "",
  attention: "M8 5v3.4M8 11v.1",
  running: "",
  queued: "",
  needsYou: QUESTION,
  cancelled: "M6 8h4",
  draft: "",
}

const DASHED: StatusKind[] = ["children", "draft"]

/** Without a `tone` the icon draws in the muted text colour. */
export function StatusIcon({ kind, tone }: { kind: StatusKind; tone?: Tone }) {
  const color = tone ? `tone.${tone}.fg` : "text.muted"
  return (
    <Box
      as="span"
      role="img"
      aria-label={STATUS_LABELS[kind]}
      color={color}
      display="inline-flex"
      alignItems="center"
      justifyContent="center"
      w="4"
      h="4"
    >
      {kind === "running" ? (
        <Box
          as="span"
          w="full"
          h="full"
          borderRadius="full"
          borderWidth="2px"
          borderColor="currentColor"
          borderTopColor="transparent"
          animation="spin 1s linear infinite"
          _motionReduce={{ animation: "none" }}
        />
      ) : (
        <svg
          role="presentation"
          viewBox="0 0 16 16"
          width="100%"
          height="100%"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.5"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <circle
            cx="8"
            cy="8"
            r="5.5"
            strokeDasharray={DASHED.includes(kind) ? "2 2.4" : undefined}
          />
          {MARKS[kind] && <path d={MARKS[kind]} />}
        </svg>
      )}
    </Box>
  )
}
