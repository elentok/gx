import { chakra, Kbd, Text } from "@chakra-ui/react"
import { useMemo, useState, type FormEvent, type KeyboardEvent } from "react"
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
  const effort = selected ? effortFor(selected, wantedEffort, harness) : ""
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
    const chosen = { model: selected.id, ...(effort ? { effort } : {}) }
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

  const title = pick ? "Pick another model" : "Switch model"
  return (
    <Modal
      label={title}
      onClose={closeModelPicker}
      as="form"
      onSubmit={submit}
      onKeyDown={onKeyDown}
      bg="surface.raised"
      p="0"
      gap="0"
      w="full"
      maxW="440px"
      overflow="hidden"
    >
      <chakra.div
        display="flex"
        justifyContent="space-between"
        alignItems="baseline"
        px="3.5"
        py="3"
        borderBottomWidth="1px"
        borderColor="border"
      >
        <Text fontWeight="600">{title}</Text>
        <Text fontSize="xs" color="text.dim">
          {harness === "codex" ? "Codex" : "Claude"}
          {blocked || pick ? "" : " · this chat only"}
        </Text>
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
      <chakra.div role="radiogroup" aria-label="Model" overflowY="auto" px="1.5" py="2">
        {shown.length === 0 && (
          <Text px="2.5" py="2" fontSize="sm" color="text.dim">
            No model matches.
          </Text>
        )}
        {shown.map((g) => (
          <chakra.div key={g.family ?? "other"} pb="1">
            <Text
              px="2.5"
              py="1"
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
                  py="1.5"
                  borderRadius="control"
                  fontSize="sm"
                  color={r.outdated ? "text.faint" : "text"}
                  bg={on ? "tone.running.bg" : "transparent"}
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
                  <chakra.span ml="auto" display="flex" gap="2" fontSize="11px">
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
          alignItems="center"
          gap="2.5"
          flexWrap="wrap"
          px="3.5"
          py="2.5"
          borderTopWidth="1px"
          borderColor="border"
        >
          <Text as="span" id="picker-effort" fontSize="xs" color="text.dim" w="48px">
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
                color={level === effort ? "text" : "text.dim"}
                fontWeight={level === effort ? "600" : "400"}
                bg={level === effort ? "tone.running.bg" : "transparent"}
              >
                {level}
              </chakra.button>
            ))}
          </chakra.div>
        </chakra.div>
      )}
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
      <chakra.div
        display="flex"
        alignItems="center"
        justifyContent="flex-end"
        gap="2.5"
        px="3.5"
        py="2.5"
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
    </Modal>
  )
}
