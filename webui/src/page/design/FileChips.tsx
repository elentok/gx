import { Box, chakra } from "@chakra-ui/react"
import { LuFileArchive, LuFileText, LuVideo } from "react-icons/lu"
import { sizeText } from "../../health/formatBytes"

export interface FileChip {
  key: string
  name: string
  /** Bytes; left out when the file is missing. */
  size?: number
  /** Only "failed" can be retried. */
  status?: keyof typeof STATUS_WORDS
}

const STATUS_WORDS = {
  uploading: "uploading…",
  failed: "failed, retry",
  cutOff: "cut off",
  tooLarge: "too large",
}

const ARCHIVE = /\.(zip|tar|gz|tgz|bz2|xz|zst|7z|rar)$/i
const VIDEO = /\.(mp4|m4v|mov|webm|mkv|avi)$/i

export const fileIcon = (name: string) =>
  ARCHIVE.test(name) ? LuFileArchive : VIDEO.test(name) ? LuVideo : LuFileText

const RED = {
  borderColor: "tone.deadlocked.fg",
  bg: "tone.deadlocked.bg",
  color: "tone.deadlocked.fg",
}
const PLAIN = { borderColor: "#3d4654", bg: "#0a0d11" }

/** The characters that stay visible when a long name is cut in the middle. */
const TAIL = 12

const IN_BOX = {
  flexWrap: "wrap",
  p: "8px 10px 0",
  maxH: "132px",
  overflowY: "auto",
} as const

// A sent message lists its chips one under the other.
const IN_MESSAGE = { flexDirection: "column", alignItems: "flex-start", minW: "0" } as const

// The mocks write a whole size without the decimal.
export const chipSize = (bytes: number) => sizeText(bytes, "binary").replace(".0 ", " ")

/** The one chip list of files. Without `onRemove` it is a sent message's list: no remove buttons. */
export function FileChips({
  files,
  onRemove,
  onRetry,
  onOpen,
  part = "file-chips",
}: {
  files: FileChip[]
  /** `button` is the clicked remove button, so the caller can move focus off it. */
  onRemove?: (key: string, button: HTMLButtonElement) => void
  onRetry?: (key: string) => void
  /** Wraps each chip in a button, so it goes only with a list that has no buttons of its own. */
  onOpen?: (key: string) => void
  part?: string
}) {
  if (files.length === 0) return null
  return (
    <Box display="flex" gap="6px" {...(onRemove ? IN_BOX : IN_MESSAGE)} data-mock-part={part}>
      {files.map((f) => {
        const retry = f.status === "failed" && onRetry ? () => onRetry(f.key) : undefined
        const words = f.status ? STATUS_WORDS[f.status] : f.size !== undefined && chipSize(f.size)
        const Icon = fileIcon(f.name)
        const face = (
          <>
            <Box flex="none">
              <Icon size={16} aria-hidden />
            </Box>
            <Box display="flex" minW="0" whiteSpace="pre">
              <Box as="span" overflow="hidden" textOverflow="ellipsis">
                {f.name.slice(0, -TAIL)}
              </Box>
              <Box as="span" flex="none">
                {f.name.slice(-TAIL)}
              </Box>
            </Box>
            {/* An empty span would still take the chip's gap. */}
            {words && (
              <Box as="span" flex="none" fontSize="12px" color="text.dim">
                {words}
              </Box>
            )}
          </>
        )
        const chip = (
          <Box
            key={f.key}
            display="flex"
            alignItems="center"
            gap="6px"
            h="36px"
            maxW="100%"
            pl="10px"
            pr={onRemove ? "0" : "10px"}
            borderRadius="control"
            borderWidth="1px"
            {...(f.status && f.status !== "uploading" ? RED : PLAIN)}
            fontSize="13px"
            title={f.name}
          >
            {retry ? (
              <chakra.button
                type="button"
                display="flex"
                alignItems="center"
                gap="6px"
                h="full"
                minW="0"
                cursor="pointer"
                aria-label={`Retry ${f.name}`}
                onClick={retry}
              >
                {face}
              </chakra.button>
            ) : (
              face
            )}
            {onRemove && (
              <chakra.button
                type="button"
                flex="none"
                w="32px"
                h="34px"
                display="flex"
                alignItems="center"
                justifyContent="center"
                cursor="pointer"
                aria-label={`Remove ${f.name}`}
                data-chip-remove={f.key}
                onClick={(e) => onRemove(f.key, e.currentTarget)}
              >
                <span aria-hidden>✕</span>
              </chakra.button>
            )}
          </Box>
        )
        if (!onOpen) return chip
        return (
          <chakra.button
            key={f.key}
            type="button"
            display="flex"
            maxW="100%"
            cursor="pointer"
            onClick={() => onOpen(f.key)}
          >
            {chip}
          </chakra.button>
        )
      })}
    </Box>
  )
}
