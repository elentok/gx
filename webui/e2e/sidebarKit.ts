import type { Locator, Page } from "@playwright/test"
import { expect, nav } from "./fixture"

export const goto = (page: Page, hash: string) =>
  page.evaluate((h) => (window.location.hash = h), hash)

// Zero-length animations: menu closes and sidebar slides wait out their motion, and the flows check end states, not motion.
export const stillMotion = (page: Page) =>
  page.addStyleTag({
    content:
      "*,*::before,*::after{animation-duration:0s!important;animation-delay:0s!important;transition-duration:0s!important}",
  })

// Records every DOM change outside the sidebar, one line each, so a failure names what changed. It returns once such
// changes have stopped for a short window, with the record emptied: loads still drawing the page would count otherwise.
export const watchOutsideSidebar = async (page: Page) => {
  type Watch = { __outside: { seen: string[]; at: number } }
  await page.evaluate(() => {
    const log = { seen: [] as string[], at: performance.now() }
    ;(window as unknown as Watch).__outside = log
    const side = document.querySelector('[aria-label="Sidebar"]')
    const describe = (r: MutationRecord) => {
      const el = r.target instanceof Element ? r.target : r.target.parentElement
      const attrs = ["role", "aria-label", "data-testid"]
        .map((a) => (el?.getAttribute(a) ? ` ${a}="${el.getAttribute(a)}"` : ""))
        .join("")
      const text = r.target.textContent?.trim().slice(0, 60)
      const where = r.target.isConnected ? "" : " (detached)"
      return `${r.type} ${r.attributeName ?? ""} <${el?.tagName.toLowerCase()}${attrs}> "${text}"${where}`
    }
    new MutationObserver((rs) => {
      const outside = rs.filter((r) => !side?.contains(r.target))
      if (outside.length === 0) return
      log.seen.push(...outside.map(describe))
      log.at = performance.now()
    }).observe(document.body, {
      subtree: true,
      childList: true,
      attributes: true,
      characterData: true,
    })
  })
  // The failure message of this poll is the last changes seen.
  await expect
    .poll(
      () =>
        page.evaluate(() => {
          const log = (window as unknown as Watch).__outside
          if (performance.now() - log.at < 500) return log.seen.slice(-10)
          log.seen.length = 0
          return "quiet"
        }),
      { timeout: 20_000 },
    )
    .toBe("quiet")
  return () => page.evaluate(() => (window as unknown as Watch).__outside.seen)
}

// The row links that Alt numbers and next/previous count. Judge and waiting rows sit above them and are skipped.
export const STEP_ROWS = 'a[data-nav]:not([data-nav^="judge:"])'

// A row's "..." button sits in the frame, the link's parent.
export const frameButton = (link: Locator) =>
  link.locator("xpath=..").getByRole("button", nav("More actions"))

// Sidebar helpers shared by the Workspaces, Workspaces touch and Sidebar rows flows.
export const sidebarKit = (page: Page) => {
  const sidebar = page.getByRole("complementary", nav("Sidebar"))
  // A Fix agent's link is named "Fix agent <name>" and a draft's "Design draft <label>" or "Chat draft <label>": their icons carry the label.
  const row = (title: string) =>
    sidebar.getByRole("link", {
      name: new RegExp(`^(Fix agent |Design draft |Chat draft )?${title}(?![\\w-])`),
    })
  const itemOf = (title: string) => row(title).locator("xpath=ancestor::li[1]")
  const nestedLinks = (title: string) => itemOf(title).locator("ul").getByRole("link")
  const switcher = page.getByRole("button", { name: /^Workspace:/ })
  // The first Escape can land before a menu takes focus, and a closing menu keeps covering the sidebar until it is gone.
  // A click on a submenu item that lands before the menu has taken focus does not open it.
  const menuFocused = () => expect(page.locator('[role="menu"]:focus-within')).toHaveCount(1)
  const closeMenus = () =>
    expect(async () => {
      await page.keyboard.press("Escape")
      await expect(page.getByRole("menu")).toHaveCount(0, { timeout: 1_000 })
    }).toPass({ timeout: 10_000 })
  const pick = async (name: string) => {
    await switcher.click()
    await page.getByRole("menuitem", { name: new RegExp(`^${name}`) }).click()
    await expect(page.getByRole("button", nav(`Workspace: ${name}`))).toBeVisible()
    // The closing menu keeps covering the sidebar, and its items answer later queries, until it is gone.
    await expect(page.getByRole("menu")).toHaveCount(0)
  }
  const rowMenu = (title: string) =>
    row(title).locator("xpath=..").getByRole("button", nav("More actions"))
  // Hover opens a submenu and a click on its trigger toggles it, so hover first and click only when the hover did not open it.
  const openSubmenu = async (trigger: Locator, child: Locator) => {
    await trigger.hover()
    await expect(async () => {
      if (!(await child.isVisible())) await trigger.click({ timeout: 2_000 })
      await expect(child).toBeVisible({ timeout: 1_500 })
    }).toPass({ timeout: 15_000 })
  }
  const moveTo = async (menu: Locator, to: string) => {
    await menu.click()
    await menuFocused()
    await openSubmenu(
      page.getByRole("menuitem", nav("Move to workspace")),
      page.getByRole("menuitem", nav(to)),
    )
    await page.getByRole("menuitem", nav(to)).click()
    await expect(page.getByRole("menu")).toHaveCount(0)
  }
  const jump = page.getByRole("dialog", nav("Jump to"))
  return {
    sidebar,
    row,
    itemOf,
    nestedLinks,
    switcher,
    menuFocused,
    closeMenus,
    pick,
    rowMenu,
    openSubmenu,
    moveTo,
    jump,
  }
}
