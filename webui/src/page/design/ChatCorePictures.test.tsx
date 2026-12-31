import { ChakraProvider } from "@chakra-ui/react"
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react"
import { type ReactElement, type ReactNode, useState } from "react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { SubagentPage } from "../../agents/SubagentPage"
import { chatOf, msg } from "../../design/chatMsgs.testutil"
import { FileLinkProvider } from "../../files/FileLinkContext"
import type { FileResolver } from "../../files/resolve"
import {
  type HostedKind,
  HostedFound,
  HostedKindCode,
  HostedKindImage,
  HostedKindSVG,
  type HostedResolved,
} from "../../generated/ops"
import type { SessionChatMessage, SessionChatResponse, SessionInfo } from "../../generated/server"
import { renderThemed } from "../../ui/render"
import { system } from "../../ui/theme"
import { Markdown } from "../markdown/Markdown"
import { ChatMessages } from "./ChatCore"

const kinds: Record<string, HostedKind> = {
  "shots/a.png": HostedKindImage,
  "shots/b.svg": HostedKindSVG,
  "shots/c.png": HostedKindImage,
  "shots/d.png": HostedKindImage,
  "shots/notes.go": HostedKindCode,
}

const viewerLink = "https://gx.test/#/files/abs/shots/b.svg"

/** Other spellings of a file in `kinds`. */
const aliases: Record<string, string> = {
  "./shots/a.png": "shots/a.png",
  [viewerLink]: "shots/b.svg",
}

/** Files that exist only once a test adds them here. */
const created = new Set<string>()

const resolver: FileResolver = {
  async resolve(candidates) {
    return new Map<string, HostedResolved>(
      candidates.map((c) => {
        const file = aliases[c] ?? c
        const kind = kinds[file] ?? (created.has(file) ? HostedKindImage : undefined)
        return [
          c,
          kind
            ? { candidate: c, verdict: HostedFound, path: `/abs/${file}`, kind }
            : { candidate: c, verdict: "missing" },
        ]
      }),
    )
  },
}

// The subagent page builds its own provider.
vi.mock("../../files/resolve", async (orig) => ({
  ...(await orig<typeof import("../../files/resolve")>()),
  createResolver: () => resolver,
}))

// jsdom fires no load event for an off-page image.
let holdLoads = false
let held: (() => void)[] = []
let requested: string[] = []
/** Addresses whose load ends in an error. */
const failing = new Set<string>()
class FakeImage {
  onload: (() => void) | null = null
  onerror: (() => void) | null = null
  set src(value: string) {
    requested.push(value)
    const load = () => (failing.has(value) ? this.onerror?.() : this.onload?.())
    if (holdLoads) held.push(load)
    else queueMicrotask(load)
  }
}

