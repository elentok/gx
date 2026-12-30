import { Box, Spinner, Text } from "@chakra-ui/react"
import { useEffect, useRef, useState, type KeyboardEvent, type Ref } from "react"
import { LuArrowUp, LuPanelRightClose } from "react-icons/lu"
import { OFFLINE_REASON, type SlideTabs } from "../agents/ChatBody"
import {
  fetchWorktrees,
  postCreateSession,
  type CreateSession,
  type FetchDefaultHarnesses,
  type FetchWorktrees,
} from "../agents/newSession"
import { useDefaultHarness } from "../agents/useDefaultHarness"
import { worktreeRows } from "../agents/worktreeRows"
import { useProjectClaudeGate } from "../claude/useClaudeGate"
import type { FetchCommands } from "../commands/useCommandList"
import { useConnectionContext, useConnectionState } from "../connection"
import type { SlideContext } from "../generated/server"
import { ClaudeGateNote } from "../page/claude/ClaudeGateNote"
import { useTrees } from "../page/design/ChatDraftSettings"
import { ComposerCard } from "../page/design/ComposerCard"
import { RefusalLine } from "../page/design/RefusalLine"
import { sendPlain } from "../page/design/sendSlot"
import { useShell } from "../shell/ShellContext"
import { DEFAULT_TIER } from "../tiers"
import { Button } from "../ui/button/Button"
import { PROMPT_BOX_ATTR } from "../ui/expandable-text/look"
import { PromptBox } from "../ui/expandable-text/PromptBox"
import { useWide } from "../useWide"
import { refusalText, useWrite } from "../useWrite"
import { BareTabs, ChatColumn } from "./PresentationChat"
import { useTakeFocus, type TakeFocus } from "./useTakeFocus"

export type DraftCalls = {
  create?: CreateSession
  fetchTrees?: FetchWorktrees
  fetchDefaults?: FetchDefaultHarnesses
  fetchCommands?: FetchCommands
}

/** The draft's typed text, by presentation. The page holds it: hiding the column unmounts the draft. */
export function useDraftText(address: string) {
  const [typed, setTyped] = useState({ address, text: "" })
  const text = typed.address === address ? typed.text : ""
  const setText = (text: string) => setTyped({ address, text })
  return [text, setText] as const
}

/**
 * Starts the draft's chat with the New chat form's defaults. The page holds it, not the draft, so hiding
 * the draft cannot allow a second start while one runs.
 */
export function useDraftStart({
  address,
  project,
  open,
  onStarted,
  create = postCreateSession,
  fetchTrees = fetchWorktrees,
  fetchDefaults,
}: Omit<DraftCalls, "fetchCommands"> & {
  address: string
  project: string
  /** The default harness is read only once the draft is open. */
  open: boolean
  onStarted: (chatId: string) => void
}) {
  const harness = useDefaultHarness(project, fetchDefaults, open)
  const workspace = useShell()?.workspace
  // A failed start shows in the box only, as a refused send does.
  const { run, pending, refusal, error, clear } = useWrite({
    toastRefusal: false,
    toastError: false,
  })
  // Another presentation is another draft.
  // biome-ignore lint/correctness/useExhaustiveDependencies: `clear` is new on each render
  useEffect(() => clear, [address])
  const send = (text: string, slide: SlideContext | undefined) =>
    run(
      async () => {
        const tree = (await fetchTrees()).find((t) => t.project === project)
        const dir = worktreeRows(tree).preselected?.path
        return create({
          project,
          ...(dir ? { dir } : {}),
          prompt: text,
          tier: DEFAULT_TIER,
          harness,
          ...(workspace ? { workspace } : {}),
          presentation: address,
          ...(slide ? { slide } : {}),
        })
      },
      { onDone: (res) => onStarted(res.session!.id) },
    )
  return { send, pending, harness, failure: refusal ? refusalText(refusal) : error }
}

