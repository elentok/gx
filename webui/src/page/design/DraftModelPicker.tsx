import { chakra, Popover, Portal, Text } from "@chakra-ui/react"
import { useMemo, useState } from "react"
import { tierOptions, type Harness } from "../../agents/tierOptions"
import type { ProjectWorktrees } from "../../generated/server"
import { modelShortName } from "../../modelName"
import { ModelPopover } from "../shell/ModelPopover"
import { fetchHarnessModels, type FetchHarnessModels } from "../../shell/modelPickerOpen"
import { buildPickerList, effortFor, resolveTierModel } from "../../shell/modelPickerList"
import { useModels } from "../../shell/useModels"
import { holdScratchpadEscape } from "../../scratchpad/mark"
import { useIsTopLayer } from "../../ui/modal/layers"
import { useDevice } from "../../useWide"
import { DEFAULT_TIER, TIERS, type TierId } from "../../tiers"
import type { LaunchDefaults } from "../../design/chatDraftDefaults"
import {
  effortPatch,
  harnessReset,
  tierLaunch,
  type LaunchSettings,
} from "../../design/launchState"

/** A chat draft's model button and its shared picker: the model name only, with harness tabs inside. */
export function DraftModelPicker({
  settings,
  tree,
  defaults,
  onChange,
  projectHarness,
  tier: tierId,
  tierPick,
  fetchModels = fetchHarnessModels,
}: {
  settings: LaunchSettings
  tree: ProjectWorktrees | undefined
  defaults: LaunchDefaults
  onChange: (patch: Partial<LaunchSettings>) => void
  /** Design drafts: the harness shown while the draft holds none. Omitted for Chat, which stores its own. */
  projectHarness?: Harness
  tier?: TierId
  /** New session: the held tier, shown as rows below Default. A model row or the harness resets it to the default tier. */
  tierPick?: { tier: TierId; onTier: (tier: TierId) => void }
  fetchModels?: FetchHarnessModels
}) {
  const harness: Harness =
    settings.harness === "codex" || (!settings.harness && projectHarness === "codex")
      ? "codex"
      : "claude"
  const phone = useDevice() === "phone"
  const [open, setOpen] = useState(false)
  // A layer while open, so Escape closes this popover and not the sheet around it.
  useIsTopLayer(open)
  const models = useModels(harness, fetchModels, open)
  const heldTier = tierPick?.tier ?? tierId
  const tier = tierLaunch(tree, harness, defaults, { tier: heldTier, chat: !projectHarness })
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
    <Popover.Root
      open={open}
      onOpenChange={(e) => setOpen(e.open)}
      onEscapeKeyDown={holdScratchpadEscape}
      positioning={{ placement: "bottom-start", gutter: 8 }}
      lazyMount
      unmountOnExit
    >
      <Popover.Trigger asChild>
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
      </Popover.Trigger>
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="box"
            boxShadow="lg"
            color="text"
            w="min(300px, calc(100vw - 32px))"
            // Uncapped, the New session list is too tall to open below its button on desktop; its rows scroll.
            maxH={
              tierPick && !phone ? "min(362px, var(--available-height))" : "var(--available-height)"
            }
            p="0"
            css={{ "--popover-bg": "colors.surface.raised" }}
          >
            <ModelPopover
              list={list}
              tagCurrent={false}
              focusFilter
              unavailable={models === null}
              selectedId={tierHeld ? null : pinnedId || null}
              tierRows={tierRows}
              onTier={(id) => {
                tierPick?.onTier(id as TierId)
                onChange({ model: "", effort: "" })
                setOpen(false)
              }}
              effort={settings.effort || (settings.model && !tierHeld ? "" : tier.effort)}
              topRow={{
                label: "Default",
                dim: topModel ? String(modelShortName(topModel, harness)) : undefined,
              }}
              topId={topModel || undefined}
              effortFor={(r, w) => effortFor(r, w, harness)}
              harness={harness}
              onHarness={(h) => {
                tierPick?.onTier(DEFAULT_TIER)
                onChange(harnessReset(h))
              }}
              onEffort={(e) => onChange(effortPatch(settings, e, tier.model))}
              onApply={(pick) => {
                tierPick?.onTier(DEFAULT_TIER)
                onChange(pick === "top" ? { model: "", effort: "" } : { model: pick.id })
                setOpen(false)
              }}
            />
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  )
}
