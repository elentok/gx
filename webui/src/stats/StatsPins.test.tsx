import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, expect, test, vi } from "vitest"
import { REFETCH_DEBOUNCE_MS } from "../refetch"
import { deferred } from "../restart/restart.testutil"
import { toaster } from "../ui/toaster"
import { WriteError } from "../useWrite"
import { cardEl, eventConn, never, pinsOf, renderStats, statsOf } from "./StatsPage.testutil"
import type { FetchStatsPins, PostStatsPin } from "./statsPins"

afterEach(() => {
  cleanup()
  toaster.remove()
  vi.useRealTimers()
})

const CHART_TITLES = [
  "Tickets merged",
  "Epics merged",
  "Designs completed",
  "Lines of code",
  "Follow-ups",
  "Forked tickets",
  "Waiting for design",
  "Claude weekly burn",
  "Codex weekly burn",
  "Claude 5-hour burn",
  "Codex 5-hour burn",
  "Claude weekly quota",
  "Codex weekly quota",
  "Claude 5-hour quota",
  "Codex 5-hour quota",
  "Tokens",
  "Spend (est.)",
  "One-off spend (est.)",
  "Judge spend (est.)",
  "Words read",
  "Questions asked",
  "Pauses",
  "Run events",
  "Pause endings",
  "Launch time",
  "Breaks and unlocks",
]

const pinsIn = (name: string) =>
  within(screen.getByRole("region", { name }))
    .queryAllByRole("button", { name: /^(Pin|Unpin) / })
    .map((b) => b.getAttribute("aria-label"))
const button = (name: string) => screen.getByRole("button", { name })
const press = (name: string) => fireEvent.click(button(name))
const queryRegion = (name: string) => screen.queryByRole("region", { name })

async function renderPinned(
  ids: string[] = [],
  opts: { statsPins?: FetchStatsPins; postStatsPin?: PostStatsPin } = {},
) {
  renderStats(async () => statsOf(), "/stats", undefined, { statsPins: pinsOf(...ids), ...opts })
  await screen.findByText("Tickets merged")
}

test("with no pins every chart card has a pin button and there is no Pinned section", async () => {
  await renderPinned()
  const names = screen
    .getAllByRole("button", { name: /^(Pin|Unpin) / })
    .map((b) => b.getAttribute("aria-label"))
  expect(names.sort()).toEqual(CHART_TITLES.map((t) => `Pin ${t}`).sort())
  expect(queryRegion("Pinned")).toBeNull()
  expect(button("Pin Tickets merged").getAttribute("aria-pressed")).toBe("false")
})

test("pinned charts are drawn once, in pin order, in a first Pinned section", async () => {
  await renderPinned(["tokens", "no-such-card", "epics-merged"])
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens", "Unpin Epics merged"])
  expect(screen.getAllByText("Tokens")).toHaveLength(1)
  expect(screen.getAllByText("Epics merged")).toHaveLength(1)
  const first = screen.getAllByRole("region").find((r) => r.getAttribute("aria-labelledby"))
  expect(first!.getAttribute("aria-labelledby")).toBe("stats-pinned")
})

test("the Pinned heading and the moved cards carry their mock parts", async () => {
  renderStats(async () => statsOf({}, { range: 14 }), "/stats?range=14", undefined, {
    statsPins: pinsOf("tickets-merged", "pause-endings"),
  })
  const part = (name: string) => document.querySelector(`[data-mock-part="${name}"]`)
  const pinned = await screen.findByRole("region", { name: "Pinned" })
  const heading = within(pinned).getByRole("heading", { level: 2, name: "Pinned" })
  expect(part("heading-pinned")).toBe(heading.parentElement)
  for (const [name, title] of [
    ["tickets-merged", "Tickets merged"],
    ["pause-endings", "Pause endings"],
  ]) {
    const card = await cardEl(title!)
    expect(pinned.contains(card), name).toBe(true)
    expect(part(name!), name).toBe(card)
  }
})

test("only unknown pinned ids give no Pinned section", async () => {
  await renderPinned(["no-such-card"])
  expect(button("Pin Tickets merged")).toBeTruthy()
  expect(queryRegion("Pinned")).toBeNull()
})

