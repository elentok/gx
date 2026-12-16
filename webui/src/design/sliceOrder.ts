import type { QueueResult } from "../generated/server"
import type { SliceOrderRequest } from "../generated/ops"
import { postJson } from "./open"

/** Sets a Design's new Slice order. The server runs the same code as `gx tickets slices order`. */
export type PostSliceOrder = (body: SliceOrderRequest) => Promise<QueueResult>

export const postSliceOrder: PostSliceOrder = postJson<QueueResult>("/v1/epics/slices-order")
