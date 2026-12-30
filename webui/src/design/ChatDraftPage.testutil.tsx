import { EditorView } from "@codemirror/view"
import { act, fireEvent, screen } from "@testing-library/react"
import { MemoryRouter, Route, Routes, useLocation, useNavigationType } from "react-router"
import { vi } from "vitest"
import type { FetchWorktrees } from "../agents/newSession"
import type { FetchCommands } from "../commands/useCommandList"
import { ConnectionContext, type Connection } from "../connection"
import type { ClaudeLoginState } from "../generated/claudelogin"
import type { ChatDraft, ChatDraftSaveRequest, ProjectWorktrees } from "../generated/server"
import type { ListHistory, PickChatHistory } from "../history/api"
import { ConfirmHost } from "../shell/ConfirmHost"
import type { FetchHarnessModels } from "../shell/modelPickerOpen"
import { renderThemed } from "../ui/render"
import { setViMode } from "../vimode"
import { WideContext } from "../useWide"
import type { LaunchDefaults } from "./chatDraftDefaults"
import { ChatDraftPage } from "./ChatDraftPage"
import type { ChatDraftOutcome, ChatDraftsClient, ChatStartOutcome } from "./chatDrafts"

/** An in-memory chat draft store holding one draft, c1. */
export function fakeDrafts(over: Partial<ChatDraft> = {}) {
  const stored: ChatDraft = {
    id: "c1",
    project: "gx",
    name: "split-auth",
    harness: "claude",
    model: "opus",
    effort: "high",
    brief: "Split the auth work out.",
    folder: "worktree",
    dir: "",
    source_dir: "",
    worktree: "split-auth-abc123",
    start_error: "",
    revision: 3,
    edited_at: "",
    label: "split-auth",
    images: [],
    files: [],
    ...over,
  }
  const save = vi.fn(async (body: ChatDraftSaveRequest): Promise<ChatDraftOutcome> => {
    const { id: _id, revision: _revision, ...rest } = body
    Object.assign(stored, rest, { revision: stored.revision + 1 })
    return { kind: "ok", draft: { ...stored } }
  })
  const remove = vi.fn(async (): Promise<ChatDraftOutcome> => ({ kind: "deleted" }))
  const read = vi.fn(async (): Promise<ChatDraftOutcome> => ({ kind: "ok", draft: { ...stored } }))
  const start = vi.fn(
    async (): Promise<ChatStartOutcome> => ({ kind: "started", session: "sess-9" }),
  )
  const client: ChatDraftsClient = { create: vi.fn(async () => "c2"), read, save, remove, start }
  return { client, read, save, remove, start, stored }
}

/** Shows where the router is, so a redirect is visible. */
export function Where() {
  const { pathname, state } = useLocation()
  const s = state as { note?: string; creating?: boolean } | null
  const how = useNavigationType()
  return (
    <p data-testid="where" data-how={how}>
      {pathname} {s?.note}
      {s?.creating ? "creating" : ""}
    </p>
  )
}

/** The Claude tier models the project list serves; a test replaces `claude` and restores it. */
export const tierModels: { claude: Record<string, string> } = { claude: { worker: "opus" } }

export const trees = async (): Promise<ProjectWorktrees[]> => [
  {
    project: "gx",
    root: "/r/gx",
    worktrees: ["/r/gx-wt/main", "/r/gx-wt/feature-x"],
    tiers: {},
    tier_models: { claude: tierModels.claude },
  },
  { project: "other", root: "/r/other", worktrees: [], tiers: {} },
]

/** The picker's model lists: Claude's Opus and Sonnet, Codex's one model. */
export const fakeModels: FetchHarnessModels = async (harness) => ({
  models:
    harness === "codex"
      ? [{ id: "gpt-5.5-codex", efforts: ["low", "medium", "high"] }]
      : [
          { id: "opus", family: "opus", version: { major: 5, minor: 5 }, efforts: ["low", "high"] },
          {
            id: "sonnet",
            family: "sonnet",
            version: { major: 5, minor: 5 },
            efforts: ["low", "high"],
          },
        ],
  aliases: [],
  refreshing: false,
  default_model: "",
  default_effort: "",
})

