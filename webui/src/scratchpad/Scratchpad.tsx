import { Box } from "@chakra-ui/react"
import { useEffect, useRef, useState } from "react"
import { LuStickyNote, LuX } from "react-icons/lu"
import { useLocation } from "react-router"
import { DraftBanner } from "../design/DraftBanner"
import { SaveIndicator, type SaveLabels } from "../design/SaveIndicator"
import { isMac } from "../platform"
import { HeaderTooltip } from "../shell/HeaderTooltip"
import { HEADER_BOX, IconButton } from "../shell/IconButton"
import { replaceKeepingSelection } from "../ui/expandable-text/diff"
import { ModeText } from "../ui/expandable-text/ModeText"
import { ProseEditor } from "../ui/expandable-text/ProseEditor"
import type { ViMode } from "../ui/expandable-text/types"
import { Spinner } from "../ui/spinner/Spinner"
import { useDevice, useMinSmWidth } from "../useWide"
import { useViMode } from "../vimode"
import type { ScratchpadClient } from "./client"
import { setScratchpadOpen, toggleScratchpad, useScratchpadOpen } from "./openStore"
import { ScratchpadSheet } from "./ScratchpadSheet"
import { ScratchpadWindow } from "./ScratchpadWindow"
import { useScratchpadAutosave } from "./useScratchpadAutosave"
import { useScratchpadFocus } from "./useScratchpadFocus"
import { useScratchpadKey } from "./useScratchpadKey"

const SAVE_LABELS: SaveLabels = {
  saving: "Saving the Scratchpad",
  saved: "Scratchpad saved",
  unsaved: "Not saved, retrying",
}

const close = () => setScratchpadOpen(false)

/** The sidebar header's toggle. `onToggle` runs on a click that opens or closes the window. */
export function ScratchpadButton({ onToggle }: { onToggle: () => void }) {
  const open = useScratchpadOpen()
  return (
    <HeaderTooltip content={isMac() ? "Scratchpad (⌘O)" : "Scratchpad (Ctrl+O)"}>
      <IconButton
        size={HEADER_BOX}
        aria-label="Scratchpad"
        aria-pressed={open}
        data-mock-part="scratch-button"
        {...(open && { bg: "tone.muted.bg", color: "text" })}
        onClick={() => {
          toggleScratchpad()
          onToggle()
        }}
      >
        <LuStickyNote size={19} aria-hidden />
      </IconButton>
    </HeaderTooltip>
  )
}

/**
 * The autosave and the window it feeds: floating, or full screen below 640px. Mount it once: typing
 * then re-renders this and not the shell, and the autosave outlives the closed window.
 */
export function ScratchpadHost({
  client,
  sidebar,
}: {
  client: ScratchpadClient
  /** The docked, open sidebar's width, else 0. */
  sidebar: number
}) {
  const open = useScratchpadOpen()
  const wide = useMinSmWidth()
  // A tablet shows the floating window and is still touched.
  const touch = useDevice() !== "desktop"
  const { loaded, text, edit, status, clash } = useScratchpadAutosave(client, open, (next) => {
    // The vi editor keeps its own selection; a textarea needs help.
    if (field.current) replaceKeepingSelection(field.current, next)
  })
  const layer = useRef<() => boolean>(null)
  useScratchpadKey(layer)
  const { root, text: field, editor, setEditor } = useScratchpadFocus(open, loaded)
  const viMode = useViMode()
  const [mode, setMode] = useState<ViMode>("NORMAL")
  // A phone's full screen window would hide the page just opened. The path seen at mount is no change.
  const { pathname } = useLocation()
  const seen = useRef(pathname)
  useEffect(() => {
    if (seen.current === pathname) return
    seen.current = pathname
    if (!wide) close()
  }, [pathname, wide])
  if (!open) return null
  const actions = (
    <>
      <SaveIndicator status={status} labels={SAVE_LABELS} />
      <IconButton
        size={touch ? "34px" : "28px"}
        aria-label="Close Scratchpad"
        data-mock-part="scratch-close"
        onClick={close}
      >
        <LuX size={18} aria-hidden />
      </IconButton>
    </>
  )
  const body = loaded ? (
    <>
      {clash && (
        <DraftBanner
          actions={clash}
          message="The Scratchpad changed on another device."
          data-mock-part="scratch-banner"
          m="2"
        />
      )}
      <ProseEditor
        value={text}
        onChange={(next) => edit(() => next)}
        viMode={viMode}
        label="Scratchpad"
        placeholder="Type anything. It saves by itself."
        name="scratchpad"
        mockPart="scratch-text"
        area={field}
        editor={setEditor}
        // The focus hook places focus: an editor's own would raise a touch keyboard.
        autoFocus={false}
        onClose={close}
        onModeChange={setMode}
      />
      {viMode && (
        <Box alignSelf="flex-start" px="3" pb="2">
          <ModeText mode={mode} badge />
        </Box>
      )}
    </>
  ) : (
    <Box flex="1" display="grid">
      <Spinner label="Loading the Scratchpad" minH="0" />
    </Box>
  )
  return wide ? (
    <ScratchpadWindow
      root={root}
      sidebar={sidebar}
      actions={actions}
      onViEscape={() => editor?.escape()}
    >
      {body}
    </ScratchpadWindow>
  ) : (
    <ScratchpadSheet root={root} layer={layer} onClose={close} actions={actions}>
      {body}
    </ScratchpadSheet>
  )
}
