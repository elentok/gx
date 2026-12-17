import { Box } from "@chakra-ui/react"
import type { ReactNode } from "react"
import type { DiffFile } from "../generated/server"
import type { DiffSource } from "./useDiffData"

export function Notice({
  kind,
  title,
  tone,
  action,
  children,
}: {
  kind: string
  title: string
  tone: "muted" | "waiting" | "deadlocked"
  action?: ReactNode
  children: string
}) {
  return (
    <Box
      data-testid="notice"
      data-kind={kind}
      data-tone={tone}
      mt="4"
      px="4"
      py="3"
      bg="surface.raised"
      border="1px solid"
      borderColor={tone === "muted" ? "border" : `tone.${tone}.fg`}
      borderRadius="box"
    >
      <Box fontWeight="600" fontSize="md" color="text">
        {title}
      </Box>
      <Box mt="1" fontSize="sm" color="text.muted">
        {children}
      </Box>
      {action && <Box mt="3">{action}</Box>}
    </Box>
  )
}

function Chip({ children, wrap }: { children: ReactNode; wrap?: boolean }) {
  return (
    <Box
      data-testid="range-chip"
      display={wrap ? "inline-block" : "inline-flex"}
      alignItems="center"
      gap="1.5"
      minH="28px"
      h={wrap ? "auto" : "28px"}
      lineHeight={wrap ? "20px" : undefined}
      py={wrap ? "1" : undefined}
      px="3"
      borderRadius={wrap ? "box" : "full"}
      overflowWrap={wrap ? "anywhere" : undefined}
      bg="surface.raised"
      color="text.muted"
      fontSize="sm"
      minW="0"
      maxW="100%"
    >
      {children}
    </Box>
  )
}

export function SourceChip({ chip }: { chip: DiffSource["chip"] }) {
  if (chip.kind === "range") {
    return (
      <Chip>
        <Box as="span" fontFamily="mono" fontSize="xs" truncate minW="0">
          {chip.base}
        </Box>
        <Box as="span" aria-hidden="true" color="text.faint">
          →
        </Box>
        <Box as="span" fontFamily="mono" fontSize="xs" color="text" truncate minW="0">
          {chip.tip}
        </Box>
      </Chip>
    )
  }
  return (
    <Chip wrap>
      <Box as="span" color="kind.implementation.fg">
        Worktree
      </Box>{" "}
      <Box as="span">·</Box>{" "}
      <Box as="span" color="text">
        {chip.target}
      </Box>
      {chip.since && (
        <>
          {" "}
          <Box as="span" color="text.faint">
            since
          </Box>{" "}
          <Box as="span" fontFamily="mono" fontSize="xs">
            {chip.since}
          </Box>
        </>
      )}
    </Chip>
  )
}

export function Counts({ files }: { files: DiffFile[] }) {
  const added = files.reduce((n, f) => n + f.added, 0)
  const deleted = files.reduce((n, f) => n + f.deleted, 0)
  return (
    <Box data-testid="diff-counts" as="span" fontSize="sm" color="text.dim">
      {`${files.length} files `}
      <Box as="span" color="tone.done.fg">{`+${added}`}</Box>{" "}
      <Box as="span" color="tone.deadlocked.fg">{`−${deleted}`}</Box>
    </Box>
  )
}
