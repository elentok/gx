import { fireEvent, screen } from "@testing-library/react"
import { expect, test } from "vitest"
import { DEFAULT_TIER } from "../../tiers"
import { renderThemed } from "../../ui/render"
import { DeviceContext, type Device } from "../../useWide"
import { DraftModelPicker } from "./DraftModelPicker"

const picker = (tierPick?: Parameters<typeof DraftModelPicker>[0]["tierPick"], model = "fable") => (
  <DraftModelPicker
    settings={{ harness: "claude", model, effort: "" }}
    tree={undefined}
    defaults={{ model: "", effort: "" }}
    tierPick={tierPick}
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
  renderThemed(picker(undefined, model))
  fireEvent.click(screen.getByTestId("draft-model-button"))
  const row = await screen.findByRole("radio", { name })
  expect(row.getAttribute("aria-checked")).toBe("true")
  expect(screen.queryByText("current")).toBeNull()
  const undimmed = getComputedStyle(screen.getByRole("radio", { name: /^Default/ })).color
  expect(getComputedStyle(row).color !== undimmed).toBe(dim)
})

const newSession = { tier: DEFAULT_TIER, onTier: () => {} }
const free = "var(--available-height)"

test.each<[string, Device, typeof newSession | undefined, string]>([
  ["New session on desktop", "desktop", newSession, "min(362px, var(--available-height))"],
  ["New session on a phone", "phone", newSession, free],
  ["a draft on desktop", "desktop", undefined, free],
])("the popover height limit of %s", async (_, device, tierPick, limit) => {
  renderThemed(<DeviceContext.Provider value={device}>{picker(tierPick)}</DeviceContext.Provider>)
  fireEvent.click(screen.getByTestId("draft-model-button"))
  await screen.findAllByRole("dialog")
  const content = document.querySelector("[data-scope='popover'][data-part='content']")!
  expect(getComputedStyle(content).maxHeight).toBe(limit)
})
