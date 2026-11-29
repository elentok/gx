import type { SessionImageResult } from "../generated/server"
import { fetchJson, type DetailResult } from "../ticket/detail"

export type FetchMapImages = (
  address: string,
  archived?: boolean,
) => Promise<DetailResult<SessionImageResult[]>>

// An archived map can share its address with a live one, which wins unless asked.
const side = (archived?: boolean) => (archived ? "&archived=true" : "")

/** The ids of the map's images/ folder, in order; a Design with no folder lists none. */
export const fetchMapImages: FetchMapImages = (address, archived) =>
  fetchJson(`/v1/designs/images?epic=${encodeURIComponent(address)}${side(archived)}`, "map images")

export function mapImageUrl(address: string, image: string, archived?: boolean): string {
  return `/v1/designs/images/read?epic=${encodeURIComponent(address)}&id=${encodeURIComponent(image)}${side(archived)}`
}
