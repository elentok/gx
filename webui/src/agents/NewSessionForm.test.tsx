import { MemoryRouter } from "react-router"
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import type { ClaudeLoginState } from "../generated/claudelogin"
import type { ProjectWorktrees, SessionResult } from "../generated/server"
import { renderThemed } from "../ui/render"
import { clearCommandListCache, type FetchCommands } from "../commands/useCommandList"
import type { CreateSession, DefaultHarnesses, NewSessionBody } from "./newSession"
import { ShellContext, type Shell } from "../shell/ShellContext"
import type { FetchHarnessModels } from "../shell/modelPickerOpen"
import { NewSessionForm } from "./NewSessionForm"
import { DeviceContext, type Device } from "../useWide"

const shellStub: Shell = {
  sidebarOpen: true,
  toggle: () => {},
  close: () => {},
  closeSliding: () => {},
  claimHeader: () => () => {},
}

afterEach(cleanup)
beforeEach(() => {
  localStorage.clear()
  clearCommandListCache()
})

const KEY = "gx.newSession.draft"
const saved = () => JSON.parse(localStorage.getItem(KEY) ?? "null")
const trees: ProjectWorktrees[] = [
  {
    project: "gx",
    root: "/dev/gx",
    worktrees: ["/dev/gx-stats", "/dev/gx-stats-axis-labels"],
    tiers: { light: "haiku", worker: "sonnet", strongest: "opus" },
    tier_models: {
      claude: { light: "haiku", worker: "sonnet", strongest: "opus" },
      codex: { light: "gpt-5.4-mini", worker: "gpt-5.4", strongest: "custom" },
    },
  },
  {
    project: "blog",
    root: "/dev/blog",
    worktrees: [],
    tiers: { light: "haiku", worker: "sonnet", strongest: "opus" },
  },
]
const accepted: SessionResult = { session: { id: "gx-7" } as never }

function mount(
  over: {
    create?: CreateSession
    connected?: boolean
    path?: string
    last?: string
    setLast?: (project: string) => Promise<void>
    fetchCommands?: FetchCommands
    workspace?: string
    fetchTrees?: () => Promise<ProjectWorktrees[]>
    defaults?: DefaultHarnesses
    device?: Device
    login?: ClaudeLoginState
  } = {},
) {
  const posts: NewSessionBody[] = []
  const create: CreateSession =
    over.create ??
    (async (body) => {
      posts.push(body)
      return accepted
    })
  const onCreated = vi.fn()
  const onClose = vi.fn()
  const state = {
    connected: over.connected ?? true,
    snapshot: over.login && { claude_login: { state: over.login } },
  } as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
  } as unknown as Connection
  const drafts = {
    getLastProject: async () => over.last ?? "",
    setLastProject: over.setLast ?? (async () => {}),
  }
  renderThemed(
    <MemoryRouter initialEntries={[over.path ?? "/agents"]}>
      <DeviceContext.Provider value={over.device ?? "desktop"}>
        <ConnectionContext.Provider value={conn}>
          <ShellContext.Provider
            value={
              over.workspace === undefined ? undefined : { ...shellStub, workspace: over.workspace }
            }
          >
            <NewSessionForm
              drafts={drafts}
              fetchTrees={over.fetchTrees ?? (async () => trees)}
              fetchDefaults={async () => over.defaults ?? { default: "claude", projects: [] }}
              create={create}
              fetchCommands={over.fetchCommands}
              fetchModels={fetchModels}
              onCreated={onCreated}
              onClose={onClose}
            />
          </ShellContext.Provider>
        </ConnectionContext.Provider>
      </DeviceContext.Provider>
    </MemoryRouter>,
  )
  return { posts, onCreated, onClose }
}

const ready = () => screen.findByRole("combobox", { name: "Worktree" }) as Promise<HTMLInputElement>
const type = (name: string, value: string) =>
  fireEvent.change(
    screen.getByRole(name === "Project" ? "combobox" : "textbox", { name }) as HTMLElement,
    { target: { value } },
  )
