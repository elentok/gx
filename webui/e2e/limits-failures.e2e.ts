// Failed, hanging and partial limit readings through the real server and reading
// fakes; the text and tone for given props live in webui/src/usage/*.test.tsx.
import type { Locator, Page } from "@playwright/test"
import { expect, nav, test } from "./fixture"
import {
  expectNumbers,
  expectReading,
  held,
  limitRow,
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

test("242. Refresh failures", async ({ page, start }) => {
  // Three fixture starts and one reading that runs into its timeout.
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

  // The seeded Codex rows stay until the first reading finds no Codex program.
  await start("limits-timed", { shape: "no-codex" })
  const noCodex = await openSeeded(page)
  await titleRows(noCodex).claude.refresh.click()
  await expect(titleRows(noCodex).claude.readTime).toHaveText("just now")
  await expect(noCodex.getByText("Codex limits")).toHaveCount(0)
  await expect(noCodex.locator("[data-tone=deadlocked]")).toHaveCount(0)
  await expect(limitRow(noCodex, "5h limit").getByText("12%", { exact: true })).toBeVisible()
  await expect(noCodex).not.toContainText("TUI")

  // With no window the summary carries no failed flag, so the refresh verb, which waits for
  // the reading and exits 1 when both fail, says when it ended.
  const empty = await start("limits-timed", { shape: "no-number" })
  await expect(empty.cli("usage", "refresh")).rejects.toMatchObject({ code: 1 })
  const noNumber = await openLimitsPanel(page)
  await expect(noNumber.getByRole("group", { name: "Today" })).toBeVisible()
  await expect(noNumber.getByText(/(Claude|Codex) limits/)).toHaveCount(0)
  await expect(noNumber.getByRole("button", { name: /^Refresh/ })).toHaveCount(0)
  await expect(noNumber.locator("[data-mock-part$=-read-time]")).toHaveCount(0)
  await expect(noNumber.locator("[data-tone=deadlocked]")).toHaveCount(0)
  await expect(noNumber).not.toContainText("TUI")
})

test("243. Reading windows", async ({ page, start }) => {
  await start("limits-timed", { shape: "plus" })
  const panel = await openLimitsPanel(page)
  const { claude } = titleRows(panel)
  const pastReset = "reset passed · waiting for the next reading"

  const fiveHour = limitRow(panel, "5h limit")
  await expect(fiveHour.getByText("waiting", { exact: true })).toBeVisible()
  await expect(fiveHour.getByText(pastReset, { exact: true })).toBeVisible()
  await expect(limitRow(panel, "Codex 5h limit")).toBeVisible()
  await expect(panel).not.toContainText("TUI")

  // The shape's fakes answer with a weekly window only.
  await claude.refresh.click()
  await expect(claude.readTime).toHaveText("just now")
  await expect(fiveHour).toHaveCount(0)
  await expect(limitRow(panel, "Codex 5h limit")).toHaveCount(0)
  await expect(limitRow(panel, "Weekly limit").getByText("50%", { exact: true })).toBeVisible()
  await expect(
    limitRow(panel, "Codex Weekly limit").getByText("25%", { exact: true }),
  ).toBeVisible()
  await expect(panel).not.toContainText(pastReset)
  await expect(panel).not.toContainText("TUI")
})
