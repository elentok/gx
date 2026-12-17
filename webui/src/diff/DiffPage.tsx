import { Box, chakra } from "@chakra-ui/react"
import {
  type KeyboardEvent,
  type ReactNode,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react"
import { useSearchParams } from "react-router"
import { fetchArchivedEpicDetail, fetchEpicDetail, type FetchEpicDetail } from "../epic/detail"
import { DiffNoDiff, type DiffFile } from "../generated/server"
import { useLatest } from "../hooks"
import { DetailPage } from "../page/DetailPage"
import { PageHeader } from "../page/PageHeader"
import { FileFilter, FileTree } from "./FileTreePanel"
import { filterFiles, treeOrder } from "./fileTree"
import { Button } from "../ui/button/Button"
import { FullScreenLoader } from "../ui/loader/FullScreenLoader"
import { TextBox } from "../ui/text-box/TextBox"
import type { Keyed } from "../useKeyedFetch"
import { useDevice } from "../useWide"
import { useReadyWhen } from "../useReady"
import {
  fetchDiffFiles,
  fetchDiffBlob,
  fetchDiffCommitPatches,
  fetchDiffCommits,
  fetchDiffPatch,
  fetchDiffWorktree,
  type DiffBlobsBody,
  type DiffFilesResult,
  type FetchDiffBlob,
  type FetchDiffCommitPatches,
  type FetchDiffCommits,
  type FetchDiffFiles,
  type FetchDiffPatch,
  type FetchDiffWorktree,
} from "./api"
import { CommitList, TRUNCATED_TEXT } from "./CommitList"
import type { DiffView } from "./DiffBody"
import type { CommentDraft } from "./commentDraft"
import {
  type AddCommentResult,
  type AddDiffComment,
  addDiffComment,
  type FetchDiffComments,
  fetchDiffComments,
} from "./commentsApi"
import type { MatchPage } from "./commentMatch"
import { useCommentDraft } from "./useCommentDraft"
import { useReviewComments } from "./useReviewComments"
import type { DiffComment } from "../generated/diffwire"
import { DiffFileCard, type PatchPart, type PatchRange } from "./DiffFileCard"
import { DiffHintBar } from "./DiffHintBar"
import { buildModel, expandGap, partInputs, type Expansions, type Row } from "./rowModel"
import { skipsKeys, useDiffCursor } from "./useDiffCursor"
import { diffQuery, parseDiffUrl } from "./diffUrl"
import { type DiffSource, useDiffData } from "./useDiffData"
import { readView, readWrap, writeView, writeWrap } from "./viewPref"

export type { DiffView }

type Loaded = Keyed<DiffFilesResult>

const NO_RANGE_TEXT = "gx has no exact range for this epic. Type two refs to compare them."

function RefInput({
  label,
  name,
  value,
  invalid,
  phone,
  onChange,
  onKeyDown,
}: {
  phone: boolean
  label: string
  name: string
  value: string
  invalid: boolean
  onChange: (v: string) => void
  onKeyDown: (e: KeyboardEvent) => void
}) {
  return (
    <TextBox
      kind="line"
      verbatim
      mono
      name={name}
      label={label}
      hideLabel
      invalid={invalid}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      onKeyDown={onKeyDown}
      flex={phone ? "1 1 0" : "1 1 140px"}
      minW="0"
    />
  )
}

function ViewToggle({ view, onChange }: { view: DiffView; onChange: (v: DiffView) => void }) {
  return (
    <Box
      data-testid="view-toggle"
      role="group"
      aria-label="Diff layout"
      display="flex"
      p="2px"
      bg="surface.raised"
      borderRadius="box"
    >
      {(["unified", "split"] as const).map((v) => (
        <chakra.button
          key={v}
          type="button"
          aria-pressed={v === view}
          onClick={() => onChange(v)}
          h="28px"
          px="3"
          fontSize="xs"
          borderRadius="control"
          bg={v === view ? "sidebar.current" : "transparent"}
          color={v === view ? "text" : "text.dim"}
        >
          {v === "split" ? "Split" : "Unified"}
        </chakra.button>
      ))}
    </Box>
  )
}

function CopyPromptButton({ disabled, onCopy }: { disabled: boolean; onCopy: () => void }) {
  return (
    <chakra.button
      data-testid="copy-prompt"
      type="button"
      disabled={disabled}
      onClick={onCopy}
      h="32px"
      px="3"
      fontSize="xs"
      borderRadius="box"
      bg="surface.raised"
      color="text.dim"
      _disabled={{ opacity: 0.5, cursor: "not-allowed" }}
    >
      Copy prompt{" "}
      <Box as="kbd" fontFamily="mono" color="text.muted">
        y
      </Box>
    </chakra.button>
  )
}

function WrapToggle({ wrap, onChange }: { wrap: boolean; onChange: (on: boolean) => void }) {
  return (
    <chakra.button
      data-testid="wrap-toggle"
      type="button"
      aria-pressed={wrap}
      onClick={() => onChange(!wrap)}
      h="32px"
      px="3"
      fontSize="xs"
      borderRadius="box"
      bg={wrap ? "sidebar.current" : "surface.raised"}
      color={wrap ? "text" : "text.dim"}
    >
      Wrap
    </chakra.button>
  )
}

function Notice({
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

function SourceChip({ chip }: { chip: DiffSource["chip"] }) {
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

function Counts({ files }: { files: DiffFile[] }) {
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

function Tabs({
  tab,
  fileCount,
  onChange,
}: {
  tab: "files" | "diff"
  fileCount: number
  onChange: (t: "files" | "diff") => void
}) {
  return (
    <Box role="tablist" display="flex" mt="4" borderBottom="1px solid" borderColor="border">
      {(["files", "diff"] as const).map((t) => (
        <chakra.button
          key={t}
          type="button"
          role="tab"
          aria-selected={t === tab}
          onClick={() => onChange(t)}
          h="40px"
          px="4"
          fontSize="sm"
          mb="-1px"
          borderBottom="2px solid"
          borderColor={t === tab ? "text" : "transparent"}
          color={t === tab ? "text" : "text.muted"}
        >
          {t === "files" ? `Files ${fileCount}` : "Diff"}
        </chakra.button>
      ))}
    </Box>
  )
}

/** A row's identity for the page's data attributes: part, side and the line on that side. */
function rowId(r: Row | undefined) {
  if (!r) return undefined
  return `${r.part}:${r.side}:${r.side === "old" ? r.oldLine : r.newLine}`
}

/** The file filter shows on its own once the view lists more files than this. */
const FILTER_MIN_FILES = 15

function FilesBrowser({
  files,
  totalFiles,
  range,
  fetchPatch,
  fetchBlob,
  fetchCommitPatches,
  commits,
  commitList,
  emptyNotice,
  view,
  wrap,
  selectedPath,
  onSelect,
  phone,
  save,
  comments,
  matchPage,
}: {
  /** Posts a draft as a Comment of this view. */
  save: (d: CommentDraft) => Promise<AddCommentResult>
  /** The target's saved Comments, and what the page knows of its narrowings. */
  comments: DiffComment[]
  matchPage: MatchPage
  files: DiffFile[]
  /** The unfiltered, un-narrowed file count: the filter's show rule reads this. */
  totalFiles: number
  range: PatchRange
  fetchPatch: FetchDiffPatch
  fetchBlob: FetchDiffBlob
  fetchCommitPatches: FetchDiffCommitPatches
  /** The SHAs the view is narrowed to, in range order. */
  commits: string[] | undefined
  commitList: ReactNode
  emptyNotice: string | undefined
  view: DiffView
  wrap: boolean
  selectedPath: string | undefined
  onSelect: (path: string) => void
  phone: boolean
}) {
  const [filter, setFilter] = useState("")
  const [tab, setTab] = useState<"files" | "diff">("files")
  const order = useMemo(() => treeOrder(filterFiles(files, filter)), [files, filter])
  const all = useMemo(() => treeOrder(files), [files])
  const selected =
    filter !== "" && order.length === 0
      ? undefined
      : (all.find((f) => f.path === selectedPath)?.path ?? order[0]?.path ?? all[0]?.path)
  const index = order.findIndex((f) => f.path === selected)
  const selectedFile = all.find((f) => f.path === selected)

  const step = (d: 1 | -1) => {
    if (order.length === 0) return
    const from = index === -1 ? (d === 1 ? -1 : 0) : index
    onSelect(order[(from + d + order.length) % order.length].path)
  }
  const stepRef = useLatest(step)
  // `/` opens the filter on a short list; a filter that has text never vanishes.
  const [filterOpened, setFilterOpened] = useState(false)
  const filterShown = filterOpened || filter !== "" || totalFiles > FILTER_MIN_FILES
  const setFilterShown = setFilterOpened
  const [focusTick, setFocusTick] = useState(0)
  const filterRef = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (focusTick > 0) filterRef.current?.focus()
  }, [focusTick])
  // The patches of the open file, kept through a refetch so the cursor survives it.
  const [loaded, setLoaded] = useState<{ file: string; parts: PatchPart[] }>()
  // What the library revealed in the open file's gaps, so those lines are cursor rows.
  const [expansion, setExpansion] = useState<{
    file: string
    regions: Expansions
    newLineCount?: number
  }>()
  const open = expansion?.file === selected ? expansion : undefined
  const rows = useMemo(
    () =>
      loaded && loaded.file === selected
        ? buildModel(
            partInputs(
              loaded.file,
              loaded.parts.map((p) => p.text),
              open?.regions ?? new Map(),
              open?.newLineCount,
            ),
          )
        : [],
    [loaded, selected, open],
  )
  const expandRef = useRef<(() => void) | null>(null)
  const cursor = useDiffCursor(rows, selected, () => expandRef.current?.())
  const cursorKey = useLatest(cursor.onKey)

  const blobsRef = useRef<{ file: string; blobs: DiffBlobsBody } | undefined>(undefined)
  const { openBox, annotations } = useCommentDraft({
    blobs: () => {
      const b = blobsRef.current
      return b && b.file === selected ? b.blobs : undefined
    },
    rows,
    head: cursor.head,
    anchor: cursor.anchor,
    selected,
    loaded,
    comments,
    matchPage,
    save,
  })
  const openBoxRef = useLatest(openBox)

  // A layout effect, so the keys work as soon as the files are on screen.
  useLayoutEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (skipsKeys(e)) return
      const control = (e.target as Element | null)?.closest?.("button, a, [role=tab]")
      if ((e.key === "Enter" || e.key === " ") && control) return
      if (e.key === "c" || e.key === "Enter") {
        e.preventDefault()
        openBoxRef.current()
        return
      }
      if (cursorKey.current(e)) return
      if (e.key === "n") stepRef.current(1)
      else if (e.key === "p") stepRef.current(-1)
      else if (e.key === "/") {
        e.preventDefault()
        setFilterShown(true)
        setFocusTick((t) => t + 1)
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [])

  const pick = (path: string) => {
    onSelect(path)
    setTab("diff")
  }
  const left = (
    <>
      {commitList}
      {filterShown && <FileFilter ref={filterRef} value={filter} onChange={setFilter} />}
      <FileTree files={files} filter={filter} selected={selected} onSelect={pick} />
      {emptyNotice && (
        <Box data-testid="narrow-notice" mt="3" fontSize="sm" color="text.muted">
          {emptyNotice}
        </Box>
      )}
    </>
  )
  // Keyed by file so a newly picked file starts at the top of the pane, not at the old offset.
  const right = (
    <Box key={selected} data-testid="diff-pane" minW="0" minH="0" overflowY="auto" flex="1">
      <Box
        data-testid="diff-area"
        data-view={view}
        data-file={selected}
        data-cursor={rowId(rows[cursor.head])}
        data-range-anchor={cursor.anchor === null ? undefined : rowId(rows[cursor.anchor])}
      >
        {!selectedFile && order.length === 0 && (
          <Box data-testid="no-files" fontSize="sm" color="text.muted">
            No files in this selection.
          </Box>
        )}
        {selectedFile && (
          <DiffFileCard
            key={selectedFile.path}
            file={selectedFile}
            range={range}
            view={view}
            wrap={wrap}
            fetchPatch={fetchPatch}
            fetchBlob={fetchBlob}
            fetchCommitPatches={fetchCommitPatches}
            commits={commits}
            onParts={(parts) => setLoaded({ file: selectedFile.path, parts })}
            onGapExpand={(part, click) =>
              setExpansion((prev) => ({
                ...(prev?.file === selectedFile.path ? prev : { file: selectedFile.path }),
                regions: expandGap(
                  prev?.file === selectedFile.path ? prev.regions : new Map(),
                  part,
                  click,
                ),
              }))
            }
            onBlobs={(blobs) => {
              blobsRef.current = { file: selectedFile.path, blobs }
            }}
            onNewLineCount={(newLineCount) =>
              setExpansion((prev) => ({
                regions: new Map(),
                ...(prev?.file === selectedFile.path ? prev : { file: selectedFile.path }),
                newLineCount,
              }))
            }
            cursor={{ rows, head: cursor.head, anchor: cursor.anchor, select: cursor.select }}
            expandRef={expandRef}
            annotations={annotations}
          />
        )}
        {rows.length > 0 && <DiffHintBar mode={cursor.mode} limit={cursor.limit} />}
      </Box>
    </Box>
  )
  if (phone) {
    return (
      <>
        <Tabs tab={tab} fileCount={files.length} onChange={setTab} />
        {tab === "files" ? (
          <Box data-testid="diff-left" mt="4" flex="1" minH="0" overflowY="auto">
            {left}
          </Box>
        ) : (
          <Box mt="4" flex="1" minH="0" display="flex" flexDirection="column">
            {right}
          </Box>
        )}
      </>
    )
  }
  return (
    <Box
      mt="6"
      flex="1"
      minH="0"
      display="grid"
      gridTemplateColumns="300px minmax(0, 1fr)"
      gridTemplateRows="minmax(0, 1fr)"
      gap="4"
    >
      <Box data-testid="diff-left" minW="0" minH="0" overflowY="auto">
        {left}
      </Box>
      {right}
    </Box>
  )
}

function noWorktreeText(target: string, reason: string) {
  return reason === DiffNoDiff
    ? `${target} has no worktree diff.`
    : `${target} has no worktree of this project to diff.`
}

function noticeOf(
  loaded: Loaded | undefined,
  noRange: boolean,
  source: DiffSource,
  onRetry: () => void,
  noWorktree?: { target: string; reason: string },
): { notice: ReactNode; files: number | null; invalid?: "first" | "second" } {
  if (noWorktree) {
    return {
      notice: (
        <Notice kind="no-worktree" tone="muted" title="No worktree">
          {noWorktreeText(noWorktree.target, noWorktree.reason)}
        </Notice>
      ),
      files: null,
    }
  }
  if (noRange) {
    return {
      notice: (
        <Notice kind="no-diff-recorded" tone="waiting" title="No diff recorded">
          {NO_RANGE_TEXT}
        </Notice>
      ),
      files: null,
    }
  }
  if (!loaded) return { notice: null, files: null }
  if ("failed" in loaded) {
    return {
      notice: (
        <Notice
          kind="failed"
          tone="deadlocked"
          title="Could not load the diff"
          action={
            <Button emphasis="secondary" onClick={onRetry}>
              Try again
            </Button>
          }
        >
          The server did not answer.
        </Notice>
      ),
      files: null,
    }
  }
  const result = loaded.value
  if (result.kind === "unknown-ref") {
    const name = result.side === "first" ? source.firstLabel : source.secondLabel
    return {
      notice: (
        <Notice kind="unknown-ref" tone="deadlocked" title={`Unknown ref "${name}"`}>
          The project has no branch, tag or commit by that name. Fix the ref with the edit link.
        </Notice>
      ),
      files: null,
      invalid: result.side,
    }
  }
  const { files, ...range } = result.files
  if (range.commits_unavailable) {
    return {
      notice: (
        <Notice
          kind="commits-unavailable"
          tone="waiting"
          title="Commits not available in this clone"
        >
          This clone does not have the commits of this range. Fetch them, then return to this
          window.
        </Notice>
      ),
      files: null,
    }
  }
  if (range.no_common_history) {
    return {
      notice: (
        <Notice kind="no-common-history" tone="muted" title="No common history">
          {`${source.firstLabel} and ${source.secondLabel} share no ancestor, so there is nothing to compare.`}
        </Notice>
      ),
      files: null,
    }
  }
  if (files.length === 0) {
    return {
      notice: (
        <Notice kind="no-changes" tone="muted" title="No changes">
          {source.emptyText}
        </Notice>
      ),
      files: 0,
    }
  }
  return { notice: null, files: files.length }
}

export function DiffPage({
  fetchFiles = fetchDiffFiles,
  fetchPatch = fetchDiffPatch,
  fetchBlob = fetchDiffBlob,
  fetchCommits = fetchDiffCommits,
  fetchWorktree = fetchDiffWorktree,
  fetchCommitPatches = fetchDiffCommitPatches,
  fetchEpic = fetchEpicDetail,
  fetchArchivedEpic = fetchArchivedEpicDetail,
  addComment = addDiffComment,
  fetchComments = fetchDiffComments,
}: {
  addComment?: AddDiffComment
  fetchComments?: FetchDiffComments
  fetchWorktree?: FetchDiffWorktree
  fetchFiles?: FetchDiffFiles
  fetchPatch?: FetchDiffPatch
  fetchBlob?: FetchDiffBlob
  fetchCommits?: FetchDiffCommits
  fetchCommitPatches?: FetchDiffCommitPatches
  fetchEpic?: FetchEpicDetail
  fetchArchivedEpic?: FetchEpicDetail
}) {
  const [params, setParams] = useSearchParams()
  const url = parseDiffUrl(params)
  const device = useDevice()
  const [view, setView] = useState<DiffView>(readView)
  const changeView = (v: DiffView) => {
    setView(v)
    writeView(v)
  }
  const [wrap, setWrap] = useState(readWrap)
  const changeWrap = (on: boolean) => {
    setWrap(on)
    writeWrap(on)
  }
  const [draft, setDraft] = useState({ first: url.first, second: url.second })
  const [editing, setEditing] = useState(false)

  const { project, first, second, worktree } = url
  const {
    source,
    canFetch,
    noWorktree,
    answer,
    refetch,
    files: loaded,
    returned,
    wanted,
    narrowing,
    emptyNarrowing,
    groups,
    narrowedFiles,
    uncommittedPicked,
    uncommittedRange,
  } = useDiffData(url, { fetchFiles, fetchCommits, fetchWorktree, fetchEpic, fetchArchivedEpic })

  useEffect(() => {
    setDraft({ first, second })
  }, [first, second])

  const noRange = !worktree && !!url.epic && !first && !second
  const fresh = canFetch ? loaded : undefined
  const { notice, files, invalid } = noticeOf(
    source.failed ? { failed: true } : fresh,
    noRange,
    source,
    refetch,
    noWorktree && answer?.reason ? { target: source.target, reason: answer.reason } : undefined,
  )
  const settled = noRange || (!canFetch && !source.pending) || !!fresh || source.failed
  useReadyWhen(settled, "ready", "network")

  const inputsOpen = editing || !first || !second || !!invalid
  const closeEdit = () => {
    setEditing(false)
    setDraft({ first, second })
  }
  const apply = () => {
    const next = { ...url, first: draft.first.trim(), second: draft.second.trim() }
    setEditing(false)
    if (next.first === first && next.second === second) refetch()
    else setParams(diffQuery(next))
  }
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === "Enter") apply()
    else if (e.key === "Escape") closeEdit()
  }

  const setNarrowing = (commits: string[] | undefined) =>
    setParams(diffQuery({ ...url, ticket: undefined, commits }))
  const emptyNotice = emptyNarrowing
    ? returned?.truncated
      ? TRUNCATED_TEXT
      : "No commits of this ticket in this range"
    : undefined

  const loadedFiles =
    !notice && files && fresh && "value" in fresh && fresh.value.kind === "files"
      ? fresh.value.files
      : undefined
  const shown = loadedFiles ? (wanted ? narrowedFiles : loadedFiles.files) : undefined
  const { comments, matchPage, save, copyPrompt } = useReviewComments({
    url,
    source,
    returned,
    narrowing,
    wanted,
    uncommittedPicked,
    files: loadedFiles?.files,
    addComment,
    fetchComments,
  })
  return (
    <DetailPage fill title={{ kind: "Diff", name: url.epic }}>
      <Box data-testid="diff-header">
        <PageHeader
          title="Diff"
          inline={
            <Box
              display="flex"
              flexWrap="wrap"
              alignItems="center"
              gap="3"
              minW="0"
              flex={device === "phone" ? "1 0 100%" : source.canEdit ? "1 1 0" : "1 1 260px"}
            >
              {source.canEdit && inputsOpen ? (
                <>
                  <RefInput
                    phone={device === "phone"}
                    label="Base ref"
                    name="base-ref"
                    value={draft.first}
                    invalid={invalid === "first"}
                    onChange={(v) => setDraft((d) => ({ ...d, first: v }))}
                    onKeyDown={onKeyDown}
                  />
                  <Box as="span" aria-hidden="true" color="text.muted" fontFamily="mono">
                    →
                  </Box>
                  <RefInput
                    phone={device === "phone"}
                    label="Tip ref"
                    name="tip-ref"
                    value={draft.second}
                    invalid={invalid === "second"}
                    onChange={(v) => setDraft((d) => ({ ...d, second: v }))}
                    onKeyDown={onKeyDown}
                  />
                </>
              ) : (
                <SourceChip chip={source.chip} />
              )}
              {source.canEdit && (
                <chakra.button
                  type="button"
                  onClick={() => (editing ? closeEdit() : setEditing(true))}
                  color="text.dim"
                  fontSize="sm"
                  textDecoration="underline"
                >
                  Edit refs
                </chakra.button>
              )}
              {shown && <Counts files={shown} />}
            </Box>
          }
          actions={
            <Box display="flex" alignItems="center" gap="2">
              <CopyPromptButton disabled={!comments.length} onCopy={copyPrompt} />
              <WrapToggle wrap={wrap} onChange={changeWrap} />
              <ViewToggle view={view} onChange={changeView} />
            </Box>
          }
        />
      </Box>
      {notice}
      {source.leftOut > 0 && (
        <Notice kind="untracked-skipped" tone="waiting" title="Untracked files not shown">
          {`Untracked files not shown (${source.leftOut}). Add them to .gitignore or commit them.`}
        </Notice>
      )}
      {((canFetch && !fresh && !noRange) || source.pending) && (
        <FullScreenLoader label="Loading diff" />
      )}
      {loadedFiles && shown ? (
        <FilesBrowser
          files={shown}
          totalFiles={loadedFiles.files.length}
          commits={wanted && !uncommittedPicked ? narrowing : undefined}
          commitList={
            returned && (
              <CommitList
                uncommitted={source.uncommitted}
                groups={groups}
                count={returned.commits.length}
                truncated={returned.truncated}
                narrowing={wanted}
                onNarrow={setNarrowing}
              />
            )
          }
          emptyNotice={emptyNotice}
          fetchCommitPatches={fetchCommitPatches}
          range={{
            project,
            firstSha: (uncommittedRange ?? loadedFiles).first_sha,
            secondSha: (uncommittedRange ?? loadedFiles).second_sha,
            uncommitted: !!uncommittedRange,
          }}
          fetchPatch={fetchPatch}
          fetchBlob={fetchBlob}
          view={view}
          wrap={wrap}
          selectedPath={url.file}
          onSelect={(file) => setParams(diffQuery({ ...url, file }))}
          phone={device === "phone"}
          save={save}
          comments={comments}
          matchPage={matchPage}
        />
      ) : null}
    </DetailPage>
  )
}
