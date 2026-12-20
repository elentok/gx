import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { ChakraProvider } from "@chakra-ui/react"
import type { ReactElement } from "react"
import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { BLOCKED_LOGINS, loginConnection, OPEN_LOGINS } from "../claude/claudeTestKit"
import { system } from "../ui/theme"
import { AppToaster } from "../ui/toaster"
import type { SessionInfo, SessionUsage } from "../generated/server"
import { renderThemed } from "../ui/render"
import { modelName } from "../modelName"
import { WideContext } from "../useWide"
import { COST_COLOR } from "./CostPopover"
import { FooterLine } from "./FooterLine"
import { SwitchLine } from "./modelSwitch"
import { OutdatedModel } from "./OutdatedModel"

const { posted, openPicker } = vi.hoisted(() => ({ posted: vi.fn(), openPicker: vi.fn() }))
vi.mock("../shell/modelPickerOpen", () => ({ openModelPicker: openPicker }))
vi.mock("./open", async (original) => ({
  ...(await original<typeof import("./open")>()),
  postSwitchSession: posted,
}))

beforeEach(() => {
  posted.mockReset().mockResolvedValue({})
  openPicker.mockReset()
})
afterEach(cleanup)

// usage is partial here: the wire type still requires a legacy field until the wire drops it.
type SessionOver = Omit<Partial<SessionInfo>, "usage"> & { usage?: Partial<SessionUsage> }

const session = (over: SessionOver = {}): SessionInfo =>
  ({
    id: "s-a",
    harness: "claude",
    model: "claude-opus-4-7",
    effort: "high",
    status: { state: "idle" },
    status_changed_at: "2026-01-01T00:00:00Z",
    ...over,
  }) as SessionInfo

const render = (s: SessionInfo, o: { wide?: boolean; ceiling?: number } = {}) => {
  const ceiling = "ceiling" in o ? o.ceiling : 200_000
  return renderThemed(
    <WideContext.Provider value={o.wide ?? true}>
      <FooterLine session={{ ...s, context_ceiling: ceiling }} />
    </WideContext.Provider>,
  )
}

const badge = () => screen.queryByRole("button", { name: "Context" })
const fill = () => Number(screen.getByTestId("context-ring").getAttribute("data-fill"))

test("shows the model family and effort, with no badge before the first reply", () => {
  render(session())
  expect(screen.getByTestId("header-model").textContent).toBe("Opus · high")
  expect(badge()).toBeNull()
})

