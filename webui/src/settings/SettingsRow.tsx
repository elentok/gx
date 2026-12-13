import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useId, useState, type ReactNode } from "react"
import type { SettingChange, SettingsEntry, SettingsWriteResult } from "../generated/server"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { Modal } from "../ui/modal/Modal"
import { TextBox } from "../ui/text-box/TextBox"
import { withKeys } from "../uniqueKeys"
import { refusalText, useWrite } from "../useWrite"
import { modelKeyHarness, useModelNames } from "./aliasNote"
import { entryLabel, numberListHint, removeChange, setChange } from "./settingsApi"
import { Description } from "./Description"
import { EnvEditor } from "./EnvEditor"
import { ProjectEnvEditor } from "./ProjectEnvEditor"
import { ChangedDot, Highlight, SaveStatus, Segmented, TagChip } from "./parts"

function valueText(e: SettingsEntry): string {
  if (e.type === "secret") return e.set ? "Set" : "Not set"
  return displayValue(e.set ? e.value : e.default)
}

function displayValue(v: unknown): string {
  if (v === undefined || v === null || v === "") return "—"
  if (typeof v === "boolean") return v ? "on" : "off"
  if (Array.isArray(v)) return v.length ? v.join(", ") : "—"
  return typeof v === "object" ? JSON.stringify(v) : String(v)
}

export type WriteSetting = (changes: SettingChange[]) => Promise<SettingsWriteResult>

/** What a control needs: the entry, the draft it shows and how to change or save it. */
export interface ControlProps {
  entry: SettingsEntry
  draft: string
  dirty: boolean
  invalid: boolean
  pending: boolean
  /** The control is switched off for a reason shown beside it. */
  locked: boolean
  setDraft: (d: string | undefined) => void
  /** `onSaved` runs only after the server accepts the write. */
  save: (value: unknown, onSaved?: () => void) => void
  remove: () => void
  /** "Not saved: why" for a control that draws its own error line. */
  errorText?: string
  clearError?: () => void
}

const HINTS: Record<string, string> = {
  duration: "e.g. 30s, 5m, 2h",
  size: "e.g. 50G",
}

// Only a hint: the server alone validates, so a typed value outside it is still sent.
const rangeHint = ({ min, max }: SettingsEntry) => {
  if (max === undefined) return undefined
  return min === undefined ? `at most ${max}` : `${min} to ${max}`
}

// The width of a text box that shares its row with the buttons.
const ENV_BULLET_PARTS = ["", "", "", "override-note", "codex-path-note"]
const PROJECT_ENV_BULLET_PARTS = ["", "", "override-note", "codex-path-note", ""]
const projectEnvDescription = (project: string) =>
  [
    `Added to the global variables for agents of \`${project}\`.`,
    "A project value wins on a clash.",
    "Your shell startup files and agent config files can override these values.",
    "In Codex, folders you add to `PATH` move behind the system folders.",
    "Each row shows the value that applies to this project.",
  ]
    .map((l) => `- ${l}`)
    .join("\n")
const rowBox = { minW: "0", maxW: "220px" } as const

// The browser sends text for a number; a draft that is not one goes as typed so the server refuses it with its reason.
const draftValue = (type: string, draft: string): unknown => {
  const text = draft.trim()
  return type === "number" && text !== "" && !Number.isNaN(Number(text)) ? Number(text) : text
}

