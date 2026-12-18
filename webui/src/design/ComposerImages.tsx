import { Box } from "@chakra-ui/react"
import { useRef, type ClipboardEvent, type DragEvent, type ReactNode } from "react"
import { LuPaperclip } from "react-icons/lu"
import { Button } from "../ui/button/Button"
import { MAX_IMAGES, MSG_MAX_IMAGES } from "./imageLimits"
import { ImageStrip } from "./ImageStrip"
import type { ComposerImages as State } from "./useComposerImages"

export const imageFiles = (list: FileList | null | undefined): File[] =>
  Array.from(list ?? []).filter((f) => f.type.startsWith("image/") || f.type === "")

function lineText(state: State): { text: string; red: boolean } | undefined {
  if (state.error === MSG_MAX_IMAGES) return { text: MSG_MAX_IMAGES, red: true }
  // Counts every failed tile, refused ones included; state.failed only counts what blocks a send.
  const failed = state.images.filter((i) => i.state === "failed").length
  if (failed || state.uploading) {
    return { text: `${failed} failed · ${state.uploading} uploading`, red: failed > 0 }
  }
  if (state.error) return { text: state.error, red: true }
  if (state.images.length)
    return { text: `${state.images.length} of ${MAX_IMAGES} images`, red: false }
  return undefined
}

/** The one attach rule: every device gets the icon-only paperclip. */
export const useAttachIcon = (): boolean => true

/** The attach button for `useAttachIcon`; the New Design sheet reuses it. */
export function AttachButton({
  onClick,
  tall = false,
  quiet = false,
}: {
  onClick: () => void
  tall?: boolean
  quiet?: boolean
}) {
  // Square, as tall as the buttons beside it: 44px in a phone's tall row, else a 40px button.
  const side = tall ? "44px" : "40px"
  const icon = useAttachIcon()
  return (
    <Button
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
 * Thumbnail row above `children` (the text box), Add and the status line beside `send`. Paste and drop anywhere inside add images.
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
      <AttachButton tall={tall} quiet={inset} onClick={() => input.current?.click()} />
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
      {state.images.length > 0 && (
        <ImageStrip images={state.images} onRetry={state.retry} onRemove={state.remove} />
      )}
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
