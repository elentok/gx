import { act, cleanup, fireEvent } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import { ChakraProvider } from "@chakra-ui/react"
import type { SessionChatMessage } from "../../generated/server"
import { renderThemed } from "../../ui/render"
import { system } from "../../ui/theme"
import { AppToaster } from "../../ui/toaster"
import { ChatMessages } from "./ChatCore"
import { chatOf, msg } from "../../design/chatMsgs.testutil"

afterEach(cleanup)

const NOW = new Date(2026, 11, 15, 18, 0)
const at = new Date(2026, 11, 15, 17, 42, 8).toISOString()
const sub = {
  call_id: "k1",
  index: 0,
  type: "x",
  description: "d",
  state: "finished",
} as unknown as NonNullable<SessionChatMessage["subagent_calls"]>[number]

describe("day dividers", () => {
  const TODAY = new Date(2026, 11, 16, 12, 0)
  const day = (d: number, h = 9) => new Date(2026, 11, d, h, 0).toISOString()
  const dividers = (c: HTMLElement) =>
    Array.from(c.querySelectorAll("[data-testid=day-divider]")).map((e) => e.textContent)
  const render = (messages: SessionChatMessage[], now = TODAY, showTools = false) =>
    renderThemed(
      <ChatMessages chat={chatOf(messages)} sessionId="s1" now={now} showTools={showTools} />,
    )
  const three = [
    msg("a", { text: "first", at: day(14) }),
    msg("b", { text: "second", at: day(14, 10) }),
    msg("c", { text: "third", at: day(15) }),
    msg("d", { text: "fourth", at: day(16) }),
  ]

  it("puts a divider before the first timed entry and at each day change", () => {
    const { container } = render(three)
    expect(dividers(container)).toEqual(["Mon 14 Dec", "Yesterday", "Today"])
    const text = container.textContent ?? ""
    expect(text.indexOf("Mon 14 Dec")).toBeLessThan(text.indexOf("first"))
    expect(text.indexOf("second")).toBeLessThan(text.indexOf("Yesterday"))
  })

  it("adds the year only for another year", () => {
    const old = [msg("a", { text: "x", at: new Date(2025, 2, 3, 9).toISOString() })]
    expect(dividers(render(old).container)).toEqual(["Mon 3 Mar 2025"])
  })

  it("measures from the given now, so Yesterday becomes a date later", () => {
    const { container } = render(three, new Date(2026, 11, 18, 12, 0))
    expect(dividers(container)).toEqual(["Mon 14 Dec", "Tue 15 Dec", "Wed 16 Dec"])
  })

  it("skips entries with a bad time, empty agent text and a hidden tools run", () => {
    const { container } = render([
      msg("a", { text: "first", at: day(15) }),
      msg("b", { text: "bad", at: "nope" }),
      msg("c", { text: "empty", at: "" }),
      msg("d", { text: "", at: day(14) }),
      msg("e", { kind: "tools", calls: ["Read: x"], tool_count: 1, at: day(14) }),
      msg("f", { text: "last", at: day(15, 10) }),
    ])
    expect(dividers(container)).toEqual(["Yesterday"])
  })

  it("on the Design page a tools run with a finished subagent opens its day; an empty one does not", () => {
    const { container } = render(
      [
        msg("a", { text: "first", at: day(15) }),
        msg("b", { kind: "tools", tool_count: 1, at: day(16), subagent_calls: [sub] }),
        msg("c", { kind: "tools", tool_count: 1, calls: ["Read: x"], at: day(17) }),
      ],
      new Date(2026, 11, 17, 12),
    )
    expect(dividers(container)).toEqual(["Tue 15 Dec", "Yesterday"])
    expect(container.querySelector("[data-testid=tool-calls]")).toBeNull()
  })

  it("gives the first shown entry a divider, and the older ones theirs after Show earlier", () => {
    const many = Array.from({ length: 70 }, (_, i) =>
      msg(`m${i}`, { text: `message number ${i}`, at: i < 5 ? day(14) : day(16) }),
    )
    const { container, getByText } = render(many)
    expect(dividers(container)).toEqual(["Today"])
    act(() => getByText(/earlier messages/).click())
    expect(dividers(container)).toEqual(["Mon 14 Dec", "Today"])
  })

  it("keeps compacted and interrupted rows as separators, apart from the dividers", () => {
    const { container, getAllByRole } = render([
      msg("a", { kind: "compacted", at: day(15) }),
      msg("b", { kind: "interrupted", at: day(16) }),
    ])
    expect(dividers(container)).toEqual(["Yesterday", "Today"])
    expect(getAllByRole("separator").map((e) => e.textContent)).toEqual([
      "Context compacted",
      "Turn interrupted",
    ])
  })
})