export async function mount(
  fake: ReturnType<typeof fakeDrafts>,
  viMode = false,
  defaults: LaunchDefaults = { model: "", effort: "" },
  wide = true,
  page: {
    pickHistory?: PickChatHistory
    listHistory?: ListHistory
    fetchCommands?: FetchCommands
    fetchTrees?: FetchWorktrees
    fetchModels?: FetchHarnessModels
    login?: ClaudeLoginState
    /** The snapshot's row for draft c1 carries the Starred flag. */
    starred?: boolean
  } = {},
  workspaces: { name: string; order: number }[] = [],
) {
  const listeners = new Set<(address: string, type: string) => void>()
  setViMode(viMode)
  const claude_login = page.login && { state: page.login }
  const chat_drafts = page.starred
    ? [{ id: "c1", member_key: "chat-draft/c1", label: "x", workspace: "Default", starred: true }]
    : []
  const connState = { snapshot: { sessions: [], workspaces, claude_login, chat_drafts } }
  const connection = {
    refresh: () => {},
    getState: () => connState,
    subscribe: () => () => {},
    onEvent: (l: (address: string, type: string) => void) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
  } as unknown as Connection
  await act(async () => {
    renderThemed(
      <WideContext.Provider value={wide}>
        <ConfirmHost />
        <ConnectionContext.Provider value={connection}>
          <MemoryRouter initialEntries={["/chat-drafts/c1"]}>
            <Routes>
              <Route path="/epics" element={<Where />} />
              <Route path="/agents/*" element={<Where />} />
              <Route
                path="*"
                element={
                  <ChatDraftPage
                    id="c1"
                    drafts={fake.client}
                    fetchTrees={trees}
                    fetchDefaults={async () => defaults}
                    fetchModels={fakeModels}
                    {...page}
                  />
                }
              />
            </Routes>
          </MemoryRouter>
        </ConnectionContext.Provider>
      </WideContext.Provider>,
    )
  })
  return {
    emit: (type: string) =>
      act(async () => {
        for (const l of listeners) l("", type)
      }),
  }
}

export const brief = () => screen.getByRole("textbox", { name: "Brief" }) as HTMLTextAreaElement

/**
 * jsdom has no layout, and a zero-high card leaves the Brief's menu no room. Every box starts at the
 * viewport's top; a test moves the typed line through the returned sizes.
 */
export function stubBriefLayout() {
  const sizes = { card: 600, area: 500, line: 100 }
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
    // The textarea, or the vi editor's scroller.
    const bottom = this.matches("textarea, .cm-scroller") ? sizes.area : sizes.card
    return { top: 0, bottom } as DOMRect
  })
  vi.spyOn(Element.prototype, "clientHeight", "get").mockImplementation(() => sizes.card)
  // The vi editor's caret line; the textarea's comes from the offsets below.
  vi.spyOn(EditorView.prototype, "coordsAtPos").mockImplementation(() => ({
    left: 0,
    right: 0,
    top: sizes.line,
    bottom: sizes.line + 20,
  }))
  // jsdom has neither property, so there is nothing to spy on.
  const own = { offsetTop: () => sizes.line, offsetHeight: () => 20 }
  for (const [name, get] of Object.entries(own)) {
    Object.defineProperty(HTMLElement.prototype, name, { configurable: true, get })
  }
  const restore = () => {
    vi.restoreAllMocks()
    for (const name of Object.keys(own)) Reflect.deleteProperty(HTMLElement.prototype, name)
  }
  return { sizes, restore }
}

export const control = (name: string) =>
  screen.getByLabelText(name) as HTMLInputElement | HTMLSelectElement

/** Opens a combobox and clicks the option with this text. */
export const pick = (name: string, option: string) => {
  fireEvent.focus(control(name))
  fireEvent.click(screen.getByRole("option", { name: new RegExp(`^${option}`) }))
}
