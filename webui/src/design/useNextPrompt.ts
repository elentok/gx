import { useState } from "react"
import { NextOpEdit, type NextOp } from "../generated/ops"
import type { SessionInfo } from "../generated/server"
import { moveNextPromptBack } from "./nextPromptEdit"
import type { NextPromptCall } from "./open"
import type { ComposerImages } from "./useComposerImages"
import type { usePromptSend } from "./usePromptSend"
import { nextOf } from "./view"

/** The Next prompt of a composer: the strip's prompt, the Edit move-back and its note flag. */
export function useNextPrompt(
  session: SessionInfo,
  {
    write,
    text,
    setText,
    images,
    nextCall,
    afterEdit,
  }: {
    write: ReturnType<typeof usePromptSend>["write"]
    text: string
    setText: (t: string) => void
    images: ComposerImages
    nextCall: NextPromptCall
    /** Runs once Edit moved the prompt into the box. */
    afterEdit?: () => void
  },
) {
  const next = nextOf(session)
  // Set once Edit moved the Next prompt into the box; the next edit of the box or send clears it.
  const [moved, setMoved] = useState(false)
  const onOp = (op: NextOp) =>
    write(() => nextCall({ id: session.id, op }), {
      onDone: (res) => {
        if (op !== NextOpEdit) return
        const back = res.next ?? next
        if (!back) return
        moveNextPromptBack(back, text, setText, images)
        setMoved(true)
        afterEdit?.()
      },
    })
  return { next, moved, clearMoved: () => setMoved(false), onOp }
}
