import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import type { ReactNode } from "react"
import { afterEach, describe, expect, test, vi } from "vitest"
import { session } from "../agents/agentsTestKit"
import { BLOCKED_LOGINS, OPEN_LOGINS } from "../claude/claudeTestKit"
import type { ClaudeLoginState } from "../generated/claudelogin"
import { ConnectionContext, type Connection, type ConnectionState } from "../connection"
import { closeConfirm } from "../actions/confirmRequest"
import { postOpenDesign, postResumeSession, stateToken } from "../design/open"
import type { SessionInfo, SessionModelRow, SessionModelsResponse } from "../generated/server"
import { renderThemed } from "../ui/render"
import { ModelName } from "../design/ModelName"
import { ConfirmHost } from "./ConfirmHost"
import { ModelPickerHost, POPOVER_GUTTER } from "./ModelPickerHost"
import { closeModelPicker, openModelPicker } from "./modelPickerOpen"
import { press } from "./press.testutil"
import { buildPickerList, effortFor } from "./modelPickerList"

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
  test("is flat: newest first, the outdated current model last, the rest behind More models", async () => {
    open()
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(names()).toEqual([
      expect.stringContaining("GPT-6.1-Sol"),
      expect.stringContaining("GPT-6-Luna"),
      expect.stringContaining("GPT-5.5-Sol"),
    ])
    expect(screen.queryByRole("tab")).toBeNull()
    expect(screen.queryByTestId("tiers-note")).toBeNull()
    fireEvent.click(screen.getByRole("button", { name: "More models (1)" }))
    expect(names()).toHaveLength(4)
    expect(names()[3]).toContain("mystery")
  })

  test("tags the current model and selects it", async () => {
    open()
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    const cur = screen.getByRole("radio", { name: /GPT-5.5-Sol/ })
    expect(cur.getAttribute("aria-checked")).toBe("true")
    expect(cur.querySelector("svg")).not.toBeNull()
    expect(screen.getByRole("radio", { name: /GPT-6.1-Sol/ }).querySelector("svg")).toBeNull()
  })

  test("a missing list shows only the current model", async () => {
    open({}, null)
    await screen.findByRole("radio", { name: /GPT-5.5-Sol/ })
    expect(screen.getAllByRole("radio", { name: /GPT/ })).toHaveLength(1)
  })

  test("a family orders by its newest version, ties alphabetical", () => {
    const { rows } = buildPickerList(
      list(
        row("b", { family: "beta", version: { major: 2, minor: 0 } }),
        row("a", { family: "alpha", version: { major: 2, minor: 0 } }),
        row("c", { family: "gamma", version: { major: 3, minor: 0 } }),
      ),
      chat(),
    )
    expect(rows.slice(0, 3).map((r) => r.id)).toEqual(["c", "a", "b"])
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

describe("the popover placement", () => {
  test("with the model button low in the viewport, it opens above it with no tail", async () => {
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
      const dialog = await screen.findByRole("dialog", { name: "Choose model" })
      expect(screen.getAllByRole("dialog")).toHaveLength(1)
      expect(screen.queryByRole("dialog", { name: "Model" })).toBeNull()
      const positioner = dialog.parentElement as HTMLElement
      await waitFor(() => expect(dialog.getAttribute("data-placement")).toMatch(/^top/))
      expect(positioner.querySelector("[data-part=arrow]")).toBeNull()
    } finally {
      band.remove()
    }
  })
})

describe("the mock's look", () => {
  test("the popover sits 8px above the band", () => {
    expect(POPOVER_GUTTER).toBe(8)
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
    expect(screen.getByTestId("effort-stepper").textContent).toContain("High")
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
    expect(screen.getByTestId("effort-stepper").textContent).toContain("Medium")
  })

  test("a model with no effort control shows none", async () => {
    open({}, list(row("gpt-5.5-sol", { current: true, efforts: [] })))
    await screen.findByRole("radio", { name: /GPT-5.5-Sol/ })
    expect(screen.queryByTestId("effort-stepper")).toBeNull()
  })
})

describe("switching", () => {
  test("Switch is disabled until the model or the effort differs", async () => {
    open()
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(switchButton().disabled).toBe(true)
    expect(screen.getByText("Pick another model or effort")).toBeTruthy()
    fireEvent.click(screen.getByRole("button", { name: "Lower effort" }))
    expect(switchButton().disabled).toBe(false)
    expect(screen.queryByText("Pick another model or effort")).toBeNull()
    fireEvent.click(screen.getByRole("button", { name: "Higher effort" }))
    expect(switchButton().disabled).toBe(true)
    fireEvent.click(screen.getByRole("radio", { name: /GPT-6.1-Sol/ }))
    expect(switchButton().disabled).toBe(false)
  })

  test("a pick or an effort step only stages: nothing is sent and the footer keeps the model", async () => {
    const switchModel = vi.fn(async () => ({}))
    renderHost(<ModelName session={chat()} text="GPT-5.5-Sol" switching={false} />)
    act(() => openModelPicker({ session: chat(), fetchModels: async () => MODELS, switchModel }))
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    fireEvent.click(screen.getByRole("button", { name: "Lower effort" }))
    expect(switchModel).not.toHaveBeenCalled()
    expect(document.querySelector("[data-model-button]")?.textContent).toContain("GPT-5.5-Sol")
    expect(screen.getByRole("radio", { name: /GPT-6.1-Sol/ }).getAttribute("aria-checked")).toBe(
      "true",
    )
  })

  test("Switch sends the staged pick with the state token and closes", async () => {
    const switchModel = open()
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    fireEvent.click(switchButton())
    await waitFor(() => expect(screen.queryByPlaceholderText("Filter models…")).toBeNull())
    expect(switchModel).toHaveBeenCalledExactlyOnceWith({
      id: "s1",
      state: stateToken(chat()),
      model: "gpt-6.1-sol",
      effort: "high",
    })
  })

  test("Cancel drops the staged pick and sends nothing", async () => {
    const switchModel = open()
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }))
    expect(screen.queryByPlaceholderText("Filter models…")).toBeNull()
    expect(switchModel).not.toHaveBeenCalled()
  })

  test("Esc closes and sends nothing", async () => {
    const switchModel = open()
    const filter = await screen.findByPlaceholderText("Filter models…")
    fireEvent.keyDown(filter, { key: "Escape" })
    expect(screen.queryByPlaceholderText("Filter models…")).toBeNull()
    expect(switchModel).not.toHaveBeenCalled()
  })

  describe("focus return", () => {
    const setup = () => {
      const opener = document.body.appendChild(document.createElement("button"))
      opener.dataset.modelButton = "s1"
      const target = document.body.appendChild(document.createElement("button"))
      renderHost()
      opener.focus()
      const switchModel = vi.fn(async () => ({}))
      act(() =>
        openModelPicker({
          session: chat(),
          fetchModels: async () => MODELS,
          switchModel,
          focusAfter: () => target,
        }),
      )
      return { opener, target }
    }

    test("Escape returns focus to the opener", async () => {
      const { opener, target } = setup()
      const filter = await screen.findByPlaceholderText("Filter models…")
      fireEvent.keyDown(filter, { key: "Escape" })
      await waitFor(() => expect(document.activeElement).toBe(opener))
      expect(document.activeElement).not.toBe(target)
      opener.remove()
      target.remove()
    })

    test("a pick that switches returns focus to the supplied target", async () => {
      const { opener, target } = setup()
      fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
      fireEvent.click(switchButton())
      await waitFor(() => expect(document.activeElement).toBe(target))
      opener.remove()
      target.remove()
    })
  })

  describe("the model list read", () => {
    afterEach(() => vi.useRealTimers())

    test("polls every 1500 ms while refreshing, and a failed read keeps the shown list", async () => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
      const answers = [{ ...MODELS, refreshing: true }, { ...MODELS, refreshing: true }, null]
      const fetchModels = vi.fn(async () => answers.shift() ?? null)
      renderHost()
      act(() =>
        openModelPicker({ session: chat(), fetchModels, switchModel: vi.fn(async () => ({})) }),
      )
      await act(async () => {})
      expect(fetchModels).toHaveBeenCalledTimes(1)
      await act(() => vi.advanceTimersByTimeAsync(1499))
      expect(fetchModels).toHaveBeenCalledTimes(1)
      await act(() => vi.advanceTimersByTimeAsync(1))
      expect(fetchModels).toHaveBeenCalledTimes(2)
      await act(() => vi.advanceTimersByTimeAsync(1500))
      expect(fetchModels).toHaveBeenCalledTimes(3)
      expect(names()).toHaveLength(3)
    })
  })

  test("the picker anchors to the footer's own model name", async () => {
    renderHost(<ModelName session={chat()} text="GPT-5.5-Sol" switching={false} />)
    act(() => openModelPicker({ session: chat(), fetchModels: async () => MODELS }))
    await screen.findByPlaceholderText("Filter models…")
    expect(document.querySelector('[aria-modal="true"]')).toBeNull()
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

    test("is non-modal only when the same session's button is on the page", async () => {
      setup()
      await screen.findByPlaceholderText("Filter models…")
      expect(document.querySelector('[aria-modal="true"]') === null).toBe(anchored)
    })

    test("Enter on a row stages it, Esc closes", async () => {
      const switchModel = setup()
      const target = await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
      target.focus()
      fireEvent.keyDown(target, { key: "Enter" })
      expect(target.getAttribute("aria-checked")).toBe("true")
      expect(switchModel).not.toHaveBeenCalled()
      fireEvent.keyDown(target, { key: "Escape" })
      await waitFor(() => expect(screen.queryByPlaceholderText("Filter models…")).toBeNull())
      expect(switchModel).not.toHaveBeenCalled()
    })
  })

  test("a refusal shows as an alert inside the picker, which stays open with the pick staged", async () => {
    const switchModel = vi.fn(async () => ({ refused: true, message: "Not idle" }))
    renderHost()
    act(() => openModelPicker({ session: chat(), fetchModels: async () => MODELS, switchModel }))
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    fireEvent.click(switchButton())
    expect((await screen.findByRole("alert")).textContent).toContain("Not idle")
    expect(screen.getByPlaceholderText("Filter models…")).toBeTruthy()
    expect(screen.getByRole("radio", { name: /GPT-6.1-Sol/ }).getAttribute("aria-checked")).toBe(
      "true",
    )
  })
})

