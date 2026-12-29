import type { Locator, Page } from "@playwright/test"
import { expect, nav, renderedText, test } from "./fixture"

const openDesign = async (page: Page) => {
  await page.evaluate(() => (location.hash = "#/d/demo:design-epic"))
  await expect(page.getByRole("button", nav("Start design session"))).toBeVisible()
}

// The font-size tokens are CSS variables that jsdom does not resolve, so the text-size reads stay in a real engine.
const fontSize = async (el: Locator) => {
  await expect(el).toBeVisible()
  return el.evaluate((node) => getComputedStyle(node).fontSize)
}

// One Design at a short viewport: a move starts at the question's title, the header and Prev/Next stay put
// while the body scrolls, and the Send popover sits above Send.
test.describe("74. Question sheet layout (+75)", () => {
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

    // Text size (flow 75, merged here): the font size does not depend on this viewport.
    expect(await fontSize(questions.getByText("Q8 - Which store?"))).toBe("24px")
    expect(await fontSize(questions.getByText("SQLite or files?"))).toBe("17px")
    expect(await fontSize(questions.getByText("0 of 2 answered"))).toBe("13px")
    expect(
      await fontSize(
        questions
          .getByRole("button", { name: /SQLite/ })
          .locator(":scope > *")
          .first(),
      ),
    ).toBe("16px")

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
    // The old layout can outlive the resize, so wait until Send sits below the old 600px viewport:
    // boxes read across the two layouts compare to nothing.
    await expect.poll(async () => (await send.boundingBox())!.y).toBeGreaterThan(600)
    // Send is a single line.
    const labels = [[send, 1]] as const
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
    // The header band (model, expand, menu) sits above the bottom row, so only the bottom row is compared.
    for (const b of await composer.getByRole("button").all()) {
      const box = await b.boundingBox()
      if (
        box &&
        box.y + box.height > sendBox.y &&
        (await b.getAttribute("aria-label")) !== "Send answers" &&
        (await renderedText(b)) !== "Send answers"
      )
        expect(box.x + box.width, "Send is right-most").toBeLessThanOrEqual(sendBox.x + 1)
    }

    // Send a round with a note, so the chat has a prompt (flow 75, merged here).
    await page.getByRole("button", nav("Add a note")).click()
    await page.getByRole("textbox", nav("Message")).fill("prompt size probe")
    // Q8 is already answered by the passes above; answer Q8b.
    await dot8b.click()
    await questions.getByRole("button", { name: /Yes/ }).click()
    await send.click()
    await expect(page.getByText("Two questions before the spec.")).toBeVisible()
    expect(await fontSize(page.getByText("Two questions before the spec."))).toBe("16px")
    expect(await fontSize(page.getByText("prompt size probe"))).toBe("16px")
  })
})
