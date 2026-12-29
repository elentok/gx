import { Box, Spinner } from "@chakra-ui/react"
import { lazy, Suspense, type ComponentProps, type Ref } from "react"
import { TextBox } from "../text-box/TextBox"
import { submitOnCmdEnter } from "./PromptBox"

const CodeEditor = lazy(() => import("./CodeEditor"))

type EditorProps = ComponentProps<typeof CodeEditor>

interface Props
  extends Pick<
    EditorProps,
    | "value"
    | "onChange"
    | "label"
    | "mockPart"
    | "onSubmit"
    | "onModeChange"
    | "onScroll"
    | "caret"
    | "autoFocus"
  > {
  /** The vi editor, else a plain text box. */
  viMode: boolean
  placeholder: string
  /** The textarea's name. */
  name: string
  /** ZZ in the vi editor's normal mode. */
  onClose?: () => void
  /** Every keydown first; true means the host used it, so it does not also submit. */
  onKeyDown?: EditorProps["onMenuKey"]
  /** The textarea, on every change and selection. */
  bind?: (el: HTMLTextAreaElement) => void
  /** The vi editor's caret offset, on every move. */
  onCursor?: (offset: number) => void
  area?: Ref<HTMLTextAreaElement>
  editor?: EditorProps["handle"]
}

/** A page's one big prose field: a bare textarea, or the lazy vi editor. */
export function ProseEditor({
  value,
  onChange,
  viMode,
  label,
  placeholder,
  name,
  mockPart,
  onSubmit,
  onClose,
  onModeChange,
  onKeyDown,
  bind,
  onCursor,
  onScroll,
  caret,
  autoFocus,
  area,
  editor,
}: Props) {
  if (viMode)
    return (
      <Box flex="1" minH="0" display="flex" flexDirection="column" gap="1" p="2">
        <Suspense fallback={<Spinner />}>
          <CodeEditor
            label={label}
            value={value}
            onChange={onChange}
            placeholder={placeholder}
            selection={{ start: value.length, end: value.length }}
            onSelectionChange={(s) => onCursor?.(s.end)}
            viMode
            bare
            mockPart={mockPart}
            onSubmit={onSubmit}
            onZZ={onClose}
            onModeChange={onModeChange}
            onMenuKey={onKeyDown}
            onScroll={onScroll}
            handle={editor}
            caret={caret}
            autoFocus={autoFocus}
          />
        </Suspense>
      </Box>
    )
  return (
    <TextBox
      ref={area}
      data-mock-part={mockPart}
      onScroll={onScroll}
      kind="prose"
      look="bare"
      page
      label={label}
      hideLabel
      name={name}
      flex="1"
      minH="0"
      resize="none"
      placeholder={placeholder}
      value={value}
      onChange={(e) => {
        bind?.(e.currentTarget)
        onChange(e.currentTarget.value)
      }}
      onSelect={(e) => bind?.(e.currentTarget)}
      onKeyDown={(e) => {
        if (!onKeyDown?.(e) && onSubmit) submitOnCmdEnter(e, onSubmit)
      }}
    />
  )
}
