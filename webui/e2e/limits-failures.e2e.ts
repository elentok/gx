// Failed, hanging and partial limit readings through the real server and reading
// fakes; the text and tone for given props live in webui/src/usage/*.test.tsx.
import type { Locator, Page } from "@playwright/test"
import { expect, nav, test } from "./fixture"
import {
  expectNumbers,
  expectReading,
  held,
  lower,
  lowerNumbers,
  openLimitsPanel,
  openSeeded,
  setReading,
  titleRows,
} from "./limitsKit"

async function expectFailed(panel: Locator) {
  const { claude, codex } = titleRows(panel)
  for (const row of [claude, codex]) {
    await expect(row.readTime).toHaveText(/^failed · /)
    await expect(row.readTime).toHaveAttribute("data-tone", "deadlocked")
    await expect(row.refresh).toBeEnabled()
  }
}

// Reopens the panel at 280px and back, so the long "failed" read time sits beside the title.
async function expectFitsNarrowViewport(page: Page, panel: Locator) {
  const wide = page.viewportSize()!
  const { claude } = titleRows(panel)
  await expect(claude.title).toBeVisible()
  // Rounded: a box height can come back a fraction of a pixel off.
  const oneLine = Math.round((await claude.title.boundingBox())!.height)

  await page.keyboard.press("Escape")
  await expect(panel).toBeHidden()
  await page.setViewportSize({ width: 280, height: wide.height })
  // The resize slides the sidebar shut. openLimitsPanel could click the tray on its way out,
  // so wait until it is gone.
  await expect(page.getByRole("button", nav("Usage limits"))).toBeHidden()
  await openLimitsPanel(page)
  await expect(claude.readTime).toHaveText("failed · 2m ago")
  await expect
    .poll(async () => {
      const box = (await panel.boundingBox())!
      const title = (await claude.title.boundingBox())!
      const refresh = (await claude.refresh.boundingBox())!
      return {
        panelInViewport: box.x >= 0 && box.x + box.width <= 280,
        titleHeight: Math.round(title.height),
        refreshInPanel: refresh.x >= box.x && refresh.x + refresh.width <= box.x + box.width,
      }
    })
    .toEqual({ panelInViewport: true, titleHeight: oneLine, refreshInPanel: true })

  await page.keyboard.press("Escape")
  await expect(panel).toBeHidden()
  await page.setViewportSize(wide)
  await openLimitsPanel(page)
}

test("272. Refresh failures", async ({ page, start }) => {
  // One reading runs into its timeout.
  test.setTimeout(90_000)
  const fixture = await start("limits-timed", { shape: "fail-claude" })
  const files = fixture.limitsTimed!
  const panel = await openSeeded(page)
  const { claude, codex } = titleRows(panel)

  // The shape's Claude is logged out, and its Codex reads 8/25.
  await claude.refresh.click()
  await expect(claude.readTime).toHaveText("failed · 2m ago")
  await expect(claude.readTime).toHaveAttribute("data-tone", "deadlocked")
  await expect(claude.refresh).toBeEnabled()
  await expect(codex.readTime).toHaveText("just now")
  await expect(codex.readTime).toHaveAttribute("data-tone", "done")
  await expectNumbers(panel, ["34%", "81%", "8%", "25%"])
  await expect(panel).not.toContainText(/sign.?in|log(ged)?.?(in|out)|TUI/i)
  await expectFitsNarrowViewport(page, panel)

  await setReading(files, held)
  await claude.refresh.click()
  await expectReading(panel)
  await setReading(files, lower)
  for (const row of [claude, codex]) {
    await expect(row.readTime).toHaveText("just now")
    await expect(row.readTime).toHaveAttribute("data-tone", "done")
  }
  await expectNumbers(panel, lowerNumbers)

  await setReading(files, { claude: { mode: "logged-out" }, codex: { mode: "logged-out" } })
  await claude.refresh.click()
  await expectFailed(panel)
  await expectNumbers(panel, lowerNumbers)

  await setReading(files, { claude: { mode: "hang" }, codex: { mode: "hang" } })
  await codex.refresh.click()
  await expectReading(panel)
  await expectFailed(panel)
  await expectNumbers(panel, lowerNumbers)
  await expect(panel).not.toContainText("TUI")

  // A 320 px viewport (moved from the menu file's "narrow menu fits"): the panel adds no sideways scroll.
  await page.keyboard.press("Escape")
  await expect(panel).toBeHidden()
  await page.setViewportSize({ width: 320, height: 700 })
  // The sidebar choice made at 280 px still holds for the phone device, so it opens again here. Wait
  // for that redraw: the next steps must measure and click the phone layout, not the desktop one.
  const aside = page.locator('aside[aria-label="Sidebar"][data-device="phone"]')
  await expect(aside).toHaveAttribute("data-open", "true")
  const scrollWidth = () => page.evaluate(() => document.documentElement.scrollWidth)
  const before = await scrollWidth()
  await openLimitsPanel(page)
  const box = (await panel.boundingBox())!
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(320)
  expect(await scrollWidth()).toBeLessThanOrEqual(before)
})