/** Input, Save and Cancel for a text-like entry. Enter saves and Escape cancels, for the row or cell that holds it only. */
export function TextControl({
  entry,
  draft,
  dirty,
  invalid,
  pending,
  setDraft,
  save,
  cancellable,
}: ControlProps & { cancellable?: boolean }) {
  const listId = useId()
  const names = useModelNames(modelKeyHarness(entry.key))
  const hint = HINTS[entry.type] ?? rangeHint(entry)
  return (
    <>
      {names.length > 0 && (
        <datalist id={listId}>
          {names.map((n) => (
            <option key={n} value={n} />
          ))}
        </datalist>
      )}
      <TextBox
        kind="line"
        verbatim
        name="setting-value"
        label={entryLabel(entry)}
        hideLabel
        list={names.length > 0 ? listId : undefined}
        invalid={invalid}
        value={draft}
        inputMode={entry.type === "number" ? "decimal" : undefined}
        onChange={(e) => setDraft(e.currentTarget.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter" && dirty && !pending) save(draftValue(entry.type, draft))
          if (e.key === "Escape") setDraft(undefined)
        }}
        {...rowBox}
      />
      {hint && (
        <Text fontSize="xs" color="text.dim">
          {hint}
        </Text>
      )}
      <Button disabled={!dirty || pending} onClick={() => save(draftValue(entry.type, draft))}>
        Save
      </Button>
      {(dirty || cancellable) && (
        <Button emphasis="ghost" tone="muted" onClick={() => setDraft(undefined)}>
          Cancel
        </Button>
      )}
    </>
  )
}

export function BoolControl({
  entry,
  on,
  pending,
  locked = false,
  save,
}: {
  entry: SettingsEntry
  on: boolean
  pending: boolean
  locked?: boolean
  save: (value: unknown) => void
}) {
  return (
    <chakra.button
      type="button"
      role="switch"
      aria-checked={on}
      aria-label={entryLabel(entry)}
      disabled={pending || locked}
      onClick={() => save(!on)}
      w="40px"
      h="22px"
      borderRadius="full"
      position="relative"
      bg={on ? "tone.running.fg" : "border"}
    >
      <Box
        position="absolute"
        top="2px"
        left={on ? "20px" : "2px"}
        w="18px"
        h="18px"
        borderRadius="full"
        bg="surface"
      />
    </chakra.button>
  )
}

function EnumControl({ entry, draft, pending, save }: ControlProps) {
  return (
    <Segmented
      label={entryLabel(entry)}
      options={(entry.enum ?? []).map((o) => ({ value: o, label: o }))}
      value={draft}
      disabled={pending}
      onChange={(option) => option !== draft && save(option)}
    />
  )
}

const listItems = (e: SettingsEntry): unknown[] => {
  const v = e.set ? e.value : e.default
  return Array.isArray(v) ? v : []
}

// Each add or remove saves the whole list; an empty list is a real value, not a reset.
function ListControl({ entry, pending, save }: ControlProps) {
  const numeric = entry.type === "number-list"
  const items = listItems(entry)
  const [text, setText] = useState("")
  const [problem, setProblem] = useState<string>()
  const add = () => {
    const value = text.trim()
    if (value === "") return
    const hint = numeric ? numberListHint(value) : undefined
    if (hint || (numeric && value.includes(","))) {
      setProblem(hint ?? "Add one number at a time")
      return
    }
    setProblem(undefined)
    setText("")
    save([...items, numeric ? Number(value) : value])
  }
  return (
    <Box display="grid" gap="2" w="100%">
      <Box display="flex" gap="1.5" flexWrap="wrap" data-testid="list-tags">
        {items.length === 0 && (
          <Text fontSize="sm" color="text.dim">
            Empty list
          </Text>
        )}
        {withKeys(items, String).map(({ item, index, key }) => (
          <TagChip
            key={key}
            label={String(item)}
            disabled={pending}
            onRemove={() => save(items.filter((_, j) => j !== index))}
          />
        ))}
      </Box>
      <Box display="flex" gap="2" alignItems="center" flexWrap="wrap">
        <TextBox
          kind="line"
          verbatim
          name="setting-list-item"
          label={`Add to ${entryLabel(entry)}`}
          hideLabel
          invalid={Boolean(problem)}
          value={text}
          onChange={(e) => setText(e.currentTarget.value)}
          onKeyDown={(e) => e.key === "Enter" && add()}
          {...rowBox}
        />
        <Button disabled={pending || text.trim() === ""} onClick={add}>
          Add
        </Button>
      </Box>
      {problem && (
        <Text role="alert" fontSize="xs" color="tone.deadlocked.fg">
          {problem}
        </Text>
      )}
    </Box>
  )
}

