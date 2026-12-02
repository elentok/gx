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

  // The high shape's own control file answers a weekly Claude number near the limit.
  await start("limits-timed", { shape: "high" })
  const high = await openSeeded(page)
  await titleRows(high).claude.refresh.click()
  await expect(titleRows(high).claude.readTime).toHaveText("just now")
  await expectNumbers(high, ["12%", "90%", "8%", "25%"])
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