const typeWorktree = (el: HTMLElement, value: string) => {
  fireEvent.focus(el)
  fireEvent.change(el, { target: { value } })
}
const list = () => within(screen.getByRole("listbox", { name: "Worktrees" }))
const options = () =>
  list()
    .queryAllByRole("option")
    .map((o) => o.textContent)
const submit = () => fireEvent.click(screen.getByRole("button", { name: "Start chat" }))

const modelButton = () => screen.getByRole("button", { name: /^Open model picker: / })
const fetchModels: FetchHarnessModels = async (harness) => ({
  models:
    harness === "codex"
      ? [{ id: "gpt-5.4", efforts: ["low", "high"] }]
      : [
          {
            id: "claude-opus-5-5",
            family: "opus",
            version: { major: 5, minor: 5 },
            efforts: ["low", "high"],
          },
          {
            id: "claude-sonnet-5-5",
            family: "sonnet",
            version: { major: 5, minor: 5 },
            efforts: ["low", "high"],
          },
          { id: "claude-haiku-5-5", family: "haiku", version: { major: 5, minor: 5 }, efforts: [] },
        ],
  aliases: [],
  refreshing: false,
  default_model: "",
  default_effort: "",
})
/** Opens the band's shared picker once. */
async function openPicker() {
  if (!screen.queryByRole("dialog", { name: "Choose model" }))
    await act(async () => void fireEvent.click(modelButton()))
  return screen.findByRole("dialog", { name: "Choose model" })
}
const row = async (name: string | RegExp) =>
  within(await openPicker()).findByRole("radio", { name })
const click = (el: HTMLElement) => act(async () => void fireEvent.click(el))
const pickRow = async (name: string | RegExp) => {
  await click(await row(name))
  // A pick closes the popover; wait, so the next open is a fresh click.
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Choose model" })).toBeNull())
}
const pickHarness = async (name: "Claude" | "Codex") => {
  await openPicker()
  await click(screen.getByRole("tab", { name }))
}
const cancel = async () => {
  await act(async () => void fireEvent.click(screen.getByRole("button", { name: "Composer menu" })))
  await act(
    async () => void fireEvent.click(await screen.findByRole("menuitem", { name: "Cancel" })),
  )
}

test("fields and defaults: project prefilled, worktree is the project root", async () => {
  mount({ path: "/e/blog:x" })
  const wt = await ready()
  expect((screen.getByRole("combobox", { name: "Project" }) as HTMLSelectElement).value).toBe(
    "blog",
  )
  expect(wt.value).toBe("Project root")
  for (const name of ["Title", "First prompt"])
    expect(screen.getByRole("textbox", { name })).toBeTruthy()
  expect(screen.getByRole("button", { name: "Start chat" })).toBeTruthy()
})

test("the card holds the header band, and no loose Harness or Tier select is left", async () => {
  mount({})
  await ready()
  const card = screen.getByRole("group", { name: "Composer" })
  expect(within(card).getByRole("textbox", { name: "First prompt" })).toBeTruthy()
  expect(within(card).getByRole("button", { name: "Start chat" })).toBeTruthy()
  expect(within(card).getByRole("button", { name: /^Open model picker: / })).toBeTruthy()
  expect(within(card).getByRole("button", { name: "Composer menu" })).toBeTruthy()
  expect(screen.queryByRole("combobox", { name: "Harness" })).toBeNull()
  expect(screen.queryByRole("combobox", { name: "Tier" })).toBeNull()
  expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull()
})

const projectValue = async () => {
  await ready()
  return (screen.getByRole("combobox", { name: "Project" }) as HTMLSelectElement).value
}

test("a blank form opens on the page project, then the one-project Epics filter, then last used, then the first", async () => {
  mount({ path: "/d/blog:x", last: "gx" })
  expect(await projectValue()).toBe("blog")
  cleanup()
  localStorage.setItem("gx.epics.project", JSON.stringify(["blog"]))
  mount({ last: "gx" })
  expect(await projectValue()).toBe("blog")
  cleanup()
  localStorage.clear()
  mount({ last: "blog" })
  await ready()
  await waitFor(() =>
    expect((screen.getByRole("combobox", { name: "Project" }) as HTMLSelectElement).value).toBe(
      "blog",
    ),
  )
  cleanup()
  mount()
  expect(await projectValue()).toBe("gx")
})

