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
import { MSG_MAX_IMAGES } from "../../design/imageLimits"
import { HeaderBand } from "../../ui/expandable-text/PromptBox"
import { ImageViewer, UNDO_MS } from "./ImageViewer"
import { ROW_PAD } from "./sendSlot"
import { RefusalLine } from "./RefusalLine"
import { ViewerToast } from "../../design/ViewerParts"
import type { ComposerImages as State } from "../../design/useComposerImages"

export const imageFiles = (list: FileList | null | undefined): File[] =>
  Array.from(list ?? []).filter((f) => f.type.startsWith("image/") || f.type === "")

function lineText(state: State): { text: string; red: boolean } | undefined {
  if (state.error === MSG_MAX_IMAGES) return { text: MSG_MAX_IMAGES, red: true }
  // Counts every failed tile, refused ones included; state.failed only counts what blocks a send.
  const failed = state.images.filter((i) => i.state === "failed").length
  if (failed) {
    return {
      text:
        failed === 1
          ? "1 image failed to upload. Retry or remove it to send."
          : `${failed} images failed to upload. Retry or remove them to send.`,
      red: true,
    }
  }
  if (state.uploading) return { text: `${state.uploading} uploading`, red: false }
  if (state.error) return { text: state.error, red: true }
  return undefined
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
  const [lastRemoved, setLastRemoved] = useState<string>()
  const removeKey = useLatest(state.remove)
  const undone = useRef(false)
  useEffect(() => {
    if (!lastRemoved) return
    undone.current = false
    const t = setTimeout(() => setLastRemoved(undefined), UNDO_MS)
    // Timeout, a newer removal and unmounting all make it final; Undo does not.
    return () => {
      clearTimeout(t)
      if (!undone.current) removeKey.current(lastRemoved)
    }
  }, [lastRemoved])
  // A viewer Remove only hides the image (out of the payload too), so Undo can bring it back; the viewer commits the removal.
  const visible = state.images
  const first = visible[0]
  const toast = lastRemoved && (
    <ViewerToast
      inComposer
      onUndo={() => {
        undone.current = true
        state.unhide(lastRemoved)
        setLastRemoved(undefined)
      }}
    />
  )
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
              if (visible.length === 1) setLastRemoved(img.key)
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
      aria-label="Add image"
      title={icon ? "Add image" : undefined}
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
 * `children` (the text box), then Add, the image badge and the status line beside `send`. Paste and drop anywhere inside add images.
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
    const files = imageFiles(e.clipboardData?.files)
    if (files.length === 0) return
    e.preventDefault()
    void state.addFiles(files)
  }
  const onDragOver = (e: DragEvent) => {
    if (Array.from(e.dataTransfer?.types ?? []).includes("Files")) e.preventDefault()
  }
  const onDrop = (e: DragEvent) => {
    const files = imageFiles(e.dataTransfer?.files)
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
      {/* The thumbnail takes the paperclip's place; Add image moves into the viewer. */}
      {!hideAttach && state.images.length === 0 && (
        <AttachButton buttonRef={attach} onClick={() => input.current?.click()} />
      )}
      <ImageBadge
        state={state}
        onAdd={() => input.current?.click()}
        onFocusAttach={() => attach.current?.focus()}
      />
      <input
        ref={input}
        type="file"
        accept="image/*"
        multiple
        hidden
        data-testid="image-input"
        onChange={(e) => {
          void state.addFiles(imageFiles(e.target.files))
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
            {alert}
            {status}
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
