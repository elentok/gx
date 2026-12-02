import { appendFile, writeFile } from "node:fs/promises"
import type { Page } from "@playwright/test"
import type { EpicList } from "../src/generated/server"
import { expect, type Fixture, nav, test } from "./fixture"
import { go } from "./agentsKit"

const DESIGN = "#/d/demo:design-epic"
const WAITING = "Show writer rows under Create tickets"

const status = (page: Page) => page.getByRole("region", nav("Writer status"))
const writer = (page: Page, n: number) => status(page).getByRole("region", nav(`writer ${n}`))
const row = (page: Page, n: number, title: string) =>
  writer(page, n).getByRole("row", { name: title })

const PLANNING = "Planning tickets"

const PLAN = `tickets:
  - {slug: first, title: First part, window: 40000}
  - {slug: second, title: Second part, window: 40000}
`

/** Nothing is drafted yet: the page shows one Planning row until `draft` writes a manifest. */
async function planningThenCards(page: Page, fixture: Fixture, planPath: string) {
  const views = page.getByRole("group", nav("Writing view"))
  const planning = status(page).getByText(PLANNING)
  await go(page, DESIGN)
  await expect(planning).toBeVisible()
  await expect(views).toBeVisible()
  await expect(page.getByRole("region", nav("Progress")).getByText(PLANNING)).toBeVisible()
  const listed = JSON.parse(await fixture.cli("server", "epics", "--json")) as EpicList
  expect(listed.epics).toContainEqual(
    expect.objectContaining({ address: "demo:design-epic", status_words: `${PLANNING}...` }),
  )
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(planning).toBeVisible()
  await expect(views).toBeVisible()

  // The final reload count only reads the last fixture's origin; a reload would drop this mark.
  await page.evaluate(() => Object.assign(window, { notReloaded: true }))
  await writeFile(planPath, PLAN)
  await fixture.cliInputIn(
    fixture.repo,
    {},
    "",
    "tickets",
    "draft",
    "demo:design-epic-impl",
    "--plan",
    planPath,
  )
  await expect(status(page).getByRole("region", nav("Main agent"))).toContainText("First part")
  await expect(planning).toBeHidden()
  expect(await page.evaluate(() => "notReloaded" in window)).toBe(true)
}

/** An open round adds the Questions view and opens it; the sent answer goes back to Status. */
async function questionThenStatus(page: Page) {
  const views = page.getByRole("group", nav("Writing view"))
  await go(page, DESIGN)
  await expect(views.getByRole("button")).toHaveText(["Status", "Questions (0 of 1)", "Chat"])
  await expect(views.getByRole("button", nav("Questions (0 of 1)"))).toHaveAttribute(
    "aria-pressed",
    "true",
  )
  await expect(page.getByRole("region", nav("Chat"))).toContainText(
    "5 of 14 written · 2 refused · 3 writers running",
  )
  const sheet = page.getByRole("group", nav("Questions"))
  await sheet.getByRole("button", { name: "Store it beside the map" }).click()
  const sent = page.waitForResponse("**/v1/sessions/answer")
  await page.getByRole("button", nav("Send answers")).click()
  expect((await sent).ok()).toBe(true)
  await expect(status(page).getByRole("region")).toHaveCount(3)
  await expect(views.getByRole("button", nav("Status"))).toHaveAttribute("aria-pressed", "true")
}

// Why a flow: the writer cards come from real `draft` and `draft submit` runs and the server's reading of the
// subagent transcripts, both have to reach the open page, and the 390px form is real layout.
// DesignPage.test.tsx and the Go server tests cover each side alone and cannot see them together.
test("242. Ticket writers' status", async ({ page, start }, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await planningThenCards(
    page,
    await start("ticket-writers", { shape: "planning" }),
    testInfo.outputPath("plan.yaml"),
  )

  await page.setViewportSize({ width: 1440, height: 900 })
  const fixture = await start("ticket-writers", { shape: "writing" })
  // The text listing has no step column; the JSON row names it.
  const listed = JSON.parse(await fixture.cli("server", "epics", "--json")) as EpicList
  expect(listed.epics).toContainEqual(
    expect.objectContaining({ address: "demo:design-epic", progress_step: "create-tickets" }),
  )

  // 1. One card per writer, the totals line and the sidebar count.
  await go(page, DESIGN)
  await expect(status(page).getByRole("region")).toHaveCount(3)
  await expect(status(page).getByText("5 of 14 written · 2 refused")).toBeVisible()
  const progress = page.getByRole("region", nav("Progress"))
  await expect(progress.getByText("5 of 14 written")).toBeVisible()
  await expect(writer(page, 1)).toContainText("2 of 5")
  await expect(writer(page, 2)).toContainText("2 of 5")
  await expect(writer(page, 2)).toContainText("07-writer-rows.md")
  await expect(writer(page, 3)).toContainText("1 of 4")
  await expect(writer(page, 2).getByRole("columnheader")).toHaveText(["#", "Ticket", "State"])
  await expect(row(page, 2, WAITING).getByRole("cell")).toHaveText(["07", WAITING, "waiting"])

  // 2. A hand-in reaches the open page; the fixture fails the flow on a reload.
  await fixture.cliInputIn(
    fixture.repo,
    {},
    "",
    "tickets",
    "draft",
    "submit",
    "demo:design-epic-impl",
    "writer-rows",
  )
  await expect(row(page, 2, WAITING).getByRole("cell")).toHaveText(["07", WAITING, "written"])
  await expect(writer(page, 2)).toContainText("3 of 5")
  await expect(status(page).getByText("6 of 14 written · 2 refused")).toBeVisible()
  await expect(progress.getByText("6 of 14 written")).toBeVisible()

  // 3. A writer's name opens its subagent transcript, and the way back returns to the cards.
  await writer(page, 1).getByRole("link", nav("writer 1 ↗")).click()
  await expect(page).toHaveURL(/\/subagents\/[^/?]+\?from=/)
  await expect(page.getByRole("heading", { level: 1, ...nav("writer 1") })).toBeVisible()
  await page.getByRole("link", nav("← Back to parent chat")).click()
  await expect(status(page).getByRole("region")).toHaveCount(3)

  // 4. Chat swaps the cards for the chat, and Status brings them back.
  const views = page.getByRole("group", nav("Writing view"))
  await views.getByRole("button", nav("Chat")).click()
  await expect(page.getByRole("form", nav("Composer"))).toBeVisible()
  await expect(status(page)).toBeHidden()
  await views.getByRole("button", nav("Status")).click()
  await expect(status(page).getByRole("region")).toHaveCount(3)
  await expect(page.getByRole("form", nav("Composer"))).toBeHidden()

  // 5. Phone: no column headers, the state sits under the title, nothing scrolls sideways.
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(writer(page, 2).getByRole("columnheader")).toHaveCount(0)
  await expect(row(page, 2, WAITING).getByRole("cell")).toHaveText(["07", `${WAITING}written`])
  const sideways = () =>
    page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
  expect(await sideways()).toBe(false)
  await page.getByRole("button", nav("Show progress steps")).click()
  await expect(page.getByRole("dialog").getByText("6 of 14 written")).toBeVisible()

  await page.setViewportSize({ width: 1440, height: 900 })
  await start("ticket-writers", { shape: "question" })
  await questionThenStatus(page)
})