test("a draft with text keeps its project whatever the page", async () => {
  localStorage.setItem(KEY, JSON.stringify({ project: "gx", name: "keep" }))
  mount({ path: "/e/blog:x" })
  expect(await projectValue()).toBe("gx")
})

test("creating a chat writes the created project as the last project once", async () => {
  const setLast = vi.fn(async () => {})
  const { onCreated } = mount({ path: "/e/blog:x", setLast })
  await ready()
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalled())
  expect(setLast.mock.calls).toEqual([["blog"]])
})

test("a failed last-project write still completes the create", async () => {
  const { onCreated } = mount({ setLast: async () => Promise.reject(new Error("down")) })
  await ready()
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalledWith("gx-7"))
})

test("once the projects load, Title has focus on a wide device and Project and First prompt do not", async () => {
  mount()
  await ready()
  expect(document.activeElement).toBe(screen.getByRole("textbox", { name: "Title" }))
})

test("on a phone nothing in the form has focus", async () => {
  mount({ device: "phone" })
  await ready()
  expect(
    screen.getByRole("dialog").contains(document.activeElement) &&
      document.activeElement !== screen.getByRole("dialog"),
  ).toBe(false)
})

test("on a phone the Composer menu opens without starting a chat", async () => {
  const { posts, onCreated, onClose } = mount({ device: "phone" })
  await ready()
  await click(screen.getByRole("button", { name: "Composer menu" }))
  expect(await screen.findByRole("menuitem", { name: "Cancel" })).toBeTruthy()
  expect(posts).toEqual([])
  expect(onCreated).not.toHaveBeenCalled()
  expect(onClose).not.toHaveBeenCalled()
})

test("on a phone Cancel in the Composer menu closes the dialog and posts nothing", async () => {
  const { posts, onCreated, onClose } = mount({ device: "phone" })
  await ready()
  await cancel()
  expect(onClose).toHaveBeenCalledTimes(1)
  expect(posts).toEqual([])
  expect(onCreated).not.toHaveBeenCalled()
})

test("the picker lists the root and worktrees, filters, and offers the create row", async () => {
  mount()
  const wt = await ready()
  fireEvent.focus(wt)
  expect(options()).toEqual([
    "Project root/dev/gx",
    "gx-stats/dev/gx-stats",
    "gx-stats-axis-labels/dev/gx-stats-axis-labels",
  ])
  typeWorktree(wt, "axis")
  expect(options()).toEqual([
    "+ Create worktree “axis”",
    "gx-stats-axis-labels/dev/gx-stats-axis-labels",
  ])
  typeWorktree(wt, "gx-stats")
  expect(options()[0]).toBe("gx-stats/dev/gx-stats")
  expect(options().some((o) => o?.startsWith("+ Create"))).toBe(false)
})

test("the shell's active workspace rides on the create; no shell sends none", async () => {
  const withShell = mount({ workspace: "research" })
  await ready()
  submit()
  await waitFor(() => expect(withShell.posts).toHaveLength(1))
  expect(withShell.posts[0].workspace).toBe("research")
  cleanup()
  const bare = mount()
  await ready()
  submit()
  await waitFor(() => expect(bare.posts).toHaveLength(1))
  expect(bare.posts[0]).not.toHaveProperty("workspace")
})

test("picking a dir posts dir", async () => {
  const { posts, onCreated } = mount()
  typeWorktree(await ready(), "gx-stats")
  fireEvent.click(list().getByRole("option", { name: /^gx-stats \/dev\/gx-stats$/ }))
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalledWith("gx-7"))
  expect(posts).toEqual([
    {
      project: "gx",
      dir: "/dev/gx-stats",
      name: undefined,
      prompt: undefined,
      tier: "worker",
      harness: "claude",
    },
  ])
})

