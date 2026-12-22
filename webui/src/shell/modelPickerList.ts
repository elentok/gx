import type {
  ModelVersion,
  SessionInfo,
  SessionModelRow,
  SessionModelsResponse,
} from "../generated/server"
import { fuzzyScore } from "../nav/fuzzy"
import { modelShortName, type ModelLabel } from "../modelName"

export type PickerRow = {
  id: string
  label: ModelLabel
  current: boolean
  outdated: boolean
  efforts: string[]
  defaultEffort?: string
}

const cmpVersion = (a?: ModelVersion, b?: ModelVersion) =>
  (b?.major ?? 0) - (a?.major ?? 0) || (b?.minor ?? 0) - (a?.minor ?? 0)

/**
 * The flat picker list: `rows` is every model in list order, `short` the rows shown at first and
 * `hidden` those behind "More models (N)"; N is `hidden.length`, and 0 means no More row.
 */
export type PickerList = { rows: PickerRow[]; short: PickerRow[]; hidden: PickerRow[] }

/**
 * The flat list: families by newest version (ties alphabetical), models newest first, family-less
 * models last. The short list holds each family's newest model, then the current one when it is
 * not the newest of its family; the rest is hidden. The session's own model is always listed, so a missing list still shows it.
 */
export function buildPickerList(
  models: SessionModelsResponse | undefined,
  { harness, model }: Pick<SessionInfo, "harness" | "model">,
): PickerList {
  const src: SessionModelRow[] = [...(models?.models ?? [])]
  const own = model ?? ""
  if (own && !src.some((r) => r.current || r.id === own)) src.push({ id: own, efforts: [] })
  const byFamily = new Map<string, SessionModelRow[]>()
  const familyless: SessionModelRow[] = []
  for (const r of src) {
    if (!r.family) familyless.push(r)
    else byFamily.set(r.family, [...(byFamily.get(r.family) ?? []), r])
  }
  const families = [...byFamily].map(([family, list]) => {
    const sorted = [...list].sort((a, b) => cmpVersion(a.version, b.version))
    return { family, newest: sorted[0].version, sorted }
  })
  families.sort((a, b) => cmpVersion(a.newest, b.newest) || a.family.localeCompare(b.family))
  const ordered = [...families.flatMap((f) => f.sorted), ...familyless]
  const rows: PickerRow[] = []
  const short: PickerRow[] = []
  const hidden: PickerRow[] = []
  const pinned: PickerRow[] = []
  for (const r of ordered) {
    const current = !!r.current || (own !== "" && r.id === own)
    const pr: PickerRow = {
      id: r.id,
      label: modelShortName(r.id, harness),
      current,
      outdated: !!r.latest,
      efforts: r.efforts ?? [],
      defaultEffort: r.switch_effort,
    }
    rows.push(pr)
    // The current model, when a newer one exists, comes after the newest of each family.
    if (current && pr.outdated) pinned.push(pr)
    else (current || (!!r.family && !r.latest) ? short : hidden).push(pr)
  }
  short.push(...pinned)
  return { rows, short, hidden }
}

/**
 * A blank query returns the list untouched. Otherwise every model (short and hidden) that matches
 * comes back as one flat list, best `fuzzyScore` first with list order breaking ties, and nothing
 * stays hidden.
 */
export function filterPickerList(list: PickerList, query: string): PickerList {
  const q = query.trim()
  if (!q) return list
  const ranked = list.rows
    .map((row, i) => ({ row, i, score: fuzzyScore(row.label, q) }))
    .filter((m): m is { row: PickerRow; i: number; score: number } => m.score !== null)
    .sort((a, b) => a.score - b.score || a.i - b.i)
    .map((m) => m.row)
  return { rows: ranked, short: ranked, hidden: [] }
}

// Mirrors claudeEfforts in modelrules/modelrules.go.
const CLAUDE_EFFORTS = ["low", "medium", "high", "xhigh", "max"]

/**
 * The id of the list row a tier model stands for. A tier may name a family alias (`opus`) that no
 * row carries, so it takes the family's newest row (the list is newest first). A model with no
 * matching row comes back unchanged.
 */
export function resolveTierModel(list: PickerList, model: string, harness: string): string {
  if (!model || list.rows.some((r) => r.id === model) || harness !== "claude") return model
  return list.rows.find((r) => r.id.startsWith(`claude-${model}-`))?.id ?? model
}

/**
 * The effort a model runs with, following modelrules.Effort: an empty wanted effort stays empty,
 * a listed one is kept, else the route's `switch_effort`, else (Claude) the nearest lower level or
 * the lowest listed one. Empty for a model with no effort control.
 */
export function effortFor(row: PickerRow, wanted: string | undefined, harness?: string): string {
  if (row.efforts.length === 0 || !wanted) return ""
  if (row.efforts.includes(wanted)) return wanted
  if (row.defaultEffort && row.efforts.includes(row.defaultEffort)) return row.defaultEffort
  if (harness === "codex") return row.efforts[0]
  const rank = (e: string) => CLAUDE_EFFORTS.indexOf(e)
  const known = row.efforts.filter((e) => rank(e) >= 0).sort((a, b) => rank(a) - rank(b))
  const lower = known.filter((e) => rank(e) < rank(wanted))
  return lower.at(-1) ?? known[0] ?? row.efforts[0]
}
