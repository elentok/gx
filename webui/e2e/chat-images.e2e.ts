import type { Page } from "@playwright/test"
import { dismissToasts, expect, test } from "./fixture"
import {
  addInput,
  chatOf,
  claudeIdle,
  codexIdle,
  composer,
  go,
  messageBox,
  png,
  sendButton,
  sessions,
  thumbs,
} from "./agentsKit"

/** A chat message's thumbnails, and the "Image N of M" buttons that open them. */
const chatThumbs = (page: Page) => page.getByRole("button", { name: /^Image \d+ of \d+/ })

const pngs = (n: number) => Array.from({ length: n }, (_, i) => png(i))

async function open(page: Page, id: string) {
  await page.setViewportSize({ width: 1280, height: 800 })
  await go(page, `#/agents/${id}`)
  await expect(composer(page)).toBeVisible()
}

/** The transcript message texts of a chat, as `gx agents chat` lists them. */
const messagesOf = async (fixture: Parameters<typeof chatOf>[0], id: string) =>
  (await chatOf(fixture, id)).messages as { kind: string; text?: string; images?: unknown[] }[]

test("189. Send images", async ({ page, start }) => {
  const fixture = await start("agents")
  const claude = (await claudeIdle(fixture))!
  await open(page, claude.id)
  const before = (await messagesOf(fixture, claude.id)).length

  // Images only: the button reads Send and is on, and the chat shows a grid with no text.
  await addInput(page).setInputFiles([png(1)])
  await expect(thumbs(page)).toHaveCount(1)
  await expect(sendButton(page)).toBeEnabled()
  await sendButton(page).click()
  await expect(thumbs(page)).toHaveCount(0)
  await expect(chatThumbs(page)).toHaveCount(1)
  await expect
    .poll(async () => (await messagesOf(fixture, claude.id)).length)
    .toBeGreaterThan(before)
  const conversation = (await chatOf(fixture, claude.id)).conversation_id
  await expect.poll(() => fixture.turnEnded(conversation)).toBe(true)
  await expect
    .poll(async () => (await sessions(fixture)).find((s) => s.id === claude.id)!.status.state)
    .toBe("idle")

  // Three images and text: Cmd+Enter at 1280 px sends.
  await addInput(page).setInputFiles(pngs(3))
  await expect(thumbs(page)).toHaveText("3")
  await messageBox(page).fill("three for you")
  // Send stays off while an upload runs, so enabled means all three are ready.
  await expect(sendButton(page)).toBeEnabled()
  await expect(messageBox(page)).toHaveValue("three for you")
  // Under load the first keypress can be lost, so press again until the thumbnails clear.
  await expect(async () => {
    await messageBox(page).press("Meta+Enter")
    await expect(thumbs(page)).toHaveCount(0, { timeout: 2_000 })
  }).toPass({ timeout: 15_000 })
  await expect(page.getByText("three for you")).toBeVisible()
  await expect(chatThumbs(page)).toHaveCount(4)
  await expect
    .poll(async () =>
      (await messagesOf(fixture, claude.id)).some((m) => m.text?.includes("three for you")),
    )
    .toBe(true)

  // The chat shows no chip, path or wrapper text.
  await expect(page.getByText("[Image #")).toHaveCount(0)
  await expect(page.getByText("images/")).toHaveCount(0)
  const texts = (await messagesOf(fixture, claude.id)).map((m) => m.text ?? "").join("\n")
  expect(texts).not.toContain("[Image")
  expect(texts).not.toContain("/images/")

  // Codex: the same send.
  const codex = await codexIdle(fixture)
  await open(page, codex.id)
  await addInput(page).setInputFiles(pngs(2))
  await expect(thumbs(page)).toHaveText("2")
  await messageBox(page).fill("for codex")
  await sendButton(page).click()
  await expect(page.getByText("for codex")).toBeVisible()
  await expect(chatThumbs(page)).toHaveCount(2)
  await expect(page.getByText("[Image #")).toHaveCount(0)
  await expect
    .poll(async () =>
      (await messagesOf(fixture, codex.id)).some((m) => m.text?.includes("for codex")),
    )
    .toBe(true)

  // A slash command: the images land in the input before the command.
  const conv = (await chatOf(fixture, claude.id)).conversation_id
  await open(page, claude.id)
  await addInput(page).setInputFiles(pngs(2))
  await expect(thumbs(page)).toHaveText("2")
  const beforeCompact = (await messagesOf(fixture, claude.id)).length
  // U+1BCA0 is outside gx's strip set, so the first Enter keeps the text and only the settle Enter lands it.
  await messageBox(page).fill("/compact foo\u{1BCA0}")
  // The other session's done toast can sit over Send; close it as a user would.
  await dismissToasts(page)
  await sendButton(page).click()
  await expect(thumbs(page)).toHaveCount(0)
  await expect
    .poll(async () => (await messagesOf(fixture, claude.id)).length)
    .toBeGreaterThan(beforeCompact)
  await expect.poll(() => fixture.turnEnded(conv)).toBe(true)
  const input = await fixture.input(conv)
  const command = input.lastIndexOf("/compact foo")
  expect(command).toBeGreaterThan(0)
  expect(input.lastIndexOf("/images/", command)).toBeGreaterThan(input.lastIndexOf("three for you"))
  expect(input.lastIndexOf("/images/")).toBeLessThan(command)
  expect(input.split("/compact foo").length - 1).toBe(1)
  expect((await fixture.cli("agents", "chat", claude.id)).split("/compact foo").length - 1).toBe(1)
})
