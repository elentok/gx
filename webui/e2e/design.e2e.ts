import type { Page } from "@playwright/test"
import {
  card,
  epicsButton,
  expect,
  holdRoute,
  nav,
  openEpics,
  renderedText,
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

test.describe("9. Design progress to the end", () => {
  const steps = ["spec", "review", "grill-findings", "create-tickets", "branch", "done"]

  // The link shows only at Branch and Done, at the top of the Chat region.
  const expectImplLink = async (page: Page, name: string) => {
    const link = page
      .getByRole("region", nav("Chat"))
      .getByRole("link", { name: /^Open implementation epic/ })
    const linked = name === "branch" || name === "done"
    await expect(link).toHaveCount(linked ? 1 : 0)
    if (!linked) return
    const region = (await page.getByRole("region", nav("Chat")).boundingBox())!
    expect((await link.boundingBox())!.y - region.y).toBeLessThan(80)
  }

  test("1440px: the Progress region and the ring show each step in turn", async ({
    page,
    start,
  }) => {
    const fixture = await start("design")
    await page.setViewportSize({ width: 1440, height: 900 })

    // The Epic page ring is the reference for the label.
    await expect(card(page, "design-epic")).toBeVisible()
    await page.evaluate(() => (location.hash = "#/e/demo:design-epic"))
    // innerText does not wait: under load it read the ring before its label rendered.
    await expect(ring(page)).toHaveText(/%\s*$/)
    const epicLabel = (await renderedText(ring(page))).trim()

    await page.evaluate(() => (location.hash = "#/epics"))
    await openDesign(page)
    const badge = ring(page)
    await expect(badge.getByRole("img", nav("Design"))).toBeVisible()
    const ringBox = (await badge.boundingBox())!
    const nameBox = (await page.getByRole("heading", { level: 1 }).boundingBox())!
    // The header's ring sits in the actions, level with the title and before the ⋯ button.
    const moreBox = (await page
      .getByTestId("page-header-actions")
      .getByRole("button", nav("More actions"))
      .boundingBox())!
    expect(ringBox.x).toBeGreaterThanOrEqual(nameBox.x + nameBox.width)
    expect(ringBox.x + ringBox.width).toBeLessThanOrEqual(moreBox.x)
    expect(
      Math.abs(ringBox.y + ringBox.height / 2 - (nameBox.y + nameBox.height / 2)),
    ).toBeLessThan(nameBox.height)
    await expect(badge).toContainText(epicLabel)
    await expect(badge).toHaveAttribute("data-tone", "muted")

    // Round one up: waiting, no comet. The Chat view has the link region the loop below reads.
    await page.getByRole("button", nav("Start design session")).click()
    await expect(page.getByRole("group", nav("Questions"))).toBeVisible()
    await expect(badge).toHaveAttribute("data-tone", "waiting")
    await expect(page.getByTestId("comet")).toHaveCount(0)
    await showChat(page)
    await expectImplLink(page, "resolve-tickets")

    for (const [i, name] of steps.entries()) {
      await fixture.cli("tickets", "set", "demo:design-epic", "--design-step", name)
      const state = name === "done" ? "done" : "current"
      await expect(step(page, name, state)).toBeVisible()
      await expect(step(page, steps[i - 1] ?? "resolve-tickets", "done")).toBeVisible()
      await expectImplLink(page, name)
    }
    for (const s of ["chart", ...steps]) await expect(step(page, s, "done")).toBeVisible()
    await expect(badge).toHaveAttribute("data-tone", "done")
  })
})

// Starts the session and answers round one, ending at the run-end line.
const answerFirstRound = async (page: Page) => {
  await openDesign(page)
  await page.getByRole("button", nav("Start design session")).click()
  const questions = page.getByRole("group", nav("Questions"))
  await questions.getByRole("button", { name: /SQLite/ }).click()
  await questions.getByRole("button", { name: /Yes/ }).click()
  await page.getByRole("button", nav("Send answers")).click()
}

// The Auto button names each switch's state; the switches sit in the popover it opens.
const autoButton = (page: Page, state: "on" | "off") =>
  page.getByRole("button", { name: new RegExp(`^Auto: Auto-advance ${state}`) })
const flipAuto = async (page: Page, from: "on" | "off") => {
  await autoButton(page, from).click()
  await page
    .getByRole("dialog", nav("Auto"))
    .getByRole("switch", { name: `Auto-advance ${from}` })
    .click()
  await page.keyboard.press("Escape")
}

test.describe("11. Auto-advance, cancel", () => {
  // "Nothing is sent after Cancel" is proven in server/sessions/prompt/promptflows
  // (TestAutoAdvance_StopsTheCountdown/Cancel): the countdown is gone, so it cannot fire.
  test("Cancel stops the send and Continue stays", async ({ page, start }) => {
    await start("design", { autoAdvanceDelay: "5s" })
    await answerFirstRound(page)

    await page.getByRole("button", nav("Cancel")).click()
    await expect(page.getByText(/Continuing in/)).toHaveCount(0)
    await expect(page.getByRole("button", { name: /^Continue/ })).toBeVisible()
  })
})

test.describe("13. Defaulted questions", () => {
  test("an all-defaulted round: one Accept these defaults card and a grilling Actionable", async ({
    page,
    start,
  }) => {
    const fixture = await start("design-defaulted", { autoAdvanceDelay: "1h" })
    await openDesign(page)
    await page.getByRole("button", nav("Start design session")).click()

    const questions = page.getByRole("group", nav("Questions"))
    await expect(questions.getByText("Q12 - Accept these defaults?")).toBeVisible()
    await expect(questions.getByRole("button", { name: /^Question \d/ })).toHaveCount(1)
    await showChat(page)
    await expect(page.getByText("Q10: keep the current store.")).toBeVisible()
    await expect
      .poll(async () => /"grilling":\s*true/.test(await fixture.cli("agents", "list", "--json")))
      .toBe(true)
  })
})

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

    // Esc opens the confirm with Interrupt focused and Esc closes it, on the Design page and on the session's Agents page.
    const confirm = page.getByRole("alertdialog", nav("Interrupt the agent?"))
    const confirmInterrupt = confirm.getByRole("button", { name: "Interrupt", exact: true })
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
    // gx drives this session, so there is no Interrupt until the composer is turned on.
    await turnOnComposer(page)
    await expect(page.getByRole("button", { name: "Interrupt", exact: true })).toBeEnabled()
    await escOpensAndCloses()
    await page.evaluate(() => (location.hash = "#/d/demo:design-epic"))
    await expect(row).toBeVisible()

    // The Interrupt button confirms and the session leaves Working.
    await page.getByRole("button", { name: "Interrupt", exact: true }).click()
    await expect(confirm).toBeVisible()
    await confirmInterrupt.click()
    await expect(confirm).toHaveCount(0)
    await expect(row).toHaveCount(0)
    await expect(page.getByRole("button", { name: /^(Send|Continue)/ }).first()).toBeVisible()

    // A shell call in flight is a task, not Working row text.
    await start("agents-tools")
    await expect(card(page, "design-epic")).toBeVisible()
    await page.evaluate(() => (location.hash = "#/d/demo:design-epic"))
    await expect(header.filter({ hasText: "Working" })).not.toContainText("running shell")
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
    await expect(autoButton(page, "on")).toBeVisible()

    await flipAuto(page, "on")
    await expect(autoButton(page, "off")).toBeVisible()

    const questions = page.getByRole("group", nav("Questions"))
    await questions.getByRole("button", { name: /SQLite/ }).click()
    await questions.getByRole("button", { name: /Yes/ }).click()
    await page.getByRole("button", nav("Send answers")).click()
    await expect(page.getByRole("button", { name: /^Continue/ })).toBeVisible()
    await expect(page.getByText(/Continuing in/)).toHaveCount(0)

    // Under load the run-end update can land after the first press ("the session changed"), so press again.
    await expect(async () => {
      if (await autoButton(page, "off").isVisible()) await flipAuto(page, "off")
      await expect(autoButton(page, "on")).toBeVisible({ timeout: 2000 })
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
    const queueName = (on: "on" | "off") => `Auto-queue ${on}`
    const queueButton = (on: "on" | "off") =>
      page.getByRole("button", { name: new RegExp(`^Auto: .*Auto-queue ${on}$`) })
    await page.getByRole("button", { name: /^Auto:/ }).click()
    const menu = page.getByRole("dialog", nav("Auto"))
    await expect(menu.getByRole("switch", { name: queueName("off") })).toBeEnabled()
    await menu.getByRole("switch", { name: queueName("off") }).click()
    await page.keyboard.press("Escape")
    await expect(queueButton("on")).toBeVisible()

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

    await actionsMenu(page)
    await menu.getByRole("menuitem", { name: /^New session/ }).click()
    await confirm.getByRole("button", { name: /^New session/ }).click()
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
    await failure.getByRole("button", nav("New session")).click()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect(page.getByRole("textbox", nav("Epic slug"))).toHaveCount(0)
    await expect.poll(async () => (await sessionRows(fixture, slug)).length).toBe(4)
  })
})

