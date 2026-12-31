import { chordKit } from "./chordKit"
import { expect, landed, nav, test } from "./fixture"
import { goto } from "./sidebarKit"

// The window's states, marking and focus return are in FindTextWindow.test.tsx; this flow keeps what needs the real
// server and browser: the three ways in, real rows, and the page a picked row opens.
test("286. Find text", async ({ page, start }) => {
  await start("find-text")
  const find = page.getByRole("dialog", nav("Find text"))
  const query = find.getByRole("combobox", nav("Find text"))
  const rows = find.getByRole("option")
  const selected = find.getByRole("option", { selected: true })
  const { leader, box: chordBox } = chordKit(page)

  await goto(page, "#/epics")
  await landed(page, /#\/epics$/, "Epics")
  await expect(async () => {
    await page.keyboard.press(leader)
    await expect(chordBox).toBeVisible({ timeout: 1_000 })
  }).toPass({ timeout: 10_000 })
  await page.keyboard.press("f")
  await query.fill("zebra crossing")
  await expect(find.getByText("No match")).toBeVisible()
  await expect(rows).toHaveCount(0)
  await query.fill("retry")
  await expect(rows).toContainText([
    "retry-failed-uploads",
    "Add a retry button to the sync page",
    "Flaky login test",
    "offline-mode",
    "Untitled chat",
    "sync-engine",
    "Uploads stall on a slow network",
  ])

  await expect(selected).toContainText("retry-failed-uploads")
  await query.press("ArrowDown")
  await query.press("ArrowDown")
  await query.press("ArrowUp")
  await expect(selected).toContainText("Add a retry button to the sync page")
  await query.press("Enter")
  await expect(find).toHaveCount(0)
  await landed(page, /#\/t\/demo:sync-page\/01$/, "Add a retry button to the sync page")

  await page.keyboard.press("ControlOrMeta+p")
  const palette = page.getByRole("dialog", nav("Commands"))
  await palette.getByRole("option", { name: /^Find text/ }).click()
  await query.fill("retry")
  await expect(rows).toHaveCount(7)
  await query.press("Escape")
  await expect(find).toHaveCount(0)

  // A real menu trigger sends no mousedown, which jsdom cannot show.
  const newButton = page.getByRole("button", nav("+ New"))
  const newChat = page.getByRole("menuitem", nav("New chat"))
  const openFind = async () => {
    await page.keyboard.press("ControlOrMeta+p")
    await palette.getByRole("option", { name: /^Find text/ }).click()
    await expect(find).toBeVisible()
  }
  // The menu takes focus and listens for Escape a frame after it shows.
  const closeNewMenu = () =>
    expect(async () => {
      await page.keyboard.press("Escape")
      await expect(newChat).toHaveCount(0, { timeout: 1_000 })
    }).toPass({ timeout: 10_000 })
  await openFind()
  await newButton.click()
  await expect(newChat).toBeVisible()
  await expect(find).toHaveCount(0)
  await expect(page.getByRole("menu", nav("+ New"))).toBeFocused()
  await closeNewMenu()

  // The same on a touch tablet.
  await openFind()
  const cdp = await page.context().newCDPSession(page)
  await cdp.send("Emulation.setTouchEmulationEnabled", { enabled: true })
  const { x, y, width, height } = (await newButton.boundingBox())!
  await cdp.send("Input.dispatchTouchEvent", {
    type: "touchStart",
    touchPoints: [{ x: x + width / 2, y: y + height / 2 }],
  })
  await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] })
  await expect(newChat).toBeVisible()
  await expect(find).toHaveCount(0)
  await expect(page.getByRole("menu", nav("+ New"))).toBeFocused()
  await closeNewMenu()

  // 375 px is below the wide layout's breakpoint.
  await page.setViewportSize({ width: 375, height: 812 })
  await page.getByRole("button", nav("Show sidebar")).click()
  await page.getByRole("button", nav("Search")).click()
  await page.getByRole("button", nav("Find text inside items")).click()
  await expect(find).toBeVisible()
  await query.fill("retry")
  await rows.filter({ hasText: "sync-engine" }).click()
  await expect(find).toHaveCount(0)
  await landed(page, /#\/initiatives\/demo:sync-engine$/, "sync-engine")
})
