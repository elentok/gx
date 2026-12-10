import type { ModelCost } from "../generated/server"

export type ModelShare = { label: string; cost: number; percent: number }

/** shortModel drops the "claude-" prefix and a trailing date: claude-haiku-4-5-20251001 → haiku-4-5. */
export const shortModel = (model: string) => model.replace(/^claude-/, "").replace(/-\d{8}$/, "")

/**
 * modelShares is each model's share of a step's cost, in the order given. The
 * cost the models do not cover is "other", shown only from 1% up. Saved costs
 * can be a little below the models' sum, so the bigger of the two is 100%.
 */
export function modelShares(
  models: ModelCost[] | undefined,
  cost: number | undefined,
): ModelShare[] {
  if (!models?.length) return []
  const covered = models.reduce((sum, m) => sum + m.cost, 0)
  const total = Math.max(cost ?? 0, covered)
  if (total <= 0) return []
  const shares = models.map((m) => ({
    label: shortModel(m.model),
    cost: m.cost,
    percent: Math.round((m.cost / total) * 100),
  }))
  const other = total - covered
  if (other / total >= 0.01) {
    shares.push({ label: "other", cost: other, percent: Math.round((other / total) * 100) })
  }
  return shares
}
