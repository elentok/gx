import { Box, Flex, Spinner, Text } from "@chakra-ui/react"
import { TextBox } from "../ui/text-box/TextBox"
import { DraftHeader } from "./DraftHeader"
import { DraftFooter } from "./DraftFooter"
import { useDraftMenu } from "./useDraftMenu"
import { lazy, Suspense, useEffect, useRef, useState, type FormEvent } from "react"
import { useOnChange } from "../hooks"
import { useLocation, useNavigate, useParams } from "react-router"
import type { DesignDraft } from "../generated/server"
import type { FetchDefaultHarnesses } from "../agents/newSession"
import { useDefaultHarness } from "../agents/useDefaultHarness"
import { ClaudeGateNote } from "../claude/ClaudeGateNote"
import { useClaudeGate } from "../claude/useClaudeGate"
import { useLatest } from "../hooks"
import { HistoryHost } from "../history/HistoryButton"
import { HistoryNotices } from "../history/HistoryNotices"
import { useDraftHistory } from "../history/usePickHistory"
import { postDesignPick, type ListHistory, type PickDesignHistory } from "../history/api"
import {
  deleteDraft,
  getLastProject,
  pingDraft,
  readDraft,
  removeDraftIfEmpty,
  saveDraft,
  saveDraftFields,
  setLastProject,
  type DraftsClient,
} from "./drafts"
import { removeDraftImage, uploadDraftImage } from "./draftImageApi"
import { DraftImages } from "./DraftImages"
import { imageFiles, useAttachIcon } from "./ComposerImages"
import { DraftSlots, type DraftImages as DraftImagesState } from "./useDraftImages"
import { useShell } from "../shell/ShellContext"
import { projectsOf, useEpicList } from "../epics/list"
import { DetailPage } from "../page/DetailPage"
import { StateHeader } from "../page/StateHeader"
import { useClaimHeader } from "../page/useClaimHeader"
import { designHref } from "../hrefs"
import { postOpenDesign, type OpenDesign } from "./open"
import { codexRefusal, isCodexV1 } from "../shell/modelPickerOpen"
import { saveUnsaved, type Restored } from "./unsaved"
import { useDesignWrite } from "./SessionControls"
import { useViMode } from "../vimode"
import { useReadyWhen } from "../useReady"
import { ModeText } from "../ui/expandable-text/ModeText"
import type { ViMode } from "../ui/expandable-text/types"
import { DraftBanner } from "./DraftBanner"
import { DraftLaunchPicker, useLaunchDefaults, useTrees } from "./ChatDraftSettings"
import { defaultLaunch, hasLaunchOverrides, type Fields } from "./draftFields"
import { slugProblem } from "./draftSlug"
import { useDraftAutosave } from "./useDraftAutosave"
import { useDraftLifecycle, useLeaveGone } from "./useDraftLifecycle"
import { registerDraftPage } from "../shell/draftPageActions"

const CodeEditor = lazy(() => import("../ui/expandable-text/CodeEditor"))

const realDrafts: DraftsClient = {
  read: readDraft,
  save: saveDraft,
  saveFields: saveDraftFields,
  remove: deleteDraft,
  ping: pingDraft,
  removeIfEmpty: removeDraftIfEmpty,
  getLastProject,
  setLastProject,
  uploadImage: uploadDraftImage,
  removeImage: removeDraftImage,
}

/** Whether Start is blocked, and the tooltip text. The empty prompt and empty slug block with no text. */
function startBlocker(
  draft: Fields,
  imgs: DraftImagesState,
): { blocked: boolean; reason?: string } {
  if (!draft.idea.trim() || !draft.slug.trim()) return { blocked: true }
  const reason =
    slugProblem(draft.slug) ||
    (imgs.failed
      ? `Remove the failed ${imgs.failed === 1 ? "image" : "images"} first`
      : imgs.uploading
        ? "Wait for the upload to finish"
        : undefined)
  return { blocked: !!reason, reason }
}

const PLACEHOLDER = "What is the problem? Who hits it? What does done look like?"

interface PageProps {
  /** The draft to open; the route's `:id` by default. */
  id?: string
  /** The projects to choose from; the epic list's by default. */
  projects?: string[]
  open?: OpenDesign
  drafts?: DraftsClient
  pickHistory?: PickDesignHistory
  listHistory?: ListHistory
  /** Replaces the Default harness read, for tests. */
  fetchDefaults?: FetchDefaultHarnesses
}

