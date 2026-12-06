import type { Page } from "@playwright/test"
import { card, expect, nav, test } from "./fixture"
import type { LimitsTimedFiles } from "./fixture"
import { limitRow, openLimitsPanel, setReading, titleRows } from "./limitsKit"
import { readFile } from "node:fs/promises"

// The spend limit on a gateway machine: the tray, the strips and the hold over a real server and browser.
// What each part renders for given numbers lives in vitest and the Go tests.

const SPEND = "Claude spend limit"
const cBar = (page: Page) => page.getByRole("button", nav("Usage limits")).locator("[data-meter=C]")
const strip = (page: Page) =>
  page.locator("[data-mock-part=strip-spend]").filter({ hasText: SPEND })

const goto = async (page: Page, hash: string) => {
  await page.evaluate((h) => (window.location.hash = h), hash)
}

/** Rewrite the amounts of the control file's Claude text and keep its reset part. */
async function setLimit(files: LimitsTimedFiles, limit: string, percent: string) {
  const control = JSON.parse(await readFile(files.control_file, "utf8"))
  control.claude.text = control.claude.text.replace("$250.00", limit).replace("86%", percent)
  await setReading(files, control)
}

test("249. Spend limit: tray", async ({ page, start }) => {
  const fixture = await start("spend-limit", { shape: "low" })
  const files = fixture.limitsTimed!
  await expect(cBar(page)).toHaveAttribute("data-percent", "86")
  await expect(cBar(page)).toHaveAttribute("data-tone", "waiting")
  await expect(cBar(page)).toHaveAttribute("title", SPEND)

  const panel = await openLimitsPanel(page)
  const row = limitRow(panel, "Spend limit")
  await expect(row).toContainText("86%")
  await expect(row).toContainText("$215.13 of $250.00 spent this month")
  await expect(row).toContainText(/resets [A-Z][a-z]{2} \d{1,2}, \d{4}/)
  const gx = panel.getByText(/gx spend \(est\.\)/i)
  await expect(gx).toContainText("$4.82")
  await expect
    .poll(async () => {
      const [r, g] = [await row.boundingBox(), await gx.boundingBox()]
      return r && g ? g.y >= r.y + r.height : false
    })
    .toBe(true)

  const { claude } = titleRows(panel)
  await setLimit(files, "$260.00", "83%")
  await claude.refresh.click()
  await expect(row).toContainText("$215.13 of $260.00 spent this month")

  await setReading(files, { claude: { mode: "logged-out" }, codex: {} })
  await claude.refresh.click()
  await expect(claude.readTime).toHaveText(/^failed · /)
  await expect(row).toContainText("$215.13 of $260.00 spent this month")

  await page.keyboard.press("Escape")
  await start("spend-limit", { shape: "past-reset" })
  await expect(cBar(page)).toHaveAttribute("data-percent", "0")
  const waiting = await openLimitsPanel(page)
  await expect(limitRow(waiting, "Spend limit")).toContainText("waiting")
  await page.keyboard.press("Escape")
  await expect(strip(page)).toHaveCount(0)
})

test("249. Spend limit: strip", async ({ page, start }) => {
  const fixture = await start("spend-limit", { shape: "low", reloads: 1 })
  const files = fixture.limitsTimed!
  await expect(cBar(page)).toHaveAttribute("data-percent", "86")
  const amber = strip(page)
  await expect(amber).toContainText("$34.87 left of the $250.00 Claude spend limit")
  await expect(amber).toContainText("Ask for a higher limit now.")
  await expect(amber).toContainText(/Resets [A-Z][a-z]{2} \d{1,2}\./)
  await expect(amber.getByRole("button", nav("Close"))).toBeVisible()
  await goto(page, "#/settings/s/budget")
  await expect(strip(page)).toBeVisible()
  await goto(page, "#/epics")
  await expect(strip(page)).toBeVisible()

  await amber.getByRole("button", nav("Close")).click()
  await expect(strip(page)).toHaveCount(0)
  await page.reload()
  await expect(cBar(page)).toHaveAttribute("data-percent", "86")
  await expect(strip(page)).toHaveCount(0)

  await setLimit(files, "$260.00", "83%")
  const panel = await openLimitsPanel(page)
  await titleRows(panel).claude.refresh.click()
  await page.keyboard.press("Escape")
  await expect(strip(page)).toContainText("$44.87 left of the $260.00 Claude spend limit")

  await goto(page, "#/settings/s/budget")
  await expect(page.getByText(SPEND, { exact: true })).toBeVisible()
  await expect(page.getByText("Daily budget", { exact: true })).toBeVisible()
  const warn = page.getByRole("textbox", { name: "Warn below", exact: true })
  const saveWarn = async (value: string) => {
    await warn.fill(value)
    await page
      .getByRole("button", { name: "Save", exact: true })
      .and(page.locator(":enabled"))
      .click()
    await expect(page.getByRole("status").filter({ hasText: "Saved" }).first()).toBeVisible()
  }
  await saveWarn("0")
  await expect(strip(page)).toHaveCount(0)
  await saveWarn("50")
  await expect(strip(page)).toBeVisible()

  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.getByRole("button", nav("Show sidebar"))).toBeVisible()
  await expect(strip(page)).toBeVisible()
})

test("249. Spend limit: hold", async ({ page, start }) => {
  await start("spend-limit", { shape: "hold" })
  const red = strip(page)
  await expect(red).toContainText("Claude spend limit reached")
  await expect(red).toContainText("gx holds new Claude starts until a reading shows room.")
  await expect(red.getByRole("button", nav("Close"))).toHaveCount(0)

  await goto(page, "#/epics")
  await card(page, "ready-epic").getByRole("button", nav("Queue")).click()
  await goto(page, "#/e/demo:ready-epic")
  const verdict = page
    .locator('a[href$="/t/demo:ready-epic/01"]')
    .filter({ hasNotText: "→" })
    .locator("[data-verdict]")
  await expect(verdict).toContainText(/Claude usage: 100% of the spend limit, resets /)
  await verdict.locator("..").getByRole("button", { name: "Override" }).click()
  await expect(verdict).toHaveCount(0)
  await expect(strip(page)).toContainText("The hold is overridden.")
})
