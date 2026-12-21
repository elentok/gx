import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useState, type FormEvent, type ReactNode } from "react"
import { ComposerImages } from "../design/ComposerImages"
import { StartButton } from "../design/StartButton"
import type { ComposerImages as ComposerState } from "../design/useComposerImages"
import { useCompletion } from "../commands/useCompletion"
import type { FetchCommands, ProjectTarget } from "../commands/useCommandList"
import { DEFAULT_TIER, type TierId } from "../tiers"
import { useWide } from "../useWide"
import { useConnectionContext, useConnectionState } from "../connection"
import type { ProjectWorktrees } from "../generated/server"
import { BottomSheet } from "../ui/modal/BottomSheet"
import { useFocusFirstField } from "../ui/modal/useFocusFirstField"
import { refusalText, useWrite } from "../useWrite"
import { useShell } from "../shell/ShellContext"
import { TextBox } from "../ui/text-box/TextBox"
import { ComposerMenu } from "../design/ComposerMenu"
import { DraftLaunchPicker } from "../design/ChatDraftSettings"
import {
  fetchWorktrees,
  postCreateSession,
  type CreateSession,
  type FetchDefaultHarnesses,
  type FetchWorktrees,
} from "./newSession"
import { useDefaultHarness } from "./useDefaultHarness"
import { ClaudeGateNote } from "../claude/ClaudeGateNote"
import { useClaudeGate } from "../claude/useClaudeGate"
import { tierOptions, type Harness } from "./tierOptions"
import { trimmed, useNewSessionDraft, type NewSessionDraft } from "./useNewSessionDraft"
import { baseName, WorktreePicker, type Option } from "./WorktreePicker"
import { setLastProject, type DraftsClient } from "../design/drafts"
import { useDefaultProject } from "../workspaces/defaultProject"

const TRUNK_NAMES = ["main", "master"]

/** The First prompt textarea with the `/` menu. The list is read for the chosen worktree, or the project root when one is being created. */
function PromptField({
  value,
  onChange,
  target,
  fetcher,
  send,
  header,
}: {
  /** The Start pill, in the card's send slot. */
  send: ReactNode
  /** The header band: launch settings and the menu. */
  header: ReactNode
  value: string
  onChange: (text: string) => void
  target: ProjectTarget
  fetcher?: FetchCommands
}) {
  const wide = useWide()
  const c = useCompletion(
    {
      target,
      fetcher,
      sends: false,
      listMaxH: "250px",
      placement: wide ? "above" : "below",
    },
    value,
    false,
    onChange,
  )
  return (
    // The menu places itself from this parent.
    <Box
      role="group"
      aria-label="Composer"
      data-composer-card=""
      data-mock-part="composer"
      position="relative"
      flex="1"
      display="flex"
      flexDirection="column"
      minH="240px"
      borderRadius="16px"
      bg="surface.raised"
      boxShadow="inset 0 0 0 1px {colors.hairline}"
    >
      <ComposerImages state={NO_IMAGES} hideAttach fill send={send} header={header}>
        <TextBox
          kind="prose"
          name="first-prompt"
          label="First prompt"
          hideLabel
          look="bare"
          page={false}
          flex="1"
          minH="160px"
          resize="none"
          value={value}
          onChange={(e) => {
            c.bind(e.target)
            onChange(e.target.value)
          }}
          onSelect={(e) => c.bind(e.currentTarget)}
          onKeyDown={c.onKeyDown}
        />
      </ComposerImages>
      {c.menu}
    </Box>
  )
}

// The sheet cannot hold images yet: the create route takes none.
const NO_IMAGES: ComposerState = {
  images: [],
  readyIds: [],
  uploading: 0,
  failed: 0,
  blocking: false,
  hasContent: (t) => !!t.trim(),
  canSend: (t) => !!t.trim(),
  payload: {},
  error: "",
  addFiles: async () => undefined,
  retry: () => undefined,
  remove: () => undefined,
  hide: () => undefined,
  unhide: () => undefined,
  clear: () => undefined,
  replace: () => undefined,
  append: () => undefined,
}

