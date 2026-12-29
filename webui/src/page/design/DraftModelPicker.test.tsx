import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react"
import { afterEach, expect, test } from "vitest"
import { press, tick } from "../../shell/press.testutil"
import { DEFAULT_TIER } from "../../tiers"
import { renderThemed } from "../../ui/render"
import { DeviceContext, type Device } from "../../useWide"
import { DraftModelPicker } from "./DraftModelPicker"

afterEach(cleanup)

type Mode = Parameters<typeof DraftModelPicker>[0]["mode"]

const chat: Mode = { kind: "chat" }

const picker = (mode: Mode = chat, model = "fable", harness = "claude") => (
  <DraftModelPicker
    settings={{ harness, model, effort: "" }}
    tree={undefined}
    defaults={{ model: "", effort: "" }}
    mode={mode}
    onChange={() => {}}
    fetchModels={async () => ({
      models: [
        { id: "claude-fable-5-2", family: "fable", version: { major: 5, minor: 2 }, efforts: [] },
        {
          id: "claude-fable-5-1",
          family: "fable",
          version: { major: 5, minor: 1 },
          latest: "claude-fable-5-2",
          efforts: [],
        },
      ],
      aliases: [],
      refreshing: false,
      default_model: "",
      default_effort: "",
    })}
  />
)

test("the button reads the versioned short name before the picker is opened", async () => {
  renderThemed(picker())
  expect(await screen.findByRole("button", { name: "Open model picker: Fable 5.2" })).toBeTruthy()
})

test.each<[string, string, RegExp, boolean]>([
  ["a plain", "claude-fable-5-2", /Fable 5\.2/, false],
  ["an older", "claude-fable-5-1", /Fable 5\.1/, true],
])("%s picked row is listed and checked, with no current tag", async (_, model, name, dim) => {
  renderThemed(picker(chat, model))
  fireEvent.click(screen.getByTestId("draft-model-button"))
  const row = await screen.findByRole("radio", { name })
  expect(row.getAttribute("aria-checked")).toBe("true")
  expect(screen.queryByText("current")).toBeNull()
  const undimmed = getComputedStyle(screen.getByRole("radio", { name: /^Default/ })).color
  expect(getComputedStyle(row).color !== undimmed).toBe(dim)
})

const openPicker = async () => {
  renderThemed(picker())
  fireEvent.click(screen.getByTestId("draft-model-button"))
  await screen.findByRole("dialog", { name: "Choose model" })
  await tick()
}
const filter = () => screen.queryByPlaceholderText("Filter models…")

test("a focus move to the page keeps the picker open", async () => {
  await openPicker()
  const outside = document.body.appendChild(document.createElement("input"))
  act(() => outside.focus())
  await tick()
  await tick()
  expect(filter()).toBeTruthy()
  outside.remove()
})

test.each<[string, () => unknown]>([
  ["Escape", () => fireEvent.keyDown(filter()!, { key: "Escape" })],
  ["a press outside", () => press(document.body)],
])("%s closes the picker", async (_, dismiss) => {
  await openPicker()
  expect(screen.getAllByRole("dialog")).toHaveLength(1)
  await dismiss()
  await waitFor(() => expect(filter()).toBeNull())
})

const newSession: Mode = { kind: "new-session", tier: DEFAULT_TIER, onTier: () => {} }
const design: Mode = { kind: "design", projectHarness: "codex", tier: "strongest" }
const free = "var(--available-height)"

test("tier rows show only in New session", async () => {
  const shown: boolean[] = []
  for (const mode of [chat, design, newSession]) {
    renderThemed(picker(mode))
    fireEvent.click(screen.getByTestId("draft-model-button"))
    await screen.findByRole("dialog", { name: "Choose model" })
    shown.push(!!document.querySelector("[data-mock-part^=tier-row-]"))
    cleanup()
  }
  expect(shown).toEqual([false, false, true])
})

test("a design draft that holds no harness reads the project's", async () => {
  renderThemed(picker(design, "", ""))
  fireEvent.click(screen.getByTestId("draft-model-button"))
  const tab = await screen.findByRole("tab", { name: "Codex" })
  expect(tab.getAttribute("aria-selected")).toBe("true")
})

test.each<[string, Device, Mode, string]>([
  ["New session on desktop", "desktop", newSession, "min(362px, var(--available-height))"],
  ["New session on a phone", "phone", newSession, free],
  ["a draft on desktop", "desktop", chat, free],
])("the popover height limit of %s", async (_, device, mode, limit) => {
  renderThemed(<DeviceContext.Provider value={device}>{picker(mode)}</DeviceContext.Provider>)
  fireEvent.click(screen.getByTestId("draft-model-button"))
  await screen.findAllByRole("dialog")
  const content = document.querySelector("[data-scope='popover'][data-part='content']")!
  expect(getComputedStyle(content).maxHeight).toBe(limit)
})
