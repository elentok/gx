import { card, expect, nav, test } from "./fixture"
import { goto, sidebarKit } from "./sidebarKit"

// Palette keys, rows, the Jump menu, drafts and the footer badge are pinned in CommandPalette.test.tsx,
// JumpPalette.test.tsx and SidebarFooter.test.tsx; this flow keeps the live count, the phone layout and Show diff.
test("22. Back link count, then the phone layout", async ({ page, start }) => {
  const fx = await start("united")
  const { menuFocused } = sidebarKit(page)
  const back = (n: number) => page.getByRole("button", nav(`Epics · ${n} need you`))
  const palette = page.getByRole("dialog", nav("Commands"))
  const jump = page.getByRole("dialog", nav("Jump to"))

  // The footer badge counts every card that needs you, whichever page is open.
  // The permission card joins only once its held worker asks, so the full count of nine is the signal that the scenario has settled.
  await goto(page, "#/e/demo:running-epic")
  await expect(back(9)).toBeVisible({ timeout: 60_000 })
  await goto(page, "#/e/demo:paused-epic")
  await expect(back(9)).toBeVisible()
  await goto(page, "#/d/demo:design-live")
  await expect(back(9)).toBeVisible()
  await goto(page, "#/e/demo:running-epic")
  await expect(back(9)).toBeVisible()

  // Phone layout on the same settled scenario. 375 px is below the wide layout's 62em breakpoint.
  await goto(page, "#/epics")
  await page.setViewportSize({ width: 375, height: 812 })

  // The Command palette is a full-screen sheet on the phone.
  await page.keyboard.press("ControlOrMeta+p")
  await expect(palette).toBeVisible()
  await expect
    .poll(() => palette.boundingBox())
    .toMatchObject({ x: 0, y: 0, width: 375, height: 812 })
  await page.keyboard.press("Escape")
  await expect(palette).toHaveCount(0)

  // The grid is one column: two cards of a section sit at the same left edge, one under the other.
  const first = await card(page, "paused-epic").boundingBox()
  const second = await card(page, "question-epic").boundingBox()
  expect(second!.x).toBe(first!.x)
  expect(second!.y).toBeGreaterThan(first!.y)

  // The card's time label stays on one line.
  const time = card(page, "paused-epic").getByTestId("time")
  await expect(time).toBeVisible()
  const timeBox = await time.boundingBox()
  const timeLineHeight = await time.evaluate((el) => parseFloat(getComputedStyle(el).lineHeight))
  expect(timeBox!.height).toBeLessThanOrEqual(timeLineHeight * 1.5)

  // The Design page: its Jump sheet fills the phone at 375 px and at 390 px.
  await goto(page, "#/d/demo:design-live")
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible()
  for (const [width, height] of [
    [375, 812],
    [390, 844],
  ]) {
    await page.setViewportSize({ width, height })
    await page.keyboard.press("ControlOrMeta+k")
    await expect(jump).toBeVisible()
    // The phone/wide switch follows a media query, so the box can read as the inset popover until it settles.
    await expect.poll(() => jump.boundingBox()).toMatchObject({ x: 0, y: 0, width, height })
    await page.keyboard.press("Escape")
    await expect(jump).toHaveCount(0)
  }
  await page.setViewportSize({ width: 375, height: 812 })

  // The sidebar slides in over the phone page from the left edge and its footer keeps the Epics link with its count.
  await page.getByRole("button", nav("Show sidebar")).click()
  await expect(back(9)).toBeVisible()
  const sidebar = page.getByRole("complementary", nav("Sidebar"))
  await expect.poll(async () => (await sidebar.boundingBox())?.x).toBe(0)
  expect((await sidebar.boundingBox())!.width).toBeGreaterThan(375 * 0.85)
  await page.getByRole("button", nav("Hide sidebar")).click()
  await expect(back(9)).toBeHidden()

  // On the epic page the buttons sit below the stats line.
  await goto(page, "#/e/demo:awaiting-epic")
  const merge = page.getByRole("button", nav("Merge"))
  await expect(merge).toBeVisible()
  const stats = (await page.getByTestId("stats-line").boundingBox())!
  for (const button of await merge.locator("xpath=..").getByRole("button").all()) {
    const box = (await button.boundingBox())!
    expect(box.y).toBeGreaterThanOrEqual(stats.y + stats.height)
    expect(box.height).toBeGreaterThanOrEqual(44)
  }

  // The count follows the server with no reload.
  await goto(page, "#/e/demo:running-epic")
  await page.getByRole("button", nav("Show sidebar")).first().click()
  await expect(back(9)).toBeVisible()
  await fx.cli("tickets", "set", "demo:paused-epic/01", "--status", "open")
  await expect(back(8)).toBeVisible()
  await page.getByRole("button", nav("Hide sidebar")).click()
  await expect(back(8)).toBeHidden()

  // Show diff lives on other scenarios, so it runs last, back on the wide layout.
  // The palette's "This page" section and the page's action menu list it together, or neither does.
  await page.setViewportSize({ width: 1200, height: 900 })
  const showDiffRow = palette
    .getByRole("group", nav("This page"))
    .getByRole("option", { name: /^Show diff/ })
  // Design, epic and ticket pages keep the button in the page-header-actions group; a chat page has its own header.
  const pageMenu = page
    .getByTestId("page-header-actions")
    .or(page.locator("header"))
    .getByRole("button", nav("More actions"))
    .first()
  const menuTexts = async () => {
    await pageMenu.click()
    await menuFocused()
    const items = await page.getByRole("menuitem").allInnerTexts()
    await page.keyboard.press("Escape")
    await expect(page.getByRole("menu")).toHaveCount(0)
    return items
  }
  const showDiffOn = async (hash: string, present: boolean) => {
    await goto(page, hash)
    // The palette reads the page's loaded detail once, so open the page's own menu first: its button shows with the loaded page.
    const items = await menuTexts()
    await page.keyboard.press("ControlOrMeta+p")
    await expect(palette).toBeVisible()
    await expect(showDiffRow, hash).toHaveCount(present ? 1 : 0)
    await page.keyboard.press("Escape")
    await expect(palette).toHaveCount(0)
    const at = items.findIndex((t) => t.startsWith("Show diff"))
    expect(at >= 0).toBe(present)
    const rename = items.findIndex((t) => t.startsWith("Rename"))
    if (present && rename >= 0) expect(at).toBeLessThan(rename)
  }
  const runShowDiff = async (hash: string, worktree: string) => {
    await goto(page, hash)
    // The palette reads the page's loaded detail once: its first load redraws the row, so wait for the page's menu button first.
    await expect(pageMenu).toBeVisible()
    await page.keyboard.press("ControlOrMeta+p")
    await showDiffRow.click()
    await expect(palette).toHaveCount(0)
    await expect(page).toHaveURL((u) => decodeURIComponent(u.hash).includes(`worktree=${worktree}`))
  }
  const wt = (await start("worktree-diff", {})).worktreeDiff!
  for (const hash of [
    `#/agents/${wt.chat.id}`,
    `#/d/${wt.design.address}`,
    `#/t/${wt.ticket.address}`,
    `#/t/${wt.paused_feature.address}`,
    `#/agents/${wt.ticket.id}`,
    `#/agents/${wt.fix_agent.id}`,
  ])
    await showDiffOn(hash, true)
  for (const hash of [`#/agents/${wt.clone.id}`, `#/t/${wt.unclaimed}`])
    await showDiffOn(hash, false)
  await runShowDiff(`#/agents/${wt.chat.id}`, `chat:${wt.chat.id}`)
  await runShowDiff(`#/d/${wt.design.address}`, `design:${wt.design.address!.split(":")[1]}`)
  await runShowDiff(`#/t/${wt.ticket.address}`, `ticket:${wt.ticket.address}`)
  await runShowDiff(`#/t/${wt.paused_feature.address}`, `ticket:${wt.paused_feature.address}`)

  // An epic with a range and a done ticket open the URL their View diff link has, and the link still works.
  await start("epic-diff", { shape: "merged", reloads: 1 })
  for (const hash of ["#/e/demo:widgets-impl", "#/t/demo:widgets-impl/01"]) {
    await showDiffOn(hash, true)
    const link = page.getByRole("link", { name: "View diff" })
    const href = await link.getAttribute("href")
    await page.keyboard.press("ControlOrMeta+p")
    await showDiffRow.click()
    await expect(palette).toHaveCount(0)
    await expect(page).toHaveURL((u) => u.hash === href)
    await goto(page, hash)
    await link.click()
    await expect(page.getByTestId("diff-header")).toBeVisible()
    await expect(page).toHaveURL((u) => u.hash === href)
  }
  await start("epic-diff", { shape: "running", reloads: 1 })
  await showDiffOn("#/e/demo:quiet-impl", false)
  await expect(page.getByRole("link", { name: "View diff" })).toHaveCount(0)
})
