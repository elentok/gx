import type { Locator, Page } from "@playwright/test"
import { card, expect, nav, renderedText, sessionRows, test, type Fixture } from "./fixture"

const openDesign = async (page: Page) => {
  await page.evaluate(() => (location.hash = "#/d/demo:design-epic"))
  await expect(page.getByRole("button", nav("Start design session"))).toBeVisible()
}

const moreActions = (page: Page) =>
  page.getByTestId("page-header-actions").getByRole("button", nav("More actions"))
const actionsMenu = (page: Page) => page.getByRole("menu", nav("More actions"))

test.describe("72. Design actions menu", () => {
  test("two live sessions: popover under ⋯ at 1440px, the list shows the shown one, switches and stops", async ({
    page,
    start,
  }) => {
    const fixture = await start("design-two-live")
    await page.setViewportSize({ width: 1440, height: 900 })
    await expect(card(page, "design-epic")).toBeVisible()
    await page.evaluate(() => (location.hash = "#/d/demo:design-epic"))
    await expect(page.getByRole("group", nav("Questions"))).toBeVisible()

    // The footer reads Add image, Note, Auto, Send left to right, with no separator and 12px above, none below.
    const footer = page.getByRole("form", nav("Composer"))
    await expect(footer).toHaveCSS("border-top-width", "0px")
    await expect(footer).toHaveCSS("padding-top", "12px")
    await expect(footer).toHaveCSS("padding-bottom", "0px")
    const names = [/^Add image$/, /^Note$/, /^Auto:/, /^Send/]
    const xs: number[] = []
    for (const name of names) {
      const b = footer.getByRole("button", { name })
      await expect(b).toBeVisible()
      xs.push((await b.boundingBox())!.x)
    }
    expect(xs).toEqual([...xs].sort((a, b) => a - b))

    const trigger = (await moreActions(page).boundingBox())!
    // A round ghost button: 36px on desktop, no square border at rest.
    expect(trigger.width).toBe(36)
    expect(trigger.height).toBe(36)
    await expect(moreActions(page)).toHaveCSS("border-top-width", "0px")
    await expect(moreActions(page)).toHaveCSS("border-top-left-radius", "9999px")
    // Level with the title row, not below it: the Progress sidebar starts under the header.
    const title = (await page.getByRole("heading", { level: 1 }).first().boundingBox())!
    expect(trigger.y).toBeLessThan(title.y + title.height)
    // The last child of the header actions, right of the status ring.
    const slot = page.getByTestId("page-header-actions")
    await expect(slot).toBeVisible()
    expect(
      await slot.evaluate(
        (el) => el.lastElementChild?.querySelector("button[aria-label='More actions']") !== null,
      ),
    ).toBe(true)
    const ring = (await slot.locator("[data-kind][data-tone]").first().boundingBox())!
    expect(ring.x + ring.width).toBeLessThanOrEqual(trigger.x)

    // Menu button states: hover fills, Tab shows an outline, open shows a border.
    const rest = await moreActions(page).evaluate((el) => getComputedStyle(el).backgroundColor)
    await moreActions(page).hover()
    await expect
      .poll(() => moreActions(page).evaluate((el) => getComputedStyle(el).backgroundColor))
      .not.toBe(rest)
    await page.mouse.move(0, 0)
    await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
    await expect(async () => {
      await page.keyboard.press("Tab")
      await expect(moreActions(page)).toBeFocused({ timeout: 300 })
    }).toPass()
    // The global focus ring is a box-shadow, not an outline.
    expect(await moreActions(page).evaluate((el) => getComputedStyle(el).boxShadow)).not.toBe(
      "none",
    )

    await moreActions(page).click()
    const menu = actionsMenu(page)
    await expect(moreActions(page)).not.toHaveCSS("box-shadow", "none")
    await expect(menu.getByTestId("grab-handle")).toHaveCount(0)
    // The positioner places the popover after it mounts, so wait for it to leave the origin.
    await expect
      .poll(async () => (await menu.boundingBox())!.y)
      .toBeGreaterThanOrEqual(trigger.y + trigger.height)
    const box = (await menu.boundingBox())!
    expect(box.x).toBeLessThan(trigger.x + trigger.width)
    expect(box.x + box.width).toBeGreaterThan(trigger.x)

    await expect(menu.getByText("Live sessions · 2")).toBeVisible()
    // The model lives in the composer footer, so the Agent block holds no Model row at any width.
    await expect(menu.getByText("Agent", { exact: true })).toBeVisible()
    await expect(menu.getByText("Tier", { exact: true })).toBeVisible()
    await expect(menu.getByText("Model", { exact: true })).toHaveCount(0)
    await page.keyboard.press("Escape")
    await expect(menu).toHaveCount(0)
    await page.setViewportSize({ width: 375, height: 800 })
    await moreActions(page).click()
    await expect(menu.getByText("Tier", { exact: true })).toBeVisible()
    await expect(menu.getByText("Effort", { exact: true })).toBeVisible()
    await expect(menu.getByText("Model", { exact: true })).toHaveCount(0)
    // Escape goes to the menu once focus is inside it.
    await expect(async () => {
      await page.keyboard.press("Escape")
      await expect(menu).toHaveCount(0, { timeout: 500 })
    }).toPass()
    await page.setViewportSize({ width: 1440, height: 900 })
    await moreActions(page).click()
    const shown = menu.getByRole("menuitem", { name: /^design-epic/ })
    await expect(shown).toHaveAttribute("aria-current", "true")
    await expect(shown).toContainText("✓")
    // On the shared stepped-session model a Design is labelled Design, never Triage, and links to no Triage page.
    await expect(page.getByRole("img", nav("Triage"))).toHaveCount(0)
    await expect(page.locator("a[href^='#/triage/']")).toHaveCount(0)
    expect(
      JSON.parse(await fixture.cli("agents", "list", "--json")).some(
        (s: { design?: boolean; flow?: string }) => s.design && s.flow === "design",
      ),
    ).toBe(true)
    await expect(menu.getByRole("menuitem", nav("Stop design-epic"))).toHaveCount(0)
    const other = menu.getByRole("menuitem", { name: /^Claude Code/ })
    await expect(other).toHaveAttribute("aria-current", "false")
    await expect(menu.getByRole("menuitem", nav("Stop Claude Code"))).toBeVisible()

    // Picking the other row shows it: it has no round, so the Questions sheet goes.
    await other.click()
    await expect(page.getByRole("group", nav("Questions"))).toHaveCount(0)

    await moreActions(page).click()
    await expect(menu.getByRole("menuitem", { name: /^Claude Code/ })).toHaveAttribute(
      "aria-current",
      "true",
    )
    const before = await sessionRows(fixture, "design-epic")
    expect(before.filter((r) => /exited/.test(r))).toHaveLength(0)
    await menu.getByRole("menuitem", nav("Stop design-epic")).click()
    // The menu closes and the shared Stop confirm names that session.
    const confirm = page.getByRole("alertdialog")
    await expect(menu).toHaveCount(0)
    await expect(confirm).toContainText("Stop design-epic")
    // The shown "Claude Code" session's row does not name the epic, so count every exited row.
    const exitedCount = async () =>
      (await fixture.cli("agents", "list")).split("\n").filter((r) => /exited/.test(r)).length
    expect(await exitedCount()).toBe(0)
    await confirm.getByRole("button", { name: /^Stop/ }).click()
    await expect.poll(exitedCount).toBe(1)

    // The page's own Stop ends the shown live session after a confirm: Cancel is focused, Esc keeps it.
    await moreActions(page).click()
    await menu.getByRole("menuitem", { name: "Stop", exact: true }).click()
    await expect(confirm.getByRole("button", { name: /^Cancel/ })).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(confirm).toHaveCount(0)
    expect(await exitedCount()).toBe(1)
    await moreActions(page).click()
    await menu.getByRole("menuitem", { name: "Stop", exact: true }).click()
    await confirm.getByRole("button", { name: /^Stop/ }).click()
    await expect.poll(exitedCount).toBe(2)
    // The Design stays, and with the shown session exited the page offers no Stop.
    await expect(moreActions(page)).toBeVisible()
    await moreActions(page).click()
    await expect(menu.getByRole("menuitem", { name: "Open design epic" })).toBeVisible()
    await expect(menu.getByRole("menuitem", { name: "Stop", exact: true })).toHaveCount(0)
  })
})

