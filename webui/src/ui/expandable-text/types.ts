import type { LineBox } from "../../commands/linePlacement"

export type Selection = { start: number; end: number }

export type ViMode = "INSERT" | "NORMAL" | "VISUAL"

/** What the host can ask of the editor. */
export type CodeEditorHandle = {
  /** Sends vi Escape and keeps focus in the editor. */
  escape: () => void
  /** Focuses the editor and puts the selection back. `leaveVisual` first sends vi Escape, so VISUAL comes back as NORMAL with a caret at the selection's end. */
  restore: (selection: Selection, leaveVisual: boolean) => void
  /** The visual line that holds the caret, and the text area. Null while the caret is not drawn. Never call it during an editor update. */
  lineBox: () => LineBox | null
}
