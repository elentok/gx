import type { Page } from "@playwright/test"
import { dismissToasts, expect, nav, test } from "./fixture"
import {
  ask,
  chatOf,
  createButton,
  created,
  go,
  messageBox,
  moreActions,
  openNewAgent,
  promptBox,
  REPLY,
  sessions,
  titleHeading,
} from "./agentsKit"

/** The chat's scroll box, found from a message in it. */
const scrollBox = (page: Page, text: string) => page.getByText(text, { exact: true }).first()
const scrollTo = async (page: Page, text: string, top: boolean) => {
  const message = scrollBox(page, text)
  await expect(message).toBeVisible()
  await message.evaluate((el, toTop) => {
    let box = el.parentElement
    while (box && getComputedStyle(box).overflowY !== "auto") box = box.parentElement
    box!.scrollTop = toTop ? 0 : box!.scrollHeight
  }, top)
}

test("75. Read a session", async ({ page, start }) => {
  const fixture = await start("agents")
  const list = await sessions(fixture)
  const idle = list[0]
  const working = list[1]
  const design = list[2]
  const unread = list.find((s) => s.unread.unread && s.harness === "claude")!
  await page.setViewportSize({ width: 1280, height: 560 })

  // Header fields and the chat.
  await go(page, `#/agents/${idle.id}`)
  const header = page.getByRole("banner").or(page.locator("header")).last()
  await expect(header.getByRole("img", { name: idle.status.state, exact: true })).toBeVisible()
  await expect(header.getByText(new RegExp(`^${idle.status.state}$`, "i"))).toBeVisible()
  await expect(header.getByText(idle.dir)).toBeVisible()
  await expect(header.getByText(idle.harness, { exact: true })).toHaveCount(0)
  await expect(titleHeading(page)).toContainText(idle.name || idle.id)
  // Promote to Design lives in the "..." menu, not as a header button.
  await expect(header.getByRole("button", { name: "Promote to Design", exact: true })).toHaveCount(
    0,
  )
  await moreActions(page).click()
  await expect(
    page
      .getByRole("menu", nav("More actions"))
      .getByRole("menuitem", { name: "Promote to Design", exact: true }),
  ).toBeVisible()
  // The same menu has Rename, which opens the rename popup on this chat.
  await page.getByRole("menu", nav("More actions")).getByRole("menuitem", nav("Rename")).click()
  const renameDialog = page.getByRole("dialog", nav("Rename chat"))
  await expect(renameDialog).toBeVisible()
  await expect(renameDialog.getByRole("textbox", nav("Title"))).toBeFocused()
  await page.keyboard.press("Escape")
  await expect(renameDialog).toHaveCount(0)
  await expect(page.getByRole("menu", nav("More actions"))).toHaveCount(0)
  const ticketed = list.find((s) => s.ticket && s.harness === "claude")!
  await go(page, `#/agents/${ticketed.id}`)
  await expect(header.getByText(ticketed.ticket!, { exact: true })).toBeVisible()
  await go(page, `#/agents/${idle.id}`)
  await expect(page.getByText("hello", { exact: true })).toBeVisible()
  await expect(page.getByText(REPLY)).toBeVisible()
  await go(page, `#/agents/${design.id}`)
  await expect(page.getByRole("link", { name: "Open design page →" })).toBeVisible()

  // Unread clears when the session is viewed.
  expect(unread.unread.unread).toBe(true)
  await go(page, `#/agents/${unread.id}`)
  await expect
    .poll(async () => !!(await sessions(fixture)).find((s) => s.id === unread.id)!.unread.unread)
    .toBe(false)

  // A Working session shows a plain Working row.
  await go(page, `#/agents/${working.id}`)
  await expect(page.getByRole("status").filter({ hasText: /^Working$/ })).toBeVisible()

  // The chat opens at the newest message and follows new ones until the reader scrolls up.
  await go(page, `#/agents/${idle.id}`)
  for (const n of [1, 2, 3, 4, 5, 6, 7, 8]) await ask(fixture, idle.id, `turn ${n}`)
  const newest = page.getByText(REPLY).last()
  await expect(page.getByText(REPLY)).toHaveCount(9)
  await expect(newest).toBeInViewport()
  await expect(page.getByText("hello", { exact: true })).not.toBeInViewport()
  await ask(fixture, idle.id, "turn 9")
  await expect(page.getByText(REPLY)).toHaveCount(10)
  await expect(newest).toBeInViewport()
  await scrollTo(page, "hello", true)
  await expect(page.getByText("hello", { exact: true })).toBeInViewport()
  await ask(fixture, idle.id, "turn 10")
  await expect(page.getByText(REPLY)).toHaveCount(11)
  await expect(newest).not.toBeInViewport()
  await scrollTo(page, "hello", false)
  // Content that grows with no new message (a narrower window re-wraps the text) keeps a pinned chat at the bottom.
  const wordy = `wordy ${"lorem ipsum dolor sit amet ".repeat(24)}`.trim()
  await ask(fixture, idle.id, wordy)
  await expect(page.getByText(REPLY)).toHaveCount(12)
  await expect(page.getByText(REPLY).last()).toBeInViewport()
  await page.setViewportSize({ width: 360, height: 560 })
  await expect(page.getByText(REPLY).last()).toBeInViewport()
  await page.setViewportSize({ width: 1280, height: 560 })
  await expect(page.getByText(REPLY).last()).toBeInViewport()

  // A failed chat read keeps the chat; the next event refetches it.
  let failing = true
  await page.route("**/v1/sessions/chat*", (route) =>
    failing ? route.fulfill({ status: 500, body: "boom" }) : route.continue(),
  )
  // Recover only after the failing read really happened, or the next event's refetch
  // could be the first one and the flow would never test the failure.
  const failedRead = page.waitForResponse(
    (r) => r.url().includes("/v1/sessions/chat") && r.status() === 500,
  )
  await ask(fixture, idle.id, "while failing")
  await failedRead
  await expect(page.getByText("turn 10", { exact: true })).toBeVisible()
  await expect(page.getByText("while failing", { exact: true })).toHaveCount(0)
  failing = false
  await ask(fixture, idle.id, "after recovery")
  await expect(page.getByText("while failing", { exact: true })).toHaveCount(1)
  await expect(page.getByText("after recovery", { exact: true })).toBeVisible()

  // A new chat stuck on the trust dialog gives its viewer the input, and gx types the prompt after.
  await fixture.requireTrust()
  const before = await sessions(fixture)
  await openNewAgent(page, "demo")
  await promptBox(page).fill("after the trust dialog")
  await createButton(page).click()
  const trusting = await created(fixture, before)
  await go(page, `#/agents/${trusting.id}`)
  await page
    .getByRole("region", { name: "Session failure" })
    .getByRole("button", { name: "Show screen", exact: true })
    .click()
  const screen = page.getByRole("dialog", { name: "Screen" })
  await expect(screen.getByLabel("Input owner")).toContainText("Input: this client")
  const keys = screen.getByRole("group", { name: "Keys" })
  await keys.getByRole("button", { name: "Down", exact: true }).click()
  await expect(screen.getByLabel("Screen rows")).toContainText("❯ Yes, I trust this folder")
  await keys.getByRole("button", { name: "Enter", exact: true }).click()
  // The dialog goes with the notice once the session leaves Blocked.
  await expect(screen).toHaveCount(0)
  await expect(page.getByText(REPLY)).toBeVisible()
  await expect(page.getByText("after the trust dialog", { exact: true })).toHaveCount(1)
  await expect
    .poll(async () =>
      JSON.stringify((await chatOf(fixture, trusting.id)).messages).split("after the trust dialog"),
    )
    .toHaveLength(2)

  // An interrupted turn is one dim separator in Claude and Codex, Chat and Design sessions.
  const interrupted = await sessions(await start("agents-interrupted"))
  expect(interrupted).toHaveLength(4)
  for (const s of interrupted) {
    await go(page, `#/agents/${s.id}`)
    await expect(page.getByText("hello", { exact: true })).toBeVisible()
    await expect(page.getByRole("separator").filter({ hasText: /^Turn interrupted$/ })).toHaveCount(
      1,
    )
    await expect(page.getByText("[Request interrupted by user]")).toHaveCount(0)
  }

  // Each non-blocking notice shows its fixed text on its own session and dismisses.
  const noticeTexts = [
    /^gx typed while the terminal was still redrawing/,
    /^The first prompt was sent without seeing the agent's input box/,
  ]
  const noticed = await sessions(await start("agents-notices"))
  expect(noticed).toHaveLength(2)
  const seen: string[] = []
  for (const s of noticed) {
    await go(page, `#/agents/${s.id}`)
    // A session-done toast is also a status; only the notice strip has a button named exactly "Dismiss".
    const status = page
      .getByRole("status")
      .filter({ has: page.getByRole("button", { name: "Dismiss", exact: true }) })
    await expect(status).toHaveCount(1)
    const text = ((await status.textContent()) ?? "").replace(/\s*Dismiss\s*$/, "")
    expect(noticeTexts.filter((re) => re.test(text))).toHaveLength(1)
    seen.push(text)
    await status.getByRole("button", { name: "Dismiss" }).click()
    await expect(status).toHaveCount(0)
  }
  expect(new Set(seen).size).toBe(2)
})

