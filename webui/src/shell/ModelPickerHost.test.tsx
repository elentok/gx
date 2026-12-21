import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import type { ReactNode } from "react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { session } from "../agents/agentsTestKit"
import { BLOCKED_LOGINS, OPEN_LOGINS } from "../claude/claudeTestKit"
import type { ClaudeLoginState } from "../generated/claudelogin"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { postOpenDesign, postResumeSession } from "../design/open"
import type { SessionInfo, SessionModelRow, SessionModelsResponse } from "../generated/server"
import { modelName } from "../modelName"
import { renderThemed } from "../ui/render"
import { ModelName } from "../design/ModelName"
import { ModelPickerHost, POPOVER_GUTTER } from "./ModelPickerHost"
import { closeModelPicker, openModelPicker } from "./modelPickerOpen"
import { buildGroups, effortFor } from "./modelPickerList"

afterEach(() => {
  closeModelPicker()
  cleanup()
})

const row = (id: string, over: Partial<SessionModelRow> = {}): SessionModelRow => ({
  id,
  efforts: ["low", "medium", "high"],
  ...over,
})
const list = (...models: SessionModelRow[]): SessionModelsResponse => ({
  models,
  aliases: [],
  refreshing: false,
  default_model: "",
  default_effort: "",
})

const chat = (over: Partial<SessionInfo> = {}): SessionInfo => ({
  ...session("s1", "gamma"),
  harness: "codex",
  model: "gpt-5.5-sol",
  effort: "high",
  status: { state: "idle" },
  ...over,
})

const MODELS = list(
  row("gpt-5.5-sol", {
    current: true,
    family: "sol",
    version: { major: 5, minor: 5 },
    latest: "gpt-6.1-sol",
  }),
  row("gpt-6.1-sol", {
    family: "sol",
    version: { major: 6, minor: 1 },
    efforts: ["low", "high", "xhigh"],
    switch_effort: "high",
  }),
  row("gpt-6-luna", { family: "luna", version: { major: 6, minor: 0 } }),
  row("mystery"),
)

// The picker reads the live session from the connection; an empty snapshot keeps the opened one.
function renderHost(beside?: ReactNode, login?: ClaudeLoginState) {
  const state = {
    snapshot: { sessions: [], ...(login ? { claude_login: { state: login } } : {}) },
    connected: true,
  } as unknown as ConnectionState
  const conn = {
    getState: () => state,
    subscribe: () => () => {},
    onEvent: () => () => {},
  } as unknown as Connection
  renderThemed(
    <ConnectionContext.Provider value={conn}>
      {beside}
      <ModelPickerHost />
    </ConnectionContext.Provider>,
  )
}

function open(
  over: Partial<SessionInfo> = {},
  models: SessionModelsResponse | null = MODELS,
  login?: ClaudeLoginState,
) {
  const switchModel = vi.fn(async () => ({}))
  renderHost(undefined, login)
  act(() =>
    openModelPicker({
      session: chat(over),
      fetchModels: async () => models,
      switchModel,
    }),
  )
  return switchModel
}

const names = () => screen.getAllByRole("radio", { name: /GPT|mystery/i }).map((r) => r.textContent)
const switchButton = () => screen.getByRole("button", { name: "Switch" }) as HTMLButtonElement

/** Picks a model other than the current one, so only the login can hold the switch back. */
async function pickOther(harness: string, login?: ClaudeLoginState) {
  const switchModel = open({ harness }, MODELS, login)
  // Only a Codex chat words the id as "GPT-6.1-Sol".
  const other = await screen.findByRole("radio", { name: /gpt-6\.1-sol/i })
  fireEvent.click(other)
  return { switchModel, other }
}

