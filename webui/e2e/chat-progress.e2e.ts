import { chordKit } from "./chordKit"
import { expect, test } from "./fixture"
import { go, sessions } from "./agentsKit"

const CHAKRA = "Chakra drawer docs"

test("281. Chat progress and links", async ({ page, start }) => {
  const fixture = await start("chat-progress", { reloads: 1 })
  // The other chats with a list hold a stopped and a finished one.
  const chat = (await sessions(fixture)).find((s) =>
    s.progress?.steps.some((step) => step.state === "current"),
  )!
  await page.setViewportSize({ width: 1280, height: 800 })
  await go(page, `#/agents/${chat.id}`)

  const panel = page.locator('[data-mock-part="panel"]')
  const line = page.locator('[data-mock-part="step-strip"]')
  await expect(panel).toContainText("2 of 4: Add the settings page")

  await fixture.cliEnv(
    { GX_AGENT_SESSION: chat.id },
    ...["agent", "progress", "step", "Check", "--detail", "Running the checks"],
  )
  await expect(panel).toContainText("Running the checks")

  await page.getByRole("button", { name: "Hide progress" }).click()
  await expect(panel).toHaveCount(0)
  await page.reload()
  await expect(line).toContainText("Running the checks")
  await expect(panel).toHaveCount(0)

  await page.setViewportSize({ width: 390, height: 800 })
  await line.click()
  const sheet = page.locator('[data-mock-part="steps-sheet"]')
  await expect(sheet).toContainText("Running the checks")
  await sheet.getByRole("button", { name: "Close", exact: true }).click()
  await expect(sheet).toHaveCount(0)

  await page.setViewportSize({ width: 1280, height: 800 })
  await line.click()
  await expect(panel.getByRole("link", { name: CHAKRA })).toHaveCount(0)

  const { box, open } = chordKit(page)
  await open(box.getByRole("menuitem", { name: /^u\s*Links$/ }))
  await page.keyboard.press("u")
  await page.getByRole("button", { name: `Star ${CHAKRA}`, exact: true }).click()
  await expect(panel.getByRole("link", { name: CHAKRA })).toBeVisible()
  await page.keyboard.press("Escape")

  await panel.getByRole("button", { name: "Remove progress" }).click()
  await page
    .getByRole("alertdialog", { name: "Remove progress?" })
    .getByRole("button", { name: /^Remove/ })
    .click()
  await expect(panel).toHaveCount(0)
  await expect(line).toHaveCount(0)
})
