import type { Page } from "@playwright/test"
import {
  card,
  epicsButton,
  expect,
  holdRoute,
  nav,
  openEpics,
  section,
  sessionRows,
  test,
  type Fixture,
} from "./fixture"
import { turnOnComposer, WORKING_CARD } from "./agentsKit"
import { startDesign } from "./draftKit"
import { expectOption, HUH_MESSAGE } from "./question"

// The card's title opens the epic page, whose Start button starts the session and moves on.
// The Design page before the start is reached by its route.
const openDesign = async (page: Page) => {
  await expect(card(page, "design-epic")).toBeVisible()
  await page.evaluate(() => (location.hash = "#/d/demo:design-epic"))
  await expect(page.getByRole("button", nav("Start design session"))).toBeVisible()
}

// A round opens in the Questions view; the chat messages show after a tap on Chat.
const showChat = (page: Page) =>
  page.getByRole("group", nav("View")).getByRole("button", nav("Chat")).click()

const step = (page: Page, name: string, state: string) =>
  page.locator(`li[data-step="${name}"][data-state="${state}"]`)

// The Design page ring: a Design badge (role img) inside the element that carries data-tone.
const ring = (page: Page) =>
  page.locator("[data-kind='design']:not([data-testid='sidebar-body'] *)").first()

test.describe("5. Start a design session and answer a round", () => {
  test("first step, ids, answer, Continue and a fresh round", async ({ page, start }) => {
    // A countdown that never ends in the test, so the press is the only Continue.
    const fixture = await start("design", { autoAdvanceDelay: "1h" })
    await openDesign(page)
    await expect(step(page, "resolve-tickets", "current")).toBeVisible()
    // A Design is a workspace item now, so the Epics footer button no longer stands for it.
    await expect(epicsButton(page)).not.toHaveAttribute("aria-current", "page")
    // The charted design has no session, so its ⋯ menu holds only Copy ID and Hold.
    await expect(
      page.getByTestId("page-header-actions").getByRole("button", nav("More actions")),
    ).toHaveCount(1)
    await page.getByRole("button", nav("Start design session")).click()
    await expect(page.getByRole("button", nav("Start design session"))).toHaveCount(0)

    const questions = page.getByRole("group", nav("Questions"))
    await expect(questions.getByRole("button", nav("Question 8"))).toBeVisible()
    await expect(questions.getByRole("button", nav("Question 8b"))).toBeVisible()
    await expect(questions.getByText("Q8 - Which store?")).toBeVisible()

    // The first message arrives with round one, which opens in the Questions view; the sheet is answered there.
    await showChat(page)
    await expect(page.getByText("Two questions before the spec.")).toBeVisible()
    await expect(step(page, "resolve-tickets", "current")).toBeVisible()
    await page
      .getByRole("group", nav("View"))
      .getByRole("button", { name: /^Questions/ })
      .click()
    // 50, 51, 52, 55, 56: letter, label, id and consequence per option, Huh? and Note, at both widths.
    for (const width of [1440, 375]) {
      await page.setViewportSize({ width, height: 900 })
      await expectOption(questions, {
        letter: "A",
        label: "SQLite",
        id: "a",
        consequence: "One file, no server to run.",
      })
      await expectOption(questions, {
        letter: "B",
        label: "Files",
        id: "b",
        consequence: "Plain files, easy to diff.",
      })
      await expect(questions.getByRole("button", { name: "Huh?" })).toBeVisible()
      await expect(questions.getByRole("button", { name: "Note on question 8" })).toBeVisible()
    }
    await page.setViewportSize({ width: 1440, height: 900 })
    await questions.getByRole("button", { name: /SQLite/ }).click()
    await expect(questions.getByText("Q8b - Migrate at startup?")).toBeVisible()
    await expect(
      questions.getByRole("button", { name: "Yes", exact: true }),
    ).toHaveAccessibleDescription("Runs the step now.")
    await questions.getByRole("button", { name: "Huh?" }).click()
    await expect(questions.getByText("2 of 2 answered")).toBeVisible()
    // A round goes through the answer endpoint, so that is the request to hold open.
    const release = await holdRoute(page, "**/v1/sessions/answer")
    await page.getByRole("button", nav("Send answers")).click()
    await expect(page.getByRole("button", nav("Send answers"))).toBeDisabled()
    release()

    // The agent got the answers: the chat shows them as the person's message.
    await expect(page.getByText("Q8 - Which store?: SQLite").first()).toBeVisible()
    await expect(page.getByText(`Q8b - Migrate at startup?: ${HUH_MESSAGE}`).first()).toBeVisible()
    const cont = page.getByRole("button", { name: /^Continue/ })
    await expect(cont).toBeVisible()

    // Under load the run-end update can land after the first press ("the session changed"), so press again.
    // Round Q9 arrives with "A fresh round." and opens in the Questions view, which hides the chat.
    await expect(async () => {
      await cont.click({ timeout: 2000 })
      await expect(
        page.getByRole("group", nav("Questions")).getByText("Q9 - Keep going?"),
      ).toBeVisible({ timeout: 2000 })
    }).toPass()
    await showChat(page)
    await expect(page.getByText("A fresh round.")).toBeVisible()

    // The shared stepped-session model: the session reports flow design, and the Agents page never labels it Triage.
    // Continue and the fresh round above only come from the fake's gx-design turns, so the skill command is unchanged.
    let id = ""
    await expect
      .poll(async () => {
        const list = JSON.parse(await fixture.cli("agents", "list", "--json")) as {
          id: string
          flow?: string
          design?: boolean
        }[]
        const design = list.find((s) => s.design)
        id = design?.id ?? ""
        return design?.flow
      })
      .toBe("design")
    await page.evaluate((sid) => (location.hash = `#/agents/${sid}`), id)
    await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible()
    await expect(page.getByRole("img", nav("Triage"))).toHaveCount(0)
    await expect(page.locator("a[href^='#/triage/']")).toHaveCount(0)
  })
})

