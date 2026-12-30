import type { Locator, Page } from "@playwright/test"
import { clickPastToasts, expect, test, type Fixture } from "./fixture"
import {
  addInput,
  chatOf,
  claudeIdle,
  codexIdle,
  composer,
  file,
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
  // Each harness's sent files are checked again after one reload.
  const fixture = await start("agents", { reloads: 2 })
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
  await clickPastToasts(page, sendButton(page))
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
  await clickPastToasts(page, sendButton(page))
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

  await sendFiles(page, fixture, claude.id, "files for claude")
  await sendFiles(page, fixture, codex.id, "files for codex")
})

const sentFiles = (page: Page) => page.locator('[data-mock-part^="chat-files"]')

/** Holds the chat reads until released, so a sent message shows only as its optimistic copy. */
async function holdChat(page: Page) {
  let release!: () => void
  const held = new Promise<void>((resolve) => (release = resolve))
  await page.route("**/v1/sessions/chat*", async (route) => {
    await held
    await route.fallback()
  })
  return release
}

/** The chips of the `n`th sent list, which sit below the images and above the text. */
async function expectSentChips(page: Page, n: number, names: string[], text?: string) {
  const list = sentFiles(page).nth(n)
  for (const name of names) await expect(list.getByTitle(name)).toBeVisible()
  if (!text) return
  const bubble = list.locator("..")
  await expect
    .poll(async () => {
      const images = await bubble.locator('[data-mock-part^="chat-thumbs"]').boundingBox()
      const files = await list.boundingBox()
      const words = await bubble.getByText(text).boundingBox()
      // A box is null while its element is not drawn yet, so the poll reads again.
      if (!images || !files || !words) return false
      return images.y + images.height <= files.y && files.y + files.height <= words.y
    })
    .toBe(true)
}

