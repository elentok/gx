import type { Page } from "@playwright/test"
import { sessions } from "./agentsKit"
import { epicsButton, expect, test } from "./fixture"
import { goto } from "./sidebarKit"

// Titled "N. " flat (no describe) so `gx brief playwright` can filter by number.
// Render details (wording, colours, empty states) are pinned in InitiativePage.test.tsx and InitiativesPage.test.tsx;
// the CLI agreeing with the pages and the wire are Go tests in testutil/gxfixture/initiativeflows.
// These flows keep only navigation, the Start session round trip and what changes live.

const ADDRESS = "demo:ship-sync"

const region = (page: Page, name: string) => page.getByRole("region", { name, exact: true })

test("210. Initiatives journey", async ({ page, start }) => {
  await start("initiative-list")

  // Nav: the Epics menu opens Initiatives with no reload.
  await epicsButton(page).click()
  await page.getByRole("menuitem", { name: "Initiatives", exact: true }).click()
  await expect(page).toHaveURL(/#\/initiatives$/)
  await expect(page.getByRole("heading", { name: "Initiatives", level: 1 })).toBeVisible()
  await expect(page.getByRole("button", { name: /start/i })).toHaveCount(0)

  // Gated Active page, reached from its row; back returns to the list.
  await page.getByRole("link", { name: "ship-sync", exact: true }).click()
  await expect(page).toHaveURL(/#\/initiatives\/demo:ship-sync$/)
  await expect(page.getByRole("heading", { name: "ship-sync", level: 1 })).toBeVisible()
  const milestones = region(page, "Milestones")
  await expect(milestones.getByRole("link", { name: "Design: sync-core" })).toBeVisible()
  await expect(milestones.getByRole("link", { name: "Impl epic: sync-core-impl" })).toBeVisible()
  await expect(milestones.getByRole("link", { name: "Design: sync-retry" })).toBeVisible()
  await expect(milestones.getByRole("link")).toHaveCount(3)
  await expect(region(page, "Gate notes")).toContainText("core · outcome continue")
  await page.goBack()
  await expect(page).toHaveURL(/#\/initiatives$/)

  // Unshaped page on a fresh server: Start session opens the one new session.
  const fresh = await start("initiative-fresh")
  await goto(page, `#/initiatives/${ADDRESS}`)
  const startButton = page.getByRole("button", { name: "Start session", exact: true })
  const openLink = page.getByRole("link", { name: "Open session", exact: true })
  await expect(page.getByText("Not shaped yet.")).toBeVisible()
  await startButton.click()
  await expect(page).toHaveURL(/#\/agents\/[^/]+$/)
  const started = await sessions(fresh)
  expect(started).toHaveLength(1)
  const { id } = started[0]!
  const sessionUrl = new RegExp(`#/agents/${id}$`)
  await expect(page).toHaveURL(sessionUrl)

  // While it runs, the page links to it in place of the button.
  await goto(page, `#/initiatives/${ADDRESS}`)
  await expect(openLink).toBeVisible()
  await expect(startButton).toHaveCount(0)
  await openLink.click()
  await expect(page).toHaveURL(sessionUrl)

  // A stop brings the button back on the open page.
  await goto(page, `#/initiatives/${ADDRESS}`)
  await expect(openLink).toBeVisible()
  await expect.poll(async () => (await sessions(fresh))[0]?.status.state).toBe("idle")
  await fresh.cli("agents", "stop", id)
  await expect(startButton).toBeVisible()
  await expect(openLink).toHaveCount(0)
})

test("251. Slices on the wire and the web", async ({ page, start }) => {
  const fixture = await start("initiative-two-slice")
  const noReload = () => page.evaluate(() => (window as unknown as { noReload?: boolean }).noReload)

  // Ticket event: a ticket of the second Slice changes the open Design page with no reload.
  await goto(page, "#/d/demo:two")
  const twoRows = page.getByRole("list", { name: "Slices" }).getByRole("listitem")
  await expect(twoRows).toHaveCount(2)
  await expect(twoRows.nth(1)).toContainText("0/2")
  await page.evaluate(() => ((window as unknown as { noReload: boolean }).noReload = true))
  await fixture.cli("server", "tickets", "cancel", "demo:two-part-2/01")
  await expect(twoRows.nth(1)).toContainText("1/2")
  expect(await noReload()).toBe(true)

  // A six-Slice Design: no sideways scroll and a live state change.
  const big = await start("slice-pages", { shape: "list" })
  await goto(page, "#/d/demo:big")
  const rows = page.getByRole("list", { name: "Slices" }).getByRole("listitem")
  await expect(rows).toHaveCount(6)
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 })
    await expect(rows).toHaveCount(6)
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth))
      .toBeLessThanOrEqual(0)
  }
  await page.setViewportSize({ width: 1440, height: 900 })

  await expect(rows.nth(2).getByText("queued", { exact: true })).toBeVisible()
  await page.evaluate(() => ((window as unknown as { noReload: boolean }).noReload = true))
  await big.cli("server", "queue", "remove", "demo:big-impl-3")
  await expect(rows.nth(2).getByText("waiting", { exact: true })).toBeVisible()
  expect(await noReload()).toBe(true)
})
