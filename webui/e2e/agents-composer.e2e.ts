import type { Page } from "@playwright/test"
import type { SessionInfo } from "../src/generated/server"
import { history } from "./draftKit"
import { expect, nav, test, type Fixture } from "./fixture"
import {
  ask,
  chatOf,
  composer,
  created,
  freshVisit,
  go,
  messageBox,
  moreActions,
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

test("76. Send and draft", async ({ page, start }) => {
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
  await sent.open()
  await expect(sent.rows.first()).toContainText("a draft to keep")
  await expect(sent.rows.first()).toContainText(`Chat · ${idle.name}`)
  await sent.close()

  // Add image is an icon-only paperclip at every width, 44px on a phone and 40px above it.
  const add = composer(page).getByRole("button", { name: "Add image" })
  for (const [width, side] of [
    [1280, "40px"],
    [744, "40px"],
    [390, "44px"],
  ] as const) {
    await page.setViewportSize({ width, height: 800 })
    await expect(add).not.toContainText("Add")
    await expect(add).toHaveCSS("width", side)
    await expect(add).toHaveCSS("height", side)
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

test("78. Send refused", async ({ page, start }) => {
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

test("91. Removed session draft", async ({ page, start }) => {
  const fixture = await start("agents")
  const exited = (await sessions(fixture)).find((s) => s.status.state === "exited")!
  await page.setViewportSize({ width: 1280, height: 800 })
  const draftKey = `gx.draft.composer.${exited.id}`
  const stored = () => page.evaluate((k) => localStorage.getItem(k), draftKey)

  // The draft is written in a tab that is then closed.
  const tab = await freshVisit(page, `/#/agents/${exited.id}`)
  await messageBox(tab).fill("a draft for a dead session")
  await expect(composer(tab).getByText("Exited. Restore it to send.")).toBeVisible()
  await expect.poll(stored).toBe("a draft for a dead session")
  await tab.close()

  // Removing the session and opening the Epics page drops the draft.
  await fixture.cli("agents", "remove", exited.id)
  await go(page, "#/")
  await expect.poll(stored).toBeNull()

  // A new session starts empty. Ids are random, so it cannot reuse the removed one's label.
  const before = await sessions(fixture)
  await fixture.cli(
    "agents",
    "create",
    "--project",
    "demo",
    "--name",
    exited.id,
    "--prompt",
    "hello",
  )
  const made = await created(fixture, before)
  await go(page, `#/agents/${made.id}`)
  await expect(messageBox(page)).toHaveValue("")
  await expect(composer(page).getByText("Draft saved in this browser")).toHaveCount(0)
})

test("93. Shared draft", async ({ page, start }) => {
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
  await page.getByRole("button", nav("Note")).click()
  const box = page.getByRole("textbox", { name: "Message" })
  await expect(box).toBeEnabled()
  await pickView(agentsPage, "Chat")
  await turnOnComposer(agentsPage)
  await messageBox(agentsPage).fill("typed on Agents")
  await expect(box).toHaveValue("typed on Agents")
  await box.fill("typed on Design")
  await expect(messageBox(agentsPage)).toHaveValue("typed on Design")

  // Send answers sends it as the note, and both boxes are empty after.
  await questions.getByRole("button", { name: /Yes/ }).click()
  await page.getByRole("button", nav("Send answers")).click()
  await expect.poll(() => fixture.cli("agents", "chat", design.id)).toContain("typed on Design")
  await expect(messageBox(agentsPage)).toHaveValue("")
  await page.getByRole("button", nav("Note")).click()
  await expect(box).toHaveValue("")
  await agentsPage.close()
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
