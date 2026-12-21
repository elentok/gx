import { Box } from "@chakra-ui/react"
import { useRef, useState, type ReactNode, type Ref } from "react"
import { PROMPT_BOX_ATTR } from "../ui/expandable-text/look"
import { ComposerImages } from "./ComposerImages"
import { ComposerMenu } from "./ComposerMenu"
import { StartButton } from "./StartButton"
import type { ComposerImages as ComposerState } from "./useComposerImages"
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
  const failed = images.filter((i) => i.state === "failed").length
  return {
    images,
    readyIds,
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
    clear: () => imgs.reset([]),
    replace: (ids) => imgs.reset(ids),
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
  onRemove,
  start,
  note,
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
  /** Remove draft, in the menu; its confirm opens on the menu button. */
  onRemove: (anchor: HTMLElement | null) => void
  start: {
    label?: string
    reason?: string
    disabled: boolean
    pending: boolean
    onStart?: () => void
  }
  /** Shown above the bottom row (the Claude login note). */
  note?: ReactNode
  /** The refused start, a red line in the card. */
  error?: string
  children: ReactNode
}) {
  const state = useDraftComposerImages(imgs)
  const root = useRef<HTMLDivElement | null>(null)
  return (
    <Box
      ref={(el: HTMLDivElement | null) => {
        root.current = el
        if (typeof cardRef === "function") cardRef(el)
        else if (cardRef) cardRef.current = el
      }}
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
      borderRadius={`${CARD_RADIUS}px`}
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
            {settings}
            <Box flex="1" />
            <ComposerMenu
              onRemove={() =>
                onRemove(
                  root.current?.querySelector<HTMLElement>("button[aria-label='Composer menu']") ??
                    null,
                )
              }
            />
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
        send={<StartButton {...start} />}
      >
        <Box flex="1" minH="0" display="flex" flexDirection="column">
          {children}
        </Box>
      </ComposerImages>
    </Box>
  )
}