/** Sends one image, two files and `text`, then the same files alone. */
async function sendFiles(page: Page, fixture: Fixture, id: string, text: string) {
  // Long enough to wrap on the file page at 390 px.
  const names = ["notes", "pasted"].map(
    (kind) => `2026-12-28-production-server-incident-report-for-the-payment-gateway-${kind}.txt`,
  )
  const conv = (await chatOf(fixture, id)).conversation_id
  const session = async () => (await sessions(fixture)).find((s) => s.id === id)!
  const codex = (await session()).harness === "codex"
  const state = async () => (await session()).status.state
  const endTurn = async () => {
    // The fake Codex holds its turn open, so Stop ends it; this also shows that the turn started.
    if (codex) {
      await page.getByRole("button", { name: "Stop", exact: true }).click()
      await page
        .getByRole("alertdialog", { name: "Stop the agent?" })
        .getByRole("button", { name: "Stop", exact: true })
        .click()
    }
    await expect.poll(state).toBe("idle")
  }
  const attach = async () => {
    const chooser = page.waitForEvent("filechooser")
    await composer(page).getByRole("button", { name: "Add file" }).click()
    await (await chooser).setFiles(file(names[0], "text/plain", Buffer.alloc(2048, "a")))
    await expect(messageBox(page)).toBeVisible()
    await messageBox(page).evaluate((box, name) => {
      const data = new DataTransfer()
      data.items.add(new File(["pasted"], name, { type: "text/plain" }))
      box.dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true }))
    }, names[1])
    const chips = composer(page).locator('[data-mock-part="file-chips"]')
    await expect(chips.getByTitle(names[0])).toContainText("2 KB")
    await expect(chips.getByTitle(names[1])).toBeVisible()
  }
  /** What gx typed for one send: the file paths come in the block after the text, never before. */
  const expectTyped = async (from: number, sent: string) => {
    // Only the fake Claude keeps its raw input. A path typed before Codex's text would stay in the message text, checked below.
    if (codex) return
    await expect.poll(async () => (await fixture.input(conv)).slice(from)).toContain("/files/")
    const typed = (await fixture.input(conv)).slice(from)
    const header = typed.indexOf("Attached files:")
    expect(header).toBeGreaterThanOrEqual(typed.indexOf(sent))
    expect(typed.indexOf("/files/")).toBeGreaterThan(header)
  }
  const send = async () => {
    await expect(sendButton(page)).toBeEnabled()
    await clickPastToasts(page, sendButton(page))
  }

  await open(page, id)
  // The images-only send left the Codex turn open; Claude's ends by itself.
  await endTurn()

  let from = (await fixture.input(conv)).length
  await addInput(page).setInputFiles([png(1)])
  await expect(thumbs(page)).toHaveText("1")
  await attach()
  await messageBox(page).fill(text)
  const release = await holdChat(page)
  await send()
  // The optimistic copy, with the transcript's message held back.
  await expectSentChips(page, 0, names, text)
  await expect(sentFiles(page)).toHaveCount(1)
  release()
  await expectTyped(from, text)
  await expect
    .poll(async () => (await messagesOf(fixture, id)).some((m) => m.text === text))
    .toBe(true)
  await endTurn()
  await expectSentChips(page, 0, names, text)
  await expect(sentFiles(page)).toHaveCount(1)

  // Files only.
  from = (await fixture.input(conv)).length
  await attach()
  await send()
  await expectTyped(from, "")
  await expectSentChips(page, 1, names)
  await expect
    .poll(async () => (await fixture.cli("agents", "chat", id)).match(/\t\[2 files\]$/m))
    .not.toBeNull()
  await endTurn()

  const chat = await fixture.cli("agents", "chat", id)
  expect(chat).toContain(`\t${text} [1 image] [2 files]\n`)
  const texts = (await messagesOf(fixture, id)).map((m) => m.text ?? "").join("\n")
  expect(texts).not.toContain("Attached files:")
  expect(texts).not.toContain("/files/")

  for (const reloaded of [false, true]) {
    if (reloaded) await page.reload()
    await expect(sentFiles(page)).toHaveCount(2)
    await expectSentChips(page, 0, names, text)
    await expectSentChips(page, 1, names)
    await expect(page.getByText("Attached files:")).toHaveCount(0)
    await expect(page.getByText("/files/")).toHaveCount(0)
  }

  await readSentFiles(page, names)
}

/** The wrapped name in the middle of the file page stays clear of the step button. */
async function expectClearOfName(
  view: Locator,
  name: string,
  button: "Next file" | "Previous file",
) {
  await expect
    .poll(async () => {
      // The header holds the name too, so the last match is the wrapped one.
      const text = await view.getByText(name, { exact: true }).last().boundingBox()
      const step = await view.getByRole("button", { name: button }).boundingBox()
      if (!text || !step) return false
      return (
        text.x + text.width <= step.x ||
        step.x + step.width <= text.x ||
        text.y + text.height <= step.y ||
        step.y + step.height <= text.y
      )
    })
    .toBe(true)
}

/** Opens the first sent list's file page at 390 px, steps through its two files and closes it. */
async function readSentFiles(page: Page, names: string[]) {
  await page.setViewportSize({ width: 390, height: 844 })
  const chip = sentFiles(page).first().getByRole("button").first()
  await chip.click()
  const view = page.getByRole("dialog", { name: "File" })
  await expect(view).toContainText(`${names[0]}File 1 of 2 · read only`)
  await expect(view).toContainText("TXT · 2 KB")
  await expect(view).toContainText("No preview for this file")
  await expectClearOfName(view, names[0], "Next file")
  await page.keyboard.press("ArrowRight")
  await expect(view).toContainText(`${names[1]}File 2 of 2`)
  await expectClearOfName(view, names[1], "Previous file")
  await page.keyboard.press("ArrowLeft")
  await expect(view).toContainText("File 1 of 2")
  await page.keyboard.press("Escape")
  await expect(view).toHaveCount(0)
  await expect(chip).toBeFocused()
}
