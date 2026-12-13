import { Box, Text } from "@chakra-ui/react"
import { useRef, useState, type ReactNode } from "react"
import { Button } from "../ui/button/Button"
import { TextBox } from "../ui/text-box/TextBox"
import type { ControlProps } from "./SettingsRow"

type Save = ControlProps["save"]

/**
 * The row that is open in an env editor, with the text typed into it. The editors decide the
 * rows and the write; this holds what they share.
 */
export function useEnvDraft(clearError?: () => void) {
  const [open, setOpen] = useState<string>()
  const [name, setName] = useState("")
  const [value, setValue] = useState("")
  const [localError, setLocalError] = useState<string>()
  // Read when a write lands, so a row opened or text typed while it was pending stays open.
  const latest = useRef({ open, name, value })
  latest.current = { open, name, value }

  const close = () => {
    setOpen(undefined)
    setLocalError(undefined)
    clearError?.()
  }
  const openRow = (key: string, n: string, v: string) => {
    setOpen(key)
    setName(n)
    setValue(v)
    setLocalError(undefined)
    clearError?.()
  }
  /** Saves, and closes the editor once the write lands, only if nothing changed meanwhile. */
  const write = (save: Save, next: string[]) => {
    const sent = latest.current
    save(next, () => {
      const now = latest.current
      if (now.open === sent.open && now.name === sent.name && now.value === sent.value) close()
    })
  }
  return { open, name, value, localError, setName, setValue, setLocalError, close, openRow, write }
}

export type EnvDraft = ReturnType<typeof useEnvDraft>

interface Props extends Pick<ControlProps, "pending" | "errorText" | "invalid"> {
  draft: EnvDraft
  mockPart: string
  /** Called with a name that holds no "=". */
  onSubmit: (name: string, value: string) => void
  nameFixed?: boolean
  /** Sits beside the name box. */
  nameAside?: ReactNode
  /** Between the boxes and the error line. */
  note?: ReactNode
  /** Right of Cancel: Delete, Use global. */
  actions?: ReactNode
}

/** The open row of an env editor: name and value boxes, error line, Save and Cancel. */
export function EnvEntryForm({
  draft,
  mockPart,
  pending,
  errorText,
  invalid,
  onSubmit,
  nameFixed,
  nameAside,
  note,
  actions,
}: Props) {
  const { name, value, localError, setName, setValue, setLocalError, close } = draft
  const submit = () => {
    if (pending) return
    if (name.includes("=")) {
      setLocalError("Not saved: the variable name cannot hold =")
      return
    }
    onSubmit(name, value)
  }
  const keys = (e: React.KeyboardEvent) => {
    if (e.key === "Enter") submit()
    if (e.key === "Escape") close()
  }
  const shownError = localError ?? errorText
  return (
    <Box
      data-mock-part={mockPart}
      display="grid"
      gap="2"
      p="3"
      bg="surface.raised"
      _notFirst={{ borderTopWidth: "1px", borderTopColor: "hairline" }}
    >
      <Box display="flex" gap="2" alignItems="center">
        <TextBox
          kind="line"
          verbatim
          mono
          hideLabel
          readOnly={nameFixed}
          label="Variable"
          placeholder="VARIABLE"
          name="setting-env-key"
          value={name}
          invalid={invalid || localError !== undefined}
          onChange={(e) => {
            setName(e.currentTarget.value)
            setLocalError(undefined)
          }}
          onKeyDown={keys}
        />
        {nameAside}
      </Box>
      <TextBox
        kind="line"
        verbatim
        mono
        hideLabel
        label="Value"
        placeholder="value"
        name="setting-env-value"
        value={value}
        onChange={(e) => {
          setValue(e.currentTarget.value)
          setLocalError(undefined)
        }}
        onKeyDown={keys}
      />
      {note}
      {shownError && (
        <Text data-mock-part="error-text" role="alert" fontSize="12.5px" color="tone.deadlocked.fg">
          {shownError}
        </Text>
      )}
      <Box display="flex" gap="2" alignItems="center">
        <Button disabled={pending} onClick={submit}>
          Save
        </Button>
        <Button emphasis="ghost" tone="muted" onClick={close}>
          Cancel
        </Button>
        {actions}
      </Box>
    </Box>
  )
}