describe("time pill", () => {
  const full = "Tue 15 Dec 2026, 17:42:08"
  const render = (messages: SessionChatMessage[], showTools = true) =>
    renderThemed(
      <ChatMessages chat={chatOf(messages)} sessionId="s1" now={NOW} showTools={showTools} />,
    )
  const times = (c: HTMLElement) => Array.from(c.querySelectorAll("time"))

  it("shows a hidden pill, a title and a name on each kind of message", () => {
    const { container, getAllByRole } = render([
      msg("a", { role: "user", kind: "prompt", text: "p", at }),
      msg("b", { role: "user", kind: "command", text: "c", at }),
      msg("c", { text: "agent", at }),
      msg("d", { kind: "output", text: "out", at }),
    ])
    const ts = times(container)
    expect(ts.map((t) => t.textContent)).toEqual(["17:42", "17:42", "17:42", "17:42"])
    for (const t of ts) {
      expect(t.getAttribute("datetime")).toBe(at)
      expect(t.getAttribute("aria-hidden")).toBe("true")
    }
    const named = getAllByRole("group", { name: `Sent ${full}` })
    expect(named).toHaveLength(4)
    for (const g of named) expect(g.getAttribute("title")).toBe(full)
  })

  it("gives a message with no valid time no pill, title or name", () => {
    const { container, queryAllByRole } = render([
      msg("a", { text: "one", at: "" }),
      msg("b", { text: "two", at: "garbage" }),
      msg("c", { text: "three", at: "0001-01-01T00:00:00Z" }),
    ])
    expect(times(container)).toHaveLength(0)
    expect(container.querySelector("[title]")).toBeNull()
    expect(queryAllByRole("group", { name: /^Sent/ })).toHaveLength(0)
    expect(container.textContent).not.toMatch(/0001|Jan 1\b/)
  })

  it("leaves Context compacted and Turn interrupted without a pill or title", () => {
    const { container } = render([
      msg("a", { kind: "compacted", at }),
      msg("b", { kind: "interrupted", at }),
    ])
    expect(times(container)).toHaveLength(0)
    expect(container.querySelector("[title]")).toBeNull()
  })

  it("shows a tool group's first call time and still toggles it", () => {
    const { container, getByText } = render([
      msg("a", { kind: "tools", calls: ["Read: x"], tool_count: 1, at }),
    ])
    expect(times(container).map((t) => t.textContent)).toEqual(["17:42"])
    const group = container.querySelector("[data-testid=tool-calls]") as HTMLDetailsElement
    expect(group.open).toBe(false)
    act(() => getByText(/1 tool call/i).click())
    expect(group.open).toBe(true)
  })

  it("on the Design page names a tools run only when it shows subagent lines", () => {
    const { container, getAllByRole } = render(
      [
        msg("a", { kind: "tools", tool_count: 1, at, subagent_calls: [sub] }),
        msg("b", { kind: "tools", tool_count: 1, calls: ["Read: x"], at }),
        msg("c", { text: "", at }),
      ],
      false,
    )
    expect(times(container)).toHaveLength(1)
    expect(getAllByRole("group", { name: `Sent ${full}` })).toHaveLength(1)
    expect(container.querySelector("[data-testid=tool-calls]")).toBeNull()
  })
})