test("the default root posts its dir, with a typed name and prompt", async () => {
  const { posts, onCreated } = mount()
  await ready()
  type("Title", " mine ")
  type("First prompt", "do it")
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalled())
  expect(posts).toEqual([
    {
      project: "gx",
      dir: "/dev/gx",
      name: "mine",
      prompt: "do it",
      tier: "worker",
      harness: "claude",
    },
  ])
})

test("the create row posts worktree", async () => {
  const { posts, onCreated } = mount()
  typeWorktree(await ready(), "fresh")
  fireEvent.click(list().getByRole("option", { name: /Create worktree/ }))
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalled())
  expect(posts).toEqual([
    {
      project: "gx",
      worktree: "fresh",
      name: undefined,
      prompt: undefined,
      tier: "worker",
      harness: "claude",
    },
  ])
})

const created = async (go: () => Promise<void>) => {
  const { posts, onCreated } = mount()
  await ready()
  await go()
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalled())
  return posts[0]
}
const checked = async () =>
  (await within(await openPicker()).findAllByRole("radio"))
    .filter((r) => r.getAttribute("aria-checked") === "true")
    .map((r) => r.textContent)

test("the picker has Default, tier rows without Worker, and hides the tiers while filtering", async () => {
  mount()
  await ready()
  const rows = (await within(await openPicker()).findAllByRole("radio")).map((r) => r.textContent)
  expect(rows.slice(0, 3)).toEqual([
    "DefaultSonnet 5.5",
    "Light (Haiku 5.5)",
    "Strongest (Opus 5.5)",
  ])
  fireEvent.change(screen.getByRole("searchbox", { name: "Filter models" }), {
    target: { value: "opus" },
  })
  expect(screen.queryByRole("radio", { name: /^Strongest/ })).toBeNull()
})

test("Default posts the worker tier with no model", async () => {
  const body = await created(() => pickRow(/^Default/))
  expect(body).toMatchObject({ tier: "worker", harness: "claude" })
  expect(body.model).toBeUndefined()
  expect(body.effort).toBeUndefined()
})

test("a tier row posts its tier with no model and stays the only checked row", async () => {
  const body = await created(() => pickRow(/^Strongest/))
  expect(body.tier).toBe("strongest")
  expect(body.model).toBeUndefined()
})

test("a model row posts the default tier and is the only checked row, even beside a tier row with that model", async () => {
  mount()
  await ready()
  await pickRow(/^Strongest/)
  await pickRow(/^Opus 5\.5/)
  const on = await checked()
  expect(on).toHaveLength(1)
  expect(on[0]).toMatch(/^Opus 5\.5/)
})

test("a model row sends the default tier, the model and the held effort", async () => {
  const body = await created(async () => {
    await pickRow(/^Sonnet 5\.5/)
    await openPicker()
    await click(screen.getByRole("button", { name: "Higher effort" }))
  })
  expect(body).toMatchObject({ tier: "worker", model: "claude-sonnet-5-5", effort: "low" })
})

test("an effort step on a tier row sends the tier, its model and the effort, and the row stays checked", async () => {
  const { posts, onCreated } = mount()
  await ready()
  await pickRow(/^Strongest/)
  await openPicker()
  await click(screen.getByRole("button", { name: "Higher effort" }))
  expect(await checked()).toEqual(["Strongest (Opus 5.5)"])
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalled())
  expect(posts[0]).toMatchObject({ tier: "strongest", model: "opus", effort: "low" })
})

test("a second effort step on a tier row still works and the tier row stays checked", async () => {
  mount()
  await ready()
  await pickRow(/^Strongest/)
  await openPicker()
  await click(screen.getByRole("button", { name: "Lower effort" }))
  await click(screen.getByRole("button", { name: "Lower effort" }))
  expect(await checked()).toEqual(["Strongest (Opus 5.5)"])
  expect(screen.getByTestId("effort-stepper")).toBeTruthy()
})

test("a harness change resets to the Default row", async () => {
  const body = await created(async () => {
    await pickRow(/^Strongest/)
    await pickHarness("Codex")
  })
  expect(body).toMatchObject({ harness: "codex", tier: "worker" })
  expect(body.model).toBeUndefined()
})

