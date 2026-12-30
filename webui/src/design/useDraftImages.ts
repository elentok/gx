import { useState, useSyncExternalStore } from "react"
import type { PromptFile } from "../generated/server"
import {
  draftImageUrl,
  MSG_DRAFT_GONE,
  savedFile,
  type RemoveDraftImage,
  type UploadDraftImage,
} from "./draftImageApi"
import { checkImages } from "./imageLimits"
import { failedUploads, type ComposerImage } from "./useComposerImages"

interface Entry {
  key: string
  /** The saved image; the server's list is the truth for these. */
  id?: string
  /** An upload this tab runs or can retry. */
  file?: File
  /** Set for a file that is not an image; see `ComposerImage.file`. */
  info?: ComposerImage["file"]
  failed?: string
  /** A file refused before any upload: its reason, remove only. */
  refused?: string
}

export interface DraftImages {
  images: ComposerImage[]
  readyIds: string[]
  uploading: number
  /** Every failed tile, refused images included; a too large file is not one. */
  failed: number
  /** The last limit refusal, "" when none. */
  error: string
  /** Every tile but the refused ones: what the 10-image limit counts. */
  count: number
  addFiles: (files: File[]) => Promise<void>
  retry: (key: string) => void
  remove: (key: string) => void
  /** Replaces the list with the server's (a loaded or new draft). */
  reset: (saved: SavedImages) => void
  urlOf: (id: string) => string
}

/** A draft's images and files as the server lists them: `files` describes the ids that are not images. */
export interface SavedImages {
  images: string[]
  files: PromptFile[]
}

const savedEntries = ({ images, files }: SavedImages): Entry[] =>
  images.map((id) => ({ key: id, id, info: files.find((f) => f.id === id) }))

/** One draft's tiles. */
export class ImageSlot {
  entries: Entry[]
  private subs = new Set<() => void>()
  constructor(saved: SavedImages) {
    this.entries = savedEntries(saved)
  }
  set(entries: Entry[]) {
    this.entries = entries
    for (const f of this.subs) f()
  }
  subscribe = (f: () => void) => {
    this.subs.add(f)
    return () => void this.subs.delete(f)
  }
}

/**
 * Image state of a draft: the server's ids plus the uploads this tab runs. `ensureDraft` resolves to the
 * draft's id, saving the text first when the draft has none yet; `draftId` reads the current id for urls and removes.
 */
export function useDraftImages({
  slot,
  draftId,
  ensureDraft,
  upload: send,
  remove: erase,
  url = draftImageUrl,
}: {
  slot: ImageSlot
  draftId: () => string | undefined
  ensureDraft: () => Promise<string>
  upload: UploadDraftImage
  remove: RemoveDraftImage
  /** The image's url; the Design draft routes by default. */
  url?: (draftId: string, image: string) => string
}): DraftImages {
  const entries = useSyncExternalStore(slot.subscribe, () => slot.entries)
  const change = (fn: (cur: Entry[]) => Entry[]) => slot.set(fn(slot.entries))
  const [error, setError] = useState("")
  const patch = (key: string, p: Partial<Entry>) =>
    change((cur) => cur.map((e) => (e.key === key ? { ...e, ...p } : e)))
  const counted = () => slot.entries.filter((e) => !e.refused).length

  const upload = (key: string, file: File) => {
    patch(key, { file, failed: undefined })
    ensureDraft()
      .then(async (draft) => ({ draft, saved: await send(draft, file) }))
      .then(
        ({ draft, saved }) => {
          const { id } = saved
          // Removed while uploading: the file just saved has no owner left.
          if (!slot.entries.some((e) => e.key === key))
            return void erase(draft, id).catch(() => undefined)
          change((cur) =>
            cur.map((e) => (e.key === key ? { key, id, info: savedFile(e.info, saved) } : e)),
          )
        },
        (err) => {
          if (slot.entries.some((e) => e.key === key))
            patch(key, { failed: err instanceof Error ? err.message : "Upload failed" })
        },
      )
  }

  const addFiles = async (files: File[]) => {
    const { checked, error: err } = await checkImages(files, counted())
    setError(err)
    for (const { upload: file, refused, info } of checked) {
      const key = crypto.randomUUID()
      change((cur) => [...cur, { key, info, refused }])
      if (file) upload(key, file)
    }
  }

  const retry = (key: string) => {
    const e = slot.entries.find((x) => x.key === key)
    if (e?.failed && e.file) upload(key, e.file)
  }

  const remove = (key: string) => {
    const e = slot.entries.find((x) => x.key === key)
    change((cur) => cur.filter((x) => x.key !== key))
    const draft = draftId()
    if (e?.id && draft) void erase(draft, e.id).catch(() => undefined)
  }

  const reset = (saved: SavedImages) => {
    setError("")
    change(() => savedEntries(saved))
  }

  const urlOf = (id: string) => url(draftId() ?? "", id)
  const tile = (e: Entry): ComposerImage => {
    if (e.id) return { key: e.key, state: "ready", url: urlOf(e.id), canRetry: false }
    if (e.refused) return { key: e.key, state: "failed", message: e.refused, canRetry: false }
    if (e.failed)
      return {
        key: e.key,
        state: "failed",
        message: e.failed,
        canRetry: e.failed !== MSG_DRAFT_GONE,
      }
    return { key: e.key, state: "uploading", canRetry: false }
  }
  const images = entries.map((e): ComposerImage => ({ ...tile(e), file: e.info }))
  return {
    images,
    readyIds: entries.flatMap((e) => (e.id ? [e.id] : [])),
    uploading: images.filter((i) => i.state === "uploading").length,
    failed: failedUploads(images).length,
    error,
    count: entries.filter((e) => !e.refused).length,
    addFiles,
    retry,
    remove,
    reset,
    urlOf,
  }
}
