import { clickPastToasts, expect, test } from "./fixture"
import { go, sessions } from "./agentsKit"

// The shared viewer's zoom and pan need real layout: the rendered size against naturalWidth and the device pixel ratio,
// and the image moving under a real pointer drag. How the view maths behave is ImageViewer.test.tsx.
test("267. Viewer zooms and pans a long screenshot", async ({ page, start }) => {
  const fixture = await start("composer-states")
  await page.setViewportSize({ width: 1000, height: 800 })
  const tall = (await sessions(fixture)).find((s) => s.name === "tall image")!
  await go(page, `#/agents/${tall.id}`)
  const opener = page.getByRole("button", { name: "Image 1 of 1" })
  await expect(opener).toBeVisible()
  await clickPastToasts(page, opener, page.getByTestId("viewer-stage"))

  const image = page.getByRole("img", { name: "Image 1 of 1" })
  const stage = page.getByTestId("viewer-stage")
  const toggle = page.getByRole("button", { name: /^(Fit|100%)$/ })
  await expect(image).toBeVisible()
  const size = () =>
    image.evaluate((el) => (el as HTMLImageElement).getBoundingClientRect().toJSON())
  await expect(toggle).toHaveText("Fit")
  // A long image fits the window's width, so Fit is narrower than the image's own width.
  await expect.poll(async () => (await size()).width).toBeLessThanOrEqual(1000)
  const fit = await size()

  // Double-click toggles to 100% and back to Fit.
  await stage.dblclick()
  await expect(toggle).toHaveText("100%")
  await stage.dblclick()
  await expect(toggle).toHaveText("Fit")
  await expect.poll(async () => (await size()).width).toBeCloseTo(fit.width, 0)

  // At 100% the text is 1:1: rendered CSS width times the pixel ratio is the image's own width.
  await stage.dblclick()
  await expect(toggle).toHaveText("100%")
  await expect
    .poll(async () =>
      image.evaluate((el) => {
        const i = el as HTMLImageElement
        return (
          Math.round(i.getBoundingClientRect().width * window.devicePixelRatio) - i.naturalWidth
        )
      }),
    )
    .toBe(0)
  const natural = await image.evaluate((el) => (el as HTMLImageElement).naturalWidth)
  expect(natural).toBeGreaterThan(0)

  // Ctrl+wheel zooms the image, so the button leaves 100% for a zoomed view.
  const before = await size()
  const box = (await stage.boundingBox())!
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.keyboard.down("Control")
  await page.mouse.wheel(0, -300)
  await page.keyboard.up("Control")
  await expect.poll(async () => (await size()).width).toBeGreaterThan(before.width)

  // A drag pans: the image moves with the pointer.
  const zoomed = await size()
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2 - 60, { steps: 5 })
  await page.mouse.up()
  await expect.poll(async () => (await size()).y).toBeLessThan(zoomed.y)
})