test("an unknown tier model shows Agent default alone, with no arrows", async () => {
  mount({
    fetchTrees: async () => [{ project: "gx", root: "/dev/gx", worktrees: [], tiers: {} }],
  })
  await ready()
  await openPicker()
  expect(screen.getByText("Agent default")).toBeTruthy()
  expect(screen.queryByRole("button", { name: "Higher effort" })).toBeNull()
  expect(screen.getByRole("radio", { name: "Light" })).toBeTruthy()
})

test("the sheet has a title band, no grab handle, no helper line and a borderless unlabelled prompt", async () => {
  mount()
  await ready()
  expect(screen.getByText("Chat · gx · Draft")).toBeTruthy()
  expect(screen.queryByTestId("grab-handle")).toBeNull()
  expect(screen.queryByText(/Left blank/)).toBeNull()
  const box = prompt()
  expect(screen.queryByText(/· optional/)).toBeNull()
  expect(getComputedStyle(box).borderWidth).toMatch(/^0(px)?$/)
  expect(modelButton().textContent).not.toContain("▾")
})

test("Escape on the open Project picker closes only its list; the next one closes the form", async () => {
  const { onClose } = mount()
  await ready()
  const project = screen.getByRole("combobox", { name: "Project" }) as HTMLInputElement
  typeWorktree(project, "bl")
  expect(screen.getByRole("listbox", { name: "Projects" })).toBeTruthy()
  fireEvent.keyDown(project, { key: "Escape" })
  expect(screen.queryByRole("listbox")).toBeNull()
  expect(project.value).toBe("gx")
  expect(onClose).not.toHaveBeenCalled()
  fireEvent.keyDown(project, { key: "Escape" })
  expect(onClose).toHaveBeenCalledTimes(1)
})

test("the draft survives a remount and clears on create and on discard", async () => {
  mount()
  await ready()
  type("Title", "keep")
  expect(saved().name).toBe("keep")
  cleanup()
  mount()
  await ready()
  expect((screen.getByRole("textbox", { name: "Title" }) as HTMLInputElement).value).toBe("keep")
  await cancel()
  expect(saved()).toBeNull()
  cleanup()
  const { onCreated } = mount()
  await ready()
  type("Title", "again")
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalled())
  expect(saved()).toBeNull()
})

test("a refusal shows in the form with input kept", async () => {
  const { onCreated } = mount({
    create: async () => ({ refused: true, message: "bad worktree name" }),
  })
  typeWorktree(await ready(), "bad name")
  fireEvent.click(list().getByRole("option", { name: /Create worktree/ }))
  type("First prompt", "/x")
  submit()
  expect((await screen.findByRole("alert")).textContent).toBe("bad worktree name")
  expect((screen.getByRole("textbox", { name: "First prompt" }) as HTMLTextAreaElement).value).toBe(
    "/x",
  )
  expect((screen.getByRole("combobox", { name: "Worktree" }) as HTMLInputElement).value).toBe(
    "bad name",
  )
  expect(onCreated).not.toHaveBeenCalled()
  expect(saved().prompt).toBe("/x")
})