test.describe("72b. Design menu before Start", () => {
  test("the button exists before Start and the menu holds Open design epic, View map, Move, Hold, Archive and Copy ID", async ({
    page,
    start,
  }) => {
    await start("design")
    await openDesign(page)
    await moreActions(page).click()
    const menu = actionsMenu(page)
    await expect(menu.getByRole("menuitem").first()).toHaveText("Open design epic")
    await expect(menu.getByRole("menuitem")).toHaveText([
      "Open design epic",
      "View map",
      /^Show diff/,
      /^Move to workspace/,
      "Hold",
      "Archive",
      "Copy ID",
    ])
    await page.keyboard.press("Escape")

    // Last step: a second start() moves the page to the new fixture's origin.
    await retroStepOfDoneDesign(page, await start("retro-links"))
  })
})

// The Retro step of a done Design whose implementation epic's Retro is still queued.
async function retroStepOfDoneDesign(page: Page, fixture: Fixture) {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.evaluate(() => (location.hash = "#/d/demo:rl-done"))
  const progress = page.getByRole("region", nav("Progress"))
  const retro = progress.locator('li[data-step="retro"]')
  await expect(progress.locator('li[data-step="done"] + li[data-step="retro"]')).toBeVisible()
  await expect(retro).toHaveAttribute("data-state", "current")
  await expect(retro).toContainText("▶")
  await expect(retro.getByRole("link", nav("Design: done"))).toHaveAttribute(
    "href",
    "#/t/demo:one-offs/07",
  )
  await expect(retro.getByRole("link", nav("Implementation: queued"))).toHaveAttribute(
    "href",
    "#/t/demo:one-offs/04",
  )
  // The Retro step does not count towards the ring.
  await expect(
    page.getByTestId("page-header-actions").locator("[data-kind][data-tone]"),
  ).toContainText("100%")

  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole("button", nav("Show progress steps")).click()
  const sheet = page.getByRole("dialog", nav("Design progress steps"))
  await expect(sheet.getByText("Progress · 100%")).toBeVisible()
  await expect(sheet.getByRole("link", nav("Implementation: queued"))).toBeVisible()

  // The open sheet follows a CLI cancel without a reload.
  await fixture.cli("server", "tickets", "cancel", "demo:one-offs/04")
  await expect(sheet.getByText("Implementation: skipped")).toBeVisible()
  await expect(sheet.getByRole("link", nav("Implementation: queued"))).toHaveCount(0)
}

