import { useCallback, useEffect, useRef, useState } from "react"
import { useImageDraft } from "../drafts"
import { useLatest } from "../hooks"
import { checkImages } from "./imageLimits"
import { deleteSessionImage, sessionImageUrl, uploadSessionImage } from "./sessionImages"

export const MSG_CUT_OFF = "Upload cut off"

export interface ComposerImage {
  key: string
  state: "ready" | "uploading" | "failed"
  /**
   * The picture: the saved file for a ready image (also what a thumbnail restored from the draft shows), or
   * an object URL of the local file for an upload running or failed in this tab. None for a cut-off or refused one.
   */
  url?: string
  message?: string
  /** False for a failed upload whose file this tab no longer has: remove only. */
  canRetry: boolean
  /** The file's name, known only for an image this tab uploaded; the viewer shows it. */
  name?: string
}

export interface ComposerImages {
  images: ComposerImage[]
  /** Ready ids in draft order. */
  readyIds: string[]
  uploading: number
  failed: number
  /** An upload still runs or failed: Send stays off. */
  blocking: boolean
  /** Text or a ready image: a ready image makes the turn sendable without text. */
  hasContent: (text: string) => boolean
  /** The one can-send rule. */
  canSend: (text: string) => boolean
  /** The `images` field of a prompt post, empty when no image is ready. */
  payload: { images?: string[] }
  /** The last limit refusal, "" when none. */
  error: string
  addFiles: (files: File[]) => Promise<void>
  retry: (key: string) => void
  remove: (key: string) => void
  /** Takes an image out of the list and the payload without deleting it, until `remove` or `unhide`. */
  hide: (key: string) => void
  unhide: (key: string) => void
  /** Empties the draft once a send succeeded. */
  clear: () => void
  /** Swaps the draft for these ready ids; the server already removed the old files, so none are deleted. */
  replace: (ids: string[]) => void
  /** Adds these ready ids after the draft's own entries; nothing is deleted. */
  append: (ids: string[]) => void
}

