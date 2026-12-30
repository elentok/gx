import { Box, Spinner } from "@chakra-ui/react"
import {
  useEffect,
  useRef,
  useState,
  type ClipboardEvent,
  type DragEvent,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react"
import { LuPaperclip } from "react-icons/lu"
import { useLatest } from "../../hooks"
import { Button } from "../../ui/button/Button"
import { MSG_MAX_IMAGES, MSG_TOO_LARGE } from "../../design/imageLimits"
import { HeaderBand } from "../../ui/expandable-text/PromptBox"
import { ImageViewer, UNDO_MS } from "./ImageViewer"
import { FileChips, type FileChip } from "./FileChips"
import { ROW_PAD } from "./sendSlot"
import { RefusalLine } from "./RefusalLine"
import { ViewerToast } from "../../design/ViewerParts"
import {
  attachmentNoun,
  failedUploads,
  isTooLarge,
  type ComposerImage,
  type ComposerImages as State,
} from "../../design/useComposerImages"

function chipStatus(i: ComposerImage): FileChip["status"] {
  if (i.state === "uploading") return "uploading"
  if (i.state !== "failed") return undefined
  if (i.canRetry) return "failed"
  return isTooLarge(i) ? "tooLarge" : "cutOff"
}

const listed = (list: FileList | null | undefined): File[] => Array.from(list ?? [])

function lineText(state: State): { text: string; red: boolean } | undefined {
  // Counts refused images too; state.failed only counts what blocks a send.
  const failed = failedUploads(state.images)
  if (failed.length) {
    const noun = attachmentNoun(failed)
    return {
      text:
        failed.length === 1
          ? `1 ${noun} failed to upload. Retry or remove it to send.`
          : `${failed.length} ${noun}s failed to upload. Retry or remove them to send.`,
      red: true,
    }
  }
  if (state.uploading) return { text: `${state.uploading} uploading`, red: false }
  if (state.error === MSG_MAX_IMAGES) return { text: state.error, red: true }
  if (state.images.some(isTooLarge)) return { text: MSG_TOO_LARGE, red: true }
  if (state.error) return { text: state.error, red: true }
  return undefined
}

/**
 * The Undo window of a removal. `hold` the key of a hidden entry: the timeout, a newer removal and
 * unmounting all call `remove` for it; `undo` does not, and returns the key to restore.
 */
function useUndoRemove(remove: (key: string) => void) {
  const [held, hold] = useState<string>()
  const removeKey = useLatest(remove)
  const undone = useRef(false)
  useEffect(() => {
    if (!held) return
    undone.current = false
    const t = setTimeout(() => hold(undefined), UNDO_MS)
    return () => {
      clearTimeout(t)
      if (!undone.current) removeKey.current(held)
    }
  }, [held])
  const undo = () => {
    undone.current = true
    hold(undefined)
    return held!
  }
  return { held, hold, undo }
}

/** The files of the draft as chips, with their Undo. `onFocusAttach` takes focus when no chip is left. */
function ComposerFiles({ state, onFocusAttach }: { state: State; onFocusAttach: () => void }) {
  const root = useRef<HTMLDivElement>(null)
  const { held, hold, undo } = useUndoRemove(state.remove)
  const [restored, setRestored] = useState<string>()
  useEffect(() => {
    if (!restored) return
    root.current?.querySelector<HTMLElement>(`[data-chip-remove="${restored}"]`)?.focus()
    setRestored(undefined)
  }, [restored])
  const files = state.images.flatMap((i) =>
    i.file ? [{ key: i.key, ...i.file, status: chipStatus(i) }] : [],
  )
  // No empty wrapper: the composer's layout counts its direct children.
  if (files.length === 0 && !held) return null
  return (
    <Box ref={root} display="contents">
      <FileChips
        files={files}
        onRetry={state.retry}
        onRemove={(key, button) => {
          const buttons = [...root.current!.querySelectorAll<HTMLElement>("[data-chip-remove]")]
          const at = buttons.indexOf(button)
          const next = buttons[at + 1] ?? buttons[at - 1]
          if (next) next.focus()
          else onFocusAttach()
          state.hide(key)
          hold(key)
        }}
      />
      {held && (
        <ViewerToast
          inComposer
          text="File removed"
          onUndo={() => {
            const key = undo()
            state.unhide(key)
            setRestored(key)
          }}
        />
      )}
    </Box>
  )
}

/** One 44px thumbnail of the first image with a count badge; the badge opens the viewer. */
function ImageBadge({
  state,
  onFocusAttach,
  onAdd,
}: {
  state: State
  onFocusAttach: () => void
  onAdd: () => void
}) {
  const [viewing, setViewing] = useState(false)
  // The last image's Undo outlives the viewer, so it lives here. Other removals are the viewer's.
  const { held, hold, undo } = useUndoRemove(state.remove)
  // A viewer Remove only hides the image (out of the payload too), so Undo can bring it back; the viewer commits the removal.
  const visible = state.images.filter((i) => !i.file)
  const first = visible[0]
  const toast = held && <ViewerToast inComposer onUndo={() => state.unhide(undo())} />
  if (!first) return toast || null
  const failed = visible.filter((i) => i.state === "failed").length
  const uploading = visible.some((i) => i.state === "uploading")
  const n = visible.length
  const label = `${n} ${n === 1 ? "image" : "images"}${failed ? `, ${failed === 1 ? "one" : failed} failed` : ""}. Review images`
  const items = visible.map((i) => ({ ...i, id: i.key }))
  return (
    <>
      <Box
        as="button"
        {...{ type: "button" }}
        position="relative"
        flex="none"
        w="44px"
        h="44px"
        p="0"
        borderRadius="box"
        bg="surface.raised"
        borderWidth="1px"
        // A failure shows on the badge only; the frame stays the card's line colour.
        borderColor="border"
        fontSize="sm"
        fontWeight="600"
        bgImage={first.url ? `url(${first.url})` : undefined}
        bgSize="cover"
        bgPos="center"
        cursor="pointer"
        aria-label={label}
        data-mock-part="image-badge"
        onClick={() => setViewing(true)}
      >
        {uploading && (
          <Box
            position="absolute"
            inset="0"
            borderRadius="box"
            bg="blackAlpha.600"
            display="flex"
            alignItems="center"
            justifyContent="center"
          >
            <Spinner size="sm" aria-label="Uploading" />
          </Box>
        )}
        <Box
          as="span"
          position="absolute"
          right="-6px"
          bottom="-6px"
          px="6px"
          borderRadius="control"
          bg={failed ? "tone.deadlocked.fg" : "tone.running.fg"}
          color={failed ? "white" : "black"}
          fontSize="xs"
          fontWeight="600"
          lineHeight="18px"
        >
          {failed ? "!" : n}
        </Box>
      </Box>
      {toast}
      {viewing && (
        <ImageViewer
          images={items}
          source={(img) => img.url ?? ""}
          status={(img) => img.state}
          fileName={(img) => img.name}
          start={0}
          onClose={() => setViewing(false)}
          mode="edit"
          edit={{
            onAdd,
            onFocusAttach,
            onRetry: (img) => state.retry(img.key),
            onRemove: (img) => {
              state.hide(img.key)
              if (visible.length === 1) hold(img.key)
            },
            onRestore: (img) => state.unhide(img.key),
          }}
          onCommitRemove={(img) => state.remove(img.key)}
        />
      )}
    </>
  )
}

/** The file input's ref and a function that opens its picker; pass `inputRef` to `ComposerImages` and `open` to a second `AttachButton`. */
export function useAttach() {
  const inputRef = useRef<HTMLInputElement>(null)
  return { inputRef, open: () => inputRef.current?.click() }
}

/** The one attach rule: every device gets the icon-only paperclip. */
export const useAttachIcon = (): boolean => true

/** The attach button for `useAttachIcon`; the New Design sheet reuses it. */
export function AttachButton({
  onClick,
  buttonRef,
}: {
  buttonRef?: Ref<HTMLButtonElement>
  onClick: () => void
}) {
  // The mock's plain paperclip: 32px wide and as tall as Send beside it.
  const icon = useAttachIcon()
  return (
    <Button
      ref={buttonRef}
      type="button"
      emphasis="ghost"
      tone="muted"
      aria-label="Add file"
      title={icon ? "Add file" : undefined}
      data-mock-part="file-add"
      {...(icon
        ? { w: "32px", minW: "32px", h: "44px", px: "0", justifyContent: "flex-start" }
        : {})}
      flex="none"
      onClick={onClick}
    >
      <LuPaperclip size={icon ? 20 : undefined} />
      {!icon && " Add"}
    </Button>
  )
}

/**
 * `children` (the text box), the file chips, then Add, the image badge and the status line beside `send`. Paste and drop anywhere inside add files.
 * Add follows `useAttachIcon`; `phone` moves the status line above the row.
 */
export function ComposerImages({
  state,
  children,
  send,
  afterAdd,
  mode,
  phone = false,
  footer,
  header,
  hideAttach = false,
  inputRef,
  fill = false,
}: {
  /** A draft page: the text takes the card's spare height. */
  fill?: boolean
  /** The band at the top of the card, above the text, with a divider under it. */
  header?: ReactNode
  /** The file input, for a second attach button (the expanded editor's) to click. */
  inputRef?: RefObject<HTMLInputElement | null>
  /** The condensed Design row has no attach button until its box opens. */
  hideAttach?: boolean
  /** A dim line between the text box and the button row; leave it out when the box carries it. */
  footer?: ReactNode
  state: State
  /** Pass a render function to put the image actions inside the text box. */
  children: ReactNode | ((actions: ReactNode) => ReactNode)
  send: ReactNode
  /** Sits right next to Add, before the status line. */
  afterAdd?: ReactNode
  /** The vi mode tag, after Add and before the status line. */
  mode?: ReactNode
  phone?: boolean
}) {
  const ownInput = useRef<HTMLInputElement>(null)
  const input = inputRef ?? ownInput
  const attach = useRef<HTMLButtonElement>(null)
  const onPaste = (e: ClipboardEvent) => {
    const files = listed(e.clipboardData?.files)
    if (files.length === 0) return
    e.preventDefault()
    void state.addFiles(files)
  }
  const onDragOver = (e: DragEvent) => {
    if (Array.from(e.dataTransfer?.types ?? []).includes("Files")) e.preventDefault()
  }
  const onDrop = (e: DragEvent) => {
    const files = listed(e.dataTransfer?.files)
    if (files.length === 0) return
    e.preventDefault()
    void state.addFiles(files)
  }
  const line = lineText(state)
  const inset = typeof children === "function"
  // A failure is the boxed red line above the row; progress stays a dim line in it.
  const alert = line?.red && <RefusalLine text={line.text} icon={false} />
  const status = line && !line.red && (
    <Box fontSize="sm" color="text.dim">
      {line.text}
    </Box>
  )
  const row = (
    // The row is the one place that spaces the bottom row.
    <Box
      data-composer-row=""
      display="flex"
      gap={inset ? "1" : "2"}
      alignItems="center"
      {...ROW_PAD}
    >
      {!hideAttach && <AttachButton buttonRef={attach} onClick={() => input.current?.click()} />}
      <ImageBadge
        state={state}
        onAdd={() => input.current?.click()}
        onFocusAttach={() => attach.current?.focus()}
      />
      <input
        ref={input}
        type="file"
        multiple
        hidden
        data-testid="image-input"
        onChange={(e) => {
          void state.addFiles(listed(e.target.files))
          e.target.value = ""
        }}
      />
      {afterAdd}
      {mode}
      {/* The spacer is always there: it is what pushes the send slot to the right edge. */}
      <Box flex="1">{!phone && !inset && status}</Box>
      {send}
    </Box>
  )
  const chips = <ComposerFiles state={state} onFocusAttach={() => attach.current?.focus()} />
  return (
    <Box
      display="flex"
      flexDirection="column"
      {...(fill ? { flex: "1", minH: "0" } : {})}
      onPaste={onPaste}
      onDragOver={onDragOver}
      onDrop={onDrop}
    >
      {header && <HeaderBand>{header}</HeaderBand>}
      {inset ? (
        children(
          <>
            {chips}
            {alert}
            {status && (
              <Box px="12px" pt="4px">
                {status}
              </Box>
            )}
            {row}
          </>,
        )
      ) : fill ? (
        <Box flex="1" minH="0" display="flex" flexDirection="column">
          {children}
        </Box>
      ) : (
        children
      )}
      {footer}
      {!inset && chips}
      {!inset && alert}
      {phone && !inset && status && (
        <Box px="12px" pt="6px">
          {status}
        </Box>
      )}
      {!inset && row}
    </Box>
  )
}

/** The large editor's bottom row: attach on the left, the send slot pinned right. */
export function EditorBottomRow({
  onAttach,
  children,
}: {
  onAttach: () => void
  children: ReactNode
}) {
  return (
    <Box display="flex" alignItems="center" gap="2" {...ROW_PAD}>
      <AttachButton onClick={onAttach} />
      <Box flex="1" />
      {children}
    </Box>
  )
}