test("a click moves the card before the write ends, and unpinning restores its place", async () => {
  const post = vi.fn<PostStatsPin>(never)
  await renderPinned([], { postStatsPin: post })
  const before = pinsIn("Throughput")
  press("Pin Epics merged")
  expect(pinsIn("Pinned")).toEqual(["Unpin Epics merged"])
  expect(pinsIn("Throughput")).not.toContain("Pin Epics merged")
  await act(async () => {})
  expect(post.mock.calls).toEqual([[{ id: "epics-merged", pinned: true }]])
  press("Unpin Epics merged")
  expect(queryRegion("Pinned")).toBeNull()
  expect(pinsIn("Throughput")).toEqual(before)
})

test("the spend limit card pins and unpins like the others", async () => {
  const post = vi.fn<PostStatsPin>(never)
  const limit = {
    used: 100,
    limit: 250,
    symbol: "$",
    percent: 40,
    period: "monthly" as const,
    received_at: 1,
    period_key: 1,
  }
  const claude_spend = { ...statsOf().claude_spend, limit }
  renderStats(async () => statsOf({}, { claude_spend }), "/stats", undefined, {
    statsPins: pinsOf(),
    postStatsPin: post,
  })
  await screen.findByText("Claude spend limit")
  expect(pinsIn("Cost and effort")).toContain("Pin Claude spend limit")
  press("Pin Claude spend limit")
  expect(pinsIn("Pinned")).toEqual(["Unpin Claude spend limit"])
  expect(pinsIn("Cost and effort")).not.toContain("Pin Claude spend limit")
  await act(async () => {})
  expect(post.mock.calls).toEqual([[{ id: "claude-spend-limit", pinned: true }]])
  press("Unpin Claude spend limit")
  expect(queryRegion("Pinned")).toBeNull()
  expect(pinsIn("Cost and effort")).toContain("Pin Claude spend limit")
})

test("a burn card pins like the others", async () => {
  const post = vi.fn<PostStatsPin>(async () => {})
  await renderPinned([], { postStatsPin: post })
  press("Pin Codex 5-hour burn")
  expect(pinsIn("Pinned")).toEqual(["Unpin Codex 5-hour burn"])
  expect(pinsIn("Cost and effort")).not.toContain("Pin Codex 5-hour burn")
  await act(async () => {})
  expect(post.mock.calls).toEqual([[{ id: "codex-5h-burn", pinned: true }]])
})

test("an emptied section loses its heading, but Launch keeps the step medians", async () => {
  await renderPinned()
  press("Pin Breaks and unlocks")
  expect(queryRegion("Mental health")).toBeNull()
  press("Pin Launch time")
  expect(
    within(screen.getByRole("region", { name: "Launch" })).getByText("Median per step"),
  ).toBeTruthy()
})

test("two quick pins on different cards both stick", async () => {
  await renderPinned([], { postStatsPin: never })
  press("Pin Tickets merged")
  press("Pin Tokens")
  expect(pinsIn("Pinned")).toEqual(["Unpin Tickets merged", "Unpin Tokens"])
})

test("two quick clicks on one card reach the server in click order", async () => {
  const finish: (() => void)[] = []
  const post = vi.fn<PostStatsPin>(() => new Promise<void>((resolve) => finish.push(resolve)))
  await renderPinned([], { postStatsPin: post })
  press("Pin Tokens")
  press("Unpin Tokens")
  await act(async () => {})
  expect(post.mock.calls).toEqual([[{ id: "tokens", pinned: true }]])
  await act(async () => finish[0]())
  expect(post.mock.calls[1]).toEqual([{ id: "tokens", pinned: false }])
  expect(queryRegion("Pinned")).toBeNull()
})

