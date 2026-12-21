import { chakra, Kbd, Popover, Portal, Text } from "@chakra-ui/react"
import { useMemo, useState, type FormEvent, type KeyboardEvent, type ReactNode } from "react"
import { ClaudeGateNote } from "../claude/ClaudeGateNote"
import { useClaudeGate } from "../claude/useClaudeGate"
import { useConnectionContext, useConnectionState } from "../connection"
import { useOnChange } from "../hooks"
import { blockedNote, TokenCostWarning } from "../design/modelSwitch"
import { postSwitchSession, stateToken } from "../design/open"
import {
  CodexRoleWorker,
  type SessionInfo,
  type SessionModelsResponse,
  type SessionResult,
} from "../generated/server"
import { SETTINGS_HREF } from "../hrefs"
import { modelName } from "../modelName"
import { Button } from "../ui/button/Button"
import { Modal } from "../ui/modal/Modal"
import { useFocusFirstField } from "../ui/modal/useFocusFirstField"
import { TextBox } from "../ui/text-box/TextBox"
import { refusalText, useWrite } from "../useWrite"
import { buildGroups, effortFor, filterGroups } from "./modelPickerList"
import {
  closeModelPicker,
  codexRefusal,
  fetchCodexModels,
  fetchSessionModels,
  isCodexV1,
  useModelPickerRequest,
  type CodexPick,
  type CodexRefusal,
  type FetchModels,
  type SwitchModel,
} from "./modelPickerOpen"

/** How long to wait before asking again while the server still reads the list in the background. */
const REFRESH_MS = 1500

/**
 * The popover sits about 10px above the header band, as in the mock. The positioner adds the arrow's
 * 6px height to the gutter, so the gutter is the gap minus that.
 */
export const POPOVER_GUTTER = 4

const KEY_HINTS = [
  ["↑↓", "model"],
  ["←→", "effort"],
  ["↵", "switch"],
  ["esc", "close"],
] as const

