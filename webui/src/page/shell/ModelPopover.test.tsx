import { cleanup, fireEvent, screen } from "@testing-library/react"
import { useState } from "react"
import { afterEach, describe, expect, it, vi } from "vitest"
import type { SessionModelRow, SessionModelsResponse } from "../../generated/server"
import { useIsTopLayer } from "../../ui/modal/layers"
import { renderThemed } from "../../ui/render"
import { DeviceContext } from "../../useWide"
import { ModelPopover, type ModelPopoverProps } from "./ModelPopover"
import { buildPickerList, effortFor } from "../../shell/modelPickerList"

afterEach(cleanup)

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

const MODELS = list(
  row("claude-opus-5-5", { family: "opus", version: { major: 5, minor: 5 } }),
  row("claude-opus-4-1", {
    family: "opus",
    version: { major: 4, minor: 1 },
    latest: "claude-opus-5-5",
  }),
  row("claude-sonnet-5-5", { family: "sonnet", version: { major: 5, minor: 5 } }),
  row("claude-haiku-4-5", { family: "haiku", version: { major: 4, minor: 5 } }),
)

function show(
  over: Partial<ModelPopoverProps> = {},
  models: SessionModelsResponse | undefined = MODELS,
) {
  const onApply = vi.fn()
  renderThemed(
    <ModelPopover
      list={buildPickerList(models, { harness: "claude", model: "claude-sonnet-5-5" })}
      selectedId="claude-sonnet-5-5"
      effort="high"
      effortFor={(r, w) => effortFor(r, w, "claude")}
      onApply={onApply}
      {...over}
    />,
  )
  return onApply
}

const radios = () => screen.getAllByRole("radio").map((r) => r.textContent)

describe("the list", () => {
  it("has the name Choose model, a filter and no key hints", () => {
    show()
    expect(screen.getByRole("dialog", { name: "Choose model" })).toBeTruthy()
    expect(screen.getByPlaceholderText("Filter models…")).toBeTruthy()
    expect(document.body.textContent).not.toMatch(/esc|↵/i)
  })

  it("shows no key hints on a phone", () => {
    renderThemed(
      <DeviceContext.Provider value="phone">
        <Layered over={{}} />
      </DeviceContext.Provider>,
    )
    expect(screen.getByRole("dialog", { name: "Choose model" })).toBeTruthy()
    expect(document.body.textContent).not.toMatch(/esc|↵/i)
  })

  it("shows the top row first with its dim name, and a check on the picked row", () => {
    show({ topRow: { label: "Default", dim: "Opus 5.5" }, selectedId: "claude-sonnet-5-5" })
    const rows = screen.getAllByRole("radio")
    expect(rows[0].textContent).toContain("Default")
    expect(rows[0].textContent).toContain("Opus 5.5")
    expect(rows[0].getAttribute("aria-checked")).toBe("false")
    const checked = rows.filter((r) => r.getAttribute("aria-checked") === "true")
    expect(checked).toHaveLength(1)
    expect(checked[0].textContent).toMatch(/Sonnet/)
  })

  it("checks the top row when it is the pick", () => {
    show({ topRow: { label: "Default" }, selectedId: null })
    expect(screen.getAllByRole("radio")[0].getAttribute("aria-checked")).toBe("true")
  })

  it("ends the short list with More models (N), opens the full list, then Fewer models", () => {
    show()
    expect(radios()).toHaveLength(3)
    fireEvent.click(screen.getByText("More models (1)"))
    expect(radios()).toHaveLength(4)
    fireEvent.click(screen.getByText("Fewer models"))
    expect(radios()).toHaveLength(3)
    expect(screen.getByText("More models (1)")).toBeTruthy()
  })

  it("keeps a picked hidden row in the short list and out of the More count", () => {
    show({ selectedId: "claude-opus-4-1" })
    expect(radios()).toHaveLength(4)
    expect(screen.queryByText(/More models/)).toBeNull()
    fireEvent.change(screen.getByPlaceholderText("Filter models…"), { target: { value: "o41" } })
    fireEvent.change(screen.getByPlaceholderText("Filter models…"), { target: { value: "" } })
    expect(radios()).toHaveLength(4)
    expect(radios().at(-1)).toMatch(/4\.1|4-1/)
  })

  it("has no More row when nothing is hidden", () => {
    show({}, list(row("claude-sonnet-5-5", { family: "sonnet", version: { major: 5, minor: 5 } })))
    expect(screen.queryByText(/More models/)).toBeNull()
  })

  it("dims outdated rows once the full list is open", () => {
    show()
    fireEvent.click(screen.getByText("More models (1)"))
    const old = screen.getAllByRole("radio").find((r) => /4\.1|4-1/.test(r.textContent ?? ""))
    const fresh = screen.getAllByRole("radio").find((r) => /Haiku/.test(r.textContent ?? ""))
    expect(old).toBeTruthy()
    expect(getComputedStyle(old!).color).not.toBe(getComputedStyle(fresh!).color)
  })
})

