import { act } from "@testing-library/react"
import { useState } from "react"
import { describe, expect, it } from "vitest"
import { FileLinkProvider } from "../../files/FileLinkContext"
import { LinkedText } from "../../files/LinkedText"
import type { FileResolver } from "../../files/resolve"
import { stubResolver } from "../../files/stubResolver.testutil"
import { viewerHref } from "../../files/viewerUrl"
import { renderThemed } from "../../ui/render"
import { Markdown } from "./Markdown"

// Set by Page on each render, so a test can change the recheck key from outside React.
let setKey: (key: string) => void = () => {}
function Page({ resolver }: { resolver: FileResolver }) {
  const [key, set] = useState("m1")
  setKey = set
  return (
    <FileLinkProvider resolver={resolver} recheckKey={key}>
      <Markdown>{"see a.md"}</Markdown>
      <Markdown>{"and b.md"}</Markdown>
      <Markdown>{"and `c/d.md`"}</Markdown>
    </FileLinkProvider>
  )
}

it("renders emphasis, code, lists and links as elements", () => {
  const { container } = renderThemed(
    <Markdown>
      {"A **bold** word with `code`.\n\n- one\n- two\n\n[docs](https://example.com)"}
    </Markdown>,
  )
  expect(container.querySelector("strong")?.textContent).toBe("bold")
  expect(container.querySelector("code")?.textContent).toBe("code")
  expect(container.querySelectorAll("li")).toHaveLength(2)
  expect(container.querySelector("a")?.getAttribute("href")).toBe("https://example.com")
})

it("links another website's image only with pictures on, even without file links", () => {
  const text = "![far](//other.example/x.png)"
  const plain = renderThemed(<Markdown>{text}</Markdown>)
  const chat = renderThemed(<Markdown pictures>{text}</Markdown>)
  expect(plain.container.querySelector("img")?.getAttribute("src")).toBe("//other.example/x.png")
  expect(chat.container.querySelector("img")).toBeNull()
  expect(chat.container.querySelector("a")?.textContent).toBe("far")
})

it("renders GFM task lists as read-only checkboxes, tables and strikethrough", () => {
  const { container } = renderThemed(
    <Markdown>{"- [x] done\n- [ ] todo\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n~~gone~~"}</Markdown>,
  )
  const boxes = container.querySelectorAll<HTMLInputElement>("input[type=checkbox]")
  expect(boxes).toHaveLength(2)
  expect(boxes[0].checked).toBe(true)
  expect(boxes[0].disabled).toBe(true)
  expect(container.querySelector("table td")?.textContent).toBe("1")
  expect(container.querySelector("del")?.textContent).toBe("gone")
})

it("links sibling ticket files to the ticket page and leaves other relative links as text", () => {
  const { container } = renderThemed(
    <Markdown epic="gx:my-epic">
      {"[a](issues/03-foo.md) [b](04-bar.md) [c](../README.md) [d](https://example.com)"}
    </Markdown>,
  )
  const links = Array.from(container.querySelectorAll("a"))
  expect(links.map((a) => a.getAttribute("href"))).toEqual([
    "#/t/gx:my-epic/03",
    "#/t/gx:my-epic/04",
    "https://example.com",
  ])
  expect(links[0].hasAttribute("target")).toBe(false)
  expect(links[2].getAttribute("target")).toBe("_blank")
  expect(links[2].getAttribute("rel")).toContain("noopener")
  expect(container.textContent).toContain("c")
})

it("renders relative links as plain text without an epic address", () => {
  const { container } = renderThemed(<Markdown>{"[a](issues/03-foo.md)"}</Markdown>)
  expect(container.querySelector("a")).toBeNull()
  expect(container.textContent).toBe("a")
})

it("links a ticket-address link to the ticket page and blanks other unsafe schemes", () => {
  const { container } = renderThemed(
    <Markdown>
      {"[a](demo:epic/03) [b](demo:epic/14a) [c](javascript:alert(1)) [d](demo:epic)"}
    </Markdown>,
  )
  const links = Array.from(container.querySelectorAll("a"))
  expect(links.map((a) => a.getAttribute("href"))).toEqual([
    "#/t/demo:epic/03",
    "#/t/demo:epic/14a",
  ])
  expect(container.textContent).toBe("a b c d")
})

it("links an in-app hash route in the same tab", () => {
  const { container } = renderThemed(<Markdown>{"[open the design](#/d/gx:my-design)"}</Markdown>)
  const link = container.querySelector("a")
  expect(link?.getAttribute("href")).toBe("#/d/gx:my-design")
  expect(link?.hasAttribute("target")).toBe(false)
})