/** Writer 1 makes one more tool call, now by the page's clock. */
async function writerCalls(page: Page, fixture: Fixture) {
  const timestamp = await page.evaluate(() => new Date().toISOString())
  await appendFile(
    fixture.taskFiles["toolu_writer_1-file"],
    `${JSON.stringify({
      type: "assistant",
      isSidechain: true,
      timestamp,
      message: {
        id: "msg_next",
        role: "assistant",
        content: [{ type: "tool_use", id: "toolu_next", name: "Bash", input: { command: "ls" } }],
      },
    })}\n`,
  )
}

async function failedWriters(page: Page) {
  await go(page, DESIGN)
  await expect(status(page).getByRole("region")).toHaveCount(3)
  await expect(status(page).getByText("10 of 14 written · 3 not written")).toBeVisible()
  await expect(writer(page, 2)).toContainText("failed · 6m 28s")
  await expect(writer(page, 2)).toContainText("Stopped with 3 tickets not written.")
  await expect(row(page, 2, WAITING).getByRole("cell")).toHaveText([
    "07",
    WAITING,
    "not written · 2 problems",
  ])
  await expect(writer(page, 2).getByRole("cell", nav("not written"))).toHaveCount(2)
  await expect(writer(page, 1)).toContainText("4 of 5")
  await expect(writer(page, 3)).toContainText("4 of 4")
  await expect(writer(page, 3)).toContainText("7m 44s")
}

/** Writer 2 was spawned twice and writer 3 never: one card each, and a quiet writer is running. */
async function waitingAndQuietWriters(page: Page, fixture: Fixture) {
  await go(page, DESIGN)
  await expect(status(page).getByRole("region")).toHaveCount(3)
  await expect(writer(page, 3)).toContainText("Waiting")
  await expect(writer(page, 3).getByRole("row")).toHaveCount(5)
  await expect(writer(page, 2)).toContainText("Last activity 10 min ago")
  await expect(writer(page, 1)).toContainText("Last activity 30 min ago")
  await expect(writer(page, 1)).not.toContainText("failed ·")
  await expect(page.getByRole("button", { name: /stop/i })).toHaveCount(0)

  await page.clock.fastForward("02:00")
  await expect(writer(page, 1)).toContainText("Last activity 32 min ago")
  await writerCalls(page, fixture)
  // The page reads it on the working main session's next transcript event.
  await expect(writer(page, 1)).toContainText(/Last activity [01] min ago/)
}

async function codexWriters(page: Page) {
  const card = (name: string) => status(page).getByRole("region", nav(name))
  await go(page, DESIGN)
  await expect(status(page).getByRole("region")).toHaveCount(7)
  await expect(card("writer_1")).toContainText("Last activity")
  await expect(card("writer 4")).toContainText("Waiting")
  await expect(card("writer_5")).toContainText("2 of 2")
  await expect(card("writer_6")).toContainText("Stopped with 1 ticket not written.")
}

// Why a flow: these states come from the server's reading of real subagent files, and the open page has
// to read a running card's age again. DesignPage.test.tsx and the Go tests cover each side alone.
test("243. Ticket writers that failed, wait or run on Codex", async ({ page, start }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await start("ticket-writers", { shape: "failed" })
  await failedWriters(page)

  // The clock goes in before the load, so the card's timer is a fake one too.
  await page.clock.install()
  await waitingAndQuietWriters(page, await start("ticket-writers", { shape: "waiting" }))

  await start("ticket-writers", { shape: "codex" })
  await codexWriters(page)
})
