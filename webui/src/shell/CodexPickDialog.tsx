import { chakra, Text } from "@chakra-ui/react"
import { useMemo, useState, type FormEvent } from "react"
import { CodexRoleWorker, type SessionResult } from "../generated/server"
import { modelShortName } from "../modelName"
import { EFFORTS } from "../agents/tierOptions"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import { refusalText, useWrite } from "../useWrite"
import { ModelPopover } from "../page/shell/ModelPopover"
import { buildPickerList, effortFor } from "./modelPickerList"
import { useModels } from "./useModels"
import {
  closeModelPicker,
  codexRefusal,
  isCodexV1,
  type CodexPick,
  type CodexRefusal,
  type FetchModels,
} from "./modelPickerOpen"

/** What the stepper shows before a model is picked; the pick's own default replaces it. */
const DEFAULT_EFFORT = "medium"

/**
 * The dialog for a Design start or resume the server refused on a Codex v1 model. It has no button to
 * anchor to, so it is centered. Cancel, Escape and the backdrop answer the refused action with its
 * refusal (closeModelPicker settles it); "Use model" retries with the pick.
 */
export function CodexPickDialog({
  pick,
  fetchModels,
  renderWorker,
}: {
  pick: CodexPick
  fetchModels: FetchModels
  /** A retry refused for the worker model shows that dialog instead. */
  renderWorker: (refused: CodexRefusal) => React.ReactNode
}) {
  const models = useModels("", fetchModels)
  // A pick has no session, so no row is the current one.
  const list = useMemo(
    () =>
      buildPickerList(
        models
          ? { ...models, models: models.models.map((m) => ({ ...m, current: false })) }
          : undefined,
        { harness: "codex" },
      ),
    [models],
  )
  const [choice, setChoice] = useState<string>()
  // Set only by the person: a pick's shown default is not sent, the server applies the same one.
  const [wantedEffort, setWantedEffort] = useState<string>()
  const { run, pending, refusal } = useWrite<SessionResult>({ toastRefusal: false })

  const { model: refusedModel } = pick.refused
  const picked = list.rows.find((r) => r.id === choice)
  const effort = picked
    ? effortFor(picked, wantedEffort ?? (picked.defaultEffort || DEFAULT_EFFORT), "codex")
    : (wantedEffort ?? DEFAULT_EFFORT)
  const isRefused = !!picked && refusedModel !== "" && picked.id === refusedModel
  const canUse = !!picked && !isRefused && !pending

  // The refusal that opened the dialog shows until a newer answer.
  const v1 = refusal ? (isCodexV1(refusal) ? codexRefusal(refusal) : undefined) : pick.refused
  if (v1?.role === CodexRoleWorker) return renderWorker(v1)
  const shownRefusal = refusal ?? pick.refused

  const submit = (e?: FormEvent) => {
    e?.preventDefault()
    if (!canUse || !picked) return
    const chosen = { model: picked.id, ...(effort && wantedEffort ? { effort } : {}) }
    void run(() => pick.retry(chosen), {
      onDone: (res) => {
        pick.settle(res)
        closeModelPicker()
      },
    })
  }

  const reason = !picked
    ? "Pick a model"
    : isRefused
      ? `Pick a model other than ${modelShortName(refusedModel, "codex")}`
      : null

  return (
    <Modal
      label="Choose model"
      onClose={closeModelPicker}
      backdrop={
        {
          "data-mock-part": "codex-dialog",
          bg: "rgba(0, 0, 0, 0.48)",
          p: "0",
          fontSize: "sm",
          color: "text.dim",
        } as object
      }
      bg="transparent"
      borderWidth="0"
      p="0"
      w="full"
      maxW="340px"
    >
      <chakra.div position="relative" display="flex" flexDirection="column" minH="0">
        <chakra.form
          onSubmit={submit}
          display="flex"
          flexDirection="column"
          minH="0"
          bg="surface.raised"
          color="text"
          borderWidth="1px"
          borderColor="border"
          borderRadius="box"
          boxShadow="lg"
          overflow="hidden"
        >
          <ModelPopover
            insideDialog
            list={list}
            focusFilter={false}
            noModelEfforts={EFFORTS.codex}
            selectedId={picked?.id ?? null}
            effort={effort}
            effortFor={(row, w) => effortFor(row, w, "codex")}
            onApply={(p) => p !== "top" && setChoice(p.id)}
            onEffort={setWantedEffort}
            unavailable={!models}
            footer={
              <chakra.div data-mock-part="switch-bar" borderTopWidth="1px" borderColor="hairline">
                <chakra.div
                  display="flex"
                  alignItems="center"
                  justifyContent="flex-end"
                  gap="2"
                  px="3"
                  py="2.5"
                >
                  <Button type="button" size="sm" emphasis="secondary" onClick={closeModelPicker}>
                    Cancel
                  </Button>
                  <Button type="submit" size="sm" tone="running" disabled={!canUse}>
                    Use model
                  </Button>
                </chakra.div>
                {reason && (
                  <Text
                    data-mock-part="disabled-reason"
                    fontSize="xs"
                    color="text.dim"
                    textAlign="right"
                    px="3"
                    pb="2.5"
                  >
                    {reason}
                  </Text>
                )}
              </chakra.div>
            }
          />
        </chakra.form>
        {/* Out of flow, so the card sits where the mock puts it. */}
        {shownRefusal && (
          <Text
            role="alert"
            position="absolute"
            top="100%"
            left="0"
            right="0"
            mt="2"
            px="2.5"
            py="2"
            borderRadius="control"
            fontSize="sm"
            color="tone.paused.fg"
            // The tone tint is see-through and the alert lies over the page, so it needs a solid base.
            bg="surface.raised"
            bgImage="linear-gradient({colors.tone.paused.bg}, {colors.tone.paused.bg})"
          >
            {refusalText(shownRefusal)}
          </Text>
        )}
      </chakra.div>
    </Modal>
  )
}
