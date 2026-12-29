import { act, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { press, tick } from "../shell/press.testutil"
import { MemoryRouter } from "react-router"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { closeConfirm, currentConfirm } from "../actions/confirmRequest"
import { ConfirmHost } from "../shell/ConfirmHost"
import { renderThemed } from "../ui/render"
import { deferred } from "../restart/restart.testutil"
import { SettingsShellView } from "./SettingsShell"
import { treeFromEntries } from "../test-utils/settingsTree"
import type { SessionModelsResponse, SettingsEntry, SettingsWriteResult } from "../generated/server"

const { fetchHarnessModels } = vi.hoisted(() => ({ fetchHarnessModels: vi.fn() }))
vi.mock("../shell/modelPickerOpen", async (orig) => ({
  ...(await orig<typeof import("../shell/modelPickerOpen")>()),
  fetchHarnessModels,
}))

const row = (id: string, major: number, minor: number, family: string) => ({
  id,
  family,
  version: { major, minor },
  efforts: ["low", "medium", "high"],
})
const list = (...models: ReturnType<typeof row>[]): SessionModelsResponse => ({
  models,
  aliases: [],
  refreshing: false,
  default_model: "",
  default_effort: "",
})

describe("Models table", () => {
  beforeEach(() => {
    fetchHarnessModels.mockReset()
    fetchHarnessModels.mockResolvedValue(
      list(row("claude-opus-5-5", 5, 5, "opus"), row("claude-sonnet-5-5", 5, 5, "sonnet")),
    )
  })
  const m = (agent: string, tier: string, column: string, over: Partial<SettingsEntry> = {}) => {
    const path = tier === "standard" ? ["agents", agent, column] : ["agents", agent, tier, column]
    return {
      key: path.join("."),
      path,
      type: "string",
      section: "Models",
      category: "Agents",
      group: agent === "claude" ? "Claude" : "Codex",
      tier,
      column,
      description: `${agent} ${tier} ${column}`,
      set: false,
      ...over,
    } as SettingsEntry
  }
  const models = [
    m("claude", "light", "model", { default: "haiku" }),
    m("claude", "light", "effort", { default: "" }),
    m("claude", "standard", "model", { set: true, value: "claude-opus-5-5", default: "sonnet" }),
    m("claude", "standard", "effort", { set: true, value: "high", default: "" }),
    m("claude", "strongest", "model", { default: "opus" }),
    m("claude", "strongest", "effort", { set: true, value: "max", default: "" }),
    m("codex", "light", "model", { default: "mini" }),
    m("codex", "light", "effort", { default: "" }),
  ]
  const render = (
    entries: SettingsEntry[],
    onWrite = vi.fn(async () => ({}) as SettingsWriteResult),
    tableGroups = ["Claude", "Codex"],
    project?: string,
  ) => {
    const categories = treeFromEntries(entries)
    for (const g of categories[0].sections[0].groups) g.table = tableGroups.includes(g.name)
    const view = renderThemed(
      <MemoryRouter initialEntries={["/settings"]}>
        <SettingsShellView
          entries={entries}
          categories={categories}
          projects={[]}
          project={project}
          section="Models"
          totpOn
          onSignOut={() => {}}
          onWrite={onWrite}
        />
      </MemoryRouter>,
    )
    return { ...view, onWrite }
  }
  const cell = (key: string) => document.querySelector(`[data-cell="${key}"]`) as HTMLElement
  const open = async (key: string) => {
    fireEvent.click(within(cell(key)).getAllByRole("button")[0])
    await act(async () => {})
  }
  const dialog = () => document.querySelector("[role=dialog]") as HTMLElement | null

  it("renders a table group as rows Light, Standard, Strongest with the key pattern and no Effort column", () => {
    const { getByTestId } = render(models)
    const claude = getByTestId("group-Claude")
    expect(within(claude).getByText("Light")).toBeTruthy()
    expect(within(claude).getByText("Standard")).toBeTruthy()
    expect(within(claude).getByText("Strongest")).toBeTruthy()
    expect(within(claude).queryByText("Effort")).toBeNull()
    expect(within(claude).getByText("agents.claude.light.*")).toBeTruthy()
    expect(within(claude).getByText("agents.claude.*")).toBeTruthy()
    expect(within(claude).getByText("agents.claude.strongest.*")).toBeTruthy()
    expect(getByTestId("group-count-Claude").textContent).toBe("3")
  })

  it("names each cell button as the picker opener, with the cell text", () => {
    const { getByTestId } = render(models)
    const buttons = within(getByTestId("group-Claude")).getAllByRole("button", {
      name: /^Open model picker: /,
    })
    expect(buttons).toHaveLength(3)
    for (const b of buttons)
      expect(b.getAttribute("aria-label")).toBe(`Open model picker: ${b.textContent}`)
  })

  it("puts the Judge row after Strongest", () => {
    const { getByTestId } = render([m("claude", "judge", "model"), ...models])
    const rows = within(getByTestId("group-Claude")).getAllByRole("rowheader")
    expect(rows.map((r) => r.querySelector("p")?.textContent)).toEqual([
      "Light",
      "Standard",
      "Strongest",
      "Judge",
    ])
  })

  it("reads one joined cell: short model and effort, Default beside an effort, no model alone", () => {
    render(models)
    const text = (key: string) => within(cell(key)).getAllByRole("button")[0].textContent
    expect(text("agents.claude.model")).toBe("Opus 5.5 · High")
    expect(text("agents.claude.strongest.model")).toBe("Default · Max")
    expect(text("agents.claude.light.model")).toBe("Default")
    expect(cell("agents.claude.light.effort")).toBeNull()
  })

  it("a cell holding an alias reads the versioned short name before its picker is opened", async () => {
    render([m("claude", "standard", "model", { set: true, value: "opus" })])
    await act(async () => {})
    expect(cell("agents.claude.model").textContent).toContain("Opus 5.5")
  })

  it("an unset judge model reads Worker model, even when the server default names one", () => {
    render([m("claude", "judge", "model", { default: "sonnet" })])
    expect(cell("agents.claude.judge.model").textContent).toBe("Worker model")
  })

  it("a group the registry does not mark as a table renders as rows", () => {
    const { getByTestId, queryByText } = render(models, undefined, ["Codex"])
    expect(queryByText("agents.claude.light.*")).toBeNull()
    expect(getByTestId("group-Claude").textContent).toContain("claude light model")
  })

  it("a click opens the shared picker with that agent's list and no tabs", async () => {
    render(models)
    await open("agents.codex.light.model")
    expect(fetchHarnessModels).toHaveBeenCalledWith("codex")
    expect(dialog()).toBeTruthy()
    expect(within(dialog()!).queryByRole("tab")).toBeNull()
    expect(within(dialog()!).getByRole("radio", { name: "Default" })).toBeTruthy()
  })

  it("the set model's row is checked and not tagged current", async () => {
    render(models)
    await open("agents.claude.model")
    const picked = within(dialog()!).getByRole("radio", { name: /Opus 5\.5/ })
    expect(picked.getAttribute("aria-checked")).toBe("true")
    expect(within(dialog()!).queryByText("current")).toBeNull()
  })

  it("a model pick writes the model key only and closes the picker", async () => {
    const { onWrite } = render(models)
    await open("agents.claude.light.model")
    fireEvent.click(within(dialog()!).getByRole("radio", { name: /Sonnet 5\.5/ }))
    await act(async () => {})
    expect(onWrite).toHaveBeenCalledTimes(1)
    expect(onWrite).toHaveBeenCalledWith([
      { key: "agents.claude.light.model", value: "claude-sonnet-5-5" },
    ])
    await waitFor(() => expect(dialog()).toBeNull())
    expect(within(dialog() ?? document.body).queryByRole("button", { name: "Save" })).toBeNull()
  })

  it("the top row clears the model key only and keeps the effort", async () => {
    const { onWrite } = render(models)
    await open("agents.claude.strongest.model")
    fireEvent.click(within(dialog()!).getByRole("radio", { name: "Default" }))
    await act(async () => {})
    expect(onWrite).toHaveBeenCalledWith([{ key: "agents.claude.strongest.model", value: "" }])
    await waitFor(() => expect(dialog()).toBeNull())
  })

  it("an effort step writes the effort key only and keeps the picker open", async () => {
    const { onWrite } = render(models)
    await open("agents.claude.model")
    fireEvent.click(within(dialog()!).getByRole("button", { name: "Lower effort" }))
    await act(async () => {})
    expect(onWrite).toHaveBeenCalledTimes(1)
    expect(onWrite).toHaveBeenCalledWith([{ key: "agents.claude.effort", value: "medium" }])
    expect(dialog()).toBeTruthy()
  })

  it("with no model an empty effort reads Agent default and a step writes the lowest level", async () => {
    const { onWrite } = render(models)
    await open("agents.codex.light.model")
    expect(within(dialog()!).getByText("Agent default")).toBeTruthy()
    fireEvent.click(within(dialog()!).getByRole("button", { name: "Higher effort" }))
    await act(async () => {})
    expect(onWrite).toHaveBeenCalledWith([{ key: "agents.codex.light.effort", value: "low" }])
  })

  it.each([
    { agent: "claude", from: "xhigh", canStep: true },
    { agent: "codex", from: "xhigh", canStep: false },
  ])(
    "with no model the $agent stepper from xhigh can step up: $canStep",
    async ({ agent, from, canStep }) => {
      render([m(agent, "light", "model"), m(agent, "light", "effort", { set: true, value: from })])
      await open(`agents.${agent}.light.model`)
      expect(
        (within(dialog()!).getByRole("button", { name: "Higher effort" }) as HTMLButtonElement)
          .disabled,
      ).toBe(!canStep)
    },
  )

  it("a second press on the cell button closes the picker and it stays closed", async () => {
    render(models)
    await open("agents.claude.light.model")
    const button = within(cell("agents.claude.light.model")).getAllByRole("button")[0]
    await press(button)
    await waitFor(() => expect(dialog()).toBeNull())
    await tick()
    expect(dialog()).toBeNull()
    expect(button.getAttribute("aria-expanded")).toBe("false")
  })

  it.each<[string, () => unknown]>([
    ["Escape", () => fireEvent.keyDown(dialog()!, { key: "Escape" })],
    ["a press outside", () => press(document.body)],
  ])("%s closes the picker", async (_, dismiss) => {
    render(models)
    await open("agents.claude.light.model")
    await tick()
    await dismiss()
    await waitFor(() => expect(dialog()).toBeNull())
  })

  it("opens one dialog named Choose model outside the table", async () => {
    const { getByTestId } = render(models)
    await open("agents.claude.light.model")
    const found = screen.getAllByRole("dialog", { name: "Choose model" })
    expect(found).toHaveLength(1)
    expect(getByTestId("group-Claude").contains(found[0])).toBe(false)
  })

  describe("unknown names", () => {
    const filter = () => dialog()!.querySelector<HTMLInputElement>("[name=model-filter]")!
    const type = async (text: string) => {
      fireEvent.change(filter(), { target: { value: text } })
      await act(async () => {})
    }
    const textRow = (text: string) =>
      within(dialog()!).queryByRole("radio", { name: `Use "${text}"` })
    const renderWithConfirm = (entries: SettingsEntry[]) => {
      const r = render(entries)
      renderThemed(<ConfirmHost />)
      return r
    }
    afterEach(() => act(() => closeConfirm()))

    it("a saved name outside the list shows as its own checked row", async () => {
      render([m("claude", "light", "model", { set: true, value: "my-old-model" })])
      await open("agents.claude.light.model")
      const row = within(dialog()!).getByRole("radio", { name: /my-old-model/ })
      expect(row.getAttribute("aria-checked")).toBe("true")
    })

    it("text matching no row shows a Use row; an exact id hides it", async () => {
      render(models)
      await open("agents.claude.light.model")
      await type("my-model")
      expect(textRow("my-model")).toBeTruthy()
      await type("claude-opus-5-5")
      expect(textRow("claude-opus-5-5")).toBeNull()
    })

    it("choosing the row asks first and writes only after Confirm", async () => {
      const { onWrite } = renderWithConfirm(models)
      await open("agents.claude.light.model")
      await type("my-model")
      fireEvent.click(textRow("my-model")!)
      await act(async () => {})
      expect(currentConfirm()?.body.lines?.[0]).toContain("not in the known model list")
      expect(onWrite).not.toHaveBeenCalled()
      act(() => void currentConfirm()!.onConfirm())
      await act(async () => {})
      expect(onWrite).toHaveBeenCalledWith([
        { key: "agents.claude.light.model", value: "my-model" },
      ])
    })

    it("Cancel and Escape on the confirm keep the picker, the filter text and its focus", async () => {
      const { onWrite } = renderWithConfirm(models)
      await open("agents.claude.light.model")
      await type("my-model")
      fireEvent.click(textRow("my-model")!)
      await act(async () => {})
      fireEvent.keyDown(document.body, { key: "Escape" })
      await act(async () => {})
      await act(async () => {})
      expect(currentConfirm()).toBeNull()
      expect(dialog()).toBeTruthy()
      expect(filter().value).toBe("my-model")
      expect(document.activeElement).toBe(filter())
      expect(onWrite).not.toHaveBeenCalled()
    })
  })

  it("one reset clears both keys that are set", async () => {
    const { onWrite } = render(models)
    fireEvent.click(within(cell("agents.claude.model")).getByRole("button", { name: /reset/i }))
    await act(async () => {})
    expect(onWrite).toHaveBeenCalledWith([
      { key: "agents.claude.model", value: "" },
      { key: "agents.claude.effort", value: "" },
    ])
  })

  it("shows no reset while neither key is set", () => {
    render(models)
    expect(
      within(cell("agents.claude.light.model")).queryByRole("button", { name: /reset/i }),
    ).toBeNull()
  })

  it("a global cell whose keys were reset to an empty value shows no reset and no set edge", () => {
    render([
      m("claude", "light", "model", { set: true, value: "" }),
      m("claude", "light", "effort", { set: true, value: "" }),
    ])
    const light = cell("agents.claude.light.model")
    expect(light.dataset.set).toBeUndefined()
    expect(within(light).queryByRole("button", { name: /reset/i })).toBeNull()
  })

  it("a cell whose first read failed reads again on the next open", async () => {
    fetchHarnessModels.mockResolvedValueOnce(null)
    render([m("codex", "light", "model")])
    await act(async () => {})
    await open("agents.codex.light.model")
    expect(fetchHarnessModels).toHaveBeenCalledTimes(2)
    expect(within(dialog()!).getAllByRole("radio").length).toBeGreaterThan(1)
  })

  it("a refreshing answer is followed by a second read", async () => {
    vi.useFakeTimers()
    try {
      fetchHarnessModels.mockResolvedValueOnce({ ...list(), refreshing: true })
      render([m("codex", "light", "model")])
      await act(async () => {})
      expect(fetchHarnessModels).toHaveBeenCalledTimes(1)
      await act(async () => {
        await vi.advanceTimersByTimeAsync(1500)
      })
      expect(fetchHarnessModels).toHaveBeenCalledTimes(2)
    } finally {
      vi.useRealTimers()
    }
  })

  it("a refused model pick shows the reason under the cell", async () => {
    const onWrite = vi.fn(
      async () =>
        ({
          refused: true,
          keys: ["agents.claude.light.model"],
          reason: "unknown model",
        }) as SettingsWriteResult,
    )
    const { getByText } = render(models, onWrite)
    await open("agents.claude.light.model")
    fireEvent.click(within(dialog()!).getByRole("radio", { name: /Sonnet 5\.5/ }))
    await act(async () => {})
    expect(getByText("Not saved: unknown model")).toBeTruthy()
  })

  it("keeps the cell closed-looking while a write is pending", async () => {
    const write = deferred<SettingsWriteResult>()
    render(
      models,
      vi.fn(() => write.promise),
    )
    await open("agents.claude.light.model")
    fireEvent.click(within(dialog()!).getByRole("radio", { name: /Sonnet 5\.5/ }))
    await act(async () => write.resolve({}))
    await waitFor(() => expect(dialog()).toBeNull())
  })

  it("search shows Models keys as ordinary rows with the full key path", () => {
    const { getByLabelText, queryByText, getAllByText, container } = render(models)
    fireEvent.change(getByLabelText("Search settings"), { target: { value: "light" } })
    expect(queryByText("agents.claude.light.*")).toBeNull()
    // The match is split into a <mark>, so compare whole-element text.
    const keyPaths = getAllByText(
      (_, el) => el?.tagName === "P" && el.textContent === "agents.claude.light.model",
    )
    expect(keyPaths.length).toBeGreaterThan(0)
    expect(container.querySelector("table")).toBeNull()
  })

  describe("in a project", () => {
    const g = (over: Partial<SettingsEntry>) => ({ global_key: over.key, ...over })
    const projectModels = [
      m(
        "claude",
        "light",
        "model",
        g({ key: "agents.claude.light.model", global_value: "claude-sonnet-5-5" }),
      ),
      m(
        "claude",
        "light",
        "effort",
        g({ key: "agents.claude.light.effort", global_value: "medium" }),
      ),
      m(
        "claude",
        "standard",
        "model",
        g({
          key: "agents.claude.model",
          set: true,
          value: "claude-opus-5-5",
          global_value: "claude-sonnet-5-5",
        }),
      ),
      m(
        "claude",
        "standard",
        "effort",
        g({ key: "agents.claude.effort", set: true, value: "high", global_value: "low" }),
      ),
      m("claude", "judge", "model", g({ key: "agents.claude.judge.model", default: "sonnet" })),
    ]
    const renderProject = (onWrite = vi.fn(async () => ({}) as SettingsWriteResult)) =>
      render(projectModels, onWrite, ["Claude"], "gx")

    it("shows the override note under the title and no inherit rows or Override button", () => {
      const { getByText, queryByText } = renderProject()
      expect(
        getByText("Project overrides for gx. An empty value uses the global setting."),
      ).toBeTruthy()
      expect(queryByText(/Uses the global value/)).toBeNull()
      expect(queryByText(/^Override for/)).toBeNull()
    })

    it("does not show the note in the global view", () => {
      const { queryByText } = render(projectModels)
      expect(queryByText(/Project overrides for/)).toBeNull()
    })

    it("an unset cell shows the faint global model; an unset judge reads Worker model", () => {
      renderProject()
      expect(cell("agents.claude.light.model").textContent).toBe("Global: Sonnet 5.5")
      expect(cell("agents.claude.light.model").getAttribute("data-set")).toBeNull()
      expect(cell("agents.claude.judge.model").textContent).toBe("Worker model")
    })

    it("the top row reads Use global (<value>) and removes the model key only", async () => {
      const { onWrite } = renderProject()
      await open("agents.claude.model")
      fireEvent.click(within(dialog()!).getByRole("radio", { name: "Use global (Sonnet 5.5)" }))
      await act(async () => {})
      expect(onWrite).toHaveBeenCalledWith([{ key: "agents.claude.model", remove: true }])
    })

    it("the Judge top row reads Worker model", async () => {
      renderProject()
      await open("agents.claude.judge.model")
      expect(within(dialog()!).getByRole("radio", { name: "Worker model" })).toBeTruthy()
    })

    it("an empty effort reads Global: <level> until stepped", async () => {
      renderProject()
      await open("agents.claude.light.model")
      expect(within(dialog()!).getByText("Global: Medium")).toBeTruthy()
    })

    it("one reset removes both keys", async () => {
      const { onWrite } = renderProject()
      const set = cell("agents.claude.model")
      expect(set.getAttribute("data-set")).toBe("true")
      fireEvent.click(within(set).getByTitle("Use global value"))
      await act(async () => {})
      expect(onWrite).toHaveBeenCalledWith([
        { key: "agents.claude.model", remove: true },
        { key: "agents.claude.effort", remove: true },
      ])
    })
  })
})
