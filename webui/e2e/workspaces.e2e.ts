import { sessions } from "./agentsKit"
import { card, expect, nav, sessionRows, test } from "./fixture"
import { draftPage, renameDraft } from "./draftKit"
import { frameButton, goto, sidebarKit, stillMotion } from "./sidebarKit"

// One journey over the `workspaces` scenario: the sidebar's rows follow the active workspace, and
// Move, Remove and Hold work from every place an item shows.
test("Workspaces", async ({ page, start }) => {
  test.setTimeout(120_000)
  const fx = await start("workspaces")
  // Every menu close and sidebar slide waits out its animation (a third of this flow's run time); the flow checks end states, not motion.
  await stillMotion(page)
  const {
    sidebar,
    row,
    nestedLinks,
    menuFocused,
    closeMenus,
    pick,
    rowMenu,
    openSubmenu,
    moveTo,
    jump,
  } = sidebarKit(page)

  // A second browser context on the same login: its sidebar follows the draft steps below with no reload.
  const second = await page
    .context()
    .browser()!
    .newContext({ ignoreHTTPSErrors: true, storageState: await page.context().storageState() })
  const page2 = await second.newPage()
  const side2 = sidebarKit(page2)
  await page2.goto(`${page.url().split("#")[0]!}#/epics`)

  // The sidebar shows the Default workspace's rows on the Epics page, the seeded draft (no membership) among them.
  await expect(page.getByRole("button", nav("Workspace: Default workspace"))).toBeVisible()
  await expect(row("ready-epic")).toBeVisible()
  await expect(row("ws-design")).toHaveCount(0)
  await expect(row("ws-draft")).toBeVisible()
  await expect(side2.row("ws-draft")).toBeVisible()

  // The footer's inbox button sums the project's follow-ups (2 bugs, 2 ideas); the popover line opens the Follow-ups card, section open and in view.
  const inbox = page.getByRole("button", { name: /^Follow-ups/ })
  const followUpsLine = page.getByRole("menuitem", { name: /^demo/ })
  await expect(inbox).toHaveAttribute("aria-label", "Follow-ups · 4 open")
  await expect(inbox).toContainText("4")
  await inbox.click()
  await expect(followUpsLine).toContainText("2 bugs · 2 ideas")
  await expect(followUpsLine).toContainText("4")
  await followUpsLine.click()
  await expect(page).toHaveURL(/#\/epics$/)
  const followUpsCard = page.locator('[data-focus="follow-ups:demo"]')
  await expect(followUpsCard).toBeVisible()
  await expect(followUpsCard).toBeInViewport()
  await expect(page.getByRole("menu")).toHaveCount(0)

  // The nested menu: Agent block, Stop while live, Remove; Remove asks first, then the row leaves and so does the session.
  await sidebar.getByRole("button", nav("Expand paused-epic")).click()
  const working = nestedLinks("paused-epic").filter({ hasText: "Working" })
  await expect(working).toHaveCount(1)
  const agentId = (await working.getAttribute("href"))!.split("/agents/")[1]
  expect(await sessionRows(fx, agentId)).toHaveLength(1)
  // Its status words change when it stops, so find the row by its link from here on.
  const agent = sidebar.locator(`a[href="#/agents/${agentId}"]`)
  await agent.click()
  await expect(page).toHaveURL(new RegExp(`#/agents/${agentId}$`))
  await expect(agent).toHaveAttribute("aria-current", "page")
  await frameButton(agent).click()
  await expect(page.getByRole("menu").getByText("Agent", { exact: true })).toBeVisible()
  await expect(page.getByRole("menuitem", nav("Stop"))).toBeVisible()
  await page.getByRole("menuitem", nav("Remove")).click()
  // The shared confirm opens as a popover on the row's "...".
  await expect(page.getByRole("alertdialog")).toBeVisible()
  await page
    .getByRole("alertdialog")
    .getByRole("button", { name: /^Remove/ })
    .click()
  await expect(page).toHaveURL(/#\/agents$/)
  await expect(agent).toHaveCount(0)
  await expect.poll(() => sessionRows(fx, agentId)).toHaveLength(0)
  await goto(page, "#/epics")

  // Alt+Shift+2 picks the second workspace.
  await page.keyboard.press("Alt+Shift+2")
  await expect(page.getByRole("button", nav("Workspace: gx bugs"))).toBeVisible()
  await expect(row("ws-design")).toBeVisible()
  await expect(row("ws-draft")).toHaveCount(0)
  await page.keyboard.press("Alt+Shift+1")
  await expect(page.getByRole("button", nav("Workspace: Default workspace"))).toBeVisible()

  // Switching workspace changes the rows, on the Epics page and after in-app navigation to a Design.
  await pick("gx bugs")
  await expect(row("ws-design")).toBeVisible()
  await expect(row("ready-epic")).toHaveCount(0)
  // The badge covers only this workspace's projects: demo has cards here, so its follow-ups show, matching the card's words.
  await expect(inbox).toHaveAttribute("aria-label", "Follow-ups · 4 open")
  await inbox.click()
  await expect(followUpsLine).toContainText("2 bugs · 2 ideas")
  await closeMenus()
  await row("ws-design").click()
  // A Design row opens the Design page with its composer, not the epic page.
  await expect(page).toHaveURL(/#\/d\/demo:ws-design$/)
  await expect(page.getByRole("form", { name: "Composer" })).toBeVisible()
  await expect(row("ws-design")).toHaveAttribute("aria-current", "page")
  // Picking another workspace on the open item's page switches to it and the pick sticks.
  await pick("research")
  await expect(page.getByRole("button", nav("Workspace: research"))).toBeVisible()
  await expect(row("ws-impl-epic")).toBeVisible()
  await expect(row("ws-design")).toHaveCount(0)
  await expect(page).toHaveURL(/#\/d\/demo:ws-design$/)
  await expect(inbox).toHaveAttribute("aria-label", "Follow-ups · 4 open")

  // Move from a sidebar row: the row leaves this workspace and shows in the target.
  // The submenu opens to the side of its item, lists every workspace (the Default workspace too) and marks the current one.
  await rowMenu("ws-impl-epic").click()
  const moveItem = page.getByRole("menuitem", nav("Move to workspace"))
  const current = page
    .getByRole("menu")
    .last()
    .getByRole("menuitem", { name: /^research/ })
  await menuFocused()
  await openSubmenu(moveItem, current)
  await expect(current).toHaveAttribute("aria-current", "true")
  await expect(page.getByRole("menuitem", nav("Default workspace"))).toHaveAttribute(
    "aria-current",
    "false",
  )
  await expect(page.getByRole("menuitem", nav("gx bugs"))).toBeVisible()
  // Both menus animate in; measure once they hold still.
  await expect(async () => {
    const [itemBox, subBox] = [await moveItem.boundingBox(), await current.boundingBox()]
    expect(subBox!.x).toBeGreaterThanOrEqual(itemBox!.x + itemBox!.width - 1)
  }).toPass({ timeout: 5_000 })
  await expect(page.getByRole("menuitem", nav("Remove from workspace"))).toHaveCount(0)
  await page.keyboard.press("Escape")
  await page.keyboard.press("Escape")

  await moveTo(rowMenu("ws-impl-epic"), "gx bugs")
  await expect(row("ws-impl-epic")).toHaveCount(0)
  await pick("gx bugs")
  await expect(row("ws-impl-epic")).toBeVisible()
  // Move from an Epics page card is covered by the EpicCard tests; ws-impl-epic stays in gx bugs for the jump dialog.
  await goto(page, "#/epics")

  // A draft row has the same Move; the second context's Default list loses it with no reload. A direct link to a draft of another workspace switches to it.
  await pick("Default workspace")
  const draftHref = (await row("ws-draft").getAttribute("href"))!
  await moveTo(rowMenu("ws-draft"), "gx bugs")
  await expect(row("ws-draft")).toHaveCount(0)
  await expect(side2.row("ws-draft")).toHaveCount(0)
  await pick("gx bugs")
  await expect(row("ws-draft")).toBeVisible()
  await pick("Default workspace")
  await goto(page, draftHref)
  await expect(page.getByRole("button", nav("Workspace: gx bugs"))).toBeVisible()
  await expect(row("ws-draft")).toHaveAttribute("aria-current", "page")
  await goto(page, "#/epics")

  // Jump dialog: Move from a row, then opening an item in another workspace switches the sidebar.
  const jumpRow = (title: string) => jump.getByRole("option").filter({ hasText: title }).first()
  const openJump = async (filter: string) => {
    await page.keyboard.press("ControlOrMeta+k")
    await jump.getByRole("combobox").fill(filter)
  }
  await pick("Default workspace")
  await openJump("held-epic")
  await jumpRow("held-epic").click()
  await expect(page).toHaveURL(/#\/e\/demo:held-epic$/)
  // A held item does not switch the workspace.
  await expect(page.getByRole("button", nav("Workspace: Default workspace"))).toBeVisible()
  await goto(page, "#/epics")
  await openJump("ws-impl-epic")
  await jumpRow("ws-impl-epic").getByRole("button", nav("More actions")).click()
  await menuFocused()
  await openSubmenu(
    page.getByRole("menuitem", nav("Move to workspace")),
    page.getByRole("menuitem", nav("research")),
  )
  await page.getByRole("menuitem", nav("research")).click()
  await expect(jumpRow("ws-impl-epic")).toContainText("research")
  await jumpRow("ws-impl-epic").click()
  await expect(page).toHaveURL(/#\/e\/demo:ws-impl-epic$/)
  await expect(page.getByRole("button", nav("Workspace: research"))).toBeVisible()
  await expect(row("ws-impl-epic")).toBeVisible()
  await goto(page, "#/epics")

  // A chat row shows in its workspace only.
  await pick("Default workspace")
  await expect(sidebar.getByRole("img", nav("Chat"))).toHaveCount(2) // one per project
  await pick("research")
  await expect(sidebar.getByRole("img", nav("Chat"))).toHaveCount(0)

  // Creates land in the active workspace: the sidebar's + New (design, chat); the Epics page's New Design is covered by the EpicsPage tests.
  const members = async () =>
    JSON.parse(await fx.cli("server", "workspaces", "list", "--json")).workspaces.find(
      (w: { name: string }) => w.name === "research",
    ).members as number
  const d = draftPage(page)
  await side2.pick("research")
  const before = await members()
  await sidebar.getByRole("button", { name: "+ New", exact: true }).click()
  await page.getByRole("menuitem", { name: /^New design/ }).click()
  await expect(page).toHaveURL(/#\/drafts\/[^/]+$/)
  await expect(d.prompt).toBeFocused()
  // The new draft is a row in the active workspace and in no other; the second context, on the same workspace, shows it with no reload.
  await expect(row("Untitled design")).toHaveCount(1)
  await expect(side2.row("Untitled design")).toHaveCount(1)
  await pick("Default workspace")
  await expect(row("Untitled design")).toHaveCount(0)
  await pick("research")
  await d.prompt.fill("An idea.")
  await renameDraft(page, "made-from-sidebar")
  await expect(row("made-from-sidebar")).toHaveAttribute("href", /#\/drafts\//)
  await expect(side2.row("made-from-sidebar")).toBeVisible()
  // Start replaces the draft's row with the Design's, in the same workspace, in both contexts.
  await d.start.click()
  await expect(page).toHaveURL(/#\/d\/demo:made-from-sidebar$/)
  for (const r of [row, side2.row]) {
    await expect(r("made-from-sidebar")).toHaveCount(1)
    await expect(r("made-from-sidebar")).toHaveAttribute("href", /#\/d\/demo:made-from-sidebar$/)
    await expect(r("Untitled design")).toHaveCount(0)
  }
  await expect.poll(members).toBe(before + 1)
  await goto(page, "#/epics")
  await sidebar.getByRole("button", { name: "+ New", exact: true }).click()
  await page.getByRole("menuitem", { name: "New chat", exact: true }).click()
  await page.getByRole("button", { name: "Create chat" }).click()
  await expect(sidebar.getByRole("img", nav("Chat"))).toHaveCount(1)
  await expect.poll(members).toBe(before + 2)
  // The new chat stops and goes, and its row leaves with no reload.
  const madeId = (await sidebar.locator("a[data-chat]").getAttribute("href"))!.split("/agents/")[1]
  await fx.cli("agents", "stop", madeId)
  await fx.cli("agents", "remove", madeId)
  await expect(sidebar.getByRole("img", nav("Chat"))).toHaveCount(0)
  await goto(page, "#/epics")

  // Fork drafts: a chat draft and a Design draft made from a chat and from a Design session sit in the source's workspace and no other.
  const live = await sessions(fx)
  const designSource = live.find((s) => s.design && s.flow_key === "demo:ws-design")!
  // The chat is the one the sidebar shows in Default: the one-off agents of the scenario cannot join a workspace.
  await pick("Default workspace")
  const chatHref = (await sidebar.locator("a[data-chat]").first().getAttribute("href"))!
  const chatSource = live.find((s) => s.id === chatHref.split("/agents/")[1])!
  await fx.cli("server", "workspaces", "move", chatSource.id, "gx bugs")
  await fx.cliEnvInput(
    { GX_AGENT_SESSION: chatSource.id },
    "From the chat.",
    "agents",
    "drafts",
    "create",
    "--project",
    chatSource.project,
    "--name",
    "fork-chat-draft",
    "--brief",
    "-",
  )
  await fx.cliEnvInput(
    { GX_AGENT_SESSION: designSource.id },
    "From the design.",
    "designs",
    "drafts",
    "create",
    "--project",
    "demo",
    "--slug",
    "fork-design-draft",
    "--idea",
    "-",
  )
  await pick("gx bugs")
  await expect(row("fork-chat-draft")).toBeVisible()
  await expect(row("fork-design-draft")).toBeVisible()
  for (const other of ["Default workspace", "research"]) {
    await pick(other)
    await expect(row("fork-chat-draft")).toHaveCount(0)
    await expect(row("fork-design-draft")).toHaveCount(0)
  }
  // Move on the chat draft's row takes it to research; the second context, on research, follows with no reload.
  await pick("gx bugs")
  await moveTo(rowMenu("fork-chat-draft"), "research")
  await expect(row("fork-chat-draft")).toHaveCount(0)
  await pick("research")
  await expect(row("fork-chat-draft")).toBeVisible()
  await expect(side2.row("fork-chat-draft")).toBeVisible()
  // Clean up so the later steps keep their counts.
  await rowMenu("fork-chat-draft").click()
  await page.getByRole("menuitem", nav("Remove")).click()
  await page
    .getByRole("alertdialog")
    .getByRole("button", { name: /^Remove/ })
    .click()
  await expect(row("fork-chat-draft")).toHaveCount(0)
  await expect(side2.row("fork-chat-draft")).toHaveCount(0)
  await pick("gx bugs")
  await rowMenu("fork-design-draft").click()
  await page.getByRole("menuitem", nav("Remove")).click()
  await page
    .getByRole("alertdialog")
    .getByRole("button", { name: /^Remove/ })
    .click()
  await expect(row("fork-design-draft")).toHaveCount(0)
  await fx.cli("server", "workspaces", "move", chatSource.id, "Default workspace")
  await pick("research")
  await goto(page, "#/epics")

  // Hold from an Epics card: the row moves to the collapsed On hold section.
  await pick("Default workspace")
  const onHold = sidebar.getByRole("button", { name: /^On hold \(\d+\)$/ })
  await expect(onHold).toHaveCount(0)
  await card(page, "ready-epic").getByRole("button", nav("More actions")).click()
  await page.getByRole("menuitem", nav("Hold")).click()
  await expect(onHold).toHaveText("On hold (1)")
  await expect(onHold).toHaveAttribute("aria-expanded", "false")
  await expect(row("ready-epic")).toHaveCount(0)
  await onHold.click()
  await expect(row("ready-epic")).toBeVisible()

  // Take it off hold from the sidebar row, then hold it again from the same row.
  await rowMenu("ready-epic").click()
  await page.getByRole("menuitem", nav("Take off hold")).click()
  await expect(onHold).toHaveCount(0)
  await expect(row("ready-epic")).toBeVisible()
  await rowMenu("ready-epic").click()
  await page.getByRole("menuitem", nav("Hold")).click()
  await expect(onHold).toHaveText("On hold (1)")

  // Hold from the page header and from a jump row is covered by the EpicPage and JumpPalette tests.

  // A Design with live sessions asks first.
  await pick("gx bugs")
  await rowMenu("ws-design").click()
  await page.getByRole("menuitem", nav("Hold")).click()
  const holding = page.getByRole("alertdialog", nav("Hold ws-design"))
  await holding.getByRole("button", { name: /^Cancel/ }).click()
  await expect(row("ws-design")).toBeVisible()
  await rowMenu("ws-design").click()
  await page.getByRole("menuitem", nav("Hold")).click()
  await holding.getByRole("button", { name: /^Hold/ }).click()
  await expect(onHold).toHaveText("On hold (2)")
  if ((await onHold.getAttribute("aria-expanded")) === "false") await onHold.click()
  await expect(row("ws-design")).toBeVisible()
  // Another held Design (held-design) may sort first, so look for the row anywhere below the header.
  await expect(onHold.locator("xpath=following::a").filter({ hasText: "ws-design" })).toHaveCount(1)

  // Other sits below On hold and is the same in every workspace. Its Fix agents have a menu without Move or Hold; the Queue agent's menu is Copy ID only.
  const other = sidebar.getByRole("button", nav("Other"))
  const otherRows = ["fix-demo_cone-offs_s04", "fix-demo", "one-offs-iter-01"]
  const showOther = async () => {
    if ((await other.getAttribute("aria-expanded")) === "false") await other.click()
    for (const name of otherRows) await expect(row(name)).toBeVisible()
  }
  await showOther()
  for (const name of otherRows)
    await expect(
      row(name).locator("xpath=..").getByRole("button", nav("More actions")),
    ).toHaveCount(1)
  await row("one-offs-iter-01").locator("xpath=..").getByRole("button", nav("More actions")).click()
  await expect(page.getByRole("menuitem")).toHaveText([/^Show diff/, /^Copy ID/])
  await closeMenus()
  await row("fix-demo").locator("xpath=..").getByRole("button", nav("More actions")).click()
  await expect(page.getByRole("menuitem", nav("Copy ID"))).toBeVisible()
  await expect(page.getByRole("menuitem", nav("Remove"))).toBeVisible()
  await expect(page.getByRole("menuitem", { name: /^(Move|Hold)/ })).toHaveCount(0)
  await closeMenus()
  await pick("Default workspace")
  await showOther()
  // Opening an Other row leaves the workspace alone.
  await row("fix-demo").click()
  await expect(page).toHaveURL(/#\/agents\//)
  await expect(page.getByRole("button", nav("Workspace: Default workspace"))).toBeVisible()
  await goto(page, "#/epics")
  // The Fix agent dialogs (refusal, nesting under the epic) are covered by the pause and restart-run flows.
  await second.close()
})
