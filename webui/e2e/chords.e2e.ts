import { chatOf, sessions } from "./agentsKit"
import { chordKit } from "./chordKit"
import { expect, nav, test } from "./fixture"
import { goto } from "./sidebarKit"

// Borderline keep: the facts only a real browser holds are the platform chip from a real `userAgentData`, the box at the
// bottom right, and Esc on a Working chat; the rest of the Chords is ChordHost.test.tsx, ChordBox.test.tsx and chords.test.ts.
// `/rename` typed into the Claude chat needs the fake agent, so that step stays.
test("Chords", async ({ page, start }) => {
  test.setTimeout(120_000)
  const fx = await start("workspaces")
  // Every menu close waits out its animation; the flow checks end states, not motion.
  await page.addStyleTag({
    content:
      "*,*::before,*::after{animation-duration:0s!important;animation-delay:0s!important;transition-duration:0s!important}",
  })
  const sidebar = page.getByRole("complementary", nav("Sidebar"))
  const chatRow = sidebar.locator("a[data-chat]").first()
  const prompt = page.getByRole("form", nav("Composer")).getByRole("textbox")
  await sidebar.getByRole("button", nav("Expand paused-epic")).click()
  const working = sidebar
    .getByRole("link", { name: /^(Fix agent )?paused-epic(?![\w-])/ })
    .locator("xpath=ancestor::li[1]")
    .locator("ul")
    .getByRole("link")
    .filter({ hasText: "Working" })
  await expect(working).toHaveCount(1)

  const { box: chordBox, leader, open: openBox } = chordKit(page)
  // The chip follows the platform: a Mac context reads ⌘E and Meta+E opens the box, any other reads Ctrl+E.
  for (const [platform, chip, key] of [
    ["MacIntel", "⌘E", "Meta+e"],
    ["Linux x86_64", "Ctrl+E", "Control+e"],
  ] as const) {
    const tab = await page.context().newPage()
    // isMac() reads userAgentData.platform before navigator.platform, so set both.
    await tab.addInitScript((p) => {
      Object.defineProperty(navigator, "platform", { get: () => p })
      Object.defineProperty(navigator, "userAgentData", { get: () => ({ platform: p }) })
    }, platform)
    await tab.goto(page.url())
    await expect(tab.getByRole("complementary", nav("Sidebar"))).toBeVisible()
    await expect(async () => {
      await tab.keyboard.press(key)
      await expect(tab.getByRole("menu", nav("Chords"))).toBeVisible({ timeout: 1_000 })
    }).toPass({ timeout: 10_000 })
    await expect(
      tab.getByRole("menu", nav("Chords")).getByText(chip, { exact: true }),
    ).toBeVisible()
    await tab.close()
  }
  // The Leader key opens the box at the bottom right.
  await goto(page, "#/epics")
  await expect(page).toHaveURL(/#\/epics$/)
  await expect(async () => {
    await page.keyboard.press(leader)
    await expect(chordBox).toBeVisible({ timeout: 1_000 })
  }).toPass({ timeout: 10_000 })
  const viewport = page.viewportSize()!
  const chordRect = (await chordBox.boundingBox())!
  expect(chordRect.x + chordRect.width).toBeGreaterThan(viewport.width / 2)
  expect(chordRect.y + chordRect.height).toBeGreaterThan(viewport.height / 2)
  await page.keyboard.press("Escape")
  await expect(chordBox).toHaveCount(0)

  // On a Working chat the box takes the Esc: it closes and no interrupt confirm opens.
  await working.click()
  await expect(page.getByRole("status").filter({ hasText: /^Working/ })).toBeVisible()
  await prompt.click()
  await page.keyboard.press(leader)
  await expect(chordBox).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(chordBox).toHaveCount(0)
  await expect(page.getByRole("alertdialog", nav("Stop the agent?"))).toHaveCount(0)

  // Rename chat types /rename into the Claude chat, which only the fake agent can show.
  await chatRow.click()
  await expect(page).toHaveURL(/#\/agents\/[^/]+$/)
  const chatId = page.url().split("/agents/")[1]!
  await expect
    .poll(async () => (await sessions(fx)).find((s) => s.id === chatId)?.status.state)
    .toBe("idle")
  const conversation = (await chatOf(fx, chatId)).conversation_id
  await openBox()
  // The chat's own chords, then the app group: Star sits after Move to workspace, Focus sidebar is b and Big prompt box is B.
  await expect
    .poll(async () =>
      (await chordBox.getByRole("menuitem").allInnerTexts()).map((t) => t.trim()[0]).slice(0, 13),
    )
    .toEqual(["r", "w", "s", "m", "y", "x", "c", "C", "d", "n", "f", "b", "B"])
  await expect(chordBox.getByRole("menuitem", { name: /^s\s*Star$/ })).toBeVisible()
  await expect(chordBox.getByRole("menuitem", { name: /^b\s*Focus sidebar$/ })).toBeVisible()
  await expect(chordBox.getByRole("menuitem", { name: /^B\s*Big prompt box$/ })).toBeVisible()
  await page.keyboard.press("r")
  const renameDialog = page.getByRole("dialog", { name: "Rename chat" })
  await renameDialog.getByRole("textbox", nav("Title")).fill("chord-renamed")
  await page.keyboard.press("Enter")
  await expect(renameDialog).toHaveCount(0)
  await expect.poll(() => fx.cli("agents", "list")).toContain("chord-renamed")
  await expect.poll(() => fx.input(conversation)).toContain("/rename chord-renamed")
})