beforeEach(() => {
  holdLoads = false
  held = []
  requested = []
  created.clear()
  failing.clear()
  vi.stubGlobal("Image", FakeImage)
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const Themed = ({ children }: { children: ReactNode }) => (
  <ChakraProvider value={system}>{children}</ChakraProvider>
)

const settle = () => act(async () => {})
const alts = (c: ParentNode) => Array.from(c.querySelectorAll("img")).map((i) => i.alt)

const links = (c: ParentNode) =>
  Array.from(c.querySelectorAll("[data-file-link]"), (a) => a.textContent)

async function show(el: ReactElement) {
  const rendered = renderThemed(<FileLinkProvider resolver={resolver}>{el}</FileLinkProvider>)
  await settle()
  return rendered
}

const chat = (messages: SessionChatMessage[]) => (
  <ChatMessages chat={chatOf(messages)} sessionId="s1" showTools />
)

const reply = msg("reply", { text: "Saved shots/a.png" })

/** The chat with `expose` handed a function that appends one more message. */
function Growing({ expose }: { expose: (append: () => void) => void }) {
  const [messages, set] = useState([reply])
  expose(() => set([...messages, msg("m2", { text: "Also shots/b.svg" })]))
  return chat(messages)
}

/** A chat that rechecks on a new message, with `expose` as in `Growing`. */
function Late({ expose }: { expose: (append: () => void) => void }) {
  const [messages, set] = useState([msg("m1", { text: "[later](shots/late.png)" })])
  expose(() => set([...messages, msg("m2", { text: "Done" })]))
  return (
    <FileLinkProvider resolver={resolver} recheckKey={messages.at(-1)?.id}>
      {chat(messages)}
    </FileLinkProvider>
  )
}

describe("pictures in a reply", () => {
  it("shows one picture under the paragraph or list that names it, never from a code block", async () => {
    const text = [
      "Look at shots/a.png here.",
      "",
      "- item `shots/b.svg`",
      "- other",
      "",
      "```",
      "shots/c.png",
      "```",
      "",
      "Indented:",
      "",
      "    shots/d.png",
    ].join("\n")
    const { container } = await show(chat([msg("m1", { text })]))
    expect(alts(container)).toEqual(["a.png", "b.svg"])
    const under = (tag: string) => container.querySelector(tag)?.nextElementSibling as HTMLElement
    expect(alts(under("p"))).toEqual(["a.png"])
    expect(alts(under("ul"))).toEqual(["b.svg"])
    expect(container.querySelector('[data-mock-part="picture-a-png"] img')).toBeTruthy()
  })

  it("takes a Markdown link, a viewer link and a line suffix as naming a file", async () => {
    const { container } = await show(
      chat([
        msg("m1", { text: "[shot](shots/a.png#top)" }),
        msg("m2", { text: `[viewer](${viewerLink})` }),
        msg("m3", { text: "At shots/c.png:12" }),
        msg("m4", { text: "[lined](shots/d.png:12)" }),
      ]),
    )
    expect(alts(container)).toEqual(["a.png", "b.svg", "c.png", "d.png"])
  })

  it("puts pictures after a heading, table, blockquote or whole list", async () => {
    const text = [
      "## [one](shots/a.png)",
      "",
      "| file |",
      "| ---- |",
      "| [two](shots/b.svg) |",
      "",
      "> [three](shots/c.png)",
      "",
      "- [four](shots/d.png)",
      "- [five](shots/e.png)",
    ].join("\n")
    created.add("shots/e.png")
    const { container } = await show(chat([msg("m1", { text })]))
    const under = (tag: string) => container.querySelector(tag)?.nextElementSibling as HTMLElement
    expect(alts(container)).toEqual(["a.png", "b.svg", "c.png", "d.png", "e.png"])
    expect(alts(under("h2"))).toEqual(["a.png"])
    expect(alts(under("table"))).toEqual(["b.svg"])
    expect(alts(under("blockquote"))).toEqual(["c.png"])
    expect(alts(under("ul"))).toEqual(["d.png", "e.png"])
  })

  it("shows one picture per file in a reply, under the first block that names it", async () => {
    const first = [
      "First shots/a.png",
      "",
      "Again ./shots/a.png and [it](shots/a.png), also shots/c.png",
    ].join("\n")
    const { container } = await show(
      chat([msg("m1", { text: first }), msg("m2", { text: "Once more ./shots/a.png" })]),
    )
    expect(alts(container)).toEqual(["a.png", "c.png", "a.png"])
    expect(alts(container.querySelector("p")?.nextElementSibling as HTMLElement)).toEqual(["a.png"])
  })

  it("shows a Markdown image of a local file as a file link with a picture under it", async () => {
    created.add("~/e.png")
    const { container } = await show(
      chat([
        msg("m1", { text: "![Shot](shots/a.png)" }),
        msg("m2", { text: "![](~/e.png)" }),
        msg("m3", { text: `![Viewer](${viewerLink})` }),
        msg("m4", { text: "A ![raw](/v1/files/x.png) B" }),
      ]),
    )
    expect(links(container)).toEqual(["Shot", "e.png", "Viewer"])
    // This server's raw address stays an image where it is written.
    expect(alts(container)).toEqual(["a.png", "e.png", "b.svg", "raw"])
    const under = container.querySelector("p")?.nextElementSibling as HTMLElement
    expect(alts(under)).toEqual(["a.png"])
  })

  it("shows a missing local image as its alt text or its path", async () => {
    const text = "![Gone](shots/gone.png)\n\n![](shots/my%20gone.png)\n\n![Blob](data:image/png,x)"
    const { container } = await show(chat([msg("m1", { text })]))
    const paragraphs = Array.from(container.querySelectorAll("p"), (p) => p.textContent)
    expect(paragraphs).toEqual(["Gone", "shots/my gone.png", "Blob"])
    expect(container.querySelector("img, a")).toBeNull()
  })

  it("keeps the link around a local image, with the picture under the block", async () => {
    const text =
      "[![Shot](shots/a.png)](https://web.example/) [![](shots/c.png)](https://c.example/)"
    const { container } = await show(chat([msg("m1", { text })]))
    const anchors = Array.from(container.querySelectorAll("p a"))
    expect(anchors.map((a) => [a.getAttribute("href"), a.textContent])).toEqual([
      ["https://web.example/", "Shot"],
      ["https://c.example/", "c.png"],
    ])
    expect(container.querySelector("a a")).toBeNull()
    expect(alts(container)).toEqual(["a.png", "c.png"])
    expect(container.querySelector("p img")).toBeNull()
  })

  it("shows an image of another website as a link and requests nothing from it", async () => {
    const text = [
      "![Far](https://other.example/x.png)",
      "![](//other.example/x.png)",
      "[![In](//other.example/in.png)](https://web.example/)",
      "[plain](//other.example/x.png)",
    ].join("\n\n")
    const { container } = await show(chat([msg("m1", { text })]))
    const anchors = Array.from(container.querySelectorAll("a"))
    expect(anchors.map((a) => [a.getAttribute("href"), a.textContent, a.target])).toEqual([
      ["https://other.example/x.png", "Far", "_blank"],
      ["//other.example/x.png", "//other.example/x.png", "_blank"],
      ["https://web.example/", "In", "_blank"],
      ["//other.example/x.png", "plain", "_blank"],
    ])
    expect(container.querySelector("img")).toBeNull()
    expect(requested.filter((src) => src.includes("other.example"))).toEqual([])
  })

  const groups = (c: ParentNode) =>
    Array.from(c.querySelectorAll<HTMLElement>("[data-picture-group]"), (g) => [
      g.dataset.pictureGroup,
      alts(g),
    ])

  it("groups the pictures of one block, all of them, in the order named", async () => {
    created.add("shots/e.png")
    const text = [
      "shots/c.png, shots/a.png and shots/b.svg",
      "",
      "- shots/e.png shots/d.png",
      "- ./shots/a.png shots/c.png",
    ].join("\n")
    const five = "shots/d.png shots/c.png shots/b.svg shots/e.png shots/a.png"
    const { container } = await show(chat([msg("m1", { text }), msg("m2", { text: five })]))
    expect(groups(container)).toEqual([
      ["several", ["c.png", "a.png", "b.svg"]],
      ["several", ["e.png", "d.png"]],
      ["several", ["d.png", "c.png", "b.svg", "e.png", "a.png"]],
    ])
  })

  it("counts a found file whose picture cannot be loaded as one of several", async () => {
    failing.add("/v1/files/abs/shots/c.png")
    const { container } = await show(chat([msg("m1", { text: "shots/a.png shots/c.png" })]))
    expect(groups(container)).toEqual([["several", ["a.png"]]])
  })

  it("marks a picture as alone when the other file is missing or already shown", async () => {
    const text = [
      "shots/a.png",
      "",
      "shots/a.png and shots/b.svg",
      "",
      "shots/c.png and shots/gone.png",
    ].join("\n")
    const { container } = await show(chat([msg("m1", { text })]))
    expect(groups(container)).toEqual([
      ["one", ["a.png"]],
      ["one", ["b.svg"]],
      ["one", ["c.png"]],
    ])
  })

  it("draws a file that appears later once a new message asks again", async () => {
    let append = () => {}
    const { container } = renderThemed(
      <Late
        expose={(f) => {
          append = f
        }}
      />,
    )
    await settle()
    expect(container.querySelector("img")).toBeNull()
    created.add("shots/late.png")
    await act(async () => append())
    await settle()
    expect(alts(container)).toEqual(["late.png"])
  })

  it("adds nothing for a missing file or a file of another kind", async () => {
    const { container } = await show(
      chat([reply, msg("m2", { text: "See shots/gone.png and shots/notes.go" })]),
    )
    expect(alts(container)).toEqual(["a.png"])
  })

  it("draws pictures for agent text only", async () => {
    const named = "shots/c.png"
    const { container } = await show(
      chat([
        reply,
        msg("m2", { role: "person", kind: "prompt", text: named }),
        msg("m3", { role: "person", kind: "command", text: `/open ${named}` }),
        msg("m4", { kind: "output", text: named }),
        msg("m5", { kind: "tools", calls: [`Read: ${named}`], tool_count: 1 }),
      ]),
    )
    expect(alts(container)).toEqual(["a.png"])
  })

  it("keeps the subagent prompt box without pictures", async () => {
    const session = { id: "s-a", name: "Main", status: { state: "idle" } } as SessionInfo
    const { container } = renderThemed(
      <SubagentPage
        session={session}
        chat={{
          ...chatOf([reply]),
          subagent: {
            call_id: "call-1",
            root_session_id: "s-a",
            title: "Explore",
            status: "done",
            prompt: "Open shots/c.png",
          },
        }}
      />,
    )
    await settle()
    expect(alts(container)).toEqual(["a.png"])
    expect(container.querySelector('[data-part="subagent-prompt"]')).toBeTruthy()
  })

  it("needs the pictures prop on Markdown", async () => {
    const { container } = await show(
      <>
        <Markdown pictures>shots/a.png</Markdown>
        <Markdown>shots/c.png</Markdown>
      </>,
    )
    expect(alts(container)).toEqual(["a.png"])
  })

  it("draws no image before the off-page load ends", async () => {
    holdLoads = true
    const { container } = await show(chat([reply]))
    expect(held).toHaveLength(1)
    expect(container.querySelector("img")).toBeNull()
    await act(async () => {
      for (const load of held) load()
    })
    expect(container.querySelector("img")?.getAttribute("src")).toBe("/v1/files/abs/shots/a.png")
  })

  const buttons = () => screen.queryAllByRole("button", { name: /^Image \d+ of \d+$/ })
  const names = () => buttons().map((b) => b.getAttribute("aria-label"))
  const press = (i: number) => fireEvent.click(buttons()[i])
  const step = (name: "Next image" | "Previous image") =>
    fireEvent.click(screen.getByRole("button", { name }))

  /** What the open viewer says it shows: the file name, the position and the picture's address. */
  const viewed = () => {
    const dialog = screen.getByRole("dialog", { name: "Image" })
    const img = within(within(dialog).getByTestId("viewer-stage")).getByRole("img")
    const file = (img.getAttribute("src") ?? "").split("/").pop() ?? ""
    expect(within(dialog).getByText(file)).toBeTruthy()
    return [img.getAttribute("alt"), file]
  }

  it("opens a picture read-only and steps through the pictures of that reply only", async () => {
    const text = "shots/a.png and shots/c.png\n\nThen shots/b.svg"
    await show(chat([msg("m1", { text }), msg("m2", { text: "shots/d.png" })]))
    expect(names()).toEqual(["Image 1 of 3", "Image 2 of 3", "Image 3 of 3", "Image 1 of 1"])
    // A native button: the browser presses it on Enter and Space.
    expect(buttons().map((b) => [b.tagName, b.getAttribute("type")])).toEqual(
      Array(4).fill(["BUTTON", "button"]),
    )
    press(1)
    expect(viewed()).toEqual(["Image 2 of 3", "c.png"])
    expect(screen.getByRole("dialog").textContent).toContain("read only")
    step("Next image")
    expect(viewed()).toEqual(["Image 3 of 3", "b.svg"])
    expect(screen.queryByRole("button", { name: "Next image" })).toBeNull()
    step("Previous image")
    step("Previous image")
    expect(viewed()).toEqual(["Image 1 of 3", "a.png"])
    expect(screen.queryByRole("button", { name: "Previous image" })).toBeNull()
  })

  it("shows a reply's picture and its thumbnail on white in the viewer", async () => {
    await show(chat([reply]))
    press(0)
    const dialog = within(screen.getByRole("dialog", { name: "Image" }))
    const pictures = [
      within(dialog.getByTestId("viewer-stage")).getByRole("img"),
      dialog.getByTestId("viewer-thumb").querySelector("img"),
    ]
    expect(pictures.map((img) => img?.style.background)).toEqual(["white", "white"])
  })

  it("leaves a failed picture out of the count and includes one not loaded yet", async () => {
    holdLoads = true
    failing.add("/v1/files/abs/shots/c.png")
    await show(chat([msg("m1", { text: "shots/a.png shots/c.png shots/b.svg" })]))
    await act(async () => {
      for (const load of held.slice(0, 2)) load()
    })
    expect(names()).toEqual(["Image 1 of 2", "Image 2 of 2"])
    press(0)
    step("Next image")
    expect(viewed()).toEqual(["Image 2 of 2", "b.svg"])
  })

  it("keeps the open viewer's list when a picture fails behind it", async () => {
    holdLoads = true
    failing.add("/v1/files/abs/shots/a.png")
    await show(chat([msg("m1", { text: "shots/a.png shots/c.png shots/b.svg" })]))
    press(1)
    await act(async () => {
      for (const load of held) load()
    })
    expect(names()).toEqual(["Image 1 of 2", "Image 2 of 2"])
    expect(viewed()).toEqual(["Image 2 of 3", "c.png"])
  })

  it.each([
    ["Close", () => fireEvent.click(screen.getByRole("button", { name: "Close viewer" }))],
    ["Escape", () => fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" })],
  ])("returns focus to the pressed picture on %s", async (_, close) => {
    await show(chat([reply]))
    // jsdom, like some browsers, does not focus a button on click.
    press(0)
    close()
    expect(screen.queryByRole("dialog")).toBeNull()
    expect(document.activeElement).toBe(buttons()[0])
  })

  it("leaves the message's time pill alone on a press on a picture, in the chat or the viewer", async () => {
    const { container } = await show(chat([reply]))
    const tapped = () => container.querySelector("[data-tapped]")
    press(0)
    expect(tapped()).toBeNull()
    fireEvent.click(within(screen.getByTestId("viewer-stage")).getByRole("img"))
    expect(tapped()).toBeNull()
  })

  it.each([
    ["a new conversation starts", { conversation_id: "next" }],
    [
      "its message drops out of the shown window",
      { messages: [reply, ...Array.from({ length: 60 }, (_, i) => msg(`later-${i}`, {}))] },
    ],
  ])("closes the viewer when %s", async (_, change) => {
    const before = chatOf([reply])
    const at = (c: SessionChatResponse) => (
      <FileLinkProvider resolver={resolver}>
        <ChatMessages chat={c} sessionId="s1" />
      </FileLinkProvider>
    )
    // A wrapper, so that a rerender keeps the tree above the chat.
    const { rerender } = render(at(before), { wrapper: Themed })
    await settle()
    press(0)
    rerender(at({ ...before }))
    expect(screen.getByRole("dialog", { name: "Image" })).toBeTruthy()
    rerender(at({ ...before, ...change }))
    expect(screen.queryByRole("dialog")).toBeNull()
  })

  it("keeps a shown picture as the same node when a message arrives", async () => {
    let append = () => {}
    const { container } = await show(
      <Growing
        expose={(f) => {
          append = f
        }}
      />,
    )
    const first = container.querySelector("img")
    expect(first).toBeTruthy()
    await act(async () => append())
    await settle()
    expect(alts(container)).toEqual(["a.png", "b.svg"])
    expect(container.querySelector("img")).toBe(first)
  })
})