test.describe("128. Copy ID (Design)", () => {
  test("Copy ID puts <project>:<name> on the clipboard", async ({ page, start, context }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"])
    await start("design")
    await openDesign(page)
    await moreActions(page).click()
    await expect(actionsMenu(page).getByRole("menuitem", nav("View map"))).toBeVisible()
    await actionsMenu(page).getByRole("menuitem", nav("Copy ID")).click()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("demo:design-epic")
  })
})

const fontSize = async (el: Locator) => {
  await expect(el).toBeVisible()
  return el.evaluate((node) => getComputedStyle(node).fontSize)
}

// One Design at a short viewport: a move starts at the question's title, the header and Prev/Next stay put
// while the body scrolls, and the Send popover sits above Send.
test.describe("74. Question sheet layout", () => {
  test.use({ viewport: { width: 1280, height: 600 } })

  test("a move starts at the title, the rows stay put, the popover sits above Send", async ({
    page,
    start,
  }) => {
    await start("design", { autoAdvanceDelay: "1h" })
    await openDesign(page)
    await page.getByRole("button", nav("Start design session")).click()

    const questions = page.getByRole("group", nav("Questions"))
    const send = page.getByRole("button", nav("Send answers"))
    const popover = page.getByRole("alertdialog", nav("Unanswered questions"))
    const composer = page.locator('[aria-label="Composer"]')
    await expect(questions.getByText("Q8 - Which store?")).toBeVisible()

    const dot = questions.getByRole("button", { name: /^Question 8(, answered)?$/ })
    const dot8b = questions.getByRole("button", nav("Question 8b"))
    const count = questions.getByText(/\d of 2 answered/)
    const prev = questions.getByRole("button", nav("← Prev"))
    const next = questions.getByRole("button", nav("Next →"))
    const note = questions.getByRole("textbox", nav("Note text for question 8"))
    const body = questions.getByTestId("question-body")
    const title = questions.getByText("Q8b - Migrate at startup?")

    const toEnd = async () => {
      await expect(body).toBeVisible()
      await body.evaluate((el) => (el.scrollTop = el.scrollHeight))
      expect(await body.evaluate((el) => el.scrollTop), "the Q8 body must scroll").toBeGreaterThan(
        0,
      )
    }
    const expectTitleAtTop = async () => {
      await expect(dot8b).toHaveAttribute("aria-current", "step")
      await expect
        .poll(async () => Math.abs((await title.boundingBox())!.y - (await body.boundingBox())!.y))
        .toBeLessThanOrEqual(4)
    }

    const pass = async () => {
      await dot.click()
      // An open note makes the Q8 body taller than the sheet at this height.
      if ((await note.count()) === 0)
        await questions.getByRole("button", nav("Note on question 8")).click()
      await expect(note).toBeVisible()
      await expect(note).toHaveAttribute("rows", "5")
      await expect(body).toBeVisible()

      // The header and Prev/Next stay put while the body scrolls.
      // The sheet is bottom-anchored under a live "Working: ..." status line that comes and goes, so its top
      // moves by that line's height. Read every box in one evaluate (so no reflow falls between reads) and
      // measure the header from the sheet's top and Prev/Next from its bottom.
      const where = async () => {
        const handles = await Promise.all(
          [questions, dot, count, prev, next].map((l) => l.elementHandle()),
        )
        return page.evaluate(([sheet, ...els]) => {
          const s = (sheet as Element).getBoundingClientRect()
          const [dot, count, prev, next] = els.map((e) => (e as Element).getBoundingClientRect())
          const fromTop = (r: DOMRect) => ({ x: r.x, y: r.y - s.y, w: r.width, h: r.height })
          const fromBottom = (r: DOMRect) => ({
            x: r.x,
            y: s.bottom - r.y,
            w: r.width,
            h: r.height,
          })
          return {
            dot: fromTop(dot),
            count: fromTop(count),
            prev: fromBottom(prev),
            next: fromBottom(next),
          }
        }, handles)
      }
      await body.evaluate((el) => (el.scrollTop = 0))
      const before = await where()
      await toEnd()
      expect(await where()).toEqual(before)
      for (const el of [dot, count, prev, next]) await expect(el).toBeInViewport()

      // A move starts at the question's title.
      await body.evaluate((el) => (el.scrollTop = 0))
      await toEnd()
      await dot8b.click()
      await expectTitleAtTop()

      await dot.click()
      await toEnd()
      await next.click()
      await expectTitleAtTop()

      await dot.click()
      await toEnd()
      await questions.getByRole("button", { name: /SQLite/ }).click()
      await expectTitleAtTop()

      await dot.click()
      await toEnd()
      const heightBefore = (await composer.boundingBox())!.height
      await send.click()
      await expect(popover).toBeVisible()
      // The popover sits above Send and ends at its right edge, and the composer keeps its height.
      // It scales in, so it is measured once settled.
      expect((await composer.boundingBox())!.height).toBe(heightBefore)
      await popover.evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)))
      const pop = (await popover.boundingBox())!
      const btn = (await send.boundingBox())!
      expect(pop.y + pop.height).toBeLessThan(btn.y)
      expect(Math.abs(pop.x + pop.width - (btn.x + btn.width))).toBeLessThanOrEqual(2)
      await popover.getByRole("button", { name: /^Q8b Migrate at startup\? ›$/ }).click()
      await expectTitleAtTop()
    }

    await pass()

    // At 744px (tablet) the footer keeps full labels on one line and Send is its right-most item.
    // Layout widths are what jsdom cannot see.
    await page.setViewportSize({ width: 744, height: 900 })
    await expect(send).toBeVisible()
    // Auto stacks its two switches, one line each; Send is a single line.
    const labels = [
      [send, 1],
      [composer.getByRole("button", { name: /^Auto:/ }), 2],
    ] as const
    for (const [l, lines] of labels) {
      await expect(l).toBeVisible()
      const oneLine = await l.evaluate((el) => {
        const ys = new Set<number>()
        const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
        for (let n = walk.nextNode(); n; n = walk.nextNode()) {
          const r = document.createRange()
          r.selectNodeContents(n)
          for (const q of r.getClientRects()) ys.add(Math.round(q.y / 4))
        }
        return ys.size
      })
      expect(oneLine, "tablet footer label wraps").toBeLessThanOrEqual(lines)
    }
    const sendBox = (await send.boundingBox())!
    for (const b of await composer.getByRole("button").all()) {
      const box = await b.boundingBox()
      if (
        box &&
        (await b.getAttribute("aria-label")) !== "Send answers" &&
        (await renderedText(b)) !== "Send answers"
      )
        expect(box.x + box.width, "Send is right-most").toBeLessThanOrEqual(sendBox.x + 1)
    }
  })
})