it("renders both ticket link forms as plain text when asked, and keeps web links", () => {
  const { container } = renderThemed(
    <Markdown epic="demo:epic" plainTicketLinks>
      {"[a](demo:epic/03) [b](issues/04-foo.md) [c](05-bar.md) [d](https://example.com)"}
    </Markdown>,
  )
  const links = Array.from(container.querySelectorAll("a"))
  expect(links.map((a) => a.getAttribute("href"))).toEqual(["https://example.com"])
  expect(container.textContent).toBe("a b c d")
})

it("renders its h2 headings smaller when asked", () => {
  const { container } = renderThemed(<Markdown smallHeadings>{"## Title"}</Markdown>)
  const h2 = container.querySelector("h2")
  expect(h2?.textContent).toBe("Title")
  expect(h2?.parentElement?.getAttribute("data-small-headings")).toBe("")
})

describe("bionic text", () => {
  const md = [
    "# Heading words",
    "",
    "Some *italic words* and ~~struck words~~ and [link words](https://example.com/x) here.",
    "",
    "**strong words** and `inline words`",
    "",
    "- list words",
    "",
    "| table words |",
    "| --- |",
    "| cell words |",
    "",
    "```",
    "block words",
    "```",
    "",
    "![image words](pic.png)",
  ].join("\n")
  const spansIn = (c: HTMLElement, sel: string) =>
    Array.from(c.querySelectorAll(`${sel} [data-bionic]`))

  it("renders the same output when the prop is absent or false", () => {
    const off = renderThemed(<Markdown>{md}</Markdown>).container.innerHTML
    const no = renderThemed(<Markdown bionic={false}>{md}</Markdown>).container.innerHTML
    expect(no).toBe(off)
    expect(off).not.toContain("data-bionic")
  })

  it("bolds word starts in prose, lists, tables, em, del and links, and keeps the text", () => {
    const off = renderThemed(<Markdown>{md}</Markdown>).container
    const { container } = renderThemed(<Markdown bionic>{md}</Markdown>)
    expect(container.textContent).toBe(off.textContent)
    for (const sel of ["p", "li", "td", "th", "em", "del", "a"]) {
      expect(spansIn(container, sel).length, sel).toBeGreaterThan(0)
    }
    expect(container.querySelector("[data-bionic]")?.tagName).toBe("SPAN")
    expect(container.querySelector("[data-bionic]")?.getAttribute("style")).toContain(
      "font-weight: 600",
    )
    expect(container.querySelectorAll("b").length).toBe(0)
    expect(container.querySelectorAll("strong").length).toBe(1)
  })

  it("gives a Markdown span and a LinkedText span the same inline weight", () => {
    const md = renderThemed(<Markdown bionic>{"hello world"}</Markdown>).container
    const linked = renderThemed(<LinkedText bionic>{"hello world"}</LinkedText>).container
    const weight = (c: HTMLElement) =>
      c.querySelector<HTMLElement>("[data-bionic]")?.style.fontWeight
    expect(weight(md)).toBe("600")
    expect(weight(linked)).toBe(weight(md))
  })

  it("leaves code, headings, strong and image alt text plain", () => {
    const { container } = renderThemed(<Markdown bionic>{md}</Markdown>)
    for (const sel of ["h1", "pre", "code", "strong"]) {
      expect(spansIn(container, sel), sel).toHaveLength(0)
    }
    expect(container.querySelector("img")?.getAttribute("alt")).toBe("image words")
    expect(container.querySelector("a")?.getAttribute("href")).toBe("https://example.com/x")
  })

  it("shows the split spans in an inline render", () => {
    const { container } = renderThemed(
      <Markdown inline bionic>
        {"plain *italic words*"}
      </Markdown>,
    )
    expect(container.querySelectorAll("[data-bionic]").length).toBeGreaterThan(1)
    expect(container.textContent).toBe("plain italic words")
  })

  it("keeps a found path plain and linked, and splits and/or and a missing path", async () => {
    const { resolver } = stubResolver(["src/a.ts"])
    const text = "See src/a.ts and and/or nope/x.ts here"
    const off = renderThemed(
      <FileLinkProvider resolver={resolver}>
        <Markdown>{text}</Markdown>
      </FileLinkProvider>,
    ).container
    const { container } = renderThemed(
      <FileLinkProvider resolver={resolver}>
        <Markdown bionic>{text}</Markdown>
      </FileLinkProvider>,
    )
    await act(async () => {})
    expect(container.textContent).toBe(off.textContent)
    const link = container.querySelector("a")
    expect(link?.textContent).toBe("src/a.ts")
    expect(link?.querySelector("[data-bionic]")).toBeNull()
    const bold = Array.from(container.querySelectorAll("[data-bionic]")).map((s) => s.textContent)
    expect(bold).toContain("no")
  })
})