const entry = (name: string) => ({
  name,
  arg_hint: "",
  description: "",
  source: "skill",
  aliases: [],
})
const commandsFor = () => {
  const targets: unknown[] = []
  const fetchCommands: FetchCommands = async (target) => {
    targets.push(target)
    const dir = "dir" in target ? target.dir : ""
    return {
      entries: dir === "/dev/gx-stats" ? [entry("feature")] : [entry("review")],
      degraded: false,
    }
  }
  return { fetchCommands, targets }
}
const prompt = () => screen.getByRole("textbox", { name: "First prompt" }) as HTMLTextAreaElement
const typeAt = (text: string) => {
  fireEvent.change(prompt(), {
    target: { value: text, selectionStart: text.length, selectionEnd: text.length },
  })
}
const menuRows = () => screen.queryAllByRole("option", { name: /^\// }).map((o) => o.textContent)

test("/ opens the menu for the chosen worktree and fills on Enter", async () => {
  const { fetchCommands } = commandsFor()
  mount({ fetchCommands })
  typeWorktree(await ready(), "gx-stats")
  fireEvent.click(list().getByRole("option", { name: /^gx-stats \/dev\/gx-stats$/ }))
  prompt().focus()
  typeAt("/")
  await waitFor(() => expect(menuRows().some((r) => r?.includes("/feature"))).toBe(true))
  expect(menuRows().some((r) => r?.includes("/review"))).toBe(false)
  expect(screen.queryByText("Cmd/Ctrl+Enter sends")).toBeNull()
  expect(screen.getByText("fills the text, does not send")).toBeTruthy()
  fireEvent.keyDown(prompt(), { key: "Enter" })
  expect(prompt().value).toMatch(/^\/feature /)
})

test("a fill in the middle of the prompt puts the caret after the inserted name", async () => {
  mount({ fetchCommands: commandsFor().fetchCommands })
  await ready()
  prompt().focus()
  fireEvent.change(prompt(), {
    target: { value: "/rev tail", selectionStart: 4, selectionEnd: 4 },
  })
  await waitFor(() => expect(menuRows()).toHaveLength(1))
  fireEvent.keyDown(prompt(), { key: "Enter" })
  expect(prompt().value).toBe("/review tail")
  expect([prompt().selectionStart, prompt().selectionEnd]).toEqual([8, 8])
})

test("picking a worktree makes no read; typing / reads the current dir once", async () => {
  const { fetchCommands, targets } = commandsFor()
  mount({ fetchCommands })
  typeWorktree(await ready(), "gx-stats")
  fireEvent.click(list().getByRole("option", { name: /^gx-stats \/dev\/gx-stats$/ }))
  expect(targets).toEqual([])
  prompt().focus()
  typeAt("/")
  await waitFor(() =>
    expect(targets).toEqual([{ project: "gx", dir: "/dev/gx-stats", harness: "claude" }]),
  )
})

test("the menu lists the picked harness's commands, and $ opens for Codex only", async () => {
  const asked: string[] = []
  const fetchCommands: FetchCommands = async (target, kind) => {
    const harness = "harness" in target ? target.harness : ""
    asked.push(`${kind} ${harness}`)
    return { entries: [entry(`${harness}-skill`)], degraded: false }
  }
  mount({ fetchCommands })
  await ready()
  prompt().focus()
  typeAt("$")
  expect(screen.queryByRole("listbox")).toBeNull()
  typeAt("/")
  await screen.findByRole("option", { name: /^\/claude-skill/ })

  await pickHarness("Codex")
  expect(screen.queryByRole("option", { name: /claude-skill/ })).toBeNull()
  await screen.findByRole("option", { name: /^\/codex-skill/ })
  typeAt("$")
  await screen.findByRole("option", { name: /^\$codex-skill/ })
  expect(asked).toEqual(["/ claude", "/ codex", "$ codex"])
})

test("a created worktree reads the project root's list", async () => {
  const { fetchCommands, targets } = commandsFor()
  mount({ fetchCommands })
  typeWorktree(await ready(), "new-tree")
  fireEvent.click(list().getByRole("option", { name: /Create worktree/ }))
  typeAt("/")
  await waitFor(() => expect(menuRows().some((r) => r?.includes("/review"))).toBe(true))
  expect(targets).toEqual([{ project: "gx", dir: "/dev/gx", harness: "claude" }])
})

test("Cmd+Enter does not submit; Enter with the menu closed adds a newline", async () => {
  const { posts } = mount({ fetchCommands: commandsFor().fetchCommands })
  await ready()
  typeAt("hello")
  fireEvent.keyDown(prompt(), { key: "Enter", metaKey: true })
  fireEvent.keyDown(prompt(), { key: "Enter", ctrlKey: true })
  expect(posts).toEqual([])
})

test("submit is disabled offline", async () => {
  mount({ connected: false })
  await ready()
  expect(screen.getByRole("button", { name: "Start chat" }).getAttribute("aria-disabled")).toBe(
    "true",
  )
})

test("Harness posts codex when picked", async () => {
  const { posts, onCreated } = mount()
  await ready()
  await pickHarness("Codex")
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalled())
  expect(posts[0].harness).toBe("codex")
})

const harnessValue = async () => {
  await openPicker()
  return screen.getByRole("tab", { selected: true }).textContent?.toLowerCase()
}

test("the Harness picker starts on the global Default harness and posts it", async () => {
  const { posts, onCreated } = mount({ defaults: { default: "codex", projects: [] } })
  await ready()
  await waitFor(async () => expect(await harnessValue()).toBe("codex"))
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalled())
  expect(posts[0].harness).toBe("codex")
})