interface Loaded {
  draft: DesignDraft
  restored?: Restored
  restoredLaunch?: boolean
  lastProject: string
}

/** The Design draft page: the prompt, epic name and images of a Design with no map yet. It autosaves the draft until Start or Remove. */
export function DraftPage({ drafts = realDrafts, ...props }: PageProps) {
  const params = useParams()
  const id = props.id ?? params.id ?? ""
  const leaveGone = useLeaveGone()
  const { list } = useEpicList()
  const projects = props.projects ?? projectsOf(list)
  // `undefined` is still loading; `null` is no such draft.
  const [loaded, setLoaded] = useState<Loaded | null>()
  // The client is fixed for the page's life, so the read uses the latest of them without re-running.
  const latest = useLatest({ drafts, leaveGone })
  useEffect(() => {
    let live = true
    ;(async () => {
      const { drafts } = latest.current
      const lastProject = await drafts.getLastProject().catch(() => "")
      const stuck = await saveUnsaved(drafts.save)
      const mine = stuck?.draft.id === id ? stuck : undefined
      const res = await drafts.read(id).catch(() => undefined)
      let next: Loaded | null = null
      if (res?.kind === "ok") {
        // A prompt the server never took replaces its copy; its revision is the one the save was made on.
        next = mine
          ? {
              draft: {
                ...res.draft,
                idea: mine.draft.idea,
                revision: mine.draft.revision,
                launch: mine.draft.launch ?? res.draft.launch,
              },
              restored: mine.state,
              restoredLaunch: !!mine.draft.launch,
              lastProject,
            }
          : { draft: res.draft, lastProject }
      } else if (!res && mine) {
        next = {
          draft: mine.draft,
          restored: mine.state,
          restoredLaunch: !!mine.draft.launch,
          lastProject,
        }
      }
      if (!live) return
      // A bookmarked draft that was started or removed sends the person where it went.
      if (res?.kind === "gone") latest.current.leaveGone(res.started)
      else setLoaded(next)
    })().catch(() => live && setLoaded(null))
    return () => {
      live = false
    }
  }, [id])

  useReadyWhen(loaded !== undefined, loaded ? "ready" : "empty", "network")

  // After a route change `loaded` still holds the previous draft until the new read lands; show the spinner, not its form.
  const stale = !!loaded && loaded.draft.id !== id
  if (!loaded || stale) {
    return (
      <DetailPage title={{ kind: "Design draft" }}>
        <StateHeader title="Design draft" />
        <Box display="flex" alignItems="center" justifyContent="center" py="10">
          {loaded === undefined || stale ? (
            <Spinner />
          ) : (
            <Text color="text.dim">Draft not found</Text>
          )}
        </Box>
      </DetailPage>
    )
  }
  return (
    <DraftForm
      key={loaded.draft.id}
      projects={projects}
      open={props.open}
      drafts={drafts}
      pickHistory={props.pickHistory}
      listHistory={props.listHistory}
      fetchDefaults={props.fetchDefaults}
      loaded={loaded}
    />
  )
}

