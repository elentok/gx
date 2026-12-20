import { Box, Spinner } from "@chakra-ui/react"
import {
  useEffect,
  useRef,
  useState,
  type ClipboardEvent,
  type DragEvent,
  type ReactNode,
  type Ref,
} from "react"
import { LuPaperclip } from "react-icons/lu"
import { useLatest } from "../hooks"
import { Button } from "../ui/button/Button"
import { MSG_MAX_IMAGES } from "./imageLimits"
import { ImageViewer, UNDO_MS } from "./ImageViewer"
import { ViewerToast } from "./ViewerParts"
import type { ComposerImages as State } from "./useComposerImages"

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
          ? "1 image failed. Remove it or retry before sending."
          : `${failed} images failed. Remove them or retry before sending.`,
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
        borderRadius="12px"
        bg="surface.raised"
        borderWidth="1px"
        borderColor={failed ? "tone.deadlocked.fg" : "border"}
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
            borderRadius="12px"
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
          borderRadius="10px"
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

/** The one attach rule: every device gets the icon-only paperclip. */
export const useAttachIcon = (): boolean => true

/** The attach button for `useAttachIcon`; the New Design sheet reuses it. */
export function AttachButton({
  onClick,
  tall = false,
  quiet = false,
  buttonRef,
}: {
  buttonRef?: Ref<HTMLButtonElement>
  onClick: () => void
  tall?: boolean
  quiet?: boolean
}) {
  // Square, as tall as the buttons beside it: 44px in a phone's tall row, else a 40px button.
  const side = tall ? "44px" : "40px"
  const icon = useAttachIcon()
  return (
    <Button
      ref={buttonRef}
      type="button"
      emphasis={quiet ? "ghost" : "secondary"}
      tone={quiet ? "muted" : undefined}
      aria-label="Add image"
      title={icon ? "Add image" : undefined}
      {...(icon ? { w: side, h: side, px: "0", justifyContent: "center" } : {})}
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
  phone = false,
  tall = phone,
  footer,
  gap = "2",
}: {
  /** A dim line between the text box and the button row; leave it out when the box carries it. */
  footer?: ReactNode
  state: State
  /** Pass a render function to put the image actions inside the text box. */
  children: ReactNode | ((actions: ReactNode) => ReactNode)
  send: ReactNode
  /** Sits right next to Add, before the status line. */
  afterAdd?: ReactNode
  phone?: boolean
  /** Add is 44px, to match a phone's buttons; follows `phone` unless set. */
  tall?: boolean
  /** Space between the stacked parts: thumbnails, text box, button row. */
  gap?: string
}) {
  const input = useRef<HTMLInputElement>(null)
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
  const status = line && (
    <Box fontSize="sm" color={line.red ? "tone.deadlocked.fg" : "text.dim"}>
      {line.text}
    </Box>
  )
  const row = (
    <Box display="flex" gap={inset ? "1" : "2"} alignItems="center">
      <AttachButton
        buttonRef={attach}
        tall={tall}
        quiet={inset}
        onClick={() => input.current?.click()}
      />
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
      {(!phone || inset) && <Box flex="1">{!inset && status}</Box>}
      {send}
    </Box>
  )
  return (
    <Box
      display="flex"
      flexDirection="column"
      gap={gap}
      onPaste={onPaste}
      onDragOver={onDragOver}
      onDrop={onDrop}
    >
      {inset
        ? children(
            <>
              {status}
              {row}
            </>,
          )
        : children}
      {footer}
      {phone && !inset && status}
      {!inset && row}
    </Box>
  )
}
