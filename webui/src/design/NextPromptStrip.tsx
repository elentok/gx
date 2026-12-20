import { Box } from "@chakra-ui/react"
import { LuX } from "react-icons/lu"
import { NextOpCancel, NextOpEdit, NextOpSendNow, type NextOp } from "../generated/ops"
import type { NextPrompt } from "../generated/server"
import { Button } from "../ui/button/Button"
import { sessionImageUrl } from "./sessionImages"

function BlankLineDivider() {
  return (
    <Box role="separator" position="relative" my="6px">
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
 * The amber strip above a prompt box: the session's Next prompt, waiting for the Idle edge. It is the
 * only place the waiting text shows. Send now shows only for a held one on a promptable session.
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
  /** The Design view adds that Auto-advance will not start while a Next prompt waits. */
  autoAdvanceNote?: boolean
  /** A write is in flight or the page is offline. */
  disabled: boolean
  onOp: (op: NextOp) => void
}) {
  const joined = (next.parts?.length ?? 0) > 1
  const parts = joined ? next.parts!.filter(Boolean) : [next.text]
  const images = next.images ?? []
  return (
    <Box
      role="group"
      aria-label="Next prompt"
      data-mock-part="queued-strip"
      borderWidth="1px"
      borderColor="tone.waiting.fg"
      bg="tone.waiting.bg"
      borderRadius="control"
      px="3"
      py="2"
      display="flex"
      alignItems="center"
      gap="3"
    >
      {images.length > 0 && (
        <Box
          role="img"
          aria-label="Images"
          data-image-count={images.length}
          position="relative"
          flex="none"
          w="36px"
          h="36px"
          borderRadius="8px"
          bg="surface.raised"
          backgroundImage={`url(${sessionImageUrl(sessionId, images[0]!)})`}
          backgroundSize="cover"
          backgroundPosition="center"
        >
          <Box
            as="b"
            position="absolute"
            right="-4px"
            bottom="-4px"
            minW="16px"
            h="16px"
            px="1"
            borderRadius="full"
            bg="tone.running.fg"
            color="surface"
            fontSize="10px"
            lineHeight="16px"
            textAlign="center"
          >
            {images.length}
          </Box>
        </Box>
      )}
      <Box flex="1" minW="0" display="flex" flexDirection="column" gap="2px">
        <Box fontSize="12px" color="text.muted" fontWeight="500">
          <Box as="span" fontWeight="700" letterSpacing="0.06em" color="tone.waiting.fg">
            NEXT PROMPT
          </Box>{" "}
          {next.held ? "waiting, not sent" : "sends when the agent is idle"}
          {autoAdvanceNote && !next.held && " · Auto-advance will not start"}
        </Box>
        {parts.map((part, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: parts are plain strings that may repeat and never reorder
          <Box key={i} display="flex" flexDirection="column" gap="6px">
            {i > 0 && <BlankLineDivider />}
            <Box fontSize="15px" whiteSpace="pre-wrap" color="text">
              {part}
            </Box>
          </Box>
        ))}
        {joined && (
          <Box fontSize="13px" color="tone.waiting.fg">
            Added to your Next prompt. One turn will run.
          </Box>
        )}
      </Box>
      <Box display="flex" flex="none" gap="1">
        {next.held && promptable && (
          <Button size="sm" tone="waiting" disabled={disabled} onClick={() => onOp(NextOpSendNow)}>
            Send now
          </Button>
        )}
        <Button size="sm" emphasis="secondary" disabled={disabled} onClick={() => onOp(NextOpEdit)}>
          Edit
        </Button>
        <Button
          size="sm"
          emphasis="secondary"
          aria-label="Cancel"
          disabled={disabled}
          onClick={() => onOp(NextOpCancel)}
        >
          <LuX size={16} aria-hidden="true" />
        </Button>
      </Box>
    </Box>
  )
}