function DraftForm({
  projects,
  open = postOpenDesign,
  drafts,
  pickHistory = postDesignPick,
  listHistory,
  fetchDefaults,
  loaded: { draft: initial, restored, restoredLaunch, lastProject },
}: Omit<PageProps, "id" | "projects"> & {
  projects: string[]
  drafts: DraftsClient
  loaded: Loaded
}) {
  const shell = useShell()
  const navigate = useNavigate()
  const slugInput = useRef<HTMLInputElement | null>(null)
  // An upload or failed tile stays with its draft.
  const slot = useRef(new DraftSlots()).current.current(initial.images)
  const autosave = useDraftAutosave({
    drafts,
    initial,
    restored,
    restoredLaunch,
    projects,
    lastProject,
    slot,
  })
  const {
    draft,
    label,
    patch,
    pickProject,
    status,
    banner,
    bannerActions,
    moved,
    movedFrom,
    imgs,
  } = autosave
  const { run, pending } = useDesignWrite()
  const fileInput = useRef<HTMLInputElement>(null)
  const attachButton = useRef<HTMLButtonElement>(null)
  const attachIcon = useAttachIcon()
  const viMode = useViMode()
  const [viModeNow, setViModeNow] = useState<ViMode>("INSERT")
  // The mascot toggle leads this header, so the shell drops its floating one.
  useClaimHeader()
  useDraftLifecycle({ drafts, autosave })

  // An empty draft has nothing to lose, so the registry removes it with no confirm.
  const draftMenu = useDraftMenu({
    kind: "design-draft",
    id: autosave.currentId(),
    name: label,
    empty: !autosave.hasContent(),
    deleteNow: autosave.remove,
    onRemoved: () => navigate("/epics"),
  })
  const renameFocus = () => slugInput.current?.focus()
  // The Chord host calls these through the registry, so it always sees the latest closures.
  const formRef = useRef<HTMLFormElement | null>(null)
  const putFocus = () =>
    formRef.current
      ?.querySelector<HTMLElement>("textarea[name='design-idea'], [contenteditable='true']")
      ?.focus()
  // The menu that started New design returns focus to its trigger a moment later, so for a short
  // while focus that lands outside the form goes back to the Prompt until the person acts.
  const stopHold = useRef<() => void>(() => {})
  const focusPrompt = () => {
    stopHold.current()
    putFocus()
    const back = (e: FocusEvent) => {
      if (!formRef.current?.contains(e.target as Node)) putFocus()
    }
    const stop = () => {
      clearTimeout(timer)
      document.removeEventListener("focusin", back)
      document.removeEventListener("pointerdown", stop, true)
      document.removeEventListener("keydown", stop, true)
    }
    const timer = setTimeout(stop, 2000)
    document.addEventListener("focusin", back)
    document.addEventListener("pointerdown", stop, true)
    document.addEventListener("keydown", stop, true)
    stopHold.current = stop
  }
  const hasContent = () => autosave.hasContent()
  const history = useDraftHistory({
    pick: (entry) =>
      autosave.pickHistory((revision) =>
        pickHistory({ entry_id: entry.id, draft_id: autosave.currentId(), revision }),
      ),
    focus: focusPrompt,
  })
  const actions = useLatest({
    deleteNow: autosave.remove,
    rename: renameFocus,
    focusPrompt,
    hasContent,
  })
  useEffect(
    () =>
      registerDraftPage({
        deleteNow: () => actions.current.deleteNow(),
        rename: () => actions.current.rename(),
        isEmpty: () => !actions.current.hasContent(),
        focusPrompt: () => actions.current.focusPrompt(),
      }),
    [],
  )
  // A page opened by New design asks for the Prompt's focus; a click or a bookmark does not.
  const { key: locationKey, state: locationState } = useLocation()
  const focusWanted = (locationState as { focusPrompt?: boolean } | null)?.focusPrompt === true
  // A new navigation entry asks again, even for the same draft.
  useOnChange(
    [locationKey, focusWanted],
    () => {
      if (focusWanted) actions.current.focusPrompt()
      return () => stopHold.current()
    },
    { immediate: true },
  )

  const { blocked, reason } = startBlocker(draft, imgs)
  const launch = draft.launch ?? defaultLaunch
  const projectHarness = useDefaultHarness(draft.project, fetchDefaults)
  const gate = useClaudeGate(launch.harness || projectHarness)
  const { trees } = useTrees()
  const defaults = useLaunchDefaults(
    launch.harness === "codex" || (!launch.harness && projectHarness === "codex")
      ? "codex"
      : "claude",
  )
  const submit = (e: FormEvent) => {
    e.preventDefault()
    // Start uses aria-disabled, so Enter in the slug field still submits the form.
    if (pending || blocked || banner || gate) return
    const slug = draft.slug.trim()
    const startOptions = hasLaunchOverrides(launch) ? launch : undefined
    run(
      () =>
        autosave.start((draft_id) =>
          open({
            epic: slug,
            new_design: true,
            idea: draft.idea,
            project: draft.project,
            draft_id,
            ...startOptions,
          }),
        ),
      {
        onDone: (res) => {
          // With start_error the map exists though no session started; the Design page offers the retry.
          const address = `${draft.project}:${slug}`
          // The Design page replaces the draft, so Back goes to the page before it.
          navigate(designHref(address).slice(1), {
            replace: true,
            state: {
              startFailure: res.start_error,
              // This answer holds the refusal's text in start_error, not in message.
              startRefused: isCodexV1(res) ? codexRefusal(res, res.start_error) : undefined,
              ...(startOptions && res.start_error && { startOptions }),
            },
          })
          shell?.closeSliding()
        },
      },
    )
  }

  const slugError = slugProblem(draft.slug)

  return (
    <DetailPage fill title={{ kind: "Design draft", name: label }}>
      <Box
        as="form"
        ref={formRef}
        onSubmit={submit}
        flex="1"
        minH="0"
        display="flex"
        flexDirection="column"
        overflow="hidden"
      >
        <DraftHeader
          label={label}
          project={draft.project}
          projects={projects}
          slug={draft.slug}
          slugError={slugError}
          slugInput={slugInput}
          status={status}
          menu={draftMenu.menu}
          mark={draftMenu.mark}
          onRename={renameFocus}
          onHistory={history.show}
          onPickProject={pickProject}
          onSlug={(slug) => patch({ slug })}
        />
        {slugError && (
          <Text role="alert" fontSize="sm" color="tone.waiting.fg" pt="2" flexShrink="0">
            {slugError}
          </Text>
        )}
        {moved && (
          <Text fontSize="sm" color="text.dim" pt="2" flexShrink="0">
            {movedFrom} no longer exists; moved to {draft.project}
          </Text>
        )}
        <HistoryNotices notices={history.notices} />
        {banner && <DraftBanner actions={bannerActions} />}
        {history.open && (
          <HistoryHost
            list="design-drafts"
            pending={imgs.uploading > 0}
            listHistory={listHistory}
            onRestore={history.restore}
            onClose={history.hide}
          />
        )}
        {viMode ? (
          <Box
            flex="1"
            minH="0"
            mx="0"
            my="3"
            display="flex"
            flexDirection="column"
            gap="1"
            onPaste={(e) => {
              const files = imageFiles(e.clipboardData?.files)
              if (files.length === 0) return
              e.preventDefault()
              void imgs.addFiles(files)
            }}
          >
            <Suspense fallback={<Spinner />}>
              <CodeEditor
                label="Prompt"
                value={draft.idea}
                onChange={(idea) => patch({ idea })}
                placeholder={PLACEHOLDER}
                selection={{ start: draft.idea.length, end: draft.idea.length }}
                viMode
                onModeChange={setViModeNow}
                autoFocus={focusWanted}
              />
            </Suspense>
            <ModeText mode={viModeNow} />
          </Box>
        ) : (
          <TextBox
            kind="prose"
            look="bare"
            page
            label="Prompt"
            hideLabel
            name="design-idea"
            flex="1"
            minH="0"
            mx="0"
            my="3"
            resize="none"
            placeholder={PLACEHOLDER}
            value={draft.idea}
            onChange={(e) => patch({ idea: e.currentTarget.value })}
            onPaste={(e) => {
              const files = imageFiles(e.clipboardData?.files)
              if (files.length === 0) return
              e.preventDefault()
              void imgs.addFiles(files)
            }}
          />
        )}
        <input
          ref={fileInput}
          type="file"
          accept="image/*"
          multiple
          hidden
          data-testid="image-input"
          onChange={(e) => {
            void imgs.addFiles(imageFiles(e.target.files))
            e.target.value = ""
          }}
        />
        <Box flexShrink="0">
          <DraftImages state={imgs} />
        </Box>
        <Flex justify="end" flexShrink="0">
          <DraftLaunchPicker
            label="Design settings"
            settings={launch}
            projectHarness={projectHarness}
            tree={trees.find((tree) => tree.project === draft.project)}
            defaults={defaults}
            tier="strongest"
            onChange={(edit) => patch({ launch: { ...launch, ...edit } })}
          />
        </Flex>
        <DraftFooter
          canAttach={attachIcon}
          startReason={reason}
          startDisabled={pending || blocked || !!banner || !!gate}
          note={gate && <ClaudeGateNote gate={gate} />}
          pending={pending}
          onAttach={() => fileInput.current?.click()}
          attachRef={attachButton}
          onRemove={draftMenu.remove}
        />
      </Box>
    </DetailPage>
  )
}