// The server never sends a secret's value; the field is write-only and emptied the moment it is sent.
function SecretControl({ entry, pending, save, remove }: ControlProps) {
  const [replacing, setReplacing] = useState(false)
  const [text, setText] = useState("")
  const done = () => {
    setText("")
    setReplacing(false)
  }
  return (
    <>
      <Chip tone={entry.set ? "done" : "muted"}>{entry.set ? "Set" : "Not set"}</Chip>
      {replacing ? (
        <>
          <TextBox
            kind="line"
            secret
            name="setting-secret"
            label={`New ${entryLabel(entry)}`}
            hideLabel
            value={text}
            onChange={(e) => setText(e.currentTarget.value)}
            {...rowBox}
          />
          <Button
            disabled={pending || text === ""}
            onClick={() => {
              save(text)
              done()
            }}
          >
            Save
          </Button>
          <Button emphasis="ghost" tone="muted" onClick={done}>
            Cancel
          </Button>
        </>
      ) : (
        <>
          <Button
            size="sm"
            emphasis="secondary"
            tone="muted"
            disabled={pending}
            onClick={() => setReplacing(true)}
          >
            {entry.set ? "Replace" : "Set"}
          </Button>
          {entry.set && (
            <Button
              size="sm"
              emphasis="secondary"
              tone="deadlocked"
              disabled={pending}
              onClick={remove}
            >
              Clear
            </Button>
          )}
        </>
      )}
    </>
  )
}

/** The control for each entry type; a type with no entry here shows its value read-only. */
const CONTROLS: Record<string, (p: ControlProps) => ReactNode> = {
  "string-list": ListControl,
  "number-list": ListControl,
  secret: SecretControl,
  bool: (p) => (
    <BoolControl
      entry={p.entry}
      on={p.draft === "true"}
      pending={p.pending}
      locked={p.locked}
      save={p.save}
    />
  ),
  number: TextControl,
  duration: TextControl,
  size: TextControl,
  string: TextControl,
  enum: EnumControl,
}

/** The "Not saved: why" text of a write's refusal when it names this key (or no key), else of its error. */
export function writeErrorText(write: ReturnType<typeof useWrite>, key: string) {
  // useWrite keeps the refusal as a Refusable; every write here returns a SettingsWriteResult.
  const refusal = write.refusal as SettingsWriteResult | undefined
  const refused = refusal !== undefined && (!refusal.keys?.length || refusal.keys.includes(key))
  const text = refused
    ? `Not saved: ${refusalText(refusal)}`
    : write.error
      ? `Not saved: ${write.error}`
      : undefined
  return { refused, text }
}

/** A write that lands clears only the draft it sent, so typing done while it was pending stays. */
export const dropSent =
  <T,>(sent: T) =>
  (draft: T | undefined) =>
    draft === sent ? undefined : draft

export const serverText = (e: SettingsEntry) => {
  const v = e.set ? e.value : e.default
  return v === undefined || v === null ? "" : String(v)
}

const SAVED_MS = 2000

// Turning the one-time code on makes the page safer, so only turning it off (or resetting away a set value) asks.
const needsConfirm = (e: SettingsEntry, change: SettingChange) =>
  !!e.risky && !(e.risky_off_only && "value" in change && change.value === true)

/** In a project, a key with a global counterpart is inherited until the project file holds it. */
function projectTexts(e: SettingsEntry, project: string) {
  const global = displayValue(e.global_value)
  if (e.override === "add") {
    return {
      inherit: (
        <>
          Global directories still apply: <b>{global}</b>
        </>
      ),
      start: `Add directories for ${project}`,
      back: "Remove project additions",
    }
  }
  if (e.override === "cap") {
    return {
      inherit: (
        <>
          No per-project cap (the global cap of <b>{global}</b> still applies)
        </>
      ),
      start: `Set a cap for ${project}`,
      back: "Remove cap",
    }
  }
  return {
    inherit:
      e.override === "follows-global" ? (
        <>
          Follows global mode (<b>{global}</b>)
        </>
      ) : (
        <>
          Uses the global value <b>{global}</b>
        </>
      ),
    start: `Override for ${project}`,
    back: `Use global value (${global})`,
  }
}

