import { epicsButton, expect, nav, test } from "./fixture"

interface ListJSON {
  total: number
  one_offs: Array<{ address: string; status: string; parent: string }>
}

test("230. One-offs page journey", async ({ page, start }) => {
  const fixture = await start("one-offs-page", { shape: "full", reloads: 1 })
  const list = page.locator('[data-mock-part="list"]')
  const rows = list.getByRole("listitem")
  const row = (title: string) =>
    rows.filter({ has: page.getByRole("link", { name: title, exact: true }) })
  const search = page.getByRole("searchbox", { name: "Filter one-offs" })
  const button = (name: string) => page.getByRole("button", nav(name))
  const header = page.locator('[data-mock-part="header"]')
  const pick = async (filter: string, ...options: string[]) => {
    await button(filter).click()
    for (const option of options) {
      const box = page.getByRole("checkbox", nav(option))
      // Not `check()`: the box follows the URL, which the router applies a moment after the click.
      await box.click()
      await expect(box).toBeChecked()
    }
    await page.keyboard.press("Escape")
    await expect(page.getByRole("checkbox")).toHaveCount(0)
  }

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

  // The six statuses, the second lines, the day labels, a scheduled row and a child.
  for (const [title, part, label] of [
    ["rebuild-the-search-index", "row-running", "Running"],
    ["report-the-index-size", "row-queued", "Queued"],
    ["pick-a-cache-layout", "row-needs-you", "Needs you"],
    ["tidy-the-pelican-docs", "row-done", "Done"],
    ["drop-the-old-experiment", "row-cancelled", "Cancelled"],
    ["sketch-a-release-note", "row-draft", "Draft"],
  ]) {
    await expect(row(title)).toHaveAttribute("data-mock-part", part)
    await expect(row(title).getByLabel(label, { exact: true })).toBeVisible()
  }
  await expect(row("tidy-the-pelican-docs")).toContainText("Moved the notes into one page.")
  await expect(row("pick-a-cache-layout")).toContainText("Which cache layout should it use?")
  await expect(row("pick-a-cache-layout")).toContainText(/Yesterday · \d\d:\d\d/)
  await expect(row("morning-pr-digest")).toContainText("demo · scheduled")
  await expect(row("morning-pr-digest")).toContainText("Two pull requests were opened.")
  await expect(row("routine-chore-01")).toContainText(
    /\d{1,2} [A-Z][a-z]{2}( \d{4})? · \d\d:\d\d · /,
  )
  await expect(row("check-the-links")).toHaveAttribute("data-mock-part", "row-child")
  const runningTime = row("rebuild-the-search-index").getByText(/\d\d:\d\d · /)
  await expect(runningTime).toHaveText(/\d\d:\d\d · \d+s$/)
  const firstTime = (await runningTime.textContent())!

  // The header total, "Show 50 more", then the whole list as the CLI reports it.
  const cli = JSON.parse(
    await fixture.cli("server", "one-offs", "--limit", "500", "--json"),
  ) as ListJSON
  await expect(header).toContainText(`${cli.total} one-offs`)
  await expect(rows.nth(49)).toBeVisible()
  expect(await rows.count()).toBeLessThan(cli.total)
  await button("Show 50 more").click()
  await expect(rows).toHaveCount(cli.total)
  await expect(button("Show 50 more")).toHaveCount(0)
  const listed = new Set(cli.one_offs.map((o) => o.address))
  await expect
    .poll(() =>
      rows.evaluateAll((items) =>
        items.map((li) => [
          li.querySelector("a")!.getAttribute("href")!.split("/t/")[1],
          li.getAttribute("data-mock-part"),
        ]),
      ),
    )
    .toEqual(
      cli.one_offs.map((o) => [o.address, listed.has(o.parent) ? "row-child" : `row-${o.status}`]),
    )

  // A new one-off arrives live and the extra rows stay.
  const added = (await fixture.cli("server", "one-off", "ping", "--project", "demo")).trim()
  await expect(list.locator(`a[href$="/t/${added}"]`)).toBeVisible()
  await expect(rows).toHaveCount(cli.total + 1)
  await expect(runningTime).not.toHaveText(firstTime)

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

  // Two picks in each filter; a child whose parent is filtered out is a normal row.
  await pick("Project", "demo", "garden")
  await pick("Type", "implement", "research")
  await pick("Status", "Running", "Done")
  await expect(button("Project")).toContainText("2 projects")
  await expect(button("Type")).toContainText("2 types")
  await expect(button("Status")).toContainText("2 statuses")
  await expect(row("check-the-links")).toHaveAttribute("data-mock-part", "row-done")
  await expect(row("rebuild-the-search-index")).toBeVisible()
  await expect(row("tidy-the-pelican-docs")).toHaveCount(0)
  await expect(row("report-the-index-size")).toHaveCount(0)
  const filtered = page.url()
  expect(new URL(filtered).hash).toBe(
    "#/one-offs?project=demo&project=garden&type=implement&type=research&status=running&status=done",
  )
  await page.reload()
  await expect(button("Status")).toContainText("2 statuses")
  await expect(button("Project")).toContainText("2 projects")
  await expect(button("Type")).toContainText("2 types")
  await expect(row("check-the-links")).toHaveAttribute("data-mock-part", "row-done")
  await expect(page).toHaveURL(filtered)

  await search.fill("no such one-off")
  await expect(page.getByText("No one-offs match.")).toBeVisible()
  await button("Clear filters").click()
  await expect(page).toHaveURL(/#\/one-offs$/)
  await expect(search).toHaveValue("")
  await expect(row("tidy-the-pelican-docs")).toBeVisible()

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

  await start("one-offs-page", { shape: "empty" })
  await page.evaluate(() => (location.hash = "#/one-offs"))
  await expect(page.getByText("No one-offs yet.")).toBeVisible()
})
