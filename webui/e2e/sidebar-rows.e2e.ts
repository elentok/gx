import type { Locator } from "@playwright/test"
import { card, expect, nav, test, touch } from "./fixture"
import {
  frameButton,
  goto,
  sidebarKit,
  STEP_ROWS,
  stillMotion,
  watchOutsideSidebar,
} from "./sidebarKit"

// Old single-sort names, as the view flags that give the same sidebar.
const VIEW_FLAGS: Record<string, string[]> = {
  "needs-you": ["--needs-you=true", "--starred=false", "--group", "none", "--sort", "name"],
  name: ["--needs-you=false", "--starred=false", "--group", "none", "--sort", "name"],
  activity: ["--needs-you=false", "--starred=false", "--group", "none", "--sort", "activity"],
  project: ["--needs-you=false", "--starred=false", "--group", "project", "--sort", "name"],
  status: ["--needs-you=false", "--starred=false", "--group", "status", "--sort", "name"],
}

// The sidebar rows over the `workspaces` scenario: focus ring, expand and collapse, Alt numbers, keyboard moves and tree
// rows; split from the Workspaces flow so each stays inside its time limit.
test("Sidebar rows", async ({ page, start }) => {
  test.setTimeout(120_000)
  const fx = await start("workspaces")
  await stillMotion(page)
  const { sidebar, row, itemOf, nestedLinks, switcher, menuFocused, closeMenus, pick, rowMenu } =
    sidebarKit(page)

  // One global ring for keyboard focus: inset on a sidebar row, gap plus blue ring elsewhere, never after a click.
  const blue = "rgb(108, 180, 255)"
  const ring = new RegExp(`${blue.replace(/[()]/g, "\\$&")} 0px 0px 0px 4px`)
  await row("ready-epic").focus()
  // The ring sits on the row's frame, the link's parent, so it covers the whole row.
  await expect(row("ready-epic").locator("xpath=..")).toHaveCSS(
    "box-shadow",
    new RegExp(`${blue.replace(/[()]/g, "\\$&")} 0px 0px 0px 2px inset`),
  )
  const iconButton = card(page, "ready-epic").getByRole("button", nav("More actions"))
  await iconButton.focus()
  await expect(iconButton).toHaveCSS("box-shadow", ring)
  const epicCard = card(page, "ready-epic")
  await epicCard.getByRole("link", nav("ready-epic")).focus()
  await expect(epicCard.getByRole("link", nav("ready-epic"))).toHaveCSS("box-shadow", ring)
  await switcher.focus()
  await expect(switcher).toHaveCSS(
    "box-shadow",
    new RegExp(`${blue.replace(/[()]/g, "\\$&")} 0px 0px 0px 2px inset`),
  )
  await page.keyboard.press("Enter")
  await menuFocused()
  await expect(page.getByRole("menuitem").first()).toHaveCSS("box-shadow", ring)
  // The menu box keeps its own drop shadow while it holds focus, never the blue ring.
  const menuShadow = page.getByRole("menu").locator("visible=true").first()
  await expect(menuShadow).toHaveCSS("box-shadow", /0px 8px 16px/)
  await expect(menuShadow).not.toHaveCSS("box-shadow", new RegExp(blue.replace(/[()]/g, "\\$&")))
  await closeMenus()
  // A mouse open and hover: the highlighted item has no ring, and the menu keeps its shadow.
  await switcher.click()
  await menuFocused()
  const hovered = page.getByRole("menuitem").first()
  await hovered.hover()
  await expect(hovered).toHaveAttribute("data-highlighted", "")
  await expect(hovered).toHaveCSS("box-shadow", "none")
  await expect(menuShadow).toHaveCSS("box-shadow", /0px 8px 16px/)
  await closeMenus()
  await pick("Default workspace")
  await expect(switcher).toHaveCSS("box-shadow", "none")
  await expect(switcher).toBeFocused()
  await page.keyboard.press("Tab")
  await expect(page.locator(":focus")).toHaveCSS(
    "box-shadow",
    /rgb\(108, 180, 255\) 0px 0px 0px (2px inset|4px)/,
  )

  // Clicking an epic row only navigates; the chevron expands and collapses its agents, and a page visit leaves the row as left.
  // Counted inside the epic's own item, so a row still loading elsewhere cannot skew the count.
  const links = itemOf("inv-epic").getByRole("link")
  const expand = sidebar.getByRole("button", nav("Expand inv-epic"))
  await expect(expand).toHaveAttribute("aria-expanded", "false")
  await expect(links).toHaveCount(1)
  await row("inv-epic").click()
  await expect(page).toHaveURL(/#\/e\/demo:inv-epic$/)
  await expect(expand).toHaveAttribute("aria-expanded", "false")
  await expect(links).toHaveCount(1)
  await expand.click()
  await expect(sidebar.getByRole("button", nav("Collapse inv-epic"))).toHaveAttribute(
    "aria-expanded",
    "true",
  )
  await expect(links).toHaveCount(2)
  await goto(page, "#/epics")
  await expect(links).toHaveCount(2)
  await sidebar.getByRole("button", nav("Collapse inv-epic")).click()
  await expect(links).toHaveCount(1)
  await goto(page, "#/e/demo:inv-epic")
  await expect(links).toHaveCount(1)
  await goto(page, "#/epics")

  // Rows show their numbers while Alt is held, and Alt+1 opens the first one.
  // Numbers take the menu-button slot; nothing else changes: no /v1 request, no DOM change outside the sidebar.
  const numbers = sidebar.getByTestId("row-number")
  const status = row("ready-epic")
    .locator(":scope > span")
    .first()
    .locator(":scope > span")
    .nth(1)
    .locator(":scope > span")
    .first()
  await expect(numbers).toHaveCount(0)
  const wordsBefore = await status.textContent()
  // The Epics page's own loads (epics, checks) land after the goto above; watch only once its cards are drawn.
  await expect(card(page, "ready-epic")).toBeVisible()
  const changedOutside = await watchOutsideSidebar(page)
  const requests: string[] = []
  page.on(
    "request",
    (r) => void (new URL(r.url()).pathname.startsWith("/v1/") && requests.push(r.url())),
  )
  await page.keyboard.down("Alt")
  await expect(numbers.first()).toHaveText("1")
  await expect(status).toHaveText(wordsBefore!)
  await page.keyboard.up("Alt")
  await expect(numbers).toHaveCount(0)
  expect(requests).toEqual([])
  expect(await changedOutside()).toEqual([])
  // A focused text field makes Alt do nothing.
  await page.evaluate(() => {
    const i = document.createElement("input")
    i.id = "alt-probe"
    document.body.appendChild(i)
    i.focus()
  })
  await page.keyboard.down("Alt")
  await expect(numbers).toHaveCount(0)
  await page.keyboard.up("Alt")
  await page.evaluate(() => document.getElementById("alt-probe")?.remove())
  const firstHref = (await sidebar.locator(STEP_ROWS).first().getAttribute("href"))!.slice(1)
  await page.keyboard.press("Alt+1")
  await expect.poll(() => new URL(page.url()).hash.slice(1)).toBe(firstHref)
  await goto(page, "#/epics")

  // Cmd/Ctrl+B hides the sidebar and brings it back with focus on a row; j/k, l/h and Enter move, expand and open.
  // The roving stop is the last row focused: the earlier row click left it on inv-epic, so put it back on the first.
  const navs = sidebar.locator("[data-nav]")
  await navs.first().focus()
  await page.locator("body").click({ position: { x: 600, y: 600 } })
  await page.keyboard.press("ControlOrMeta+b")
  await expect(sidebar).toBeHidden()
  await page.keyboard.press("ControlOrMeta+b")
  await expect(sidebar).toBeVisible()
  await expect(navs.first()).toBeFocused()
  await page.keyboard.press("j")
  await expect(navs.nth(1)).toBeFocused()
  await page.keyboard.press("ArrowUp")
  await expect(navs.first()).toBeFocused()
  await page.keyboard.press("k")
  await expect(navs.first()).toBeFocused()
  await row("inv-epic").focus()
  await page.keyboard.press("l")
  await expect(sidebar.getByRole("button", nav("Collapse inv-epic"))).toHaveAttribute(
    "aria-expanded",
    "true",
  )
  await page.keyboard.press("h")
  await expect(sidebar.getByRole("button", nav("Expand inv-epic"))).toHaveAttribute(
    "aria-expanded",
    "false",
  )
  await page.keyboard.press("Enter")
  await expect(page).toHaveURL(/#\/e\/demo:inv-epic$/)
  await goto(page, "#/epics")

  // Enter on a chat row focuses its prompt; a click opens the chat and leaves the prompt alone.
  const chatRow = sidebar.locator("a[data-chat]").first()
  const prompt = page.getByRole("form", nav("Composer")).getByRole("textbox")
  await chatRow.focus()
  await page.keyboard.press("Enter")
  await expect(page).toHaveURL(/#\/agents\//)
  await expect(prompt).toBeFocused()
  await goto(page, "#/epics")
  await chatRow.click()
  await expect(prompt).toBeVisible()
  await expect(prompt).not.toBeFocused()
  await goto(page, "#/epics")

  // Tree rows: a nested agent row sits on its parent's columns, has its own "..." menu (Copy ID only for a Queue agent), and the button follows its own row's hover and focus.
  const x = async (l: Locator) => {
    await expect(l).toBeVisible()
    return (await l.boundingBox())!.x
  }
  const right = async (l: Locator) => {
    await expect(l).toBeVisible()
    const box = (await l.boundingBox())!
    return box.x + box.width
  }
  const titleOf = (link: Locator) => link.locator(":scope > span").first()
  const wordsOf = (link: Locator) => link.locator("span").last()
  const epicStatus = (link: Locator) =>
    link
      .locator(":scope > span")
      .first()
      .locator(":scope > span")
      .nth(1)
      .locator(":scope > span")
      .first()
  // The button hides through an ancestor's opacity (shown on hover, focus or without hover), so multiply up to the row.
  const shown = (button: Locator) =>
    button.evaluate((el) => {
      let o = 1
      for (let n: Element | null = el; n && n.tagName !== "LI"; n = n.parentElement)
        o *= Number(getComputedStyle(n).opacity)
      return o
    })
  expect(await x(titleOf(chatRow))).toBe(await x(titleOf(row("ready-epic"))))
  await sidebar.getByRole("button", nav("Expand paused-epic")).click()
  await sidebar.getByRole("button", nav("Expand inv-epic")).click()
  const working = nestedLinks("paused-epic").filter({ hasText: "Working" })
  const queueAgent = nestedLinks("inv-epic")
  await expect(working).toHaveCount(1)
  await expect(queueAgent).toHaveCount(1)
  await expect(queueAgent.locator("[data-testid=icon-slot] svg")).toHaveCount(0)
  await expect(working.locator("[data-testid=icon-slot] svg")).toHaveCount(1)
  const parentMenu = frameButton(row("paused-epic"))
  // The guide line runs in the parent's icon column, 3px left of its centre so it clears a Fix agent's wrench.
  const centre = async (l: Locator) => {
    await expect(l).toBeVisible()
    const box = (await l.boundingBox())!
    return box.x + box.width / 2
  }
  const guide = itemOf("paused-epic").locator("[data-testid=nested-guide]").first()
  expect(
    Math.abs(
      (await centre(guide)) +
        3 -
        (await centre(row("paused-epic").locator("[data-testid=icon-slot]"))),
    ),
  ).toBeLessThanOrEqual(0.5)
  expect(await x(titleOf(working))).toBe(await x(titleOf(row("paused-epic"))))
  // An epic's status sits on line 2 under its title; a nested agent keeps its status at the right edge of its link.
  expect(await x(epicStatus(row("paused-epic")))).toBe(await x(titleOf(row("paused-epic"))))
  const workingLink = (await working.boundingBox())!
  expect(workingLink.x + workingLink.width - (await right(wordsOf(working)))).toBeLessThanOrEqual(
    16,
  )
  expect(await right(wordsOf(working))).toBeGreaterThan((await x(titleOf(working))) + 40)
  expect(await x(frameButton(working))).toBe(await x(parentMenu))
  // The Queue agent has a button too, in the same column, and its menu is Copy ID only.
  await expect(frameButton(queueAgent)).toHaveCount(1)
  expect(await right(frameButton(queueAgent))).toBe(await right(parentMenu))
  await frameButton(queueAgent).click()
  await expect(page.getByRole("menuitem")).toHaveText([/^Show diff/, /^Copy ID/])
  await menuFocused()
  await page.keyboard.press("Escape")
  await expect(page.getByRole("menu")).toHaveCount(0)
  await expect(frameButton(queueAgent)).toBeFocused()
  // At 1280px the button shows on its own row only; Tab onto it shows it; without hover every row shows its button.
  const size = page.viewportSize()!
  await page.setViewportSize({ width: 1280, height: size.height })
  await working.hover()
  await expect.poll(() => shown(frameButton(working))).toBe(1)
  await expect.poll(() => shown(parentMenu)).toBe(0)
  await page.mouse.move(700, 5)
  await expect.poll(() => shown(frameButton(working))).toBe(0)
  await working.focus()
  await page.keyboard.press("Tab")
  await expect(frameButton(working)).toBeFocused()
  await expect.poll(() => shown(frameButton(working))).toBe(1)
  await expect.poll(() => shown(parentMenu)).toBe(0)
  await page.setViewportSize(size)
  // A touch context has no hover: the same sidebar shows every row's button, nested included.
  const phone = await page
    .context()
    .browser()!
    .newContext({
      ...touch,
      viewport: { width: 1280, height: size.height },
      storageState: await page.context().storageState(),
    })
  const tablet = await phone.newPage()
  await tablet.goto(`${new URL(page.url()).origin}/#/epics`)
  const tabletSidebar = tablet.getByRole("complementary", nav("Sidebar"))
  await tabletSidebar.getByRole("button", nav("Expand paused-epic")).click()
  const tabletWorking = tabletSidebar
    .getByRole("listitem")
    .filter({ has: tablet.getByRole("button", nav("Collapse paused-epic")) })
    .locator("ul")
    .getByRole("link", { name: /Working/ })
  await expect(tabletWorking).toHaveCount(1)
  for (const button of [
    frameButton(tabletWorking),
    tabletSidebar.getByRole("button", nav("More actions")).first(),
  ])
    await expect.poll(() => shown(button)).toBe(1)
  await phone.close()

  // The seeded Design draft joins the Default rows: status "Draft" (never an agent word), a number under Alt that opens its page,
  // and a row menu with Rename, Move to workspace and Remove only. It goes last because Remove deletes it.
  await goto(page, "#/epics")
  const draftIds = async () =>
    (await fx.cli("designs", "drafts", "list"))
      .split("\n")
      .filter((l) => l.includes("\t"))
      .map((l) => l.split("\t")[0]!.trim())
  const seededDraft = row("ws-draft")
  await expect(seededDraft).toBeVisible()
  const draftHref = (await seededDraft.getAttribute("href"))!
  const draftLink = sidebar.locator(`a[href="${draftHref}"]`)
  await expect(draftLink).toContainText("Draft")
  await expect(draftLink).not.toContainText(/Needs you|Working/)
  const draftNumber = draftLink.locator("xpath=..").getByTestId("row-number")
  await page.keyboard.down("Alt")
  await expect(draftNumber).toHaveText(/^\d$/)
  const draftKey = (await draftNumber.textContent())!
  await page.keyboard.up("Alt")
  await page.keyboard.press(`Alt+${draftKey}`)
  await expect(page).toHaveURL(new RegExp(`${draftHref.slice(1)}$`))
  await goto(page, "#/epics")
  await rowMenu("ws-draft").click()
  await menuFocused()
  await expect(page.getByRole("menuitem")).toHaveText([
    /^Rename/,
    /^Move to workspace/,
    /^Star/,
    /^Remove/,
  ])
  await closeMenus()

  // Rename opens the chat popup for the slug: a bad slug is refused with the page field's message, an empty one clears it.
  await rowMenu("ws-draft").click()
  await page.getByRole("menuitem", nav("Rename")).click()
  const renameDialog = page.getByRole("dialog", { name: "Rename draft" })
  const slugField = renameDialog.getByRole("textbox", nav("Slug"))
  await expect(slugField).toHaveValue("ws-draft")
  await slugField.fill("Bad Slug")
  await page.keyboard.press("Enter")
  await expect(renameDialog).toContainText(
    '"Bad Slug" is not a slug (want lowercase words joined by -)',
  )
  await slugField.fill("")
  await page.keyboard.press("Enter")
  await expect(renameDialog).toHaveCount(0)
  await expect(seededDraft).toHaveCount(0)
  await expect(draftLink).toBeVisible()
  await expect(draftLink).toContainText("A draft in no workspace")

  // A chat draft row has the same menu; Rename opens the form and the snapshot agrees on the new name.
  const chatDraftId = (
    await fx.cliInput(
      "a chat brief",
      "agents",
      "drafts",
      "create",
      "--project",
      "demo",
      "--name",
      "chat-row",
      "--brief",
      "-",
    )
  ).trim()
  const chatDraftLink = sidebar.locator(`a[href$="/chat-drafts/${chatDraftId}"]`)
  await expect(chatDraftLink).toBeVisible()
  await frameButton(chatDraftLink).click()
  await expect(page.getByRole("menuitem")).toHaveText([
    /^Rename/,
    /^Move to workspace/,
    /^Star/,
    /^Remove/,
  ])
  await page.getByRole("menuitem", nav("Rename")).click()
  const chatRename = page.getByRole("dialog", { name: /^Rename/ })
  const nameField = chatRename.getByRole("textbox").first()
  await expect(nameField).toHaveValue("chat-row")
  await nameField.fill("chat-renamed")
  await page.keyboard.press("Enter")
  await expect(chatRename).toHaveCount(0)
  await expect
    .poll(
      async () =>
        (JSON.parse(await fx.cli("server", "snapshot", "--json")).chat_drafts ?? []).find(
          (d: { id: string }) => d.id === chatDraftId,
        )?.label,
    )
    .toBe("chat-renamed")

  // Remove on a non-empty draft asks first; Keep leaves it, Remove deletes it.
  const seeded = await draftIds()
  expect(seeded).toHaveLength(1)
  const removeDraft = page.getByRole("alertdialog", { name: /^Remove / })
  await frameButton(draftLink).click()
  await page.getByRole("menuitem", nav("Remove")).click()
  await expect(removeDraft).toContainText("Its prompt, images and files are deleted.")
  await expect(removeDraft.getByRole("button", { name: /^Cancel/ })).toBeFocused()
  await removeDraft.getByRole("button", { name: /^Cancel/ }).click()
  await expect(removeDraft).toHaveCount(0)
  expect(await draftIds()).toEqual(seeded)
  await frameButton(draftLink).click()
  await page.getByRole("menuitem", nav("Remove")).click()
  await removeDraft.getByRole("button", { name: /^Remove/ }).click()
  await expect(draftLink).toHaveCount(0)
  await expect.poll(draftIds).toEqual([])

  // An empty draft has nothing to lose: Remove acts at once with no modal.
  await sidebar.getByRole("button", { name: "+ New", exact: true }).click()
  await page.getByRole("menuitem", { name: /^New design/ }).click()
  await expect(page).toHaveURL(/#\/drafts\/[^/]+$/)
  await expect.poll(draftIds).toHaveLength(1)
  const emptyLink = sidebar.getByRole("link", { name: /^Design draft Untitled design/ })
  await frameButton(emptyLink).click()
  await page.getByRole("menuitem", nav("Remove")).click()
  await expect(emptyLink).toHaveCount(0)
  await expect(removeDraft).toHaveCount(0)
  await expect.poll(draftIds).toEqual([])

  // Two-line rows over the project-names scenario, at 1280px and again at 390px: line 2 names the project, every
  // frame is 46px, a long project is cut off with its full name as the title, a row without status words shows the project alone.
  const projectNames = await start("project-names")
  await stillMotion(page)
  const names = sidebarKit(page)
  const part = (name: string) => names.sidebar.locator(`[data-mock-part="${name}"]`)
  const lineTwo = (name: string) =>
    part(name).getByRole("link").locator(":scope > span").first().locator(":scope > span").nth(1)
  const longProject = "a-project-with-a-very-long-name-for-the-sidebar"
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 900 })
    if (width === 390) await page.getByRole("button", nav("Show sidebar")).click()
    const sameName = [
      ["row-gx-ready-follow-ups", "gx"],
      ["row-blog-ready-follow-ups", "blog"],
      ["row-dotfiles-ready-follow-ups", "dotfiles"],
      ["row-gx-ready-follow-ups-2", "gx"],
    ] as const
    for (const [name, project] of sameName) {
      await expect(part(name)).toHaveCount(1)
      await expect(lineTwo(name)).toHaveText(new RegExp(`${project}$`))
      expect((await frameBox(part(name))).height).toBe(46)
    }
    const long = part(`row-${longProject}-epic-in-a-long-project`)
    const longName = long.locator("span[title]").last()
    await expect(longName).toHaveAttribute("title", longProject)
    expect(await longName.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
    const longStatus = long
      .getByRole("link")
      .locator(":scope > span")
      .first()
      .locator(":scope > span")
      .nth(1)
      .locator(":scope > span")
      .first()
    await expect(longStatus).toBeVisible()
    expect(await longStatus.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
    // A chat with no project shows its status alone, with no dot.
    await expect(lineTwo("row-none-quick-question-about-tmux")).toHaveText("Idle")
    // A chat reads its status, a dot and its project; a draft reads "Draft" and its project.
    await expect(lineTwo("row-dotfiles-why-does-the-rebase-stall")).toHaveText(/\S·dotfiles$/)
    await expect(lineTwo("row-gx-untitled-design")).toHaveText("Draft·gx")
    await expect(lineTwo("row-blog-untitled-chat")).toHaveText("Draft·blog")
    // Judge rows: status, dot, project; 46px; no menu. The waiting row reads Queued, not the project name,
    // and leads with the project's failed count: a failed follow-up has no row of its own.
    await expect(part("row-blog-stats-page-shows-the-cost-tw")).toHaveCount(0)
    for (const [name, status] of [
      ["row-blog-archive-filter-resets-on-bac", "Judging"],
      ["row-blog-3-follow-ups-waiting-for-rea", "1 failed·Queued"],
    ] as const) {
      await expect(lineTwo(name)).toHaveText(`${status}·blog`)
      expect((await frameBox(part(name))).height).toBe(46)
      await expect(frameButton(part(name).getByRole("link"))).toHaveCount(0)
    }
    // An On hold row shows its project, and its status is the faint colour of the project.
    if ((await part("row-gx-on-hold-epic").count()) === 0) {
      await names.sidebar.getByRole("button", { name: /^On hold/ }).click()
    }
    await expect(lineTwo("row-gx-on-hold-epic")).toHaveText(/\S·gx$/)
    const held = lineTwo("row-gx-on-hold-epic").locator(":scope > span")
    await expect(held.last()).toBeVisible()
    const faint = await held.last().evaluate((el) => getComputedStyle(el).color)
    await expect(held.first()).toHaveCSS("color", faint)
    // Nested agents and the agent in Other are one line and show no project.
    const perf = part("row-gx-web-performance-regression-a")
    const expand = perf.getByRole("button", { name: /^Expand/ })
    if ((await expand.count()) > 0) await expand.click()
    if ((await names.sidebar.locator('[data-mock-part^="agent-"]').count()) < 3) {
      await names.sidebar.getByRole("button", { name: "Other", exact: true }).click()
    }
    const agents = names.sidebar.locator('[data-mock-part^="agent-"]')
    expect(await agents.count()).toBeGreaterThanOrEqual(3)
    for (const agent of await agents.all()) {
      expect((await frameBox(agent)).height).toBe(width === 1280 ? 36 : 40)
      await expect(agent.getByRole("link")).not.toContainText("·")
    }
    // Holding Alt shows the row number in place of the menu; an unread row has a bold name.
    await page.keyboard.down("Alt")
    await expect(part("row-gx-sidebar-project-name").getByTestId("row-number")).toHaveText(/^\d+$/)
    await page.keyboard.up("Alt")
    await expect(
      part("row-blog-unread-epic")
        .getByRole("link")
        .locator(":scope > span")
        .first()
        .locator(":scope > span")
        .first(),
    ).toHaveCSS("font-weight", "700")
    // No row title reads project:name.
    const titles = await names.sidebar
      .locator('[data-mock-part^="row-"] a > span:first-of-type > span:first-child')
      .allTextContents()
    expect(titles.length).toBeGreaterThan(10)
    expect(titles.filter((t) => t.includes(":"))).toEqual([])

    // The sort pass: Group by project and by status move the status or the project out of line 2; no grouping restores both.
    const header = (name: string) =>
      part(name).locator("xpath=preceding-sibling::li[@data-part='group-header'][1]")
    const sort = (by: string) =>
      projectNames.cli("server", "workspaces", "view", "Default workspace", ...VIEW_FLAGS[by]!)
    const twoLine = [
      "row-gx-ready-follow-ups",
      "row-blog-ready-follow-ups",
      "row-dotfiles-ready-follow-ups",
      "row-gx-untitled-design",
      "row-blog-untitled-chat",
      "row-dotfiles-why-does-the-rebase-stall",
      "row-blog-3-follow-ups-waiting-for-rea",
      "row-gx-web-performance-regression-a",
      "row-none-quick-question-about-tmux",
    ]
    const heights = async () => {
      for (const name of twoLine) expect((await frameBox(part(name))).height).toBe(46)
      for (const agent of await names.sidebar.locator('[data-mock-part^="agent-"]').all()) {
        expect((await frameBox(agent)).height).toBe(width === 1280 ? 36 : 40)
        await expect(agent.getByRole("link")).not.toContainText("·")
      }
    }
    await sort("project")
    for (const [name, project, status] of [
      ["row-blog-ready-follow-ups", "blog", "Ready to queue"],
      ["row-dotfiles-ready-follow-ups", "dotfiles", "Ready to queue"],
      ["row-gx-ready-follow-ups", "gx", "Ready to queue"],
      ["row-gx-untitled-design", "gx", "Draft"],
      ["row-blog-untitled-chat", "blog", "Draft"],
      ["row-blog-3-follow-ups-waiting-for-rea", "blog", "1 failed·Queued"],
      ["row-gx-web-performance-regression-a", "gx", "Implementing"],
    ] as const) {
      await expect(lineTwo(name)).toHaveText(status)
      await expect(header(name)).toHaveText(project)
    }
    await expect(header("row-gx-on-hold-epic")).toHaveCount(0)
    await expect(lineTwo("row-gx-on-hold-epic")).toHaveText(/\S·gx$/)
    await heights()
    await sort("status")
    for (const [name, project, status] of [
      ["row-blog-ready-follow-ups", "blog", "Ready to queue"],
      ["row-dotfiles-ready-follow-ups", "dotfiles", "Ready to queue"],
      ["row-gx-ready-follow-ups", "gx", "Ready to queue"],
      ["row-gx-web-performance-regression-a", "gx", "Implementing"],
    ] as const) {
      await expect(lineTwo(name)).toHaveText(project)
      await expect(header(name)).toHaveText(status)
    }
    // A chat with no project has an empty line 2: its text is the title alone.
    const tmux = part("row-none-quick-question-about-tmux").getByRole("link")
    await expect(tmux).toHaveText("quick question about tmux")
    await expect(header("row-none-quick-question-about-tmux")).toHaveCount(1)
    // Judge rows sit under Follow-ups, not under a status, and still read status, a dot and the project.
    await expect(header("row-blog-3-follow-ups-waiting-for-rea")).toHaveText("Follow-ups")
    await expect(lineTwo("row-blog-3-follow-ups-waiting-for-rea")).toHaveText(
      "1 failed·Queued·blog",
    )
    await expect(lineTwo("row-gx-on-hold-epic")).toHaveText(/\S·gx$/)
    await heights()
    await sort("name")
    await expect(lineTwo("row-gx-ready-follow-ups")).toHaveText(/Ready to queue·gx$/)
    await expect(lineTwo("row-blog-ready-follow-ups")).toHaveText("Ready to queue·blog")
    await expect(header("row-blog-ready-follow-ups")).toHaveCount(0)
    await expect(lineTwo("row-blog-3-follow-ups-waiting-for-rea")).toHaveText(
      "1 failed·Queued·blog",
    )
    await sort("needs-you")
  }

  // Two-line jump rows on the same server, at 1280px (popover) and 390px (sheet): 60px rows, the project on line 2.
  const jump = page.getByRole("dialog", nav("Jump to"))
  const palette = page.getByRole("dialog", nav("Commands"))
  const options = jump.getByRole("option")
  type Line = { title: string; sub: string; height: number; text: string; clipped: boolean }
  const lines = async () => {
    await expect(options.first()).toBeVisible()
    return options.evaluateAll((els) =>
      els.map((el) => {
        const [t, s] = Array.from(el.querySelectorAll("p"))
        return {
          title: t?.firstChild?.textContent ?? "",
          sub: s?.textContent ?? "",
          height: el.getBoundingClientRect().height,
          text: el.textContent ?? "",
          // lineClamp(1) cuts by height with an ellipsis, so the text overflows vertically, not sideways.
          // The text's own height is read from a range: scrollHeight stops at the clamp.
          clipped:
            !!s &&
            (() => {
              const range = document.createRange()
              range.selectNodeContents(s)
              return range.getBoundingClientRect().height > s.getBoundingClientRect().height + 1
            })(),
        }
      }),
    )
  }
  const find = (all: Line[], title: string, sub: string) =>
    all.find((l) => l.title === title && l.sub === sub)
  const openJump = async () => {
    await goto(page, "#/epics")
    await page.keyboard.press("ControlOrMeta+k")
    await expect(jump).toBeVisible()
    await expect(options.first()).toBeVisible()
  }
  const filter = jump.getByRole("combobox")
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 900 })
    await openJump()
    await expect
      .poll(async () => !!find(await lines(), "ready-follow-ups-2", "gx"), { timeout: 30_000 })
      .toBe(true)
    const all = await lines()
    for (const l of all) expect(Math.abs(l.height - 60)).toBeLessThanOrEqual(0.5)
    expect(find(all, "sidebar-project-name", "gx")).toBeTruthy()
    for (const project of ["gx", "blog", "dotfiles"])
      expect(find(all, "ready-follow-ups", project)).toBeTruthy()
    expect(all.some((l) => /On hold/i.test(l.text))).toBe(false)
    const long = all.find((l) => l.title === "epic-in-a-long-project")!
    expect(long.sub).toBe(longProject)
    expect(long.clipped).toBe(true)
    // The chat with no project has no second line and its name sits at the row's vertical centre.
    const bare = options.filter({ hasText: "quick question about tmux" })
    await expect(bare).toHaveCount(1)
    const bareBox = (await bare.boundingBox())!
    const nameBox = (await bare.locator("p").first().boundingBox())!
    expect(await bare.locator("p").count()).toBe(1)
    expect(
      Math.abs(nameBox.y + nameBox.height / 2 - (bareBox.y + bareBox.height / 2)),
    ).toBeLessThanOrEqual(1.5)
    // Arrows move the cursor, Escape closes, Enter opens the row.
    await page.keyboard.press("ArrowDown")
    await expect(jump.locator('[role="option"][aria-selected="true"]')).toHaveCount(1)
    await page.keyboard.press("Escape")
    await expect(jump).toHaveCount(0)
    await openJump()
    await page.keyboard.press("Enter")
    await expect(jump).toHaveCount(0)

    // Search: the project's epics, its chat and a row of another workspace.
    await openJump()
    await filter.fill("dotfiles")
    await expect(options.filter({ hasText: "dotfiles-cleanup" })).toBeVisible()
    const found = await lines()
    expect(find(found, "dotfiles-cleanup", "dotfiles · home")).toBeTruthy()
    expect(find(found, "ready-follow-ups", "dotfiles")).toBeTruthy()
    expect(find(found, "zsh startup is slow", "dotfiles")).toBeTruthy()
    for (const project of ["gx", "blog", "notes"])
      expect(find(found, "ready-follow-ups", project)).toBeFalsy()
    // A held row reads its project; "On hold" appears only as the section header.
    await filter.fill("on-hold-epic")
    await expect.poll(async () => !!find(await lines(), "on-hold-epic", "gx")).toBe(true)
    expect((await lines()).some((l) => /On hold/i.test(l.text))).toBe(false)
    await expect(jump.getByText("On hold", { exact: true })).toHaveCount(1)
    // The fixture names the nested agent after its epic and a run hash, not after its ticket.
    await filter.fill("iter-01")
    await expect
      .poll(async () =>
        (await lines())
          .filter((l) => /^web-performance-r-\w+-iter-01$/.test(l.title))
          .map((l) => [l.sub, l.height]),
      )
      .toEqual([["gx · web-performance-regression-alerts", 60]])
    // One epic's name puts its own row first.
    await filter.fill("sidebar-project-name")
    await expect.poll(async () => (await lines())[0]?.title).toBe("sidebar-project-name")
    await page.keyboard.press("Escape")
    await expect(jump).toHaveCount(0)
  }

  // The command palette keeps its old look: no project line, and a row with no subtitle is under 60px.
  await page.setViewportSize({ width: 1280, height: 900 })
  await goto(page, "#/epics")
  await page.keyboard.press("ControlOrMeta+p")
  await expect(palette).toBeVisible()
  for (const label of [/^New design/, /^Go to Epics/]) {
    expect(
      (await palette.getByRole("option").filter({ hasText: label }).boundingBox())!.height,
    ).toBeLessThan(60)
  }
  await expect(palette.getByRole("option").filter({ hasText: /\bgx\b|notes · home/ })).toHaveCount(
    0,
  )
  await page.keyboard.press("Escape")
  await expect(palette).toHaveCount(0)
})

const frameBox = async (li: Locator) => (await li.locator("xpath=./*[1]").boundingBox())!
