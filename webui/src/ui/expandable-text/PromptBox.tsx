import { Box, chakra, Text } from "@chakra-ui/react"
import {
  useEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent,
  type MouseEventHandler,
  type ReactNode,
} from "react"
import { useCompletion, type CompletionConfig } from "../../commands/useCompletion"
import type { CodeEditorHandle, Selection, ViMode } from "./types"
import { useBigPrompt } from "./bigPromptStore"
import { LargeEditor, type EditorMenu } from "./LargeEditor"
import { useInlineEditor, useSwapCarry } from "./useInlineEditor"
import { PROMPT_BOX_ATTR } from "./look"
import { isMac } from "../../platform"
import { ModeText } from "./ModeText"
import { TextBox, TextBoxEndSlot } from "../text-box/TextBox"

/** A card's header band: model, usage and the right-hand icons, over a divider. */
export function HeaderBand({
  children,
  onMouseDown,
}: {
  children: ReactNode
  onMouseDown?: MouseEventHandler
}) {
  return (
    <Box
      onMouseDown={onMouseDown}
      data-composer-band=""
      data-mock-part="session-header"
      minH="45px"
      display="flex"
      flexDirection="column"
      justifyContent="center"
      py="6px"
      pl="10px"
      pr="8px"
      fontSize="sm"
      bg="color-mix(in srgb, {colors.text} 3%, transparent)"
      // The card's 16px radius less its 1px border, so the tint never pokes past the corners.
      borderTopRadius="box"
      borderBottomWidth="1px"
      borderColor="border"
    >
      {children}
    </Box>
  )
}

const growArea = `& textarea[${PROMPT_BOX_ATTR}]`
/** The mock's composer text: 10px above and below a 24px line, 6px under the band. */
const growCss = {
  [growArea]: {
    marginTop: "6px",
    height: "44px",
    paddingTop: "10px",
    paddingBottom: "10px",
    lineHeight: "24px",
  },
  [`${growArea}:focus, ${growArea}:not(:placeholder-shown), ${growArea}[data-held]`]: {
    height: "112px",
  },
}

/**
 * A press outside a focused growing box blurs it. Shrinking then moves whatever sits above (a notice's button)
 * before the release, so the press loses its click. The box stays tall until the press ends.
 */
function useHeldWhilePressed(on: boolean | undefined) {
  useEffect(() => {
    if (!on) return
    const press = () => {
      const box = document.activeElement
      if (!(box instanceof HTMLTextAreaElement) || !box.hasAttribute(PROMPT_BOX_ATTR)) return
      box.dataset.held = ""
      const release = new AbortController()
      // After the click, which follows the release in the same task.
      const drop = () => {
        release.abort()
        setTimeout(() => delete box.dataset.held)
      }
      for (const type of ["pointerup", "pointercancel"])
        window.addEventListener(type, drop, { capture: true, signal: release.signal })
    }
    document.addEventListener("pointerdown", press, true)
    return () => document.removeEventListener("pointerdown", press, true)
  }, [on])
}

/**
 * A blur shrinks a growing box, which moves its band's buttons away before the release. Portaled
 * popovers bubble their presses here too, and need the default to focus and select text.
 */
function keepTextFocus(e: MouseEvent) {
  if (e.currentTarget.contains(e.target as Node)) e.preventDefault()
}

/** Runs `submit` on Cmd/Ctrl+Enter; plain Enter stays a newline. */
export function submitOnCmdEnter(e: KeyboardEvent<HTMLTextAreaElement>, submit: () => void) {
  if (e.key !== "Enter" || !(e.metaKey || e.ctrlKey)) return
  e.preventDefault()
  submit()
}

interface FieldProps {
  value: string
  onChange: (text: string) => void
  rows?: number
  /** The field's accessible name. */
  label: string
  /** The textarea's name: stable and not card-like or contact-like, so the browser offers no AutoFill. */
  name: string
  /** The large editor's title. */
  title: string
  /** The accessible name of the large editor's text box (default: "<title> text"). */
  editorLabel?: string
  placeholder?: string
  disabled?: boolean
  autoFocus?: boolean
  /** Cmd/Ctrl+Enter in the field. */
  onSubmit?: () => void
  /** Escape closes the large editor, outside vi's INSERT and VISUAL. Off: only Done closes it. */
  escapeClosesEditor?: boolean
  size?: "sm" | "md"
  radius?: string
  /** The box draws no border or ring: an enclosing card draws them. */
  bare?: boolean
  /** Overrides the box's background (default: the raised surface). */
  bg?: string
  /** Opt in to the command completion menu in the inline textarea. */
  completion?: CompletionConfig
  /** A status line inside the box, under the text. `null` keeps its room with no text; leave it out for no line. */
  note?: { text: string; red?: boolean } | null
  /** A line inside the box, under the text and the note. */
  footer?: ReactNode
  /** The band above the text. It gets the expand button to place; with a band the button leaves the text row. */
  header?: (expand: ReactNode) => ReactNode
  /** An action row inside the box, below the footer. */
  actions?: ReactNode
  /** The `data-mock-part` name the mock check finds the frame by. */
  mockPart?: string
  /** What the large editor shows as a card: a header band and a bottom row. Leave out for the plain editor. */
  editorCard?: { headerBand: ReactNode; bottom: ReactNode }
  /** The composer shows the vi mode in its own button row: the box reports the mode here (`null` when there is no inline editor) and leaves its footer row out. */
  onMode?: (mode: ViMode | null) => void
  /** A composer card's text: one 44px line while empty and blurred, 112px once focused or filled. */
  grow?: boolean
}

