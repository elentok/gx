import { Box, chakra, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useLayoutEffect, useRef, useState, type FormEvent } from "react"
import { useCompletion } from "../commands/useCompletion"
import type { CommandTarget, FetchCommands } from "../commands/useCommandList"
import { DEFAULT_TIER, type TierId } from "../tiers"
import { useWide } from "../useWide"
import { useConnectionContext, useConnectionState } from "../connection"
import type { ProjectWorktrees } from "../generated/server"
import { Button } from "../ui/button/Button"
import { BottomSheet } from "../ui/modal/BottomSheet"
import { useFocusFirstField } from "../ui/modal/useFocusFirstField"
import { refusalText, useWrite } from "../useWrite"
import { useShell } from "../shell/ShellContext"
import { dropdownLook } from "../ui/text-box/look"
import { TextBox } from "../ui/text-box/TextBox"
import { Field } from "./formField"
import {
  fetchDefaultHarnesses,
  fetchWorktrees,
  postCreateSession,
  type CreateSession,
  type DefaultHarnesses,
  type FetchDefaultHarnesses,
  type FetchWorktrees,
} from "./newSession"
import { HARNESSES, tierOptions, type Harness } from "./tierOptions"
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
  harness,
}: {
  harness: Harness
  value: string
  onChange: (text: string) => void
  target: CommandTarget
  fetcher?: FetchCommands
}) {
  const area = useRef<HTMLTextAreaElement>(null)
  const [cursor, setCursor] = useState(0)
  const pending = useRef<number | null>(null)
  const wide = useWide()
  const c = useCompletion(
    {
      target,
      harness,
      fetcher,
      sends: false,
      listMaxH: "250px",
      placement: wide ? "above" : "below",
    },
    value,
    cursor,
    false,
    (text, at) => {
      pending.current = at
      onChange(text)
      setCursor(at)
    },
  )
  useLayoutEffect(() => {
    if (pending.current == null) return
    const at = Math.min(pending.current, value.length)
    area.current?.setSelectionRange(at, at)
    pending.current = null
  }, [value])
  return (
    // The menu places itself from this parent.
    <Box position="relative">
      <TextBox
        kind="prose"
        name="first-prompt"
        label="First prompt"
        optional
        ref={area}
        minH="96px"
        resize="vertical"
        value={value}
        onChange={(e) => {
          setCursor(e.target.selectionStart)
          onChange(e.target.value)
        }}
        onSelect={(e) => setCursor(e.currentTarget.selectionStart)}
        onKeyDown={c.onKeyDown}
      />
      {c.menu}
    </Box>
  )
}

/** The New session form: Project, one Worktree picker, Title and First prompt. The draft lives in localStorage until create or discard. */
export function NewSessionForm({
  drafts,
  fetchTrees = fetchWorktrees,
  fetchDefaults = fetchDefaultHarnesses,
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
  const [defaults, setDefaults] = useState<DefaultHarnesses>()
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

  useEffect(() => {
    let live = true
    fetchDefaults().then(
      (d) => live && setDefaults(d),
      () => {},
    )
    return () => {
      live = false
    }
  }, [fetchDefaults])

  const projects = trees?.map((p) => p.project) ?? []
  const fallback = useDefaultProject(projects, drafts)
  const project = projects.includes(draft.project) ? draft.project : fallback
  // A picked harness wins; else the project's override, the global Default, then Claude.
  const defaultHarness =
    defaults?.projects?.find((p) => p.project === project)?.harness || defaults?.default
  const harness: Harness =
    pickedHarness ?? HARNESSES.find((h) => h.id === defaultHarness)?.id ?? "claude"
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
  const discard = () => {
    clear()
    onClose()
  }

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!picked || !connected) return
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
      desktop={{ borderRadius: "box", w: "460px" }}
      as="form"
      onSubmit={submit}
      bg="surface.raised"
      p="0"
      gap="0"
      overflow="hidden"
    >
      <Box display="flex" alignItems="center" px="5" pt="4.5" pb="1.5" flexShrink="0">
        <Text
          as="h3"
          flex="1"
          fontFamily="condensed"
          fontSize="24px"
          fontWeight="600"
          textTransform="uppercase"
          letterSpacing="0.02em"
        >
          New chat
        </Text>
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
        px="5"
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
              canCreate={false}
              rows={projects.map((p) => ({ key: p, label: p, path: "" }))}
              picked={{ key: project, label: project, path: "" }}
              onPick={(o) => patch({ project: o.key, dir: "", create: "" })}
            />
            <WorktreePicker
              kind="line"
              rows={rows}
              picked={picked}
              creating={draft.create}
              onPick={pick}
            />
            <TextBox
              kind="line"
              name="chat-title"
              label="Title"
              optional
              placeholder="Title"
              ref={focusFirst}
              value={draft.name}
              onChange={(e) => patch({ name: e.target.value })}
              hint={
                draft.create
                  ? `Left blank, the chat is named ${draft.create}.`
                  : "Left blank, gx names the chat."
              }
            />
            <Field label="Harness" caret>
              <chakra.select
                aria-label="Harness"
                value={harness}
                onChange={(e) => setHarness(e.target.value as Harness)}
                {...dropdownLook}
                h="40px"
                appearance="none"
                pr="8"
              >
                {HARNESSES.map((h) => (
                  <option key={h.id} value={h.id}>
                    {h.label}
                  </option>
                ))}
              </chakra.select>
            </Field>
            <Field label="Tier" caret>
              <chakra.select
                aria-label="Tier"
                value={tier}
                onChange={(e) => setTier(e.target.value as TierId)}
                {...dropdownLook}
                h="40px"
                appearance="none"
                pr="8"
              >
                {tierOptions(current, harness).map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.label}
                  </option>
                ))}
              </chakra.select>
            </Field>
            <PromptField
              fetcher={fetchCommands}
              harness={harness}
              value={draft.prompt}
              onChange={(prompt) => patch({ prompt })}
              target={{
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
      <Box
        display="flex"
        alignItems="center"
        justifyContent="flex-end"
        gap="2.5"
        px="5"
        pt="1"
        pb="5"
        flexShrink="0"
      >
        <Button type="button" emphasis="ghost" tone="muted" onClick={discard}>
          Cancel
        </Button>
        <Button type="submit" disabled={pending || !connected || !picked}>
          {pending && <Spinner size="sm" />}
          Create chat
        </Button>
      </Box>
    </BottomSheet>
  )
}