describe("time pill keyboard and tap", () => {
  const chat = (messages: SessionChatMessage[], conversation = "c1") => (
    <ChatMessages
      chat={{ ...chatOf(messages), conversation_id: conversation }}
      sessionId="s1"
      now={NOW}
      showTools
    />
  )
  const view = (messages: SessionChatMessage[]) => renderThemed(chat(messages))
  const themed = (messages: SessionChatMessage[], conversation?: string) => (
    <ChakraProvider value={system}>
      {chat(messages, conversation)}
      <AppToaster />
    </ChakraProvider>
  )
  const focus = (el: HTMLElement) => act(() => el.focus())
  const timed = (c: HTMLElement) =>
    Array.from(c.querySelectorAll<HTMLElement>("[role=group][data-timed]"))
  // jsdom does not move focus on Tab and user-event is not a dependency, so step through the tab order by hand.
  const tabOrder = () =>
    Array.from(
      document.querySelectorAll<HTMLElement>("a[href], button, summary, [tabindex]"),
    ).filter((el) => el.tabIndex >= 0)
  const shown = (c: HTMLElement) => timed(c).map((e) => e.hasAttribute("data-tapped"))
  const four = () => [
    msg("a", { text: "one [x](https://example.com)", at }),
    msg("b", { kind: "tools", calls: ["Read: x"], tool_count: 1, at }),
    msg("c", { text: "no time", at: "" }),
    msg("d", { text: "", at }),
    msg("e", { text: "four", at }),
    msg("f", { text: "five", at }),
  ]

  it("adds one Tab stop for the messages and keeps links and summaries", () => {
    const { container } = view(four())
    const stops = tabOrder()
    const roving = timed(container).filter((e) => e.tabIndex === 0)
    expect(roving).toEqual([timed(container)[3]])
    expect(stops.filter((e) => e.tagName === "A")).toHaveLength(1)
    expect(stops.filter((e) => e.tagName === "SUMMARY")).toHaveLength(1)
    expect(stops).toHaveLength(3)
  })

  it("moves between timed messages with the arrow keys, Home and End, skipping untimed ones", () => {
    const { container } = view(four())
    const m = timed(container)
    expect(m).toHaveLength(4)
    m[3].focus()
    fireEvent.keyDown(m[3], { key: "ArrowUp" })
    expect(document.activeElement).toBe(m[2])
    fireEvent.keyDown(m[2], { key: "Home" })
    expect(document.activeElement).toBe(m[0])
    fireEvent.keyDown(m[0], { key: "ArrowDown" })
    expect(document.activeElement).toBe(m[1])
    fireEvent.keyDown(m[1], { key: "End" })
    expect(document.activeElement).toBe(m[3])
    const link = container.querySelector("a") as HTMLElement
    link.focus()
    fireEvent.keyDown(link, { key: "Home" })
    expect(document.activeElement).toBe(link)
    const summary = container.querySelector("summary") as HTMLElement
    summary.focus()
    fireEvent.keyDown(summary, { key: "End" })
    expect(document.activeElement).toBe(summary)
  })

  it("makes the last-focused message the Tab stop", () => {
    const { container } = view(four())
    const m = timed(container)
    focus(m[1])
    act(() => m[1].blur())
    expect(timed(container).filter((e) => e.tabIndex === 0)).toEqual([m[1]])
    expect(tabOrder().filter((e) => e.hasAttribute("data-timed"))).toEqual([m[1]])
  })

  it("falls back to the newest message when the window drops the roving one or the conversation changes", () => {
    const many = Array.from({ length: 70 }, (_, i) => msg(`m${i}`, { text: `t${i}`, at }))
    const { container, rerender } = view(many.slice(0, 60))
    focus(timed(container)[0])
    expect(timed(container)[0].tabIndex).toBe(0)
    act(() => (document.activeElement as HTMLElement).blur())
    rerender(themed(many))
    const m = timed(container)
    expect(m[0].tabIndex).toBe(-1)
    expect(m.filter((e) => e.tabIndex === 0)).toEqual([m[m.length - 1]])
    focus(m[1])
    act(() => m[1].blur())
    rerender(themed(many.slice(0, 5), "c2"))
    const n = timed(container)
    expect(n.filter((e) => e.tabIndex === 0)).toEqual([n[n.length - 1]])
  })

  it("hands focus to the nearest timed message when the focused one unmounts", () => {
    const msgs = [0, 1, 2, 3].map((i) => msg(`m${i}`, { text: `t${i}`, at }))
    const { container, rerender } = view(msgs)
    focus(timed(container)[1])
    rerender(themed([msgs[0], msgs[2], msgs[3]]))
    expect(timed(container)).toHaveLength(3)
    expect(document.activeElement).toBe(timed(container)[0])
  })

  it("shows the pill on a tap, moves it on a second tap and hides it on a tap elsewhere", () => {
    const { container } = view(four())
    const m = timed(container)
    fireEvent.click(m[0])
    expect(shown(container)).toEqual([true, false, false, false])
    fireEvent.click(m[3])
    expect(shown(container)).toEqual([false, false, false, true])
    fireEvent.click(m[3])
    expect(shown(container)).toEqual([false, false, false, false])
    fireEvent.click(m[0])
    fireEvent.click(document.body)
    expect(shown(container)).toEqual([false, false, false, false])
  })

  it("hides the pill on a second tap even though the message keeps focus", () => {
    const { container } = view(four())
    const m = timed(container)
    focus(m[0])
    fireEvent.click(m[0])
    expect(shown(container)[0]).toBe(true)
    fireEvent.click(m[0])
    expect(shown(container)[0]).toBe(false)
    // A pointer focus (:focus) must not show the pill; only keyboard focus (:focus-visible) and a tap do.
    const css = Array.from(document.querySelectorAll("style"))
      .map((s) => s.textContent ?? "")
      .join("\n")
    expect(css).toMatch(/:focus-visible\s*>\s*time/)
    expect(css).not.toMatch(/:focus-within\s*>\s*time/)
  })

  it("does not toggle on a link, a summary or a text selection, and the summary still opens the group", () => {
    const { container } = view(four())
    fireEvent.click(container.querySelector("a") as HTMLElement)
    const details = container.querySelector("details") as HTMLDetailsElement
    act(() => (container.querySelector("summary") as HTMLElement).click())
    expect(details.open).toBe(true)
    expect(shown(container)).toEqual([false, false, false, false])
    const sel = vi
      .spyOn(window, "getSelection")
      .mockReturnValue({ toString: () => "abc" } as Selection)
    fireEvent.click(timed(container)[3])
    sel.mockRestore()
    expect(shown(container)).toEqual([false, false, false, false])
  })
})
