import { Box, Popover, Portal, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react"
import { CONFIRM_INSET, confirmFit } from "../actions/confirmFit"
import {
  closeConfirm,
  currentConfirm,
  useConfirmRequest,
  type ConfirmBody,
  type ConfirmRequest,
} from "../actions/confirmRequest"
import { useLatest } from "../hooks"
import { isMac } from "../platform"
import { MENU_TRIGGER } from "../select/selectKeys"
import { Button } from "../ui/button/Button"
import { PromptBox } from "../ui/expandable-text/PromptBox"
import { BottomSheet } from "../ui/modal/BottomSheet"
import { useIsTopLayer } from "../ui/modal/layers"
import { Modal } from "../ui/modal/Modal"
import { showToast } from "../ui/toaster"
import { useCoarsePointer, useWide } from "../useWide"
import { refusalText, WriteError } from "../useWrite"
import { focusMainHeadingAfterLanding, locationKey, mainHeading } from "./focusMainHeading"

/** The one primary color for every confirm that is not a Danger-group action. */
const PRIMARY_TONE = "running"
const DANGER_TONE = "paused"

/** The mock's button: 29px, control radius, regular weight. */
const BUTTON_LOOK = {
  size: "sm",
  h: "29px",
  borderRadius: "control",
  fontWeight: "400",
  _focus: { outline: "2px solid", outlineColor: "tone.running.fg", outlineOffset: "1px" },
} as const

const ids = new WeakMap<ConfirmRequest, number>()
let nextId = 0
const idOf = (r: ConfirmRequest) => {
  if (!ids.has(r)) ids.set(r, nextId++)
  return ids.get(r)
}

/** The shared confirm: a popover on the clicked button, or a modal when a chord or palette started the action. */
export function ConfirmHost() {
  const request = useConfirmRequest()
  return request ? <Confirm key={idOf(request)} request={request} /> : null
}

const inDialog = (t: EventTarget | null) =>
  t instanceof Element && t.closest('[role="dialog"]') !== null

// The vi editor is a CodeMirror content-editable; jsdom leaves `isContentEditable` unset, so ask its class too.
const isEditable = (t: EventTarget | null) =>
  t instanceof HTMLElement &&
  (t.isContentEditable ||
    /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName) ||
    t.closest(".cm-editor") !== null)

