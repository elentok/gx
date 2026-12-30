import type { Page } from "@playwright/test"
import type { SessionInfo } from "../src/generated/server"
import { history } from "./draftKit"
import { expect, nav, test, type Fixture } from "./fixture"
import {
  addInput,
  ask,
  chatOf,
  composer,
  freshVisit,
  go,
  messageBox,
  moreActions,
  png,
  PNG,
  REPLY,
  sendButton,
  sessions,
  thumbs,
  pickView,
  turnOnComposer,
} from "./agentsKit"
import { sidebarKit } from "./sidebarKit"

const countOf = (text: string, part: string) => text.split(part).length - 1

test("269. Send and draft", async ({ page, start }) => {
  const fixture = await start("agents-promote")
  const idle = (await sessions(fixture))[0]
  await page.setViewportSize({ width: 1280, height: 800 })
  await go(page, `#/agents/${idle.id}`)

  const { closeMenus } = sidebarKit(page)
  // The chat header's ⋯ offers Move to workspace.
  await moreActions(page).click()
  await expect(
    page
      .getByRole("menu", nav("More actions"))
      .getByRole("menuitem", { name: /^Move to workspace/ }),
  ).toBeVisible()
  await closeMenus()

  // The draft survives a new tab of the same browser.
  await messageBox(page).fill("a draft to keep")
  const second = await freshVisit(page, `/#/agents/${idle.id}`)
  await expect(messageBox(second)).toHaveValue("a draft to keep")
  await second.close()

  await sendButton(page).click()
  await expect(messageBox(page)).toHaveValue("")
  await expect(page.getByText("a draft to keep", { exact: true })).toBeVisible()
  await expect.poll(() => fixture.cli("agents", "chat", idle.id)).toContain("a draft to keep")

  // The sent text is the newest Sent messages row, with the session's name in its pill.
  const sent = history(page, "Sent messages")
  await sent.openFromMenu()
  await expect(sent.rows.first()).toContainText("a draft to keep")
  await expect(sent.rows.first()).toContainText(`Chat · ${idle.name}`)
  await sent.close()

  // Add file is an icon-only paperclip at every width: narrower than the round Send, as the mock draws it,
  // and as tall as Send.
  const add = composer(page).getByRole("button", { name: "Add file" })
  for (const width of [1280, 744, 390]) {
    await page.setViewportSize({ width, height: 800 })
    await expect(add).not.toContainText("Add")
    await expect(add).toHaveCSS("width", "32px")
    await expect(add).toHaveCSS("height", "44px")
  }
  await composer(page)
    .getByTestId("image-input")
    .setInputFiles({ name: "a.png", mimeType: "image/png", buffer: PNG })
  await expect(thumbs(page)).toHaveCount(1)
  await page.setViewportSize({ width: 1280, height: 800 })

  // Promote to Design types the command into a Claude and a Codex session; the draft stays and no dialog opens.
  // The button's disabled states and its absence on driven agents are in AgentsPage.promote.test.tsx.
  for (const [harness, command, draft] of [
    ["claude", "/gx-promote-to-design", "a draft to keep"],
    ["codex", "$gx-promote-to-design", "a codex draft"],
  ] as const) {
    const session = (await plainIdle(fixture, harness)).withMessages[0]
    await go(page, `#/agents/${session.id}`)
    await messageBox(page).fill(draft)
    await promote(page)
    await expect.poll(() => fixture.cli("agents", "chat", session.id)).toContain(command)
    await expect(messageBox(page)).toHaveValue(draft)
    await expect(page.getByRole("dialog")).toHaveCount(0)
  }

  // A `/` command holding U+1BCA0 (a character gx does not strip) keeps its text after the first Enter: the settle
  // Enter lands it, so it runs once and the chat shows one message.
  const slash = (await plainIdle(fixture, "claude")).withMessages[0]
  const conv = (await chatOf(fixture, slash.id)).conversation_id
  await go(page, `#/agents/${slash.id}`)
  await messageBox(page).fill("/cost\u{1BCA0}")
  await sendButton(page).click()
  await expect.poll(async () => countOf(await fixture.input(conv), "/cost")).toBe(1)
  await expect
    .poll(async () => countOf(await fixture.cli("agents", "chat", slash.id), "/cost"))
    .toBe(1)
})