test.each([
  ["the read after it answers", async () => ({ ids: ["tokens"] })],
  [
    "the read after it fails",
    async () => {
      throw new Error("down")
    },
  ],
])("a saved pin stays when %s", async (_, second) => {
  const statsPins = vi.fn<FetchStatsPins>(second).mockImplementationOnce(pinsOf())
  await renderPinned([], { statsPins })
  press("Pin Tokens")
  await waitFor(() => expect(statsPins).toHaveBeenCalledTimes(2))
  await act(async () => {})
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("a read after the save wins over the local choice", async () => {
  // Another device unpinned it again before this read.
  await renderPinned()
  press("Pin Tokens")
  await waitFor(() => expect(queryRegion("Pinned")).toBeNull())
})

test("focus follows the card's pin button through a pin and an unpin", async () => {
  await renderPinned([], { postStatsPin: never })
  button("Pin Tokens").focus()
  press("Pin Tokens")
  expect(document.activeElement).toBe(button("Unpin Tokens"))
  press("Unpin Tokens")
  expect(document.activeElement).toBe(button("Pin Tokens"))
})

test.each([
  ["stats", never, pinsOf()],
  ["pins", async () => statsOf(), never],
])("the spinner stays while %s are pending", async (_, stats, statsPins) => {
  renderStats(stats, "/stats", undefined, { statsPins })
  await screen.findByRole("status", { name: "Loading stats" })
  await act(async () => {})
  expect(screen.getByRole("status", { name: "Loading stats" })).toBeTruthy()
  expect(screen.queryByText("Tickets merged")).toBeNull()
})

test.each(["stats", "pins"])(
  "Retry after a failed first load of %s fetches it again",
  async (broken) => {
    let down = true
    const read = <T,>(name: string, answer: T) =>
      vi.fn(async () => {
        if (down && name === broken) throw new Error("down")
        return answer
      })
    const stats = read("stats", statsOf())
    const statsPins = read("pins", { ids: [] })
    renderStats(stats, "/stats", undefined, { statsPins })
    const retry = await screen.findByRole("button", { name: "Retry" })
    expect(screen.getByText("Could not load stats")).toBeTruthy()
    await act(async () => {})
    expect(statsPins).toHaveBeenCalled()
    const calls = [stats.mock.calls.length, statsPins.mock.calls.length]
    down = false
    fireEvent.click(retry)
    await screen.findByText("Tickets merged")
    expect([stats.mock.calls.length, statsPins.mock.calls.length]).toEqual(
      broken === "stats" ? [calls[0] + 1, calls[1]] : [calls[0], calls[1] + 1],
    )
  },
)

test("a reload repaints the pinned cards from the cache", async () => {
  await renderPinned(["tokens"])
  cleanup()
  renderStats(never, "/stats", undefined, { statsPins: never })
  expect(screen.queryByRole("status", { name: "Loading stats" })).toBeNull()
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("changing the range keeps the same cards pinned", async () => {
  await renderPinned(["tokens"])
  fireEvent.change(screen.getByLabelText("Range"), { target: { value: "90" } })
  await act(async () => {})
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

/** A pin write whose answers the test gives, one `writes` entry per sent request. */
function heldPosts() {
  const writes: ReturnType<typeof deferred<void>>[] = []
  const post = vi.fn<PostStatsPin>(() => {
    const write = deferred<void>()
    writes.push(write)
    return write.promise
  })
  const answer = async (i: number, error?: Error) => {
    // A write is sent a microtask after its click, or after the write before it.
    await act(async () => {})
    await act(async () => (error ? writes[i].reject(error) : writes[i].resolve()))
  }
  return { post, answer }
}

const focusWindow = () =>
  act(async () => {
    fireEvent(window, new Event("focus"))
  })

const UNREACHABLE = "Could not reach gx. Try again."

test("a window focus reads the pins again, not the stats", async () => {
  const stats = vi.fn(async () => statsOf())
  const statsPins = vi.fn<FetchStatsPins>(pinsOf("tokens")).mockImplementationOnce(pinsOf())
  renderStats(stats, "/stats", undefined, { statsPins })
  await screen.findByText("Tickets merged")
  await focusWindow()
  expect(statsPins).toHaveBeenCalledTimes(2)
  expect(stats).toHaveBeenCalledTimes(1)
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("a connection event reads the pins again", async () => {
  const { conn, emit } = eventConn()
  const statsPins = vi.fn<FetchStatsPins>(pinsOf("tokens")).mockImplementationOnce(pinsOf())
  renderStats(async () => statsOf(), "/stats", conn, { statsPins })
  await screen.findByText("Tickets merged")
  vi.useFakeTimers()
  act(emit)
  await act(() => vi.advanceTimersByTimeAsync(REFETCH_DEBOUNCE_MS))
  expect(statsPins).toHaveBeenCalledTimes(2)
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("focus follows the card's pin button back when the save fails", async () => {
  const { post, answer } = heldPosts()
  await renderPinned([], { postStatsPin: post })
  button("Pin Tokens").focus()
  press("Pin Tokens")
  await answer(0, new Error("offline"))
  expect(queryRegion("Pinned")).toBeNull()
  expect(document.activeElement).toBe(button("Pin Tokens"))
})

test("a failed save does not take focus from another control", async () => {
  const { post, answer } = heldPosts()
  await renderPinned([], { postStatsPin: post })
  button("Pin Tokens").focus()
  press("Pin Tokens")
  screen.getByLabelText("Range").focus()
  await answer(0, new Error("offline"))
  expect(document.activeElement).toBe(screen.getByLabelText("Range"))
})

test("a rejected pin goes back and shows the server's message", async () => {
  const { post, answer } = heldPosts()
  await renderPinned([], { postStatsPin: post })
  const before = pinsIn("Throughput")
  press("Pin Epics merged")
  await answer(0, new WriteError("pins are read-only"))
  expect(queryRegion("Pinned")).toBeNull()
  expect(pinsIn("Throughput")).toEqual(before)
  expect(await screen.findByText("pins are read-only")).toBeTruthy()
})

test("a rejected unpin goes back to its old position", async () => {
  const { post, answer } = heldPosts()
  await renderPinned(["tokens", "epics-merged"], { postStatsPin: post })
  press("Unpin Tokens")
  expect(pinsIn("Pinned")).toEqual(["Unpin Epics merged"])
  await answer(0, new Error("offline"))
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens", "Unpin Epics merged"])
  expect(await screen.findByText(UNREACHABLE)).toBeTruthy()
})

test("a failed save undoes only its own card, and the next write waits for it", async () => {
  const { post, answer } = heldPosts()
  await renderPinned([], { postStatsPin: post })
  press("Pin Tickets merged")
  press("Pin Tokens")
  await act(async () => {})
  expect(post.mock.calls).toEqual([[{ id: "tickets-merged", pinned: true }]])
  await answer(0, new Error("offline"))
  expect(post.mock.calls[1]).toEqual([{ id: "tokens", pinned: true }])
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("a newer click on the same card wins over an older save that fails", async () => {
  const { post, answer } = heldPosts()
  await renderPinned([], { postStatsPin: post })
  press("Pin Tokens")
  press("Unpin Tokens")
  await answer(0, new Error("offline"))
  expect(queryRegion("Pinned")).toBeNull()
  expect(post.mock.calls[1]).toEqual([{ id: "tokens", pinned: false }])
  await answer(1)
  expect(queryRegion("Pinned")).toBeNull()
})

test("a rejected unpin after a saved pin leaves the card pinned", async () => {
  let server: string[] = []
  const { post, answer } = heldPosts()
  await renderPinned([], {
    statsPins: async () => ({ ids: server }),
    postStatsPin: post,
  })
  press("Pin Tokens")
  await act(async () => {})
  server = ["tokens"]
  await answer(0)
  press("Unpin Tokens")
  await answer(1, new Error("offline"))
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("a read during a save keeps the card moved, and a failure then shows that read", async () => {
  const { post, answer } = heldPosts()
  // Another device pinned Tokens; this click's save is not in the answer.
  const statsPins = vi.fn<FetchStatsPins>(pinsOf("tokens")).mockImplementationOnce(pinsOf())
  await renderPinned([], { statsPins, postStatsPin: post })
  press("Pin Epics merged")
  await focusWindow()
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens", "Unpin Epics merged"])
  await answer(0, new Error("offline"))
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})

test("a read from before the save that answers late does not undo it", async () => {
  const { post, answer } = heldPosts()
  const late = deferred<{ ids: string[] }>()
  const statsPins = vi
    .fn<FetchStatsPins>(never)
    .mockImplementationOnce(pinsOf())
    .mockImplementationOnce(() => late.promise)
  await renderPinned([], { statsPins, postStatsPin: post })
  press("Pin Tokens")
  await focusWindow()
  await answer(0)
  await act(async () => late.resolve({ ids: [] }))
  expect(pinsIn("Pinned")).toEqual(["Unpin Tokens"])
})
