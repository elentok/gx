import type { NextPrompt } from "../generated/server"
import type { ComposerImages } from "./useComposerImages"

export const MOVED_NOTE = "Edit moved your Next prompt back into the box. It is no longer waiting."

/**
 * Puts an Edited Next prompt back into a prompt box: its text first, a blank line, then the draft
 * already there; its images and files follow the ones already attached.
 */
export function moveNextPromptBack(
  back: NextPrompt,
  text: string,
  setText: (t: string) => void,
  images: ComposerImages,
) {
  setText(text.trim() ? `${back.text}\n\n${text}` : back.text)
  images.append(back.images ?? [], back.files)
}
