export const STATS_SECTIONS = [
  { slug: "spend", label: "Spend" },
  { slug: "throughput", label: "Throughput" },
  { slug: "cost", label: "Cost and effort" },
  { slug: "grilling", label: "Grilling" },
  { slug: "friction", label: "Friction" },
  { slug: "launch", label: "Launch" },
  { slug: "checks", label: "Checks" },
  { slug: "design", label: "Design" },
  { slug: "web-performance", label: "Web performance" },
  { slug: "mental-health", label: "Mental health" },
] as const

// Listed only while a card is pinned (or while it is open), so it is not in STATS_SECTIONS.
export const PINNED_SECTION = { slug: "pinned", label: "Pinned" } as const

export type StatsSlug = (typeof STATS_SECTIONS)[number]["slug"] | typeof PINNED_SECTION.slug

export const DEFAULT_SECTION: StatsSlug = "throughput"

export const isSectionSlug = (s: string): s is StatsSlug =>
  s === PINNED_SECTION.slug || STATS_SECTIONS.some((x) => x.slug === s)

// Only Project and Range carry between the old sections; every other param belongs to one section.
export function sectionSearch(search: URLSearchParams, from: StatsSlug, to: StatsSlug): string {
  const next = new URLSearchParams()
  if (from !== "spend" && to !== "spend") {
    for (const key of ["project", "range"]) {
      const v = search.get(key)
      if (v) next.set(key, v)
    }
  }
  const s = next.toString()
  return s ? `?${s}` : ""
}