describe("token cost warning", () => {
  const WARNING =
    "Changing the model costs tokens. The whole chat is sent again at the new model's price."

  // A test may end with its confirm still up.
  afterEach(() => act(() => closeConfirm()))

  const confirm = () => screen.queryByRole("alertdialog", { name: "Switch to GPT-6.1-Sol?" })

  async function stage(over: Partial<SessionInfo>) {
    const switchModel = vi.fn(async () => ({}))
    renderHost(
      <>
        <button type="button" data-model-button="s1">
          model
        </button>
        <ConfirmHost />
      </>,
    )
    act(() =>
      openModelPicker({
        session: chat(over),
        fetchModels: async () => MODELS,
        switchModel,
        focusAfter: () => document.querySelector<HTMLElement>("[data-model-button]"),
      }),
    )
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    return switchModel
  }

  test("Switch on a chat with history asks first, with the warning only in the confirm", async () => {
    const switchModel = await stage({ has_history: true })
    expect(screen.queryByText(WARNING)).toBeNull()
    fireEvent.click(switchButton())
    expect(await screen.findByText(WARNING)).toBeTruthy()
    expect(confirm()).toBeTruthy()
    expect(screen.getByRole("button", { name: /Switch model/ })).toBeTruthy()
    expect(switchModel).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole("button", { name: /Switch model/ }))
    await waitFor(() => expect(switchModel).toHaveBeenCalledTimes(1))
    await waitFor(() => expect(screen.queryByPlaceholderText("Filter models…")).toBeNull())
    expect(document.activeElement).toBe(document.querySelector("[data-model-button]"))
  })

  test("Escape in the confirm closes only the confirm and keeps the staged pick", async () => {
    await stage({ has_history: true })
    fireEvent.click(switchButton())
    await screen.findByText(WARNING)
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })
    await waitFor(() => expect(confirm()).toBeNull())
    expect(screen.getByRole("radio", { name: /GPT-6.1-Sol/ }).getAttribute("aria-checked")).toBe(
      "true",
    )
    expect(document.activeElement).toBe(switchButton())
  })

  test.each([
    ["popover", "s1"],
    ["sheet", "other"],
  ])("a press outside the %s while the confirm is open keeps the picker", async (_, buttonOf) => {
    renderHost(
      <>
        <button type="button" data-model-button={buttonOf}>
          model
        </button>
        <ConfirmHost />
      </>,
    )
    act(() =>
      openModelPicker({
        session: chat({ has_history: true }),
        fetchModels: async () => MODELS,
        switchModel: vi.fn(async () => ({})),
      }),
    )
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    fireEvent.click(switchButton())
    await screen.findByText(WARNING)
    // The sheet's outside is its backdrop.
    const backdrop = document.querySelector('[aria-modal="true"]')?.parentElement
    await press(backdrop ?? document.body)
    expect(screen.getByPlaceholderText("Filter models…")).toBeTruthy()
  })

  test("a chat with no turns switches at once and shows no warning", async () => {
    const switchModel = await stage({})
    fireEvent.click(switchButton())
    await waitFor(() => expect(switchModel).toHaveBeenCalledTimes(1))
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
    expect(screen.getByTestId("effort-stepper").textContent).toContain("High")
    const alert = screen.getByRole("alert")
    expect(alert.closest("form")).toBeNull()
    expect(screen.queryByRole("button", { name: "Close picker" })).toBeNull()
    expect(document.activeElement?.getAttribute("name")).not.toBe("model-filter")
    expect(screen.queryByRole("tab")).toBeNull()
    expect(screen.queryByText("current")).toBeNull()
  })

  const reasonLine = () => document.querySelector("[data-mock-part=disabled-reason]")?.textContent

  test("Use model stays disabled until a model other than the refused one is picked", async () => {
    server({ ...refusal("design"), model: "gpt-6.1-sol" })
    renderHost()
    act(() => {
      void postOpenDesign({ epic: "gx:m" })
    })
    const sol = await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(use().disabled).toBe(true)
    expect(reasonLine()).toBe("Pick a model")

    fireEvent.click(sol)
    expect(use().disabled).toBe(true)
    expect(reasonLine()).toBe("Pick a model other than GPT-6.1-Sol")

    fireEvent.click(screen.getAllByRole("radio", { name: /GPT|mystery/i }).find((r) => r !== sol)!)
    expect(use().disabled).toBe(false)
    expect(reasonLine()).toBeUndefined()
  })

  test("an empty refused model enables Use model on any pick and shows only Pick a model", async () => {
    server({ ...refusal("design"), model: "" })
    renderHost()
    act(() => {
      void postOpenDesign({ epic: "gx:m" })
    })
    const sol = await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(reasonLine()).toBe("Pick a model")
    fireEvent.click(sol)
    expect(use().disabled).toBe(false)
  })

  test.each([
    ["Cancel", () => fireEvent.click(screen.getByRole("button", { name: "Cancel" }))],
    ["Escape", () => fireEvent.keyDown(window, { key: "Escape" })],
    [
      "the backdrop",
      () => {
        const backdrop = screen.getByRole("dialog", { name: "Choose model" }).parentElement!
        fireEvent.mouseDown(backdrop)
        fireEvent.click(backdrop)
      },
    ],
  ])("%s answers the refused action with its refusal", async (_, close) => {
    const { posts } = server(refusal("design"))
    renderHost()
    let done: unknown
    act(() => {
      void postOpenDesign({ epic: "gx:m" }).then((res) => (done = res))
    })
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    close()
    await waitFor(() => expect(done).toEqual(refusal("design")))
    expect(posts).toHaveLength(1)
  })

  describe("focus", () => {
    const openFrom = async (opener: HTMLElement) => {
      server(refusal("design"))
      opener.focus()
      act(() => {
        void postOpenDesign({ epic: "gx:m" })
      })
      await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    }

    test("keeps the filter unfocused on open (the mock shows no ring) and returns to the opener on close", async () => {
      const opener = document.body.appendChild(document.createElement("button"))
      renderHost()
      await openFrom(opener)
      expect(document.activeElement).not.toBe(screen.getByPlaceholderText("Filter models…"))
      expect(document.activeElement).not.toBe(opener)
      fireEvent.click(screen.getByRole("button", { name: "Cancel" }))
      await waitFor(() => expect(document.activeElement).toBe(opener))
      opener.remove()
    })

    test("returns to the opener on Escape", async () => {
      const opener = document.body.appendChild(document.createElement("button"))
      renderHost()
      await openFrom(opener)
      fireEvent.keyDown(window, { key: "Escape" })
      await waitFor(() => expect(document.activeElement).toBe(opener))
      opener.remove()
    })

    test("returns to the opener after a pick", async () => {
      const opener = document.body.appendChild(document.createElement("button"))
      renderHost()
      server(refusal("design"), {})
      opener.focus()
      act(() => {
        void postOpenDesign({ epic: "gx:m" })
      })
      fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
      fireEvent.click(use())
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
      await waitFor(() => expect(document.activeElement).toBe(opener))
      opener.remove()
    })

    // An action button disables itself while its request is pending, and a browser then drops focus
    // to <body>; jsdom does not, so the opener is blurred and disabled by hand.
    test.each([
      [
        "Escape",
        "design",
        async () => {
          await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
          fireEvent.keyDown(window, { key: "Escape" })
        },
      ],
      [
        "a pick",
        "design",
        async () => {
          fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
          fireEvent.click(use())
        },
      ],
      [
        "Close on the worker model dialog",
        "worker",
        async () => fireEvent.click(await screen.findByRole("button", { name: "Close" })),
      ],
    ])("returns to an opener disabled while pending after %s", async (_, role, close) => {
      server(refusal(role), {})
      const opener = document.body.appendChild(document.createElement("button"))
      renderHost()
      opener.focus()
      act(() => {
        void postOpenDesign({ epic: "gx:m" }).then(() => (opener.disabled = false))
      })
      opener.blur()
      opener.disabled = true

      await close()

      await waitFor(() => expect(document.activeElement).toBe(opener))
      opener.remove()
    })

    test("does not throw or steal focus when the opener left the document", async () => {
      const opener = document.body.appendChild(document.createElement("button"))
      renderHost()
      await openFrom(opener)
      opener.remove()
      fireEvent.click(screen.getByRole("button", { name: "Cancel" }))
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
      expect(document.activeElement).not.toBe(opener)
    })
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

  test("the worker dialog has the title Change the worker model and a Close button", async () => {
    server(refusal("worker"))
    renderHost()
    act(() => {
      void postOpenDesign({ epic: "gx:m" })
    })
    await expectWorkerDialog()
    const dialog = screen.getByRole("dialog")
    expect(within(dialog).getByText("Change the worker model")).toBeTruthy()
    fireEvent.click(within(dialog).getByRole("button", { name: "Close" }))
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
  })

  test("a switch refused outside the picker opens it with the refusal", async () => {
    const { posts } = server()
    renderHost()
    const { message, role, model } = refusal("design")
    act(() =>
      openModelPicker({ session: chat({ design: true }), refused: { message, role, model } }),
    )
    const dialog = await screen.findByRole("dialog", { name: "Choose model" })
    expect(screen.getAllByRole("dialog")).toHaveLength(1)
    expect(within(dialog).getByRole("alert").textContent).toContain("old-model")
    expect(await within(dialog).findByRole("radio", { name: /GPT-6.1-Sol/ })).toBeTruthy()
    expect(posts).toHaveLength(0)
  })

  test("a switch refused for the worker model shows the same dialog", async () => {
    const switchModel = open()
    switchModel.mockResolvedValue(refusal("worker"))
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    fireEvent.click(switchButton())
    await expectWorkerDialog()
  })
})