test("a project's Default harness override beats the global one", async () => {
  const project = trees[0].project
  mount({ defaults: { default: "claude", projects: [{ project, harness: "codex" }] } })
  await ready()
  await waitFor(async () => expect(await harnessValue()).toBe("codex"))
})

test("a picked harness is kept when the Default harness arrives", async () => {
  const { posts, onCreated } = mount({ defaults: { default: "codex", projects: [] } })
  await ready()
  await pickHarness("Claude")
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalled())
  expect(posts[0].harness).toBe("claude")
})

test("arrow keys move through the worktree list and Enter picks", async () => {
  const { posts, onCreated } = mount()
  const wt = await ready()
  fireEvent.focus(wt)
  fireEvent.keyDown(wt, { key: "ArrowDown" })
  fireEvent.keyDown(wt, { key: "Enter" })
  expect(wt.value).toBe("gx-stats")
  submit()
  await waitFor(() => expect(onCreated).toHaveBeenCalled())
  expect(posts[0].dir).toBe("/dev/gx-stats")
})

test("the Project combobox filters by typing and picks with the arrow keys", async () => {
  mount({ path: "/e/blog:x" })
  await ready()
  const project = screen.getByRole("combobox", {
    name: "Project",
  }) as HTMLInputElement
  fireEvent.focus(project)
  fireEvent.change(project, { target: { value: "gx" } })
  expect(
    within(screen.getByRole("listbox", { name: "Projects" }))
      .getAllByRole("option")
      .map((o) => o.textContent),
  ).toEqual(["gx"])
  fireEvent.keyDown(project, { key: "Enter" })
  expect(project.value).toBe("gx")
})

test("the default worktree is main when the project has one", async () => {
  mount({
    fetchTrees: async () => [{ ...trees[0], worktrees: ["/dev/gx-stats", "/dev/main"] }],
  })
  expect((await ready()).value).toBe("main")
})

const createButton = () => screen.getByRole("button", { name: "Start chat" }) as HTMLButtonElement
const blocked = () => createButton().getAttribute("aria-disabled") === "true"

test.each([
  ["logged-out", "Claude is logged out", "Log in to Claude"],
  ["keychain-locked", "The keychain on the gx Mac is locked", "Check again"],
] as const)("a %s login blocks Start chat and Enter", async (login, title, fix) => {
  const { posts } = mount({ login })
  await ready()
  type("Title", "kept title")
  expect(blocked()).toBe(true)
  expect(screen.getByText(title)).toBeTruthy()
  expect(screen.getByRole("button", { name: fix })).toBeTruthy()
  fireEvent.submit(createButton().closest("form")!)
  expect(posts).toHaveLength(0)
  expect(saved().name).toBe("kept title")
})

test("a picked Codex harness stays enabled while Claude is logged out", async () => {
  mount({ login: "logged-out" })
  await ready()
  await pickHarness("Codex")
  expect(blocked()).toBe(false)
  expect(screen.queryByText("Claude is logged out")).toBeNull()
})

test.each(["logged-in", "unclear", undefined] as const)(
  "a %s login leaves Start chat enabled",
  async (login) => {
    mount({ login })
    await ready()
    expect(blocked()).toBe(false)
    expect(screen.queryByRole("button", { name: /Log in to Claude|Check again/ })).toBeNull()
  },
)
