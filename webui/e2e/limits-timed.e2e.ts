// The refresh round trip of the limits panel; what the panel renders for given
// numbers lives in webui/src/usage/*.test.tsx.
import type { Locator, Page } from "@playwright/test"
import { expect, test } from "./fixture"
import { held, openLimitsPanel, setReading, titleRows, type ReadControl } from "./limitsKit"

// The seed is Claude 34/81 and Codex 20/40; these are lower, so a new reading shows.
const lower: ReadControl = {
  claude: { five_hour: 12, weekly: 50 },
  codex: { five_hour: 8, weekly: 25 },
}
const seededNumbers = ["34%", "81%", "20%", "40%"]
const lowerNumbers = ["12%", "50%", "8%", "25%"]

async function expectNumbers(panel: Locator, numbers: string[]) {
  const rows = ["5h limit", "Weekly limit", "Codex 5h limit", "Codex Weekly limit"]
  for (const [i, name] of rows.entries()) {
    const row = panel.getByRole("group", { name, exact: true })
    await expect(row.getByText(numbers[i], { exact: true })).toBeVisible()
  }
}

// The reading fakes are held for less than the fixture's reading timeout, so keep this short.
async function expectReading(panel: Locator) {
  const { claude, codex } = titleRows(panel)
  for (const row of [claude, codex]) {
    await expect(row.readTime).toHaveText("reading…")
    await expect(row.refresh).toBeDisabled()
    await expect(row.spinner).toBeAttached()
  }
}

async function expectDone(panel: Locator) {
  const { claude, codex } = titleRows(panel)
  for (const row of [claude, codex]) {
    await expect(row.readTime).toHaveText("just now")
    await expect(row.readTime).toHaveAttribute("data-tone", "done")
    await expect(row.refresh).toBeEnabled()
    await expect(row.spinner).not.toBeAttached()
  }
  await expectNumbers(panel, lowerNumbers)
}

async function openSeeded(page: Page) {
  const panel = await openLimitsPanel(page)
  const { claude, codex } = titleRows(panel)
  for (const row of [claude, codex]) {
    await expect(row.title).toBeVisible()
    await expect(row.readTime).toHaveText("2m ago")
    await expect(row.refresh).toBeEnabled()
  }
  await expectNumbers(panel, seededNumbers)
  await expect(panel).not.toContainText("TUI")
  return panel
}

test("240. Refresh now", async ({ page, start }) => {
  const fixture = await start("limits-timed", { shape: "fresh" })
  const files = fixture.limitsTimed!
  const panel = await openSeeded(page)
  const { claude, codex } = titleRows(panel)

  await setReading(files, held)
  await claude.refresh.click()
  await expectReading(panel)
  await expectNumbers(panel, seededNumbers)
  await expect(panel).not.toContainText("TUI")

  await setReading(files, lower)
  await expectDone(panel)
  await expect(panel).not.toContainText("TUI")

  await setReading(files, held)
  await codex.refresh.click()
  await expectReading(panel)
  await setReading(files, lower)
  await expectDone(panel)
})

test("241. Two tabs", async ({ page, start }) => {
  const fixture = await start("limits-timed", { shape: "fresh" })
  const files = fixture.limitsTimed!
  const first = await openSeeded(page)
  const tab = await page.context().newPage()
  await tab.goto(page.url())
  const second = await openSeeded(tab)

  await setReading(files, held)
  await titleRows(first).claude.refresh.click()
  await Promise.all([expectReading(first), expectReading(second)])
  await setReading(files, lower)
  await Promise.all([expectDone(first), expectDone(second)])
  await tab.close()
})