describe("not switchable now", () => {
  test("a working agent disables Switch and says why", async () => {
    open({ status: { state: "working" } })
    fireEvent.click(await screen.findByRole("radio", { name: /GPT-6.1-Sol/ }))
    expect(screen.getByText("The agent is working. Wait until it is idle to switch.")).toBeTruthy()
    expect(switchButton().disabled).toBe(true)
  })

  test("an exited session says to resume it", async () => {
    open({ status: { state: "exited" } })
    expect(await screen.findByText("Resume the session to switch.")).toBeTruthy()
  })

  test.each([
    ["working", { status: { state: "working" } }],
    ["exited", { status: { state: "exited" } }],
    ["stopped", { stopped: true }],
    ["switching", { switching_model: "gpt-6.1-sol" }],
  ] as [string, Partial<SessionInfo>][])(
    "%s disables rows, filter, stepper and Switch, and offers Close",
    async (_, over) => {
      open(over)
      const radio = await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
      expect((radio as HTMLButtonElement).disabled).toBe(true)
      expect((screen.getByRole("searchbox") as HTMLInputElement).disabled).toBe(true)
      expect((screen.getByLabelText("Higher effort") as HTMLButtonElement).disabled).toBe(true)
      expect(switchButton().disabled).toBe(true)
      expect(screen.getByRole("button", { name: "Close" })).toBeTruthy()
      expect(screen.queryByText("Pick another model or effort")).toBeNull()
    },
  )
})

