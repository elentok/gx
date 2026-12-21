import { appendFileSync } from "node:fs"
import type { Locator, Page } from "@playwright/test"
import { card, expect, test } from "./fixture"
import { appendSubagentCall, chatOf, go, sessions, sidebar, WORKING_CARD } from "./agentsKit"

const list = (scope: Page | Locator) => scope.getByRole("list", { name: "Tasks" })
const rows = (scope: Page | Locator) => list(scope).getByRole("listitem")
const rowOf = (scope: Page | Locator, label: string) =>
  rows(scope).filter({ hasText: label }).first()
/** The elapsed text is the last cell of a row's first line, a button or a plain box. */
const elapsed = (page: Page, label: string) =>
  rowOf(page, label).locator(":scope > :first-child > span").last()
const noSideScroll = (page: Page) =>
  expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth))
    .toBe(false)

const workingRow = (page: Page) => page.getByRole("status").filter({ hasText: /^Working/ })

/** Open the card with its chevron (it starts as one line), the way a person reaches every row. */
async function expandCard(scope: Page | Locator) {
  const chevron = scope.getByRole("button", { name: /^(Expand|Collapse) tasks$/ })
  await expect(chevron).toBeVisible()
  if ((await chevron.getAttribute("aria-expanded")) !== "true") await chevron.click()
  await expect(chevron).toHaveAccessibleName("Collapse tasks")
  await expect(chevron).toHaveAttribute("aria-expanded", "true")
}

