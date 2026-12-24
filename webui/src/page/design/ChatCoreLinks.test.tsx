import { type ComponentProps, useState } from "react"
import { act, cleanup } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"
import { AgentChat } from "../../agents/AgentChat"
import { useAgentChatView } from "../../agents/useAgentChatView"
import { FileLinkProvider } from "../../files/FileLinkContext"
import { LinkedText } from "../../files/LinkedText"
import type { ResolveBase } from "../../files/resolve"
import { stubResolver } from "../../files/stubResolver.testutil"
import type { SessionInfo } from "../../generated/server"
import { renderThemed } from "../../ui/render"
import { ChatMessages } from "./ChatCore"
import { chatOf, msg } from "../../design/chatMsgs.testutil"

afterEach(cleanup)

function AgentsChat(props: Omit<ComponentProps<typeof AgentChat>, "view">) {
  return <AgentChat {...props} view={useAgentChatView(props)} />
}

const bases: ResolveBase[] = []
vi.mock("../../files/resolve", async (orig) => {
  const real = await orig<typeof import("../../files/resolve")>()
  return {
    ...real,
    createResolver: (base: ResolveBase) => {
      bases.push(base)
      return real.createResolver(base, (() => {
        throw new Error("no network in this test")
      }) as unknown as typeof fetch)
    },
  }
})

const settle = () => act(async () => {})
const hrefs = (c: HTMLElement) =>
  Array.from(c.querySelectorAll("a")).map((a) => a.getAttribute("href"))

const base = [
  msg("m1", { text: "Edit `server/files/handler.go` and nope/x.go" }),
  msg("m2", {
    kind: "tools",
    calls: ["Read: server/files/handler.go", "Read(server/files/handler.go)"],
    tool_count: 2,
  }),
  msg("m3", { role: "user", kind: "prompt", text: "look at server/files/handler.go\nthen stop" }),
  msg("m4", { role: "user", kind: "command", text: "/open server/files/handler.go" }),
  msg("m5", { kind: "output", text: "server/files/handler.go:3: oops" }),
]

/** The chat with `expose` handed a function that appends one more message. */
function GrowingPage({
  resolver,
  expose,
}: {
  resolver: ComponentProps<typeof FileLinkProvider>["resolver"]
  expose: (append: () => void) => void
}) {
  const [msgs, set] = useState(base)
  expose(() => set([...msgs, msg("m6", { text: "also new/file.go" })]))
  return (
    <FileLinkProvider resolver={resolver} recheckKey={msgs.at(-1)?.id}>
      <ChatMessages chat={chatOf(msgs)} sessionId="s1" showTools />
    </FileLinkProvider>
  )
}

describe("bionic LinkedText", () => {
  const text = "look at server/files/handler.go and and/or nope/x.go now"

  it("renders the same output when the prop is absent or false", async () => {
    const { resolver } = stubResolver(["server/files/handler.go"])
    const html = (el: React.ReactElement) => {
      const { container } = renderThemed(
        <FileLinkProvider resolver={resolver}>{el}</FileLinkProvider>,
      )
      return container.innerHTML
    }
    expect(html(<LinkedText bionic={false}>{text}</LinkedText>)).toBe(
      html(<LinkedText>{text}</LinkedText>),
    )
  })

  it("splits the text between links, keeps found paths plain, and keeps the text", async () => {
    const { resolver } = stubResolver(["server/files/handler.go"])
    const { container } = renderThemed(
      <FileLinkProvider resolver={resolver}>
        <LinkedText bionic>{text}</LinkedText>
      </FileLinkProvider>,
    )
    await settle()
    expect(container.textContent).toBe(text)
    const link = container.querySelector("a")
    expect(link?.textContent).toBe("server/files/handler.go")
    expect(link?.querySelector("[data-bionic]")).toBeNull()
    const bold = Array.from(container.querySelectorAll("[data-bionic]")).map((s) => s.textContent)
    expect(bold).toContain("lo")
    expect(bold).toContain("no")
  })

  it("splits text with no path hits", () => {
    const { container } = renderThemed(<LinkedText bionic>{"just words"}</LinkedText>)
    expect(container.textContent).toBe("just words")
    expect(container.querySelectorAll("[data-bionic]")).toHaveLength(2)
  })
})

describe("file links in the chat", () => {
  it("links found paths in text, tool lines, prompts and commands, and nothing in output", async () => {
    const { resolver } = stubResolver(["server/files/handler.go"])
    const { container } = renderThemed(
      <FileLinkProvider resolver={resolver}>
        <ChatMessages chat={chatOf(base)} sessionId="s1" showTools />
      </FileLinkProvider>,
    )
    await settle()
    // The tool lines mount when their run is opened.
    expect(hrefs(container)).toHaveLength(3)
    const details = container.querySelector("[data-testid=tool-calls]") as HTMLDetailsElement
    act(() => {
      details.open = true
      details.dispatchEvent(new Event("toggle"))
    })
    await settle()
    const wanted = "#/files/abs/server/files/handler.go"
    expect(hrefs(container)).toEqual([wanted, wanted, wanted, wanted, wanted])
    expect(container.textContent).toContain("nope/x.go")
    expect(container.querySelector("[data-mock-part=chat-text]")?.textContent).toBe(
      "look at server/files/handler.go\nthen stop",
    )
  })

  it("shows no tool lines, so no tool links, without showTools", async () => {
    const { resolver } = stubResolver(["server/files/handler.go"])
    const { container } = renderThemed(
      <FileLinkProvider resolver={resolver}>
        <ChatMessages chat={chatOf(base)} sessionId="s1" />
      </FileLinkProvider>,
    )
    await settle()
    expect(hrefs(container)).toHaveLength(3)
    expect(container.querySelector("[data-testid=tool-calls]")).toBeNull()
  })

  it("makes one call per load and one per new message, rechecking the missing ones", async () => {
    const { resolver, calls } = stubResolver(["server/files/handler.go"])
    let append: () => void = () => {}
    renderThemed(
      <GrowingPage
        resolver={resolver}
        expose={(fn) => {
          append = fn
        }}
      />,
    )
    await settle()
    expect(calls).toHaveLength(1)
    act(() => append())
    await settle()
    expect(calls).toHaveLength(2)
    const missingBefore = calls[0].candidates.filter((c) => c !== "server/files/handler.go")
    expect(missingBefore.length).toBeGreaterThan(0)
    expect(calls[1].candidates).toEqual(expect.arrayContaining([...missingBefore, "new/file.go"]))
    expect([...(calls[1].recheckMissing ?? [])].sort()).toEqual([...missingBefore].sort())
  })

  it("keeps the session id as the resolve base on the Design and Agents pages", async () => {
    bases.length = 0
    renderThemed(
      <AgentsChat
        session={{ id: "s-a", dir: "/x", status: { state: "idle" } } as unknown as SessionInfo}
        chat={chatOf(base)}
        refetch={() => {}}
      />,
    )
    await settle()
    expect(bases.at(-1)).toEqual({ session: "s-a", project: undefined, dir: undefined })
  })
})
