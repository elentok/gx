import type { Page } from "@playwright/test"
import { expect, nav, test } from "./fixture"

const SECTIONS = [
  ["spend", "Spend"],
  ["throughput", "Throughput"],
  ["cost", "Cost and effort"],
  ["grilling", "Grilling"],
  ["friction", "Friction"],
  ["launch", "Launch"],
  ["design", "Design"],
  ["web-performance", "Web performance"],
  ["mental-health", "Mental health"],
] as const

const HINT = "Nothing pinned. Pin a card to see it here."

const go = async (page: Page, hash: string) => {
  await page.evaluate((h) => (location.hash = h), hash)
}
const sidebar = (page: Page) => page.getByRole("navigation", nav("Sections"))
const picker = (page: Page) => page.getByRole("combobox", nav("Section"))

// The section shows once its own content is on screen; Spend has a heading, the others a labelled region.
const shown = async (page: Page, label: string) => {
  const found =
    label === "Spend"
      ? page.getByRole("heading", { name: "Spend", exact: true })
      : page.getByRole("region", nav(label))
  await expect(found).toBeVisible()
}

// Row-level rules live in the vitest tests of webui/src/stats; this flow checks the URL, the browser history, the
// real requests and the two layouts.
test("260. Stats section switcher: URLs, Pinned, shared params and phone", async ({
  page,
  start,
}) => {
  test.setTimeout(120_000)
  await start("limit-burn", { reloads: 1 })
  await page.setViewportSize({ width: 1100, height: 900 })

  await test.step("wide: sidebar with nine entries, one current", async () => {
    await go(page, "#/stats")
    await expect(page).toHaveURL(/#\/stats\/throughput$/)
    await shown(page, "Throughput")
    await expect(sidebar(page).getByRole("link")).toHaveText(SECTIONS.map(([, label]) => label))
    await expect(
      sidebar(page).getByRole("link", { name: "Throughput", exact: true }),
    ).toHaveAttribute("aria-current", "page")
    await expect(picker(page)).toHaveCount(0)
    await expect(page.getByRole("link", { name: "Spend →" })).toHaveCount(0)
    await expect(page.getByRole("button", { name: /^Spend/ })).toHaveCount(0)
  })

  await test.step("each entry opens its own URL and section", async () => {
    for (const [slug, label] of SECTIONS) {
      await sidebar(page).getByRole("link", { name: label, exact: true }).click()
      await expect(page).toHaveURL(new RegExp(`#/stats/${slug}$`))
      await shown(page, label)
      await expect(sidebar(page).getByRole("link", { name: label, exact: true })).toHaveAttribute(
        "aria-current",
        "page",
      )
    }
  })

  await test.step("an unknown slug is replaced and Back leaves it", async () => {
    await go(page, "#/epics")
    await expect(page).toHaveURL(/#\/epics/)
    await go(page, "#/stats/nope")
    await expect(page).toHaveURL(/#\/stats\/throughput$/)
    await shown(page, "Throughput")
    await page.goBack()
    await expect(page).toHaveURL(/#\/epics/)
  })

  await test.step("Pinned: no entry, an open empty Pinned and one pin", async () => {
    await go(page, "#/stats/throughput")
    await shown(page, "Throughput")
    await expect(sidebar(page).getByRole("link", { name: "Pinned", exact: true })).toHaveCount(0)

    await go(page, "#/stats/pinned")
    await expect(page).toHaveURL(/#\/stats\/pinned$/)
    await expect(page.getByText(HINT, { exact: true })).toBeVisible()
    await sidebar(page).getByRole("link", { name: "Throughput", exact: true }).click()
    await shown(page, "Throughput")
    await expect(sidebar(page).getByRole("link", { name: "Pinned", exact: true })).toHaveCount(0)

    const saved = page.waitForResponse(
      (r) => r.url().endsWith("/v1/stats/pins") && r.request().method() === "POST",
    )
    await page.getByRole("button", { name: "Pin Epics merged", exact: true }).click()
    expect((await saved).ok()).toBe(true)
    const pinned = sidebar(page).getByRole("link", { name: "Pinned", exact: true })
    await expect(pinned).toBeVisible()
    await expect(page.getByRole("button", { name: /^(Pin|Unpin) Epics merged$/ })).toHaveCount(0)

    await pinned.click()
    await expect(page).toHaveURL(/#\/stats\/pinned$/)
    await expect(
      page
        .getByRole("region", nav("Pinned"))
        .getByRole("button", { name: "Unpin Epics merged", exact: true }),
    ).toBeVisible()

    const unsaved = page.waitForResponse(
      (r) => r.url().endsWith("/v1/stats/pins") && r.request().method() === "POST",
    )
    await page.getByRole("button", { name: "Unpin Epics merged", exact: true }).click()
    expect((await unsaved).ok()).toBe(true)
    await expect(page.getByText(HINT, { exact: true })).toBeVisible()
    await expect(page).toHaveURL(/#\/stats\/pinned$/)
    await expect(pinned).toBeVisible()

    await sidebar(page).getByRole("link", { name: "Throughput", exact: true }).click()
    await shown(page, "Throughput")
    await expect(pinned).toHaveCount(0)
  })

  await test.step("Project and Range carry between old sections, Spend keeps neither", async () => {
    const project = page.getByRole("combobox", nav("Project"))
    await project.selectOption({ index: 1 })
    await page.getByRole("combobox", nav("Range")).selectOption({ label: "2 weeks" })
    await expect(page).toHaveURL(/range=14/)
    await expect(page).toHaveURL(/project=/)
    await sidebar(page).getByRole("link", { name: "Cost and effort", exact: true }).click()
    await shown(page, "Cost and effort")
    await expect(page).toHaveURL(/#\/stats\/cost\?/)
    await expect(page).toHaveURL(/range=14/)
    await expect(page).toHaveURL(/project=/)
    await expect(page.getByRole("combobox", nav("Range"))).toHaveValue("14")

    await sidebar(page).getByRole("link", { name: "Spend", exact: true }).click()
    await shown(page, "Spend")
    await expect(page).toHaveURL(/#\/stats\/spend$/)
  })

  await test.step("no group param leaks to Cost", async () => {
    await go(page, "#/stats/spend?group=Judge")
    await shown(page, "Spend")
    await sidebar(page).getByRole("link", { name: "Cost and effort", exact: true }).click()
    await shown(page, "Cost and effort")
    await expect(page).toHaveURL(/#\/stats\/cost$/)
  })

  await test.step("one stats request across Throughput, Cost and Friction", async () => {
    await go(page, "#/stats/throughput")
    await shown(page, "Throughput")
    const requests: string[] = []
    page.on("request", (r) => {
      if (new URL(r.url()).pathname === "/v1/stats") requests.push(r.url())
    })
    await page.reload()
    await shown(page, "Throughput")
    for (const label of ["Cost and effort", "Friction"]) {
      await sidebar(page).getByRole("link", { name: label, exact: true }).click()
      await shown(page, label)
    }
    expect(requests).toHaveLength(1)
  })

  await test.step("phone: dropdown with the same entries and no sidebar", async () => {
    await go(page, "#/stats/throughput")
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(sidebar(page)).toHaveCount(0)
    await expect(picker(page)).toHaveValue("throughput")
    await expect(picker(page).locator("option")).toHaveText(SECTIONS.map(([, label]) => label))
    await picker(page).selectOption({ label: "Friction" })
    await expect(page).toHaveURL(/#\/stats\/friction/)
    await shown(page, "Friction")
  })
})