describe("the Claude login", () => {
  test.each(BLOCKED_LOGINS)(
    "%s disables Switch and Enter, with the note in place of the resume line",
    async (login, title, fix) => {
      const switchModel = open({ harness: "claude", status: { state: "exited" } }, MODELS, login)
      const other = await screen.findByRole("radio", { name: /gpt-6\.1-sol/i })
      expect(screen.getByText(title)).toBeTruthy()
      expect(screen.queryByText("Resume the session to switch.")).toBeNull()
      expect(screen.getByRole("button", { name: fix })).toBeTruthy()
      expect(switchButton().disabled).toBe(true)
      fireEvent.submit(other.closest("form")!)
      expect(switchModel).not.toHaveBeenCalled()
    },
  )

  test.each(BLOCKED_LOGINS)("%s blocks an idle chat's switch", async (login) => {
    const { switchModel, other } = await pickOther("claude", login)
    expect(switchButton().disabled).toBe(true)
    fireEvent.submit(other.closest("form")!)
    expect(switchModel).not.toHaveBeenCalled()
  })

  test.each(OPEN_LOGINS)("a %s login leaves Switch enabled", async (login) => {
    await pickOther("claude", login)
    expect(switchButton().disabled).toBe(false)
  })

  test("a Codex chat switches while Claude is logged out", async () => {
    await pickOther("codex", "logged-out")
    expect(switchButton().disabled).toBe(false)
    expect(screen.queryByText("Claude is logged out")).toBeNull()
  })
})

describe("the list", () => {
  test("groups by family newest first, models newest first, Other last", async () => {
    open()
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(names()).toEqual([
      expect.stringContaining("GPT-6.1-Sol"),
      expect.stringContaining("GPT-5.5-Sol"),
      expect.stringContaining("GPT-6-Luna"),
      expect.stringContaining("mystery"),
    ])
  })

  test("tags the current and the outdated model, and selects the current one", async () => {
    open()
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    const cur = screen.getByRole("radio", { name: /GPT-5.5-Sol/ })
    expect(cur.getAttribute("aria-checked")).toBe("true")
    expect(cur.textContent).toContain("current")
    expect(cur.textContent).toContain("newer available")
    expect(screen.getByRole("radio", { name: /mystery/ }).textContent).not.toContain("current")
  })

  test("a missing list shows only the current model", async () => {
    open({}, null)
    await screen.findByRole("radio", { name: /GPT-5.5-Sol/ })
    expect(screen.getAllByRole("radio", { name: /GPT/ })).toHaveLength(1)
  })

  test("a family orders by its newest version, ties alphabetical", () => {
    const groups = buildGroups(
      list(
        row("b", { family: "beta", version: { major: 2, minor: 0 } }),
        row("a", { family: "alpha", version: { major: 2, minor: 0 } }),
        row("c", { family: "gamma", version: { major: 3, minor: 0 } }),
      ),
      chat(),
    )
    expect(groups.map((g) => g.family)).toEqual(["gamma", "alpha", "beta", undefined])
  })
})

describe("filter and focus", () => {
  test("opens with the filter focused and typing filters fuzzily", async () => {
    open()
    const filter = await screen.findByRole("searchbox", { name: "Filter models" })
    // The filter renders before the list is fetched; only the fetched list holds the Luna row.
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(document.activeElement).toBe(filter)
    fireEvent.change(filter, { target: { value: "lna" } })
    expect(names()).toEqual([expect.stringContaining("GPT-6-Luna")])
  })
})

describe("the look", () => {
  test("the harness reads Claude Code and the Effort label sits on its own line above the control", async () => {
    open({ harness: "claude" })
    await screen.findByRole("radio", { name: "high" })
    expect(screen.getByTestId("harness-row").textContent).toBe("HarnessClaude Code")
    const label = screen.getByText("Effort")
    const control = screen.getByRole("radiogroup", { name: "Effort" })
    expect(label.parentElement).toBe(control.parentElement)
    expect(getComputedStyle(label.parentElement as HTMLElement).flexDirection).toBe("column")
  })
})

describe("the popover placement", () => {
  test("with the model button low in the viewport, it opens above it with the caret", async () => {
    const band = document.createElement("div")
    band.dataset.mockPart = "session-header"
    const button = document.createElement("button")
    button.dataset.modelButton = "s1"
    band.append(button)
    document.body.append(band)
    const rect = { top: 700, bottom: 730, left: 100, right: 360, width: 260, height: 30 } as DOMRect
    band.getBoundingClientRect = () => rect
    try {
      open({ harness: "claude" })
      const dialog = await screen.findByRole("dialog", { name: "Switch model" })
      const positioner = dialog.parentElement as HTMLElement
      await waitFor(() => expect(dialog.getAttribute("data-placement")).toMatch(/^top/))
      expect(positioner.querySelector("[data-part=arrow]")).not.toBeNull()
    } finally {
      band.remove()
    }
  })
})