describe("file links", () => {
  const settle = () => act(async () => {})
  const hrefs = (c: HTMLElement) =>
    Array.from(c.querySelectorAll("a")).map((a) => a.getAttribute("href"))

  it("links found paths in prose, inline code and link targets", async () => {
    const { resolver } = stubResolver(["src/a.ts", "my dir/b.md", "c.md"])
    const { container } = renderThemed(
      <FileLinkProvider resolver={resolver}>
        <Markdown>{"See src/a.ts and `my dir/b.md` and [the c](c.md)."}</Markdown>
      </FileLinkProvider>,
    )
    await settle()
    expect(hrefs(container)).toEqual([
      "#/files/abs/src/a.ts",
      "#/files/abs/my%20dir/b.md",
      "#/files/abs/c.md",
    ])
    expect(container.querySelector("code a")?.textContent).toBe("my dir/b.md")
    expect(container.querySelectorAll("a")[2].textContent).toBe("the c")
  })

  it("leaves fenced blocks, missing paths and https links alone", async () => {
    const { resolver } = stubResolver(["src/a.ts"])
    const { container } = renderThemed(
      <FileLinkProvider resolver={resolver}>
        <Markdown>
          {"```\nsrc/a.ts\n```\n\nnope/x.ts [w](https://example.com/a/b) [m](gone.md)"}
        </Markdown>
      </FileLinkProvider>,
    )
    await settle()
    expect(hrefs(container)).toEqual(["https://example.com/a/b"])
    expect(container.querySelector("a")?.getAttribute("target")).toBe("_blank")
    expect(container.textContent).toContain("nope/x.ts")
    expect(container.textContent).toContain("m")
  })

  it("opens a viewer link of this server in the same window", async () => {
    const own = "https://gx.test:1/#/files/a.md?line=3"
    const other = "https://other.test:1/#/files/b.md"
    const { resolver } = stubResolver([own])
    const { container } = renderThemed(
      <FileLinkProvider resolver={resolver}>
        <Markdown>{`[a](${own}) ${other}`}</Markdown>
      </FileLinkProvider>,
    )
    await settle()
    const [a, b] = Array.from(container.querySelectorAll("a"))
    expect(a.getAttribute("href")).toBe(viewerHref(`/abs/${own}`, { line: 3 }))
    expect(a.hasAttribute("target")).toBe(false)
    expect(b.getAttribute("href")).toBe(other)
    expect(b.getAttribute("target")).toBe("_blank")
  })

  it("renders the same output without a provider", () => {
    const { container } = renderThemed(<Markdown>{"See src/a.ts and `b/c.md`."}</Markdown>)
    expect(container.querySelector("a")).toBeNull()
    expect(container.querySelector("span[data-file-candidate]")).toBeNull()
  })

  it("checks a fragment link as its file and links with the heading", async () => {
    const { resolver, calls } = stubResolver(["other.md"])
    const { container } = renderThemed(
      <FileLinkProvider resolver={resolver}>
        <Markdown>{"[i](other.md#install)"}</Markdown>
      </FileLinkProvider>,
    )
    await settle()
    expect(calls.flatMap((c) => c.candidates)).toEqual(["other.md"])
    expect(hrefs(container)).toEqual(["#/files/abs/other.md?heading=install"])
  })

  it("links a fragment-only link to the current file, or keeps it plain", async () => {
    const { resolver } = stubResolver([])
    const withFile = renderThemed(
      <FileLinkProvider resolver={resolver} file="/abs/doc.md">
        <Markdown>{"[i](#install)"}</Markdown>
      </FileLinkProvider>,
    )
    await settle()
    expect(hrefs(withFile.container)).toEqual(["#/files/abs/doc.md?heading=install"])
    withFile.unmount()
    const without = renderThemed(
      <FileLinkProvider resolver={resolver}>
        <Markdown>{"[i](#install)"}</Markdown>
      </FileLinkProvider>,
    )
    await settle()
    expect(without.container.querySelector("a")).toBeNull()
    expect(without.container.textContent).toBe("i")
  })

  it("batches blocks of one pass into one call and rechecks only missing paths on a new key", async () => {
    const { resolver, calls } = stubResolver(["a.md"])
    renderThemed(<Page resolver={resolver} />)
    await settle()
    expect(calls).toHaveLength(1)
    expect(calls[0].candidates.sort()).toEqual(["a.md", "b.md", "c/d.md"])
    act(() => setKey("m2"))
    await settle()
    expect(calls).toHaveLength(2)
    expect([...(calls[1].recheckMissing ?? [])].sort()).toEqual(["b.md", "c/d.md"])
    expect(calls[1].candidates.sort()).toEqual(["b.md", "c/d.md"])
  })
})

it("does not turn raw HTML into elements", () => {
  const { container } = renderThemed(<Markdown>{'<img src=x onerror="alert(1)"> hi'}</Markdown>)
  expect(container.querySelector("img")).toBeNull()
})
