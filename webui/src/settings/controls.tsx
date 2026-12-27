import { Box, chakra, Text } from "@chakra-ui/react"
import { useId, useState, type ReactNode } from "react"
import type { SettingsEntry } from "../generated/server"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { TextBox } from "../ui/text-box/TextBox"
import { withKeys } from "../uniqueKeys"
import { modelKeyHarness, useModelNames } from "./aliasNote"
import { EnvEditor } from "./EnvEditor"
import { NotesControl, notesProjectTexts } from "./NotesControl"
import { ProjectEnvEditor } from "./ProjectEnvEditor"
import { entryLabel, numberListHint } from "./settingsApi"
import { Segmented, TagChip } from "../page/settings/parts"

export function displayValue(v: unknown): string {
  if (v === undefined || v === null || v === "") return "—"
  if (typeof v === "boolean") return v ? "on" : "off"
  if (Array.isArray(v)) return v.length ? v.join(", ") : "—"
  return typeof v === "object" ? JSON.stringify(v) : String(v)
}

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

const BoolRowControl = (p: ControlProps) => (
  <BoolControl
    entry={p.entry}
    on={p.draft === "true"}
    pending={p.pending}
    locked={p.locked}
    save={p.save}
  />
)

/** The project row's inherit line, the button that starts an override and the link that goes back. */
export interface ProjectTexts {
  inherit: ReactNode
  start: string
  back: string
}

/** In a project, a key with a global counterpart is inherited until the project file holds it. */
function projectTexts(e: SettingsEntry, project: string): ProjectTexts {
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

/** How one setting type is drawn in a row. A type with no descriptor shows its value read-only. */
export interface ControlDescriptor {
  control: (p: ControlProps) => ReactNode
  /** The control in a project row, where it differs from the global one. */
  projectControl?: (p: ControlProps) => ReactNode
  /** The control draws its own error line, so the row's status line shows none. */
  ownsError?: boolean
  /** The text in "Reset to default (...)"; the entry's default when absent. */
  defaultText?: string
  /** Replaces the entry's description in a project row. */
  projectDescription?: (project: string) => string
  bulletParts?: string[]
  projectBulletParts?: string[]
  projectTexts: (e: SettingsEntry, project: string) => ProjectTexts
  /** The inherit line and its button show in a project row until the project holds the key. */
  inherited: boolean
  /** The group holding this type is drawn as the settings card. */
  card?: boolean
}

const plain = (control: ControlDescriptor["control"]): ControlDescriptor => ({
  control,
  projectTexts,
  inherited: true,
})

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

const DESCRIPTORS: Record<string, ControlDescriptor> = {
  "string-list": plain(ListControl),
  "number-list": plain(ListControl),
  secret: plain(SecretControl),
  bool: plain(BoolRowControl),
  number: plain(TextControl),
  duration: plain(TextControl),
  size: plain(TextControl),
  string: plain(TextControl),
  enum: plain(EnumControl),
  text: {
    control: NotesControl,
    defaultText: "none",
    projectTexts: notesProjectTexts,
    inherited: true,
  },
  // The env list shows the merged rows at once, so a project has only the link that removes its own list.
  "env-list": {
    control: EnvEditor,
    projectControl: ProjectEnvEditor,
    ownsError: true,
    defaultText: "none",
    projectDescription: projectEnvDescription,
    bulletParts: ["", "", "", "override-note", "codex-path-note"],
    projectBulletParts: ["", "", "override-note", "codex-path-note", ""],
    projectTexts: () => ({ inherit: null, start: "", back: "Remove project variables" }),
    inherited: false,
    card: true,
  },
}

export const descriptorFor = (type: string): ControlDescriptor | undefined => DESCRIPTORS[type]

/** The group holds a type whose descriptor asks for the settings card. */
export const isCardGroup = (entries: SettingsEntry[]) =>
  entries.some((e) => DESCRIPTORS[e.type]?.card)