describe("the mock's look", () => {
  test("the popover sits 10px above the band: the gutter plus the arrow's 6px", () => {
    expect(POPOVER_GUTTER + 6).toBe(10)
  })

  test("the footer model button is plain: no underline on hover and no icon", () => {
    const { container } = renderThemed(
      <ModelName session={chat()} text="Sonnet" switching={false} />,
    )
    const button = container.querySelector("[data-model-button]") as HTMLElement
    expect(button.querySelector("svg")).toBeNull()
    const own = button.className.split(" ").filter(Boolean)
    const css = [...document.querySelectorAll("style")].map((s) => s.textContent).join("")
    const rules = css.match(/[^{}]+\{[^{}]*\}/g) ?? []
    const mine = rules.filter((r) => own.some((c) => r.includes(`.${c}`)))
    expect(mine.length).toBeGreaterThan(0)
    expect(mine.join("")).not.toMatch(/text-decoration[^;}]*underline/)
  })
})

describe("effort", () => {
  test("starts on the session's effort and shows only the model's own efforts", async () => {
    open()
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(screen.getByRole("radio", { name: "high" }).getAttribute("aria-checked")).toBe("true")
    expect(screen.queryByRole("radio", { name: "xhigh" })).toBeNull()
  })

  test.each([
    ["listed wanted is kept", ["low", "high"], undefined, "high", "claude", "high"],
    ["route default wins", ["low", "xhigh"], "xhigh", "high", "claude", "xhigh"],
    [
      "Claude takes the nearest lower",
      ["low", "medium", "xhigh"],
      undefined,
      "high",
      "claude",
      "medium",
    ],
    [
      "Claude takes the lowest when none is lower",
      ["high", "xhigh"],
      undefined,
      "low",
      "claude",
      "high",
    ],
    [
      "Codex without a default takes the lowest",
      ["medium", "high"],
      undefined,
      "xhigh",
      "codex",
      "medium",
    ],
    ["empty wanted stays empty", ["low", "high"], "high", "", "claude", ""],
    ["no effort control", [], undefined, "high", "claude", ""],
  ])("effortFor: %s", (_n, efforts, defaultEffort, wanted, harness, want) => {
    const base = { id: "m", label: "m" as never, current: false, outdated: false }
    expect(effortFor({ ...base, efforts, defaultEffort }, wanted, harness)).toBe(want)
  })

  test("an empty session effort keeps Switch disabled and sends no effort until one is picked", async () => {
    const switchModel = open({ effort: "" })
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(switchButton().disabled).toBe(true)
    fireEvent.click(screen.getByRole("radio", { name: /GPT-6.1-Sol/ }))
    expect(switchButton().disabled).toBe(false)
    fireEvent.click(switchButton())
    await waitFor(() => expect(switchModel).toHaveBeenCalledOnce())
    expect(switchModel).toHaveBeenCalledExactlyOnceWith(
      expect.not.objectContaining({ effort: expect.anything() }),
    )
  })

  test("a running switch blocks the picker even when the state is idle", async () => {
    open({ switching_model: "gpt-5.5-sol", switching_back: true })
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(switchButton().disabled).toBe(true)
    expect(screen.getByRole("status").textContent).toContain("working")
  })

  test("Sonnet 5.5 shows the Effort row with the session effort selected", async () => {
    open(
      { harness: "claude", model: "claude-sonnet-5-5", effort: "medium" },
      list(row("claude-sonnet-5-5", { current: true, family: "sonnet" })),
    )
    await screen.findByRole("radio", { name: /Sonnet 5.5/ })
    expect(screen.getByRole("radiogroup", { name: "Effort" })).toBeTruthy()
    expect(screen.getByRole("radio", { name: "medium" }).getAttribute("aria-checked")).toBe("true")
  })

  test("a model with no effort control shows none", async () => {
    open({}, list(row("gpt-5.5-sol", { current: true, efforts: [] })))
    await screen.findByRole("radio", { name: /GPT-5.5-Sol/ })
    expect(screen.queryByText("Effort")).toBeNull()
  })
})

