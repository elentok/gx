import { epicsButton, expect, nav, test } from "./fixture"

// Select mode's rendering and keys are vitest's (SidebarSelect, EpicsPage and ArchivePage tests); this flow covers
// what needs the server and real layout: Move, Hold, Stop and the Archive confirm through the bar, a CLI archive
// leaving the selection, the footer width, and the bar's fit at phone widths. The Archive page's list, detail and
// menus are ArchivePage.test.tsx, ArchiveDetail.test.tsx and TestEpicDetail_ArchivedListOrdersNewestFirstAndJoinsAPair.
test("Bulk actions", async ({ page, start }) => {
  test.setTimeout(120_000)
  const fx = await start("bulk-actions")
  await page.addStyleTag({
    content:
      "*,*::before,*::after{animation-duration:0s!important;animation-delay:0s!important;transition-duration:0s!important}",
  })
  const sidebar = page.getByRole("complementary", nav("Sidebar"))
  const box = (name: string) => sidebar.getByRole("checkbox", nav(`Select ${name}`))
  const bar = page.locator('[data-part="select-bar"]')
  // The count and Done sit in the sidebar header; the bar below holds only the action buttons and is empty at 0 selected.
  const count = sidebar.getByTestId("select-count")
  const done = sidebar.getByRole("button", nav("Done"))
  const barButton = (name: string) => bar.getByRole("button", { name: new RegExp(`^${name}\\b`) })
  // The shared confirm: one popover on the clicked bar button, titled with the action and its count.
  const popover = page.getByRole("alertdialog")
  const popoverButton = (name: string) =>
    popover.getByRole("button", { name: new RegExp(`^${name}`) })

  const enter = async () => {
    await sidebar.getByRole("button", nav("Select")).click()
    await expect(count).toBeVisible()
  }

  // Entry 1: the header's Select opens the checkbox column and the bar.
  await expect(box("bulk-merged")).toHaveCount(0)
  await enter()
  await expect(count).toHaveText("0 selected")
  await expect(box("bulk-merged")).toBeVisible()

  // Entry 11: Move opens the workspace menu above the bar and moves the fitting rows.
  await box("bulk-done").check()
  await box("bulk-unmerged").check()
  // Story 37: the non-empty draft moves with the Designs.
  await box("bulk-draft").check()
  await expect(count).toHaveText("3 selected")
  await barButton("Move").click()
  const menu = page.getByRole("menu")
  await expect(menu).toBeVisible()
  // The menu opens upward from the Move button, so it never covers the bar's own buttons.
  const moveTop = (await barButton("Move").boundingBox())!.y
  const menuBox = (await menu.boundingBox())!
  expect(menuBox.y + menuBox.height).toBeLessThanOrEqual(moveTop)
  await menu.getByRole("menuitem", { name: /^bulk/ }).click()
  // The moved rows leave the Default workspace's list.
  await expect(sidebar.getByRole("link", nav("bulk-done Ready to queue"))).toHaveCount(0)
  await expect(sidebar.getByRole("link", { name: /bulk-draft/ })).toHaveCount(0)
  // The mode ends by itself when nothing is selected any more, without clicking Done.
  await expect(bar).toHaveCount(0)
  await expect(sidebar.getByRole("button", nav("Select"))).toBeVisible()
  // The CLI shows the Designs in the target workspace, and the draft is still a draft.
  const movedTo = JSON.parse(
    await fx.cli("server", "workspaces", "list", "--json"),
  ).workspaces.find((w: { name: string }) => w.name === "bulk").members as number
  expect(movedTo).toBe(4)
  expect(await fx.cli("designs", "drafts", "list", "--json")).toContain("bulk-draft")
  // The CLI verb takes many rows too.
  const moved = await fx.cli(
    "server",
    "workspaces",
    "move",
    "demo:bulk-done-impl",
    "demo:bulk-unmerged",
    "bulk",
    "--json",
  )
  expect(JSON.parse(moved).results).toHaveLength(2)

  // Entry 12: Hold on a live Design asks and lists its Sessions; on an epic it asks nothing.
  await enter()
  await box("bulk-early").check()
  await barButton("Hold").click()
  await expect(popover).toContainText("Holding ends these live sessions")
  await expect(popover.getByRole("listitem")).toHaveText(["bulk-early"])
  await popoverButton("Cancel").click()
  await expect(popover).toHaveCount(0)
  await expect(count).toHaveText("1 selected")
  await box("bulk-early").uncheck()
  await box("bulk-clash").check()
  // Story 38: a draft in the selection is skipped and listed, the epic is held.
  await box("Untitled design").check()
  await barButton("Hold").click()
  await expect(popover).toHaveCount(0)
  await expect(page.getByText("Not run on some rows")).toBeVisible()
  await expect(page.getByText("Untitled design: can't be held")).toBeVisible()
  // The held row stays selected, in the collapsed On hold section, so the mode stays on until Done.
  await expect(bar).toBeVisible()
  await expect(count).toHaveText("2 selected")
  await expect(box("bulk-clash")).toHaveCount(0)
  await done.click()
  await expect(bar).toHaveCount(0)

  // Entry 14: Stop confirms once and lists the rows; the Exited agent is skipped as not live.
  await sidebar.getByRole("button", nav("Expand bulk-paused")).click()
  await expect(sidebar.getByRole("link", { name: /^Fix agent / })).toBeVisible()
  await enter()
  await sidebar.getByRole("checkbox", { name: /^Select fix-/ }).check()
  await box("Claude Code").check()
  await box("Untitled design").check()
  // The live Design has one live session, so Stop fits it. A Design with two live sessions is skipped
  // as "2 live sessions"; no seeded Design has two, so selectModel.test.ts covers that case.
  await box("bulk-early").check()
  const stop = barButton("Stop")
  await expect(stop).toHaveText("Stop 2 of 4")
  await stop.click()
  await expect(popover.getByRole("listitem")).toHaveCount(2)
  await expect(popover).toContainText("bulk-early")
  await expect(popover).not.toContainText("Claude Code")
  await expect(popover).not.toContainText("Untitled design")
  // The popover opens above the bar, on the button that was clicked.
  const stopBox = (await stop.boundingBox())!
  const popBox = (await popover.boundingBox())!
  expect(popBox.y + popBox.height).toBeLessThanOrEqual(stopBox.y)
  await popoverButton("Stop 2").click()
  await expect(popover).toHaveCount(0)
  // The Hold step's toast can still be showing.
  await expect(page.getByText("Not run on some rows").first()).toBeVisible()
  await expect(page.getByText(/Claude Code.*not live/)).toBeVisible()
  await expect(page.getByText(/Untitled design: not an agent/)).toBeVisible()
  // All four rows stay in the list (the stopped ones as Exited), so all stay selected.
  await expect(count).toHaveText("4 selected")
  await done.click()
  await expect(bar).toHaveCount(0)

  // Entry 17: the Archive confirm lists the rows, the live Sessions and one warning per epic not on trunk.
  // The scenario has no live Session on an epic that fits, so the Sessions line is covered by the rig and vitest.
  await enter()
  await box("bulk-merged").check()
  await box("bulk-done-solo").check()
  await box("bulk-early").check()
  await box("Untitled design").check()
  await barButton("Archive").click()
  const archive = popover
  // The live Design is not finished and the draft is no epic, so the bar leaves both out of the popover.
  await expect(archive).toContainText("Archive 2 epics?")
  await expect(archive).not.toContainText("Untitled design")
  // The skipped toast appears only after the confirm, which would archive epics that entry 22 needs.
  // src/shell/SidebarBulkArchive.test.tsx covers it.
  for (const name of ["bulk-merged", "bulk-done-solo"])
    await expect(archive.getByRole("listitem").filter({ hasText: name })).toHaveCount(1)
  await expect(archive.getByRole("listitem")).toHaveCount(2)
  await expect(archive.getByText(/Not merged to trunk/)).toHaveCount(1)
  await expect(archive.getByText(/^⚠ Not merged to trunk: bulk-done-solo\./)).toBeVisible()
  await popoverButton("Cancel").click()
  await expect(archive).toHaveCount(0)

  // Entry 22: an epic archived through the CLI leaves the selection.
  await expect(count).toHaveText("4 selected")
  const archived = await fx.cli("server", "epics", "archive", "demo:bulk-merged", "--json")
  expect(JSON.parse(archived).results).toHaveLength(1)
  await expect(count).toHaveText("3 selected")
  await expect(box("bulk-merged")).toHaveCount(0)
  await done.click()
  await expect(bar).toHaveCount(0)

  // Stories 20 and 58: a chat in the selection brings the Remove popover, listing both rows; Cancel leaves them.
  // An empty draft alone is removed with no confirm.
  const draftCount = async () =>
    JSON.parse(await fx.cli("designs", "drafts", "list", "--json")).drafts.length as number
  expect(await draftCount()).toBe(2)
  await enter()
  await box("Untitled design").check()
  await box("Claude Code").check()
  await barButton("Remove").click()
  await expect(popover.getByRole("listitem")).toHaveText(["Untitled design", "Claude Code"])
  await popoverButton("Cancel").click()
  await expect(popover).toHaveCount(0)
  expect(await draftCount()).toBe(2)
  await box("Claude Code").uncheck()
  await barButton("Remove").click()
  await expect(sidebar.getByRole("link", { name: /Untitled design/ })).toHaveCount(0)
  await expect(popover).toHaveCount(0)
  expect(await draftCount()).toBe(1)
  await expect(bar).toHaveCount(0)
  await enter()
  await box("Claude Code").check()
  await barButton("Remove").click()
  await expect(popover).toContainText("Claude Code")
  await popoverButton("Remove 1").click()
  await expect(popover).toHaveCount(0)
  await expect(sidebar.getByRole("link", { name: /Claude Code/ })).toHaveCount(0)
  expect(await fx.cli("agents", "list")).not.toContain("Claude Code")
  await expect(bar).toHaveCount(0)

  // Entry 26: the footer keeps its width while the Epics menu is open.
  const footer = page.locator('[data-part="sidebar-footer"]')
  const width = async () => (await footer.boundingBox())!.width
  const before = await width()
  await epicsButton(page).click()
  await expect(page.getByRole("menuitem", { name: /^Archive/ })).toBeVisible()
  expect(await width()).toBe(before)
  await page.keyboard.press("Escape")

  // Entry 57: at 744 px and 390 px the checkboxes and the bar work and nothing scrolls sideways, on both pages.
  const pageSelect = page.getByTestId("page-header-actions").getByRole("button", nav("Select"))
  const sideways = () =>
    page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
  for (const width of [744, 390]) {
    await page.setViewportSize({ width, height: 844 })
    for (const hash of ["#/archive", "#/epics"]) {
      await page.evaluate((h) => (location.hash = h), hash)
      await expect(
        page.getByRole("heading", nav(hash === "#/archive" ? "Archive" : "Epics")),
      ).toBeVisible()
      await pageSelect.click()
      await expect(bar).toBeVisible()
      await page
        .getByRole("checkbox", { name: /^Select / })
        .first()
        .check()
      await expect(bar.getByTestId("select-count")).toHaveText("1 selected")
      await expect(bar).toBeInViewport()
      expect(await sideways(), `${hash} at ${width}`).toBe(false)
      await bar.getByRole("button", nav("Done")).click()
      await expect(bar).toHaveCount(0)
    }
    // The sidebar's own bar and checkboxes, in the slide-over.
    await page.evaluate(() => (location.hash = "#/epics"))
    await page.getByRole("button", nav("Show sidebar")).click()
    await enter()
    await box("bulk-done-solo").check()
    await expect(count).toHaveText("1 selected")
    await expect(bar).toBeInViewport()
    expect(await sideways(), `sidebar at ${width}`).toBe(false)
    await done.click()
    await expect(bar).toHaveCount(0)
  }
})
