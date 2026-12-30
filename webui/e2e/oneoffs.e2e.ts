import { epicsButton, expect, LOADS, nav, test } from "./fixture"
import { presentationChatSteps } from "./presentationChatSteps"
import { presentationSteps } from "./presentationsSteps"

interface ListJSON {
  total: number
}

// Unique facts: the aging sweep, a new one-off arriving through SSE with the loaded rows kept, search reaching an
// aged-out one-off's Result and opening its read-only page, `back` keeping the search, and no sideways scroll at 390 px.
test("230. One-offs and Presentations page journeys", async ({ page, start }, testInfo) => {
  await start("presentations", { reloads: 1 })
  await presentationSteps(page)
  // The end-of-flow reload check reads only the last fixture's page, so check this one's here.
  expect(await page.evaluate((key) => sessionStorage.getItem(key), LOADS)).toBe("1")

  const fixture = await start("one-offs-page", { shape: "full", reloads: 1 })
  const list = page.locator('[data-mock-part="list"]')
  const rows = list.getByRole("listitem")
  const row = (title: string) =>
    rows.filter({ has: page.getByRole("link", { name: title, exact: true }) })
  const search = page.getByRole("searchbox", { name: "Filter one-offs" })
  const button = (name: string) => page.getByRole("button", nav(name))

  // The first sweep ages out the old rows; waiting here keeps the list still for the steps below.
  await expect
    .poll(async () => {
      const snapshot = JSON.parse(await fixture.cli("server", "snapshot", "--json")) as {
        tickets: Array<{ title: string }>
      }
      return snapshot.tickets.some((t) => t.title === "audit-the-old-hooks")
    })
    .toBe(false)

  await epicsButton(page).click()
  await page.getByRole("menuitem", nav("One-offs")).click()
  await expect(page).toHaveURL(/#\/one-offs$/)
  await expect(page.getByRole("heading", nav("One-offs"))).toBeVisible()
  await expect(row("tidy-the-pelican-docs")).toBeVisible()

  // Load every row, then a new one-off arrives live and the extra rows stay.
  const cli = JSON.parse(
    await fixture.cli("server", "one-offs", "--limit", "500", "--json"),
  ) as ListJSON
  await button("Show 50 more").click()
  await expect(rows).toHaveCount(cli.total)
  const added = (await fixture.cli("server", "one-off", "ping", "--project", "demo")).trim()
  await expect(list.locator(`a[href$="/t/${added}"]`)).toBeVisible()
  await expect(rows).toHaveCount(cli.total + 1)

  // Search reads the Result of an aged-out one-off, in any case.
  await search.fill("MarMalade")
  await expect(rows).toHaveCount(1)
  await row("audit-the-old-hooks").getByRole("link").click()
  await expect(page).toHaveURL(/#\/t\//)
  await expect(page.getByText("The marmalade hook is the slow one.")).toBeVisible()
  await expect(page.getByRole("region", nav("Runs")).getByRole("listitem")).not.toHaveCount(0)
  await expect(page.getByRole("group", nav("Action card"))).toHaveCount(0)
  await expect(button("Screen")).toHaveCount(0)
  await expect(button("Goto agent")).toHaveCount(0)
  // The ticket header's menu, after the sidebar's in the page, holds no write action.
  await button("More actions").last().click()
  await expect(page.getByRole("menuitem")).toHaveText(["Copy ID"])
  // The menu listens for Escape only from the frame in which it takes focus.
  await expect(page.getByRole("menu")).toBeFocused()
  await page.keyboard.press("Escape")
  await expect(page.getByRole("menuitem")).toHaveCount(0)
  await page.goBack()
  await expect(page).toHaveURL(/#\/one-offs\?search=MarMalade$/)
  await expect(search).toHaveValue("MarMalade")
  await search.fill("")

  // Phone: no sideways scroll, search on its own line, meta under the title.
  await page.setViewportSize({ width: 390, height: 844 })
  const child = row("check-the-links")
  await expect
    .poll(async () => {
      const [box, filterButton, title, meta] = await Promise.all(
        [
          search,
          button("Project"),
          child.getByRole("link"),
          child.getByText("demo · research"),
        ].map((l) => l.boundingBox()),
      )
      return {
        sideways: await page.evaluate(
          () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
        ),
        searchAlone: filterButton!.y >= box!.y + box!.height,
        metaUnder: meta!.y >= title!.y + title!.height,
      }
    })
    .toEqual({ sideways: false, searchAlone: true, metaUnder: true })
  // As above: this page allows one reload at most.
  expect(await page.evaluate((key) => sessionStorage.getItem(key), LOADS)).toMatch(/^[01]$/)

  const chat = await start("presentations-chat")
  await presentationChatSteps(page, chat, testInfo.outputPath("deck.json"))
})