/** The New session form: Project, one Worktree picker, Title and First prompt. The draft lives in localStorage until create or discard. */
export function NewSessionForm({
  drafts,
  fetchTrees = fetchWorktrees,
  fetchDefaults,
  create = postCreateSession,
  fetchCommands,
  onCreated,
  onClose,
}: {
  /** The shared last-project value, also written by New design; injected for tests. */
  drafts?: Pick<DraftsClient, "getLastProject" | "setLastProject">
  fetchTrees?: FetchWorktrees
  /** Reads the Default harness the picker starts on; a failed read leaves Claude. */
  fetchDefaults?: FetchDefaultHarnesses
  create?: CreateSession
  /** Replaces the command-list fetch, for tests. */
  fetchCommands?: FetchCommands
  /** Runs with the new session's id once the server accepted the create. */
  onCreated: (id: string) => void
  /** Closing keeps the draft. */
  onClose: () => void
}) {
  const [trees, setTrees] = useState<ProjectWorktrees[]>()
  const focusFirst = useFocusFirstField()
  const [loadError, setLoadError] = useState(false)
  const [tier, setTier] = useState<TierId>(DEFAULT_TIER)
  const [pickedHarness, setHarness] = useState<Harness>()
  const { draft, update, clear } = useNewSessionDraft()
  const { connected } = useConnectionState(useConnectionContext())
  const { run, pending, refusal, error } = useWrite()
  const workspace = useShell()?.workspace

  useEffect(() => {
    let live = true
    fetchTrees().then(
      (list) => live && setTrees(list),
      () => live && setLoadError(true),
    )
    return () => {
      live = false
    }
  }, [fetchTrees])

  const projects = trees?.map((p) => p.project) ?? []
  const fallback = useDefaultProject(projects, drafts)
  const project = projects.includes(draft.project) ? draft.project : fallback
  const defaultHarness = useDefaultHarness(project, fetchDefaults)
  const harness = pickedHarness ?? defaultHarness
  const gate = useClaudeGate(harness)
  const current = trees?.find((p) => p.project === project)
  const rows: Option[] = current
    ? [
        { key: "root", label: "Project root", path: current.root },
        ...current.worktrees.map((path) => ({ key: path, label: baseName(path), path })),
      ]
    : []
  // No saved choice: the trunk worktree (main or master), else the project root.
  const trunk = rows.find((r) => r.key !== "root" && TRUNK_NAMES.includes(r.label))
  const picked = rows.find((r) => r.path === draft.dir) ?? trunk ?? rows[0]

  const patch = (p: Partial<NewSessionDraft>) => update({ project, ...p })
  const pick = (o: Option) =>
    patch(o.create ? { create: o.create, dir: "" } : { create: "", dir: o.path })
  const tiers = tierOptions(current, harness)
  // The create route takes a tier, so the picker's model row is the tier: a model picks the tier that holds it.
  const pickLaunch = (p: { harness?: string; model?: string }) => {
    if (p.harness) {
      setHarness(p.harness as Harness)
      setTier(DEFAULT_TIER)
    } else if (p.model !== undefined) {
      const held = tiers.find((t) => t.id === tier)?.model === p.model
      setTier(held ? tier : (tiers.find((t) => t.model === p.model)?.id ?? DEFAULT_TIER))
    }
  }
  const discard = () => {
    clear()
    onClose()
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!picked || !connected || gate) return
    run(
      () =>
        create({
          project,
          ...(draft.create ? { worktree: draft.create } : { dir: picked.path }),
          name: trimmed(draft.name),
          prompt: trimmed(draft.prompt),
          tier,
          harness,
          ...(workspace ? { workspace } : {}),
        }),
      {
        onDone: (res) => {
          clear()
          const save = drafts?.setLastProject ?? setLastProject
          save(project).catch(() => {})
          onCreated(res.session!.id)
        },
      },
    )
  }

  const failure = refusal ? refusalText(refusal) : error
  return (
    <BottomSheet
      label="New chat"
      onClose={onClose}
      fillViewport
      topGap={28}
      desktop={{ borderRadius: "box", w: "460px" }}
      as="form"
      onSubmit={submit}
      bg="surface.raised"
      p="0"
      gap="0"
      overflow="hidden"
      handle={false}
    >
      <Box display="flex" alignItems="center" px="13px" pt="4.5" pb="1.5" flexShrink="0">
        <Box flex="1" minW="0">
          <Text as="h3" fontSize="18px" fontWeight="600">
            New chat
          </Text>
          <Text fontSize="12px" color="text.dim">
            Chat · {project || "…"} · Draft
          </Text>
        </Box>
        <chakra.button
          type="button"
          aria-label="Close"
          title="Close (keeps the draft)"
          onClick={onClose}
          color="text.dim"
          fontSize="xl"
          lineHeight="1"
          w="36px"
          h="36px"
          borderRadius="control"
          _hover={{ bg: "surface", color: "text" }}
        >
          ×
        </chakra.button>
      </Box>
      <Box
        flex="1"
        minH="0"
        overflowY="auto"
        px="13px"
        pt="2.5"
        pb="3"
        display="flex"
        flexDirection="column"
        gap="4.5"
      >
        {!trees ? (
          <Text color="text.muted">
            {loadError ? "Could not load the projects." : "Loading projects…"}
          </Text>
        ) : (
          <>
            <WorktreePicker
              kind="search"
              label="Project"
              hideLabel
              canCreate={false}
              rows={projects.map((p) => ({ key: p, label: p, path: "" }))}
              picked={{ key: project, label: project, path: "" }}
              onPick={(o) => patch({ project: o.key, dir: "", create: "" })}
            />
            <WorktreePicker
              kind="line"
              hideLabel
              rows={rows}
              picked={picked}
              creating={draft.create}
              onPick={pick}
            />
            <TextBox
              kind="line"
              name="chat-title"
              label="Title"
              hideLabel
              placeholder="Title (optional)"
              ref={focusFirst}
              value={draft.name}
              onChange={(e) => patch({ name: e.target.value })}
            />
            <PromptField
              fetcher={fetchCommands}
              header={
                <Box display="flex" alignItems="center" gap="1" minW="0">
                  <DraftLaunchPicker
                    band
                    noEffort
                    label="Chat settings"
                    settings={{
                      harness,
                      model:
                        tier === DEFAULT_TIER
                          ? ""
                          : (tiers.find((t) => t.id === tier)?.model ?? ""),
                      effort: "",
                    }}
                    tree={current}
                    defaults={{ model: "", effort: "" }}
                    tier={tier}
                    onChange={pickLaunch}
                  />
                  <Box flex="1" />
                  <ComposerMenu onCancel={discard} />
                </Box>
              }
              send={
                <StartButton
                  label="Start chat"
                  disabled={pending || !connected || !picked || !!gate}
                  pending={pending}
                />
              }
              value={draft.prompt}
              onChange={(prompt) => patch({ prompt })}
              target={{
                harness,
                project,
                dir: draft.create || !picked ? (current?.root ?? "") : picked.path,
              }}
            />
          </>
        )}
        {failure && (
          <Text role="alert" fontSize="sm" color="tone.deadlocked.fg">
            {failure}
          </Text>
        )}
      </Box>
      {gate && (
        <Box px="5" pt="1" pb="5" flexShrink="0">
          <ClaudeGateNote gate={gate} />
        </Box>
      )}
    </BottomSheet>
  )
}
