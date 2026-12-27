import { Box, Text } from "@chakra-ui/react"
import { lazy, Suspense, useEffect, useRef, useState, type ReactNode } from "react"
import type { Completion } from "../../commands/useCompletion"
import type { CodeEditorHandle, Selection, ViMode } from "./types"
import { keepFocus, ModeText } from "./ModeText"
import { useViMode } from "../../vimode"
import { useCoarsePointer, useWide } from "../../useWide"
import { Button } from "../button/Button"
import { BottomSheet } from "../modal/BottomSheet"
import { Spinner } from "../spinner/Spinner"

// Its own chunk: only this import pulls @codemirror/*. The inline editor and the large editor share it.
export const loadCodeEditor = () => import("./CodeEditor")
const CodeEditor = lazy(loadCodeEditor)

/** The completion menu as a prompt box's editors drive it. */
export type EditorMenu = Completion & {
  /** The vi mode on every change; null when the editor closes or vi is off. */
  onMode: (mode: ViMode | null) => void
}

/** The large editor of an PromptBox. It reads and writes the parent's text directly; Done only closes it. */
export function LargeEditor({
  title,
  textLabel = `${title} text`,
  value,
  onChange,
  placeholder,
  selection,
  onClose,
  onSubmit,
  closeOnEscape = false,
  menu,
  variant,
  headerBand,
  bottom,
}: {
  /** "composer": the composer's card, with Done on every device and no touch bar. "plain": any other form. */
  variant: "composer" | "plain"
  /** The composer card's header band, under the top row. */
  headerBand?: ReactNode
  /** The composer card's bottom row (attach and Send). */
  bottom?: ReactNode
  title: string
  /** The editor's text box's accessible name. */
  textLabel?: string
  value: string
  onChange: (text: string) => void
  placeholder?: string
  /** The selection the field had when the editor opened. */
  selection: Selection
  /** Called with the editor's selection when it closes. `refocus` is false after a submit. */
  onClose: (selection: Selection, refocus: boolean) => void
  /** Mod-Enter: closes without refocus, then runs it. Absent: the key does nothing. */
  onSubmit?: () => void
  closeOnEscape?: boolean
  /** Command completion over the editor's text. */
  menu?: EditorMenu
}) {
  const viMode = useViMode()
  const wide = useWide()
  const coarse = useCoarsePointer()
  const [mode, setMode] = useState<ViMode>("INSERT")
  const onMode = menu?.onMode
  useEffect(() => {
    onMode?.(viMode ? mode : null)
    return () => onMode?.(null)
  }, [onMode, viMode, mode])
  const editor = useRef<CodeEditorHandle>(null)
  const current = useRef(selection)
  const close = () => onClose(current.current, true)
  const submit =
    onSubmit &&
    (() => {
      onClose(current.current, false)
      onSubmit()
    })
  const composer = variant === "composer"
  // The one Esc plus mode pill; the touch bar and the composer card both show it.
  const viControls = viMode && (
    <Box display="flex" alignItems="center" gap="2">
      <ModeText mode={mode} pill={coarse} />
      {coarse && (
        <Button
          emphasis="main"
          tone="running"
          h="44px"
          onMouseDown={keepFocus}
          onClick={() => editor.current?.escape()}
        >
          Esc
        </Button>
      )}
    </Box>
  )
  const body = (
    <Suspense
      fallback={
        <Box flex="1" display="flex" alignItems="center" justifyContent="center">
          <Spinner label="Loading editor" />
        </Box>
      }
    >
      <CodeEditor
        label={textLabel}
        bare={composer}
        value={value}
        onChange={onChange}
        placeholder={placeholder}
        selection={selection}
        onSelectionChange={(s) => {
          current.current = s
          menu?.onCursor(s.end)
        }}
        onMenuKey={menu?.onKeyDown}
        caret={menu?.caret}
        viMode={viMode}
        onModeChange={setMode}
        handle={editor}
        onZZ={close}
        onSubmit={submit}
        onToggle={close}
      />
    </Suspense>
  )
  return (
    <BottomSheet
      // The card's heading says Message, so the dialog is named the same.
      label={composer ? CARD_HEADING : title}
      onClose={close}
      belowTopBar
      fillViewport
      followViewport={wide && coarse}
      closeOnEscape={closeOnEscape}
      closeOnNarrowBackdrop={false}
      desktop={{ borderRadius: "box", w: "860px", h: "680px", p: "3" }}
      handle={!composer}
      topGap={composer ? 0 : undefined}
      phone={composer ? { borderRadius: "0" } : undefined}
      bg={composer ? "surface" : "surface.raised"}
      borderColor="border"
      p={composer ? "13px" : "4"}
      gap="3"
    >
      {composer ? (
        <ComposerEditorCard
          headerBand={headerBand}
          bottom={bottom}
          viControls={viControls}
          menu={menu?.menu}
          onDone={close}
        >
          {body}
        </ComposerEditorCard>
      ) : (
        <PlainEditor
          wide={wide}
          coarse={coarse}
          title={title}
          viControls={viControls}
          pill={viMode ? <ModeText mode={mode} /> : null}
          menu={menu?.menu}
          onDone={close}
        >
          {body}
        </PlainEditor>
      )}
    </BottomSheet>
  )
}

