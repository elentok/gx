import type { Page } from "@playwright/test"
import type { EpicList } from "../src/generated/server"
import { expect, nav, test } from "./fixture"
import { go } from "./agentsKit"

const DESIGN = "#/d/demo:design-epic"
const WAITING = "Show writer rows under Create tickets"

const status = (page: Page) => page.getByRole("region", nav("Writer status"))
const writer = (page: Page, n: number) => status(page).getByRole("region", nav(`writer ${n}`))
const row = (page: Page, n: number, title: string) =>
  writer(page, n).getByRole("row", { name: title })

// Why a flow: the writer cards come from real `draft submit` runs and the server's reading of the subagent
// transcripts. DesignPage.test.tsx and the Go server tests cover each side alone and cannot see them together.
test("242. Ticket writers' status", async ({ page, start }) => {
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
})