/** Renders the model picker for the open request. */
export function ModelPickerHost() {
  const request = useModelPickerRequest()
  if (!request) return null
  const { fetchModels, switchModel } = request
  if (request.pick) {
    const { pick } = request
    // A pick for a worker model cannot fix it, so there is nothing to list.
    if (pick.refused.role === CodexRoleWorker) return <WorkerModelDialog refused={pick.refused} />
    return (
      <ModelPicker
        key="pick"
        harness="codex"
        pick={pick}
        fetchModels={fetchModels ?? fetchCodexModels}
        switchModel={switchModel}
      />
    )
  }
  const { session, refused } = request
  // The id keys the dialog, so a new request starts from that chat's own model and effort.
  return (
    <ModelPicker
      key={session.id}
      harness={session.harness}
      opened={session}
      refused={refused}
      fetchModels={fetchModels ?? fetchSessionModels}
      switchModel={switchModel}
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

function useModels(sessionId: string, fetchModels: FetchModels) {
  const [models, setModels] = useState<SessionModelsResponse | null>(null)
  const [refreshNo, setRefreshNo] = useState(0)
  // A bump of refreshNo is the re-read trigger.
  useOnChange(
    [sessionId, fetchModels, refreshNo],
    () => {
      let live = true
      let timer: ReturnType<typeof setTimeout> | undefined
      void fetchModels(sessionId).then((res) => {
        if (!live) return
        // A failed read keeps the answer already shown.
        if (res) setModels(res)
        if (res?.refreshing) timer = setTimeout(() => setRefreshNo((n) => n + 1), REFRESH_MS)
      })
      return () => {
        live = false
        clearTimeout(timer)
      }
    },
    { immediate: true },
  )
  return models
}

/** The one-click switch to the session's latest model, with the effort it keeps. */
function LatestSwitch({
  session,
  harness,
  blocked,
  pending,
  run,
  switchModel,
}: {
  session: SessionInfo
  harness: SessionInfo["harness"]
  blocked: boolean
  pending: boolean
  run: ReturnType<typeof useWrite<SessionResult>>["run"]
  switchModel: SwitchModel
}) {
  const latest = session.latest_model ?? ""
  const kept = session.latest_effort ?? ""
  const latestNote = !kept
    ? "Uses the model's default effort."
    : kept === (session.effort ?? "")
      ? `Keeps effort ${kept}. Only this session changes.`
      : `Changes effort to ${kept}. Only this session changes.`
  const switchLatest = () => {
    if (!latest || blocked || pending) return
    void run(
      () =>
        switchModel({
          id: session.id,
          state: stateToken(session),
          model: latest,
          ...(kept ? { effort: kept } : {}),
        }),
      { onDone: closeModelPicker },
    )
  }
  return (
    <chakra.div mx="3.5" mt="2.5" display="flex" flexDirection="column" gap="1.5" fontSize="xs">
      <Button
        type="button"
        tone="running"
        h="34px"
        disabled={blocked || pending}
        onClick={switchLatest}
      >
        Switch to {modelName(latest, harness)}
      </Button>
      {!blocked && (
        <Text color="text.dim" data-testid="latest-note">
          {latestNote}
        </Text>
      )}
      {!!session.latest_tiers?.length && (
        <Text color="text.dim" data-testid="tiers-note">
          Settings use {modelName(session.model ?? "", harness)} for the{" "}
          {session.latest_tiers.join(", ")} tier
          {session.latest_tiers.length > 1 ? "s" : ""}.{" "}
          <chakra.a
            href={`${SETTINGS_HREF}/s/models`}
            onClick={closeModelPicker}
            color="tone.running.fg"
            textDecoration="underline"
          >
            Open Models settings
          </chakra.a>
          . This switch does not change Settings.
        </Text>
      )}
    </chakra.div>
  )
}

function HarnessRow({ harness }: { harness: SessionInfo["harness"] }) {
  return (
    <chakra.div
      display="flex"
      justifyContent="space-between"
      px="3.5"
      pb="2.5"
      fontSize="xs"
      color="text.dim"
      data-testid="harness-row"
    >
      <span>Harness</span>
      <span>{harness === "codex" ? "Codex" : "Claude Code"}</span>
    </chakra.div>
  )
}

function CurrentCheck() {
  return (
    <svg
      aria-hidden
      data-testid="current-check"
      width="14"
      height="14"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
    >
      <path d="M3 8.5l3.5 3.5L13 4.5" />
    </svg>
  )
}

/** A pick has no session: only the harness decides the list and the effort rules. */
type PickerTarget =
  | { opened: SessionInfo; pick?: undefined; refused?: CodexRefusal }
  | { opened?: undefined; pick: CodexPick; refused?: undefined }

function ModelPicker({
  harness,
  fetchModels,
  switchModel = postSwitchSession,
  ...props
}: PickerTarget & {
  harness: SessionInfo["harness"]
  fetchModels: FetchModels
  switchModel?: SwitchModel
}) {
  const { snapshot } = useConnectionState(useConnectionContext())
  const target = props.pick
    ? { pick: props.pick, session: undefined }
    : {
        pick: undefined,
        session: snapshot?.sessions?.find((s) => s.id === props.opened.id) ?? props.opened,
      }
  const { pick, session } = target
  const models = useModels(session?.id ?? "", fetchModels)
  const [query, setQuery] = useState("")
  const [choice, setChoice] = useState<string>()
  const [wantedEffort, setWantedEffort] = useState(session?.effort)
  const { run, pending, refusal } = useWrite<SessionResult>({ toastRefusal: false })
  const focusFirst = useFocusFirstField()

  const model = session?.model
  const groups = useMemo(
    () => buildGroups(models ?? undefined, { harness, model }),
    [models, harness, model],
  )
  const shown = useMemo(() => filterGroups(groups, query), [groups, query])
  const flat = shown.flatMap((g) => g.rows)
  const current = groups.flatMap((g) => g.rows).find((r) => r.current)
  // The choice survives a later list answer and a filter; it falls to the first match only when
  // the filter hides it.
  const selected = flat.find((r) => r.id === (choice ?? current?.id)) ?? flat[0]
  // A pick has no session effort, so it starts on the model's own default.
  const startEffort = pick ? (selected?.defaultEffort ?? selected?.efforts[0]) : undefined
  const effort = selected ? effortFor(selected, wantedEffort ?? startEffort, harness) : ""
  const gate = useClaudeGate(harness)
  // The login note, in the footer, replaces the session's own reason.
  const note = gate || !session ? null : blockedNote(session)
  const blocked = !!gate || note !== null
  const changed =
    !!selected &&
    (selected.id !== current?.id ||
      (selected.efforts.length > 0 && effort !== (session?.effort ?? "")))
  const canSwitch = changed && !blocked && !pending
  // The refusal that opened the picker shows until a newer answer.
  const opening = props.pick ? props.pick.refused : props.refused
  const shownRefusal = refusal ?? opening
  // An opening refusal is a v1 one by its type; a server answer says so in its reason.
  const v1 = refusal ? (isCodexV1(refusal) ? codexRefusal(refusal) : undefined) : opening

  const submit = (e?: FormEvent) => {
    e?.preventDefault()
    if (!canSwitch || !selected) return
    // A pick's shown default is not sent: the server applies the same default itself.
    const sendEffort = effort && (wantedEffort || !pick)
    const chosen = { model: selected.id, ...(sendEffort ? { effort } : {}) }
    void run(
      () =>
        target.pick
          ? target.pick.retry(chosen)
          : switchModel({
              id: target.session.id,
              state: stateToken(target.session),
              ...chosen,
            }),
      {
        onDone: (res) => {
          pick?.settle(res)
          closeModelPicker()
        },
      },
    )
  }

  const move = (by: number) => {
    if (!selected || flat.length === 0) return
    setChoice(flat[(flat.indexOf(selected) + by + flat.length) % flat.length].id)
  }
  const moveEffort = (by: number) => {
    if (!selected) return
    const at = selected.efforts.indexOf(effort)
    const next = selected.efforts[at + by]
    if (next) setWantedEffort(next)
  }
  const onKeyDown = (e: KeyboardEvent) => {
    if (blocked) return
    switch (e.key) {
      case "ArrowUp":
        move(-1)
        break
      case "ArrowDown":
        move(1)
        break
      case "ArrowLeft":
        moveEffort(-1)
        break
      case "ArrowRight":
        moveEffort(1)
        break
      default:
        return
    }
    e.preventDefault()
  }

  // A switch can be refused for the worker model too.
  if (v1?.role === CodexRoleWorker) return <WorkerModelDialog refused={v1} />

  const title = "Switch model"
  // Only a session's own header button anchors it; a pick comes from a draft and has none.
  const anchor = session ? findModelButton(session.id) : null
  const refusalAlert = shownRefusal && (
    <Text
      role="alert"
      px="2.5"
      py="2"
      borderRadius="control"
      fontSize="sm"
      color="tone.paused.fg"
      bg="tone.paused.bg"
    >
      {refusalText(shownRefusal)}
    </Text>
  )
  const body = (
    <>
      <chakra.div display="flex" justifyContent="space-between" alignItems="center" px="3.5" py="2">
        <Text fontWeight="400" color="text.dim">
          {title}
        </Text>
        {!anchor && (
          <chakra.button
            type="button"
            aria-label="Close picker"
            onClick={closeModelPicker}
            color="text.dim"
            fontSize="2xl"
            fontWeight="300"
            lineHeight="1"
          >
            ×
          </chakra.button>
        )}
      </chakra.div>
      <TextBox
        kind="search"
        label="Filter models"
        hideLabel
        name="model-filter"
        placeholder="Filter models…"
        ref={focusFirst}
        disabled={blocked}
        value={query}
        onChange={(e) => setQuery(e.currentTarget.value)}
        mx="3.5"
        mt="2.5"
      />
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
      {session?.has_history && (
        <chakra.div mx="3.5" mt="2.5">
          <TokenCostWarning session={session} />
        </chakra.div>
      )}
      {session?.latest_model && (
        <LatestSwitch
          session={session}
          harness={harness}
          blocked={blocked}
          pending={pending}
          run={run}
          switchModel={switchModel}
        />
      )}
      <chakra.div role="radiogroup" aria-label="Model" flexShrink="0" px="1.5" py="1">
        {shown.length === 0 && (
          <Text px="2.5" py="2" fontSize="sm" color="text.dim">
            No model matches.
          </Text>
        )}
        {shown.map((g) => (
          <chakra.div key={g.family ?? "other"}>
            <Text
              px="2.5"
              py="0.5"
              fontSize="11px"
              letterSpacing="0.08em"
              textTransform="uppercase"
              color="text.faint"
            >
              {g.family ?? "Other"}
            </Text>
            {g.rows.map((r) => {
              const on = r.id === selected?.id
              return (
                <chakra.button
                  key={r.id}
                  type="button"
                  role="radio"
                  aria-checked={on}
                  disabled={blocked}
                  onClick={() => setChoice(r.id)}
                  display="flex"
                  alignItems="center"
                  gap="2.5"
                  w="full"
                  textAlign="left"
                  px="2.5"
                  py="1"
                  borderRadius="control"
                  fontSize="sm"
                  color={on ? "tone.running.fg" : r.outdated ? "text.faint" : "text"}
                  _disabled={{ opacity: 0.5, cursor: "not-allowed" }}
                >
                  <chakra.span
                    aria-hidden
                    w="14px"
                    h="14px"
                    flexShrink="0"
                    borderRadius="full"
                    borderWidth="2px"
                    borderColor={on ? "tone.running.fg" : "border"}
                    bg={on ? "tone.running.fg" : "transparent"}
                    boxShadow={on ? "inset 0 0 0 2px var(--chakra-colors-surface-raised)" : "none"}
                  />
                  {r.label}
                  <chakra.span ml="auto" display="flex" alignItems="center" gap="2" fontSize="11px">
                    {r.current && <CurrentCheck />}
                    {r.outdated && (
                      <chakra.span color="tone.paused.fg">newer available</chakra.span>
                    )}
                    {r.current && (
                      <chakra.span
                        color="text.dim"
                        borderWidth="1px"
                        borderColor="border"
                        borderRadius="tiny"
                        px="1.5"
                      >
                        current
                      </chakra.span>
                    )}
                  </chakra.span>
                </chakra.button>
              )
            })}
          </chakra.div>
        ))}
      </chakra.div>
      {selected && selected.efforts.length > 0 && (
        <chakra.div
          display="flex"
          flexDirection="column"
          alignItems="flex-start"
          gap="1"
          px="3.5"
          py="1.5"
        >
          <Text as="span" id="picker-effort" fontSize="xs" color="text.dim">
            Effort
          </Text>
          <chakra.div
            role="radiogroup"
            aria-labelledby="picker-effort"
            display="flex"
            borderWidth="1px"
            borderColor="border"
            borderRadius="control"
            overflow="hidden"
            opacity={blocked ? 0.5 : 1}
          >
            {selected.efforts.map((level) => (
              <chakra.button
                key={level}
                type="button"
                role="radio"
                aria-checked={level === effort}
                disabled={blocked}
                onClick={() => setWantedEffort(level)}
                px="2.5"
                py="1"
                fontSize="xs"
                textTransform="capitalize"
                color={level === effort ? "tone.running.fg" : "text.dim"}
                fontWeight={level === effort ? "600" : "400"}
                bg={level === effort ? "tone.running.bg" : "transparent"}
              >
                {level}
              </chakra.button>
            ))}
          </chakra.div>
        </chakra.div>
      )}
      <HarnessRow harness={harness} />
      {anchor && refusalAlert && (
        <chakra.div mx="3.5" mb="2.5">
          {refusalAlert}
        </chakra.div>
      )}
      <chakra.div
        display="flex"
        alignItems="center"
        justifyContent="flex-end"
        gap="2.5"
        px="3.5"
        py="2"
        borderTopWidth="1px"
        borderColor="border"
      >
        {gate && <ClaudeGateNote gate={gate} />}
        {!blocked && (
          <chakra.span
            display="flex"
            flexWrap="wrap"
            columnGap="2.5"
            fontSize="xs"
            color="text.faint"
            mr="auto"
          >
            {KEY_HINTS.map(([key, label]) => (
              <span key={key}>
                <Kbd
                  bg="transparent"
                  color="text.muted"
                  borderWidth="1px"
                  borderColor="border"
                  borderRadius="tiny"
                  px="1"
                  fontSize="2xs"
                >
                  {key}
                </Kbd>{" "}
                {label}
              </span>
            ))}
          </chakra.span>
        )}
        <Button type="button" emphasis="secondary" onClick={closeModelPicker}>
          {blocked ? "Close" : "Cancel"}
        </Button>
        <Button type="submit" tone="running" disabled={!canSwitch}>
          {pick ? "Use model" : "Switch"}
        </Button>
      </chakra.div>
    </>
  )
  return (
    <PickerShell
      anchor={anchor}
      title={title}
      onSubmit={submit}
      onKeyDown={onKeyDown}
      body={body}
      sheetAlert={refusalAlert}
    />
  )
}

/** A sheet without an anchor, a popover over the session's model button with one. */
function PickerShell({
  anchor,
  title,
  onSubmit,
  onKeyDown,
  body,
  sheetAlert,
}: {
  anchor: HTMLElement | null
  title: string
  onSubmit: (e?: FormEvent) => void
  onKeyDown: (e: KeyboardEvent) => void
  body: ReactNode
  /** The refusal, shown under the sheet's card, not in it. */
  sheetAlert: ReactNode
}) {
  if (!anchor) {
    return (
      <Modal
        label={title}
        onClose={closeModelPicker}
        onKeyDown={onKeyDown}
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
        {sheetAlert}
      </Modal>
    )
  }
  return (
    <Popover.Root
      open
      onOpenChange={(e) => !e.open && closeModelPicker()}
      // A focus move (the composer takes focus when a switch settles) must not close it: the
      // person opened it a moment ago. A click or Escape still does.
      onFocusOutside={(e) => e.preventDefault()}
      positioning={{
        placement: "top-end",
        // A tall list must shrink to fit above the button, never flip down over the page.
        flip: false,
        gutter: POPOVER_GUTTER,
        fitViewport: true,
        overflowPadding: 8,
        // The popover sits above the whole header band, so the band stays visible.
        getAnchorRect: () =>
          (anchor.closest("[data-mock-part=session-header]") ?? anchor).getBoundingClientRect(),
      }}
      finalFocusEl={() => anchor}
    >
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            role="dialog"
            aria-label={title}
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="14px"
            boxShadow="lg"
            color="text"
            w="min(440px, calc(100vw - 16px))"
            // Leaves the session header band visible above the popover.
            maxH="min(680px, calc(100dvh - 160px))"
            display="flex"
            flexDirection="column"
            p="0"
            css={{ "--popover-bg": "colors.surface.raised" }}
          >
            {/* The mock's tail sits near the right edge, not over the anchor's centre. */}
            <Popover.Arrow css={{ left: "auto !important", right: "24px" }}>
              <Popover.ArrowTip borderColor="border" />
            </Popover.Arrow>
            <chakra.form
              onSubmit={onSubmit}
              onKeyDown={onKeyDown}
              display="flex"
              flexDirection="column"
              minH="0"
              borderRadius="14px"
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