const CARD_HEADING = "Message"

/** The composer's card: heading row, header band, text, then the vi controls and the composer's bottom row. */
function ComposerEditorCard({
  headerBand,
  bottom,
  viControls,
  menu,
  onDone,
  children,
}: {
  headerBand: ReactNode
  bottom: ReactNode
  viControls: ReactNode
  menu: ReactNode
  onDone: () => void
  children: ReactNode
}) {
  return (
    <>
      <Box display="flex" alignItems="center" gap="2">
        <Text fontSize="20px" fontWeight="700" whiteSpace="nowrap">
          {CARD_HEADING}
        </Text>
        <Text flex="1" textAlign="right" fontSize="xs" color="text.dim" whiteSpace="nowrap">
          Saved as you type
        </Text>
        <Button
          emphasis="secondary"
          h="44px"
          w="64px"
          px="0"
          justifyContent="center"
          borderRadius="full"
          bg="transparent"
          data-testid="editor-done"
          onClick={onDone}
        >
          Done
        </Button>
      </Box>
      <Box
        data-mock-part="composer"
        display="flex"
        flexDirection="column"
        flex="1"
        minH="0"
        gap="2"
        borderWidth="1px"
        borderColor="border"
        borderRadius="box"
        overflow="hidden"
        bg="surface.raised"
      >
        <Box
          pl="17px"
          pr="3"
          minH="44px"
          display="flex"
          flexDirection="column"
          justifyContent="center"
          bg="surface.band"
        >
          {headerBand}
        </Box>
        {children}
        {/* The menu sits directly above the footer. */}
        {/* The bottom row brings its own padding (ROW_PAD). */}
        <Box position="relative">
          {menu}
          {viControls && (
            <Box pt="2" px="10px">
              {viControls}
            </Box>
          )}
          {bottom}
        </Box>
      </Box>
    </>
  )
}

/** The plain editor: a heading, the text, then a touch bar or a footer. A phone's touch bar replaces the header and footer. */
function PlainEditor({
  wide,
  coarse,
  title,
  viControls,
  pill,
  menu,
  onDone,
  children,
}: {
  wide: boolean
  coarse: boolean
  title: string
  viControls: ReactNode
  /** The mode text for the mouse footer. */
  pill: ReactNode
  menu: ReactNode
  onDone: () => void
  children: ReactNode
}) {
  return (
    <>
      {(wide || !coarse) && (
        <Text fontSize={wide ? "xl" : "title"} fontWeight="700">
          {title}
        </Text>
      )}
      <Box display="flex" flexDirection="column" flex="1" minH="0" gap="3">
        {children}
        <Box position="relative">
          {menu}
          {coarse ? (
            <Box data-testid="editor-bar" display="flex" alignItems="center" gap="2">
              {viControls}
              <Box flex="1" />
              <Button h="44px" onClick={onDone}>
                Done
              </Button>
            </Box>
          ) : (
            <Box display="flex" alignItems="center" gap="2">
              {pill}
              <Text flex="1" fontSize="xs" color="text.dim">
                Saved as you type
              </Text>
              <Button onClick={onDone}>Done</Button>
            </Box>
          )}
        </Box>
      </Box>
    </>
  )
}