/** The chat column of a presentation with no chat: nothing starts until the first message. */
export function PresentationDraft({
  project,
  text,
  onText,
  onSend,
  pending,
  failure,
  harness,
  fetchTrees,
  fetchDefaults,
  fetchCommands,
  boxRef,
  takeFocus,
  onHide,
  tabs,
}: Pick<DraftCalls, "fetchTrees" | "fetchDefaults" | "fetchCommands"> & {
  tabs?: SlideTabs
  takeFocus?: TakeFocus
  project: string
  text: string
  onText: (text: string) => void
  onSend: (text: string) => void
  pending: boolean
  failure?: string
  harness: string
  /** Around the message box and its buttons, so the page can tell whether the draft had focus. */
  boxRef: Ref<HTMLDivElement>
  onHide: () => void
}) {
  const card = useRef<HTMLDivElement>(null)
  const column = useRef<HTMLDivElement>(null)
  useTakeFocus(takeFocus, column, "", !!tabs?.on)
  const { connected } = useConnectionState(useConnectionContext())
  const gate = useProjectClaudeGate(project, fetchDefaults)
  const { trees, status } = useTrees(fetchTrees)
  const dir = worktreeRows(trees.find((t) => t.project === project)).preselected?.path
  const off = !connected || !!gate
  const canSend = !off && !pending && !!text.trim()
  const send = () => {
    if (canSend) onSend(text)
  }
  // A phone has no key send.
  const wide = useWide()
  // Plain Enter sends here; the prompt box itself only sends on Cmd/Ctrl+Enter.
  const onKeyDown = (e: KeyboardEvent) => {
    if (!wide || e.key !== "Enter" || e.shiftKey || e.metaKey || e.ctrlKey || e.altKey) return
    if (e.defaultPrevented || e.nativeEvent.isComposing) return
    if (!(e.target as Element).hasAttribute(PROMPT_BOX_ATTR)) return
    e.preventDefault()
    send()
  }
  return (
    <ChatColumn ref={column} tabbed={!!tabs}>
      {tabs && <BareTabs tabs={tabs} />}
      {!tabs?.on && (
        <Box data-mock-part="new-chat" display="flex" flexDirection="column" flex="1" minH="0">
          {!tabs && (
            <Box display="flex" alignItems="center" justifyContent="space-between">
              <Text fontWeight="semibold">New chat</Text>
              <Button
                emphasis="ghost"
                tone="muted"
                size="sm"
                aria-label="Hide chat"
                title="Hide chat"
                onClick={onHide}
              >
                <LuPanelRightClose />
              </Button>
            </Box>
          )}
          <Box
            flex="1"
            display="flex"
            alignItems="center"
            justifyContent="center"
            textAlign="center"
          >
            <Text color="text.muted" maxW="260px">
              Say what to change. Your first message starts a chat about this presentation.
            </Text>
          </Box>
          <Box ref={boxRef} display="contents">
            <ComposerCard rootRef={card} above={gate && <ClaudeGateNote gate={gate} />}>
              {failure && connected && (
                <RefusalLine text={failure} onRetry={send} retryDisabled={!canSend} />
              )}
              <Box display="flex" alignItems="flex-end" gap="2" pe="2" pb="2" onKeyDown={onKeyDown}>
                <Box flex="1" minW="0">
                  <PromptBox
                    rows={3}
                    bare
                    label="Message"
                    name="chat-message"
                    title="Message to the new chat"
                    placeholder="Message"
                    value={text}
                    onChange={onText}
                    onSubmit={wide ? send : undefined}
                    note={connected ? undefined : { text: OFFLINE_REASON }}
                    completion={{
                      target: dir
                        ? { project, dir, harness }
                        : { harness, pending: status === "loading" ? "loading" : "failed" },
                      fetcher: fetchCommands,
                    }}
                  />
                </Box>
                <Button {...sendPlain} aria-label="Send" disabled={!canSend} onClick={send}>
                  {pending ? <Spinner size="sm" /> : <LuArrowUp size={20} aria-hidden="true" />}
                </Button>
              </Box>
            </ComposerCard>
          </Box>
        </Box>
      )}
    </ChatColumn>
  )
}