test("75. Tools in flight and Interrupt", async ({ page, start }) => {
  await page.setViewportSize({ width: 1280, height: 560 })
  const renameDialog = page.getByRole("dialog", nav("Rename chat"))

  // Tools in flight: the Working row names the newest call and counts the rest.
  const toolsFixture = await start("agents-tools")
  const tools = (await sessions(toolsFixture)).filter((s) => !s.queue)
  const row = page.getByRole("status").filter({ hasText: /^Working/ })
  // Under load the fixture's first tool-use turn lands late; wait for it before the page assertion.
  await expect
    .poll(async () => JSON.stringify(await chatOf(toolsFixture, tools[0].id)), { timeout: 60_000 })
    .toContain("make test")
  await go(page, `#/agents/${tools[0].id}`)
  await expect(row).toHaveText("Working")
  await expect(page.getByRole("list", nav("Tasks")).getByRole("listitem")).toHaveText([/make test/])
  await expect(row.getByRole("button")).toHaveCount(0)
  // A Working chat renames too: /rename reaches its input while the turn runs, and the session stays Working.
  const toolsConv = (await chatOf(toolsFixture, tools[0].id)).conversation_id
  await moreActions(page).click()
  await page.getByRole("menu", nav("More actions")).getByRole("menuitem", nav("Rename")).click()
  await expect(renameDialog).toBeVisible()
  await renameDialog.getByRole("textbox", nav("Title")).fill("busy-renamed")
  await page.keyboard.press("Enter")
  await expect(renameDialog).toHaveCount(0)
  await expect(titleHeading(page)).toContainText("busy-renamed")
  await expect.poll(() => toolsFixture.input(toolsConv)).toContain("/rename busy-renamed")
  await expect(row).toHaveText("Working")
  // A session whose only call is a file tool: the header shows the tool and the path.
  await go(page, `#/agents/${tools[3].id}`)
  await expect(row).toHaveText("Working · Read server/sessions/chat/read.go")
  await go(page, `#/agents/${tools[1].id}`)
  await expect(row).toContainText("searching: InFlightTool")
  const more = row.getByRole("button", { name: "(+1 more)" })
  await expect(more).toBeVisible()
  const popover = page.getByLabel("Other tools in flight")
  await more.hover()
  await expect(popover.getByRole("listitem")).toHaveText([
    /tool\s*Read server\/sessions\/chat\/read\.go/,
  ])
  await page.mouse.move(0, 0)
  await expect(popover).toHaveCount(0)
  // Tab to the button opens it; Escape closes it.
  await more.focus()
  await expect(popover).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(popover).toHaveCount(0)
  const confirm = page.getByRole("alertdialog", nav("Interrupt the agent?"))
  const interrupt = page.getByRole("button", { name: "Interrupt", exact: true })
  const isWorking = async (id: string) =>
    (await sessions(toolsFixture)).find((s) => s.id === id)!.status.state === "working"
  await expect(confirm).toHaveCount(0)
  // The tooltip names the key on a wide screen.
  await interrupt.hover()
  await expect(interrupt).toHaveAttribute("title", /Esc/)

  // Esc closes the command palette first; no confirm opens.
  await page.keyboard.press("ControlOrMeta+p")
  const palette = page.getByRole("dialog", nav("Commands"))
  await expect(palette).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(palette).toHaveCount(0)
  await expect(confirm).toHaveCount(0)

  // Esc from the Message box opens the confirm; Esc closes it and nothing is interrupted.
  await messageBox(page).focus()
  await page.keyboard.press("Escape")
  await expect(confirm).toBeVisible()
  await expect(confirm.getByRole("button", { name: "Interrupt", exact: true })).toBeFocused()
  await page.keyboard.press("Escape")
  await expect(confirm).toHaveCount(0)
  await expect(page.getByRole("status").filter({ hasText: /^Working/ })).toBeVisible()
  expect(await isWorking(tools[1].id)).toBe(true)

  // Esc on the page opens the confirm with Interrupt focused; Enter confirms.
  await messageBox(page).blur()
  await page.keyboard.press("Escape")
  await expect(confirm).toBeVisible()
  await expect(confirm.getByRole("button", { name: "Interrupt", exact: true })).toBeFocused()
  await page.keyboard.press("Enter")
  await expect(confirm).toHaveCount(0)
  await expect(page.getByRole("status").filter({ hasText: /^Working/ })).toHaveCount(0)
  await expect.poll(() => isWorking(tools[1].id)).toBe(false)

  // The Design session: Esc opens the confirm, Esc closes it and the session stays Working.
  await expect.poll(() => isWorking(tools[2].id), { timeout: 60_000 }).toBe(true)
  await go(page, `#/agents/${tools[2].id}`)
  await expect(page.getByRole("status").filter({ hasText: /^Working/ })).toBeVisible()
  // gx drives this session, so there is no Interrupt until the composer is turned on.
  await expect(page.getByRole("button", { name: "Turn on composer" })).toBeVisible()
  await expect(interrupt).toHaveCount(0)
  // The first click opens a confirm modal; the last button is the modal's confirm.
  await page.getByRole("button", { name: "Turn on composer" }).click()
  await page.getByRole("button", { name: "Turn on composer" }).last().click()
  await expect(interrupt).toBeEnabled()
  await page.keyboard.press("Escape")
  await expect(confirm).toBeVisible()
  await expect(confirm.getByRole("button", { name: "Interrupt", exact: true })).toBeFocused()
  await page.keyboard.press("Escape")
  await expect(confirm).toHaveCount(0)
  expect(await isWorking(tools[2].id)).toBe(true)
  // The turn ends under the open confirm: the confirm and the button leave.
  await page.keyboard.press("Escape")
  await expect(confirm).toBeVisible()
  await toolsFixture.cli("agents", "interrupt", tools[2].id)
  await expect(confirm).toHaveCount(0)
  await expect(interrupt).toHaveCount(0)
  await expect.poll(() => isWorking(tools[2].id)).toBe(false)

  // Click Interrupt on a Working Chat session and confirm.
  await go(page, `#/agents/${tools[0].id}`)
  await expect(page.getByRole("status").filter({ hasText: /^Working/ })).toBeVisible()
  // A toast over the confirm takes its click. Closing one under the modal closes the confirm too.
  await expect(async () => {
    await dismissToasts(page)
    if (!(await confirm.isVisible())) await interrupt.click({ timeout: 1_000 })
    await confirm.getByRole("button", { name: "Interrupt", exact: true }).click({ timeout: 1_000 })
  }).toPass({ timeout: 15_000 })
  await expect(confirm).toHaveCount(0)
  await expect(page.getByRole("status").filter({ hasText: /^Working/ })).toHaveCount(0)
  await expect.poll(() => isWorking(tools[0].id)).toBe(false)

  // On the idle session the CLI refuses and Esc does nothing.
  const refused = await toolsFixture
    .cli("agents", "interrupt", tools[0].id)
    .catch((e: { stdout?: string; stderr?: string }) => `${e.stdout}${e.stderr}`)
  expect(refused).toContain("not working")
  await page.keyboard.press("Escape")
  await expect(confirm).toHaveCount(0)
  await expect(interrupt).toHaveCount(0)

  // gx drives a Queue agent, so a Working one shows no Interrupt and Esc opens no confirm.
  const findQueueAgent = async () => (await sessions(toolsFixture)).find((s) => s.queue)
  await expect.poll(findQueueAgent).toBeDefined()
  await go(page, `#/agents/${(await findQueueAgent())!.id}`)
  await expect(page.getByRole("status").filter({ hasText: /^Working/ })).toBeVisible()
  await expect(interrupt).toHaveCount(0)
  await page.keyboard.press("Escape")
  await expect(confirm).toHaveCount(0)

  // The interrupts above ended the turns; the phone steps need fresh Working sessions.
  const fresh = (await sessions(await start("agents-tools"))).filter((s) => !s.queue)
  await go(page, `#/agents/${fresh[1].id}`)
  await expect(more).toBeVisible()
  // A tap opens it at the phone width.
  await page.setViewportSize({ width: 390, height: 800 })
  await expect(more).toBeVisible()
  await more.dispatchEvent("click")
  await expect(popover).toBeVisible()
  await expect(popover.getByRole("listitem")).toHaveCount(1)
  // A phone has no key: the tooltip does not name Esc and Esc opens nothing.
  await expect(interrupt).toBeVisible()
  await expect(interrupt).not.toHaveAttribute("title", /Esc/)
  // Esc closes the popover first; close it so the next Esc reaches the phone guard.
  await expect(async () => {
    await page.keyboard.press("Escape")
    await expect(popover).toBeHidden({ timeout: 500 })
  }).toPass()
  await page.keyboard.press("Escape")
  await expect(confirm).toHaveCount(0)
})