test("the actions slot holds the buttons the caller passes, at the band's right end", () => {
  renderThemed(
    <FooterLine
      session={session()}
      actions={
        <>
          <button type="button">Expand</button>
          <button type="button">Composer menu</button>
        </>
      }
    />,
  )
  const slot = within(screen.getByTestId("header-actions"))
  expect(slot.getAllByRole("button").map((b) => b.textContent)).toEqual(["Expand", "Composer menu"])
  const model = screen.getByTestId("header-model")
  expect(
    model.compareDocumentPosition(slot.getByRole("button", { name: "Expand" })) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy()
})

test("a phone drops the effort", () => {
  render(session(), { wide: false })
  expect(screen.getByTestId("header-model").textContent).toBe("Opus")
})

test("the band reads model, context with a token count, then cost, with no percentage", () => {
  render(
    session({ context_tokens: 128_000, context_level: "green", usage: { estimated_cost: 1.5 } }),
    { wide: false },
  )
  const band = screen.getByTestId("footer-line")
  const model = screen.getByTestId("header-model")
  const cost = screen.getByRole("button", { name: /Cost details/ })
  expect(badge()!.textContent).toBe("128K")
  expect(model.compareDocumentPosition(badge()!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(badge()!.compareDocumentPosition(cost) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(band.textContent).toContain("≈$")
  expect(band.textContent).not.toContain("%")
})

test("the cost trigger carries the mock hook and its tone, orange then red", () => {
  const limits = { cost_orange_limit: 5, cost_red_limit: 15 }
  render(session({ ...limits, usage: { estimated_cost: 6 } }))
  const cost = screen.getByRole("button", { name: /Cost details/ })
  expect(cost.getAttribute("data-mock-part")).toBe("cost-level")
  expect(cost.getAttribute("data-tone")).toBe("orange")
  cleanup()
  render(session({ ...limits, usage: { estimated_cost: 16 } }))
  expect(screen.getByRole("button", { name: /Cost details/ }).getAttribute("data-tone")).toBe("red")
})

test("with no usage the band shows only the model", () => {
  render(session())
  expect(screen.queryByRole("button", { name: /Cost details/ })).toBeNull()
  expect(badge()).toBeNull()
})

test("only the model name shrinks; cost and context keep their size", () => {
  render(
    session({
      model: "claude-opus-4-7-a-very-long-name",
      context_tokens: 128_000,
      context_level: "green",
      usage: { estimated_cost: 1.5 },
    }),
  )
  const style = getComputedStyle(screen.getByTestId("header-model"))
  expect(style.textOverflow).toBe("ellipsis")
  expect(style.minWidth).toBe("0")
  // The name button is a flex box, so its own text carries the ellipsis.
  const name = screen.getByTestId("model-name-button").firstElementChild!
  expect(getComputedStyle(name).textOverflow).toBe("ellipsis")
  expect(getComputedStyle(name).overflow).toBe("hidden")
  for (const b of [badge()!, screen.getByRole("button", { name: /Cost details/ })]) {
    expect(getComputedStyle(b.closest<HTMLElement>("div")!).flexShrink).toBe("0")
  }
})

test("a Claude model shows its family only, with no harness word", () => {
  render(session({ model: "claude-fable-5-2" }))
  expect(screen.getByTestId("header-model").textContent).toBe("Fable · high")
  expect(screen.queryByTestId("header-harness")).toBeNull()
})

test("a Claude ID modelName cannot prettify still shows its family", () => {
  render(session({ model: "claude-sonnet-5-5-extended-context-preview-2026-long-name" }))
  expect(screen.getByTestId("header-model").textContent).toBe("Sonnet · high")
})

test("orange and red cost resolve to different colours", () => {
  expect(COST_COLOR.orange).not.toBe(COST_COLOR.red)
  expect(system.token(`colors.${COST_COLOR.orange}`)).not.toBe(
    system.token(`colors.${COST_COLOR.red}`),
  )
  expect(system.token(`colors.${COST_COLOR.orange}`)).toBe("#e07b39")
  expect(system.token(`colors.${COST_COLOR.red}`)).toBe("#ff7066")
})

test("the harness is dim and apart from the regular-weight model name", () => {
  render(session({ harness: "codex", model: "gpt-5" }))
  expect(screen.getByTestId("header-harness").textContent).toBe("Codex ")
  expect(getComputedStyle(screen.getByTestId("header-model")).fontWeight).toBe(
    "var(--chakra-font-weights-normal)",
  )
  expect(screen.getByTestId("header-model").contains(screen.getByTestId("header-harness"))).toBe(
    true,
  )
})

test("the badge shows whole thousands and opens context details", async () => {
  render(session({ context_tokens: 70_400, context_level: "green" }))
  expect(badge()!.textContent).toBe("70K")
  fireEvent.click(badge()!)
  const details = await screen.findByRole("dialog", { name: "Context usage" })
  expect(details.textContent).toContain("Latest request input35%")
  expect(details.textContent).toContain("70Kof 200K smart zone")
  expect(details.textContent).not.toContain("headroom")
  expect(details.textContent).not.toContain("over smart zone")
  expect(details.textContent).not.toContain("Used")
})

const arrows = (dialog: HTMLElement) => dialog.querySelectorAll("[data-part='arrow']")

test("the context popover has one arrow, and its trigger is a 32 px button", async () => {
  render(session({ context_tokens: 70_400, context_level: "green" }))
  expect(badge()!.style.height).toBe("32px")
  expect(badge()!.style.paddingBlock).toBe("6px")
  fireEvent.click(badge()!)
  const details = await screen.findByRole("dialog", { name: "Context usage" })
  expect(arrows(details)).toHaveLength(1)
  expect(screen.queryByRole("dialog", { name: "Cost details" })).toBeNull()
})

test("the cost popover has one arrow, and its trigger is a 32 px button", async () => {
  render(costed())
  const trigger = screen.getByRole("button", { name: "Cost details" })
  expect(trigger.style.height).toBe("32px")
  expect(trigger.style.paddingBlock).toBe("6px")
  await openCost()
  expect(arrows(screen.getByRole("dialog", { name: "Cost details" }))).toHaveLength(1)
  expect(screen.queryByRole("dialog", { name: "Context usage" })).toBeNull()
})

test("the popover reports usage above the smart zone with zero remaining", async () => {
  render(session({ context_tokens: 185_375, context_level: "red" }), { ceiling: 130_000 })
  fireEvent.click(badge()!)
  const details = await screen.findByRole("dialog", { name: "Context usage" })
  expect(details.textContent).toContain("143%")
  expect(details.textContent).toContain("185Kof 130K smart zone")
  expect(details.textContent).toContain("Remaining to smart zone0")
  expect(details.textContent).not.toContain("headroom")
  expect(details.textContent).not.toContain("over smart zone")
})

const expectNoCostBlock = (details: ReturnType<typeof within>) => {
  for (const label of [
    "total tokens",
    "Uncached input",
    "Cache reads",
    "Cache writes",
    "Output",
    "Reasoning, included in output",
    "Main agent",
    "Subagents",
    "Conversation, including subagents",
    "This thread only",
  ]) {
    expect(details.queryByText(label)).toBeNull()
  }
  expect(details.queryByText(/\$/)).toBeNull()
  expect(details.queryByText(/Repeated input/)).toBeNull()
}

test("the popover splits Claude context and keeps the cost out of it", async () => {
  render(
    session({
      context_tokens: 70_000,
      context_level: "green",
      usage: {
        input_tokens: 5_000,
        cache_read_tokens: 60_000,
        cache_creation_tokens: 5_000,
        estimated_cost: 4.72,
        compactions: 2,
      },
    }),
  )
  expect(screen.getByRole("button", { name: "Cost details" }).textContent).toBe("≈$4.72")
  fireEvent.click(badge()!)
  const details = within(await screen.findByRole("dialog", { name: "Context usage" }))
  expect(details.getByText("Reused cache")).toBeTruthy()
  expect(details.getByText("60K")).toBeTruthy()
  expect(details.getByText("New input")).toBeTruthy()
  expect(details.getByText("Newly cached")).toBeTruthy()
  expect(details.getByText("2 compactions")).toBeTruthy()
  expectNoCostBlock(details)
})

test("Codex without an estimated cost has no cost figure and no dollars in the context popover", async () => {
  render(session({ context_tokens: 70_000, context_level: "green", usage: { compactions: 1 } }))
  expect(screen.queryByRole("button", { name: "Cost details" })).toBeNull()
  fireEvent.click(badge()!)
  expectNoCostBlock(within(await screen.findByRole("dialog", { name: "Context usage" })))
})

const kind = (tokens: number, dollars: number, price_per_million?: number) => ({
  tokens,
  dollars,
  price_per_million,
})

const costed = (over: Partial<NonNullable<SessionInfo["usage"]>> = {}, cost = {}) =>
  session({
    usage: {
      estimated_cost: 4.72,
      scope: "conversation",
      cost: {
        input: kind(1_200, 0.4, 3),
        cache_read: kind(2_000_000, 1.2, 0.3),
        cache_write: kind(50_000, 0.9),
        output: kind(30_000, 2.22, 15),
        models: [{ name: "claude-opus-4-7", dollars: 4.72, tokens: 1, role: "both" }],
        main_dollars: 4.72,
        subagent_dollars: 0,
        prices_read: "2026-01-01",
        ...cost,
      },
      ...over,
    },
  })

const openCost = async () => {
  fireEvent.click(screen.getByRole("button", { name: "Cost details" }))
  return within(await screen.findByRole("dialog", { name: "Cost details" }))
}

test("the cost figure is a button with the regular colour and no old title", () => {
  render(costed())
  const trigger = screen.getByRole("button", { name: "Cost details" })
  expect(trigger.textContent).toBe("≈$4.72")
  expect(trigger.getAttribute("data-tone")).toBe("regular")
  expect(screen.queryByTitle("Estimated chat cost")).toBeNull()
})

const costTone = (cost: number, limits = { cost_orange_limit: 5, cost_red_limit: 15 }) => {
  cleanup()
  render({ ...costed({ estimated_cost: cost }), ...limits })
  return screen.getByRole("button", { name: "Cost details" }).getAttribute("data-tone")
}

test("the cost trigger is regular up to the first limit, orange above it, red above the second", () => {
  expect(costTone(4.72)).toBe("regular")
  expect(costTone(5)).toBe("regular")
  expect(costTone(5.01)).toBe("orange")
  expect(costTone(15)).toBe("orange")
  expect(costTone(15.01)).toBe("red")
})

test("the cost colour follows the session's own limits", () => {
  const limits = { cost_orange_limit: 8, cost_red_limit: 20 }
  expect(costTone(7, limits)).toBe("regular")
  expect(costTone(10, limits)).toBe("orange")
  expect(costTone(21, limits)).toBe("red")
})

test("the cost popover shows head, scope and the kind rows, and unmounts on close", async () => {
  render(costed())
  const pop = await openCost()
  expect(pop.getByText("Estimated cost")).toBeTruthy()
  expect(pop.getByText("≈$4.72")).toBeTruthy()
  expect(pop.getByText("Conversation, including subagents")).toBeTruthy()
  expect(pop.getByText("1.2K tokens · $3/M")).toBeTruthy()
  expect(pop.getByText("2M tokens · $0.30/M")).toBeTruthy()
  expect(pop.getByText("50K tokens")).toBeTruthy()
  expect(pop.getByText("$0.90")).toBeTruthy()
  const labels = pop.getAllByText(/^(Uncached input|Cache reads|Cache writes|Output)$/)
  expect(labels.map((l) => l.textContent)).toEqual([
    "Uncached input",
    "Cache reads",
    "Cache writes",
    "Output",
  ])
  // The popover attaches its Escape listener a tick after it opens, so a single early press can be
  // lost when this test runs alone. Press again on each retry; extra presses are harmless.
  await waitFor(() => {
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })
    expect(screen.queryByRole("dialog", { name: "Cost details" })).toBeNull()
  })
})

// jsdom does not turn Enter or Space into a click, the browser does for a native button.
test("the cost trigger is a native button, so Enter and Space open it", () => {
  render(costed())
  const trigger = screen.getByRole("button", { name: "Cost details" })
  expect(trigger.tagName).toBe("BUTTON")
  expect(trigger.getAttribute("type")).toBe("button")
})

test("a kind with no server price shows no /M, and a zero-token kind has no row", async () => {
  render(
    costed({}, { input: kind(0, 0), cache_write: kind(50_000, 0.9), output: kind(30_000, 2.22) }),
  )
  const pop = await openCost()
  expect(pop.queryByText("Uncached input")).toBeNull()
  expect(pop.getByText("50K tokens")).toBeTruthy()
  expect(pop.getByText("30K tokens")).toBeTruthy()
})

test("a Codex thread says so, and two models show the count", async () => {
  const models = [
    { name: "gpt-5", dollars: 1, tokens: 1, role: "" },
    { name: "", dollars: 1, tokens: 1, role: "" },
  ]
  render(costed({ scope: "thread" }, { models }))
  const pop = await openCost()
  expect(pop.getByText("This thread only · 2 models")).toBeTruthy()
})

test("each row rounds on its own, so rows can differ from the total", async () => {
  render(
    costed(
      { estimated_cost: 0.018 },
      {
        input: kind(10, 0.006),
        cache_read: kind(10, 0.006),
        cache_write: kind(0, 0),
        output: kind(10, 0.006),
      },
    ),
  )
  const pop = await openCost()
  expect(pop.getAllByText("$0.01")).toHaveLength(3)
  expect(pop.getByText("≈$0.02")).toBeTruthy()
})

test("a session with no estimated cost shows no figure", () => {
  render(costed({ estimated_cost: undefined }))
  expect(screen.queryByRole("button", { name: "Cost details" })).toBeNull()
})

const m = (name: string, dollars: number, role = "main", fallback_row?: string) => ({
  name,
  dollars,
  tokens: 1,
  role,
  fallback_row,
})

test("mixed one-hour writes show the one-hour line and no price; all one-hour shows the price", async () => {
  const { unmount } = render(costed({}, { write_1h_tokens: 80_000, cache_write: kind(100_000, 1) }))
  const pop = await openCost()
  expect(pop.getByText("Cache writes include 80K one-hour writes at a higher price.")).toBeTruthy()
  unmount()
  cleanup()
  render(costed({}, { write_1h_tokens: 100_000, cache_write: kind(100_000, 1, 6) }))
  const pop2 = await openCost()
  expect(pop2.getByText("100K tokens · $6/M")).toBeTruthy()
  expect(pop2.queryByText(/one-hour writes/)).toBeNull()
})

test("a row that mixes long-prompt requests shows the line; all long-prompt shows the price", async () => {
  const { unmount } = render(costed({}, { long_prompt_replies: 3, input: kind(1_200, 0.4) }))
  const pop = await openCost()
  expect(pop.getByText("3 requests were priced at the higher long-prompt rate.")).toBeTruthy()
  unmount()
  cleanup()
  render(
    costed(
      {},
      {
        long_prompt_replies: 3,
        input: kind(1_200, 0.4, 6),
        cache_write: kind(50_000, 0.9, 7.5),
      },
    ),
  )
  const pop2 = await openCost()
  expect(pop2.queryByText(/long-prompt rate/)).toBeNull()
})

test("Codex reasoning shows only when the server reports it", async () => {
  const { unmount } = render(costed({}, { reasoning_tokens: 31_000 }))
  const pop = await openCost()
  expect(pop.getByText("Output includes 31K reasoning tokens.")).toBeTruthy()
  unmount()
  cleanup()
  render(costed())
  const pop2 = await openCost()
  expect(pop2.queryByText(/reasoning tokens/)).toBeNull()
})

test("Codex with two models shows By model without role tags", async () => {
  render(costed({ scope: "thread" }, { models: [m("gpt-5", 3, ""), m("gpt-5-mini", 1.72, "")] }))
  const pop = await openCost()
  expect(pop.getByText("By model")).toBeTruthy()
  expect(pop.queryByText(/· main/)).toBeNull()
  expect(pop.queryByText("Main agent and subagents")).toBeNull()
})

test("Codex with one model and no role shows no Main/Subagents bar", async () => {
  render(costed({ scope: "thread" }, { models: [m("gpt-5", 4.72, "")] }))
  const pop = await openCost()
  expect(pop.getByText("This thread only")).toBeTruthy()
  expect(pop.queryByText("Main agent and subagents")).toBeNull()
})

test("a fallback model with no name shows Unknown model in the notes", async () => {
  render(costed({ scope: "thread" }, { models: [m("", 1, "", "gpt-5")] }))
  const pop = await openCost()
  fireEvent.click(disclosure(pop))
  expect(pop.getByText(/Unknown model has no price of its own/)).toBeTruthy()
})

test("a price prints exactly: 0.175 keeps its digits, 0.30 keeps two", async () => {
  render(costed({}, { cache_read: kind(2_000_000, 1.2, 0.175), input: kind(1_200, 0.4, 0.3) }))
  const pop = await openCost()
  expect(pop.getByText("2M tokens · $0.175/M")).toBeTruthy()
  expect(pop.getByText("1.2K tokens · $0.30/M")).toBeTruthy()
})

test("By model keeps the server order, with tags and the main/subagent bar", async () => {
  render(
    costed(
      {},
      {
        models: [m("c-model", 2, "both"), m("a-model", 1, "main"), m("b-model", 1, "subagent")],
        main_dollars: 3,
        subagent_dollars: 1.72,
      },
    ),
  )
  const pop = await openCost()
  const rows = pop.getAllByTestId("model-row").map((r) => r.textContent ?? "")
  expect(rows[0]).toContain(modelName("c-model"))
  expect(rows[1]).toContain(modelName("a-model"))
  expect(rows[2]).toContain(modelName("b-model"))
  expect(rows[0]).toContain("· main · subagent")
  expect(rows[1]).toContain("· main")
  expect(rows[1]).not.toContain("subagent")
  expect(rows[2]).toContain("· subagent")
  expect(pop.getByText("Main agent and subagents")).toBeTruthy()
  expect(pop.getByText("Main $3.00")).toBeTruthy()
  expect(pop.getByText("Subagents $1.72")).toBeTruthy()
})

test("Claude with no subagents has no tags and no split; one model has no By model", async () => {
  const { unmount } = render(costed({}, { models: [m("a", 1), m("b", 2)] }))
  const pop = await openCost()
  expect(pop.getByText("By model")).toBeTruthy()
  expect(pop.queryByText(/· main/)).toBeNull()
  expect(pop.queryByText("Main agent and subagents")).toBeNull()
  unmount()
  cleanup()
  render(costed())
  expect((await openCost()).queryByText("By model")).toBeNull()
})

test("a fallback model shows the priced-as row, an empty name shows Unknown model", async () => {
  render(costed({}, { models: [m("claude-x", 2, "main", "claude-opus-4-7"), m("", 1)] }))
  const pop = await openCost()
  expect(pop.getByText(`Priced as ${modelName("claude-opus-4-7")}`)).toBeTruthy()
  expect(pop.getByText("Unknown model")).toBeTruthy()
})

test("three model rows of $0.006 show $0.01 each and the total $0.02", async () => {
  render(
    costed(
      { estimated_cost: 0.018 },
      {
        input: kind(0, 0),
        cache_read: kind(0, 0),
        cache_write: kind(0, 0),
        output: kind(0, 0),
        models: [m("a", 0.006), m("b", 0.006), m("c", 0.006)],
      },
    ),
  )
  const pop = await openCost()
  const rows = pop.getAllByTestId("model-row").map((r) => r.textContent?.match(/\$0\.\d\d/)?.[0])
  expect(rows).toEqual(["$0.01", "$0.01", "$0.01"])
  expect(pop.getByText("≈$0.02")).toBeTruthy()
})

test("Codex details distinguish context, cumulative subsets, and stale readings", async () => {
  render(
    session({
      context_tokens: 70_000,
      context_level: "green",
      usage: {
        first_context: 20_000,
        peak_context: 90_000,
        model_context_window: 475_000,
        scope: "thread",
        context_stale: true,
        compactions: 1,
      },
    }),
  )
  fireEvent.click(badge()!)
  const details = within(await screen.findByRole("dialog", { name: "Context usage" }))
  for (const label of [
    "First request",
    "Peak request",
    "Remaining to smart zone",
    "Reported model capacity",
    "1 compaction",
  ]) {
    expect(details.getByText(label)).toBeTruthy()
  }
  expect(details.getByRole("status").textContent).toContain("Waiting for a new request reading")
  expectNoCostBlock(details)
})

test("Claude details show main and subagent accounting including a reported zero", async () => {
  render(
    session({
      context_tokens: 70_000,
      context_level: "green",
      usage: { scope: "conversation" },
    }),
  )
  fireEvent.click(badge()!)
  const details = within(await screen.findByRole("dialog", { name: "Context usage" }))
  expectNoCostBlock(details)
  expect(details.queryByText("First request")).toBeNull()
  expect(details.queryByText("Reported model capacity")).toBeNull()
})

test("a reported zero subagent cost still shows the main and subagent split in the cost popover", async () => {
  render(costed({}, { main_dollars: 4.72, subagent_dollars: 0 }))
  const pop = await openCost()
  expect(pop.getByText("Main $4.72")).toBeTruthy()
  expect(pop.getByText("Subagents $0.00")).toBeTruthy()
})

test("each level maps to its own colour", () => {
  const tone = (level: "green" | "yellow" | "orange" | "red") => {
    render(session({ context_tokens: 1000, context_level: level }))
    const t = document.querySelector("[data-tone]")!.getAttribute("data-tone")
    cleanup()
    return t
  }
  const tones = (["green", "yellow", "orange", "red"] as const).map(tone)
  expect(tones).toEqual(["done", "waiting", "paused", "deadlocked"])
})

test("the ring fills with the count and is full at or above the ceiling", () => {
  render(session({ context_tokens: 50_000, context_level: "green" }))
  const quarter = fill()
  cleanup()
  render(session({ context_tokens: 100_000, context_level: "green" }))
  expect(fill()).toBeGreaterThan(quarter)
  cleanup()
  render(session({ context_tokens: 250_000, context_level: "red" }))
  expect(fill()).toBe(1)
})

test("no ceiling, no badge", () => {
  render(session({ context_tokens: 70_000, context_level: "green" }), { ceiling: undefined })
  expect(badge()).toBeNull()
})

test("while a switch runs, the footer shows the target model and effort with a switching hint", () => {
  render(session({ switching_model: "claude-opus-4-8", switching_effort: "max" }))
  const footer = screen.getByTestId("footer-line")
  expect(footer.textContent).toContain("Opus · max")
  expect(footer.textContent).not.toContain("Opus 4.7")
  expect(screen.getByTestId("switching-hint").textContent).toContain("switching")
})

test("a switch back shows the old model with the hint", () => {
  render(session({ switching_model: "claude-opus-4-6", switching_back: true }))
  expect(screen.getByTestId("footer-line").textContent).toContain("Opus")
  expect(screen.getByTestId("switching-hint")).toBeTruthy()
})

test("no hint when no switch runs", () => {
  render(session())
  expect(screen.queryByTestId("switching-hint")).toBeNull()
})

// The same tree as renderThemed, so a rerender keeps the component's state.
const themed = (ui: ReactElement) => (
  <ChakraProvider value={system}>
    {ui}
    <AppToaster />
  </ChakraProvider>
)
const lineText = () => screen.getByTestId("switch-line").textContent

test("the log line follows the phase: switching, then switched", () => {
  const { rerender } = renderThemed(
    <SwitchLine session={session({ switching_model: "claude-opus-4-8" })} />,
  )
  expect(lineText()).toBe("Switching to Claude Opus 4.8…")
  rerender(themed(<SwitchLine session={session({ model: "claude-opus-4-8" })} />))
  expect(lineText()).toBe("Switched to Claude Opus 4.8.")
})

test("a rollback shows the switching back line, then the failed line", () => {
  const { rerender } = renderThemed(
    <SwitchLine session={session({ switching_model: "claude-opus-4-7", switching_back: true })} />,
  )
  expect(lineText()).toBe("Switching back to Claude Opus 4.7…")
  const failed = session({
    switch_failed_model: "claude-opus-4-8",
    switch_failed_old: "claude-opus-4-7",
  })
  rerender(themed(<SwitchLine session={failed} />))
  expect(lineText()).toBe("Switch to Claude Opus 4.8 failed. Still on Claude Opus 4.7.")
})

test("the rollback lines name the model the footer shows, not the launch alias", () => {
  const { rerender } = renderThemed(
    <SwitchLine
      session={session({ model: "claude-opus-4-6", switching_model: "opus", switching_back: true })}
    />,
  )
  expect(lineText()).toBe("Switching back to Claude Opus 4.6…")
  const failed = session({
    model: "claude-opus-4-6",
    switch_failed_model: "claude-opus-4-8",
    switch_failed_old: "opus",
  })
  rerender(themed(<SwitchLine session={failed} />))
  expect(lineText()).toBe("Switch to Claude Opus 4.8 failed. Still on Claude Opus 4.6.")
})

test("no line when nothing switched", () => {
  renderThemed(<SwitchLine session={session()} />)
  expect(screen.queryByTestId("switch-line")).toBeNull()
})

const outdated = (over: Partial<SessionInfo> = {}) =>
  session({
    latest_model: "claude-opus-4-8",
    latest_family: "opus",
    latest_effort: "high",
    ...over,
  })
const popover = () => screen.findByRole("dialog", { name: "Newer model" })
const switchButton = (pop: HTMLElement) =>
  within(pop).getByRole("button", { name: /Switch to/ }) as HTMLButtonElement

test("an outdated model is a red button that opens the switch popover", async () => {
  render(outdated())
  fireEvent.click(screen.getByTestId("outdated-model"))
  const pop = await popover()
  expect(pop.textContent).toContain("A newer Opus model is available")
  expect(pop.textContent).toContain("Keeps effort high. Only this session changes.")
  expect(switchButton(pop).textContent).toBe("Switch to Claude Opus 4.8")
})

async function openPopover(s: SessionInfo, login: Parameters<typeof loginConnection>[0]) {
  const conn = loginConnection(login)
  renderThemed(
    <conn.wrapper>
      <OutdatedModel session={s} text="Claude Opus 4.7" />
    </conn.wrapper>,
  )
  fireEvent.click(screen.getByTestId("outdated-model"))
  return popover()
}

test.each(BLOCKED_LOGINS)(
  "%s disables the popover's switch, with the note in place of the resume line",
  async (login, title, fix) => {
    const pop = await openPopover(outdated({ status: { state: "exited" } as never }), login)
    expect(switchButton(pop).disabled).toBe(true)
    expect(within(pop).getByText(title)).toBeTruthy()
    expect(within(pop).getByRole("button", { name: fix })).toBeTruthy()
    expect(pop.textContent).not.toContain("Resume the session to switch.")
  },
)

test.each(OPEN_LOGINS)("a %s login leaves the popover's switch enabled", async (login) => {
  expect(switchButton(await openPopover(outdated(), login)).disabled).toBe(false)
})

test("a Codex popover switches while Claude is logged out", async () => {
  const pop = await openPopover(outdated({ harness: "codex" }), "logged-out")
  expect(switchButton(pop).disabled).toBe(false)
  expect(pop.textContent).not.toContain("Claude is logged out")
})

test("the popover heading uses the server family, even with digits in it", async () => {
  render(outdated({ latest_family: "o3" }))
  fireEvent.click(screen.getByTestId("outdated-model"))
  const pop = await popover()
  expect(pop.textContent).toContain("A newer O3 model is available")
})

test("the switch button posts the latest model and the named effort", async () => {
  render(outdated({ latest_effort: "medium" }))
  fireEvent.click(screen.getByTestId("outdated-model"))
  const pop = await popover()
  expect(pop.textContent).toContain("Changes effort to medium")
  fireEvent.click(switchButton(pop))
  await waitFor(() => expect(posted).toHaveBeenCalledOnce())
  expect(posted.mock.calls[0][0]).toMatchObject({
    id: "s-a",
    model: "claude-opus-4-8",
    effort: "medium",
  })
})

test("a running switch disables the popover button even when the state is idle", async () => {
  renderThemed(
    <OutdatedModel
      session={outdated({ switching_model: "claude-opus-4-6", switching_back: true })}
      text="Claude Opus 4.7"
    />,
  )
  fireEvent.click(screen.getByTestId("outdated-model"))
  const pop = await popover()
  expect(switchButton(pop).disabled).toBe(true)
})

test("an empty effort uses the default and keeps the button enabled", async () => {
  render(outdated({ latest_effort: "", effort: "" }))
  fireEvent.click(screen.getByTestId("outdated-model"))
  const pop = await popover()
  expect(pop.textContent).toContain("Uses the model's default effort.")
  expect(switchButton(pop).disabled).toBe(false)
})

test("a busy agent disables the button and a stopped one asks for a resume", async () => {
  const { unmount } = render(outdated({ status: { state: "running" } } as Partial<SessionInfo>))
  fireEvent.click(screen.getByTestId("outdated-model"))
  let pop = await popover()
  expect(pop.textContent).toContain("Wait until it is idle")
  expect(switchButton(pop).disabled).toBe(true)
  unmount()
  render(outdated({ stopped: true }))
  fireEvent.click(screen.getByTestId("outdated-model"))
  pop = await popover()
  expect(pop.textContent).toContain("Resume the session to switch.")
})

const WARNING =
  "Changing the model costs tokens. The whole chat is sent again at the new model's price."

test("the popover warns about the token cost only for a chat with history, and still switches", async () => {
  const { unmount } = render(outdated({ has_history: true }))
  fireEvent.click(screen.getByTestId("outdated-model"))
  const pop = await popover()
  expect(pop.textContent).toContain(WARNING)
  expect(switchButton(pop).disabled).toBe(false)
  unmount()
  render(outdated())
  fireEvent.click(screen.getByTestId("outdated-model"))
  expect((await popover()).textContent).not.toContain("costs tokens")
})

test("a chat popover links to the picker; a design popover does not", async () => {
  const { unmount } = render(outdated())
  fireEvent.click(screen.getByTestId("outdated-model"))
  fireEvent.click(within(await popover()).getByRole("button", { name: "Choose another model" }))
  expect(openPicker).toHaveBeenCalledOnce()
  unmount()
  render(outdated({ design: true }))
  fireEvent.click(screen.getByTestId("outdated-model"))
  expect(within(await popover()).queryByRole("button", { name: "Choose another model" })).toBeNull()
})

test("the popover names every matching tier and links to Models settings; no tier, no note", async () => {
  const { unmount } = render(outdated({ latest_tiers: ["worker", "light"], design: true }))
  fireEvent.click(screen.getByTestId("outdated-model"))
  const note = within(await popover()).getByTestId("tiers-note")
  expect(note.textContent).toContain("worker, light tiers")
  expect(note.textContent).toContain("This switch does not change Settings")
  expect(
    within(note).getByRole("link", { name: "Open Models settings" }).getAttribute("href"),
  ).toBe("#/settings/s/models")
  unmount()
  render(outdated())
  fireEvent.click(screen.getByTestId("outdated-model"))
  expect(within(await popover()).queryByTestId("tiers-note")).toBeNull()
})

test("a plain chat name opens the picker; a plain design name is text", () => {
  const { unmount } = render(session())
  fireEvent.click(screen.getByTestId("model-name-button"))
  expect(openPicker).toHaveBeenCalledOnce()
  unmount()
  render(session({ design: true }))
  expect(screen.queryByTestId("model-name-button")).toBeNull()
  expect(screen.queryByTestId("outdated-model")).toBeNull()
})

const disclosure = (pop: ReturnType<typeof within>) =>
  pop.getByRole("button", { name: /Estimate at API list prices/ })

test("the disclosure shows the date, fallback count and Codex note only when they apply", async () => {
  const models = [
    m("claude-opus-4-7", 3),
    m("claude-x", 1, "subagent", "claude-opus-4-7"),
    m("claude-y", 1, "subagent", "claude-opus-4-7"),
  ]
  const { unmount } = render(costed({}, { models }))
  const text = disclosure(await openCost()).textContent
  expect(text).toContain("Estimate at API list prices · prices read 2026-01-01")
  expect(text).toContain("· 2 fallback")
  expect(text).not.toContain("child threads not counted")
  unmount()
  cleanup()
  render(costed({ scope: "thread" }))
  const codex = disclosure(await openCost()).textContent
  expect(codex).toContain("· child threads not counted")
  expect(codex).not.toContain("fallback")
})

test("the notes are closed on every open and list the fallbacks, Codex and the date", async () => {
  const models = [m("claude-opus-4-7", 3), m("claude-x", 1, "subagent", "claude-opus-4-7")]
  render(costed({ scope: "thread" }, { models }))
  const pop = await openCost()
  expect(disclosure(pop).getAttribute("aria-expanded")).toBe("false")
  expect(pop.queryByText("Prices read 2026-01-01.")).toBeNull()
  fireEvent.click(disclosure(pop))
  expect(pop.getByText(/A subscription is not billed this way/)).toBeTruthy()
  expect(pop.getByText(/claude-x.*row was used|row was used/)).toBeTruthy()
  expect(pop.getByText("Child threads are not counted.")).toBeTruthy()
  expect(pop.getByText("Prices read 2026-01-01.")).toBeTruthy()
  fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Cost details" })).toBeNull())
  const again = await openCost()
  expect(disclosure(again).getAttribute("aria-expanded")).toBe("false")
  expect(again.queryByText("Prices read 2026-01-01.")).toBeNull()
})
