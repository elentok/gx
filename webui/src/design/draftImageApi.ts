import { apiFetch } from "../apiFetch"
import type { SessionImageResult, SessionResult } from "../generated/server"
import { postJson, readWrite } from "./open"

/** What the server saved. It names images too, so a name does not say that this is a file. */
export type Uploaded = { id: string; name?: string }

/** A file's entry takes the server's cleaned name; an image has no entry to rename. */
export const savedFile = <F extends { name: string }>(
  guess: F | undefined,
  { name }: Uploaded,
): F | undefined => (guess && name ? { ...guess, name } : guess)

/** The upload's name parameter: without it the server takes images only. */
export const nameQuery = (file: Blob): string =>
  file instanceof File ? `&name=${encodeURIComponent(file.name)}` : ""

/** Posts the raw bytes; resolves to what was saved, rejects with the refusal or error message. */
export type UploadDraftImage = (draftId: string, file: Blob) => Promise<Uploaded>
export type RemoveDraftImage = (draftId: string, image: string) => Promise<unknown>

export const MSG_DRAFT_GONE = "Draft is gone"

export interface DraftImageApi {
  upload: UploadDraftImage
  remove: RemoveDraftImage
  url: (draftId: string, image: string) => string
}

/** The upload, remove and url calls of a draft kind whose image routes live under `base`. */
export function draftImageApi(base: string): DraftImageApi {
  const postRemove = postJson(`${base}/delete`)
  return {
    upload: async (draftId, file) => {
      const res = await apiFetch(`${base}?id=${encodeURIComponent(draftId)}${nameQuery(file)}`, {
        method: "POST",
        headers: { "Content-Type": "application/octet-stream" },
        body: file,
      })
      const result = await readWrite<SessionImageResult & SessionResult>(res)
      if (result.reason === "draft-gone") throw new Error(MSG_DRAFT_GONE)
      if (result.refused || !result.id) throw new Error(result.message || "Upload failed")
      return { id: result.id, name: result.name }
    },
    remove: (draftId, image) => postRemove({ id: draftId, image }),
    url: (draftId, image) =>
      `${base}?id=${encodeURIComponent(draftId)}&image=${encodeURIComponent(image)}`,
  }
}

const design = draftImageApi("/v1/designs/drafts/images")
export const uploadDraftImage = design.upload
export const removeDraftImage = design.remove
export const draftImageUrl = design.url

/** The chat drafts' image routes. */
export const chatDraftImages = draftImageApi("/v1/agents/drafts/images")