/** The one prompt box: a textarea with an expand button that opens a large editor on the same text. The parent owns the text; there is no copy and no save step. */
export function PromptBox(props: FieldProps) {
  const { completion, ...rest } = props
  return completion ? <Completing {...rest} config={completion} /> : <Field {...rest} />
}

function Completing({
  config,
  ...rest
}: Omit<FieldProps, "completion"> & { config: CompletionConfig }) {
  // The large editor's vi mode; null while it is closed or vi is off. The menu stays shut outside INSERT.
  const [editorMode, setEditorMode] = useState<ViMode | null>(null)
  const off = config.off || (editorMode !== null && editorMode !== "INSERT")
  const c = useCompletion({ ...config, off }, rest.value, rest.disabled, rest.onChange)
  return <Field {...rest} menu={{ ...c, onMode: setEditorMode }} />
}

/** The lines under the text: the note, then the footer. With the vi editor (`vi`) the footer line starts with the mode pill and a separator. Renders nothing when there is nothing to show. */
function PromptFooter({
  vi,
  mode,
  disabled,
  note,
  children,
}: {
  vi: boolean
  mode: ViMode
  disabled?: boolean
  note?: FieldProps["note"]
  children?: ReactNode
}) {
  if (note === undefined && !children && !vi) return null
  return (
    <Box px="3" pt="1" pb="1.5" w="full" data-note-area="" data-pad-x="12">
      {note !== undefined && (
        <Text
          fontSize="xs"
          lineHeight="1.5"
          pointerEvents="none"
          truncate
          pe="34px"
          color={note?.red ? "tone.deadlocked.fg" : "text.dim"}
        >
          {note?.text}
        </Text>
      )}
      {vi ? (
        <Box display="flex" alignItems="center" gap="2" minW="0">
          <Box opacity={disabled ? 0.5 : undefined} data-disabled={disabled ? "" : undefined}>
            <ModeText mode={mode} />
          </Box>
          {children && (
            <>
              <Box aria-hidden color="text.dim" flex="none">
                ·
              </Box>
              <Box flex="1" minW="0">
                {children}
              </Box>
            </>
          )}
        </Box>
      ) : (
        children
      )}
    </Box>
  )
}

