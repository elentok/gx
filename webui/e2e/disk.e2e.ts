import type { Page } from "@playwright/test"
import { expect, holdRoute, nav, test } from "./fixture"

const DISK = "fixture disk"

/** The disk strip; other live regions share its role, so it is found by the disk name. */
const strip = (page: Page) => page.locator("[role=status][data-tone]").filter({ hasText: DISK })

// Also covers 78 (Clean now fails): the failing clean runs first, before the recovery steps.
test("76. Disk banner and Clean now (and 78. Clean now fails)", async ({ page, start }) => {
  const fixture = await start("disk-low")
  await fixture.setDiskClean("fail")
  await fixture.setDiskFree("15G")
  await expect(strip(page)).toContainText(`${DISK} is low`)
  await strip(page).getByRole("button", nav("Clean now")).click()
  await expect(strip(page).getByRole("alert")).toContainText(/^failed: .*clean\.sh/)
  await expect(strip(page)).toBeVisible()
  await fixture.setDiskClean("")
  await expect(strip(page).getByRole("button", nav("Clean now"))).toBeEnabled()

  await page.getByRole("link", { name: "disk-epic", exact: true }).click()
  await expect(strip(page)).toBeVisible()
  await page.locator('a[href$="/t/demo:disk-epic/01"]').click()
  await expect(strip(page)).toBeVisible()
  await page.evaluate(() => (window.location.hash = "#/epics"))
  await expect(strip(page)).toBeVisible()

  const release = await holdRoute(page, "**/v1/disk/clean")
  await strip(page).getByRole("button", nav("Clean now")).click()
  await expect(strip(page).getByRole("button", nav("Clean now"))).toBeDisabled()
  release()

  const before = await strip(page).textContent()
  await fixture.setDiskFree("21G")
  await expect.poll(() => strip(page).textContent()).not.toBe(before)
  await expect(strip(page)).toContainText(`${DISK} is low`)

  await fixture.setDiskFree("23G")
  await expect(strip(page)).toHaveCount(0)
})
