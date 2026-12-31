import { Box } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import type { SessionChatImage } from "../../generated/server"
import { useLatest } from "../../hooks"
import { Modal } from "../../ui/modal/Modal"
import { useZoomPan } from "../../design/useZoomPan"
import { actualScale } from "../../design/viewerGeometry"
import {
  IconButton,
  ViewerBanner,
  ViewerFilmstrip,
  ViewerHint,
  ViewerToast,
  ViewerTopBar,
} from "../../design/ViewerParts"

const KEY_ZOOM_STEP = 1.25
export const UNDO_MS = 5000

/** A black full-screen view of a list of images: zoom and pan the picture, arrows and swipes step and stop at the ends, Close and Escape return to the page and focus to where it opened. */
export function ImageViewer<T extends SessionChatImage = SessionChatImage>({
  images,
  source,
  start,
  onClose,
  fileName,
  onCommitRemove,
  status,
  mode,
  edit,
  backing,
}: {
  images: T[]
  /** The URL of one image; chat images use the session source, other callers bring their own. */
  source: (image: T) => string
  start: number
  onClose: () => void
  /** The name shown above the position; without it the bar shows only the position. */
  fileName?: (image: T) => string | undefined
  /** The removal is final: the Undo toast ended, or the viewer closed or unmounted with it open. Not called for the last image: the caller keeps that Undo. */
  onCommitRemove?: (image: T) => void
  /** Per image; a failed one gets a red ring in the filmstrip. */
  status?: (image: T) => "ready" | "uploading" | "failed"
  /** "readOnly" is sent history or a map; "queued" is a queued message's images. Both say "read only" in the top bar. Only "edit" can change images. */
  mode: "edit" | "readOnly" | "queued"
  edit?: {
    /** Delete in the viewer: the caller hides the image now. */
    onRemove?: (image: T) => void
    /** Undo: puts the removed image back in the caller's list at `index`. */
    onRestore?: (image: T, index: number) => void
    onAdd?: () => void
    /** Moves focus to the attach icon of the composer that owns the images, once the last image is removed. */
    onFocusAttach?: () => void
    /** Retry of a failed image; the banner shows it only when given. */
    onRetry?: (image: T) => void
  }
  /** A CSS background behind the picture and each thumbnail. */
  backing?: string
}) {
  const editing = mode === "edit" ? edit : undefined
  const onRemove = editing?.onRemove
  const onAdd = editing?.onAdd
  const onRetry = edit?.onRetry
  const onFocusAttach = edit?.onFocusAttach
  const [opener] = useState(() => document.activeElement)
  const removedLast = useRef(false)
  const focusAttach = useLatest(() => onFocusAttach?.())
  useEffect(
    () => () => {
      // Removing the last image sends focus to the attach icon, not back to the badge that opened the viewer.
      if (removedLast.current) focusAttach.current()
      else if (opener instanceof HTMLElement) opener.focus()
    },
    [opener],
  )
  const [rawIndex, setIndex] = useState(start)
  const last = images.length - 1
  // A removed image shrinks the caller's list under us.
  const index = Math.max(0, Math.min(rawIndex, last))
  const [undo, setUndo] = useState<{ image: T; at: number }>()
  const undoNow = useLatest(undo)
  const commit = useLatest(() => {
    if (undoNow.current) onCommitRemove?.(undoNow.current.image)
  })
  useEffect(() => {
    if (!undo) return
    const t = setTimeout(() => {
      commit.current()
      setUndo(undefined)
    }, UNDO_MS)
    return () => clearTimeout(t)
  }, [undo])
  // Closing or unmounting with the toast still open makes the removal final.
  useEffect(() => () => commit.current(), [])
  const stageRef = useRef<HTMLDivElement>(null)
  const { view, natural, setNatural, atFit, reset, zoomBy, toggleMiddle, stageProps } = useZoomPan(
    stageRef,
    { index, last, onStep: (to) => step(to) },
  )
  const img = images[index]
  // The e2e flows and DesignPage.test find the picture by this text, so the position label stays as it was.
  const position = `Image ${index + 1} of ${images.length}`
  const imgStatus = img ? status?.(img) : undefined

  const step = (to: number) => {
    setIndex(to)
    reset()
  }

  const remove = () => {
    if (!img || !onRemove) return
    // A second removal ends the first one's Undo.
    commit.current()
    onRemove(img)
    // The viewer closes, so the caller owns the last removal's Undo and commit.
    if (images.length === 1) {
      removedLast.current = true
      onClose()
      return
    }
    reset()
    setUndo({ image: img, at: index })
  }
  const restore = () => {
    if (!undo) return
    edit?.onRestore?.(undo.image, undo.at)
    step(undo.at)
    setUndo(undefined)
  }

  const onKey = useLatest((e: KeyboardEvent) => {
    if (e.metaKey || e.ctrlKey || e.altKey) return
    if (e.key === "ArrowRight" && index < last) step(index + 1)
    else if (e.key === "ArrowLeft" && index > 0) step(index - 1)
    else if (e.key === "+" || e.key === "=") zoomBy((v) => v.scale * KEY_ZOOM_STEP)
    else if (e.key === "-") zoomBy((v) => v.scale / KEY_ZOOM_STEP)
    else if (e.key === "0") zoomBy(() => "fit")
    else if (e.key === "1") zoomBy((_, __, ratio) => actualScale(ratio))
    else if (e.key === "Delete") remove()
  })
  useEffect(() => {
    const handler = (e: KeyboardEvent) => onKey.current(e)
    window.addEventListener("keydown", handler)
    return () => window.removeEventListener("keydown", handler)
  }, [])

  return (
    <Modal
      label="Image"
      onClose={onClose}
      data-mock-part="viewer"
      bg="black"
      color="white"
      borderWidth="0"
      backdrop={{ p: "0", bg: "black" }}
      w="100%"
      h="100%"
      borderRadius="0"
      p="0"
      gap="0"
      position="relative"
      outline="none"
      _focusVisible={{ boxShadow: "none", outline: "none" }}
    >
      {/* Its own row above the picture, so the picture never slides under the name and buttons. */}
      <Box flex="none" display="flex" flexDirection="column" bg="black" zIndex="1">
        <ViewerTopBar
          onClose={onClose}
          fileName={img ? fileName?.(img) : undefined}
          position={position}
          readOnly={mode !== "edit"}
          atFit={atFit}
          onToggle={toggleMiddle}
          onRemove={onRemove && remove}
        />
        {img && (imgStatus === "failed" || imgStatus === "uploading") && (
          <ViewerBanner
            status={imgStatus}
            onRetry={onRetry && (() => onRetry(img))}
            onRemove={onRemove && remove}
          />
        )}
      </Box>
      <Box
        ref={stageRef}
        position="relative"
        flex="1"
        overflow="hidden"
        style={{ touchAction: "none" }}
        data-testid="viewer-stage"
        {...stageProps}
      >
        {img?.id && !img.placeholder ? (
          <img
            src={source(img)}
            alt={position}
            draggable={false}
            onLoad={(e) =>
              setNatural({ w: e.currentTarget.naturalWidth, h: e.currentTarget.naturalHeight })
            }
            style={{
              position: "absolute",
              left: 0,
              top: 0,
              maxWidth: "none",
              userSelect: "none",
              background: backing,
              opacity: view ? (imgStatus === "failed" ? 0.35 : 1) : 0,
              ...(view && natural
                ? {
                    width: natural.w * view.scale,
                    height: natural.h * view.scale,
                    transform: `translate(${view.x}px, ${view.y}px)`,
                  }
                : {}),
            }}
          />
        ) : (
          <Box data-testid="viewer-image-placeholder" position="absolute" inset="4" bg="border" />
        )}
        {mode === "edit" && atFit && imgStatus !== "failed" && imgStatus !== "uploading" && (
          <ViewerHint />
        )}
      </Box>
      {index > 0 && (
        <IconButton
          type="button"
          aria-label="Previous image"
          position="absolute"
          left="1.5"
          top="50%"
          transform="translateY(-50%)"
          borderRadius="full"
          bg="rgba(0,0,0,0.55)"
          fontSize="xl"
          onClick={() => step(index - 1)}
        >
          ‹
        </IconButton>
      )}
      {index < last && (
        <IconButton
          type="button"
          aria-label="Next image"
          position="absolute"
          right="1.5"
          top="50%"
          transform="translateY(-50%)"
          borderRadius="full"
          bg="rgba(0,0,0,0.55)"
          fontSize="xl"
          onClick={() => step(index + 1)}
        >
          ›
        </IconButton>
      )}
      {undo && <ViewerToast onUndo={restore} />}
      <ViewerFilmstrip
        images={images}
        index={index}
        source={source}
        status={status}
        onSelect={step}
        onAdd={onAdd}
        backing={backing}
      />
    </Modal>
  )
}
