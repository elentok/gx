import { cleanup } from "@testing-library/react"
import { afterEach, expect, it } from "vitest"
import { chatOf, msg } from "../../design/chatMsgs.testutil"
import type { SessionChatMessage } from "../../generated/server"
import { renderThemed } from "../../ui/render"
import { ChatMessages } from "./ChatCore"

afterEach(cleanup)

const images = [{ id: "img1" }]
const prompt = (id: string, over: Partial<SessionChatMessage>) =>
  msg(id, { role: "user", kind: "prompt", ...over })

const parts = (messages: SessionChatMessage[]) => {
  const { container } = renderThemed(<ChatMessages chat={chatOf(messages)} sessionId="s1" />)
  return Array.from(container.querySelectorAll("[data-mock-part^=chat-]")).map((el) =>
    el.getAttribute("data-mock-part"),
  )
}

it("numbers the text and image parts in the order they are rendered", () => {
  expect(
    parts([
      prompt("m1", { text: "one", images }),
      prompt("m2", { images }),
      msg("m3", { text: "a reply" }),
      msg("m4", { role: "user", kind: "command", text: "/two" }),
      prompt("m5", { text: "three", images }),
    ]),
  ).toEqual([
    "chat-thumbs",
    "chat-text",
    "chat-thumbs-2",
    "chat-text-2",
    "chat-thumbs-3",
    "chat-text-3",
  ])
})