// The switches sit in the composer menu as checkbox items; the state is their checked state.
const composerMenu = (page: Page) => page.getByRole("button", nav("Composer menu"))
const autoSwitch = (page: Page, label: string, state: "on" | "off") =>
  page
    .getByRole("menu")
    .getByRole("menuitemcheckbox", { name: new RegExp(`^${label}`), checked: state === "on" })
const closeMenu = (page: Page) =>
  expect(async () => {
    await page.keyboard.press("Escape")
    await expect(page.getByRole("menu")).toHaveCount(0, { timeout: 1_000 })
  }).toPass({ timeout: 10_000 })
/** Opens the menu, reads whether Auto-advance is in `state`, and closes the menu. */
const autoIs = async (page: Page, state: "on" | "off") => {
  await composerMenu(page).click()
  const menu = page.getByRole("menu")
  await expect(menu).toBeVisible()
  const yes = await autoSwitch(page, "Auto-advance", state).isVisible()
  await closeMenu(page)
  return yes
}
const expectAuto = (page: Page, state: "on" | "off") =>
  expect.poll(() => autoIs(page, state)).toBe(true)
const flipAuto = async (page: Page, from: "on" | "off") => {
  await composerMenu(page).click()
  await autoSwitch(page, "Auto-advance", from).click()
  await closeMenu(page)
}