// The font-size tokens are CSS variables that jsdom does not resolve, so this stays a real-engine flow.
test.describe("75. Text size", () => {
  test("chat, prompt, choice, titles, body and meta text", async ({ page, start }) => {
    await start("design", { autoAdvanceDelay: "1h" })
    await openDesign(page)
    await page.getByRole("button", nav("Start design session")).click()

    // Questions view.
    const questions = page.getByRole("group", nav("Questions"))
    await expect(questions.getByText("Q8 - Which store?")).toBeVisible()
    expect(await fontSize(questions.getByText("Q8 - Which store?"))).toBe("24px")
    expect(await fontSize(questions.getByText("SQLite or files?"))).toBe("17px")
    expect(await fontSize(questions.getByText("0 of 2 answered"))).toBe("13px")
    const choice = questions.getByRole("button", { name: /SQLite/ })
    expect(await fontSize(choice.locator(":scope > *").first())).toBe("16px")

    // Send a round with a note, so the chat has a prompt.
    await page.getByRole("button", nav("Note")).click()
    await page.getByRole("textbox", nav("Message")).fill("prompt size probe")
    await choice.click()
    await questions.getByRole("button", { name: /Yes/ }).click()
    await page.getByRole("button", nav("Send answers")).click()

    // Chat view: the message and the prompt. Send already shows the chat.
    await expect(page.getByText("Two questions before the spec.")).toBeVisible()
    expect(await fontSize(page.getByText("Two questions before the spec."))).toBe("16px")
    expect(await fontSize(page.getByText("prompt size probe"))).toBe("16px")
  })
})