describe("switching", () => {
  test("Switch is disabled until the model or the effort differs", async () => {
    open()
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(switchButton().disabled).toBe(true)
    fireEvent.click(screen.getByRole("radio", { name: "medium" }))
    expect(switchButton().disabled).toBe(false)
    fireEvent.click(screen.getByRole("radio", { name: "high" }))
    expect(switchButton().disabled).toBe(true)
    fireEvent.click(screen.getByRole("radio", { name: /GPT-6.1-Sol/ }))
    expect(switchButton().disabled).toBe(false)
  })

  test("arrow keys move the model and the effort, Enter sends the full id and closes", async () => {
    const switchModel = open()
    const filter = await screen.findByPlaceholderText("Filter models…")
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    fireEvent.keyDown(filter, { key: "ArrowUp" })
    fireEvent.keyDown(filter, { key: "ArrowLeft" })
    fireEvent.submit(filter.closest("form")!)
    await waitFor(() => expect(screen.queryByPlaceholderText("Filter models…")).toBeNull())
    expect(switchModel).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ id: "s1", model: "gpt-6.1-sol", effort: "low" }),
    )
  })

  test("Esc closes and sends nothing", async () => {
    const switchModel = open()
    const filter = await screen.findByPlaceholderText("Filter models…")
    fireEvent.keyDown(filter, { key: "Escape" })
    expect(screen.queryByPlaceholderText("Filter models…")).toBeNull()
    expect(switchModel).not.toHaveBeenCalled()
  })

  describe.each([
    ["popover", "s1", true],
    ["centred sheet", "other", false],
  ])("anchoring: %s", (_, buttonOf, anchored) => {
    const setup = () => {
      const switchModel = vi.fn(async () => ({}))
      renderHost(
        <button type="button" data-model-button={buttonOf}>
          model
        </button>,
      )
      act(() => openModelPicker({ session: chat(), fetchModels: async () => MODELS, switchModel }))
      return switchModel
    }

    test("shows the arrow only when the same session's button is on the page", async () => {
      setup()
      await screen.findByPlaceholderText("Filter models…")
      expect(!!document.querySelector("[data-part=arrow]")).toBe(anchored)
      expect(document.querySelector('[aria-modal="true"]') === null).toBe(anchored)
    })

    test("arrows, Enter and Esc work", async () => {
      const switchModel = setup()
      const filter = await screen.findByPlaceholderText("Filter models…")
      await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
      fireEvent.keyDown(filter, { key: "ArrowUp" })
      fireEvent.keyDown(filter, { key: "ArrowLeft" })
      fireEvent.submit(filter.closest("form")!)
      await waitFor(() => expect(screen.queryByPlaceholderText("Filter models…")).toBeNull())
      expect(switchModel).toHaveBeenCalledExactlyOnceWith(
        expect.objectContaining({ model: "gpt-6.1-sol", effort: "low" }),
      )
      act(() => openModelPicker({ session: chat(), fetchModels: async () => MODELS, switchModel }))
      fireEvent.keyDown(await screen.findByPlaceholderText("Filter models…"), { key: "Escape" })
      await waitFor(() => expect(screen.queryByPlaceholderText("Filter models…")).toBeNull())
      expect(switchModel).toHaveBeenCalledTimes(1)
    })
  })

  test("a refusal shows inside the open dialog", async () => {
    const switchModel = vi.fn(async () => ({ refused: true, message: "Not idle" }))
    renderHost()
    act(() => openModelPicker({ session: chat(), fetchModels: async () => MODELS, switchModel }))
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    fireEvent.click(switchButton())
    expect(await screen.findByText("Not idle")).toBeTruthy()
    expect(screen.getByPlaceholderText("Filter models…")).toBeTruthy()
  })
})

describe("token cost warning", () => {
  const WARNING =
    "Changing the model costs tokens. The whole chat is sent again at the new model's price."

  test("a chat with history shows it and the Switch button stays enabled", async () => {
    open({ has_history: true })
    expect(await screen.findByText(WARNING)).toBeTruthy()
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    expect(switchButton().disabled).toBe(false)
  })

  test("a chat with no turns shows nothing", async () => {
    open()
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(screen.queryByText(WARNING)).toBeNull()
  })
})