describe("the newer-model banner", () => {
  const newer = {
    latest_model: "gpt-6.1-sol",
    latest_family: "sol",
    latest_effort: "xhigh",
  }
  const use = () => screen.findByRole("button", { name: "Use it" })

  test("Use it stages the newest model with the kept effort and sends nothing", async () => {
    const switchModel = open(newer)
    expect(await screen.findByText("GPT-6.1-Sol is out. Keeps effort xhigh.")).toBeTruthy()
    fireEvent.click(await use())
    expect(screen.getByRole("radio", { name: /GPT-6.1-Sol/ }).getAttribute("aria-checked")).toBe(
      "true",
    )
    expect(screen.getByText("Xhigh")).toBeTruthy()
    expect(switchButton().disabled).toBe(false)
    expect(switchModel).not.toHaveBeenCalled()
  })

  test("with no kept effort it says the default effort is used and stages the model alone", async () => {
    open({ ...newer, latest_effort: undefined })
    expect(await screen.findByText(/is out\. Its default effort is used\./)).toBeTruthy()
    fireEvent.click(await use())
    expect(switchButton().disabled).toBe(false)
  })

  test("the tier line shows only with tiers, and its link closes the picker", async () => {
    open(newer)
    await use()
    expect(screen.queryByText(/Settings use/)).toBeNull()
    cleanup()
    open({ ...newer, latest_tiers: ["fast", "smart"] })
    const link = await screen.findByRole("link", { name: "Open Models settings" })
    expect(link.getAttribute("href")).toBe("#/settings/s/models")
    expect(screen.getByText(/for the fast, smart tiers\./)).toBeTruthy()
    fireEvent.click(link)
    expect(screen.queryByRole("dialog", { name: "Choose model" })).toBeNull()
  })

  test("no newer model, no banner; a blocked chat disables Use it", async () => {
    open({})
    await screen.findByRole("radio", { name: /GPT-6.1-Sol/ })
    expect(screen.queryByRole("button", { name: "Use it" })).toBeNull()
    cleanup()
    open({ ...newer, status: { state: "working" } })
    expect(((await use()) as HTMLButtonElement).disabled).toBe(true)
  })
})
