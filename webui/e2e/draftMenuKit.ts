import type { Locator, Page } from "@playwright/test"
import { expect } from "./fixture"

/** The brief the server holds for a draft: the snapshot does not carry it. */
export const savedBrief = (page: Page, id: string) =>
  page.evaluate(async (id) => {
    const res = await fetch("/v1/agents/drafts/read", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id }),
    })
    return ((await res.json()) as { draft?: { brief: string } }).draft?.brief
  }, id)

/** The whole completion menu next to a typed line, with its notes and footer. */
export const lineMenu = (brief: Locator) => brief.page().locator('[data-mock-part="command-menu"]')

/** Moves the textarea's cursor back to `offset` with real keys, so the page sees the selection. */
export const cursorTo = async (brief: Locator, offset: number) => {
  await expect(brief).toBeVisible()
  const from = await brief.evaluate((el: HTMLTextAreaElement) => el.selectionStart)
  for (let i = from; i > offset; i--) await brief.press("ArrowLeft")
  await expect(brief).toHaveJSProperty("selectionStart", offset)
}

/** Fills the brief with `lines`, then types `typed` at the end of line `index` (from 0). */
export const typeOnLine = async (brief: Locator, lines: string[], index: number, typed: string) => {
  await brief.fill(lines.join("\n"))
  await cursorTo(brief, lines.slice(0, index + 1).join("\n").length)
  await brief.pressSequentially(typed)
}

// Sub-pixel rounding of the measured line and the boxes.
const SLACK = 1.5
const GAP = 6

/**
 * What is wrong with the menu's place next to line `index` (from 0), which must not wrap: its side,
 * its gap to the line, whether it stays in the brief card, and whether a whole row shows.
 */
const faults = async (brief: Locator, index: number, side: "above" | "below") => {
  await expect(brief).toBeVisible()
  return brief.evaluate(
    (area: HTMLTextAreaElement, { index, side, gap, slack }) => {
      const card = area.closest("[data-brief-card]")!
      const menu = card.querySelector('[data-mock-part="command-menu"]')
      if (!menu) return ["no menu"]
      const style = getComputedStyle(area)
      const height = parseFloat(style.lineHeight)
      const top =
        area.getBoundingClientRect().top +
        parseFloat(style.borderTopWidth) +
        parseFloat(style.paddingTop) +
        index * height -
        area.scrollTop
      const m = menu.getBoundingClientRect()
      const c = card.getBoundingClientRect()
      const found: string[] = []
      const got = menu.getAttribute("data-placement")
      if (got !== side) found.push(`side ${got}`)
      const space = side === "below" ? m.top - (top + height) : top - m.bottom
      if (Math.abs(space - gap) > slack) found.push(`gap to the line ${space}`)
      if (m.top < top + height && m.bottom > top) found.push("menu over the line")
      const inside = (inner: DOMRect, outer: DOMRect) =>
        inner.top >= outer.top - slack &&
        inner.bottom <= outer.bottom + slack &&
        inner.left >= outer.left - slack &&
        inner.right <= outer.right + slack
      if (!inside(m, c)) found.push(`menu ${m.top}-${m.bottom} outside card ${c.top}-${c.bottom}`)
      const list = menu.querySelector('[role="listbox"]')?.getBoundingClientRect()
      const rows = [...menu.querySelectorAll('[role="option"]')]
      const whole = (row: Element) => {
        const r = row.getBoundingClientRect()
        return !!list && inside(r, list) && inside(r, m)
      }
      if (!rows.some(whole)) found.push("no whole row")
      return found
    },
    { index, side, gap: GAP, slack: SLACK },
  )
}

/** The menu sits on `side` of line `index`, next to it, inside the brief card and off the line. */
export const expectMenuAt = async (brief: Locator, index: number, side: "above" | "below") => {
  await expect(lineMenu(brief)).toBeVisible()
  await expect.poll(() => faults(brief, index, side)).toEqual([])
}

/** Scrolls the textarea so line `index` is `rows` lines under the top of its view. */
export const scrollLineTo = async (brief: Locator, index: number, rows: number) => {
  await expect(brief).toBeVisible()
  await brief.evaluate((area: HTMLTextAreaElement, lines) => {
    area.scrollTop = lines * parseFloat(getComputedStyle(area).lineHeight)
  }, index - rows)
}

/** The whole lines the textarea's view holds. */
export const viewLines = async (brief: Locator) => {
  await expect(brief).toBeVisible()
  return brief.evaluate((area: HTMLTextAreaElement) =>
    Math.floor(area.clientHeight / parseFloat(getComputedStyle(area).lineHeight)),
  )
}

export const menuTop = async (brief: Locator) => (await lineMenu(brief).boundingBox())!.y