export interface SettingsRowProps {
  entry: SettingsEntry
  pendingRestart: boolean
  onWrite: WriteSetting
  /** The project on the page; its overridable keys show inherit and override states. */
  project?: string
  /** Switches the control off and shows this reason beside it. */
  lockReason?: string
  /** The active search query; its matches are highlighted in the name and key path. */
  highlight?: string
}

export function SettingsRow({
  entry,
  pendingRestart,
  onWrite,
  project,
  lockReason,
  highlight,
}: SettingsRowProps) {
  const write = useWrite({ toastRefusal: false })
  const [draft, setDraft] = useState<string>()
  const [saved, setSaved] = useState(false)
  const [restartNeeded, setRestartNeeded] = useState(false)
  const [notices, setNotices] = useState<string[]>([])
  useEffect(() => {
    if (!saved) return
    const timer = setTimeout(() => setSaved(false), SAVED_MS)
    return () => clearTimeout(timer)
  }, [saved])

  const current = serverText(entry)
  const shown = draft ?? current
  const dirty = shown !== current
  const { refused, text: errorText } = writeErrorText(write, entry.key)

  const [confirming, setConfirming] = useState<SettingChange>()
  const run = (change: SettingChange, onSaved?: () => void) => {
    setNotices([])
    void write.run(() => onWrite([change]), {
      onDone: (res) => {
        onSaved?.()
        setDraft(dropSent(draft))
        setSaved(true)
        setNotices(res.notices ?? [])
        if (res.restart_needed?.includes(entry.key)) setRestartNeeded(true)
      },
    })
  }
  const send = (change: SettingChange, onSaved?: () => void) =>
    needsConfirm(entry, change) ? setConfirming(change) : run(change, onSaved)

  // Both env editors draw their own error line.
  const isEnv = entry.type === "env-list"
  const ownsError = isEnv
  const Control = isEnv
    ? project === undefined
      ? EnvEditor
      : ProjectEnvEditor
    : CONTROLS[entry.type]
  const defaultText = isEnv ? "none" : displayValue(entry.default)
  const overridable = project !== undefined && !!entry.global_key && !entry.read_only
  // A type with no editor shows its value only, so the inherit line and its button (which write a value) stay away.
  // The env list shows the merged rows at once, so it has only the link that removes the project list.
  const texts = !overridable
    ? undefined
    : isEnv
      ? { inherit: null, start: "", back: "Remove project variables" }
      : entry.type in CONTROLS
        ? projectTexts(entry, project)
        : undefined
  const inherited = overridable && !entry.set && !isEnv
  // Turning a project's evolve switch back on removes the key: unset follows the global mode.
  const followsGlobal = entry.override === "follows-global"
  const saveValue = (value: unknown, onSaved?: () => void) =>
    send(
      followsGlobal && value === true ? removeChange(entry.key) : setChange(entry.key, value),
      onSaved,
    )
  return (
    <Box
      px="3.5"
      py="3"
      display="grid"
      gap="1.5"
      _notFirst={{ borderTopWidth: "1px", borderTopColor: "hairline" }}
    >
      {/* No wrap: the label and chips wrap in their own group, so the reset link stays top-right. */}
      <Box data-mock-part="title-row" display="flex" gap="2" alignItems="center">
        <Box display="flex" flexWrap="wrap" gap="2" alignItems="center" flex="1" minW="0">
          <Text fontWeight="600" minW="0">
            <Highlight text={entryLabel(entry)} query={highlight} />
          </Text>
          {entry.set && entry.type !== "secret" && <ChangedDot />}
          {entry.risky && <Chip tone="waiting">Careful</Chip>}
          {entry.restart && (
            <Box data-mock-part="restart-badge">
              <Chip tone="waiting">
                {restartNeeded || pendingRestart ? "Restart needed to apply" : "Needs restart"}
              </Chip>
            </Box>
          )}
          {overridable && entry.set && (
            <Box data-mock-part="overridden-chip">
              <Chip tone="running">{entry.override === "add" ? "Added" : "Overridden"}</Chip>
            </Box>
          )}
        </Box>
        {entry.set && entry.type !== "secret" && (
          <chakra.button
            type="button"
            data-mock-part="reset-link"
            disabled={write.pending}
            onClick={() => send(removeChange(entry.key))}
            fontSize="12.5px"
            fontWeight="600"
            color="tone.running.fg"
            flexShrink="0"
            whiteSpace="nowrap"
          >
            {texts ? texts.back : `Reset to default (${defaultText})`}
          </chakra.button>
        )}
      </Box>
      <Description
        text={isEnv && project !== undefined ? projectEnvDescription(project) : entry.description}
        parts={
          isEnv ? (project === undefined ? ENV_BULLET_PARTS : PROJECT_ENV_BULLET_PARTS) : undefined
        }
      />
      {inherited && texts ? (
        <Box display="flex" gap="3" alignItems="center" flexWrap="wrap">
          <Text
            data-mock-part="inherits-global"
            fontSize="sm"
            color="text.muted"
            css={{ "& b": { color: "var(--chakra-colors-text)" } }}
          >
            {texts.inherit}
          </Text>
          <Button
            size="sm"
            emphasis="secondary"
            tone="muted"
            disabled={write.pending}
            onClick={() =>
              send(
                setChange(
                  entry.key,
                  entry.override === "add" ? [] : followsGlobal ? false : entry.global_value,
                ),
              )
            }
          >
            {texts.start}
          </Button>
        </Box>
      ) : Control ? (
        <Box display="flex" gap="2" alignItems="center" flexWrap="wrap">
          <Control
            entry={entry}
            draft={shown}
            dirty={dirty}
            invalid={refused}
            pending={write.pending}
            locked={lockReason !== undefined}
            setDraft={setDraft}
            save={saveValue}
            remove={() => send(removeChange(entry.key))}
            errorText={errorText}
            clearError={write.clear}
          />
        </Box>
      ) : (
        <Text fontSize="sm" color="text.muted" data-testid="setting-value">
          {valueText(entry)}
        </Text>
      )}
      {lockReason && (
        <Text fontSize="sm" color="text.muted">
          {lockReason}
        </Text>
      )}
      <SaveStatus errorText={ownsError ? undefined : errorText || undefined} saved={saved} />
      {[...(entry.notice ? [entry.notice] : []), ...notices].map((n) => (
        <Text
          key={n}
          data-mock-part="switch-notice"
          role="note"
          fontSize="sm"
          bg="tone.waiting.bg"
          color="tone.waiting.fg"
          px="3"
          py="2"
          borderRadius="control"
        >
          {n}
        </Text>
      ))}
      <Text fontFamily="mono" fontSize="11px" color="text.dim">
        <Highlight text={entry.key} query={highlight} />
      </Text>
      {confirming && (
        <Modal
          label={`Change ${entryLabel(entry)}?`}
          onClose={() => setConfirming(undefined)}
          maxW="440px"
          p="5"
          gap="3"
          data-mock-part="confirm-dialog"
        >
          <Text as="h3" fontWeight="700" fontSize="16px">
            Change {entryLabel(entry)}?
          </Text>
          <Text fontSize="sm">{entry.confirm_text}</Text>
          <Text fontSize="13px" color="text.muted">
            The value is checked before it is written. Nothing is saved until you confirm.
          </Text>
          <Box display="flex" gap="2" justifyContent="flex-end">
            <Button emphasis="secondary" tone="muted" onClick={() => setConfirming(undefined)}>
              Cancel
            </Button>
            <Button
              tone="deadlocked"
              onClick={() => {
                run(confirming)
                setConfirming(undefined)
              }}
            >
              Change it
            </Button>
          </Box>
        </Modal>
      )}
    </Box>
  )
}
