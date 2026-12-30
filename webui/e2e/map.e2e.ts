import type { Page } from "@playwright/test"
import { card, expect, nav, openEpics, test } from "./fixture"

const SECTIONS = [
  "Initial prompt",
  "Destination",
  "Notes",
  "Decisions so far",
  "Not yet specified",
  "Out of scope",
  "Forked out",
]

test("231. Map page", async ({ page, start }) => {
  const fixture = await start("map-page")
  const header = page.getByTestId("page-header-actions")
  const more = header.getByRole("button", nav("More actions"))
  const menuItem = (name: string) => page.getByRole("menuitem", nav(name))
  const heading = (name: string) => page.getByRole("heading", { level: 1, ...nav(name) })
  const button = (name: string) => page.getByRole("button", nav(name))
  const go = (hash: string) => page.evaluate((h) => (location.hash = h), hash)
  const onMap = async (name: string, route = "map") => {
    await expect(page).toHaveURL(new RegExp(`#/${route}/demo:${name}$`))
    await expect(heading(name)).toBeVisible()
  }
  const viewMapFromPage = async (address: string, name: string) => {
    await go(`#/e/demo:${address}`)
    await expect(page).toHaveURL(new RegExp(`#/e/demo:${address}$`))
    await more.click()
    await menuItem("View map").click()
    await onMap(name)
  }

  // An epic card, then a sidebar row.
  await openEpics(page)
  await card(page, "map-live").getByRole("button", nav("More actions")).click()
  await menuItem("View map").click()
  await onMap("map-live")

  const sidebar = page.getByRole("complementary", nav("Sidebar"))
  const row = sidebar
    .getByRole("listitem")
    .filter({ has: page.getByRole("link", { name: /^map-solo/ }) })
    .last()
  await row.hover()
  await row.getByRole("button", nav("More actions")).click()
  await menuItem("View map").click()
  await onMap("map-solo")
  // With no implementation epic there is one button.
  await expect(button("Open design")).toBeVisible()
  await expect(button("Open implementation epic")).toHaveCount(0)
  await more.click()
  await expect(page.getByRole("menuitem")).toHaveText([
    "Open design epic",
    /^Show diff/,
    /^Move to workspace/,
    "Star",
    "Hold",
    "Archive",
    "Copy ID",
  ])
  await page.keyboard.press("Escape")

  // Both epic pages, and the implementation epic with no map.
  await viewMapFromPage("map-live", "map-live")
  await viewMapFromPage("map-live-impl", "map-live")
  await go("#/e/demo:no-map-impl")
  await expect(heading("no-map-impl")).toBeVisible()
  await more.click()
  await expect(menuItem("Copy ID")).toBeVisible()
  await expect(menuItem("View map")).toHaveCount(0)
  await page.keyboard.press("Escape")

  // The sections in file order, without the empty one, and no ticket list.
  await go("#/map/demo:map-live")
  await onMap("map-live")
  await expect(page.getByRole("heading", { level: 2 })).toHaveText(SECTIONS)
  await expect(page.locator("[data-indent]")).toHaveCount(0)
  await expectImages(page)

  // A file's chip sits below the thumbnails, and closing its page puts focus back on it.
  const chip = button("design.pdf 1.2 MB")
  await expect
    .poll(async () => {
      const thumbs = await page.getByRole("group", nav("Images")).boundingBox()
      const box = await chip.boundingBox()
      return !!thumbs && !!box && box.y >= thumbs.y + thumbs.height
    })
    .toBe(true)
  await chip.press("Enter")
  const filePage = page.getByRole("dialog", nav("File"))
  await expect(filePage).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(filePage).toHaveCount(0)
  await expect(chip).toBeFocused()

  await more.click()
  // The card's actions moved on with the implementation epic.
  await expect(page.getByRole("menuitem")).toHaveText(["Open design epic", /^Show diff/, "Copy ID"])
  await page.keyboard.press("Escape")
  await button("Open design").click()
  await expect(page).toHaveURL(/#\/e\/demo:map-live$/)
  await page.goBack()
  await button("Open implementation epic").click()
  await expect(page).toHaveURL(/#\/e\/demo:map-live-impl$/)
  await page.goBack()

  // The address link and the relative file link both open the ticket page.
  for (const [link, ticket, title] of [
    ["Pick the layout", "01", "pick-layout"],
    ["Keep the history", "02", "keep-history"],
  ]) {
    await onMap("map-live")
    await page.getByRole("link", nav(link)).click()
    await expect(page).toHaveURL(new RegExp(`#/t/demo:map-live/${ticket}$`))
    await expect(heading(title).first()).toBeVisible()
    await page.goBack()
  }

  // A CLI change shows with no reload (the fixture fails the flow on one).
  await onMap("map-live")
  await fixture.cli("tickets", "section", "demo:map-live", "Destination", "A rewritten goal.")
  await expect(page.getByText("A rewritten goal.")).toBeVisible()

  // At 390px the sections stack in one column and nothing scrolls sideways.
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.getByRole("heading", { level: 2 })).toHaveText(SECTIONS)
  await expect
    .poll(() =>
      page.getByRole("heading", { level: 2 }).evaluateAll((all) => {
        const lefts = new Set(all.map((h) => Math.round(h.getBoundingClientRect().x)))
        return {
          columns: lefts.size,
          sideways: document.documentElement.scrollWidth > window.innerWidth,
        }
      }),
    )
    .toEqual({ columns: 1, sideways: false })
  await page.setViewportSize({ width: 1280, height: 720 })

  // The Design page has no image row.
  await go("#/d/demo:map-live")
  await expect(page.getByRole("region", nav("Progress"))).toBeVisible()
  await expect(page.getByRole("group", nav("Images"))).toHaveCount(0)

  // The archived Design, opened from the Archive page's row menu.
  await go("#/archive")
  await page
    .locator('li[aria-label="map-old"]')
    .getByRole("button", { name: /actions/i })
    .click()
  await menuItem("View map").click()
  await onMap("map-old", "archive-map")
  for (const link of ["Pick the layout", "Keep the history"]) {
    await expect(page.getByText(link)).toBeVisible()
    await expect(page.getByRole("link", nav(link))).toHaveCount(0)
  }
  await expectImages(page)
  await button("Open design").click()
  await expect(page).toHaveURL(/#\/archive\/demo:map-old$/)
  await page.goBack()
  await button("Open implementation epic").click()
  await expect(page).toHaveURL(/#\/archive\/demo:map-old-impl$/)
})

/** Both thumbnails load, and one opens in the viewer, whose picture loads too. */
async function expectImages(page: Page) {
  const thumbs = page.getByRole("group", nav("Images")).locator("img")
  await expect(thumbs).toHaveCount(2)
  for (const thumb of await thumbs.all())
    await expect(thumb).not.toHaveJSProperty("naturalWidth", 0)
  await page.getByRole("group", nav("Images")).getByRole("button").first().click()
  const viewer = page.getByRole("dialog", nav("Image"))
  await expect(viewer.getByRole("img", nav("Image 1 of 2"))).not.toHaveJSProperty("naturalWidth", 0)
  await viewer.getByRole("button", nav("Next image")).click()
  await expect(viewer.getByRole("img", nav("Image 2 of 2"))).not.toHaveJSProperty("naturalWidth", 0)
  await viewer.getByRole("button", nav("Close viewer")).click()
  await expect(viewer).toHaveCount(0)
}
