import { Box, Text } from "@chakra-ui/react"
import { useState } from "react"
import { Button } from "../ui/button/Button"
import { useFollowScroll } from "../useFollowScroll"

/** `next` only adds to `shown`, whose last line may still grow. */
const extendsLines = (shown: string[], next: string[]) =>
  shown.slice(0, -1).every((line, i) => next[i] === line)

// Mounted only while open, so it starts at the newest line.
function OutputLines({ lines }: { lines: string[] }) {
  const [following, setFollowing] = useState(true)
  const { ref, innerRef, onScroll } = useFollowScroll(setFollowing)
  // The server sends a moving window: taking it while the reader is scrolled up would move their place.
  const [shown, setShown] = useState(lines)
  if (shown !== lines && (following || extendsLines(shown, lines))) setShown(lines)
  return (
    <Box
      ref={ref}
      role="region"
      aria-label="Build output"
      tabIndex={0}
      // Fixed, so the buttons below do not move as lines arrive.
      h="180px"
      overflowY="auto"
      overflowX="hidden"
      px="2"
      py="1.5"
      borderWidth="1px"
      borderColor="hairline"
      borderRadius="control"
      bg="surface"
      color="text.muted"
      fontFamily="mono"
      fontSize="11px"
      lineHeight="1.5"
      whiteSpace="pre-wrap"
      overflowWrap="anywhere"
      onScroll={onScroll}
    >
      <div ref={innerRef}>{shown.join("\n")}</div>
    </Box>
  )
}

/** The caller keys this by the build, so a new build starts closed. */
export function DevBuildOutput({
  lines,
  logPath,
  failed,
}: {
  lines?: string[]
  logPath?: string
  failed?: boolean
}) {
  const [open, setOpen] = useState(false)
  // Opens once per build: after that the reader's choice holds across re-reads.
  const [autoOpened, setAutoOpened] = useState(false)
  if (failed && lines?.length && !autoOpened) {
    setAutoOpened(true)
    setOpen(true)
  }
  if (!lines?.length && !logPath) return null
  return (
    <div>
      <Button
        emphasis="ghost"
        size="sm"
        tone="done"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {open ? "▾ Hide output" : "▸ Show output"}
      </Button>
      {open && (
        <Box data-mock-part="output" display="flex" flexDirection="column" gap="1" mt="2">
          {!!lines?.length && <OutputLines lines={lines} />}
          {logPath && (
            <Text fontFamily="mono" fontSize="11px" color="text.dim" wordBreak="break-all">
              {`Full log: ${logPath}`}
            </Text>
          )}
        </Box>
      )}
    </div>
  )
}