test.describe("14. Working row", () => {
  test("shows the step and ticket, then follows the step report", async ({ page, start }) => {
    const fixture = await start("design-working")
    await openDesign(page)
    await expect(ring(page)).toHaveAttribute("data-tone", "muted")
    await page.getByRole("button", nav("Start design session")).click()

    // The Working row is the header of the working card.
    const header = page.locator(WORKING_CARD).getByRole("status")
    const row = header.filter({ hasText: "Working:" })
    await expect(row).toHaveText(/Working: Resolve tickets · first/)
    // A busy turn with no round has no View group and no sheet; the ring runs with the comet.
    await expect(page.getByRole("group", nav("View"))).toHaveCount(0)
    await expect(page.getByRole("group", nav("Questions"))).toHaveCount(0)
    await expect(ring(page)).toHaveAttribute("data-tone", "running")
    await expect(page.getByTestId("page-header-actions").getByTestId("comet")).toBeVisible()

    const id = (await fixture.cli("agents", "list")).split("\t")[0].trim()
    await fixture.cliEnv({ GX_AGENT_SESSION: id }, "agent", "step", "spec")
    await expect(row).toHaveText(/Working: Spec/)

    // Esc opens the confirm with Stop focused and Esc closes it, on the Design page and on the session's Agents page.
    const confirm = page.getByRole("alertdialog", nav("Stop the agent?"))
    const confirmInterrupt = confirm.getByRole("button", { name: "Stop", exact: true })
    const escOpensAndCloses = async () => {
      await page.keyboard.press("Escape")
      await expect(confirm).toBeVisible()
      await expect(confirmInterrupt).toBeFocused()
      await page.keyboard.press("Escape")
      await expect(confirm).toHaveCount(0)
      await expect(header.filter({ hasText: /^Working/ })).toBeVisible()
    }
    await escOpensAndCloses()
    await page.evaluate((sid) => (location.hash = `#/agents/${sid}`), id)
    await expect(page.getByRole("link", nav("Open design page →"))).toBeVisible()
    await expect(header.filter({ hasText: /^Working/ })).toBeVisible()
    // gx drives this session, so there is no Stop pill until the composer is turned on.
    await turnOnComposer(page)
    await expect(page.getByRole("button", { name: "Stop", exact: true })).toBeEnabled()
    await escOpensAndCloses()
    await page.evaluate(() => (location.hash = "#/d/demo:design-epic"))
    await expect(row).toBeVisible()

    // The Stop pill confirms and the session leaves Working.
    await page.getByRole("button", { name: "Stop", exact: true }).click()
    await expect(confirm).toBeVisible()
    await confirmInterrupt.click()
    await expect(confirm).toHaveCount(0)
    await expect(row).toHaveCount(0)
    await expect(page.getByRole("button", { name: /^(Send|Continue)/ }).first()).toBeVisible()

    // A shell call in flight is a task, not Working row text.
    await start("agents-tools")
    await expect(card(page, "design-epic")).toBeVisible()
    await page.evaluate(() => (location.hash = "#/d/demo:design-epic"))
    // The one-line card shows the running task and no Working status row; the chevron opens the rows.
    await expect(header.filter({ hasText: "Working" })).toHaveCount(0)
    await expect(page.locator(`${WORKING_CARD}[data-tone]`)).toContainText("make test")
    await page.getByRole("button", { name: "Expand tasks" }).click()
    await expect(page.getByRole("list", nav("Tasks"))).toContainText("make test")
  })
})

test.describe("12. The auto-advance switch", () => {
  test("shows while working and idle; off, then on starts the countdown and a fresh round follows", async ({
    page,
    start,
  }) => {
    const fixture = await start("design", { autoAdvanceDelay: "3s" })
    await openDesign(page)
    await page.getByRole("button", nav("Start design session")).click()
    await expectAuto(page, "on")

    // The first press can land before the session settles, so press again until it holds.
    await expect(async () => {
      if (await autoIs(page, "on")) await flipAuto(page, "on")
      await expect.poll(() => autoIs(page, "off"), { timeout: 2000 }).toBe(true)
    }).toPass()

    const questions = page.getByRole("group", nav("Questions"))
    await questions.getByRole("button", { name: /SQLite/ }).click()
    await questions.getByRole("button", { name: /Yes/ }).click()
    await page.getByRole("button", nav("Send answers")).click()
    await expect(page.getByRole("button", { name: /^Continue/ })).toBeVisible()
    await expect(page.getByText(/Continuing in/)).toHaveCount(0)

    // Under load the run-end update can land after the first press ("the session changed"), so press again.
    await expect(async () => {
      if (await autoIs(page, "off")) await flipAuto(page, "off")
      await expect.poll(() => autoIs(page, "on"), { timeout: 2000 }).toBe(true)
    }).toPass()
    await expect(page.getByText(/Continuing in \ds/)).toBeVisible()
    await expect(page.getByRole("button", nav("Cancel"))).toBeVisible()

    // The countdown ends with no press: the fresh round follows the run end.
    await expect(questions.getByText("Q9 - Keep going?")).toBeVisible()
    await showChat(page)
    await expect(page.getByText("A fresh round.")).toBeVisible()
    // Progress still shows the step and the ring stays a Design after auto-advance.
    await expect(step(page, "resolve-tickets", "current")).toBeVisible()
    await expect(ring(page)).toBeVisible()

    // Auto-queue: the row is enabled and off; on, the Branch step starts "Queuing <epic> in Ns" and the epic is queued at its end.
    const queue = (on: "on" | "off") => autoSwitch(page, "Auto-queue", on)
    await composerMenu(page).click()
    await expect(queue("off")).toBeEnabled()
    // The triangle points at the button: its centre lies inside the button's span.
    // The working card has its own arrow, so read the menu's. Zag places it a frame after the menu opens.
    await expect(async () => {
      const button = await composerMenu(page).boundingBox()
      const tip = await page.getByRole("menu").locator("[data-part=arrow]").boundingBox()
      expect(button && tip).toBeTruthy()
      const tipMid = tip!.x + tip!.width / 2
      expect(tipMid).toBeGreaterThanOrEqual(button!.x)
      expect(tipMid).toBeLessThanOrEqual(button!.x + button!.width)
    }).toPass({ timeout: 5_000 })
    await queue("off").click()
    await closeMenu(page)
    await composerMenu(page).click()
    await expect(queue("on")).toBeVisible()
    await closeMenu(page)

    await fixture.cli("tickets", "set", "demo:design-epic", "--design-step", "branch")
    await expect(page.getByText(/Queuing design-epic in \ds/)).toBeVisible()
    await expect(page.getByRole("button", nav("Cancel auto-queue"))).toBeVisible()
    await expect.poll(() => fixture.cli("server", "queue", "items")).toContain("design-epic-impl")
    await expect(page.getByText(/Queuing design-epic in/)).toHaveCount(0)
  })
})