/** Image draft of a session plus the uploads this tab runs. A pending entry this tab does not run reads as cut off. */
export function useComposerImages(sessionId: string): ComposerImages {
  const [draft, update] = useImageDraft(sessionId)
  // Files and failures of uploads started by this tab only; never persisted.
  // `url` is the object URL of the file, made once per entry so the preview stays put across renders.
  const local = useRef(new Map<string, { file: File; url: string; failed?: string }>())
  const dropLocal = useCallback((key: string) => {
    const entry = local.current.get(key)
    if (entry) URL.revokeObjectURL(entry.url)
    local.current.delete(key)
  }, [])
  const dropAllLocal = useCallback(() => {
    for (const { url } of local.current.values()) URL.revokeObjectURL(url)
    local.current.clear()
  }, [])
  useEffect(() => dropAllLocal, [dropAllLocal])
  // File names outlive the upload, so a ready image keeps its name in the viewer.
  const names = useRef(new Map<string, string>())
  const count = useLatest(draft.length)
  const [, rerender] = useState(0)
  const touch = useCallback(() => rerender((n) => n + 1), [])

  const upload = useCallback(
    (key: string, file: File) => {
      // A retry passes the same file to the same key: keep its URL.
      const url = local.current.get(key)?.url ?? URL.createObjectURL(file)
      local.current.set(key, { file, url })
      if (file.name) names.current.set(key, file.name)
      touch()
      uploadSessionImage(sessionId, file).then(
        (id) => {
          // Removed while uploading: the file just saved has no owner left.
          if (!local.current.has(key)) {
            void deleteSessionImage(sessionId, id).catch(() => undefined)
            return
          }
          dropLocal(key)
          update((cur) => cur.map((e) => (e.key === key ? { ...e, id } : e)))
          touch()
        },
        (err) => {
          if (!local.current.has(key)) return
          local.current.set(key, {
            file,
            url,
            failed: err instanceof Error ? err.message : "Upload failed",
          })
          touch()
        },
      )
    },
    [sessionId, update, touch, dropLocal],
  )

  const [error, setError] = useState("")
  // Refused files stay as removable thumbnails with their own reason; they never reach the draft.
  const [refused, setRefused] = useState<{ key: string; message: string }[]>([])
  const addFiles = useCallback(
    async (files: File[]) => {
      const { accepted, error, refused: bad } = await checkImages(files, count.current)
      setError(error)
      setRefused((cur) => [
        ...cur,
        ...bad.map((b) => ({ key: crypto.randomUUID(), message: b.message })),
      ])
      for (const file of accepted) {
        const key = crypto.randomUUID()
        update((cur) => [...cur, { key }])
        upload(key, file)
      }
    },
    [update, upload],
  )

  const retry = useCallback(
    (key: string) => {
      const entry = local.current.get(key)
      if (entry?.failed) upload(key, entry.file)
    },
    [upload],
  )

  // Hidden while the viewer's Undo toast is open: out of the list, the send payload and the counts, but not yet deleted.
  const [pending, setPending] = useState<string[]>([])
  const hide = useCallback((key: string) => setPending((cur) => [...cur, key]), [])
  const unhide = useCallback((key: string) => setPending((cur) => cur.filter((k) => k !== key)), [])

  const remove = useCallback(
    (key: string) => {
      setPending((cur) => cur.filter((k) => k !== key))
      const entry = draft.find((e) => e.key === key)
      setRefused((cur) => cur.filter((r) => r.key !== key))
      dropLocal(key)
      update((cur) => cur.filter((e) => e.key !== key))
      touch()
      if (entry?.id) void deleteSessionImage(sessionId, entry.id).catch(() => undefined)
    },
    [draft, sessionId, update, touch, dropLocal],
  )

  // After a send the server owns the files: drop the draft without deleting them.
  const clear = useCallback(() => {
    dropAllLocal()
    setRefused([])
    update(() => [])
    touch()
  }, [update, touch, dropAllLocal])

  const replace = useCallback(
    (ids: string[]) => {
      dropAllLocal()
      setRefused([])
      update(() => ids.map((id) => ({ key: crypto.randomUUID(), id })))
      touch()
    },
    [update, touch, dropAllLocal],
  )

  const append = useCallback(
    (ids: string[]) => {
      update((cur) => [...cur, ...ids.map((id) => ({ key: crypto.randomUUID(), id }))])
      touch()
    },
    [update, touch],
  )

  const shown = draft.filter((e) => !pending.includes(e.key))
  const images: ComposerImage[] = shown.map((e) => {
    const mine = local.current.get(e.key)
    const name = names.current.get(e.key)
    if (e.id)
      return {
        key: e.key,
        state: "ready",
        url: sessionImageUrl(sessionId, e.id),
        canRetry: false,
        name,
      }
    if (mine && !mine.failed)
      return { key: e.key, state: "uploading", url: mine.url, canRetry: false, name }
    if (mine?.failed)
      return {
        key: e.key,
        state: "failed",
        url: mine.url,
        message: mine.failed,
        canRetry: true,
        name,
      }
    return { key: e.key, state: "failed", message: MSG_CUT_OFF, canRetry: false, name }
  })
  // Refused thumbnails do not count as failed uploads: they never block a send.
  const failed = images.filter((i) => i.state === "failed").length
  images.push(
    ...refused.map(
      (r): ComposerImage => ({ key: r.key, state: "failed", message: r.message, canRetry: false }),
    ),
  )
  const readyIds = shown.flatMap((e) => (e.id ? [e.id] : []))
  const uploading = images.filter((i) => i.state === "uploading").length
  const blocking = uploading > 0 || failed > 0
  const hasContent = (text: string) => text.trim() !== "" || readyIds.length > 0
  return {
    images,
    readyIds,
    uploading,
    failed,
    blocking,
    hasContent,
    canSend: (text) => hasContent(text) && !blocking,
    payload: readyIds.length > 0 ? { images: readyIds } : {},
    error,
    addFiles,
    retry,
    remove,
    hide,
    unhide,
    clear,
    replace,
    append,
  }
}