test("270. Send refused", async ({ page, start }) => {
  const fixture = await start("agents")
  const idle = (await sessions(fixture))[0]
  await page.setViewportSize({ width: 1280, height: 800 })
  await go(page, `#/agents/${idle.id}`)
  await expect(page.getByText(REPLY)).toBeVisible()

  // The page keeps its old chat while the chat read fails, so the CLI prompt moves the chat under it.
  let failing = true
  await page.route("**/v1/sessions/chat*", (route) =>
    failing ? route.fulfill({ status: 500, body: "boom" }) : route.continue(),
  )
  await ask(fixture, idle.id, "moved from the CLI")
  await expect(page.getByText("moved from the CLI", { exact: true })).toHaveCount(0)

  await messageBox(page).fill("my draft")
  failing = false
  await sendButton(page).click()
  await expect(composer(page).getByText("the conversation moved; review it first")).toBeVisible()
  await expect(page.getByText("moved from the CLI", { exact: true })).toBeVisible()
  await expect(messageBox(page)).toHaveValue("my draft")
  expect(await fixture.cli("agents", "chat", idle.id)).not.toContain("my draft")

  // A send that starts with ! is refused by prefix and keeps the draft.
  await messageBox(page).fill("!ls")
  await sendButton(page).click()
  await expect(composer(page).getByText("text may not start with !")).toBeVisible()
  await expect(messageBox(page)).toHaveValue("!ls")
})

// 79 "Keyboard send" (x3) moved to AgentComposer.test.tsx and design/Composer.test.tsx ("design page: the key ...").

test("93. Shared draft (+189, +194)", async ({ page, start }) => {
  const fixture = await start("design", { autoAdvanceDelay: "1h" })
  await page.setViewportSize({ width: 1280, height: 800 })
  await go(page, "#/d/demo:design-epic")
  await page.getByRole("button", nav("Start design session")).click()
  const questions = page.getByRole("group", nav("Questions"))
  await expect(questions.getByText("Q8 - Which store?")).toBeVisible()
  const design = (await sessions(fixture)).find((s) => s.design)!

  // A half-answered round survives opening the design page in a new tab.
  await questions.getByRole("button", { name: /SQLite/ }).click()
  const answered = (p: Page) => p.getByRole("button", { name: /^Question .*, answered$/ })
  await expect(answered(page)).toHaveCount(1)
  const fresh = await freshVisit(page, "/#/d/demo:design-epic")
  await expect(fresh.getByRole("group", nav("Questions"))).toBeVisible()
  await expect(answered(fresh)).toHaveCount(1)
  await fresh.close()

  // Text typed on either page shows live on the other.
  const agentsPage = await freshVisit(page, `/#/agents/${design.id}`)
  await page.getByRole("button", nav("Add a note")).click()
  const box = page.getByRole("textbox", { name: "Message" })
  await expect(box).toBeEnabled()
  await pickView(agentsPage, "Chat")
  await turnOnComposer(agentsPage)
  await messageBox(agentsPage).fill("typed on Agents")
  await expect(box).toHaveValue("typed on Agents")
  await box.fill("typed on Design")
  await expect(messageBox(agentsPage)).toHaveValue("typed on Design")

  // Two images added on the design page show on the Agents page of the same session.
  await addInput(page).setInputFiles([png(1), png(2)])
  await expect(thumbs(page)).toHaveText("2")
  await expect(thumbs(agentsPage)).toHaveText("2")

  // Send answers sends it as the note, and both boxes are empty after.
  await questions.getByRole("button", { name: /Yes/ }).click()
  await page.getByRole("button", nav("Send answers")).click()
  await expect.poll(() => fixture.cli("agents", "chat", design.id)).toContain("typed on Design")
  await expect(messageBox(agentsPage)).toHaveValue("")
  await expect(thumbs(page)).toHaveCount(0)

  // The answers reach the agent with both images pasted before them.
  const conv = (await chatOf(fixture, design.id)).conversation_id
  await expect.poll(async () => fixture.input(conv)).toContain("Q8 - Which store?")
  const input = await fixture.input(conv)
  expect(input.split("/images/").length - 1).toBe(2)
  expect(input.lastIndexOf("/images/")).toBeLessThan(input.indexOf("Q8 - Which store?"))
  // The design page's box is closed once it is empty, so it opens from the Add a note row.
  await page.getByRole("button", nav("Add a note")).click()
  await expect(box).toHaveValue("")
  await agentsPage.close()
})