describe("a Codex v1 refusal", () => {
  const refusal = (role: string) => ({
    refused: true,
    reason: "codex-v1-model",
    message: `old-model is a Codex v1 model (${role})`,
    role,
    model: "old-model",
  })

  // The server: the list without a session, then one queued answer per POST.
  function server(...answers: object[]) {
    const posts: { url: string; body: unknown }[] = []
    const reads: string[] = []
    vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
      if (init?.method !== "POST") {
        reads.push(url)
        return new Response(JSON.stringify(MODELS))
      }
      posts.push({ url, body: JSON.parse(String(init.body)) })
      return new Response(JSON.stringify(answers.shift() ?? {}))
    })
    return { posts, reads }
  }
  afterEach(() => vi.unstubAllGlobals())

  const use = () => screen.getByRole("button", { name: "Use model" }) as HTMLButtonElement

  test("a pick selects the model's default effort and shows the refusal below the card", async () => {
    server(refusal("design"))
    renderHost()
    act(() => {
      void postOpenDesign({ epic: "gx:m" })
    })

    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    expect(screen.getByRole("radio", { name: "high" }).getAttribute("aria-checked")).toBe("true")
    const alert = screen.getByRole("alert")
    expect(alert.closest("form")).toBeNull()
    expect(screen.getByRole("button", { name: "Close picker" })).toBeTruthy()
  })

  test.each([
    ["open", postOpenDesign, { epic: "gx:m" }, "/v1/designs/open"],
    ["resume", postResumeSession, { id: "s1" }, "/v1/sessions/resume"],
  ] as const)("on %s lists Codex models and retries with the pick", async (_, call, body, url) => {
    const { posts, reads } = server(refusal("design"), refusal("design"), {})
    renderHost()
    let done: unknown
    act(() => {
      void call(body as never).then((res) => (done = res))
    })

    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    expect(screen.getByRole("alert").textContent).toContain("old-model")
    expect(reads[0]).toContain("/v1/sessions/models?harness=codex")

    // A refusal after the pick stays in the open picker.
    fireEvent.click(use())
    await waitFor(() => expect(posts).toHaveLength(2))
    await waitFor(() => expect(use().disabled).toBe(false))
    expect(screen.getByRole("alert").textContent).toContain("old-model")
    expect(done).toBeUndefined()

    fireEvent.click(use())
    await waitFor(() => expect(done).toEqual({}))
    expect(screen.queryByRole("dialog")).toBeNull()
    expect(posts[2].url).toContain(url)
    expect(posts[2].body).toEqual({ ...body, model: "gpt-6.1-sol" })
  })

  test("cancel answers with the refusal and posts nothing more", async () => {
    const { posts } = server(refusal("design"))
    renderHost()
    let done: unknown
    act(() => {
      void postResumeSession({ id: "s1" }).then((res) => (done = res))
    })
    fireEvent.click(await screen.findByRole("button", { name: "Cancel" }))
    await waitFor(() => expect(done).toEqual(refusal("design")))
    expect(posts).toHaveLength(1)
  })

  const expectWorkerDialog = async () => {
    const link = await screen.findByRole("link", { name: "Open Settings" })
    expect(link.getAttribute("href")).toBe("#/settings/s/models")
    expect(screen.getByRole("dialog").textContent).toMatch(/old-model.*Codex worker model/)
    expect(screen.queryByRole("radio")).toBeNull()
    expect(screen.queryByRole("button", { name: /Use model|Switch/ })).toBeNull()
  }

  test("a worker model only names it and links to Settings, writing nothing", async () => {
    const { posts, reads } = server(refusal("worker"))
    renderHost()
    act(() => {
      void postOpenDesign({ epic: "gx:m" })
    })
    await expectWorkerDialog()
    expect(posts).toHaveLength(1)
    expect(reads).toEqual([])
  })

  test("a refused one-click switch opens Switch model with the refusal", async () => {
    const { posts } = server(refusal("design"))
    renderHost()
    act(() => openModelPicker({ session: chat({ design: true, latest_model: "gpt-6.1-sol" }) }))
    fireEvent.click(await screen.findByRole("button", { name: /^Switch to / }))
    const dialog = await screen.findByRole("dialog", { name: "Switch model" })
    await waitFor(() =>
      expect(within(dialog).getByRole("alert").textContent).toContain("old-model"),
    )
    expect(await within(dialog).findByRole("radio", { name: /GPT-6.1-Sol/ })).toBeTruthy()
    expect(posts).toHaveLength(1)
  })

  test("a switch refused for the worker model shows the same dialog", async () => {
    const switchModel = open()
    switchModel.mockResolvedValue(refusal("worker"))
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    fireEvent.click(switchButton())
    await expectWorkerDialog()
  })
})

