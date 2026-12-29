import { Box, chakra, Text } from "@chakra-ui/react"
import { useRef, useState } from "react"
import { openConfirm } from "../actions/confirmRequest"
import { EFFORTS, type Harness } from "../agents/tierOptions"
import type { SettingChange, SettingsEntry } from "../generated/server"
import { PickerAnchor } from "../shell/PickerAnchor"
import { useModels } from "../shell/useModels"
import { modelShortName } from "../modelName"
import { ModelPopover, type TopRow } from "../page/shell/ModelPopover"
import { buildPickerList, effortFor, resolveTierModel } from "../shell/modelPickerList"
import { fetchHarnessModels } from "../shell/modelPickerOpen"
import { useWrite } from "../useWrite"
import { useDevice } from "../useWide"
import { modelKeyHarness } from "./aliasNote"
import { removeChange, setChange } from "./settingsApi"
import { writeErrorText, type WriteSetting } from "./SettingsRow"

// The registry lists the key without a tier first; the table reads weakest to strongest. A tier not named here sorts last.
const TIER_ORDER = ["light", "standard", "strongest", "judge"]

const capitalized = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
const unique = (values: (string | undefined)[]) => [
  ...new Set(values.filter((v): v is string => !!v)),
]

/** The key pattern a table row stands for: its keys' shared path with a wildcard last segment. */
const patternOf = (e: SettingsEntry) => `${e.path.slice(0, -1).join(".")}.*`

const textOf = (v: unknown) => (v === undefined || v === null ? "" : String(v))

/** What the entry holds itself: an unset key, and a judge model's inherited default, read as "". */
const ownValue = (e: SettingsEntry) => (e.set ? textOf(e.value) : "")

/**
 * One cell for a tier: the model key and the effort key, which stay independent settings. A click
 * opens the shared picker; every pick or step writes at once.
 */
function ModelCell({
  model,
  effort,
  project,
  onWrite,
}: {
  model: SettingsEntry
  effort?: SettingsEntry
  project: boolean
  onWrite: WriteSetting
}) {
  const phone = useDevice() === "phone"
  const write = useWrite({ toastRefusal: false })
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const harness: Harness = modelKeyHarness(model.key) === "codex" ? "codex" : "claude"
  const judgeModel = model.tier === "judge"

  const models = useModels(harness, fetchHarnessModels, open)

  const modelValue = ownValue(model)
  const effortValue = effort ? ownValue(effort) : ""
  const globalModel = project ? textOf(model.global_value) : ""
  const globalEffort = project && effort ? textOf(effort.global_value) : ""
  // A stored alias ("opus") reads and checks as its list row; the stored value stays the alias.
  const aliasList = buildPickerList(models ?? undefined, { harness, model: "" })
  const resolve = (id: string) => resolveTierModel(aliasList, id, harness)
  const short = (id: string) => String(modelShortName(resolve(id), harness))
  const pinnedId = resolve(modelValue)

  let modelText: string
  if (modelValue) modelText = short(modelValue)
  else if (judgeModel) modelText = "Worker model"
  else if (project) modelText = `Global: ${short(globalModel || textOf(model.default))}`
  else modelText = "Default"
  const faint = modelValue === ""
  // A global reset writes "": the file still holds the key, but the cell is back at the default.
  const holds = (e?: SettingsEntry) => !!e && ownValue(e) !== ""
  const set = holds(model) || holds(effort)

  const clear = (e: SettingsEntry): SettingChange =>
    project ? removeChange(e.key) : setChange(e.key, "")
  const run = (changes: SettingChange[], onDone?: () => void) =>
    void write.run(() => onWrite(changes), { onDone })
  const errors = [model, effort].flatMap((e) => {
    const text = e && writeErrorText(write, e.key).text
    return text ? [text] : []
  })

  const topRow: TopRow = judgeModel
    ? { label: "Worker model" }
    : project
      ? { label: `Use global (${short(globalModel || textOf(model.default))})` }
      : { label: "Default" }

  return (
    <Box
      as="td"
      data-cell={model.key}
      data-set={set ? "true" : undefined}
      verticalAlign="top"
      px={phone ? "1.5" : "3"}
      py="2"
      minW={phone ? "0" : "140px"}
    >
      <Box
        ref={box}
        display="flex"
        alignItems="center"
        gap="2"
        minH="36px"
        px={phone ? "2" : "3"}
        borderWidth="1px"
        borderLeftWidth={set ? "3px" : "1px"}
        borderColor={set ? "tone.running.fg" : "border"}
        borderRadius="control"
        bg="surface"
      >
        <PickerAnchor
          open={open}
          onOpen={() => setOpen(true)}
          onClose={() => setOpen(false)}
          // The table scrolls sideways, so the popover lives outside it, under the cell's box.
          positioning={{
            placement: "bottom-start",
            flip: false,
            gutter: 4,
            getAnchorRect: () => box.current?.getBoundingClientRect() ?? null,
          }}
          contentProps={{ maxH: "none" }}
          trigger={
            <chakra.button
              type="button"
              aria-label={`Open model picker: ${modelText}${effortValue ? ` · ${capitalized(effortValue)}` : ""}`}
              textAlign="left"
              flex="1"
              minW="0"
              fontFamily="mono"
              fontSize="13px"
            >
              <chakra.span
                fontStyle={faint ? "italic" : undefined}
                color={faint ? "text.dim" : "text"}
              >
                {modelText}
              </chakra.span>
              {effortValue && ` · ${capitalized(effortValue)}`}
            </chakra.button>
          }
        >
          <ModelPopover
            insideDialog
            list={buildPickerList(models ?? undefined, {
              harness,
              model: pinnedId,
            })}
            unavailable={!models}
            tagCurrent={false}
            selectedId={pinnedId || null}
            topRow={topRow}
            effort={{
              value: effortValue,
              forRow: (r, w) => effortFor(r, w, harness),
              onChange: (level) => effort && run([setChange(effort.key, level)]),
              noModelEfforts: EFFORTS[harness],
              emptyLabel:
                project && globalEffort ? `Global: ${capitalized(globalEffort)}` : undefined,
            }}
            onApply={(pick) => {
              setOpen(false)
              run([pick === "top" ? clear(model) : setChange(model.key, pick.id)])
            }}
            onUseText={(text, filter) =>
              openConfirm({
                actionId: "settings-use-model-text",
                entityName: model.key,
                confirmLabel: "Use it",
                dismissLabel: "Cancel",
                title: `Use "${text}"?`,
                body: { lines: [`"${text}" is not in the known model list.`] },
                surface: { mode: "anchor", anchor: filter },
                onConfirm: () => {
                  setOpen(false)
                  run([setChange(model.key, text)])
                  return undefined
                },
              })
            }
          />
        </PickerAnchor>
        {set && (
          <chakra.button
            type="button"
            aria-label={`Reset ${model.key}`}
            title={project ? "Use global value" : "Reset to default"}
            disabled={write.pending}
            color="tone.running.fg"
            onClick={() => run([model, effort].flatMap((e) => (e && holds(e) ? [clear(e)] : [])))}
          >
            ↺
          </chakra.button>
        )}
      </Box>
      {errors.map((text) => (
        <Text key={text} role="alert" fontSize="xs" color="tone.deadlocked.fg">
          {text}
        </Text>
      ))}
    </Box>
  )
}

