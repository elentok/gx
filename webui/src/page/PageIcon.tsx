const PATHS = {
  epic: "M3 4.5h10M3 8h10M3 11.5h6",
  design: "M10.5 2.5l3 3-7.5 7.5H3v-3l7.5-7.5z",
  triage: "M2 9l2-5.5h8L14 9v3.5H2V9zM2 9h3.5l.8 1.5h3.4L10.5 9H14",
  epics: "M3 3.5h10M3 6.5h10M3 9.5h10M3 12.5h6",
  stats: "M3.5 13V8M8 13V3M12.5 13V6",
  cleanup: "M3.5 4.5h9M6.5 4.5V3h3v1.5M4.5 4.5l.5 8.5h6l.5-8.5M7 7v4M9 7v4",
  tips: "M8 2.5a4 4 0 0 0-2 7.5v1.5h4V10a4 4 0 0 0-2-7.5zM6.5 13.5h3",
  settings: "M3 5h10M3 11h10M6 3v4M10 9v4",
  ticket: "M3 4h10v8H3zM6 7h4M6 9.5h3",
  agent: "M3 3.5h10v7H8l-3 2.5v-2.5H3z",
  backlog: "M2.5 5h11v8h-11zM4.5 3h7M6 8h4",
  initiative: "M3 13V3M3 4h8l-1.5 2.5L11 9H3",
  followUps: "M3 13l5-5M6.5 4l3-1.5 3 3L11 8.5l-4.5-4.5zM9 13h5",
  oneOffs: "M8.5 2.5L4 9h4l-.5 4.5L12 7H8z",
} as const

/** The large icon in a PageHeader for the pages that have a kind. */
export function PageIcon({ kind }: { kind: keyof typeof PATHS }) {
  return (
    <svg
      aria-hidden="true"
      data-page-icon={kind}
      viewBox="0 0 16 16"
      width="28"
      height="28"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={PATHS[kind]} />
    </svg>
  )
}