describe("the filter", () => {
  it("searches every model, best first, and drops the More row", () => {
    show()
    fireEvent.change(screen.getByPlaceholderText("Filter models…"), { target: { value: "o55" } })
    expect(radios()[0]).toMatch(/Opus/)
    expect(screen.queryByText(/More models|Fewer models/)).toBeNull()
  })

  it("says No model matches.", () => {
    show()
    fireEvent.change(screen.getByPlaceholderText("Filter models…"), { target: { value: "zzzz" } })
    expect(screen.getByText("No model matches.")).toBeTruthy()
  })

  it("shows only the top row and the current model while the list is unavailable", () => {
    show({ topRow: { label: "Default" }, unavailable: true })
    expect(radios()).toHaveLength(2)
    expect(screen.queryByText(/More models/)).toBeNull()
  })

  it("shows a saved model that is absent from the list as a checked row", () => {
    show({
      unavailable: true,
      selectedId: "claude-mystery-1",
      list: buildPickerList(undefined, { harness: "claude", model: "claude-mystery-1" }),
    })
    const [only] = screen.getAllByRole("radio")
    expect(only.getAttribute("aria-checked")).toBe("true")
  })
})

describe("keys", () => {
  it("moves with Up and Down and stops at the ends", () => {
    show({ topRow: { label: "Default" } })
    const filter = screen.getByPlaceholderText("Filter models…")
    filter.focus()
    fireEvent.keyDown(filter, { key: "ArrowUp" })
    expect(document.activeElement).toBe(filter)
    fireEvent.keyDown(filter, { key: "ArrowDown" })
    expect(document.activeElement).toBe(screen.getAllByRole("radio")[0])
    fireEvent.keyDown(document.activeElement!, { key: "ArrowDown" })
    expect(document.activeElement).toBe(screen.getAllByRole("radio")[1])
    for (let i = 0; i < 10; i++) fireEvent.keyDown(document.activeElement!, { key: "ArrowDown" })
    expect(document.activeElement).toBe(screen.getByText("More models (1)"))
  })

  it("applies the first filtered row on Enter in the filter", () => {
    const onApply = show()
    const filter = screen.getByPlaceholderText("Filter models…")
    fireEvent.change(filter, { target: { value: "haiku" } })
    fireEvent.keyDown(filter, { key: "Enter" })
    expect(onApply).toHaveBeenCalledTimes(1)
    expect(onApply.mock.calls[0][0].id).toBe("claude-haiku-4-5")
    expect(onApply.mock.calls[0][1]).toBe("high")
  })

  it("applies the focused row on Enter", () => {
    const onApply = show({ topRow: { label: "Default" } })
    const rows = screen.getAllByRole("radio")
    rows[2].focus()
    fireEvent.keyDown(rows[2], { key: "Enter" })
    expect(onApply.mock.calls[0][0].id).toBeTruthy()
    rows[0].focus()
    fireEvent.keyDown(rows[0], { key: "Enter" })
    expect(onApply.mock.calls[1][0]).toBe("top")
  })
})

const stepper = () => screen.queryByTestId("effort-stepper")
const arrow = (name: "Lower effort" | "Higher effort") =>
  screen.getByRole("button", { name }) as HTMLButtonElement