function Field({
  value,
  onChange,
  rows,
  label,
  name,
  title,
  editorLabel,
  placeholder,
  disabled,
  autoFocus,
  onSubmit,
  escapeClosesEditor,
  size,
  radius = "box",
  bare,
  bg,
  menu,
  note,
  footer,
  header,
  actions,
  mockPart,
  editorCard,
  grow,
  onMode: reportMode,
}: Omit<FieldProps, "completion"> & { menu?: EditorMenu }) {
  const big = useBigPrompt()
  const effectiveRows = big ? (rows ?? 2) * 2 : (rows ?? 2)
  const area = useRef<HTMLTextAreaElement>(null)
  const [selection, setSelection] = useState<Selection | null>(null)
  useHeldWhilePressed(grow)

  const { wantEditor, Editor, showEditor } = useInlineEditor()
  // Kept across blur and focus. The editor resets it itself when the parent empties the text.
  const [mode, setMode] = useState<ViMode>("INSERT")
  const onMode = menu?.onMode
  useEffect(() => {
    // While the large editor is open it reports its own mode.
    if (!showEditor || selection) return
    onMode?.(mode)
    return () => onMode?.(null)
  }, [onMode, showEditor, selection, mode])
  useEffect(() => {
    if (!reportMode || !wantEditor || !showEditor) return
    reportMode(mode)
    return () => reportMode(null)
  }, [reportMode, wantEditor, showEditor, mode])
  const { wrap, editorSel, carry, swapped, read } = useSwapCarry(showEditor, area)
  const open = () => setSelection(read().sel)
  const editorHandle = useRef<CodeEditorHandle>(null)
  // Focus and selection are set synchronously, inside the user's gesture and before the layer unmounts, so a phone keeps its keyboard.
  const close = (sel: Selection, refocus: boolean) => {
    if (refocus) {
      area.current?.focus()
      area.current?.setSelectionRange(sel.start, sel.end)
      // The inline editor keeps its own mode; VISUAL comes back as NORMAL with a caret.
      if (editorHandle.current) {
        const collapse = mode === "VISUAL"
        editorSel.current = collapse ? { start: sel.end, end: sel.end } : sel
        editorHandle.current.restore(sel, collapse)
      }
    }
    setSelection(null)
  }
  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (
      !disabled &&
      e.key.toLowerCase() === "g" &&
      !e.altKey &&
      !e.shiftKey &&
      (isMac() ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey)
    ) {
      e.preventDefault()
      open()
      return
    }
    if (menu?.onKeyDown(e)) return
    if (onSubmit) submitOnCmdEnter(e, onSubmit)
  }
  const raised = bg ?? "surface.raised"
  const expandButton = (
    <chakra.button
      type="button"
      data-mock-part="expand-button"
      w={header ? "32px" : "36px"}
      h={header ? "32px" : "36px"}
      borderRadius="control"
      bg={header ? "transparent" : raised}
      color={header ? "text.dim" : "text.muted"}
      display="flex"
      alignItems="center"
      justifyContent="center"
      cursor="pointer"
      _disabled={{ opacity: 0.5, cursor: "not-allowed" }}
      disabled={disabled}
      aria-label="Open the note in a large editor"
      title="Open the note in a large editor"
      onClick={open}
    >
      <svg
        width="16"
        height="16"
        viewBox="0 0 16 16"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden="true"
      >
        <path d="M9.5 2.5h4v4M13.5 2.5L9 7M6.5 13.5h-4v-4M2.5 13.5L7 9" />
      </svg>
    </chakra.button>
  )
  // The box draws the border, background and focus ring; the textarea inside has none, and the note and footer sit under it in the flow.
  // Both outlines sit inside the box, so nothing spills into (or is clipped by) the sheet or footer around it.
  const ringShadow = "inset 0 0 0 2px {colors.tone.running.fg}"
  return (
    <Box
      data-mock-part={mockPart}
      position="relative"
      display="flex"
      flexDirection="column"
      // A bare box is see-through: a square background would poke past the card's rounded corners.
      bg={bare ? "transparent" : raised}
      borderRadius={bare ? undefined : radius}
      boxShadow={bare ? undefined : "inset 0 0 0 1px {colors.hairline}"}
      css={
        bare
          ? grow
            ? growCss
            : undefined
          : {
              [`&:has(textarea[${PROMPT_BOX_ATTR}]:focus-visible), &:has(.cm-editor.cm-focused)`]: {
                boxShadow: `${ringShadow} !important`,
              },
            }
      }
    >
      {header && (
        <HeaderBand onMouseDown={grow ? keepTextFocus : undefined}>
          {header(expandButton)}
        </HeaderBand>
      )}
      {showEditor && Editor ? (
        <>
          {/* Focus inside `wrap` is carried to the textarea on a swap, so the button stays out. */}
          <Box ref={wrap}>
            <Editor
              inline={{ rows: effectiveRows, name, disabled, holdMode: !!selection }}
              onSubmit={onSubmit}
              label={label}
              value={value}
              onChange={onChange}
              placeholder={placeholder}
              selection={carry.current?.sel ?? editorSel.current}
              onSelectionChange={(s) => {
                // The large editor owns the selection and the menu cursor while it is open.
                if (selection) return
                editorSel.current = s
                menu?.onCursor(s.end)
              }}
              onMenuKey={menu?.onKeyDown}
              caret={selection ? undefined : menu?.caret}
              onModeChange={setMode}
              onToggle={disabled ? undefined : open}
              handle={editorHandle}
              autoFocus={carry.current?.focus ?? false}
              viMode
            />
          </Box>
          {!header && <TextBoxEndSlot prose>{expandButton}</TextBoxEndSlot>}
        </>
      ) : (
        <TextBox
          kind="prose"
          look="bare"
          size={size}
          label={label}
          hideLabel
          ref={area}
          name={name}
          {...{ [PROMPT_BOX_ATTR]: "" }}
          autoFocus={autoFocus && !swapped.current}
          rows={effectiveRows}
          resize="none"
          endElement={header ? undefined : expandButton}
          placeholder={placeholder}
          disabled={disabled}
          value={value}
          onChange={(e) => {
            const area = e.target as HTMLTextAreaElement
            menu?.bind(area)
            onChange(area.value)
          }}
          onSelect={menu ? (e) => menu.bind(e.currentTarget as HTMLTextAreaElement) : undefined}
          onKeyDown={onKeyDown}
        />
      )}
      <PromptFooter vi={wantEditor && !reportMode} mode={mode} disabled={disabled} note={note}>
        {footer}
      </PromptFooter>
      {actions}
      {!selection && menu?.menu}
      {selection && (
        <LargeEditor
          title={title}
          textLabel={editorLabel}
          value={value}
          onChange={onChange}
          placeholder={placeholder}
          selection={selection}
          onClose={close}
          onSubmit={onSubmit}
          closeOnEscape={escapeClosesEditor}
          menu={menu}
          variant={editorCard ? "composer" : "plain"}
          headerBand={editorCard?.headerBand}
          bottom={editorCard?.bottom}
        />
      )}
    </Box>
  )
}
