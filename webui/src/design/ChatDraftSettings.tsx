import { Box, chakra, Popover, Portal, Text } from "@chakra-ui/react"
import { Fragment, useEffect, useState } from "react"
import { Field } from "../agents/formField"
import { fetchWorktrees, type FetchWorktrees } from "../agents/newSession"
import { EFFORTS, HARNESSES, tierOptions, type Harness } from "../agents/tierOptions"
import { baseName, WorktreePicker, type Option } from "../agents/WorktreePicker"
import type { ProjectWorktrees } from "../generated/server"
import { useLatest } from "../hooks"
import { modelName } from "../modelName"
import { DEFAULT_TIER, type TierId } from "../tiers"
import { useIsTopLayer } from "../ui/modal/layers"
import { dropdownLook } from "../ui/text-box/look"
import { fetchLaunchDefaults, type FetchDefaults, type LaunchDefaults } from "./chatDraftDefaults"
import type { ChatSettings } from "./useChatDraftAutosave"

const TRUNK_NAMES = ["main", "master"]
type LaunchSettings = Pick<ChatSettings, "harness" | "model" | "effort">

export interface Trees {
  trees: ProjectWorktrees[]
  status: "loading" | "ready" | "failed"
}

/** The project list, empty until it arrives or if it fails. */
export function useTrees(fetchTrees: FetchWorktrees = fetchWorktrees): Trees {
  const [got, setGot] = useState<Trees>({ trees: [], status: "loading" })
  // The fetcher is fixed for the page's life.
  const latestFetch = useLatest(fetchTrees)
  useEffect(() => {
    let live = true
    latestFetch.current().then(
      (trees) => live && setGot({ trees, status: "ready" }),
      () => live && setGot({ trees: [], status: "failed" }),
    )
    return () => {
      live = false
    }
  }, [])
  return got
}

/** What the harness launches with when model and effort stay empty; empty until known. */
export function useLaunchDefaults(
  harness: Harness,
  fetcher: FetchDefaults = fetchLaunchDefaults,
): LaunchDefaults {
  const [got, setGot] = useState<{ harness: Harness } & LaunchDefaults>()
  // The fetcher is fixed for the page's life.
  const latestFetch = useLatest(fetcher)
  useEffect(() => {
    let live = true
    latestFetch.current(harness).then(
      (d) => live && setGot({ harness, ...d }),
      () => {},
    )
    return () => {
      live = false
    }
  }, [harness])
  // Another harness's defaults are never shown while this one loads.
  return got?.harness === harness ? got : { model: "", effort: "" }
}

/** The project and folder pickers: the same comboboxes as the New chat dialog, in one breadcrumb row. */
export function ChatDraftCrumb({
  settings,
  trees,
  onChange,
}: {
  settings: ChatSettings
  trees: ProjectWorktrees[]
  onChange: (patch: Partial<ChatSettings>) => void
}) {
  const current = trees.find((p) => p.project === settings.project)
  const trunk = current?.worktrees.find((w) => TRUNK_NAMES.includes(baseName(w)))
  const rows: Option[] = [
    { key: "source", label: "Source folder", path: current?.root ?? "source" },
    { key: "trunk", label: "Trunk checkout", path: trunk ?? "trunk" },
    // The root and the trunk are the two rows above; every other worktree is listed by its name.
    ...(current?.worktrees ?? [])
      .filter((w) => w !== trunk && w !== current?.root)
      .map((w) => ({ key: w, label: baseName(w), path: w })),
  ]
  const creating = settings.folder === "worktree" ? settings.worktree : ""
  const picked =
    settings.folder === "dir"
      ? rows.find((r) => r.path === settings.dir)
      : (rows.find((r) => r.key === settings.folder) ?? rows[0])
  return (
    <Box display="flex" alignItems="center" gap="2" pt="2" flexShrink="0">
      <Box flex="0 1 40%" minW="0">
        <WorktreePicker
          kind="search"
          label="Project"
          hideLabel
          canCreate={false}
          rows={trees.map((p) => ({ key: p.project, label: p.project, path: "" }))}
          picked={{ key: settings.project, label: settings.project, path: "" }}
          // A picked worktree belongs to the old project.
          onPick={(o) =>
            onChange(
              settings.folder === "dir" ? { project: o.key, folder: "source" } : { project: o.key },
            )
          }
        />
      </Box>
      <Text color="text.dim" fontSize="lg" aria-hidden>
        /
      </Text>
      <Box flex="1" minW="0">
        <WorktreePicker
          kind="line"
          label="Folder"
          hideLabel
          rows={rows}
          picked={picked}
          creating={creating}
          onPick={(o) =>
            onChange(
              o.create
                ? { folder: "worktree", worktree: o.create }
                : o.key === "source" || o.key === "trunk"
                  ? { folder: o.key }
                  : { folder: "dir", dir: o.path },
            )
          }
        />
      </Box>
    </Box>
  )
}

