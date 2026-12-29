import { expect, nav, test } from "./fixture"
import { goto, sidebarKit, STEP_ROWS, stillMotion } from "./sidebarKit"

// Old single-sort names, as the view flags that give the same sidebar.
const VIEW_FLAGS: Record<string, string[]> = {
  "needs-you": ["--needs-you=true", "--starred=false", "--group", "none", "--sort", "name"],
  name: ["--needs-you=false", "--starred=false", "--group", "none", "--sort", "name"],
  activity: ["--needs-you=false", "--starred=false", "--group", "none", "--sort", "activity"],
  project: ["--needs-you=false", "--starred=false", "--group", "project", "--sort", "name"],
  status: ["--needs-you=false", "--starred=false", "--group", "status", "--sort", "name"],
}
const setView = (fx: { cli: (...args: string[]) => Promise<string> }, name: string) =>
  fx.cli("server", "workspaces", "view", "Default workspace", ...VIEW_FLAGS[name]!)

// Managing workspaces over the `workspaces` scenario: the Manage dialog, CLI changes and the gear menu's Sort & group; split
// from the Workspaces flow so each stays inside its time limit.
test("Workspaces manage", async ({ page, start }) => {
  test.setTimeout(120_000)
  const fx = await start("workspaces")
  await stillMotion(page)
  const { sidebar, row, switcher, menuFocused, closeMenus, pick, openSubmenu } = sidebarKit(page)

  // The starting state: the seeded draft in "gx bugs", a held epic in Default and a held Design in "gx bugs".
  const draftLine = (await fx.cli("designs", "drafts", "list"))
    .split("\n")
    .find((l) => l.includes("ws-draft"))!
  const draftKey = `draft/${draftLine.split("\t")[0]!.trim()}`
  await fx.cli("server", "workspaces", "move", draftKey, "gx bugs")
  await fx.cli("server", "hold", "demo:ready-epic")
  await fx.cli("server", "hold", "demo:ws-design", "--yes")
  await goto(page, "#/epics")
  await expect(page.getByRole("button", nav("Workspace: Default workspace"))).toBeVisible()
  const onHold = sidebar.getByRole("button", { name: /^On hold \(\d+\)$/ })
  await expect(onHold).toHaveText("On hold (1)")
  await expect(row("ws-draft")).toHaveCount(0)

  // Manage workspaces: order, rename, reorder, delete naming its members; Default has no controls.
  const manage = page.getByRole("dialog", nav("Manage workspaces"))
  const names = manage.getByRole("textbox", nav("Title"))
  const openManage = async () => {
    await switcher.click()
    await page.getByRole("menuitem", nav("Manage workspaces")).click()
  }
  await openManage()
  await expect(names).toHaveCount(2)
  await expect(names.nth(0)).toHaveValue("gx bugs")
  await expect(names.nth(1)).toHaveValue("research")
  await expect(manage.getByRole("button", { name: /^(Rename|Delete) Default/ })).toHaveCount(0)
  await expect(manage.getByRole("button", nav("Move Default workspace up"))).toBeDisabled()
  await names.nth(1).fill("labs")
  await names.nth(1).press("Enter")
  await expect(names.nth(1)).toHaveValue("labs")
  await manage.getByRole("button", nav("Move labs up")).click()
  await expect(names.nth(0)).toHaveValue("labs")
  await expect(names.nth(1)).toHaveValue("gx bugs")
  await manage.getByRole("button", nav("Delete gx bugs")).click()
  const deleting = page.getByRole("dialog", nav("Delete gx bugs"))
  await expect(deleting).toContainText(/Its \d+ items? go(es)? back to the Default workspace/)
  await expect(deleting).toContainText('including the draft "ws-draft"')
  await deleting.getByRole("button", nav("Keep")).click()
  await expect(names).toHaveCount(2)
  await expect(row("ws-draft")).toHaveCount(0)
  await manage.getByRole("button", nav("Delete gx bugs")).click()
  await deleting.getByRole("button", nav("Delete")).click()
  await expect(names).toHaveCount(1)
  await manage.getByRole("button", nav("Close")).click()
  // The deleted workspace's draft is in Default afterwards.
  await expect(row("ws-draft")).toBeVisible()

  // CLI changes show in the open page without a reload; deleting the active workspace drops to Default.
  await pick("labs")
  await fx.cli("server", "workspaces", "rename", "labs", "studies")
  // The renamed workspace is a new name to the page: the old one vanished, so the active one is Default.
  await expect(page.getByRole("button", nav("Workspace: Default workspace"))).toBeVisible()
  await pick("studies")
  await fx.cli("server", "workspaces", "create", "scratch")
  await fx.cli("server", "workspaces", "reorder", "scratch", "Default workspace", "studies")
  await switcher.click()
  const items = page
    .getByRole("menuitem")
    .filter({ hasText: /^(scratch|Default workspace|studies)/ })
  await expect(items.nth(0)).toHaveText(/^scratch/)
  await expect(items.nth(2)).toHaveText(/^studies/)
  await closeMenus()
  await fx.cli("server", "workspaces", "delete", "studies")
  await expect(page.getByRole("button", nav("Workspace: Default workspace"))).toBeVisible()

  // The gear menu holds AFK, Vi mode, Bionic reading, Sort & group, Restart server, More settings, Cleanup and Tips; Sort & group is per workspace and follows the CLI.
  const gear = page.getByRole("button", nav("Menu"))
  const gearItems = page.getByRole("menu").locator('[role^="menuitem"]')
  await gear.click()
  await expect(gearItems).toHaveText([
    /^AFK$/,
    /^Vi mode$/,
    /^Bionic reading$/,
    /^Sort & group · Default workspace/,
    /^Restart server$/,
    /^More settings\.\.\.$/,
    /^Cleanup/,
    /^Tips$/,
    /^Force refresh$/,
    /^gx \S+$/,
  ])
  const sortOptions = page.getByRole("menuitemradio")
  const switches = page.getByRole("menuitemcheckbox").filter({ hasText: /^(Needs you|Starred)$/ })
  const openSort = async (workspace: string) => {
    await closeMenus()
    await gear.click()
    await menuFocused()
    await openSubmenu(
      page.getByRole("menuitem", { name: new RegExp(`^Sort & group · ${workspace}`) }),
      sortOptions.first(),
    )
  }
  await openSort("Default workspace")
  await expect(page.getByRole("menu").last()).toContainText("On top")
  await expect(page.getByRole("menu").last()).toContainText("Group by")
  await expect(page.getByRole("menu").last()).not.toContainText("Needs you first")
  await expect(switches).toHaveText(["Needs you", "Starred"])
  await expect(switches.nth(0)).toHaveAttribute("aria-checked", "true")
  await expect(switches.nth(1)).toHaveAttribute("aria-checked", "false")
  await expect(sortOptions).toHaveText([
    "Project",
    "Status",
    "No grouping",
    "Name",
    "Last activity",
  ])
  await expect(sortOptions.nth(2)).toHaveAttribute("aria-checked", "true")
  await expect(sortOptions.nth(3)).toHaveAttribute("aria-checked", "true")
  await sortOptions.nth(4).click()
  await expect
    .poll(() => fx.cli("server", "workspaces", "view", "Default workspace"))
    .toBe("needs-you=on starred=off group=none sort=activity\n")
  await openSort("Default workspace")
  await switches.nth(1).click()
  await expect
    .poll(() => fx.cli("server", "workspaces", "view", "Default workspace"))
    .toBe("needs-you=on starred=on group=none sort=activity\n")
  await setView(fx, "name")
  await openSort("Default workspace")
  await expect(switches.nth(0)).toHaveAttribute("aria-checked", "false")
  await expect(switches.nth(1)).toHaveAttribute("aria-checked", "false")
  await expect(sortOptions.nth(3)).toHaveAttribute("aria-checked", "true")
  await closeMenus()
  await setView(fx, "needs-you")

  // By status the draft sits in group "Draft", by project in its project's group.
  const groupOf = (title: string) =>
    row(title).locator("xpath=ancestor::li[1]/preceding-sibling::li[@data-part='group-header'][1]")
  await setView(fx, "status")
  await expect(groupOf("ws-draft")).toHaveText("Draft")
  await setView(fx, "project")
  await expect(groupOf("ws-draft")).toHaveText("demo")
  await setView(fx, "needs-you")

  // Rows reorder live and keyboard focus stays on the same row: the last row, which moves furthest when the order flips.
  const navRows = sidebar.locator("a[data-nav]")
  const last = navRows.last()
  await last.focus()
  const lastName = (await last.getAttribute("href"))!
  const focusedRow = sidebar.locator("a[data-nav]:focus")
  for (const order of ["name", "activity", "needs-you"]) {
    await setView(fx, order)
    await expect(focusedRow).toHaveAttribute("href", lastName)
  }

  // Under "By last activity", Alt+1 opens the first row of the sorted list.
  await setView(fx, "activity")
  await goto(page, "#/epics")
  const sortedFirst = (await sidebar.locator(STEP_ROWS).first().getAttribute("href"))!.slice(1)
  await page.keyboard.press("Alt+1")
  await expect.poll(() => new URL(page.url()).hash.slice(1)).toBe(sortedFirst)
  await setView(fx, "needs-you")
  await goto(page, "#/epics")

  // A row menu opens from the keyboard: press "." on the focused row, arrow to an item, Enter.
  const heldBefore = Number(/\d+/.exec((await onHold.textContent())!)![0])
  const held = onHold.locator("xpath=following::a[1]")
  if ((await onHold.getAttribute("aria-expanded")) === "false") await onHold.click()
  await held.focus()
  // The menu button is not a Tab stop (item 80); "." opens the focused row's menu.
  await expect(held.locator("xpath=..").getByRole("button", nav("More actions"))).toHaveAttribute(
    "tabindex",
    "-1",
  )
  await page.keyboard.press(".")
  await menuFocused()
  // "." opens the menu with nothing highlighted. The held row is a Design: View map, Show diff, the Move submenu, then
  // Star, Take off hold.
  for (let i = 0; i < 5; i++) await page.keyboard.press("ArrowDown")
  await expect(page.getByRole("menuitem", nav("Take off hold"))).toHaveAttribute(
    "data-highlighted",
    "",
  )
  await page.keyboard.press("Enter")
  await expect(page.getByRole("menu")).toHaveCount(0)
  await expect(onHold).toHaveText(`On hold (${heldBefore - 1})`)
  await pick("scratch")
  await openSort("scratch")
  await expect(switches.nth(0)).toHaveAttribute("aria-checked", "true")
  await expect(sortOptions.nth(2)).toHaveAttribute("aria-checked", "true")
  await expect(sortOptions.nth(3)).toHaveAttribute("aria-checked", "true")
  await closeMenus()
  await pick("Default workspace")
  await gear.click()
  await page.getByRole("menuitem", nav("More settings...")).click()
  // The wide shell replaces /settings with its first section, so the URL is either.
  await expect(page).toHaveURL(/#\/settings(\/s\/[\w-]+)?$/)
  await goto(page, "#/epics")
})