const isLive = (row: string) => !/exited/.test(row)
const rowId = (row: string) => row.split("\t")[0].trim()

// Stops the live session of `slug` through the CLI; its row is found by slug in `gx agents list`.
const stopSession = async (fixture: Fixture, slug: string) => {
  await expect
    .poll(async () => (await sessionRows(fixture, slug)).filter(isLive).length)
    .toBeGreaterThan(0)
  await fixture.cli("agents", "stop", rowId((await sessionRows(fixture, slug)).filter(isLive)[0]))
}

// The ⋯ menu's items; opening it is a click on the trigger.
const actionsMenu = async (page: Page) => {
  await page.getByTestId("page-header-actions").getByRole("button", nav("More actions")).click()
  return page.getByRole("menu", nav("More actions"))
}

test.describe("43. New session on a Design", () => {
  test("live asks first, a stopped card moves to Ready to design, the menu and the banner start a new session", async ({
    page,
    start,
  }) => {
    const fixture = await start("ready")
    const slug = "stopped-design"
    await startDesign(page, slug)
    await expect.poll(async () => (await sessionRows(fixture, slug)).length).toBe(1)
    const firstId = rowId((await sessionRows(fixture, slug))[0])

    // On a live session the menu asks first: Cancel starts nothing, OK starts a new session.
    const menu = await actionsMenu(page)
    const item = menu.getByRole("menuitem", { name: /^New session/ })
    await expect(item).toHaveAccessibleName("New session")
    const confirm = page.getByRole("alertdialog")
    await item.click()
    await expect(confirm.getByRole("button", { name: /^Cancel/ })).toBeFocused()
    await confirm.getByRole("button", { name: /^Cancel/ }).click()
    await expect(confirm).toHaveCount(0)
    await expect(async () => expect(await sessionRows(fixture, slug)).toHaveLength(1)).toPass({
      timeout: 2000,
    })

    // The session can flip state (Working to Idle) between the page's snapshot and the confirm. Wait
    // until the first session's state column in `gx agents list` is Idle, so the flip is over.
    await expect
      .poll(async () => {
        const row = (await sessionRows(fixture, slug)).find((r) => rowId(r) === firstId)
        return row?.split("\t")[1]
      })
      .toBe("idle")

    // A confirm the page took from a stale snapshot is refused with this text and starts nothing; only
    // then is the menu reopened and the confirm clicked again.
    const stale = "the session changed; review its current state"
    await actionsMenu(page)
    await menu.getByRole("menuitem", { name: /^New session/ }).click()
    await confirm.getByRole("button", { name: /^New session/ }).click()
    await expect(async () => {
      if ((await sessionRows(fixture, slug)).length >= 2) return
      await expect(confirm).toContainText(stale, { timeout: 2000 })
      await page.keyboard.press("Escape")
      await expect(confirm).toHaveCount(0)
      await actionsMenu(page)
      await menu.getByRole("menuitem", { name: /^New session/ }).click()
      await confirm.getByRole("button", { name: /^New session/ }).click()
    }).toPass({ timeout: 20_000 })
    await expect.poll(async () => (await sessionRows(fixture, slug)).length).toBe(2)
    const rows = await sessionRows(fixture, slug)
    expect(rows.find((r) => rowId(r) === firstId)).toMatch(/exited/)
    expect(rows.filter(isLive)).toHaveLength(1)

    // The stopped session's card moves to Ready to design as Not started with a Design button.
    await stopSession(fixture, slug)
    await openEpics(page)
    const ready = await section(page, "Ready to design")
    const stopped = ready.locator("[data-kind]").filter({ has: page.getByRole("link", nav(slug)) })
    await expect(stopped).toContainText("Not started")
    await expect(stopped.getByRole("button", nav("Design"))).toBeVisible()

    // On the stopped Design the ⋯ menu starts a new session and no form opens.
    await page.evaluate((s) => (location.hash = `#/d/demo:${s}`), slug)
    const failure = page.getByRole("region", nav("Session failure"))
    await expect(failure).toContainText("Session ended")
    const stoppedMenu = await actionsMenu(page)
    const fresh = stoppedMenu.getByRole("menuitem", { name: /^New session/ })
    await expect(fresh).toHaveAccessibleName("New session")
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect(page.getByRole("textbox", nav("Epic slug"))).toHaveCount(0)
    await fresh.click()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect.poll(async () => (await sessionRows(fixture, slug)).length).toBe(3)
    await expect(page).toHaveURL(new RegExp(`#/d/demo:${slug}$`))

    // A session that ends without a run-end: the failure banner starts a new one with no form.
    await stopSession(fixture, slug)
    await expect(failure).toContainText("Session ended")
    await failure.getByRole("button", nav("Restart")).click()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect(page.getByRole("textbox", nav("Epic slug"))).toHaveCount(0)
    await expect.poll(async () => (await sessionRows(fixture, slug)).length).toBe(4)

    // Delete appears once the session stops with the page open, and removes the epic from the CLI.
    await stopSession(fixture, slug)
    // The page has settled once the failure banner shows; a menu opened before that is remounted shut.
    await expect(failure).toContainText("Session ended")
    await actionsMenu(page)
    await expect(menu.getByRole("menuitem", { name: /^Delete design/ })).toBeVisible()
    await menu.getByRole("menuitem", { name: /^Delete design/ }).click()
    await confirm.getByRole("button", { name: /^Delete design/ }).click()
    await expect(page).toHaveURL(/#\/epics$/)
    await expect(fixture.cli("tickets", "show", `demo:${slug}`)).rejects.toBeTruthy()
  })
})

const longSummary =
  "Reach the sea by building a canal, a lock and a long harbour wall before the autumn storms. "
    .repeat(12)
    .trim()

// The server reads a new section a moment after the CLI wrote it, so the page is opened until it shows.
async function openEpicWithSummary(page: Page, fixture: Fixture, summary: string) {
  await fixture.cli("tickets", "section", "demo:design-epic", "Destination", summary)
  await expect(async () => {
    await page.evaluate(() => (location.hash = "#/epics"))
    await page.evaluate(() => (location.hash = "#/e/demo:design-epic"))
    await expect(page.getByRole("button", nav("Show full description"))).toBeVisible({
      timeout: 1000,
    })
  }).toPass()
}

test("Header shape: Design and Epic share the left edge and row at 1440px, and neither scrolls sideways at 375px", async ({
  page,
  start,
}) => {
  const fixture = await start("design")
  await openEpicWithSummary(page, fixture, "A short destination.")
  const edges = async () => {
    const title = page.getByRole("heading", { level: 1 })
    await expect(title).toBeVisible()
    return { title: (await title.boundingBox())! }
  }
  const epic = await edges()
  await page.evaluate(() => (location.hash = "#/d/demo:design-epic"))
  await expect(page.getByRole("button", nav("Start design session"))).toBeVisible()
  // Retried: the first read can still be the old Epic heading or an unsettled layout.
  await expect(async () => {
    const design = await edges()
    expect(design.title.x).toBeCloseTo(epic.title.x, 0)
    // The two pages' containers differ by a sub-pixel or a border, so the row may sit 1px apart.
    expect(Math.abs(design.title.y - epic.title.y)).toBeLessThanOrEqual(1)
  }).toPass()

  await page.setViewportSize({ width: 375, height: 812 })
  const sideways = () =>
    page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
  await expect.poll(sideways).toBe(false)
  await page.evaluate(() => (location.hash = "#/e/demo:design-epic"))
  await expect(page.getByRole("button", nav("Show full description"))).toBeVisible()
  await expect.poll(sideways).toBe(false)

  // Last step: a long description's popover stays inside the 375x812 viewport.
  await fixture.cli("tickets", "section", "demo:design-epic", "Destination", longSummary)
  const popover = page.getByTestId("description-popover")
  await expect(async () => {
    await page.evaluate(() => (location.hash = "#/epics"))
    await page.evaluate(() => (location.hash = "#/e/demo:design-epic"))
    await page.getByRole("button", nav("Show full description")).click({ timeout: 1000 })
    await expect(popover).toContainText(/storms\..*storms\./, { timeout: 1000 })
  }).toPass()
  const box = (await popover.boundingBox())!
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(375)
  expect(box.y + box.height).toBeLessThanOrEqual(812)
})
