import type { KeptTickets } from "../generated/server"

export interface KeptRow {
  address: string
  title: string
  /** "follow-up 1048" or "web-ui/04". */
  label: string
}

/** The picker's label for a ticket address: a follow-up by its number, any other as epic/id. */
export function keptLabel(address: string): string {
  const path = address.slice(address.indexOf(":") + 1)
  const slash = path.lastIndexOf("/")
  const epic = path.slice(0, slash)
  const id = path.slice(slash + 1)
  return epic === "follow-ups" || epic === "follow-ups-archived" ? `follow-up ${id}` : path
}

/** Every ticket the server says a Duplicate close can keep, as rows. The server owns the set. */
export function keptRows(reply: KeptTickets | null | undefined): KeptRow[] {
  return (reply?.tickets ?? []).map((t) => ({
    address: t.address,
    title: t.title,
    label: keptLabel(t.address),
  }))
}

/** The rows whose title or label has the query in it. */
export function filterKept(rows: KeptRow[], query: string): KeptRow[] {
  const q = query.trim().toLowerCase()
  if (!q) return rows
  return rows.filter((r) => `${r.title} ${r.label}`.toLowerCase().includes(q))
}

/** The picked row, or undefined when the address is not among the rows. */
export const pickedRow = (rows: KeptRow[], address: string | null): KeptRow | undefined =>
  rows.find((r) => r.address === address)