// Why a flow: a real server round trip from the fixture's transcripts and rollouts to the chat read to the page,
// the same rows on two pages, a real clock ticking and real layout at 390px. WorkingCard.test.tsx (vitest) covers
// order, marks, formats, tick, details and command alone and cannot see those. The group lifecycle is a server
// rule, asserted by the Go tests of the assembler and readers.
test("208. Task list", async ({ page, start }) => {
  test.setTimeout(180_000)
  // Claude shape: the same list on the Design page and the Agents page.
  const fixture = await start("bg-progress", { shape: "claude" })
  const claude = (await sessions(fixture)).find((s) => s.harness !== "codex")!
  const pages = [`#/d/demo:design-epic`, `#/agents/${claude.id}`]
  let first: (string | null | undefined)[] = []
  for (const hash of pages) {
    await go(page, hash)
    if (first.length === 0) {
      // A fresh chat opens as one line: "4 running" and no list. The chevron opens every row and closes them again,
      // and a failed task tints the card paused.
      const chevron = page.getByRole("button", { name: /^(Expand|Collapse) tasks$/ })
      await expect(chevron).toHaveAccessibleName("Expand tasks")
      await expect(chevron).toHaveAttribute("aria-expanded", "false")
      await expect(list(page)).toHaveCount(0)
      // The Design page also holds the composer's own working-card part, so pick the one with a tone.
      const root = page.locator(`${WORKING_CARD}[data-tone]`)
      await expect(root).toContainText("4 running")
      await expect(root).toHaveAttribute("data-tone", "paused")
      await chevron.click()
      await expect(chevron).toHaveAccessibleName("Collapse tasks")
      await expect(rows(page)).toHaveCount(7)
      await chevron.click()
      await expect(list(page)).toHaveCount(0)
    }
    await expandCard(page)
    // The 4 running tasks come first, then the failed and the stopped one; the finished one folds into "1 done".
    const items = rows(page)
    await expect(items).toHaveCount(7)
    await expect(items.last().getByRole("button", { name: /1 done/ })).toBeVisible()
    const marks = list(page).locator("[data-mark]")
    await expect(marks).toHaveCount(6)
    for (let i = 0; i < 4; i++) await expect(marks.nth(i)).toHaveAttribute("data-mark", "running")
    await expect(marks.nth(4)).toHaveAttribute("data-mark", "failed")
    await expect(marks.nth(5)).toHaveAttribute("data-mark", "killed")
    await expect(items.nth(5)).toContainText("Stopped")
    const labels = await items.evaluateAll((els) =>
      els.map((e) => e.querySelector("[title]")?.getAttribute("title")),
    )
    if (first.length === 0) first = labels
    else expect(labels).toEqual(first)
    // The subagent name links to its page and its row has no details button.
    const sub = rowOf(page, "Survey the sessions code")
    await expect(sub.getByRole("link", { name: "Survey the sessions code" })).toHaveAttribute(
      "href",
      new RegExp(`^#/agents/${claude.id}/subagents/.+`),
    )
    await expect(sub.getByRole("button")).toHaveCount(0)
    // A shell row opens its details and command.
    const shell = rowOf(page, "python3")
    const shellButton = shell.getByRole("button").first()
    await shellButton.click()
    await expect(shellButton).toHaveAttribute("aria-expanded", "true")
    await expect(shell.getByTestId("task-details")).toBeVisible()
    await expect(shell).toContainText("time.sleep(5)")
    await shellButton.click()
    await expect(shellButton).toHaveAttribute("aria-expanded", "false")
    // While a task runs the line shows the task, so the Working status row is not there.
    await expect(workingRow(page)).toHaveCount(0)
  }

  // An open row survives a chat reload.
  const kept = rowOf(page, "python3").getByRole("button").first()
  await kept.click()
  await expect(kept).toHaveAttribute("aria-expanded", "true")
  // Only the running subagent's file grows (bgtx agentID); the card's new call shows that the chat reloaded.
  // Twice: an event from the page's own load can carry the first call even with no watch.
  const surveyor = fixture.transcripts.claude.replace(/\.jsonl$/, "/subagents/agent-a5c0de01.jsonl")
  // Each append makes the page reload its data (chat, snapshot, epics, ...), and a retry can land late.
  // The tick check below counts requests, so it starts only after they have all finished and gone quiet.
  // The page also posts its queued web-performance samples 10s after the last one (webPerf.ts IDLE_MS),
  // and the reloads above queue some, so quiet means longer than that.
  let inFlight = 0
  let lastRequestAt = Date.now()
  const touch = () => {
    lastRequestAt = Date.now()
  }
  const done = (r: { url(): string }) => {
    if (r.url().includes("/v1/")) {
      inFlight--
      touch()
    }
  }
  page.on("request", (r) => {
    if (r.url().includes("/v1/")) {
      inFlight++
      touch()
    }
  })
  page.on("requestfinished", done)
  page.on("requestfailed", done)
  for (const command of ["echo still-surveying", "echo surveying-more"]) {
    appendSubagentCall(surveyor, command)
    await expect(rowOf(page, "Survey the sessions code")).toContainText(command)
  }
  await expect(kept).toHaveAttribute("aria-expanded", "true")

  // The elapsed time of a running row moves with no request meanwhile.
  for (const label of ["Survey the sessions code", "Watch the app log", "python3"]) {
    const cell = elapsed(page, label)
    await expect(cell).toBeVisible()
    const before = await cell.textContent()
    await expect.poll(() => cell.textContent()).not.toBe(before)
  }
  const cell = elapsed(page, "Survey the sessions code")
  await expect
    .poll(() => inFlight === 0 && Date.now() - lastRequestAt > 12_000, { timeout: 80_000 })
    .toBe(true)
  const requests: string[] = []
  const count = (r: { method(): string; url(): string }) => {
    if (r.url().includes("/v1/"))
      requests.push(`${r.method()} ${r.url()} +${Date.now() - lastRequestAt}ms`)
  }
  page.on("request", count)
  const t0 = await cell.textContent()
  await expect.poll(() => cell.textContent()).not.toBe(t0)
  const t1 = await cell.textContent()
  await expect.poll(() => cell.textContent()).not.toBe(t1)
  page.off("request", count)
  expect(requests, "requests during two elapsed ticks").toEqual([])

  // 390px, the long command open, on both pages.
  await page.setViewportSize({ width: 390, height: 844 })
  for (const hash of pages) {
    await go(page, hash)
    // One line while the agent works: the page does not widen.
    await expect(page.locator(`${WORKING_CARD}[data-tone]`)).toContainText("4 running")
    await noSideScroll(page)
    await expandCard(page)
    const script = rowOf(page, "bash").locator("button").first()
    await expect(script).toBeVisible()
    await script.click()
    await page.getByRole("button", { name: /^Show all \(\d+ lines\)$/ }).click()
    await noSideScroll(page)
  }

  // The working Design is purple everywhere and follows its session on the open page: the step the session reports
  // sets the word, a turn start and end flip the card, the sidebar row and the Design header with no reload.
  await page.setViewportSize({ width: 1440, height: 900 })
  const designCard = card(page, "design-epic")
  const designRow = sidebar(page).getByRole("link", { name: /design-epic/ })
  const cardRing = designCard.locator("[data-kind='design']").first()
  const rowRing = designRow.locator("[data-kind='design']")
  const headerRing = page
    .locator("[data-kind='design']:not([data-testid='sidebar-body'] *)")
    .first()
  const purple = async (ring: Locator) => {
    await expect(ring).toHaveAttribute("data-arc", "kind.design.fg")
    await expect(ring.getByTestId("comet")).toBeVisible()
  }
  // The Design page keeps its tone while a session lives; only the arc and the comet show that a turn runs.
  const stopped = async (ring: Locator) => {
    await expect(ring).not.toHaveAttribute("data-arc", /.+/)
    await expect(ring.getByTestId("comet")).toHaveCount(0)
  }
  const grey = async (ring: Locator) => {
    await expect(ring).toHaveAttribute("data-tone", "muted")
    await stopped(ring)
  }
  await go(page, "#/epics")
  // No step reported: the map's step word, "..." on the card only.
  await expect(designCard.getByTestId("status")).toHaveText("Researching...")
  await expect(designRow).toContainText("Researching")
  await expect(designRow).not.toContainText("...")
  await purple(cardRing)
  await purple(rowRing)
  await fixture.cliEnv({ GX_AGENT_SESSION: claude.id }, "agent", "step", "spec")
  await expect(designCard.getByTestId("status")).toHaveText("Writing spec...")
  await expect(designRow).toContainText("Writing spec")
  await expect(designRow).not.toContainText("...")
  await go(page, "#/d/demo:design-epic")
  await purple(headerRing)
  await purple(rowRing)

  // A turn and its background task end, then a turn starts, with the page open. The shape with one subagent is the
  // one whose task a flow can end (the claude shape's tasks run throughout).
  const turn = await start("bg-progress", { shape: "subagent-with-inner-task" })
  const worker = (await sessions(turn)).find((s) => s.harness !== "codex")!
  const workerConv = (await chatOf(turn, worker.id)).conversation_id
  await go(page, "#/epics")
  await purple(cardRing)
  await purple(rowRing)
  await go(page, "#/d/demo:design-epic")
  await purple(headerRing)
  await turn.controlClaude(workerConv, { action: "finish" })
  // The turn is over and its subagent still runs: rows alone, with no header and no moving border.
  await go(page, `#/agents/${worker.id}`)
  const waiting = page.locator(`${WORKING_CARD}[data-tone]`)
  await expandCard(waiting)
  await expect(rows(waiting).first()).toBeVisible()
  await expect(waiting.getByRole("status")).toHaveCount(0)
  await expect(page.locator(`${WORKING_CARD}[data-live], ${WORKING_CARD} [data-live]`)).toHaveCount(
    0,
  )
  appendFileSync(
    turn.transcripts["subagent-with-inner-task"],
    `${JSON.stringify({
      type: "queue-operation",
      operation: "enqueue",
      timestamp: new Date().toISOString(),
      content:
        "<task-notification>\n<task-id>a1ner0001</task-id>\n<status>completed</status>\n<summary>Agent done</summary>\n<usage>\n<subagent_tokens>900</subagent_tokens>\n<tool_uses>1</tool_uses>\n</usage>\n</task-notification>",
    })}\n`,
  )
  await expect(waiting).toHaveCount(0)
  await go(page, "#/d/demo:design-epic")
  await grey(rowRing)
  await stopped(headerRing)
  await go(page, "#/epics")
  await grey(cardRing)
  // The turn starts while the Design page is open: its header follows without a reload.
  await go(page, "#/d/demo:design-epic")
  await grey(rowRing)
  await stopped(headerRing)
  await expect
    .poll(() =>
      turn.cli("agents", "prompt", worker.id, "[slow] one more").then(
        () => true,
        () => false,
      ),
    )
    .toBe(true)
  await purple(headerRing)
  await purple(rowRing)
  await go(page, "#/epics")
  await purple(cardRing)

  // One task: one row.
  await page.setViewportSize({ width: 1280, height: 800 })
  const single = await start("bg-progress", { shape: "single-task" })
  const one = (await sessions(single)).find((s) => s.harness !== "codex")!
  await go(page, `#/agents/${one.id}`)
  await expandCard(page)
  await expect(rows(page)).toHaveCount(1)

  // Codex: rows with label and time.
  const codex = await start("bg-progress", { shape: "codex" })
  const cx = (await sessions(codex)).filter((s) => s.harness === "codex")
  await go(page, `#/agents/${cx[0].id}`)
  await expandCard(page)
  await expect(rows(page)).toHaveCount(3)
  // The finished `make build` folds into "1 done"; the yielded command stays a row.
  await expect(
    rows(page)
      .last()
      .getByRole("button", { name: /1 done/ }),
  ).toBeVisible()
  await expect(rowOf(page, "make test-long")).toBeVisible()
  await expect(elapsed(page, "make test-long")).toBeVisible()
  await expect(elapsed(page, "make test-long")).toHaveText(/\S/)

  // Old Codex: the card's header names the open call and there are no rows. The seeded fake Codex reads Idle in
  // the page, so a prompt starts a turn, which it holds until a finish control.
  const old = await start("bg-progress", { shape: "old-codex" })
  const oc = (await sessions(old)).find((s) => s.harness === "codex")!
  await go(page, `#/agents/${oc.id}`)
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible()
  await old.cli("agents", "prompt", oc.id, "one more")
  const oldCard = page.locator(WORKING_CARD)
  await expect(oldCard.getByRole("status")).toContainText("Working")
  // The new turn drops the seeded open call, so the rollout gets another one, after the prompt's own line.
  await expect(page.getByText("one more", { exact: true })).toBeVisible()
  appendFileSync(
    old.transcripts["old-codex"],
    `${JSON.stringify({
      type: "response_item",
      timestamp: new Date().toISOString(),
      payload: {
        type: "function_call",
        name: "exec_command",
        call_id: "old2",
        arguments: JSON.stringify({ cmd: "make old" }),
      },
    })}\n`,
  )
  await expect(oldCard.getByRole("status")).toContainText("make old")
  await expect(list(page)).toHaveCount(0)
})

