import { useRef } from "react"
import type { FetchCommands, PendingTarget, ProjectTarget } from "../commands/useCommandList"
import { useCompletion } from "../commands/useCompletion"
import type { LineAnchor } from "../commands/useLinePlacement"
import { readBriefLine } from "./briefLine"
import type { Trees } from "../page/design/ChatDraftSettings"
import type { StartFolder } from "./useChatDraftAutosave"
import { ProseEditor } from "../ui/expandable-text/ProseEditor"
import type { CodeEditorHandle, ViMode } from "../ui/expandable-text/types"

interface Props {
  value: string
  onChange: (text: string) => void
  onSubmit: () => void
  /** Whose commands the menu lists. */
  target: ProjectTarget | PendingTarget
  fetchCommands?: FetchCommands
  /** The positioned box around the Brief; the menu stays inside it. */
  card: HTMLElement | null
}

/**
 * The lookup for the folder the next Start uses, from the saved draft only. The server resolves a
 * source or trunk folder into `dir`; a new worktree has none, so it reads the root.
 */
export function briefCommands(
  saved: StartFolder,
  harness: string,
  { trees, status }: Trees,
): Pick<Props, "target"> {
  const at = (dir: string) => ({ target: { project: saved.project, dir, harness } })
  if (saved.folder !== "worktree") return at(saved.dir)
  const root = trees.find((p) => p.project === saved.project)?.root
  if (root) return at(root)
  return { target: { harness, pending: status === "loading" ? "loading" : "failed" } }
}

interface ViProps {
  mode: ViMode
  onModeChange: (mode: ViMode) => void
}

/** The chat draft's Brief: the prose editor with the command menu. */
export function ChatDraftBrief(props: Props & ViProps & { viMode: boolean }) {
  // Keyed, so a Vi mode switch starts the menu afresh: its state belongs to one field.
  return <Brief key={String(props.viMode)} {...props} />
}

/** The command menu sits at the typed line and has no send key. */
function Brief({
  value,
  onChange,
  onSubmit,
  target,
  fetchCommands,
  card,
  viMode,
  mode,
  onModeChange,
}: Props & ViProps & { viMode: boolean }) {
  const area = useRef<HTMLTextAreaElement>(null)
  const editor = useRef<CodeEditorHandle>(null)
  const read: LineAnchor["read"] = () =>
    viMode ? editor.current?.lineBox() : area.current && readBriefLine(area.current)
  const off = viMode && mode !== "INSERT"
  const c = useCompletion(
    { target, fetcher: fetchCommands, sends: false, off, line: { card, read } },
    value,
    false,
    onChange,
  )
  return (
    <>
      <ProseEditor
        viMode={viMode}
        label="Brief"
        name="chat-brief"
        placeholder="What should the new chat start from?"
        mockPart="brief-text"
        value={value}
        onChange={onChange}
        onSubmit={onSubmit}
        onModeChange={onModeChange}
        onKeyDown={c.onKeyDown}
        bind={c.bind}
        onCursor={c.onCursor}
        onScroll={c.onScroll}
        caret={c.caret}
        area={area}
        editor={editor}
      />
      {c.menu}
    </>
  )
}