const nextStrip = (page: Page) => page.getByRole("group", { name: "Next prompt" })
const stripButton = (page: Page, name: string) =>
  nextStrip(page).getByRole("button", { name, exact: true })

/** Types into the Message box and presses Send next. */
async function sendNext(page: Page, text: string) {
  await messageBox(page).fill(text)
  await composer(page).getByRole("button", { name: "Send next", exact: true }).click()
}

test("275. Next prompt", async ({ page, start }) => {
  const fixture = await start("next-prompt")
  const all = await sessions(fixture)
  const chat = all.find((s) => !s.design && s.status.state === "working")!
  const designSession = all.find((s) => s.design)!
  const conv = (await chatOf(fixture, chat.id)).conversation_id
  await page.setViewportSize({ width: 900, height: 800 })
  await go(page, `#/agents/${chat.id}`)
  await expect(messageBox(page)).toHaveAttribute("placeholder", "Sends when the agent is idle")

  // Send next shows the amber strip and empties the box; a second one joins it with the divider and the join line.
  await sendNext(page, "first next")
  await expect(nextStrip(page)).toContainText("Queued")
  await expect(nextStrip(page)).toContainText("Sent when the agent is free.")
  await expect(stripButton(page, "Cancel queued message")).toHaveCount(0)
  await expect(messageBox(page)).toHaveValue("")
  await expect(stripButton(page, "Send now")).toHaveCount(0)
  await sendNext(page, "second next")
  await expect(nextStrip(page).getByRole("separator")).toHaveCount(1)
  await expect(nextStrip(page)).toContainText("first next")
  await expect(nextStrip(page)).toContainText("second next")
  await expect(nextStrip(page)).toContainText("Added to your Next prompt. One turn will run.")

  // A second page shows the same strip and loses it when this page cancels.
  const other = await freshVisit(page, `/#/agents/${chat.id}`)
  await expect(nextStrip(other)).toContainText("second next")

  // Edit moves the text and its images back into the box, with the moved note, and the strip goes.
  await stripButton(page, "Edit").click()
  await expect(nextStrip(page)).toHaveCount(0)
  await expect(composer(page).getByText(/Edit moved your Next prompt back/)).toBeVisible()
  await expect(messageBox(page)).toHaveValue(/first next\s+second next/)
  await expect(nextStrip(other)).toHaveCount(0)

  // Images sent with a Next prompt come back into the box.
  await messageBox(page).fill("with pictures")
  await addInput(page).setInputFiles([png(1), png(2)])
  await expect(thumbs(page)).toHaveText("2")
  await composer(page).getByRole("button", { name: "Send next", exact: true }).click()
  await expect(nextStrip(page).getByRole("button", { name: /View queued image/ })).toHaveText("2")
  await expect(thumbs(page)).toHaveCount(0)
  await stripButton(page, "Edit").click()
  await expect(messageBox(page)).toHaveValue("with pictures")
  await expect(thumbs(page)).toHaveText("2")

  // Edit drops the strip with no confirm, on both pages.
  await composer(page).getByRole("button", { name: "Send next", exact: true }).click()
  await expect(nextStrip(page)).toBeVisible()
  await expect(nextStrip(other)).toBeVisible()
  await stripButton(page, "Edit").click()
  await expect(page.getByRole("dialog")).toHaveCount(0)
  await expect(nextStrip(page)).toHaveCount(0)
  await expect(nextStrip(other)).toHaveCount(0)
  await other.close()

  // Stop keeps the Next prompt held: "Held: the agent stopped" with Send now, and the box offers plain Send.
  // The [slow] marker keeps the turn Send now starts Working until the flow cues it.
  await sendNext(page, "after interrupt [slow]")
  await expect(nextStrip(page)).toBeVisible()
  // The Stop pill sits in the working card above the composer form, outside `composer(page)`.
  await page.getByRole("button", { name: "Stop", exact: true }).click()
  await page
    .getByRole("alertdialog", nav("Stop the agent?"))
    .getByRole("button", { name: "Stop", exact: true })
    .click()
  await expect(nextStrip(page)).toContainText("Held: the agent stopped")
  await expect(stripButton(page, "Send now")).toBeVisible()
  await expect(stripButton(page, "Edit")).toBeVisible()
  await expect(stripButton(page, "Cancel")).toBeVisible()
  await expect(sendButton(page)).toBeVisible()

  // Send now delivers the held text as one message.
  await stripButton(page, "Send now").click()
  await expect(nextStrip(page)).toHaveCount(0)
  await expect.poll(() => fixture.input(conv)).toContain("after interrupt")

  // The strip at 390px: the buttons sit in a row under the box.
  await sendNext(page, "phone next [slow]")
  await page.setViewportSize({ width: 390, height: 800 })
  await expect(nextStrip(page)).toContainText("Queued")
  await expect
    .poll(async () => {
      const box = await nextStrip(page).boundingBox()
      return box !== null && box.x >= 0 && box.x + box.width <= 390
    })
    .toBe(true)
  await expect(page.getByTestId("phone-send-row")).toBeVisible()
  await page.setViewportSize({ width: 900, height: 800 })

  // When the turn ends the waiting Next prompt goes out as one user message.
  await fixture.controlClaude(conv, { action: "finish" })
  await expect(nextStrip(page)).toHaveCount(0)
  await expect.poll(() => fixture.input(conv)).toContain("phone next [slow]")

  // A file waits with a Next prompt: the strip counts and opens it, Edit brings the chip back, and it goes with the text.
  const notes = { name: "notes.log", mimeType: "text/plain", buffer: Buffer.from("log") }
  const chip = composer(page).getByText("notes.log")
  // The "phone next [slow]" turn is still running.
  await expect(messageBox(page)).toHaveAttribute("placeholder", "Sends when the agent is idle")
  await addInput(page).setInputFiles(notes)
  await expect(chip).toBeVisible()
  await sendNext(page, "read the notes [slow]")
  await expect(nextStrip(page)).toContainText("Files open read-only.")
  await expect(chip).toHaveCount(0)
  await stripButton(page, "1 file").click()
  const filePage = page.getByRole("dialog", { name: "File" })
  await expect(filePage).toContainText("File 1 of 1 · read only")
  await filePage.getByRole("button", { name: "Close viewer" }).click()
  await expect(filePage).toHaveCount(0)
  await stripButton(page, "Edit").click()
  await expect(chip).toBeVisible()
  await expect(messageBox(page)).toHaveValue("read the notes [slow]")
  await composer(page).getByRole("button", { name: "Send next", exact: true }).click()
  await expect(stripButton(page, "1 file")).toBeVisible()
  await fixture.controlClaude(conv, { action: "finish" })
  await expect(nextStrip(page)).toHaveCount(0)
  await expect.poll(() => fixture.input(conv)).toMatch(/read the notes \[slow\][\s\S]*notes\.log/)

  // Cancel on a queued file leaves no saved file behind. The "[slow]" turn just sent keeps running.
  const sent = await fixture.sessionFiles(chat.id)
  await expect(messageBox(page)).toHaveAttribute("placeholder", "Sends when the agent is idle")
  await addInput(page).setInputFiles(notes)
  await expect(chip).toBeVisible()
  await sendNext(page, "drop the notes")
  await expect(stripButton(page, "1 file")).toBeVisible()
  await expect.poll(() => fixture.sessionFiles(chat.id)).toHaveLength(sent.length + 1)
  await page.getByRole("button", { name: "Stop", exact: true }).click()
  await page
    .getByRole("alertdialog", nav("Stop the agent?"))
    .getByRole("button", { name: "Stop", exact: true })
    .click()
  await stripButton(page, "Cancel").click()
  await expect(nextStrip(page)).toHaveCount(0)
  await expect.poll(() => fixture.sessionFiles(chat.id)).toEqual(sent)
  // The steps below need a running turn again.
  await messageBox(page).fill("working again [slow]")
  await sendButton(page).click()
  await expect(messageBox(page)).toHaveValue("")

  // The Design session shows the strip with the Auto-advance note and the same placeholder.
  await go(page, "#/d/demo:design-epic")
  await page.getByRole("button", nav("Add a note")).click()
  const designBox = page.getByRole("textbox", { name: "Message" })
  await expect(designBox).toHaveAttribute("placeholder", /sends when the agent is idle/)
  await designBox.fill("design next")
  await page.getByRole("button", { name: "Send next", exact: true }).click()
  await expect(nextStrip(page)).toContainText("Auto-advance may go first")
  await stripButton(page, "Edit").click()
  await expect(nextStrip(page)).toHaveCount(0)
  expect(designSession.id).not.toBe(chat.id)

  // A crash leaves the strip held with Edit and Cancel; Restore keeps it held until Send now.
  await go(page, `#/agents/${chat.id}`)
  await sendNext(page, "held through exit")
  await expect(nextStrip(page)).toBeVisible()
  await fixture.controlClaude(conv, { action: "exit", code: 1 })
  await expect(nextStrip(page)).toContainText("Held: the agent stopped")
  await expect(stripButton(page, "Send now")).toHaveCount(0)
  await expect(stripButton(page, "Edit")).toBeVisible()
  await expect(stripButton(page, "Cancel")).toBeVisible()
  await page.getByRole("button", { name: "Restore", exact: true }).click()
  await expect(stripButton(page, "Send now")).toBeVisible()
  await expect(nextStrip(page)).toContainText("Held: the agent stopped")
  await stripButton(page, "Send now").click()
  await expect(nextStrip(page)).toHaveCount(0)
})

/** Opens the header "..." menu and clicks its Promote to Design item. */
async function promote(page: Page) {
  await moreActions(page).click()
  await page
    .getByRole("menu", nav("More actions"))
    .getByRole("menuitem", { name: "Promote to Design", exact: true })
    .click()
}

/** Idle plain sessions of one harness, split by whether their chat has a message. */
async function plainIdle(fixture: Fixture, harness: "claude" | "codex") {
  const withMessages: SessionInfo[] = []
  const empty: SessionInfo[] = []
  for (const s of await sessions(fixture)) {
    if (
      s.status.state !== "idle" ||
      s.design ||
      s.queue ||
      (s.harness === "codex") !== (harness === "codex")
    )
      continue
    ;((await chatOf(fixture, s.id)).messages.length > 0 ? withMessages : empty).push(s)
  }
  return { withMessages, empty }
}

// 114 "Read-only Queue agent" moved to AgentsPage.composer.test.tsx ("a $kind agent opens with the composer
// off; confirm turns it on", "Cancel keeps a Queue agent's composer off").
