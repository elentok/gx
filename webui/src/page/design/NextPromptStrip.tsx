import { Box, chakra } from "@chakra-ui/react"
import { useState } from "react"
import { NextOpCancel, NextOpEdit, NextOpSendNow, type NextOp } from "../../generated/ops"
import type { NextPrompt } from "../../generated/server"
import { Button } from "../../ui/button/Button"
import { useKeyboardCompact } from "../useKeyboardOpen"
import { ImageViewer } from "./ImageViewer"
import { sessionImageUrl } from "../../design/sessionImages"

function BlankLineDivider() {
  return (
    <Box role="separator" position="relative" my="4px">
      <Box
        borderTopWidth="1px"
        borderTopStyle="dashed"
        borderColor="tone.waiting.fg"
        opacity={0.6}
      />
      <Box
        as="span"
        position="absolute"
        right="12px"
        top="0"
        transform="translateY(-50%)"
        fontSize="11px"
        lineHeight="1.2"
        color="tone.waiting.fg"
        bg="surface"
        px="6px"
      >
        blank line
      </Box>
    </Box>
  )
}

/**
 * The one-row amber strip above a prompt box: the session's Next prompt. A held one (queued but not
 * going out by itself) adds a right-aligned row with Cancel, Edit and Send now; Send now shows only
 * on a promptable session.
 */
export function NextPromptStrip({
  sessionId,
  next,
  promptable,
  disabled,
  onOp,
  autoAdvanceNote,
}: {
  sessionId: string
  next: NextPrompt
  promptable: boolean
  /** The Design view notes that Auto-advance may start the next step before the Next prompt. */
  autoAdvanceNote?: boolean
  /** A write is in flight or the page is offline. */
  disabled: boolean
  onOp: (op: NextOp) => void
}) {
  const [viewing, setViewing] = useState(false)
  const joined = (next.parts?.length ?? 0) > 1
  const parts = joined ? next.parts!.filter(Boolean) : [next.text]
  const images = next.images ?? []
  const held = !!next.held
  // With the keyboard open the strip is one line: the joined messages fold into a count.
  const oneRow = useKeyboardCompact()
  // The mock's .qb: 36px high, radius 10px, 8px side padding.
  const qb = { h: "36px", minW: "36px", px: "2", borderRadius: "control" } as const
  const edit = (
    <Button
      size="sm"
      emphasis="secondary"
      {...qb}
      disabled={disabled}
      onClick={() => onOp(NextOpEdit)}
    >
      Edit
    </Button>
  )
  return (
    <Box
      role="group"
      aria-label="Next prompt"
      data-mock-part="queued-strip"
      borderWidth="1px"
      borderStyle={held ? "solid" : "dashed"}
      borderColor={held ? "tone.waiting.fg" : "border"}
      bg={held ? "tone.waiting.bg" : "surface.raised"}
      borderRadius="box"
      pl={held ? "2" : "3"}
      pr={held ? "1.5" : "3"}
      py={held ? "1.5" : "3"}
    >
      <Box display="flex" alignItems="center" gap={held ? "1.5" : "3"}>
        {images.length > 0 && (
          <chakra.button
            type="button"
            aria-label="View queued image (read-only)"
            data-image-count={images.length}
            data-mock-part="image-badge"
            onClick={() => setViewing(true)}
            position="relative"
            flex="none"
            w={held ? "36px" : "44px"}
            h={held ? "36px" : "44px"}
            borderRadius={held ? "control" : "box"}
            borderWidth="1px"
            borderColor="border"
            bg="surface.raised"
            backgroundImage={`url(${sessionImageUrl(sessionId, images[0]!)})`}
            backgroundSize="cover"
            backgroundPosition="center"
          >
            <Box
              as="b"
              position="absolute"
              right="-6px"
              bottom="-6px"
              minW="18px"
              h="18px"
              px="1.5"
              borderRadius="full"
              bg="tone.running.fg"
              color="surface"
              fontSize="12px"
              lineHeight="18px"
              textAlign="center"
            >
              {images.length}
            </Box>
          </chakra.button>
        )}
        <Box flex="1" minW="0" fontSize="14px">
          <Box truncate color="text">
            <Box as="span" fontWeight="600" title={held ? undefined : next.text}>
              {held ? "Held: the agent stopped" : "Queued"}
              {oneRow && joined && ` · ${parts.length} messages`}
            </Box>
            {autoAdvanceNote && !held && (
              <Box as="span" color="text.muted">
                {" · Auto-advance may go first"}
              </Box>
            )}
          </Box>
          {held && !joined && (
            <Box truncate color="text.muted" fontSize="13px">
              {next.text}
            </Box>
          )}
          {!held && !joined && (
            <Box color="text.muted" fontSize="13px">
              Sent when the agent is free. Images open read-only.
            </Box>
          )}
        </Box>
        {!held && edit}
      </Box>
      {joined && !oneRow && (
        <Box mt="1" fontSize="13px">
          {parts.map((part, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: parts are plain strings that may repeat and never reorder
            <Box key={i}>
              {i > 0 && <BlankLineDivider />}
              <Box whiteSpace="pre-wrap" color="text">
                {part}
              </Box>
            </Box>
          ))}
          <Box color="tone.waiting.fg">Added to your Next prompt. One turn will run.</Box>
        </Box>
      )}
      {held && (
        <Box display="flex" justifyContent="flex-end" gap="1.5" mt="14px">
          <Button
            size="sm"
            emphasis="secondary"
            {...qb}
            disabled={disabled}
            onClick={() => onOp(NextOpCancel)}
          >
            Cancel
          </Button>
          {edit}
          {promptable && (
            <Button
              size="sm"
              {...qb}
              bg="text"
              css={{ color: "var(--chakra-colors-surface)" }}
              borderColor="transparent"
              disabled={disabled}
              onClick={() => onOp(NextOpSendNow)}
            >
              Send now
            </Button>
          )}
        </Box>
      )}
      {viewing && (
        <ImageViewer
          images={images.map((id) => ({ id }))}
          source={(img) => sessionImageUrl(sessionId, img.id ?? "")}
          start={0}
          mode="queued"
          onClose={() => setViewing(false)}
        />
      )}
    </Box>
  )
}
