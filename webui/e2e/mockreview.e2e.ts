import type { Locator, Page } from "@playwright/test"
import { expect, landed, nav, swipe, test, touch } from "./fixture"
import { goto } from "./sidebarKit"

const EPIC = /#\/e\/demo(:|%3A)bundle-epic$/
const REVIEW = /#\/e\/demo(:|%3A)bundle-epic\/mock-review$/

/** From the sidebar row to the epic page, then through its strip to the review. */
async function openReview(page: Page, counts: string) {
  const row = page
    .locator('aside[aria-label="Sidebar"]')
    .locator('a[href$="/e/demo:bundle-epic"], a[href$="/e/demo%3Abundle-epic"]')
  await expect(row).toContainText("Needs you")
  await row.click()
  await expect(page).toHaveURL(EPIC)
  const strip = page.locator('[data-mock-part="epic-review-card"]')
  await expect(strip).toContainText("Mock review needed")
  await expect(strip).toContainText(counts)
  await strip.getByRole("link", nav("Review mocks")).click()
  await landed(page, REVIEW, "Mock review")
}

test("278. Mock review: answer and finish", async ({ page, start }) => {
  const fixture = await start("mock-review", { reloads: 1 })
  const list = page.locator('[data-mock-part="group-list"]')
  const entry = (title: RegExp) => list.getByRole("button", { name: title })
  const picker = entry(/^The model picker lost/)
  const card = entry(/^The "is out" card/)
  const switcher = entry(/^The session model switcher/)
  const updates = entry(/^Mock updates \(1\)/)
  const fix = page.getByRole("button", { name: /^Fix the build/ })
  const keep = page.getByRole("button", { name: /^Keep the build/ })
  const each = page.getByRole("switch", nav("Answer each screen"))
  const screen = (name: string) =>
    page.getByRole("group", nav("Screen")).getByRole("button", nav(name))
  const back = page.getByRole("button", nav("‹ All groups"))
  const finish = page.getByRole("button", nav("Finish review"))

  await openReview(page, "3 groups to answer, 1 mock update to check.")
  await picker.click()
  await fix.click()
  await expect(picker).toContainText("Fix the build")
  await switcher.click()
  await keep.click()
  await expect(switcher).toContainText("Keep the build")
  await expect(page.getByText("2 of 3 groups answered")).toBeVisible()

  await page.setViewportSize({ width: 390, height: 844 })
  await goto(page, "#/")
  await page.getByRole("button", nav("Show sidebar")).click()
  await openReview(page, "1 group to answer, 1 mock update to check.")

  await card.click()
  await each.click()
  await expect(each).toBeChecked()
  await screen("Phone").click()
  await fix.click()
  await screen("Desktop").click()
  await keep.click()
  await back.click()
  await expect(card).toContainText("Mixed")

  await updates.click()
  await page.getByRole("button", nav("Undo update")).click()
  await expect(page.getByRole("button", nav("Keep update"))).toBeVisible()
  await back.click()
  // Finish is enabled only once the server has every answer and mark, so the reload loses nothing.
  await expect(finish).toBeEnabled()

  await page.reload()
  await expect(page.getByText("3 of 3 groups answered")).toBeVisible()
  await expect(picker).toContainText("Fix the build")
  await expect(switcher).toContainText("Keep the build")
  await expect(updates).toContainText("Undone")
  await card.click()
  await expect(each).toBeChecked()
  await screen("Phone").click()
  await expect(fix).toHaveAttribute("aria-pressed", "true")
  await screen("Desktop").click()
  await expect(keep).toHaveAttribute("aria-pressed", "true")
  await back.click()

  await finish.click()
  const summary = page.locator('[data-mock-part="review-summary"]')
  // One for the picker, one for the card's phone screen, one for the undone update.
  await expect(summary).toContainText("3 fix tickets created, 0 mock updates.")
  const made = summary.getByText(/^Fix tickets? /).first()
  await expect(made).toBeVisible()
  const id = (await made.textContent())!.match(/\d+\w*/)![0]
  const ticket = await fixture.cli("tickets", "show", `demo:bundle-epic/${id}`)
  expect(ticket).toContain("Fix the build: The model picker lost")

  await goto(page, "#/e/demo:mock-unshown/mock-review")
  await expect(page.getByText("0 of 1 groups answered")).toBeVisible()
  await entry(/^The mock cannot show/).click()
  await expect(page.getByRole("img", nav("Mock")).first()).toBeVisible()
  await expect(page.getByRole("img", nav("Build")).first()).toBeVisible()
  await expect(keep).toContainText("★ recommended")
  await expect(keep).toContainText("gx stops checking this part")
  await keep.click()
  await expect(page.getByText("1 of 1 groups answered")).toBeVisible()
})

/** Where the first picture of a pane is drawn, measured from the pane so page scroll does not count. */
async function drawn(pane: Locator) {
  await expect(pane.getByTestId("compare-stack").first()).toBeVisible()
  return pane.evaluate((el) => {
    const outer = el.getBoundingClientRect()
    const inner = el.querySelector('[data-testid="compare-stack"]')!.getBoundingClientRect()
    return {
      x: Math.round(inner.x - outer.x),
      y: Math.round(inner.y - outer.y),
      w: Math.round(inner.width),
    }
  })
}

const scrolled = (page: Page) =>
  page.evaluate(() => ({ x: Math.round(window.scrollX), y: Math.round(window.scrollY) }))

