import { Box, chakra, Text } from "@chakra-ui/react"
import { useEffect, useState } from "react"
import type { SettingChange, SettingsEntry, SettingsWriteResult } from "../generated/server"
import { Button } from "../ui/button/Button"
import { Chip } from "../ui/chip/Chip"
import { Modal } from "../ui/modal/Modal"
import { refusalText, useWrite } from "../useWrite"
import { entryLabel, removeChange, setChange } from "./settingsApi"
import { descriptorFor, displayValue } from "./controls"
import { Description } from "./Description"
import { ChangedDot, Highlight, SaveStatus } from "../page/settings/parts"

function valueText(e: SettingsEntry): string {
  if (e.type === "secret") return e.set ? "Set" : "Not set"
  return displayValue(e.set ? e.value : e.default)
}

export type WriteSetting = (changes: SettingChange[]) => Promise<SettingsWriteResult>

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

  // A type with no descriptor shows its value only, so the inherit line and its button (which write a value) stay away.
  const descriptor = descriptorFor(entry.type)
  const Control =
    project === undefined
      ? descriptor?.control
      : (descriptor?.projectControl ?? descriptor?.control)
  const defaultText = descriptor?.defaultText ?? displayValue(entry.default)
  const overridable = project !== undefined && !!entry.global_key && !entry.read_only
  const texts = overridable && descriptor ? descriptor.projectTexts(entry, project) : undefined
  const inherited = overridable && !entry.set && !!descriptor?.inherited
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
      <Box data-mock-part={`title-row-${entry.key}`} display="flex" gap="2" alignItems="center">
        <Box display="flex" flexWrap="wrap" gap="2" alignItems="center" flex="1" minW="0">
          <Text fontWeight="600" minW="0">
            <Highlight text={entryLabel(entry)} query={highlight} />
          </Text>
          {entry.set && entry.type !== "secret" && <ChangedDot />}
          {entry.risky && <Chip tone="waiting">Careful</Chip>}
          {entry.restart && (
            <Box data-mock-part={`restart-badge-${entry.key}`}>
              <Chip tone="waiting">
                {restartNeeded || pendingRestart ? "Restart needed to apply" : "Needs restart"}
              </Chip>
            </Box>
          )}
          {overridable && entry.set && (
            <Box data-mock-part={`overridden-chip-${entry.key}`}>
              <Chip tone="running">{entry.override === "add" ? "Added" : "Overridden"}</Chip>
            </Box>
          )}
        </Box>
        {entry.set && entry.type !== "secret" && (
          <chakra.button
            type="button"
            data-mock-part={`reset-link-${entry.key}`}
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
        text={
          project !== undefined && descriptor?.projectDescription
            ? descriptor.projectDescription(project)
            : entry.description
        }
        parts={project === undefined ? descriptor?.bulletParts : descriptor?.projectBulletParts}
        mockPart={`description-${entry.key}`}
      />
      {inherited && texts ? (
        <Box data-setting-control display="flex" gap="3" alignItems="center" flexWrap="wrap">
          <Text
            data-mock-part={`inherits-global-${entry.key}`}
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
        <Box data-setting-control display="flex" gap="2" alignItems="center" flexWrap="wrap">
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
      <SaveStatus
        errorText={descriptor?.ownsError ? undefined : errorText || undefined}
        saved={saved}
      />
      {[...(entry.notice ? [entry.notice] : []), ...notices].map((n, i) => (
        <Text
          key={n}
          // One row can show several notices, and each needs its own name.
          data-mock-part={`switch-notice-${i ? `${i + 1}-` : ""}${entry.key}`}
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
          data-mock-part={`confirm-dialog-${entry.key}`}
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