type Opt = { value: string; label: string }

/**
 * One row per label, in the order labels first appear. When the default and an explicit choice
 * have the same label, keep the selected value, or the first row if neither is selected.
 */
function uniqueByLabel(list: Opt[], selected: string): Opt[] {
  const kept = new Map<string, Opt>()
  for (const o of list) {
    const had = kept.get(o.label)
    if (!had || (o.value === selected && had.value !== selected)) kept.set(o.label, o)
  }
  return [...kept.values()]
}

type DraftLaunchPickerProps = {
  settings: LaunchSettings
  tree: ProjectWorktrees | undefined
  defaults: LaunchDefaults
  onChange: (patch: Partial<LaunchSettings>) => void
  label: string
  /** Omitted for Chat, which already stores its effective harness. */
  projectHarness?: Harness
  tier?: TierId
  /** Sits in a card's header band: a quiet button with no pill border. */
  band?: boolean
  /** The Design draft's band look: 14px text, a dimmed dot, a capitalised effort. */
  mockLook?: boolean
  /** The create route takes a tier, not an effort: the Effort row and its summary text are left out. */
  noEffort?: boolean
}

function launchChoices({
  settings,
  tree,
  defaults,
  onChange,
  projectHarness,
  tier = DEFAULT_TIER,
  noEffort,
}: DraftLaunchPickerProps) {
  const harness =
    settings.harness === "codex" || (!settings.harness && projectHarness === "codex")
      ? "codex"
      : "claude"
  const usingDefaultModel = settings.model === ""
  // An unset model launches on the default tier; the probe's default row only stands in when the project
  // configures no model for that tier.
  const tiers = tierOptions(tree, harness)
  const tierModel = tiers.find((t) => t.id === tier)?.model
  const defaultModel = tierModel || defaults.model
  const defaultModelLabel = defaultModel ? String(modelName(defaultModel, harness)) : "Model"
  // A tier the server gave no model is not offered: its id is not a model name.
  const candidates: Opt[] = [
    {
      value: "",
      label: projectHarness && defaultModel ? `Default (${defaultModelLabel})` : defaultModelLabel,
    },
    ...tiers.flatMap((t) =>
      t.model ? [{ value: t.model, label: String(modelName(t.model, harness)) }] : [],
    ),
  ]
  if (projectHarness && defaultModel && !candidates.some((m) => m.value === defaultModel)) {
    candidates.push({ value: defaultModel, label: defaultModelLabel })
  }
  // A pinned or older model the list does not offer still shows by its name.
  if (settings.model && !candidates.some((m) => m.value === settings.model))
    candidates.push({ value: settings.model, label: String(modelName(settings.model, harness)) })
  const models = uniqueByLabel(candidates, settings.model)
  // A draft without a model override launches with the tier's model and effort.
  // The probe's effort is for its default model. For Claude chats it can also
  // come from the CLI's global effort setting, which applies to model aliases.
  const tierEffort = tree?.tier_efforts?.[harness]?.[tier]
  const useProbeEffort =
    defaultModel === defaults.model || (!projectHarness && harness === "claude")
  const defaultEffort = usingDefaultModel
    ? tierEffort || (useProbeEffort ? defaults.effort : "")
    : ""
  const efforts = uniqueByLabel(
    [
      { value: "", label: defaultEffort || "Auto" },
      ...EFFORTS[harness].map((e) => ({ value: e, label: e })),
    ],
    settings.effort,
  )
  const harnesses: Opt[] = HARNESSES.map((h) => ({ value: h.id, label: h.label }))
  if (projectHarness) {
    const label = HARNESSES.find((h) => h.id === projectHarness)?.label
    harnesses.unshift({ value: "", label: `Project default (${label})` })
  }
  const labelOf = (list: Opt[], value: string) =>
    list.find((o) => o.value === value)?.label ?? value
  const all = [
    {
      label: "Harness",
      value: settings.harness,
      options: harnesses,
      disabled: false,
      onChange: (next: string) =>
        onChange(projectHarness ? { harness: next, model: "", effort: "" } : { harness: next }),
    },
    {
      label: "Model",
      value: settings.model,
      options: models,
      disabled: false,
      onChange: (model: string) =>
        onChange(projectHarness && !model ? { model, effort: "" } : { model }),
    },
    {
      label: "Effort",
      value: settings.effort,
      options: efforts,
      // An effort needs a model, so with none known there is nothing to pair it with.
      disabled: usingDefaultModel && !defaultModel,
      onChange: (effort: string) =>
        // The server refuses an effort with no model: pin the model that would have been used.
        onChange(effort && usingDefaultModel ? { effort, model: defaultModel } : { effort }),
    },
  ]
  const choices = noEffort ? all.filter((c) => c.label !== "Effort") : all
  // The pill's text: the model and effort in use, led by the harness only when it is not Claude.
  const parts = [
    ...(harness === "claude" ? [] : [labelOf(harnesses, harness)]),
    usingDefaultModel ? defaultModelLabel : labelOf(models, settings.model),
    ...(noEffort ? [] : [labelOf(efforts, settings.effort)]),
  ]
  return { choices, parts }
}

