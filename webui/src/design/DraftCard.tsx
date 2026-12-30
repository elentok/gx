import { Box } from "@chakra-ui/react"
import { useState, type ReactNode, type Ref } from "react"
import { PROMPT_BOX_ATTR } from "../ui/expandable-text/look"
import { ComposerImages } from "../page/design/ComposerImages"
import { StartButton } from "../page/design/StartButton"
import { failedUploads, type ComposerImages as ComposerState } from "./useComposerImages"
import type { DraftImages } from "./useDraftImages"

const CARD_RADIUS = 16
const ringShadow = "0 0 0 3px color-mix(in srgb, {colors.tone.running.fg} 22%, transparent)"

/**
 * A draft's images in the shape the composer's badge and viewer read. A viewer Remove hides the image at once
 * and only the viewer's commit deletes it, so Undo can bring it back.
 */
export function useDraftComposerImages(imgs: DraftImages): ComposerState {
  const [hidden, setHidden] = useState<string[]>([])
  const images = imgs.images.filter((i) => !hidden.includes(i.key))
  const readyIds = imgs.readyIds
  const uploading = images.filter((i) => i.state === "uploading").length
  const failed = failedUploads(images).length
  return {
    images,
    readyIds,
    readyFiles: [],
    uploading,
    failed,
    blocking: uploading + failed > 0,
    hasContent: (text) => !!text.trim() || readyIds.length > 0,
    canSend: (text) => !!text.trim() || readyIds.length > 0,
    payload: readyIds.length ? { images: readyIds } : {},
    error: imgs.error,
    addFiles: imgs.addFiles,
    retry: imgs.retry,
    remove: (key) => {
      imgs.remove(key)
      setHidden((cur) => cur.filter((k) => k !== key))
    },
    hide: (key) => setHidden((cur) => [...cur, key]),
    unhide: (key) => setHidden((cur) => cur.filter((k) => k !== key)),
    clear: () => imgs.reset({ images: [], files: [] }),
    replace: (ids) => imgs.reset({ images: ids, files: [] }),
    append: () => undefined,
  }
}

/**
 * The draft page's one card: the header band (launch settings, menu), the text, and the bottom row
 * (attach or the image badge, then Start). It fills the page height.
 */
export function DraftCard({
  cardRef,
  imgs,
  settings,
  menu,
  start,
  note,
  mode,
  error,
  wide,
  children,
}: {
  /** The Design draft's card reaches 3px past the page padding on each side, as the mock does. */
  wide?: boolean
  cardRef?: Ref<HTMLDivElement>
  imgs: DraftImages
  /** The launch picker, rendered in the band. */
  settings: ReactNode
  /** The composer's ⋯ menu, at the band's right edge. */
  menu?: ReactNode
  start: {
    label?: string
    reason?: string
    disabled: boolean
    pending: boolean
    onStart?: () => void
  }
  /** Shown above the bottom row (the Claude login note). */
  note?: ReactNode
  /** The vi mode tag, in the bottom row after Attach. */
  mode?: ReactNode
  /** The refused start, a red line in the card. */
  error?: string
  children: ReactNode
}) {
  const state = useDraftComposerImages(imgs)
  return (
    <Box
      ref={cardRef}
      role="group"
      aria-label="Composer"
      data-composer-card=""
      data-card-radius={CARD_RADIUS}
      data-mock-part="composer"
      data-brief-card=""
      position="relative"
      flex="1"
      minH="0"
      my="3"
      mx={wide ? "-3px" : undefined}
      display="flex"
      flexDirection="column"
      borderRadius="box"
      bg="surface.raised"
      boxShadow="inset 0 0 0 1px {colors.hairline}"
      css={{
        [`&:has(textarea[${PROMPT_BOX_ATTR}]:focus-visible), &:has(.cm-editor.cm-focused)`]: {
          boxShadow: `inset 0 0 0 1px {colors.tone.running.fg}, ${ringShadow} !important`,
        },
      }}
    >
      <ComposerImages
        fill
        state={state}
        phone={false}
        header={
          <Box display="flex" alignItems="center" gap="1" minW="0">
            <Box flex="1" minW="0" display="flex" alignItems="center">
              {settings}
            </Box>
            {menu}
          </Box>
        }
        footer={
          <>
            {note && <Box px="3">{note}</Box>}
            {error && (
              <Box role="alert" px="3" fontSize="sm" color="tone.error.fg">
                {error}
              </Box>
            )}
          </>
        }
        mode={mode}
        send={<StartButton {...start} />}
      >
        <Box flex="1" minH="0" display="flex" flexDirection="column">
          {children}
        </Box>
      </ComposerImages>
    </Box>
  )
}
