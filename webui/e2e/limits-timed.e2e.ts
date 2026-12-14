// The refresh round trip of the limits panel; what the panel renders for given
// numbers lives in webui/src/usage/*.test.tsx.
import type { Locator } from "@playwright/test"
import { expect, test } from "./fixture"
import {
  expectNumbers,
  expectReading,
  held,
  lower,
  lowerNumbers,
  openSeeded,
  seededNumbers,
  setReading,
  titleRows,
} from "./limitsKit"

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

test("240. Refresh now", async ({ page, start }) => {
  const fixture = await start("limits-timed", { shape: "fresh" })
  const files = fixture.limitsTimed!
  const panel = await openSeeded(page)
  const { claude, codex } = titleRows(panel)
  // A second page in the same context shares the reading: one refresh shows on both.
  const tab = await page.context().newPage()
  await tab.goto(page.url())
  const second = await openSeeded(tab)

  await setReading(files, held)
  await claude.refresh.click()
  await Promise.all([expectReading(panel), expectReading(second)])
  await expectNumbers(panel, seededNumbers)
  await expect(panel).not.toContainText("TUI")

  await setReading(files, lower)
  await Promise.all([expectDone(panel), expectDone(second)])
  await expect(panel).not.toContainText("TUI")

  await setReading(files, held)
  await codex.refresh.click()
  await expectReading(panel)
  await setReading(files, lower)
  await expectDone(panel)

  await tab.close()
})
