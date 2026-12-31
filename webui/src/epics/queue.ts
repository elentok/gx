import { apiFetch } from "../apiFetch"
import type { RebasePreview } from "../generated/rebaseprogress"
import { ReasonConfirmNeeded } from "../generated/server"
import { WriteError } from "../useWrite"

export interface EpicWriteBody {
  address: string
  /** The web mux refuses a queue write without a state token; the epic's list state is enough. */
  state: string
}

/** An epic merge's outcome: the root paused (`parked`, with `message`), a merge ticket was forked, or a PR branch was `rebased`. */
export type EpicWriteResult =
  | {
      refused?: false
      merged?: boolean
      parked?: boolean
      park_kind?: string
      message?: string
      merge_ticket?: string
      rebased?: boolean
    }
  | { refused: true; reason: string; message: string }

export type PostEpicWrite = (body: EpicWriteBody) => Promise<EpicWriteResult>

// Same-origin, so the browser sends the Origin header the server's CSRF guard checks.
async function postEpicWrite<R = EpicWriteResult>(path: string, body: EpicWriteBody): Promise<R> {
  const res = await apiFetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  })
  if (!res.ok)
    throw new WriteError((await res.text().catch(() => "")).trim() || `HTTP ${res.status}`)
  const result = await res.json().catch(() => null)
  if (result) return result
  throw new WriteError(`HTTP ${res.status}`)
}

export const postQueueAdd: PostEpicWrite = (body) => postEpicWrite("/v1/queue/add", body)
export const postQueueRemove: PostEpicWrite = (body) => postEpicWrite("/v1/queue/remove", body)

/** The merge route takes the same address and state token as a queue add. */
export const postEpicMerge: PostEpicWrite = (body) => postEpicWrite("/v1/epics/merge", body)

export const postEpicStashMerge: PostEpicWrite = (body) =>
  postEpicWrite("/v1/epics/stash-merge", body)

export const postEpicCreatePR: PostEpicWrite = (body) => postEpicWrite("/v1/epics/create-pr", body)

export type AttachPRResult =
  | {
      refused?: false
      /** `merged`: the epic is now merged. `adopted`: an open PR is now linked. */
      state?: string
      /** The server wrote nothing: ask this question, then post again with `confirm`. */
      confirm_needed?: string
    }
  | { refused: true; reason: string; message: string }

/** A merged PR is refused until confirmed. That is a question, so it does not come back as a refusal. */
export async function postEpicAttachPR(
  body: EpicWriteBody & { confirm?: boolean },
): Promise<AttachPRResult> {
  const res = await postEpicWrite<AttachPRResult>("/v1/epics/attach-pr", body)
  return res.refused && res.reason === ReasonConfirmNeeded ? { confirm_needed: res.message } : res
}

export const postEpicMarkMerged: PostEpicWrite = (body) =>
  postEpicWrite("/v1/epics/mark-merged", body)

export const postEpicTryAgain: PostEpicWrite = (body) => postEpicWrite("/v1/epics/try-again", body)

export const postEpicStopOpeningPR: PostEpicWrite = (body) =>
  postEpicWrite("/v1/epics/stop-opening-pr", body)

export const postEpicRebase: PostEpicWrite = (body) => postEpicWrite("/v1/epics/rebase", body)

// The two exits of a failed rebase, for the card footer and the epic page panel.
export const postEpicRebaseTryAgain: PostEpicWrite = (body) =>
  postEpicWrite("/v1/epics/rebase-try-again", body)

export const postEpicRebaseResume: PostEpicWrite = (body) =>
  postEpicWrite("/v1/epics/rebase-resume-without", body)

export type RebasePushPreviewResult =
  | { refused?: false; remote_commits?: string[] }
  | { refused: true; reason: string; message: string }

export const postEpicRebasePushPreview = (body: EpicWriteBody) =>
  postEpicWrite<RebasePushPreviewResult>("/v1/epics/rebase-push-preview", body)
export const postEpicRebasePushAgain: PostEpicWrite = (body) =>
  postEpicWrite("/v1/epics/rebase-push-again", body)

export type RebasePreviewResult =
  | { refused?: false; rebase_preview: RebasePreview }
  | { refused: true; reason: string; message: string }

export const postEpicRebasePreview = (body: EpicWriteBody) =>
  postEpicWrite<RebasePreviewResult>("/v1/epics/rebase-preview", body)

/** Records the card's current Needs-you or Merged state as seen, which clears its sidebar bold. */
export async function postEpicMarkSeen(address: string): Promise<void> {
  await apiFetch("/v1/epics/mark-seen", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ address }),
  })
}