// Moved to vitest: 77 and 81 (AgentsPage.composer.test.tsx), 82 (AgentsPage.sessionView.test.tsx),
// 80 and 80 crashed (FailureBanner.test.tsx, AgentsPage.composer.test.tsx failureCases),
// 83 (AgentsPage.composer.test.tsx).

// The hold lasts until the flow releases it; the server then waits out its 1 s buffer.
const holdEnds = { timeout: 60_000 }

test("103. Rate-limit hold", async ({ page, start }) => {
  const fixture = await start("rate-limited")
  const verdict = (epic: string) =>
    page
      .locator(`a[href$="/t/demo:${epic}/01"]`)
      .filter({ hasNotText: "→" })
      .locator("[data-verdict]")
  // The pages learn of a verdict change on the connection's 60 s tick, so each try moves the page clock by one.
  await page.clock.install()
  const afterTick = (assertion: () => Promise<void>) =>
    expect(async () => {
      await page.clock.fastForward(60_000)
      await assertion()
    }).toPass({ timeout: 40_000, intervals: [500] })

  await page.getByRole("link", { name: "limited-epic", exact: true }).click()
  await afterTick(() =>
    expect(page.getByText(/rate-limited: resets /).first()).toBeVisible({ timeout: 1_000 }),
  )
  await expect(page.getByText("Paused", { exact: false })).toHaveCount(0)

  await go(page, "#/e/demo:waiting-epic")
  await expect(verdict("waiting-epic")).toContainText("rate-limited")

  // The Agents page has no session list, so the queue agent is opened by its address.
  const [queueAgent] = (await sessions(fixture)).filter((s) =>
    s.id.startsWith("queue-limited-epic"),
  )
  await go(page, `#/agents/${queueAgent.id}`)
  const mark = page.getByTestId("page-header-actions").getByRole("img", { name: "rate-limited" })
  await expect(mark).toBeVisible()

  await fixture.releaseRateLimit()
  await expect(mark).toHaveCount(0, holdEnds)
  await go(page, "#/e/demo:waiting-epic")
  await afterTick(() => expect(verdict("waiting-epic")).toHaveCount(0, { timeout: 1_000 }))
})

test("104. Usage gate and override", async ({ page, start }) => {
  await start("usage-gated")
  const verdict = page
    .locator('a[href$="/t/demo:gated-epic/01"]')
    .filter({ hasNotText: "→" })
    .locator("[data-verdict]")

  await go(page, "#/e/demo:gated-epic")
  await expect(verdict).toContainText(/Claude usage: 99% of the weekly limit, resets /)
  await verdict.locator("..").getByRole("button", { name: "Override" }).click()
  await expect(verdict).toHaveCount(0)
})
