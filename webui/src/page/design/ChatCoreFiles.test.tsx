import { cleanup, fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, it } from "vitest"
import type { SessionChatMessage } from "../../generated/server"
import { renderThemed } from "../../ui/render"
import { ChatMessages } from "./ChatCore"
import { chatOf, msg } from "../../design/chatMsgs.testutil"

afterEach(cleanup)

const prompt = (id: string, m: Partial<SessionChatMessage>) =>
  msg(id, { role: "person", kind: "prompt", ...m })
const render = (...messages: Partial<SessionChatMessage>[]) =>
  renderThemed(
    <ChatMessages chat={chatOf(messages.map((m, i) => prompt(`m${i}`, m)))} sessionId="s1" />,
  )
const part = (c: HTMLElement, name: string) =>
  c.querySelector<HTMLElement>(`[data-mock-part="${name}"]`)
const files = [
  { id: "f1", name: "server.log", size: 49152 },
  { id: "f2", name: "design.pdf", size: 1258291 },
]

describe("files of a sent message", () => {
  it("shows thumbnails, then file chips, then text", () => {
    const { container } = render({ text: "look", images: [{ id: "i1" }], files })
    const order = Array.from(container.querySelectorAll('[data-mock-part^="chat-"]'), (e) =>
      e.getAttribute("data-mock-part"),
    )
    expect(order).toEqual(["chat-thumbs", "chat-files", "chat-text"])
    expect(part(container, "chat-files")?.textContent).toBe("server.log48 KBdesign.pdf1.2 MB")
    expect(screen.queryByRole("button", { name: /^Remove/ })).toBeNull()
  })

  it("shows the name only for a file with no size", () => {
    const { container } = render({ text: "look", files: [{ id: "f1", name: "server.log" }] })
    expect(part(container, "chat-files")?.textContent).toBe("server.log")
  })

  it("shows a message that holds only files", () => {
    render({ text: "", files })
    expect(screen.getByTitle("design.pdf")).toBeTruthy()
  })

  it("shows no chip list for a message without files", () => {
    const { container } = render({ text: "one", images: [{ id: "i1" }] }, { text: "two", files })
    expect(container.querySelectorAll('[data-mock-part^="chat-files"]')).toHaveLength(1)
    expect(part(container, "file-chips")).toBeNull()
  })

  it("opens a pressed chip's file, stepping only through that message's files", () => {
    render(
      { text: "one", images: [{ id: "i1" }], files },
      { text: "two", files: [{ id: "f3", name: "other.txt" }] },
    )
    fireEvent.click(screen.getByRole("button", { name: /design\.pdf/ }))
    const page = screen.getByRole("dialog", { name: "File" })
    expect(page.textContent).toContain("File 2 of 2")
    fireEvent.keyDown(window, { key: "ArrowRight" })
    expect(page.textContent).toContain("File 2 of 2")
    expect(screen.queryByRole("button", { name: "Show other.txt" })).toBeNull()
    fireEvent.keyDown(window, { key: "ArrowLeft" })
    expect(page.textContent).toContain("File 1 of 2")
  })

  it.each([
    ["Close", () => fireEvent.click(screen.getByRole("button", { name: "Close viewer" }))],
    ["Escape", () => fireEvent.keyDown(window, { key: "Escape" })],
  ])("returns focus to the chip on %s", (_, close) => {
    render({ text: "one", files })
    const chip = screen.getByRole("button", { name: /server\.log/ })
    chip.focus()
    fireEvent.click(chip)
    expect(document.activeElement).not.toBe(chip)
    close()
    expect(screen.queryByRole("dialog")).toBeNull()
    expect(document.activeElement).toBe(chip)
  })
})