const filterBox = () => screen.getByPlaceholderText("Filter models…")

describe("the effort stepper", () => {
  it("shows the level of the selected model between two arrows", () => {
    show({ effort: "medium" })
    expect(stepper()?.textContent).toBe("Medium")
  })

  it("shows no stepper for a model without levels", () => {
    show(
      {},
      list(
        row("claude-sonnet-5-5", {
          efforts: [],
          family: "sonnet",
          version: { major: 5, minor: 5 },
        }),
      ),
    )
    expect(stepper()).toBeNull()
  })

  it("disables the first and last arrow and never wraps", () => {
    const onEffort = vi.fn()
    show({ effort: "low", onEffort })
    expect(arrow("Lower effort").disabled).toBe(true)
    fireEvent.click(arrow("Lower effort"))
    expect(onEffort).not.toHaveBeenCalled()
    fireEvent.click(arrow("Higher effort"))
    expect(onEffort).toHaveBeenLastCalledWith("medium")
    cleanup()
    const again = vi.fn()
    show({ effort: "high", onEffort: again })
    expect(arrow("Higher effort").disabled).toBe(true)
    fireEvent.click(arrow("Higher effort"))
    expect(again).not.toHaveBeenCalled()
  })

  it("applies the effort rule to a wanted level the model lacks", () => {
    show({ effort: "max" })
    expect(stepper()?.textContent).toBe("High")
  })

  it("shows a dim Agent default when no effort is known", () => {
    show({ effort: "" })
    expect(stepper()?.textContent).toContain("Agent default")
  })

  it("shows Agent default alone, with no arrows, when no model is picked either", () => {
    show({ effort: "", selectedId: null, topRow: { label: "Default" } })
    expect(screen.getByText("Agent default")).toBeTruthy()
    expect(screen.queryByRole("button", { name: "Higher effort" })).toBeNull()
    expect(screen.queryByRole("button", { name: "Lower effort" })).toBeNull()
  })

  it("steps the model the top row stands for when topId names it", () => {
    const onEffort = vi.fn()
    show({
      effort: "medium",
      selectedId: null,
      topRow: { label: "Default" },
      topId: "claude-sonnet-5-5",
      onEffort,
    })
    expect(stepper()?.textContent).toBe("Medium")
    fireEvent.click(arrow("Higher effort"))
    expect(onEffort).toHaveBeenLastCalledWith("high")
  })
})

describe("Left and Right", () => {
  it("step the effort from the filter and from a list row when the filter is empty", () => {
    const onEffort = vi.fn()
    show({ effort: "medium", onEffort })
    fireEvent.keyDown(filterBox(), { key: "ArrowRight" })
    expect(onEffort).toHaveBeenLastCalledWith("high")
    fireEvent.keyDown(screen.getAllByRole("radio")[0], { key: "ArrowLeft" })
    expect(onEffort).toHaveBeenLastCalledWith("low")
  })

  it("leave the effort alone once the filter has text", () => {
    const onEffort = vi.fn()
    show({ effort: "medium", onEffort })
    fireEvent.change(filterBox(), { target: { value: "son" } })
    fireEvent.keyDown(filterBox(), { key: "ArrowRight" })
    expect(onEffort).not.toHaveBeenCalled()
  })

  it("do nothing extra on the stepper's own arrows", () => {
    const onEffort = vi.fn()
    show({ effort: "medium", onEffort })
    fireEvent.keyDown(arrow("Higher effort"), { key: "ArrowRight" })
    expect(onEffort).not.toHaveBeenCalled()
  })

  it("move between the Harness tabs, and a tab click gives the harness", () => {
    const onHarness = vi.fn()
    const onEffort = vi.fn()
    show({ harness: "claude", onHarness, onEffort })
    const claude = screen.getByRole("tab", { name: "Claude" })
    const codex = screen.getByRole("tab", { name: "Codex" })
    claude.focus()
    fireEvent.keyDown(claude, { key: "ArrowRight" })
    expect(document.activeElement).toBe(codex)
    fireEvent.keyDown(codex, { key: "ArrowLeft" })
    expect(document.activeElement).toBe(claude)
    expect(onEffort).not.toHaveBeenCalled()
    fireEvent.click(codex)
    expect(onHarness).toHaveBeenCalledWith("codex")
    fireEvent.click(claude)
    expect(onHarness).toHaveBeenLastCalledWith("claude")
  })

  it("show no Harness row without the prop", () => {
    show()
    expect(screen.queryByRole("tab")).toBeNull()
  })
})

