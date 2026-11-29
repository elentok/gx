import { Box, Spinner } from "@chakra-ui/react"
import { lazy, Suspense, useRef } from "react"
import type { FetchCommands, ProjectTarget } from "../commands/useCommandList"
import { useCompletion, type CompletionConfig } from "../commands/useCompletion"
import { readBriefLine } from "./briefLine"
import type { Trees } from "./ChatDraftSettings"
import type { StartFolder } from "./useChatDraftAutosave"
import { submitOnCmdEnter } from "../ui/expandable-text/PromptBox"
import type { CodeEditorHandle, ViMode } from "../ui/expandable-text/types"
import { TextBox } from "../ui/text-box/TextBox"

const CodeEditor = lazy(() => import("../ui/expandable-text/CodeEditor"))

const PLACEHOLDER = "What should the new chat start from?"

interface Props {
  value: string
  onChange: (text: string) => void
  onSubmit: () => void
  /** Whose commands the menu lists. */
  target: ProjectTarget
  /** Set while the folder is not known: the menu shows this and looks nothing up. */
  forced?: CompletionConfig["forced"]
  fetchCommands?: FetchCommands
  /** The positioned box around the Brief; the menu stays inside it. */
  card: HTMLElement | null
}

/**
 * The lookup for the folder the next Start uses, from the saved draft only. The server resolves a
 * source or trunk folder into `dir`; only a worktree not yet made has none, so it reads the root.
 */
export function briefCommands(
  saved: StartFolder,
  harness: string,
  { trees, status }: Trees,
): Pick<Props, "target" | "forced"> {
  const at = (dir: string) => ({ target: { project: saved.project, dir, harness } })
  if (saved.worktree_path) return at(saved.worktree_path)
  if (saved.folder !== "worktree") return at(saved.dir)
  const root = trees.find((p) => p.project === saved.project)?.root
  if (root) return at(root)
  return { ...at(""), forced: status === "loading" ? "loading" : "failed" }
}

interface ViProps {
  mode: ViMode
  onModeChange: (mode: ViMode) => void
}

/** The chat draft's Brief: a textarea or the vi editor, each with the command menu. */
export function ChatDraftBrief({
  viMode,
  mode,
  onModeChange,
  ...props
}: Props & ViProps & { viMode: boolean }) {
  if (!viMode) return <BriefTextarea {...props} />
  return <BriefEditor {...props} mode={mode} onModeChange={onModeChange} />
}

function BriefEditor({
  value,
  onChange,
  onSubmit,
  target,
  forced,
  fetchCommands,
  card,
  mode,
  onModeChange,
}: Props & ViProps) {
  const editor = useRef<CodeEditorHandle>(null)
  const c = useCompletion(
    {
      target,
      forced,
      fetcher: fetchCommands,
      sends: false,
      off: mode !== "INSERT",
      line: { card, read: () => editor.current?.lineBox() },
    },
    value,
    false,
    onChange,
  )
  return (
    <>
      <Box flex="1" minH="0" display="flex" flexDirection="column" gap="1" p="2">
        <Suspense fallback={<Spinner />}>
          <CodeEditor
            label="Brief"
            value={value}
            onChange={onChange}
            placeholder={PLACEHOLDER}
            selection={{ start: value.length, end: value.length }}
            onSelectionChange={(s) => c.onCursor(s.end)}
            viMode
            bare
            mockPart="brief-text"
            onSubmit={onSubmit}
            onModeChange={onModeChange}
            onMenuKey={c.onKeyDown}
            onScroll={c.onScroll}
            handle={editor}
            caret={c.caret}
          />
        </Suspense>
      </Box>
      {c.menu}
    </>
  )
}

function BriefTextarea({ value, onChange, onSubmit, target, forced, fetchCommands, card }: Props) {
  const area = useRef<HTMLTextAreaElement>(null)
  const c = useCompletion(
    {
      target,
      forced,
      fetcher: fetchCommands,
      sends: false,
      line: { card, read: () => area.current && readBriefLine(area.current) },
    },
    value,
    false,
    onChange,
  )
  return (
    <>
      <TextBox
        ref={area}
        data-mock-part="brief-text"
        onScroll={c.onScroll}
        kind="prose"
        look="bare"
        page
        label="Brief"
        hideLabel
        name="chat-brief"
        flex="1"
        minH="0"
        resize="none"
        placeholder={PLACEHOLDER}
        value={value}
        onChange={(e) => {
          c.bind(e.currentTarget)
          onChange(e.currentTarget.value)
        }}
        onSelect={(e) => c.bind(e.currentTarget)}
        onKeyDown={(e) => {
          if (!c.onKeyDown(e)) submitOnCmdEnter(e, onSubmit)
        }}
      />
      {c.menu}
    </>
  )
}