/** Scrolls the pane near the top of the window, with page left below, and returns its box. */
async function bringUp(page: Page, pane: Locator) {
  await expect(pane).toBeVisible()
  await pane.evaluate((el) => window.scrollBy(0, el.getBoundingClientRect().top - 40))
  const room = await page.evaluate(
    () => document.documentElement.scrollHeight - window.innerHeight - window.scrollY,
  )
  expect(room).toBeGreaterThan(100)
  return (await pane.boundingBox())!
}

/** A point of the pane as a fraction of its box. */
const point = (
  box: { x: number; y: number; width: number; height: number },
  fx: number,
  fy: number,
) => [box.x + box.width * fx, box.y + box.height * fy] as [number, number]

async function mouseDrag(page: Page, from: [number, number], to: [number, number]) {
  await page.mouse.move(...from)
  await page.mouse.down()
  await page.mouse.move(...to, { steps: 5 })
  await page.mouse.up()
}

test.describe("on a touch device", () => {
  test.use(touch)

  test("279. Mock review: zoom, pan and scroll", async ({ page, start }) => {
    await start("mock-review")
    const views = ["Side by side", "Slider", "Overlay", "Blink"]
    const view = (name: string) =>
      page.getByRole("group", nav("View")).getByRole("button", nav(name)).click()
    const tool = (name: string) => page.getByRole("button", nav(name))
    const pane = page.getByTestId("compare-pane").first()
    const split = page.getByRole("slider", nav("Split"))

    const wheelAndSwipeScroll = async () => {
      let box = await bringUp(page, pane)
      let before = await scrolled(page)
      await page.mouse.move(...point(box, 0.5, 0.5))
      await page.mouse.wheel(0, 60)
      await expect.poll(async () => (await scrolled(page)).y).toBeGreaterThan(before.y)
      box = await bringUp(page, pane)
      before = await scrolled(page)
      await swipe(page, point(box, 0.5, 0.8), point(box, 0.5, 0.3))
      await expect.poll(async () => (await scrolled(page)).y).toBeGreaterThan(before.y)
    }

    for (const size of [
      // Short windows, so the page has room left to scroll with the pictures in view.
      { width: 390, height: 480 },
      { width: 1280, height: 420 },
    ]) {
      await test.step(`at ${size.width}px`, async () => {
        await page.setViewportSize(size)
        await goto(page, "#/")
        await goto(page, "#/e/demo:bundle-epic/mock-review")
        await landed(page, REVIEW, "Mock review")
        await page
          .locator('[data-mock-part="group-list"]')
          .getByRole("button", { name: /^The model picker lost/ })
          .click()

        const fitted: Record<string, number> = {}
        for (const name of views) {
          await view(name)
          fitted[name] = (await drawn(pane)).w
        }
        await view("Side by side")
        await wheelAndSwipeScroll()

        let box = await bringUp(page, pane)
        const atFit = await drawn(pane)
        await mouseDrag(page, point(box, 0.5, 0.7), point(box, 0.3, 0.4))
        expect(await drawn(pane)).toEqual(atFit)

        for (const name of ["Fit", "Zoom in", "Zoom out"]) await expect(tool(name)).toBeEnabled()
        for (let i = 0; i < 10; i++) await tool("Zoom in").click()
        for (const name of ["Fit", "Zoom in", "Zoom out"]) await expect(tool(name)).toBeEnabled()
        await expect.poll(async () => (await drawn(pane)).w).toBeGreaterThan(atFit.w)

        box = await bringUp(page, pane)
        let before = await drawn(pane)
        await mouseDrag(page, point(box, 0.5, 0.7), point(box, 0.3, 0.4))
        await expect.poll(async () => (await drawn(pane)).y).toBeLessThan(before.y)

        before = await drawn(pane)
        const page0 = await scrolled(page)
        await swipe(page, point(box, 0.5, 0.7), point(box, 0.5, 0.4))
        await expect.poll(async () => (await drawn(pane)).y).toBeLessThan(before.y)
        expect(await scrolled(page)).toEqual(page0)

        const panned = await drawn(pane)
        for (const name of views) {
          await view(name)
          await expect.poll(async () => (await drawn(pane)).w).toBeGreaterThan(fitted[name]!)
        }
        await view("Side by side")
        await expect.poll(() => drawn(pane)).toEqual(panned)

        await view("Slider")
        box = await bringUp(page, pane)
        const held = await drawn(pane)
        const still = await scrolled(page)
        await expect(split).toHaveAttribute("aria-valuenow", "50")
        await mouseDrag(page, point(box, 0.5, 0.5), point(box, 0.3, 0.3))
        await expect(split).toHaveAttribute("aria-valuenow", "30")
        expect(await drawn(pane)).toEqual(held)
        expect(await scrolled(page)).toEqual(still)
        await swipe(page, point(box, 0.3, 0.6), point(box, 0.7, 0.3))
        await expect(split).toHaveAttribute("aria-valuenow", "70")
        expect(await drawn(pane)).toEqual(held)
        expect(await scrolled(page)).toEqual(still)
        await swipe(page, point(box, 0.2, 0.7), point(box, 0.2, 0.4))
        await expect.poll(async () => (await drawn(pane)).y).toBeLessThan(held.y)
        await expect(split).toHaveAttribute("aria-valuenow", "70")

        await tool("Fit").click()
        await expect.poll(async () => (await drawn(pane)).w).toBe(fitted.Slider)
        await view("Side by side")
        await wheelAndSwipeScroll()
      })
    }
  })
})