const capitalise = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/**
 * The harness, model and effort controls: one pill that opens a popover with all three. An unset model or effort shows what the chat will launch
 * with (`defaults`), or its plain name when the server could not say. Never "Default".
 */
export function DraftLaunchPicker(props: DraftLaunchPickerProps) {
  const { choices, parts } = launchChoices(props)
  // The band shows the effort capitalised, with a dimmed dot between the parts.
  const text = props.mockLook
    ? parts.map((p, i) => (i === parts.length - 1 && parts.length > 1 ? capitalise(p) : p))
    : parts
  const [open, setOpen] = useState(false)
  // A layer while open, so Escape closes this popover and not the sheet around it.
  useIsTopLayer(open)
  return (
    <Popover.Root
      open={open}
      onOpenChange={(e) => setOpen(e.open)}
      positioning={{ placement: props.band ? "bottom-start" : "top-end", gutter: 8 }}
      lazyMount
      unmountOnExit
    >
      <Popover.Trigger asChild>
        <chakra.button
          type="button"
          aria-label={props.label}
          display="flex"
          alignItems="center"
          gap="1.5"
          h="32px"
          px={props.band ? "2" : "2.5"}
          minW="0"
          maxW="100%"
          fontSize={props.mockLook ? "14px" : props.band ? "12px" : "13px"}
          color={props.band ? "text.dim" : "text"}
          flexShrink={props.band ? "1" : undefined}
          {...(props.band
            ? { borderRadius: "control", _hover: { bg: "surface" } }
            : {
                bg: "surface",
                borderWidth: "1px",
                borderColor: "hairline",
                borderRadius: "full",
              })}
        >
          <Text as="span" truncate>
            {text.map((p, i) => (
              <Fragment key={p}>
                {i > 0 &&
                  (props.mockLook ? (
                    <Text as="span" data-band-sep="" opacity="0.5">
                      {" · "}
                    </Text>
                  ) : (
                    " · "
                  ))}
                {p}
              </Fragment>
            ))}
          </Text>
          {!props.band && (
            <Text as="span" aria-hidden color="text.dim" fontSize="10px" flexShrink="0">
              ▾
            </Text>
          )}
        </chakra.button>
      </Popover.Trigger>
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            role="dialog"
            aria-label={props.label}
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="box"
            boxShadow="lg"
            color="text"
            w="min(320px, calc(100vw - 32px))"
            p="4"
            gap="3"
            css={{ "--popover-bg": "colors.surface.raised" }}
          >
            {choices.map((c) => (
              <Field key={c.label} label={c.label} caret>
                <chakra.select
                  aria-label={c.label}
                  value={c.value}
                  disabled={c.disabled}
                  onChange={(e) => c.onChange(e.target.value)}
                  {...dropdownLook}
                  h="40px"
                  appearance="none"
                  pr="8"
                >
                  {!c.options.some((o) => o.value === c.value) && (
                    <option value={c.value}>{c.value}</option>
                  )}
                  {c.options.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </chakra.select>
              </Field>
            ))}
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  )
}