function Confirm({ request }: { request: ConfirmRequest }) {
  const [body, setBody] = useState<ConfirmBody>(request.body)
  const [preparing, setPreparing] = useState(!!request.prepare)
  const [text, setText] = useState("")
  const [busy, setBusy] = useState(false)
  const [refusal, setRefusal] = useState<string>()
  const done = useRef(false)
  const running = useRef(false)
  const cancelRef = useRef<HTMLButtonElement>(null)
  const { surface } = request

  const close = (run: boolean) => {
    if (done.current || running.current) return
    const from = locationKey()
    const oldHeading = mainHeading()
    const finish = () => {
      done.current = true
      // A sync onConfirm may have opened the next confirm; only close our own.
      if (currentConfirm() === request) closeConfirm()
      if (run && request.removesOpenPage) return focusMainHeadingAfterLanding(from, oldHeading)
      queueMicrotask(() => restoreFocus(request))
    }
    if (!run) return finish()
    const out = request.onConfirm(request.body.input ? text : undefined)
    if (!(out instanceof Promise)) return finish()
    running.current = true
    setBusy(true)
    setRefusal(undefined)
    const stay = (message: string) => {
      running.current = false
      setBusy(false)
      setRefusal(message)
    }
    out.then(
      (res) => {
        if (done.current) return
        if (res?.refused) return stay(refusalText(res))
        running.current = false
        finish()
      },
      (err) => {
        if (!done.current)
          stay(err instanceof WriteError ? err.message : "Could not reach gx. Try again.")
      },
    )
  }

  const needsText = !!body.input?.required && text.trim() === ""
  const canConfirm = !preparing && !needsText && !busy
  const latest = useLatest({ close, canConfirm })

  const { prepare } = request
  useEffect(() => {
    if (!prepare) return
    let live = true
    prepare().then(
      (res) => {
        if (!live) return
        if ("refused" in res) {
          showToast({ type: "error", title: refusalText(res) })
          return latest.current.close(false)
        }
        setBody(res)
        setPreparing(false)
      },
      () => {
        if (!live) return
        showToast({ type: "error", title: "Could not reach gx. Try again." })
        latest.current.close(false)
      },
    )
    return () => {
      live = false
    }
  }, [prepare])

  // On a phone, decide once, on the first full body, whether the popover fits on either side of its
  // anchor. The prepare step's spinner is not the full body, and the choice is kept until close.
  const wide = useWide()
  const [measured, setMeasured] = useState<HTMLElement | null>(null)
  const [{ sheet, side }, setPlacement] = useState<{ sheet: boolean; side: "above" | "below" }>({
    sheet: false,
    side: "below",
  })
  const decided = useRef(false)
  useLayoutEffect(() => {
    if (decided.current || preparing || !measured || surface.mode !== "anchor" || wide) return
    decided.current = true
    const vv = window.visualViewport
    const fit = confirmFit({
      anchor: surface.anchor.getBoundingClientRect(),
      // The popover's own border is outside the card.
      height: measured.getBoundingClientRect().height + 2,
      viewport: { offsetTop: vv?.offsetTop ?? 0, height: vv?.height ?? window.innerHeight },
    })
    setPlacement({ sheet: !fit.fits, side: fit.side })
  }, [measured, preparing, surface, wide])

  // A modal or sheet registers its own layer; the popover needs one so a dialog under it keeps Escape.
  const isTop = useIsTopLayer(surface.mode === "anchor" && !sheet)

  // The modal puts focus on its panel as it mounts; this runs after it, so Cancel ends up focused.
  // biome-ignore lint/correctness/useExhaustiveDependencies: the sheet remounts the card, so focus again
  useEffect(() => cancelRef.current?.focus(), [sheet])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const { close, canConfirm } = latest.current
      // A modal or sheet closes itself on Escape; here only the popover, when it is the top layer.
      // The large editor is a dialog over the popover; its Escape closes only itself.
      if (e.key === "Escape" && surface.mode === "anchor") {
        if (inDialog(e.target) || !isTop()) return
        return close(false)
      }
      const mod = isMac() ? e.metaKey : e.ctrlKey
      if (e.key === "Enter" && mod) {
        e.preventDefault()
        if (canConfirm) close(true)
        return
      }
      if (e.metaKey || e.ctrlKey || e.altKey || isEditable(e.target)) return
      if (e.key === "y") {
        e.preventDefault()
        if (canConfirm) close(true)
      } else if (e.key === "n") {
        e.preventDefault()
        close(false)
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [surface.mode, isTop])

  const card = (
    <ConfirmCard
      request={request}
      body={body}
      preparing={preparing}
      text={text}
      onText={setText}
      canConfirm={canConfirm}
      busy={busy}
      refusal={refusal}
      cancelRef={cancelRef}
      measureRef={setMeasured}
      onCancel={() => close(false)}
      onConfirm={() => close(true)}
    />
  )

  if (surface.mode === "modal") {
    return (
      <Modal
        label={request.title}
        onClose={() => close(false)}
        w="min(374px, 100%)"
        p="0"
        borderRadius="box"
        data-part="confirm-modal"
        data-mock-part={request.mockPart}
      >
        {card}
      </Modal>
    )
  }
  if (sheet) {
    return (
      <BottomSheet label={request.title} onClose={() => close(false)} data-part="confirm-sheet">
        {card}
      </BottomSheet>
    )
  }
  const { anchor } = surface
  return (
    <Popover.Root
      open
      // Escape is ours (the window handler): with the large editor open, it must close only that.
      closeOnEscape={false}
      onOpenChange={(e) => !e.open && close(false)}
      // The large editor opens over the popover, outside it; working in it is not a dismiss.
      onInteractOutside={(e) => {
        if (inDialog(e.detail.originalEvent.target)) e.preventDefault()
      }}
      // An async confirm (Hold, a draft's Remove) can open above the menu that started it. When that
      // menu closes it asks the layers above it to dismiss; the confirm must stay.
      onRequestDismiss={(e) => e.preventDefault()}
      initialFocusEl={() => cancelRef.current}
      finalFocusEl={() => (anchor.isConnected ? anchor : null)}
      // The anchor's own click would otherwise count as outside and reopen what it closed.
      persistentElements={[() => anchor]}
      positioning={{
        placement: side === "above" ? "top-end" : "bottom-end",
        gutter: 10,
        flip: true,
        overflowPadding: CONFIRM_INSET,
        getAnchorRect: () => anchor.getBoundingClientRect(),
      }}
      unmountOnExit
    >
      <Portal>
        <Popover.Positioner>
          <Popover.Content
            role="alertdialog"
            aria-label={request.title}
            data-part="confirm-popover"
            data-mock-part="dialog"
            data-mock-sample="true"
            data-side={side}
            bg="surface.raised"
            borderWidth="1px"
            borderColor="border"
            borderRadius="box"
            boxShadow="lg"
            color="text"
            w={
              wide ? `${request.body.input ? 346 : 326}px` : `calc(100vw - ${2 * CONFIRM_INSET}px)`
            }
            css={{ "--popover-bg": "colors.surface.raised" }}
          >
            <Popover.Arrow>
              <Popover.ArrowTip borderColor="border" />
            </Popover.Arrow>
            {card}
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  )
}

