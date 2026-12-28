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
        | "Closed chats"
        | "One-offs"
        | "Follow-ups"
        | "Initiatives"
        | "Projects"
      name?: never
    }
  | {
      kind:
        | "Epics"
        | "Diff"
        | "Chat draft"
        | "Design draft"
        | "Settings"
        | "Scheduled prompts"
        | "Presentations"
      name?: string
    }
  | {
      kind: "Epic" | "Design" | "Map" | "Ticket" | "Answer question" | "File" | "Initiative"
      name: string
    }

const SEPARATOR = " · "

// `actionable` prefixes `(n) `, hidden at zero like the top bar badge.
export function formatTitle({ kind, name }: PageTitle, actionable = 0): string {
  const text = [name, kind, "gx"].filter(Boolean).join(SEPARATOR)
  return actionable > 0 ? `(${actionable}) ${text}` : text
}
