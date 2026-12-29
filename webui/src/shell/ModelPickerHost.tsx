import { chakra, Popover, Portal, Text } from "@chakra-ui/react"
import { useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from "react"
import { ClaudeGateNote } from "../page/claude/ClaudeGateNote"
import { useClaudeGate } from "../claude/useClaudeGate"
import { useConnectionContext, useConnectionState } from "../connection"
import { currentConfirm, openConfirm } from "../actions/confirmRequest"
import { blockedNote, TOKEN_COST_WARNING } from "../page/design/modelSwitch"
import { postSwitchSession, stateToken } from "../design/open"
import { CodexRoleWorker, type SessionInfo, type SessionResult } from "../generated/server"
import { SETTINGS_HREF } from "../hrefs"
import { LatestModelBanner } from "./LatestModelBanner"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import { refusalText, useWrite } from "../useWrite"
import { CodexPickDialog } from "./CodexPickDialog"
import { ModelPopover } from "../page/shell/ModelPopover"
import { buildPickerList, effortFor } from "./modelPickerList"
import { useModels } from "./useModels"
import { holdScratchpadEscape } from "../scratchpad/mark"
import {
  closeModelPicker,
  codexRefusal,
  fetchCodexModels,
  fetchSessionModels,
  isCodexV1,
  useModelPickerRequest,
  type CodexRefusal,
  type FetchModels,
  type SwitchModel,
} from "./modelPickerOpen"

/** The gap between the popover and the header band, as in the mock. */
export const POPOVER_GUTTER = 8

/** Renders the model picker for the open request. */
export function ModelPickerHost() {
  const request = useModelPickerRequest()
  if (!request) return null
  const { fetchModels, switchModel } = request
  if (request.pick) {
    const { pick } = request
    return (
      <ReturnFocus to={pick.opener}>
        {/* A pick for a worker model cannot fix it, so there is nothing to list. */}
        {pick.refused.role === CodexRoleWorker ? (
          <WorkerModelDialog refused={pick.refused} />
        ) : (
          <CodexPickDialog
            pick={pick}
            fetchModels={fetchModels ?? fetchCodexModels}
            renderWorker={(refused) => <WorkerModelDialog refused={refused} />}
          />
        )}
      </ReturnFocus>
    )
  }
  const { session, refused } = request
  // The id keys the picker, so a new request starts from that chat's own model and effort.
  return (
    <SessionPicker
      key={session.id}
      opened={session}
      refused={refused}
      focusAfter={request.focusAfter}
      fetchModels={fetchModels ?? fetchSessionModels}
      switchModel={switchModel}
    />
  )
}

/** Focuses `to` once its children are gone. */
function ReturnFocus({ to, children }: { to: HTMLElement | null; children: ReactNode }) {
  useEffect(() => () => focusWhenEnabled(to), [to])
  return children
}

/** The refused action keeps its button disabled until the dialog's answer has settled it. */
function focusWhenEnabled(el: HTMLElement | null) {
  if (!el?.matches(":disabled")) return el?.focus()
  const observer = new MutationObserver(() => {
    if (el.matches(":disabled")) return
    observer.disconnect()
    // The person may have moved on while the action was still settling.
    if (document.activeElement === document.body) el.focus()
  })
  observer.observe(el, { attributeFilter: ["disabled"] })
}

/** A running chat's picker: a pick or an effort step only stages; Switch sends it. */
function SessionPicker({
  opened,
  refused,
  focusAfter: focusAfterSwitch,
  fetchModels,
  switchModel = postSwitchSession,
}: {
  opened: SessionInfo
  refused?: CodexRefusal
  focusAfter?: () => HTMLElement | null
  fetchModels: FetchModels
  switchModel?: SwitchModel
}) {
  const { snapshot } = useConnectionState(useConnectionContext())
  const session = snapshot?.sessions?.find((s) => s.id === opened.id) ?? opened
  const { harness } = session
  const models = useModels(session.id, fetchModels)
  const list = useMemo(
    () => buildPickerList(models ?? undefined, { harness, model: session.model }),
    [models, harness, session.model],
  )
  const [staged, setStaged] = useState<{ id: string; effort: string }>()
  const { run, pending, refusal } = useWrite<SessionResult>({ toastRefusal: false })
  const gate = useClaudeGate(harness)
  const note = gate ? null : blockedNote(session)
  const blocked = !!gate || note !== null

  const current = list.rows.find((r) => r.current)
  const id = staged?.id ?? current?.id ?? null
  const picked = list.rows.find((r) => r.id === id)
  const wanted = staged?.effort ?? session.effort ?? ""
  const effort = picked ? effortFor(picked, wanted, harness) : ""
  const changed =
    !!picked &&
    (picked.id !== current?.id || (picked.efforts.length > 0 && effort !== (session.effort ?? "")))
  const canSwitch = changed && !blocked && !pending
  const switched = useRef(false)
  const focusAfter = () => (switched.current ? (focusAfterSwitch?.() ?? null) : null)
  // A click in the confirm is outside the picker, and so is its Escape: the confirm answers those alone.
  const close = () => {
    if (!currentConfirm()) closeModelPicker()
  }

  const send = () => {
    if (!picked) return
    void run(
      () =>
        switchModel({
          id: session.id,
          state: stateToken(session),
          model: picked.id,
          ...(effort ? { effort } : {}),
        }),
      {
        onDone: () => {
          switched.current = true
          closeModelPicker()
        },
      },
    )
  }
  const submit = (e?: FormEvent) => {
    e?.preventDefault()
    if (!canSwitch || !picked) return
    if (!session.has_history) return send()
    // The Switch button anchors the confirm; the submit event's form holds it.
    const anchor = e?.currentTarget.querySelector<HTMLElement>("button[type=submit]")
    openConfirm({
      actionId: "switch-model",
      entityName: session.name ?? session.id,
      confirmLabel: "Switch model",
      dismissLabel: "Cancel",
      title: `Switch to ${picked.label}?`,
      body: { lines: [TOKEN_COST_WARNING] },
      surface: anchor ? { mode: "anchor", anchor } : { mode: "modal" },
      onConfirm: () => {
        send()
      },
    })
  }

  // The refusal that opened the picker shows until a newer answer.
  const shownRefusal = refusal ?? refused
  const v1 = refusal ? (isCodexV1(refusal) ? codexRefusal(refusal) : undefined) : refused
  if (v1?.role === CodexRoleWorker) return <WorkerModelDialog refused={v1} />

  const anchor = findModelButton(session.id)
  const body = (
    <>
      {note && (
        <Text
          role="status"
          mx="3.5"
          mt="2.5"
          px="2.5"
          py="2"
          borderRadius="control"
          fontSize="12.5px"
          color="tone.waiting.fg"
          bg="rgba(242, 184, 69, 0.12)"
        >
          {note}
        </Text>
      )}
      <ModelPopover
        insideDialog
        list={list}
        selectedId={id}
        effort={wanted}
        effortFor={(row, w) => effortFor(row, w, harness)}
        onApply={(pick, next) => pick !== "top" && setStaged({ id: pick.id, effort: next })}
        onEffort={(next) => id && setStaged({ id, effort: next })}
        onClose={close}
        applyFocus={focusAfter}
        unavailable={!models}
        disabled={blocked}
        banner={
          <LatestModelBanner
            session={session}
            disabled={blocked}
            onUse={(model, kept) => setStaged({ id: model, effort: kept })}
            onSettings={closeModelPicker}
          />
        }
        footer={
          <>
            {shownRefusal && (
              <Text
                role="alert"
                mx="3.5"
                mb="2.5"
                px="2.5"
                py="2"
                borderRadius="control"
                fontSize="sm"
                color="tone.paused.fg"
                bg="tone.paused.bg"
              >
                {refusalText(shownRefusal)}
              </Text>
            )}
            <chakra.div data-mock-part="switch-bar" borderTopWidth="1px" borderColor="hairline">
              <chakra.div
                display="flex"
                alignItems="center"
                justifyContent="flex-end"
                gap="2"
                px="3"
                py="2.5"
              >
                {gate && <ClaudeGateNote gate={gate} />}
                <Button type="button" size="sm" emphasis="secondary" onClick={closeModelPicker}>
                  {blocked ? "Close" : "Cancel"}
                </Button>
                <Button type="submit" size="sm" tone="running" disabled={!canSwitch}>
                  Switch
                </Button>
              </chakra.div>
              {!changed && !blocked && (
                <Text
                  data-mock-part="disabled-reason"
                  fontSize="xs"
                  color="text.dim"
                  textAlign="right"
                  px="3"
                  pb="2.5"
                >
                  Pick another model or effort
                </Text>
              )}
            </chakra.div>
          </>
        }
      />
    </>
  )
  return (
    <PickerShell
      anchor={anchor}
      title="Choose model"
      onSubmit={submit}
      body={body}
      finalFocus={() => focusAfter() ?? anchor}
    />
  )
}

/** The writer model is a Setting, so the person changes it there and then runs the action again. */
function WorkerModelDialog({ refused }: { refused: CodexRefusal }) {
  return (
    <Modal
      label="Codex worker model"
      onClose={closeModelPicker}
      bg="surface.raised"
      w="full"
      maxW="440px"
    >
      <Text fontWeight="600">Change the worker model</Text>
      <Text role="alert" fontSize="sm">
        {refused.model} is the Codex worker model. It is a v1 multi-agent model, which a Design
        cannot run on. Change it in Settings, then try again.
      </Text>
      <chakra.div display="flex" justifyContent="flex-end" alignItems="center" gap="3">
        <chakra.a
          href={`${SETTINGS_HREF}/s/models`}
          onClick={closeModelPicker}
          color="tone.running.fg"
          textDecoration="underline"
          fontSize="sm"
        >
          Open Settings
        </chakra.a>
        <Button type="button" emphasis="secondary" onClick={closeModelPicker}>
          Close
        </Button>
      </chakra.div>
    </Modal>
  )
}

/** A sheet without an anchor, a popover over the session's model button with one. */
function PickerShell({
  anchor,
  title,
  onSubmit,
  body,
  finalFocus,
}: {
  finalFocus?: () => HTMLElement | null
  anchor: HTMLElement | null
  title: string
  onSubmit: (e?: FormEvent) => void
  body: ReactNode
}) {
  if (!anchor) {
    return (
      <Modal
        label={title}
        onClose={closeModelPicker}
        bg="transparent"
        borderWidth="0"
        p="0"
        gap="2"
        w="full"
        maxW="320px"
      >
        <chakra.form
          data-mock-part="model-switcher-sheet"
          onSubmit={onSubmit}
          display="flex"
          flexDirection="column"
          minH="0"
          bg="surface.raised"
          borderWidth="1px"
          borderColor="border"
          borderRadius="box"
          overflow="hidden"
        >
          {body}
        </chakra.form>
      </Modal>
    )
  }
  return (
    <Popover.Root
      open
      onOpenChange={(e) => !e.open && closeModelPicker()}
      onEscapeKeyDown={holdScratchpadEscape}
      // A focus move (the composer takes focus when a switch settles) must not close it: the
      // person opened it a moment ago. A click or Escape still does.
      onFocusOutside={(e) => e.preventDefault()}
      positioning={{
        placement: "top-start",
        // A tall list must shrink to fit above the button, never flip down over the page.
        flip: false,
        gutter: POPOVER_GUTTER,
        fitViewport: true,
        overflowPadding: 8,
        // The popover sits above the whole header band, so the band stays visible.
        getAnchorRect: () =>
          (anchor.closest("[data-mock-part=session-header]") ?? anchor).getBoundingClientRect(),
      }}
      finalFocusEl={finalFocus ?? (() => anchor)}
    >
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            role="dialog"
            aria-label={title}
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="box"
            boxShadow="lg"
            color="text"
            w="min(300px, calc(100vw - 16px))"
            display="flex"
            flexDirection="column"
            p="0"
          >
            <chakra.form
              onSubmit={onSubmit}
              display="flex"
              flexDirection="column"
              minH="0"
              borderRadius="box"
              overflowY="auto"
            >
              {body}
            </chakra.form>
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  )
}

/** The header model button of one session, found by its id so another session's button never counts. */
const findModelButton = (sessionId: string) =>
  [...document.querySelectorAll<HTMLElement>("[data-model-button]")].find(
    (el) => el.dataset.modelButton === sessionId,
  ) ?? null
