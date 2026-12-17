import { Box, Spinner } from "@chakra-ui/react"
import {
  type MutableRefObject,
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react"
import { useLatest } from "../hooks"
import type { DiffFile } from "../generated/server"
import { withKeys } from "../uniqueKeys"
import { Button } from "../ui/button/Button"
import { useKeyedFetch } from "../useKeyedFetch"
import type { DiffBlobsBody, FetchDiffBlob, FetchDiffCommitPatches, FetchDiffPatch } from "./api"
import { type BodyAnnotation, DiffBody, type DiffView, type GapExpandClick } from "./DiffBody"
import { type PageCursor, partCursor, usePartRows } from "./useCursorBinding"
import { BinaryBody, isBinaryFile } from "./ImageDiff"

export type PatchRange = {
  project: string
  firstSha: string
  secondSha: string
  /** The uncommitted row is picked: the whole-range patch is the uncommitted view. */
  uncommitted?: boolean
}

/** A whole-range patch has no label; a narrowed view has one part per commit, labelled by subject. */
export type PatchPart = { label?: string; sha?: string; text: string; uncommitted?: boolean }

/** The box (or later a card) drawn in part `part`, under one of its lines. */
export type PartAnnotation = BodyAnnotation & { part: number }

/** Sticks to the top of the diff pane; the tree row carries the status and counts. */
function PathLine({ file }: { file: DiffFile }) {
  const renamed = !!file.old_path && file.old_path !== file.path
  const ref = useRef<HTMLDivElement>(null)
  // A row scrolled to the top must not sit under this header, so the pane pads its scroll by the
  // header's height (which changes when a long path wraps).
  useEffect(() => {
    const el = ref.current
    const pane = el?.closest<HTMLElement>('[data-testid="diff-pane"]')
    if (!el || !pane) return
    const set = () => {
      pane.style.scrollPaddingTop = `${el.offsetHeight}px`
    }
    set()
    if (typeof ResizeObserver === "undefined")
      return () => pane.style.removeProperty("scroll-padding-top")
    const ro = new ResizeObserver(set)
    ro.observe(el)
    return () => {
      ro.disconnect()
      pane.style.removeProperty("scroll-padding-top")
    }
  }, [])
  return (
    <Box
      ref={ref}
      data-testid="file-path"
      position="sticky"
      top="0"
      zIndex="1"
      bg="surface"
      px="3"
      py="2"
      borderBottom="1px solid"
      borderColor="border"
      borderTopRadius="box"
      fontFamily="mono"
      fontSize="13px"
      color="text.muted"
      overflowWrap="anywhere"
    >
      {renamed ? `${file.old_path} → ${file.path}` : file.path}
    </Box>
  )
}

function Body({
  file,
  range,
  view,
  wrap,
  fetchPatch,
  fetchCommitPatches,
  commits,
  narrowed,
  loadBlobs,
  onParts,
  cursor,
  expandRef,
  onGapExpand,
  annotations,
}: {
  annotations?: PartAnnotation[]
  onParts?: (parts: PatchPart[]) => void
  onGapExpand?: (part: number, click: GapExpandClick) => void
  cursor?: PageCursor
  expandRef?: MutableRefObject<(() => void) | null>
  file: DiffFile
  range: PatchRange
  view: DiffView
  wrap?: boolean
  fetchPatch: FetchDiffPatch
  fetchCommitPatches?: FetchDiffCommitPatches
  commits?: string[]
  narrowed: boolean
  loadBlobs: () => Promise<DiffBlobsBody>
}) {
  const [nonce, setNonce] = useState(0)
  const partRows = usePartRows(cursor?.rows)
  const narrowKey = commits?.join(",") ?? ""
  const key = `${range.project}\n${range.firstSha}\n${range.secondSha}\n${file.path}\n${narrowKey}\n${nonce}`

  const fresh = useKeyedFetch<PatchPart[]>(key, () =>
    commits && fetchCommitPatches
      ? fetchCommitPatches(range.project, range.firstSha, range.secondSha, file.path, commits).then(
          (ps) => ps.map((p) => ({ label: p.subject, sha: p.sha, text: p.patch })),
        )
      : fetchPatch(range.project, range.firstSha, range.secondSha, file.path).then((text) => [
          { text, uncommitted: range.uncommitted },
        ]),
  )
  // The page builds the cursor's row model from these; it keeps them while a refetch reloads.
  const report = useLatest(onParts)
  useEffect(() => {
    if (fresh && !("failed" in fresh)) report.current?.(fresh.value)
  }, [fresh])
  if (!fresh) {
    return (
      <Box role="status" aria-label="Loading patch" p="4" display="flex" justifyContent="center">
        <Spinner color="tone.muted.fg" />
      </Box>
    )
  }
  if ("failed" in fresh) {
    return (
      <Box data-testid="patch-error" p="3" fontSize="sm" color="text.muted">
        Could not load this file's diff.{" "}
        <Button emphasis="secondary" onClick={() => setNonce((n) => n + 1)}>
          Retry
        </Button>
      </Box>
    )
  }
  return (
    <>
      {withKeys(fresh.value, (part) => part.label ?? "").map(({ item: part, index: i, key }) => (
        <Box key={key} data-testid={part.label === undefined ? undefined : "commit-patch"}>
          {part.label !== undefined && (
            <Box
              data-testid="commit-patch-label"
              px="3"
              py="1"
              fontSize="sm"
              color="text.muted"
              bg="surface.raised"
              borderTop={i === 0 ? undefined : "1px solid"}
              borderBottom="1px solid"
              borderColor="border"
            >
              {part.label}
            </Box>
          )}
          <DiffBody
            patch={part.text}
            view={view}
            wrap={wrap}
            path={file.path}
            large={!!file.large}
            narrowed={narrowed}
            loadBlobs={loadBlobs}
            cursor={cursor && partCursor(cursor, partRows.get(i), i)}
            expandRef={cursor?.rows[cursor.head]?.part === i ? expandRef : undefined}
            onGapExpand={onGapExpand && ((click) => onGapExpand(i, click))}
            annotations={annotations?.filter((a) => a.part === i)}
          />
        </Box>
      ))}
    </>
  )
}

function Collapsed({ file, onLoad }: { file: DiffFile; onLoad: () => void }) {
  const text = file.large
    ? `Large diff, collapsed (${file.added + file.deleted} lines)`
    : "Generated file, collapsed"
  return (
    <Box data-testid="collapsed-diff" p="4" fontSize="sm" color="text.muted">
      {text}{" "}
      <Button emphasis="secondary" onClick={onLoad}>
        Load diff
      </Button>
    </Box>
  )
}

/**
 * One file's card. The parent keys it by path so only one is mounted at a time, which also resets
 * the loaded state when the file changes. `commits` narrows the card to those commits' own patches,
 * which have no expand rows.
 */
export function DiffFileCard(props: {
  file: DiffFile
  range: PatchRange
  view: DiffView
  wrap?: boolean
  fetchPatch: FetchDiffPatch
  fetchBlob: FetchDiffBlob
  fetchCommitPatches?: FetchDiffCommitPatches
  commits?: string[]
  narrowed?: boolean
  onParts?: (parts: PatchPart[]) => void
  /** A click on an expand control of part `part`, by mouse or by `o`. */
  onGapExpand?: (part: number, click: GapExpandClick) => void
  /** The open comment box and the saved cards, each drawn under its line in its part. */
  annotations?: PartAnnotation[]
  /** The new file's line count, once its blobs are loaded; the trailing gap needs it. */
  onNewLineCount?: (count: number) => void
  /** Both sides' text, once loaded, so a Comment can quote the lines of an expanded gap. */
  onBlobs?: (blobs: DiffBlobsBody) => void
  /** The page's cursor; a card that shows no rows (binary, collapsed, loading) draws none. */
  cursor?: PageCursor
  /** Filled with what `o` does for this card: load a collapsed file, else expand next to the cursor. */
  expandRef?: MutableRefObject<(() => void) | null>
  /** Drawn at the foot, inside the card's border. */
  footer?: ReactNode
}) {
  const { file, range, fetchBlob, commits } = props
  const narrowed = props.narrowed || !!commits
  const [loaded, setLoaded] = useState(false)
  const collapsed = !isBinaryFile(file) && !!(file.large || file.generated) && !loaded
  const pageExpand = props.expandRef
  // A collapsed card has no body, so `o` loads it; once loaded, the body registers its own.
  useEffect(() => {
    if (!pageExpand || !collapsed) return
    pageExpand.current = () => setLoaded(true)
    return () => {
      pageExpand.current = null
    }
  }, [pageExpand, collapsed])
  const reportLines = useLatest(props.onNewLineCount)
  const reportBlobs = useLatest(props.onBlobs)
  const loadBlobs = useCallback(
    () =>
      fetchBlob(range.project, range.firstSha, range.secondSha, file.path).then((blobs) => {
        reportBlobs.current?.(blobs)
        const text = blobs.new.text ?? ""
        reportLines.current?.(text === "" ? 0 : text.replace(/\n$/, "").split("\n").length)
        return blobs
      }),
    [fetchBlob, range.project, range.firstSha, range.secondSha, file.path],
  )
  let body: ReactNode
  if (isBinaryFile(file)) {
    body = <BinaryBody file={file} range={range} fetchBlob={fetchBlob} />
  } else if ((file.large || file.generated) && !loaded) {
    body = <Collapsed file={file} onLoad={() => setLoaded(true)} />
  } else {
    body = <Body {...props} narrowed={narrowed} loadBlobs={loadBlobs} />
  }
  return (
    <Box
      data-testid="file-card"
      data-mock-part="diff-card"
      data-file={file.path}
      border="1px solid"
      borderColor="border"
      borderRadius="box"
      bg="surface"
    >
      <PathLine file={file} />
      {body}
      {props.footer}
    </Box>
  )
}
