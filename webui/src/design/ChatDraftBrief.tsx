import { Box, Spinner } from "@chakra-ui/react"
import { lazy, Suspense } from "react"
import type { FetchCommands, ProjectTarget } from "../commands/useCommandList"
import { useCompletion } from "../commands/useCompletion"
import { submitOnCmdEnter } from "../ui/expandable-text/PromptBox"
import type { ViMode } from "../ui/expandable-text/types"
import { TextBox } from "../ui/text-box/TextBox"

const CodeEditor = lazy(() => import("../ui/expandable-text/CodeEditor"))

const PLACEHOLDER = "What should the new chat start from?"

interface Props {
  value: string
  onChange: (text: string) => void
  onSubmit: () => void
  /** Whose commands the menu lists. */
  target: ProjectTarget
  fetchCommands?: FetchCommands
}

/** The chat draft's Brief: a textarea with the command menu, or the vi editor. */
export function ChatDraftBrief({
  viMode,
  onModeChange,
  ...props
}: Props & { viMode: boolean; onModeChange: (mode: ViMode) => void }) {
  if (!viMode) return <BriefTextarea {...props} />
  return (
    <Box flex="1" minH="0" display="flex" flexDirection="column" gap="1" p="2">
      <Suspense fallback={<Spinner />}>
        <CodeEditor
          label="Brief"
          value={props.value}
          onChange={props.onChange}
          placeholder={PLACEHOLDER}
          selection={{ start: props.value.length, end: props.value.length }}
          viMode
          bare
          onSubmit={props.onSubmit}
          onModeChange={onModeChange}
        />
      </Suspense>
    </Box>
  )
}

function BriefTextarea({ value, onChange, onSubmit, target, fetchCommands }: Props) {
  const c = useCompletion(
    { target, fetcher: fetchCommands, sends: false, placement: "above", listMaxH: "250px" },
    value,
    false,
    onChange,
  )
  return (
    <>
      <TextBox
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
      {/* The card clips its overflow, so the menu opens upwards from the textarea's bottom edge. */}
      <Box position="relative">{c.menu}</Box>
    </>
  )
}