/** One agent's entries as a grid: a row per tier with one joined model and effort cell. */
export function ModelsTable({
  entries,
  project,
  onWrite,
}: {
  entries: SettingsEntry[]
  project?: string
  onWrite: WriteSetting
}) {
  const phone = useDevice() === "phone"
  const tiers = unique(entries.map((e) => e.tier)).sort(
    (a, b) => TIER_ORDER.indexOf(a) - TIER_ORDER.indexOf(b),
  )
  return (
    <Box overflowX="auto">
      <chakra.table w="100%" borderCollapse="collapse">
        <thead>
          <tr>
            <th />
            <chakra.th
              textAlign="left"
              px={phone ? "2.5" : "3"}
              py="1.5"
              fontSize="11px"
              fontWeight="600"
              letterSpacing="0.06em"
              textTransform="uppercase"
              color="text.muted"
            >
              Model
            </chakra.th>
          </tr>
        </thead>
        <tbody>
          {tiers.map((tier) => {
            const row = entries.filter((e) => e.tier === tier)
            const model = row.find((x) => x.column === "model")
            return (
              <chakra.tr key={tier} borderTopWidth="1px" borderTopColor="hairline">
                <chakra.th
                  scope="row"
                  textAlign="left"
                  px={phone ? "2" : "3.5"}
                  py="2"
                  verticalAlign="top"
                >
                  <Text fontWeight="600">{capitalized(tier)}</Text>
                  {!phone && row[0] && (
                    <Text fontFamily="mono" fontSize="11px" fontWeight="400" color="text.dim">
                      {patternOf(row[0])}
                    </Text>
                  )}
                </chakra.th>
                {model ? (
                  <ModelCell
                    model={model}
                    effort={row.find((x) => x.column === "effort")}
                    project={project !== undefined}
                    onWrite={onWrite}
                  />
                ) : (
                  <td />
                )}
              </chakra.tr>
            )
          })}
        </tbody>
      </chakra.table>
    </Box>
  )
}