describe("the latest model and the harness", () => {
  const latest = (over: Partial<SessionInfo> = {}) =>
    open({ latest_model: "gpt-6.1-sol", latest_effort: "high", ...over })

  test("shows a check on the current model and the harness dimmed, read-only", async () => {
    open()
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(
      within(screen.getByRole("radio", { name: /GPT-5.5-Sol/ })).getByTestId("current-check"),
    ).toBeTruthy()
    expect(screen.getAllByTestId("current-check")).toHaveLength(1)
    const harness = screen.getByTestId("harness-row")
    expect(harness.textContent).toBe("HarnessCodex")
    expect(within(harness).queryByRole("button")).toBeNull()
  })

  test("Switch to latest posts the latest model and keeps the effort", async () => {
    const switchModel = latest()
    const button = await screen.findByRole("button", { name: /^Switch to / })
    expect(button.textContent).toBe(`Switch to ${modelName("gpt-6.1-sol", "codex")}`)
    expect(screen.getByTestId("latest-note").textContent).toContain("Keeps effort high")
    fireEvent.click(button)
    await waitFor(() => expect(switchModel).toHaveBeenCalledOnce())
    expect((switchModel.mock.calls[0] as unknown[])[0]).toMatchObject({
      model: "gpt-6.1-sol",
      effort: "high",
    })
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
  })

  test("says when the effort changes", async () => {
    latest({ latest_effort: "medium" })
    await screen.findByRole("button", { name: /^Switch to / })
    expect(screen.getByTestId("latest-note").textContent).toContain("Changes effort to medium")
  })

  test("names every matching tier and links to Models settings; no tier, no note", async () => {
    latest({ latest_tiers: ["worker", "light"] })
    const note = await screen.findByTestId("tiers-note")
    expect(note.textContent).toContain("worker, light tiers")
    expect(
      within(note).getByRole("link", { name: "Open Models settings" }).getAttribute("href"),
    ).toBe("#/settings/s/models")
    cleanup()
    latest()
    await screen.findByRole("button", { name: /^Switch to / })
    expect(screen.queryByTestId("tiers-note")).toBeNull()
  })

  test("a chat with no newer model has no one-click switch", async () => {
    open()
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(screen.queryByRole("button", { name: /^Switch to / })).toBeNull()
  })

  test("a working agent disables Switch to latest", async () => {
    latest({ status: { state: "working" } })
    const button = (await screen.findByRole("button", { name: /^Switch to / })) as HTMLButtonElement
    expect(button.disabled).toBe(true)
  })
})

describe("not switchable now", () => {
  test("a working agent disables everything and says why", async () => {
    open({ status: { state: "working" } })
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(screen.getByText("The agent is working. Wait until it is idle to switch.")).toBeTruthy()
    expect((screen.getByPlaceholderText("Filter models…") as HTMLInputElement).disabled).toBe(true)
    expect((screen.getByRole("radio", { name: /GPT-6.1-Sol/ }) as HTMLButtonElement).disabled).toBe(
      true,
    )
    expect((screen.getByRole("radio", { name: "low" }) as HTMLButtonElement).disabled).toBe(true)
    expect(switchButton().disabled).toBe(true)
    expect(screen.getByRole("button", { name: "Close" })).toBeTruthy()
  })

  test("an exited session says to resume it", async () => {
    open({ status: { state: "exited" } })
    expect(await screen.findByText("Resume the session to switch.")).toBeTruthy()
  })
})