function restoreFocus(request: ConfirmRequest) {
  const { surface } = request
  if (surface.mode === "anchor" && surface.anchor.isConnected) return surface.anchor.focus()
  const fallback = request.focusAfter?.() ?? document.querySelector<HTMLElement>(MENU_TRIGGER)
  fallback?.focus()
}

/** A button's key hint, with its leading space; nothing where the pointer is touch. */
function Key({ children }: { children: string }) {
  if (useCoarsePointer()) return null
  return (
    <>
      {" "}
      <Text as="span" fontWeight="400" opacity={0.7}>
        {children}
      </Text>
    </>
  )
}

function ConfirmCard({
  request,
  body,
  preparing,
  text,
  onText,
  canConfirm,
  busy,
  refusal,
  cancelRef,
  measureRef,
  onCancel,
  onConfirm,
}: {
  request: ConfirmRequest
  body: ConfirmBody
  preparing: boolean
  text: string
  onText: (t: string) => void
  canConfirm: boolean
  busy: boolean
  refusal?: string
  cancelRef: RefObject<HTMLButtonElement | null>
  measureRef: (el: HTMLElement | null) => void
  onCancel: () => void
  onConfirm: () => void
}) {
  return (
    <Box
      ref={measureRef}
      p={request.surface.mode === "modal" ? "4" : "3"}
      display="flex"
      flexDirection="column"
      gap="10px"
      lineHeight="normal"
    >
      <Box display="flex" flexDirection="column" gap="1">
        <Text fontWeight="700" fontSize="14px" data-part="title">
          {request.title}
        </Text>
        <Box
          data-part="body"
          fontSize="13px"
          color="text.dim"
          display="flex"
          flexDirection="column"
          gap="2"
        >
          {preparing ? (
            <Box role="status" aria-label="Checking" display="flex" alignItems="center" gap="2">
              <Spinner size="sm" color="tone.running.fg" />
              <Text as="span">Checking…</Text>
            </Box>
          ) : (
            <>
              {body.lines.map((line) => (
                <Text key={line}>{line}</Text>
              ))}
              {body.warnings?.map((w) => (
                <Text key={w} color="tone.paused.fg">
                  {w}
                </Text>
              ))}
              {body.rows && (
                <Box as="ul" pl="18px" m="0" listStyleType="disc">
                  {body.rows.map((row) => (
                    <li key={row}>{row}</li>
                  ))}
                </Box>
              )}
            </>
          )}
          {body.input && !preparing && (
            <Box data-part="reason-field">
              <PromptBox
                label={body.input.label}
                name={body.input.name ?? "confirm-reason"}
                title={`${request.title} ${body.input.label.toLowerCase()}`}
                placeholder={
                  body.input.placeholder ??
                  (body.input.required ? `${body.input.label} (required)` : body.input.label)
                }
                value={text}
                onChange={onText}
                onSubmit={() => canConfirm && onConfirm()}
                rows={2}
                size="sm"
                radius="control"
              />
            </Box>
          )}
        </Box>
        {refusal && (
          <Text role="alert" fontSize="13px" color="tone.deadlocked.fg">
            {refusal}
          </Text>
        )}
      </Box>
      <Box display="flex" justifyContent="flex-end" gap="2">
        <Button
          ref={cancelRef}
          data-part="cancel-button"
          {...BUTTON_LOOK}
          emphasis="secondary"
          autoFocus
          disabled={busy}
          onClick={onCancel}
        >
          {request.dismissLabel}
          <Key>n</Key>
        </Button>
        <Button
          data-part="confirm-button"
          {...BUTTON_LOOK}
          tone={request.group === "danger" ? DANGER_TONE : PRIMARY_TONE}
          disabled={!canConfirm}
          onClick={onConfirm}
        >
          {busy && <Spinner size="sm" />}
          {request.confirmLabel}
          <Key>y</Key>
        </Button>
      </Box>
    </Box>
  )
}
