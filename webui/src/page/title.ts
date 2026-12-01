// Pages pass a `PageTitle` to the page frame, which writes `document.title`.
// An empty `name` renders as none.
export type PageTitle =
  | {
      kind:
        | "Stats"
        | "Agents"
        | "Cleanup"
        | "Tips"
        | "Backlog"
        | "One-offs"
        | "Follow-ups"
        | "Initiatives"
      name?: never
    }
  | {
      kind: "Epics" | "Diff" | "Chat draft" | "Design draft" | "Settings" | "Scheduled prompts"
      name?: string
    }
  | {
      kind:
        | "Epic"
        | "Design"
        | "Map"
        | "Triage"
        | "Ticket"
        | "Answer question"
        | "File"
        | "Initiative"
      name: string
    }

const SEPARATOR = " · "

// `actionable` prefixes `(n) `, hidden at zero like the top bar badge.
export function formatTitle({ kind, name }: PageTitle, actionable = 0): string {
  const text = [name, kind, "gx"].filter(Boolean).join(SEPARATOR)
  return actionable > 0 ? `(${actionable}) ${text}` : text
}
