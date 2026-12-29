import { chakra, Text } from "@chakra-ui/react"
import { useMemo, useState } from "react"
import { tierOptions, type Harness } from "../../agents/tierOptions"
import type { ProjectWorktrees } from "../../generated/server"
import { modelShortName } from "../../modelName"
import { ModelPopover } from "../shell/ModelPopover"
import { fetchHarnessModels, type FetchHarnessModels } from "../../shell/modelPickerOpen"
import { buildPickerList, effortFor, resolveTierModel } from "../../shell/modelPickerList"
import { useModels } from "../../shell/useModels"
import { PickerAnchor } from "../../shell/PickerAnchor"
import { useDevice } from "../../useWide"
import { DEFAULT_TIER, TIERS, type TierId } from "../../tiers"
import type { LaunchDefaults } from "../../design/chatDraftDefaults"
import {
  effortPatch,
  harnessReset,
  tierLaunch,
  type LaunchSettings,
} from "../../design/launchState"

/** What kind of draft the picker is on. */
export type DraftPickerMode =
  | { kind: "chat" }
  /** `projectHarness` shows while the draft holds no harness; a chat stores its own. */
  | { kind: "design"; projectHarness: Harness; tier: TierId }
  /** The held tier shows as rows below Default. A model row or the harness resets it to the default tier. */
  | { kind: "new-session"; tier: TierId; onTier: (tier: TierId) => void }

/** A chat draft's model button and its shared picker: the model name only, with harness tabs inside. */
export function DraftModelPicker({
  settings,
  tree,
  defaults,
  onChange,
  mode,
  fetchModels = fetchHarnessModels,
}: {
  settings: LaunchSettings
  tree: ProjectWorktrees | undefined
  defaults: LaunchDefaults
  onChange: (patch: Partial<LaunchSettings>) => void
  mode: DraftPickerMode
  fetchModels?: FetchHarnessModels
}) {
  const projectHarness = mode.kind === "design" ? mode.projectHarness : undefined
  const tierPick = mode.kind === "new-session" ? mode : undefined
  const harness: Harness =
    settings.harness === "codex" || (!settings.harness && projectHarness === "codex")
      ? "codex"
      : "claude"
  const phone = useDevice() === "phone"
  const [open, setOpen] = useState(false)
  const models = useModels(harness, fetchModels, open)
  // New session takes the chat effort rule too.
  const tier = tierLaunch(tree, harness, defaults, {
    tier: mode.kind === "chat" ? undefined : mode.tier,
    chat: mode.kind !== "design",
  })
  // Names resolve against the list without the picked model, so a pinned alias keeps its row's name.
  const tierList = useMemo(
    () => buildPickerList(models ?? undefined, { harness, model: "" }),
    [models, harness],
  )
  // A pinned alias ("opus") reads as its list row; the stored value stays the alias.
  const pinnedId = resolveTierModel(tierList, settings.model, harness)
  const list = useMemo(
    () => buildPickerList(models ?? undefined, { harness, model: pinnedId }),
    [models, harness, pinnedId],
  )
  const topModel = resolveTierModel(list, tier.model, harness)
  // A held tier row stays the only checked row, even once an effort step pinned its model.
  const tierHeld = !!tierPick && tierPick.tier !== DEFAULT_TIER
  const shownId = pinnedId || topModel
  const tierRows = tierPick
    ? tierOptions(tree, harness)
        .filter((t) => t.id !== DEFAULT_TIER)
        .map((t) => {
          const m = resolveTierModel(tierList, t.model ?? "", harness)
          const name = m ? String(modelShortName(m, harness)) : ""
          const label = TIERS.find((x) => x.id === t.id)?.label ?? t.id
          return {
            id: t.id,
            label: name ? `${label} (${name})` : label,
            on: t.id === tierPick.tier,
          }
        })
    : undefined
  const text = shownId ? String(modelShortName(shownId, harness)) : "Model"
  return (
    <PickerAnchor
      open={open}
      onOpen={() => setOpen(true)}
      onClose={() => setOpen(false)}
      positioning={{ placement: "bottom-start", gutter: 8 }}
      contentProps={{
        w: "min(300px, calc(100vw - 32px))",
        // Uncapped, the New session list is too tall to open below its button on desktop; its rows scroll.
        maxH:
          tierPick && !phone ? "min(362px, var(--available-height))" : "var(--available-height)",
      }}
      trigger={
        <chakra.button
          type="button"
          aria-label={`Open model picker: ${text}`}
          data-testid="draft-model-button"
          display="flex"
          alignItems="center"
          h="32px"
          px="2"
          minW="0"
          maxW="100%"
          fontSize="12px"
          color="text.dim"
          flexShrink="1"
          borderRadius="control"
        >
          <Text as="span" truncate>
            {text}
          </Text>
        </chakra.button>
      }
    >
      <ModelPopover
        insideDialog
        list={list}
        tagCurrent={false}
        focusFilter
        unavailable={models === null}
        selectedId={tierHeld ? null : pinnedId || null}
        tiers={
          tierRows && {
            rows: tierRows,
            onPick: (id) => {
              tierPick?.onTier(id as TierId)
              onChange({ model: "", effort: "" })
              setOpen(false)
            },
          }
        }
        effort={{
          value: settings.effort || (settings.model && !tierHeld ? "" : tier.effort),
          forRow: (r, w) => effortFor(r, w, harness),
          onChange: (e) => onChange(effortPatch(settings, e, tier.model)),
          topId: topModel || undefined,
        }}
        topRow={{
          label: "Default",
          dim: topModel ? String(modelShortName(topModel, harness)) : undefined,
        }}
        harness={harness}
        onHarness={(h) => {
          tierPick?.onTier(DEFAULT_TIER)
          onChange(harnessReset(h))
        }}
        onApply={(pick) => {
          tierPick?.onTier(DEFAULT_TIER)
          onChange(pick === "top" ? { model: "", effort: "" } : { model: pick.id })
          setOpen(false)
        }}
      />
    </PickerAnchor>
  )
}
