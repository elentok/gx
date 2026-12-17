import { useState } from "react"
import type { DiffComment } from "../generated/diffwire"
import { useLatest } from "../hooks"
import type { DiffBlobsBody } from "./api"
import { type CommentDraft, boxAnchor, boxHeading, quotedLines } from "./commentDraft"
import { CommentBox } from "./CommentBox"
import type { AddCommentResult } from "./commentsApi"
import type { MatchPage } from "./commentMatch"
import type { PartAnnotation, PatchPart } from "./DiffFileCard"
import { rangeLines, type Row } from "./rowModel"
import { savedAnnotations } from "./savedCards"

/**
 * The comment draft of the open file, and the annotations that draw it with the saved cards.
 * The draft lives above the file card, so it survives a file switch and a refetch.
 */
export function useCommentDraft({
  rows,
  head,
  anchor,
  selected,
  loaded,
  comments,
  matchPage,
  save,
  blobs,
}: {
  /** Both sides of the open file, once an expansion has loaded them. */
  blobs: () => DiffBlobsBody | undefined
  rows: Row[]
  head: number
  anchor: number | null
  selected: string | undefined
  loaded: { file: string; parts: PatchPart[] } | undefined
  comments: DiffComment[]
  matchPage: MatchPage
  save: (d: CommentDraft) => Promise<AddCommentResult>
}) {
  const [draft, setDraft] = useState<CommentDraft>()
  const draftRef = useLatest(draft)
  const openBox = () => {
    const d = draftRef.current
    if (d) {
      if (d.file === selected) setDraft({ ...d, focusTick: d.focusTick + 1 })
      return
    }
    const headRow = rows[head]
    if (!selected || !loaded || !headRow) return
    const { side, start, end } = rangeLines(rows, anchor ?? head, head)
    const part = loaded.parts[headRow.part]
    setDraft({
      file: selected,
      part: headRow.part,
      side,
      start,
      end,
      quoted: quotedLines(part?.text ?? "", side, start, end, blobs()?.[side].text ?? undefined),
      commit: part?.sha,
      text: "",
      saving: false,
      focusTick: 0,
    })
  }
  const saveDraft = async () => {
    const d = draftRef.current
    if (!d || d.saving || d.text.trim() === "") return
    setDraft({ ...d, saving: true, error: undefined })
    const failed = (error: string) => setDraft((cur) => cur && { ...cur, saving: false, error })
    try {
      const result = await save(d)
      if (result.kind === "saved") setDraft(undefined)
      else failed(result.reason)
    } catch {
      failed("Could not save the comment.")
    }
  }
  const boxAt = draft && draft.file === selected ? boxAnchor(rows, draft) : undefined
  const saved =
    selected && loaded?.file === selected
      ? savedAnnotations(comments, matchPage, selected, loaded.parts)
      : []
  const box: PartAnnotation | undefined =
    draft && boxAt
      ? {
          part: draft.part,
          ...boxAt,
          render: () => (
            <CommentBox
              heading={boxHeading(draft)}
              text={draft.text}
              error={draft.error}
              focusTick={draft.focusTick}
              onChange={(text) => setDraft((d) => d && { ...d, text, error: undefined })}
              onSave={saveDraft}
              onCancel={() => setDraft(undefined)}
            />
          ),
        }
      : undefined
  // One list: the saved cards and the open box, in the order they draw.
  const annotations = box ? [...saved, box] : saved
  return { openBox, annotations, writing: boxAt !== undefined }
}
