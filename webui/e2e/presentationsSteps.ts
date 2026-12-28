import type { Locator, Page } from "@playwright/test"
import { epicsButton, expect, nav } from "./fixture"

/** The computed size, in canvas pixels: the canvas is scaled by a transform, which leaves it as is. */
async function fontSize(text: Locator) {
  await expect(text).toBeVisible()
  return text.evaluate((el) => Number.parseFloat(getComputedStyle(el).fontSize))
}

/**
 * Presentation steps of flow 230, on the `presentations` scenario; they reload the page once.
 * Unique facts: text fitting and full screen, which jsdom has no layout or Fullscreen API to show.
 */
export async function presentationSteps(page: Page) {
  const cards = page.locator('[data-mock-part="list"] > li')
  const counter = page.getByTestId("slide-counter")
  const slide = (n: number) => page.locator(`[data-mock-part="slide-${n}"]`)
  const overlay = page.locator('[data-mock-part="full-screen"]')
  const button = (name: string) => page.getByRole("button", nav(name))
  const atSlide = async (n: number) => {
    await expect(counter).toHaveText(`${n} / 11`)
    await expect(page).toHaveURL(new RegExp(`\\?n=${n}$`))
    await expect(slide(n)).toBeVisible()
  }
  const press = async (key: string, n: number) => {
    await page.keyboard.press(key)
    await atSlide(n)
  }

  await epicsButton(page).click()
  await page.getByRole("menuitem", nav("Presentations")).click()
  await expect(page).toHaveURL(/#\/presentations$/)
  await expect(cards).toHaveCount(5)
  await page.getByRole("searchbox", { name: "Filter presentations" }).fill("builds")
  await expect(cards).toHaveCount(1)
  await cards.getByRole("link").click()
  await expect(page).toHaveURL(/#\/presentations\/gx(:|%3A)epic/)
  await expect(counter).toHaveText("1 / 11")

  await press("l", 2)
  await press("ArrowRight", 3)
  await press("h", 2)
  await press("ArrowLeft", 1)
  await press("l", 2)
  await press("l", 3)
  await page.reload()
  await atSlide(3)

  // Slide 3 is short, slide 10 a normal one and slide 11 the full one; none has a picture.
  const title = (n: number) => slide(n).getByRole("heading", { level: 2 })
  const items = (n: number) => slide(n).locator("li")
  const shortSize = await fontSize(items(3).first())
  for (let n = 4; n <= 10; n++) await press("l", n)
  const normalSize = await fontSize(items(10).first())
  const titleSize = await fontSize(title(10))
  await press("l", 11)
  await expect(items(11)).toHaveCount(9)
  await expect
    .poll(async () => {
      const [last, footer] = await Promise.all(
        [items(11).last(), slide(11).locator("footer")].map((l) => l.boundingBox()),
      )
      return last && footer ? last.y + last.height - footer.y : Number.NaN
    })
    .toBeLessThanOrEqual(0)
  const fullSize = await fontSize(items(11).first())
  expect(fullSize).toBeLessThan(normalSize)
  expect(fullSize).toBeLessThan(shortSize)
  expect(await fontSize(title(11))).toBe(titleSize)

  await button("Full screen").click()
  const controls = overlay.locator('[data-mock-part="controls"]').locator("xpath=..")
  await expect(button("Exit full screen")).toBeVisible()
  await expect.poll(() => page.evaluate(() => document.fullscreenElement !== null)).toBe(true)
  await expect(controls).toHaveCSS("opacity", "0.85")
  // Longer than the view's idle time.
  await expect(controls).toHaveCSS("opacity", "0", { timeout: 10_000 })

  await page.keyboard.press("Escape")
  await expect(overlay).toHaveCount(0)
  await expect.poll(() => page.evaluate(() => document.fullscreenElement === null)).toBe(true)
  await expect(button("Full screen")).toBeVisible()
  await expect(button("Next slide (right or l)")).toBeVisible()
}