test.describe("45. Delete design", () => {
  test("appears when the session stops with the page open, and Delete removes the design", async ({
    page,
    start,
  }) => {
    const fixture = await start("ready")
    await startDesign(page, "delete-me")
    const menu = await actionsMenu(page)
    const del = menu.getByRole("menuitem", { name: /^Delete design/ })
    await expect(menu.getByRole("menuitem", { name: /^New session/ })).toBeVisible()
    await expect(del).toHaveCount(0)
    // Escape goes to the menu once focus is inside it.
    await expect.poll(() => menu.evaluate((el) => el.contains(document.activeElement))).toBe(true)
    await page.keyboard.press("Escape")
    await expect(menu).toHaveCount(0)

    await stopSession(fixture, "delete-me")
    // The page has settled once the failure banner shows; a menu opened before that is remounted shut.
    await expect(page.getByRole("region", nav("Session failure"))).toBeVisible()
    await actionsMenu(page)
    await expect(del).toBeVisible()

    await del.click()
    const dialog = page.getByRole("alertdialog")
    await expect(page.getByText("Delete this design?")).toHaveCount(0)
    await expect(dialog.getByRole("button", { name: /^Cancel/ })).toBeFocused()
    await dialog.getByRole("button", { name: /^Cancel/ }).click()
    await expect(dialog).toHaveCount(0)
    await actionsMenu(page)
    await expect(del).toBeVisible()

    await del.click()
    const release = await holdRoute(page, "**/v1/designs/delete")
    const confirm = dialog.getByRole("button", { name: /^Delete design/ })
    await confirm.click()
    await expect(confirm).toBeDisabled()
    release()
    await expect(page).toHaveURL(/#\/epics$/)
    await expect(page.locator("[data-main-heading]")).toBeFocused()
    await expect(card(page, "delete-me")).toHaveCount(0)
    await expect(fixture.cli("tickets", "show", "demo:delete-me")).rejects.toBeTruthy()

    await startDesign(page, "delete-me")
  })
})

test("50. Design epic page", async ({ page, start }) => {
  // design-hold keeps the first design turn busy, so the ring stays running until the test ends.
  const fixture = await start("design-hold")
  const summary =
    "Reach the sea by building a canal, a lock and a long harbour wall before the autumn storms."
  await fixture.cli("tickets", "section", "demo:design-epic", "Destination", summary)
  // The server reads the new section a moment after the CLI wrote it, so the page is opened until it shows.
  await expect(async () => {
    await page.evaluate(() => (location.hash = "#/epics"))
    await page.evaluate(() => (location.hash = "#/e/demo:design-epic"))
    await expect(page.getByText(summary, nav(summary))).toBeVisible({ timeout: 1000 })
  }).toPass()
  const epicRing = page.getByTestId("page-header-actions").locator("[data-kind]")

  // Before a session the ring is muted and the stats line names the step, with a time and no cost.
  await expect(epicRing).toHaveAttribute("data-tone", "muted")
  await expect(epicRing).toHaveText(/%$/)
  await expect(page.getByText(summary, nav(summary))).toBeVisible()
  const stats = page.getByTestId("stats-line")
  await expect(stats).toHaveText(/^Resolve tickets/)
  await expect(stats).not.toContainText("$")
  await expect(stats).toContainText("2m")
  await expect(page.getByRole("link", { name: /^01 first .*implement.* ready$/ })).toBeVisible()
  await expect(page.getByRole("link", { name: /^02 second .*implement.* after 01$/ })).toBeVisible()
  const timed = page.getByRole("link", { name: /03 timed/ })
  await expect(timed).toContainText("2m")
  await expect(timed).not.toContainText("$")

  await page.getByRole("button", nav("Start design session")).click()
  // The sidebar's Design row opens the Design page; the header link goes to the design epic.
  await expect(page).toHaveURL(/#\/d\/demo:design-epic$/)
  await expect(page.getByRole("link", { name: /^design-epic\b/ }).first()).toHaveAttribute(
    "href",
    "#/d/demo:design-epic",
  )
  await page.getByTestId("page-header-actions").getByRole("button", nav("More actions")).click()
  await page.getByRole("menuitem", { name: "Open design epic" }).click()
  await expect(page).toHaveURL(/#\/e\/demo:design-epic$/)
  // The epic page is reopened for the ring; the Design page has no ring.
  await page.evaluate(() => (location.hash = "#/e/demo:design-epic"))
  await expect(epicRing).toHaveAttribute("data-tone", "running")
  await expect(epicRing.getByTestId("comet")).toBeVisible()
  // A live session makes a design ticket's meta read "<type> · running" and adds a time.
  await fixture.cli("tickets", "set", "demo:design-epic/01", "--status", "claimed")
  // The server reads the claim a moment after the CLI wrote it, so the page is opened until it shows.
  await expect(async () => {
    await page.evaluate(() => (location.hash = "#/epics"))
    await page.evaluate(() => (location.hash = "#/e/demo:design-epic"))
    await expect(
      page.getByRole("link", { name: /01 first implement · running · \d+[smh]$/ }),
    ).toBeVisible({ timeout: 1000 })
  }).toPass()

  // Last step: a second start() moves the page to the new fixture's origin.
  await retroLinkSteps(page, await start("retro-links"))
})

// The Retro buttons of the live and archived epic pages, over the retro-links scenario.
async function retroLinkSteps(page: Page, fixture: Fixture) {
  const open = async (hash: string, epic: string) => {
    await page.evaluate((h) => (location.hash = h), hash)
    await expect(page.getByRole("heading", { level: 1, name: epic, exact: true })).toBeVisible()
  }
  const retroButtons = page.getByRole("button", { name: /retro/i })
  // The button's label is the Retro's state, and it opens the Retro's ticket page.
  const opensRetro = async (hash: string, epic: string, label: string, ticket: string) => {
    await open(hash, epic)
    await page.getByRole("button", nav(label)).click()
    await expect(page).toHaveURL(new RegExp(`#/t/${ticket}$`))
  }

  await opensRetro("#/e/demo:rl-queued", "rl-queued", "Retro: queued", "demo:one-offs/03")
  await opensRetro("#/e/demo:rl-running", "rl-running", "Retro: running", "demo:one-offs/02")
  await opensRetro("#/e/demo:rl-needs-you", "rl-needs-you", "Retro: needs you", "demo:one-offs/01")
  await opensRetro("#/e/demo:rl-done", "rl-done", "Retro: done", "demo:one-offs/07")
  await open("#/e/demo:rl-skipped", "rl-skipped")
  await expect(page.getByRole("button", nav("Retro: skipped"))).toBeDisabled()
  await open("#/e/demo:rl-none", "rl-none")
  await expect(retroButtons).toHaveCount(0)

  // A second run, a done Retro of a later cancelled one, Retros off, and a reused epic name.
  await opensRetro("#/e/demo:rl-rerun", "rl-rerun", "Retro: queued", "demo:one-offs/10")
  await opensRetro("#/e/demo:rl-dropped", "rl-dropped", "Retro: done", "demo:one-offs/11")
  await opensRetro("#/e/quiet:rl-quiet", "rl-quiet", "Retro: done", "quiet:one-offs/01")
  await opensRetro("#/e/demo:rl-reused", "rl-reused", "Retro: done", "demo:one-offs/13")
  await opensRetro("#/archive/demo:rl-reused", "rl-reused", "Retro: done", "demo:one-offs/14")

  await open("#/archive/demo:rl-archived", "rl-archived")
  await expect(retroButtons).toHaveText(["Design retro: done", "Implementation retro: done"])

  // Cancelling the draft Retro frees its epic for Archive.
  await opensRetro(
    "#/e/demo:rl-cleanup-draft",
    "rl-cleanup-draft",
    "Retro: needs you",
    "demo:one-offs/06",
  )
  await page
    .getByRole("form", nav("Recovery actions"))
    .getByRole("button", nav("Cancel run"))
    .click()
  const cancel = page.getByRole("alertdialog", { name: /^Cancel run of / })
  await cancel.getByRole("button", { name: /^Cancel run/ }).click()
  await expect(cancel).toHaveCount(0)
  await expect
    .poll(() => fixture.cli("tickets", "show", "demo:one-offs/06"))
    .toContain("status: cancelled")
  await open("#/e/demo:rl-cleanup-draft", "rl-cleanup-draft")
  await expect(page.getByRole("button", nav("Retro: skipped"))).toBeDisabled()
  await page.getByTestId("page-header-actions").getByRole("button", nav("More actions")).click()
  await page.getByRole("menuitem", nav("Archive")).click()
  await page
    .getByRole("alertdialog", nav("Archive rl-cleanup-draft"))
    .getByRole("button", { name: /^Archive/ })
    .click()
  await open("#/archive/demo:rl-cleanup-draft", "rl-cleanup-draft")
  await expect(page.getByTestId("archived-stamp")).toBeVisible()
}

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
})

test("Epic description popover: click, Enter, Space and Escape, and it stays inside the viewport at 375px", async ({
  page,
  start,
}) => {
  const fixture = await start("design")
  await openEpicWithSummary(page, fixture, longSummary)
  const button = page.getByRole("button", nav("Show full description"))
  const popover = page.getByTestId("description-popover")
  for (const open of [
    () => button.click(),
    () => button.press("Enter"),
    () => button.press("Space"),
  ]) {
    await open()
    await expect(popover).toBeVisible()
    // Zag arms its Escape listener a frame after the popover mounts, so a first press may be missed.
    await expect(async () => {
      await page.keyboard.press("Escape")
      await expect(popover).toHaveCount(0, { timeout: 500 })
    }).toPass()
  }

  await page.setViewportSize({ width: 375, height: 812 })
  await button.click()
  await expect(popover).toBeVisible()
  const box = (await popover.boundingBox())!
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(375)
  expect(box.y + box.height).toBeLessThanOrEqual(812)
})

test.describe("46. gx designs open and delete", () => {
  test("open refuses an existing epic, delete removes an uncharted design and refuses a charted one", async ({
    start,
  }) => {
    const fixture = await start("design")
    const open = () =>
      fixture.cli("designs", "open", "cli-del", "--idea", "x", "--project", "demo", "--json")
    await open()
    expect(await fixture.cli("tickets", "show", "demo:cli-del")).toContain("kind: map")

    // With --json a refusal is printed as JSON; the exit code may or may not be non-zero.
    const exists = await open().catch(
      (err: { stdout?: string; stderr?: string }) => `${err.stdout}${err.stderr}`,
    )
    expect(exists).toContain("epic-exists")

    await stopSession(fixture, "cli-del")
    await fixture.cli("designs", "delete", "demo:cli-del")
    await expect(fixture.cli("tickets", "show", "demo:cli-del")).rejects.toBeTruthy()

    const refused = await fixture.cli("designs", "delete", "demo:design-epic").then(
      () => undefined,
      (err: { stdout?: string; stderr?: string }) => `${err.stdout}${err.stderr}`,
    )
    expect(refused).toContain("not-uncharted")
    await fixture.cli("tickets", "show", "demo:design-epic")
  })
})
