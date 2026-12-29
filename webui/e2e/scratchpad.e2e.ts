import type { Locator, Page } from "@playwright/test"
import { expect, nav, test } from "./fixture"
import { goto, sidebarKit, stillMotion } from "./sidebarKit"

const box = async (of: Locator) => (await of.boundingBox())!

/** Resolves with the text the server holds after the next save. */
async function nextSave(page: Page) {
  const res = await page.waitForResponse((r) => r.url().endsWith("/v1/scratchpad/save") && r.ok())
  return ((await res.json()) as { pad?: { text: string } }).pad?.text
}

/** Presses on `handle`, moves the pointer by `dx`, `dy` and lets go. */
async function drag(page: Page, handle: Locator, dx: number, dy: number) {
  const { x, y, width, height } = await box(handle)
  await page.mouse.move(x + width / 2, y + height / 2)
  await page.mouse.down()
  await page.mouse.move(x + width / 2 + dx, y + height / 2 + dy, { steps: 5 })
  await page.mouse.up()
}

test("Scratchpad", async ({ page, start, browser }) => {
  test.setTimeout(45_000)
  await page.setViewportSize({ width: 1280, height: 800 })
  await start("ready", { reloads: 1 })
  await stillMotion(page)
  const { sidebar } = sidebarKit(page)
  const toggle = sidebar.getByRole("button", nav("Scratchpad"))
  const pad = page.getByRole("region", nav("Scratchpad"))
  const text = pad.getByRole("textbox", nav("Scratchpad"))

  // The save reaches the server, and the text is there after a reload.
  await toggle.click()
  const saved = nextSave(page)
  await text.fill("typed here")
  expect(await saved).toBe("typed here")
  await page.reload()
  await stillMotion(page)
  await expect(toggle).toBeVisible()
  if ((await toggle.getAttribute("aria-pressed")) !== "true") await toggle.click()
  await expect(text).toHaveValue("typed here")

  // Move, then resize, with the pointer.
  const placed = await box(pad)
  await drag(page, pad.getByRole("button", nav("Move Scratchpad")), -400, -150)
  await expect.poll(() => box(pad)).toEqual({ ...placed, x: placed.x - 400, y: placed.y - 150 })
  const moved = await box(pad)
  await drag(page, pad.getByRole("button", nav("Resize Scratchpad")), 80, 60)
  await expect
    .poll(() => box(pad))
    .toEqual({ ...moved, width: moved.width + 80, height: moved.height + 60 })

  // Too small for the window where it is: it stays in the page area, clear of the sidebar.
  await page.setViewportSize({ width: 1000, height: 420 })
  await expect(sidebar).toBeVisible()
  await expect
    .poll(async () => {
      const [side, win] = [await box(sidebar), await box(pad)]
      return {
        clearOfSidebar: win.x >= side.x + side.width,
        inside: win.y >= 0 && win.x + win.width <= 1000 && win.y + win.height <= 420,
      }
    })
    .toEqual({ clearOfSidebar: true, inside: true })

  // A change made on another device shows with no reload.
  const other = await browser.newContext({
    ignoreHTTPSErrors: true,
    storageState: await page.context().storageState(),
  })
  try {
    const second = await other.newPage()
    await second.goto(page.url(), { waitUntil: "domcontentloaded" })
    await sidebarKit(second).sidebar.getByRole("button", nav("Scratchpad")).click()
    const theirs = second.getByRole("textbox", nav("Scratchpad"))
    await expect(theirs).toHaveValue("typed here")
    const sent = nextSave(second)
    await theirs.fill("typed elsewhere")
    expect(await sent).toBe("typed elsewhere")
    await expect(text).toHaveValue("typed elsewhere")
  } finally {
    await other.close()
  }

  // A phone: the Scratchpad fills the screen, and a page change closes it.
  await page.setViewportSize({ width: 390, height: 844 })
  const sheet = page.getByRole("dialog", nav("Scratchpad"))
  await expect.poll(() => box(sheet)).toEqual({ x: 0, y: 0, width: 390, height: 844 })
  await goto(page, "#/settings")
  await expect(page).toHaveURL(/#\/settings/)
  await expect(sheet).toHaveCount(0)
})