/** Two Claude transcript lines: a background shell and its launch result. */
function longShell(command: string): string {
  const timestamp = new Date().toISOString()
  const id = "toolu_long"
  return [
    {
      type: "assistant",
      uuid: "long-use",
      timestamp,
      message: {
        id: "msg_long",
        role: "assistant",
        content: [
          {
            type: "tool_use",
            id,
            name: "Bash",
            input: { command, description: "Run a long script", run_in_background: true },
          },
        ],
      },
    },
    {
      type: "user",
      uuid: "long-result",
      timestamp,
      message: {
        role: "user",
        content: [
          {
            type: "tool_result",
            tool_use_id: id,
            content: "Command running in background with ID: blong0001.",
          },
        ],
      },
      toolUseResult: { backgroundTaskId: "blong0001" },
    },
  ]
    .map((line) => `${JSON.stringify(line)}\n`)
    .join("")
}

// Why a flow: the cap, the scrolling rows and the header that stays put are real layout and scroll, which jsdom
// (WorkingCard.test.tsx, Card.test.tsx) cannot see.
test("219. Working card height cap", async ({ page, start }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  const fixture = await start("bg-progress", { shape: "many" })
  const claude = (await sessions(fixture)).find((s) => s.harness !== "codex")!
  await go(page, `#/agents/${claude.id}`)
  const working = page.locator(WORKING_CARD)
  const header = working.locator("[data-mock-part=header]")
  await expect(rows(working)).toHaveCount(0)
  await expandCard(working)
  // 30 running rows and the one "20 done" row.
  await expect(rows(working)).toHaveCount(31)
  await expect(header).toContainText("30 running")
  await expect(list(working)).toBeVisible()

  const layout = () =>
    expect
      .poll(async () => {
        const box = await working.boundingBox()
        // The scrolling log is the previous sibling of the `display: contents` wrapper around the composer that
        // holds the card.
        const log = await working
          .locator("xpath=ancestor::*[./*[@data-composer-card]][1]/../preceding-sibling::*[1]")
          .boundingBox()
        const scrolls = await list(working).evaluate((el) => el.scrollHeight > el.clientHeight)
        return {
          capped: !!box && box.height <= 844 * 0.4 + 0.5,
          scrolls,
          log: !!box && !!log && log.height > 100 && log.y + log.height <= box.y + 0.5,
        }
      })
      .toEqual({ capped: true, scrolls: true, log: true })
  await layout()

  await rows(working).last().scrollIntoViewIfNeeded()
  await expect(rows(working).last()).toBeInViewport()
  await expect(header).toBeInViewport({ ratio: 1 })
  await layout()

  // An open shell row's long command scrolls inside the card too. The shape's commands are one short line, so the
  // transcript gets a long one.
  appendFileSync(
    fixture.transcripts.many,
    longShell(Array.from({ length: 60 }, (_, i) => `echo line-${i}`).join("\n")),
  )
  const shell = rowOf(working, "Run a long script")
  await shell.getByRole("button").first().click()
  await shell.getByRole("button", { name: "Show all (60 lines)" }).click()
  await layout()
  await shell.getByText("echo line-59").scrollIntoViewIfNeeded()
  await expect(shell.getByText("echo line-59")).toBeInViewport()
  await expect(header).toBeInViewport({ ratio: 1 })
  await layout()
  await noSideScroll(page)
})
