import type { EpicCosts } from "../generated/server"
import { fetchJson, type DetailResult } from "../ticket/detail"

export type { EpicCosts }

export type FetchEpicCosts = (address: string) => Promise<DetailResult<EpicCosts>>

export const fetchEpicCosts: FetchEpicCosts = (address) =>
  fetchJson(`/v1/epics/costs?address=${encodeURIComponent(address)}`, "epic costs")
