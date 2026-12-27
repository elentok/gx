import { Box, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import type { SettingsEntry } from "../generated/server"
import { Button } from "../ui/button/Button"
import { PromptBox } from "../ui/expandable-text/PromptBox"
import { useLatest } from "../hooks"
import { useWide } from "../useWide"
import type { ControlProps, ProjectTexts } from "./controls"
import { entryLabel } from "./settingsApi"

const CLOSED_LINES = 3
const NONE = "No notes"

/** The first `count` lines, with an ellipsis when there are more. */
const firstLines = (text: string, count: number) => {
  const lines = text.split("\n")
  return lines.slice(0, count).join("\n") + (lines.length > count ? "…" : "")
}

export function notesProjectTexts(e: SettingsEntry, project: string): ProjectTexts {
  return {
    inherit: (
      <>
        Uses the global value <b>{firstLines(String(e.global_value ?? ""), 1) || NONE}</b>
      </>
    ),
    start: `Override for ${project}`,
    back: "Use global value",
  }
}

/** A closed preview of multi-line notes with an Edit button that opens the prompt box. */
export function NotesControl({ entry, draft, dirty, pending, setDraft, save }: ControlProps) {
  const [open, setOpen] = useState(false)
  const edit = useRef<HTMLButtonElement>(null)
  const refocus = useRef(false)
  const latest = useLatest(draft)
  const wide = useWide()
  const label = entryLabel(entry)
  const saved = String((entry.set ? entry.value : entry.default) ?? "")
  const height = wide ? {} : { h: "44px" }

  useEffect(() => {
    if (open || !refocus.current) return
    refocus.current = false
    edit.current?.focus()
  }, [open])
  const close = () => {
    refocus.current = true
    setOpen(false)
  }
  const cancel = () => {
    setDraft(undefined)
    close()
  }
  const submit = () => {
    if (!dirty || pending) return
    // Text typed while the write was pending stays on screen.
    save(draft, () => latest.current === draft && close())
  }

  if (!open) {
    return (
      <Box display="flex" gap="3" alignItems="flex-start" w="100%">
        <Text
          data-mock-part="notes-preview"
          fontSize="sm"
          color={saved ? "text" : "text.dim"}
          whiteSpace="pre-wrap"
          overflowWrap="anywhere"
          flex="1"
          minW="0"
        >
          {saved ? firstLines(saved, CLOSED_LINES) : NONE}
        </Text>
        <Button
          ref={edit}
          size="sm"
          emphasis="secondary"
          tone="muted"
          aria-label={`Edit ${label}`}
          onClick={() => setOpen(true)}
        >
          Edit
        </Button>
      </Box>
    )
  }
  return (
    <Box
      display="grid"
      gap="2"
      w="100%"
      // The large editor is a portal: its keys bubble here through React but close only itself.
      onKeyDown={(e) => {
        if (e.key === "Escape" && e.currentTarget.contains(e.target as Node)) cancel()
      }}
      onFocus={(e) => {
        const box = e.target.matches("textarea, [contenteditable=true]")
        if (!wide && box && e.currentTarget.contains(e.target))
          e.target.scrollIntoView?.({ block: "nearest" })
      }}
    >
      <PromptBox
        label={label}
        name="setting-notes"
        title={label}
        rows={6}
        autoFocus
        value={draft}
        onChange={setDraft}
        onSubmit={submit}
        escapeClosesEditor
      />
      <Box display="flex" gap="2">
        <Button {...height} disabled={!dirty || pending} onClick={submit}>
          Save
        </Button>
        <Button {...height} emphasis="ghost" tone="muted" onClick={cancel}>
          Cancel
        </Button>
      </Box>
    </Box>
  )
}