function Above() {
  useIsTopLayer()
  return <div>above</div>
}

function Layered({ over }: { over: Partial<ModelPopoverProps> }) {
  const [above, setAbove] = useState(false)
  return (
    <>
      <button type="button" onClick={() => setAbove(true)}>
        opener
      </button>
      <ModelPopover
        list={buildPickerList(MODELS, { harness: "claude", model: "claude-sonnet-5-5" })}
        selectedId="claude-sonnet-5-5"
        effort="high"
        effortFor={(r, w) => effortFor(r, w, "claude")}
        onApply={() => {}}
        {...over}
      />
      {above && <Above />}
    </>
  )
}

describe("layers, focus and clicks", () => {
  it("closes on Escape, also with the filter focused", () => {
    const onClose = vi.fn()
    show({ onClose })
    expect(document.activeElement).toBe(filterBox())
    fireEvent.keyDown(filterBox(), { key: "Escape" })
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it("does not close on Escape while another layer is on top", () => {
    const onClose = vi.fn()
    renderThemed(<Layered over={{ onClose }} />)
    fireEvent.click(screen.getByText("opener"))
    fireEvent.keyDown(document.body, { key: "Escape" })
    expect(onClose).not.toHaveBeenCalled()
  })

  it("focuses the filter on desktop and the body on a phone", () => {
    show()
    expect(document.activeElement).toBe(filterBox())
    cleanup()
    renderThemed(
      <DeviceContext.Provider value="phone">
        <Layered over={{}} />
      </DeviceContext.Provider>,
    )
    expect(document.activeElement).toBe(screen.getByRole("dialog"))
  })

  it("focuses the filter on a phone when focusFilter is set", () => {
    renderThemed(
      <DeviceContext.Provider value="phone">
        <Layered over={{ focusFilter: true }} />
      </DeviceContext.Provider>,
    )
    expect(document.activeElement).toBe(filterBox())
  })

  it("returns focus to the opener on close, or to the supplied target after an apply", () => {
    const opener = document.createElement("button")
    document.body.append(opener)
    opener.focus()
    show()
    expect(document.activeElement).toBe(filterBox())
    cleanup()
    expect(document.activeElement).toBe(opener)

    const target = document.createElement("button")
    document.body.append(target)
    opener.focus()
    const onApply = show({ applyFocus: () => target })
    fireEvent.click(screen.getAllByRole("radio")[0])
    expect(onApply).toHaveBeenCalled()
    cleanup()
    expect(document.activeElement).toBe(target)
  })

  it("closes on a mousedown outside, not on one inside or a focus move", () => {
    const onClose = vi.fn()
    show({ onClose })
    fireEvent.mouseDown(filterBox())
    expect(onClose).not.toHaveBeenCalled()
    document.body.focus()
    expect(onClose).not.toHaveBeenCalled()
    fireEvent.mouseDown(document.body)
    expect(onClose).toHaveBeenCalledTimes(1)
  })
})

describe("sizing", () => {
  it("caps the height at the visual viewport minus 16px and follows its resize", () => {
    const handlers: Record<string, () => void> = {}
    const vv = {
      height: 600,
      addEventListener: vi.fn((t: string, h: () => void) => {
        handlers[t] = h
      }),
      removeEventListener: vi.fn(),
    }
    vi.stubGlobal("visualViewport", vv)
    show()
    const dialog = screen.getByRole("dialog")
    expect(dialog.style.maxHeight).toBe("584px")
    vv.height = 400
    handlers.resize()
    expect(dialog.style.maxHeight).toBe("384px")
    cleanup()
    expect(vv.removeEventListener).toHaveBeenCalledWith("resize", handlers.resize)
    vi.unstubAllGlobals()
  })
})
