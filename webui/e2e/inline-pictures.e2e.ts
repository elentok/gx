import type { Locator, Page, Route } from "@playwright/test"
import { go, sessions } from "./agentsKit"
import { dismissToasts, expect, test } from "./fixture"

const groups = (page: Page) => page.locator("[data-picture-group]")

/** How far the chat that holds `inside` is from its newest line, and where its scroll box starts. */
async function scrollState(inside: Locator) {
  await expect(inside).toBeAttached()
  return inside.evaluate((el) => {
    let box = el.parentElement!
    while (getComputedStyle(box).overflowY !== "auto") box = box.parentElement!
    return {
      fromBottom: box.scrollHeight - box.scrollTop - box.clientHeight,
      top: box.getBoundingClientRect().top,
    }
  })
}

/** Holds back every request that matches `url` until `release`, and lets later ones through. */
async function hold(page: Page, url: RegExp) {
  const held: Route[] = []
  let open = false
  await page.route(url, (route) => (open ? route.continue() : void held.push(route)))
  const release = async () => {
    open = true
    await Promise.all(held.map((route) => route.continue()))
  }
  return { held, release }
}

const height = async (locator: Locator) => (await locator.boundingBox())!.height

test("287. Inline pictures in a chat", async ({ page, start }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  const fixture = await start("inline-images", { shape: "cases" })
  const all = await sessions(fixture)
  const open = (name: string) => go(page, `#/agents/${all.find((s) => s.name === name)!.id}`)

  // A named picture shows under its text.
  await open("broken among good")
  const text = page.getByText("The first is")
  const picture = page.getByRole("img", { name: "epics-desktop.png" })
  await expect(picture).toBeVisible()
  await expect(text).toBeVisible()
  const textBox = (await text.boundingBox())!
  expect((await picture.boundingBox())!.y).toBeGreaterThanOrEqual(textBox.y + textBox.height)

  // Tab reaches it, Enter opens the viewer, and Escape gives focus back to it.
  const button = page.getByRole("button", { name: "Image 2 of 2" })
  await text.click({ position: { x: 2, y: 2 } })
  await expect(async () => {
    await page.keyboard.press("Tab")
    await expect(button).toBeFocused({ timeout: 100 })
  }).toPass({ timeout: 10_000 })
  await page.keyboard.press("Enter")
  const position = page.getByText("Image 2 of 2", { exact: true })
  await expect(position).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(position).toHaveCount(0)
  await expect(button).toBeFocused()

  // A reader at the newest line stays there as pictures load.
  const near = await hold(page, /\/v1\/files\/.*\.(png|svg)$/)
  await open("naming forms")
  const last = page.getByText("is still the one to look at.")
  await expect(last).toBeInViewport()
  const twice = groups(page)
    .filter({ has: page.getByRole("button") })
    .last()
  await expect.poll(() => near.held.length).toBeGreaterThan(0)
  await expect(twice).toBeAttached()
  const loading = await height(twice)
  await expect.poll(async () => (await scrollState(last)).fromBottom).toBeLessThanOrEqual(1)
  await near.release()
  await expect(twice.getByRole("img", { name: "twice.png" })).toBeAttached()
  await expect.poll(() => height(twice)).toBeGreaterThan(loading)
  await expect.poll(async () => (await scrollState(last)).fromBottom).toBeLessThanOrEqual(1)

  // A picture far above is not asked for. On this width the loading boxes take two rows and the
  // pictures one, so loading them changes the height above the reader.
  await page.setViewportSize({ width: 320, height: 700 })
  const far = await hold(page, /\/long-(first|second)\.png$/)
  await open("long")
  await expect(page.getByText("Checked part 40 of the page.")).toBeInViewport()
  const group = groups(page)
  await expect(group.getByRole("button")).toHaveCount(2)
  // Two frames: an IntersectionObserver has reported by then.
  await page.evaluate(
    () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))),
  )
  expect(far.held).toHaveLength(0)

  // Scrolled near it, it is asked for.
  // The wheel goes to whatever is under the pointer, and a toast can arrive there at any time.
  await page.mouse.move(160, 500)
  await expect(async () => {
    await dismissToasts(page)
    await expect(group).toBeAttached()
    const above = (await group.boundingBox())!
    // One screen or less above the view: its bottom ends 200 px over the chat's top edge.
    const distance = (await scrollState(group)).top - (above.y + above.height) - 200
    await page.mouse.wheel(0, -distance)
    await expect.poll(() => far.held.length, { timeout: 2_000 }).toBe(2)
  }).toPass({ timeout: 20_000 })

  // Scrolled up, a line of text stays in place when the picture above loads.
  const line = page.getByText("Checked part 3 of the page.")
  await expect(line).toBeInViewport()
  const before = (await line.boundingBox())!.y
  const held = await height(group)
  await far.release()
  await expect(group.getByRole("img")).toHaveCount(2)
  await expect.poll(() => height(group)).toBeLessThan(held)
  expect(Math.abs((await line.boundingBox())!.y - before)).toBeLessThanOrEqual(1)
})
